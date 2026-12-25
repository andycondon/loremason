package main

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// claimsPath is the place of the claims file of the case c's page, beside it.
func claimsPath(c evalCase) string {
	return strings.TrimSuffix(c.Page, ".md") + ".claims.yaml"
}

// prepare makes the folder a checker works in for the case c: a new git
// repository in a new temporary folder, which the caller removes. repo is a
// checkout of loremason. With one version the folder's one commit holds that
// version's files and the case's page. With two, a first commit holds the
// older version's files, the page and its claims, and a second the newer
// version's files with the same page and claims, so its diff is what changed
// in the code.
//
// The folder has nothing of repo but those files, and nothing in it says that
// it is a test: the checker would find the answers in a later version.
func prepare(ctx context.Context, repo string, c evalCase) (folder string, err error) {
	source, err := sourceOf(ctx, repo, c.Versions)
	if err != nil {
		return "", err
	}
	folder, err = os.MkdirTemp("", "repo-")
	if err != nil {
		return "", err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, os.RemoveAll(folder))
			folder = ""
		}
	}()

	own := gitRunner{dir: folder, env: gitEnv(
		// The person's config could sign the commit, run a hook or name them.
		"GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=dev", "GIT_AUTHOR_EMAIL=dev@example.com",
		"GIT_COMMITTER_NAME=dev", "GIT_COMMITTER_EMAIL=dev@example.com",
	)}
	// An empty template leaves out every hook.
	if _, err := own.run(ctx, "init", "--quiet", "--template=", "--initial-branch=main"); err != nil {
		return folder, err
	}
	added := map[string]string{c.Page: c.PageText}
	if len(c.Versions) == 2 {
		added[claimsPath(c)] = c.Claims
	}
	for i, version := range c.Versions {
		if err := clearFiles(folder); err != nil {
			return folder, err
		}
		archive, err := source.run(ctx, "archive", "--format=tar", version)
		if err != nil {
			return folder, err
		}
		if err := unpack(folder, archive); err != nil {
			return folder, fmt.Errorf("unpack commit %s: %w", version, err)
		}
		for name, text := range added {
			if err := writeFile(folder, name, strings.NewReader(text), 0o644); err != nil {
				return folder, err
			}
		}
		// --force adds the files that an ignore rule names, the version's own
		// .gitignore included.
		if _, err := own.run(ctx, "add", "--all", "--force"); err != nil {
			return folder, err
		}
		message := [...]string{"Initial commit", "Update"}[i]
		if _, err := own.run(ctx, "commit", "--quiet", "--allow-empty", "-m", message); err != nil {
			return folder, err
		}
	}
	return folder, nil
}

// sourceOf gives the git that reads the commits from the top of the checkout
// repo, once it has found that repo has each of them.
func sourceOf(ctx context.Context, repo string, commits []string) (gitRunner, error) {
	// The person's global config stays, as it may be what lets git read repo.
	// What of it would change the bytes of a file is turned off.
	source := gitRunner{dir: repo, env: gitEnv("GIT_NO_REPLACE_OBJECTS=1", "GIT_ATTR_NOSYSTEM=1")}
	// git archive gives only what is below the folder it runs in.
	top, err := source.run(ctx, "rev-parse", "--show-toplevel")
	if err != nil {
		return gitRunner{}, err
	}
	source.dir = strings.TrimSpace(string(top))
	for _, commit := range commits {
		if _, err := source.run(ctx, "cat-file", "-e", commit+"^{commit}"); err != nil {
			if ctx.Err() != nil {
				return gitRunner{}, err
			}
			return gitRunner{}, fmt.Errorf("%s has no commit %s: fetch it with `git fetch origin %s`, or the whole history of a shallow clone with `git fetch --unshallow`: %w", repo, commit, commit, err)
		}
	}
	return source, nil
}

// gitRunner runs git in one folder with one environment.
type gitRunner struct {
	dir string
	env []string
}

// run runs git and returns its output. When ctx ends first, the error wraps
// ctx.Err().
func (g gitRunner) run(ctx context.Context, args ...string) ([]byte, error) {
	config := []string{
		"-c", "core.autocrlf=false", "-c", "core.eol=lf",
		"-c", "core.attributesFile=" + os.DevNull,
	}
	cmd := exec.CommandContext(ctx, "git", append(config, args...)...)
	cmd.Dir = g.dir
	cmd.Env = g.env
	cmd.WaitDelay = 5 * time.Second
	out, err := cmd.Output()
	switch {
	case err == nil:
		return out, nil
	case ctx.Err() != nil:
		return nil, fmt.Errorf("git %s in %s: %w", args[0], g.dir, ctx.Err())
	}
	var said []byte
	if exit := (*exec.ExitError)(nil); errors.As(err, &exit) {
		said = exit.Stderr
	}
	return nil, fmt.Errorf("git %s in %s: %w: %s", args[0], g.dir, err, strings.TrimSpace(string(said)))
}

// gitEnv is the environment without its GIT_ variables, which could point git
// at another repository or put the person's name in a commit, and with more.
func gitEnv(more ...string) []string {
	var env []string
	for _, v := range os.Environ() {
		if !strings.HasPrefix(v, "GIT_") {
			env = append(env, v)
		}
	}
	return append(env, more...)
}

// clearFiles removes everything in folder but its .git.
func clearFiles(folder string) error {
	entries, err := os.ReadDir(folder)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if e.Name() == ".git" {
			continue
		}
		if err := os.RemoveAll(filepath.Join(folder, e.Name())); err != nil {
			return err
		}
	}
	return nil
}

// unpack writes the files and links of a tar, as git archive makes one, into
// folder.
func unpack(folder string, archive []byte) error {
	r := tar.NewReader(bytes.NewReader(archive))
	for {
		h, err := r.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		switch h.Typeflag {
		case tar.TypeReg:
			perm := fs.FileMode(0o644)
			if h.Mode&0o111 != 0 {
				perm = 0o755
			}
			err = writeFile(folder, h.Name, r, perm)
		case tar.TypeSymlink:
			var name string
			if name, err = makeParent(folder, h.Name); err == nil {
				err = os.Symlink(h.Linkname, name)
			}
		}
		if err != nil {
			return err
		}
	}
}

// writeFile writes the file name, a path with slashes inside folder, in place
// of whatever is there.
func writeFile(folder, name string, content io.Reader, perm fs.FileMode) error {
	full, err := makeParent(folder, name)
	if err != nil {
		return err
	}
	// A link there would be written through.
	if err := os.Remove(full); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	f, err := os.OpenFile(full, os.O_WRONLY|os.O_CREATE|os.O_EXCL, perm)
	if err != nil {
		return err
	}
	_, err = io.Copy(f, content)
	return errors.Join(err, f.Close())
}

// makeParent makes the folder that name goes in, and returns where name goes.
// It refuses a name that leads out of folder.
func makeParent(folder, name string) (string, error) {
	local := filepath.FromSlash(name)
	if !filepath.IsLocal(local) {
		return "", fmt.Errorf("%s is not a path inside the folder", name)
	}
	full := filepath.Join(folder, local)
	return full, os.MkdirAll(filepath.Dir(full), 0o755)
}
