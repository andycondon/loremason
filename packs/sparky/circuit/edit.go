package circuit

import (
	"bytes"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"go.yaml.in/yaml/v3"
)

// Rewrite returns the text of an intended circuit changed so that Parse reads
// it as want: parts are matched by reference, nets by name and pins as
// written, and At, Path, Text and the order of entries don't count. Only the
// lines that have to change do, so comments and layout stay, and added entries
// go at the end of their section in want's order. Text that already reads as
// want comes back byte for byte. It reads its own result back, and returns an
// error naming the entry, never a doubtful text, when the two differ or the
// file has a layout it can't edit safely.
func Rewrite(text []byte, want Circuit) ([]byte, error) {
	have := Parse(text)
	entry, differs := difference(have, want)
	if !differs {
		return text, nil
	}
	body, bom := bytes.CutPrefix(text, []byte("\ufeff"))
	d := &document{text: string(body), eol: "\n"}
	if first, _, ok := strings.Cut(d.text, "\n"); ok && strings.HasSuffix(first, "\r") {
		d.eol = "\r\n"
	}
	// YAML also breaks lines at these, and its line numbers would not be ours.
	if strings.ContainsAny(strings.ReplaceAll(d.text, "\r\n", "\n"), "\r\u0085\u2028\u2029") {
		return nil, cannot(entry, errors.New("the file has a line break that isn't a newline"))
	}
	if _, faults := readDocument(text); len(faults) > 0 {
		return nil, cannot(entry, errors.New("the file can't be read"))
	}
	unended := !strings.HasSuffix(d.text, "\n")
	for _, c := range changes(have, want) {
		if err := c.apply(d); err != nil {
			return nil, cannot(c.entry, err)
		}
		if unended {
			d.text = strings.TrimSuffix(d.text, d.eol)
		}
	}
	out := []byte(d.text)
	if bom {
		out = append([]byte("\ufeff"), out...)
	}
	got := Parse(out)
	if left, differs := difference(got, want); differs {
		return nil, cannot(left, errors.New("the result wouldn't read as meant"))
	}
	for _, f := range got.Faults {
		// A circuit with no parts is faulted however it is written.
		if len(want.Parts) > 0 || !strings.HasPrefix(f.Text, "the file lists no parts") {
			return nil, cannot(entry, errors.New("the result wouldn't be in the file's form"))
		}
	}
	return out, nil
}

func cannot(entry string, why error) error {
	return fmt.Errorf("sparky can't make this change in the file: %s: %w", entry, why)
}

// ---- what differs ----

func refOf(p Part) string         { return p.Ref }
func nameOf(n Net) string         { return n.Name }
func partEntry(ref string) string { return "part " + ref }
func netEntry(name string) string { return "net " + name }

// difference names the first entry in which two circuits differ.
func difference(a, b Circuit) (string, bool) {
	for _, c := range changes(a, b) {
		return c.entry, true
	}
	return "", false
}

// change is one edit of the file, and the entry it is about.
type change struct {
	entry string
	apply func(*document) error
}

// changes lists the edits that turn a into b. In each collection what is added
// comes before what is removed, so that a new entry has neighbours to follow.
func changes(a, b Circuit) []change {
	var out []change
	add := func(entry string, apply func(*document) error) {
		out = append(out, change{entry, apply})
	}

	for _, p := range b.Parts {
		old, ok := partOf(a, p.Ref)
		switch {
		case !ok:
			add(partEntry(p.Ref), func(d *document) error { return d.addPart(p) })
		case old.BOMLine != p.BOMLine || old.Value != p.Value:
			add(partEntry(p.Ref), func(d *document) error { return d.changePart(old, p) })
		}
	}
	for _, p := range a.Parts {
		if _, ok := partOf(b, p.Ref); !ok {
			add(partEntry(p.Ref), func(d *document) error { return d.removeKey(keyParts, refOf(p)) })
		}
	}

	for _, n := range b.Nets {
		i := slices.IndexFunc(a.Nets, func(o Net) bool { return o.Name == n.Name })
		if i < 0 {
			add(netEntry(n.Name), func(d *document) error { return d.addNet(n) })
			continue
		}
		where := netEntry(n.Name)
		for _, pin := range without(n.Pins, a.Nets[i].Pins) {
			add("pin "+pin+" of "+where, func(d *document) error { return d.addPin(keyNets, nameOf(n), pin) })
		}
		for _, pin := range without(a.Nets[i].Pins, n.Pins) {
			add("pin "+pin+" of "+where, func(d *document) error { return d.removePin(keyNets, nameOf(n), pin) })
		}
	}
	for _, n := range a.Nets {
		if !slices.ContainsFunc(b.Nets, func(o Net) bool { return o.Name == n.Name }) {
			add(netEntry(n.Name), func(d *document) error { return d.removeKey(keyNets, nameOf(n)) })
		}
	}

	for _, pin := range without(b.Unconnected, a.Unconnected) {
		add("unconnected pin "+pin, func(d *document) error { return d.addPin(keyUnconnected, "", pin) })
	}
	for _, pin := range without(a.Unconnected, b.Unconnected) {
		add("unconnected pin "+pin, func(d *document) error { return d.removePin(keyUnconnected, "", pin) })
	}
	return out
}

// without returns the pins of a, as written, that b doesn't have, counting
// each as often as it is written.
func without(a, b []Pin) []string {
	left := map[string]int{}
	for _, p := range b {
		left[p.String()]++
	}
	var out []string
	for _, p := range a {
		if s := p.String(); left[s] > 0 {
			left[s]--
		} else {
			out = append(out, s)
		}
	}
	return out
}

// ---- the text and its nodes ----

// document is the text being edited, without a byte order mark. Every edit
// reads it afresh, so that the nodes' lines and columns are those of the text.
type document struct {
	text string
	eol  string
}

var errLayout = errors.New("it is written in a way sparky can't edit safely")

func (d *document) root() (*yaml.Node, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(d.text), &doc); err != nil {
		return nil, err
	}
	if len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
		return nil, errLayout
	}
	return doc.Content[0], nil
}

// field returns a mapping's value under a key, and the key's place in Content.
func field(m *yaml.Node, key string) (*yaml.Node, int) {
	if m != nil && m.Kind == yaml.MappingNode {
		for i := 0; i+1 < len(m.Content); i += 2 {
			if m.Content[i].Value == key {
				return m.Content[i+1], i / 2
			}
		}
	}
	return nil, -1
}

func isFlow(n *yaml.Node) bool { return n.Style&yaml.FlowStyle != 0 }

// isEmpty reports whether a value was left unwritten or written as null.
func isEmpty(n *yaml.Node) bool { return n.Kind == yaml.ScalarNode && n.ShortTag() == "!!null" }

func (d *document) splice(from, to int, with string) { d.text = d.text[:from] + with + d.text[to:] }

// start is where a node starts in the text.
func (d *document) start(n *yaml.Node) int {
	at := 0
	for range n.Line - 1 {
		at += strings.IndexByte(d.text[at:], '\n') + 1
	}
	for range n.Column - 1 {
		if at < len(d.text) {
			_, size := utf8.DecodeRuneInString(d.text[at:])
			at += size
		}
	}
	return at
}

func (d *document) lineStart(at int) int { return strings.LastIndexByte(d.text[:at], '\n') + 1 }

// nextLine is where the line after at's starts, or the end of the text.
func (d *document) nextLine(at int) int {
	if i := strings.IndexByte(d.text[at:], '\n'); i >= 0 {
		return at + i + 1
	}
	return len(d.text)
}

func (d *document) startsItsLine(at int) bool {
	return strings.TrimLeft(d.text[d.lineStart(at):at], " \t") == ""
}

// endsItsLine reports whether only spaces and a comment follow at.
func (d *document) endsItsLine(at int) bool {
	rest := strings.TrimLeft(d.text[at:d.nextLine(at)], " \t\r\n")
	return rest == "" || rest[0] == '#'
}

// skip passes over spaces, line breaks and comments.
func (d *document) skip(at int) int {
	for at < len(d.text) {
		switch d.text[at] {
		case ' ', '\t', '\r', '\n':
			at++
		case '#':
			at = d.nextLine(at)
		default:
			return at
		}
	}
	return at
}

// end is just past a node's last character.
func (d *document) end(n *yaml.Node) (int, error) {
	if n.Style&yaml.TaggedStyle != 0 || n.Anchor != "" {
		return 0, errLayout
	}
	at := d.start(n)
	switch {
	case n.Kind == yaml.ScalarNode:
		return d.scalarEnd(n, at)
	case n.Kind != yaml.MappingNode && n.Kind != yaml.SequenceNode:
		return 0, errLayout
	case !isFlow(n):
		if len(n.Content) == 0 {
			return 0, errLayout
		}
		_, end, err := d.entry(n, entries(n)-1)
		return end, err
	}
	if at >= len(d.text) || d.text[at] != '[' && d.text[at] != '{' {
		return 0, errLayout
	}
	closing := at + 1
	if len(n.Content) > 0 {
		_, end, err := d.entry(n, entries(n)-1)
		if err != nil {
			return 0, err
		}
		closing = end
	}
	closing = d.skip(closing)
	if closing < len(d.text) && d.text[closing] == ',' {
		closing = d.skip(closing + 1)
	}
	if closing >= len(d.text) || d.text[closing] != ']' && d.text[closing] != '}' {
		return 0, errLayout
	}
	return closing + 1, nil
}

func (d *document) scalarEnd(n *yaml.Node, at int) (int, error) {
	switch {
	case n.Style&(yaml.LiteralStyle|yaml.FoldedStyle) != 0:
		return 0, errLayout
	case n.Style&(yaml.DoubleQuotedStyle|yaml.SingleQuotedStyle) != 0:
		quote := byte('"')
		if n.Style&yaml.SingleQuotedStyle != 0 {
			quote = '\''
		}
		if at >= len(d.text) || d.text[at] != quote {
			return 0, errLayout
		}
		for i := at + 1; i < len(d.text); i++ {
			switch {
			case quote == '"' && d.text[i] == '\\':
				i++
			case d.text[i] != quote:
			case quote == '\'' && i+1 < len(d.text) && d.text[i+1] == quote:
				i++
			default:
				return i + 1, nil
			}
		}
		return 0, errLayout
	case n.Value == "" || !strings.HasPrefix(d.text[at:], n.Value): // over several lines
		return 0, errLayout
	}
	return at + len(n.Value), nil
}

// afterColon is just past the colon that follows a key.
func (d *document) afterColon(key *yaml.Node) (int, error) {
	end, err := d.end(key)
	if err != nil {
		return 0, err
	}
	for end < len(d.text) && (d.text[end] == ' ' || d.text[end] == '\t') {
		end++
	}
	if end >= len(d.text) || d.text[end] != ':' {
		return 0, errLayout
	}
	return end + 1, nil
}

// ---- entries of a map or a list ----

func entries(n *yaml.Node) int {
	if n.Kind == yaml.MappingNode {
		return len(n.Content) / 2
	}
	return len(n.Content)
}

// entry is where the i'th entry of a map or a list starts and ends: from its
// key, or its `-` in a block list, to the last character of its value.
func (d *document) entry(n *yaml.Node, i int) (start, end int, err error) {
	if n.Kind == yaml.MappingNode {
		key, value := n.Content[2*i], n.Content[2*i+1]
		if value.Kind == yaml.ScalarNode && value.Value == "" && value.Style == 0 {
			end, err = d.afterColon(key)
		} else {
			end, err = d.end(value)
		}
		return d.start(key), end, err
	}
	item := n.Content[i]
	start = d.start(item)
	if end, err = d.end(item); err != nil || isFlow(n) {
		return start, end, err
	}
	dash := len(strings.TrimRight(d.text[:start], " \t")) - 1
	if dash < 0 || d.text[dash] != '-' || !d.startsItsLine(dash) {
		return 0, 0, errLayout
	}
	return dash, end, nil
}

func (d *document) remove(n *yaml.Node, i int) error {
	start, end, err := d.entry(n, i)
	if err != nil {
		return err
	}
	if !isFlow(n) {
		if !d.startsItsLine(start) || !d.endsItsLine(end) {
			return errLayout
		}
		d.splice(d.lineStart(start), d.nextLine(end), "")
		return nil
	}

	prevEnd := -1
	if i > 0 {
		if _, prevEnd, err = d.entry(n, i-1); err != nil {
			return err
		}
	}
	after := end // past the entry's own comma
	if c := d.skip(end); c < len(d.text) && d.text[c] == ',' {
		after = c + 1
	}
	last := i == entries(n)-1
	switch {
	case d.startsItsLine(start) && d.endsItsLine(after):
		d.splice(d.lineStart(start), d.nextLine(after), "")
		// The last entry takes the comma before it along.
		if last && after == end && prevEnd >= 0 {
			if c := d.skip(prevEnd); c < len(d.text) && d.text[c] == ',' {
				d.splice(c, c+1, "")
			}
		}
	case !last:
		next, _, err := d.entry(n, i+1)
		if err != nil {
			return err
		}
		if d.lineStart(next) == d.lineStart(end) {
			d.splice(start, next, "")
		} else {
			if d.endsItsLine(after) { // its comment goes too
				after = d.lineStart(after) + len(strings.TrimRight(d.text[d.lineStart(after):d.nextLine(after)], "\r\n"))
			}
			d.splice(len(strings.TrimRight(d.text[:start], " \t")), after, "")
		}
	case prevEnd < 0:
		d.splice(start, after, "")
	case !strings.Contains(d.text[prevEnd:start], "#"):
		d.splice(prevEnd, after, "")
	default: // keep the comment between the two
		c := d.skip(prevEnd)
		d.splice(start, after, "")
		if c < len(d.text) && d.text[c] == ',' {
			d.splice(c, c+1, "")
		}
	}
	return nil
}

// append adds an entry to a map or a list that has one. A new entry of several
// lines is given with \n between them, indented against its first.
func (d *document) append(n *yaml.Node, text string) error {
	if len(n.Content) == 0 {
		return d.fill(n, text)
	}
	start, end, err := d.entry(n, entries(n)-1)
	if err != nil {
		return err
	}
	if !isFlow(n) {
		if !d.startsItsLine(start) {
			return errLayout
		}
		d.insertLines(end, d.text[d.lineStart(start):start], text)
		return nil
	}
	if !d.startsItsLine(start) {
		d.splice(end, end, ", "+text)
		return nil
	}
	indent := d.text[d.lineStart(start):start]
	after, comma := end, ""
	if c := d.skip(end); c < len(d.text) && d.text[c] == ',' {
		after, comma = c+1, ","
	}
	switch {
	case !d.endsItsLine(after): // the closing bracket follows
		lead := ""
		if comma == "" {
			lead = ","
		}
		d.splice(after, after, lead+d.eol+indent+text+comma)
	default:
		at := d.nextLine(after)
		d.splice(at, at, indent+text+comma+d.eol)
		if comma == "" {
			d.splice(end, end, ",")
		}
	}
	return nil
}

// fill writes the first entry of an empty map or list in brackets.
func (d *document) fill(n *yaml.Node, text string) error {
	end, err := d.end(n)
	if err != nil {
		return err
	}
	closing := end - 1
	if d.startsItsLine(closing) && d.lineStart(closing) > d.lineStart(d.start(n)) {
		at := d.lineStart(closing)
		d.splice(at, at, d.text[at:closing]+"  "+text+d.eol)
		return nil
	}
	d.splice(d.start(n)+1, d.start(n)+1, text)
	return nil
}

// insertLines writes text as lines of its own after the line end is on, and
// after any comment lines indented further than indent, which belong there.
func (d *document) insertLines(end int, indent, text string) {
	at := d.nextLine(end)
	for at < len(d.text) {
		line := d.text[at:d.nextLine(at)]
		rest := strings.TrimLeft(line, " \t")
		if !strings.HasPrefix(rest, "#") || len(line)-len(rest) <= len(indent) {
			break
		}
		at = d.nextLine(at)
	}
	lines := indent + strings.ReplaceAll(text, "\n", d.eol+indent) + d.eol
	if at == len(d.text) && !strings.HasSuffix(d.text, "\n") {
		lines = d.eol + lines
	}
	d.splice(at, at, lines)
}

// ---- sections ----

// section returns a top-level key's map or list, or nil when the key isn't
// there or has no value.
func (d *document) section(key string) (*yaml.Node, error) {
	root, err := d.root()
	if err != nil {
		return nil, err
	}
	if v, _ := field(root, key); v != nil && !isEmpty(v) {
		return v, nil
	}
	return nil, nil
}

// step is how far the file indents what is under a section.
func (d *document) step(root *yaml.Node) string {
	for i := 0; i+1 < len(root.Content); i += 2 {
		k, v := root.Content[i], root.Content[i+1]
		if !isFlow(v) && v.Kind == yaml.MappingNode && len(v.Content) > 0 && v.Content[0].Column > k.Column {
			return strings.Repeat(" ", v.Content[0].Column-k.Column)
		}
	}
	return "  "
}

// open writes a section that isn't there yet, or has no value, with its first
// entry: `<key>:` with block under it, or `<key>: <flow>` in a file that is
// one map in braces.
func (d *document) open(key, block, flow string) error {
	root, err := d.root()
	if err != nil {
		return err
	}
	step := d.step(root)
	v, i := field(root, key)
	if v == nil {
		if isFlow(root) {
			return d.append(root, key+": "+flow)
		}
		return d.append(root, key+":\n"+step+strings.ReplaceAll(block, "\n", "\n"+step))
	}
	k := root.Content[2*i]
	colon, err := d.afterColon(k)
	if err != nil {
		return err
	}
	if v.Value != "" { // written as ~ or null
		end, err := d.end(v)
		if err != nil {
			return err
		}
		d.splice(colon, end, "")
	}
	if isFlow(root) {
		d.splice(colon, colon, " "+flow)
		return nil
	}
	indent := d.text[d.lineStart(d.start(k)):d.start(k)]
	d.insertLines(colon, indent, step+strings.ReplaceAll(block, "\n", "\n"+step))
	return nil
}

func (d *document) removeKey(section, key string) error {
	m, err := d.section(section)
	if err != nil {
		return err
	}
	_, i := field(m, key)
	if i < 0 {
		return errLayout
	}
	return d.remove(m, i)
}

// ---- parts ----

// inBraces writes a part's fields as {line: …, value: …}, leaving out what it
// hasn't. line is the BOM line's ID as it is to stand in the file.
func inBraces(line, value string) string {
	var fields []string
	if line != "" {
		fields = append(fields, keyLine+": "+line)
	}
	if value != "" {
		fields = append(fields, keyValue+": "+scalar(value, true))
	}
	return "{" + strings.Join(fields, ", ") + "}"
}

func (d *document) addPart(p Part) error {
	m, err := d.section(keyParts)
	if err != nil {
		return err
	}
	inFlow := false
	if root, err := d.root(); err != nil {
		return err
	} else if m != nil {
		inFlow = isFlow(m)
	} else {
		inFlow = isFlow(root)
	}
	key := scalar(p.Ref, inFlow) + ":"
	var last *yaml.Node
	if m != nil && len(m.Content) > 0 {
		last = m.Content[len(m.Content)-1]
	}
	var text string
	switch {
	case p.Value != "" && p.BOMLine == "":
		text = key + " " + inBraces("", p.Value)
	case p.Value != "":
		text = key + " " + inBraces(scalar(p.BOMLine, true), p.Value)
	case p.BOMLine == "":
		text = key
	case last != nil && last.Kind == yaml.MappingNode && isFlow(last):
		text = key + " " + inBraces(scalar(p.BOMLine, true), "")
	case last != nil && last.Kind == yaml.MappingNode && len(last.Content) > 0 && !inFlow:
		step := max(last.Content[0].Column-m.Content[len(m.Content)-2].Column, 1)
		text = key + "\n" + strings.Repeat(" ", step) + keyLine + ": " + scalar(p.BOMLine, false)
	default:
		text = key + " " + scalar(p.BOMLine, inFlow)
	}
	if m == nil {
		return d.open(keyParts, text, "{"+text+"}")
	}
	return d.append(m, text)
}

func (d *document) changePart(old, p Part) error {
	m, err := d.section(keyParts)
	if err != nil {
		return err
	}
	v, i := field(m, p.Ref)
	switch {
	case v == nil:
		return errLayout
	case v.Kind == yaml.MappingNode:
		if old.BOMLine != p.BOMLine {
			if err := d.setField(p.Ref, keyLine, p.BOMLine); err != nil {
				return err
			}
		}
		if old.Value != p.Value {
			return d.setField(p.Ref, keyValue, p.Value)
		}
		return nil
	case isEmpty(v):
		colon, err := d.afterColon(m.Content[2*i])
		if err != nil {
			return err
		}
		end := colon
		if v.Value != "" {
			if end, err = d.end(v); err != nil {
				return err
			}
		}
		text := scalar(p.BOMLine, isFlow(m))
		if p.Value != "" {
			line := ""
			if p.BOMLine != "" {
				line = scalar(p.BOMLine, true)
			}
			text = inBraces(line, p.Value)
		}
		d.splice(colon, end, " "+text)
		return nil
	}
	start := d.start(v)
	end, err := d.end(v)
	if err != nil {
		return err
	}
	line := d.text[start:end] // as written
	if old.BOMLine != p.BOMLine || v.Style == 0 && scalar(v.Value, true) != v.Value {
		line = scalar(p.BOMLine, p.Value != "" || isFlow(m))
	}
	if p.Value != "" {
		if p.BOMLine == "" {
			line = ""
		}
		line = inBraces(line, p.Value)
	}
	d.splice(start, end, line)
	return nil
}

// setField gives a part written as a map the value of one of its keys, or
// takes the key away when the value is "".
func (d *document) setField(ref, key, value string) error {
	parts, err := d.section(keyParts)
	if err != nil {
		return err
	}
	m, _ := field(parts, ref)
	if m == nil {
		return errLayout
	}
	v, i := field(m, key)
	switch {
	case v == nil && value == "":
		return nil
	case v == nil:
		return d.append(m, key+": "+scalar(value, isFlow(m)))
	case value == "":
		return d.remove(m, i)
	case v.Value == "" && v.Style == 0:
		colon, err := d.afterColon(m.Content[2*i])
		if err != nil {
			return err
		}
		// Spaces that led up to nothing give way to the value.
		to := len(d.text) - len(strings.TrimLeft(d.text[colon:], " "))
		if to < len(d.text) && !strings.ContainsRune("},\r\n", rune(d.text[to])) {
			to = colon
		}
		d.splice(colon, to, " "+scalar(value, isFlow(m)))
		return nil
	}
	start := d.start(v)
	end, err := d.end(v)
	if err != nil {
		return err
	}
	// Quotes the person wrote stay.
	text := scalar(value, isFlow(m))
	switch {
	case v.Style&yaml.DoubleQuotedStyle != 0:
		text = strconv.Quote(value)
	case v.Style&yaml.SingleQuotedStyle != 0 && !strings.ContainsFunc(value, func(r rune) bool { return r < ' ' }):
		text = "'" + strings.ReplaceAll(value, "'", "''") + "'"
	}
	d.splice(start, end, text)
	return nil
}

// ---- nets and pins ----

func pinList(pins []string) string {
	written := make([]string, len(pins))
	for i, p := range pins {
		written[i] = scalar(p, true)
	}
	return "[" + strings.Join(written, ", ") + "]"
}

func (d *document) addNet(n Net) error {
	m, err := d.section(keyNets)
	if err != nil {
		return err
	}
	root, err := d.root()
	if err != nil {
		return err
	}
	pins := make([]string, len(n.Pins))
	for i, p := range n.Pins {
		pins[i] = p.String()
	}
	inFlow := isFlow(root)
	if m != nil {
		inFlow = isFlow(m)
	}
	text := scalar(n.Name, inFlow) + ": " + pinList(pins)
	if m != nil && !inFlow && len(m.Content) > 0 {
		if text, err = d.netLike(m, n.Name, pins); err != nil {
			return err
		}
	}
	if m == nil {
		return d.open(keyNets, text, "{"+text+"}")
	}
	return d.append(m, text)
}

// netLike writes a new net of a block map in the layout of its last net.
func (d *document) netLike(m *yaml.Node, name string, pins []string) (string, error) {
	key, list := m.Content[len(m.Content)-2], m.Content[len(m.Content)-1]
	head := scalar(name, false) + ":"
	column := key.Column - 1
	indentOf := func(at int) string {
		line := d.text[d.lineStart(at):]
		return strings.Repeat(" ", max(len(line)-len(strings.TrimLeft(line, " "))-column, 0))
	}
	if list.Kind != yaml.SequenceNode || len(list.Content) == 0 {
		return head + " " + pinList(pins), nil
	}
	if !isFlow(list) {
		dash, _, err := d.entry(list, len(list.Content)-1)
		if err != nil {
			return "", err
		}
		item := d.start(list.Content[len(list.Content)-1])
		lead := "\n" + indentOf(dash) + d.text[dash:item]
		for _, p := range pins {
			head += lead + scalar(p, false)
		}
		return head, nil
	}
	open := d.start(list)
	end, err := d.end(list)
	if err != nil {
		return "", err
	}
	if !d.endsItsLine(open + 1) { // the first pin follows the bracket
		return head + " " + pinList(pins), nil
	}
	lead := "\n" + indentOf(d.start(list.Content[len(list.Content)-1]))
	written := make([]string, len(pins))
	for i, p := range pins {
		written[i] = scalar(p, true)
	}
	closing := ""
	if d.startsItsLine(end - 1) {
		closing = "\n" + indentOf(end-1)
	}
	return head + " [" + lead + strings.Join(written, ","+lead) + closing + "]", nil
}

// pins returns the list of a net, or of unconnected when section is that.
func (d *document) pins(section, net string) (*yaml.Node, error) {
	list, err := d.section(section)
	if err != nil || section == keyUnconnected {
		return list, err
	}
	list, _ = field(list, net)
	if list == nil {
		return nil, errLayout
	}
	return list, nil
}

func (d *document) addPin(section, net, pin string) error {
	list, err := d.pins(section, net)
	if err != nil {
		return err
	}
	if list == nil {
		return d.open(section, "- "+scalar(pin, false), "["+scalar(pin, true)+"]")
	}
	text := scalar(pin, isFlow(list))
	if !isFlow(list) && len(list.Content) > 0 {
		dash, _, err := d.entry(list, len(list.Content)-1)
		if err != nil {
			return err
		}
		text = d.text[dash:d.start(list.Content[len(list.Content)-1])] + text
	}
	return d.append(list, text)
}

func (d *document) removePin(section, net, pin string) error {
	list, err := d.pins(section, net)
	if err != nil {
		return err
	}
	if list != nil {
		// The last of two alike, so that the first keeps its place.
		for i := len(list.Content) - 1; i >= 0; i-- {
			if list.Content[i].Value == pin {
				return d.remove(list, i)
			}
		}
	}
	return errLayout
}

// ---- writing a name ----

// scalar writes text as YAML, in quotes only when YAML would read it as
// something else there: inside brackets or braces when flow is set.
func scalar(s string, flow bool) string {
	probe := "k: " + s + "\n"
	if flow {
		probe = "{k: " + s + "}"
	}
	var doc yaml.Node
	if yaml.Unmarshal([]byte(probe), &doc) == nil && readsAs(&doc, s) {
		// The same text must also serve as a key.
		probe = s + ": k\n"
		if flow {
			probe = "{" + s + ": k}"
		}
		var asKey yaml.Node
		if yaml.Unmarshal([]byte(probe), &asKey) == nil && len(asKey.Content) == 1 &&
			len(asKey.Content[0].Content) == 2 && asKey.Content[0].Content[0].Value == s {
			return s
		}
	}
	return strconv.Quote(s)
}

// readsAs reports whether a probe's one value is the plain text s, or a number
// written as s.
func readsAs(doc *yaml.Node, s string) bool {
	if len(doc.Content) != 1 || len(doc.Content[0].Content) != 2 {
		return false
	}
	v := doc.Content[0].Content[1]
	if v.Kind != yaml.ScalarNode || v.Value != s || v.Style != 0 || v.LineComment != "" || v.Anchor != "" {
		return false
	}
	switch v.ShortTag() {
	case "!!str", "!!int", "!!float", "!!timestamp":
		return true
	}
	return false
}
