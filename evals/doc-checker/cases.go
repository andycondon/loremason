package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"strings"

	"go.yaml.in/yaml/v3"
)

// The marks say that a case's files are test files. A page's mark is everything
// up to and including pageSeparator's line, and is left out of what the checker
// is given. An answers file starts with the line answersMark.
const (
	pageSeparator = "===== the page starts below ====="
	answersMark   = "# Answers of the doc checker's eval. Never give this file to the checker."
)

// The files of a case's folder. Only a case with two versions has claimsFile.
const (
	caseFile    = "case.yaml"
	pageFile    = "page.txt"
	answersFile = "answers.yaml"
	claimsFile  = "claims.yaml"
)

// evalCase is one case of the eval: a page to check against the code, and what
// a checker should find on it.
type evalCase struct {
	Name     string // the case's folder
	Title    string
	Page     string   // where the page goes for the checker
	PageText string   // the page, without its mark
	Claims   string   // the text of claims.yaml, or ""
	Versions []string // the code's commits, the older first: one, or two for a recheck
	Prompt   string   // what the checker is asked
	Model    string   // the model that runs the checker, or "" for the agent's own

	Answers   []answer // what the checker should find
	Uncounted []string // reports that are neither expected nor untrue
}

// answer is one thing the checker should find.
type answer struct {
	ID    string `yaml:"id"`
	Says  string `yaml:"says"` // the page's sentence, or "" for something the page leaves out
	Truth string `yaml:"truth"`
}

// readCases reads the cases of files, whose every top folder is one, in the
// order of their names. It refuses a case that isn't whole, and one whose page
// or answers aren't marked.
func readCases(files fs.FS) ([]evalCase, error) {
	entries, err := fs.ReadDir(files, ".")
	if err != nil {
		return nil, err
	}
	var cases []evalCase
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		c, err := readCase(files, e.Name())
		if err != nil {
			return nil, fmt.Errorf("case %s: %w", e.Name(), err)
		}
		cases = append(cases, c)
	}
	return cases, nil
}

// readCase reads the case in the folder name. Its errors name the file.
func readCase(files fs.FS, name string) (evalCase, error) {
	c := evalCase{Name: name}
	for _, f := range []struct {
		file string
		read func([]byte) error
	}{
		{caseFile, c.readSettings},
		{pageFile, c.readPage},
		{answersFile, c.readAnswers},
	} {
		data, err := fs.ReadFile(files, path.Join(name, f.file))
		if err == nil {
			err = f.read(data)
		}
		if err != nil {
			return evalCase{}, fmt.Errorf("%s: %w", f.file, err)
		}
	}
	if err := c.readClaims(files); err != nil {
		return evalCase{}, fmt.Errorf("%s: %w", claimsFile, err)
	}
	return c, nil
}

func (c *evalCase) readSettings(data []byte) error {
	var s struct {
		Title    string   `yaml:"title"`
		Page     string   `yaml:"page"`
		Versions []string `yaml:"versions"`
		Prompt   string   `yaml:"prompt"`
		Model    string   `yaml:"model"`
	}
	if err := decodeYAML(data, &s); err != nil {
		return err
	}
	switch {
	case s.Title == "":
		return errors.New("no title")
	case s.Page == "":
		return errors.New("no page")
	case s.Prompt == "":
		return errors.New("no prompt")
	case len(s.Versions) < 1 || len(s.Versions) > 2:
		return fmt.Errorf("%d versions, not one or two", len(s.Versions))
	}
	c.Title, c.Page, c.Versions, c.Prompt, c.Model = s.Title, s.Page, s.Versions, s.Prompt, s.Model
	return nil
}

func (c *evalCase) readPage(data []byte) error {
	// The newline in front lets the separator be found on the first line.
	mark, page, found := strings.Cut("\n"+string(data), "\n"+pageSeparator+"\n")
	switch {
	case !found:
		return fmt.Errorf("no mark: no line %q", pageSeparator)
	case strings.TrimSpace(mark) == "":
		return fmt.Errorf("no mark: nothing before the line %q", pageSeparator)
	case page == "":
		return errors.New("no page after the mark")
	}
	c.PageText = page
	return nil
}

func (c *evalCase) readAnswers(data []byte) error {
	if first, _, _ := strings.Cut(string(data), "\n"); first != answersMark {
		return fmt.Errorf("no mark: the first line isn't %q", answersMark)
	}
	var a struct {
		Answers   []answer `yaml:"answers"`
		Uncounted []string `yaml:"uncounted"`
	}
	if err := decodeYAML(data, &a); err != nil {
		return err
	}
	if len(a.Answers) == 0 {
		return errors.New("no answer")
	}
	ids := map[string]bool{}
	for i, ans := range a.Answers {
		switch {
		case ans.ID == "":
			return fmt.Errorf("answer %d has no id", i+1)
		case ans.Truth == "":
			return fmt.Errorf("answer %s has no truth", ans.ID)
		case ids[ans.ID]:
			return fmt.Errorf("id %s is used twice", ans.ID)
		}
		ids[ans.ID] = true
	}
	c.Answers, c.Uncounted = a.Answers, a.Uncounted
	return nil
}

// readClaims reads the claims a recheck judges: a case has them exactly when it
// has two versions.
func (c *evalCase) readClaims(files fs.FS) error {
	data, err := fs.ReadFile(files, path.Join(c.Name, claimsFile))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	c.Claims = string(data)
	switch {
	case len(c.Versions) == 2 && c.Claims == "":
		return errors.New("two versions need claims")
	case len(c.Versions) == 1 && c.Claims != "":
		return errors.New("claims need two versions")
	}
	return nil
}

// decodeYAML reads data into v, refusing a key v has no field for. A file that
// holds nothing leaves v as it is.
func decodeYAML(data []byte, v any) error {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(v); err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	return nil
}
