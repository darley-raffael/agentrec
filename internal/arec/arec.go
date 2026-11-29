// Package arec reads and writes .arec files, the agentrec file format.
//
// A file is a header (directives starting with '%', with indented
// properties) followed by records separated by blank lines. The parser does
// not depend on the schema: it recognizes a small set of line forms and
// leaves their meaning to package schema, so a file with a broken header is
// still read and every problem can be reported (formato-proprio RN-6).
//
// Reading is lossless: every block keeps its original bytes in Raw and
// untouched blocks are written back byte for byte; only blocks marked Dirty
// are re-emitted in canonical form.
package arec

import (
	"fmt"
	"strconv"
	"strings"
)

// Version is the newest format version this package reads and writes.
const Version = 1

// Kind identifies the type of a block.
type Kind int

const (
	KindBlank Kind = iota
	KindComment
	KindHeader
	KindRecord
)

// Field is one field of a record. A list field (written as "name:" followed
// by "  - item" lines) has List set and its items in Items; any other field
// has its value in Value, with "\n" for line breaks.
type Field struct {
	Name  string
	Value string
	Items []string
	List  bool
}

// Values returns the field as a list of values: the items of a list, or the
// value of any other field.
func (f Field) Values() []string {
	if f.List {
		return f.Items
	}
	return []string{f.Value}
}

// Entry is one logical element of a record: a comment line or a field.
type Entry struct {
	IsComment bool
	Comment   string // the comment text including the leading '#'
	Field     Field
	Line      int   // 1-based line in the original file (0 for new entries)
	ItemLines []int // line of each list item (nil for new entries)
}

// Meta is a provenance line of a record: "@created: <datetime> <actor>".
type Meta struct {
	Name string // "created" or "updated"
	At   string
	By   string
	Line int
}

// MetaNames are the provenance lines a record may have, in canonical order.
var MetaNames = []string{"created", "updated"}

// Node is a header directive or one of its properties. A directive has Name
// "%field", "%key"...; its Value is the rest of the line. Properties are
// children ("doc", "values"...); the items of a nested block such as values
// are children of that property, one node per line ("hipotese: doc").
type Node struct {
	Name     string
	Value    string
	Children []Node
	Line     int
}

// Child returns the first child with the given name.
func (n Node) Child(name string) (Node, bool) {
	for _, c := range n.Children {
		if c.Name == name {
			return c, true
		}
	}
	return Node{}, false
}

// Part is a piece of a header block: one directive with its properties, or
// loose lines (comments, malformed lines) between directives. Parts let a
// header be edited one directive at a time while the rest of the block keeps
// its bytes (esquema-por-comando D-2).
type Part struct {
	Raw       string // original text with line endings ("" for a new directive)
	Directive int    // index in Block.Nodes; -1 for loose lines
	Dirty     bool   // re-emit the directive in canonical form
}

// Block is a contiguous region of the file.
type Block struct {
	Kind    Kind
	Raw     string // exact original text, including line endings
	Line    int    // 1-based line where the block starts (0 for new blocks)
	Entries []Entry
	Meta    []Meta
	Nodes   []Node // KindHeader: the directives of the block
	Parts   []Part // KindHeader read from a file: the block in order (nil for new blocks)
	Dirty   bool   // re-emit in canonical form when writing
	// Broken is set when lines of the block were skipped because of syntax
	// errors: rewriting it in canonical form would lose them.
	Broken bool
}

// Document is a parsed .arec file.
type Document struct {
	BOM     bool // the file starts with a UTF-8 byte order mark (kept on write)
	Version int
	Blocks  []*Block
	LE      string // line ending used by the file: "\n" or "\r\n"
	// Issues are syntax problems that do not prevent reading the file; the
	// lines involved are skipped. validate reports them as errors.
	Issues []SyntaxError
}

// SyntaxError reports a malformed line.
type SyntaxError struct {
	Line int
	Msg  string
}

func (e *SyntaxError) Error() string { return fmt.Sprintf("line %d: %s", e.Line, e.Msg) }

// FormatError is returned by Parse when the content is not an .arec file
// (no "%agentrec N" line) or uses a newer format version.
type FormatError struct{ Msg string }

func (e *FormatError) Error() string { return e.Msg }

// ValidFieldName reports whether name is a valid field name:
// [a-zA-Z][a-zA-Z0-9_]* (checked by hand: it runs for every line).
func ValidFieldName(name string) bool {
	if name == "" {
		return false
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		letter := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
		if !letter && (i == 0 || !((c >= '0' && c <= '9') || c == '_')) {
			return false
		}
	}
	return true
}

// Header returns the directives of the header, in file order. Directives in
// header blocks after the first record are not included (they are reported
// as issues).
func (d *Document) Header() []Node {
	var out []Node
	for _, b := range d.Blocks {
		if b.Kind == KindRecord {
			break
		}
		if b.Kind == KindHeader {
			out = append(out, b.Nodes...)
		}
	}
	return out
}

// Records returns the record blocks, in file order.
func (d *Document) Records() []*Block {
	var out []*Block
	for _, b := range d.Blocks {
		if b.Kind == KindRecord {
			out = append(out, b)
		}
	}
	return out
}

// New returns an empty document: "%agentrec 1" and nothing else.
func New() *Document {
	h := &Block{Kind: KindHeader, Dirty: true, Nodes: []Node{{Name: "%agentrec", Value: strconv.Itoa(Version)}}}
	return &Document{Version: Version, LE: "\n", Blocks: []*Block{h}}
}

// ---- parsing ----

type rawLine struct {
	text string // content without line ending
	full string // content with line ending
	num  int
}

func splitLines(s string) []rawLine {
	var out []rawLine
	num := 1
	for len(s) > 0 {
		i := strings.IndexByte(s, '\n')
		var full string
		if i < 0 {
			full, s = s, ""
		} else {
			full, s = s[:i+1], s[i+1:]
		}
		text := strings.TrimSuffix(strings.TrimSuffix(full, "\n"), "\r")
		out = append(out, rawLine{text: text, full: full, num: num})
		num++
	}
	return out
}

func isBlank(s string) bool { return strings.TrimSpace(s) == "" }

func indented(s string) bool { return s != "" && (s[0] == ' ' || s[0] == '\t') }

func joinFull(ls []rawLine) string {
	var sb strings.Builder
	for _, l := range ls {
		sb.WriteString(l.full)
	}
	return sb.String()
}

// Parse parses an .arec file. It fails only when the content is not an .arec
// file of a supported version (FormatError); other problems are collected in
// Document.Issues.
func Parse(data []byte) (*Document, error) {
	s := string(data)
	doc := &Document{LE: "\n"}
	if rest, ok := strings.CutPrefix(s, "\ufeff"); ok {
		s, doc.BOM = rest, true
	}
	if i := strings.IndexByte(s, '\n'); i > 0 && s[i-1] == '\r' {
		doc.LE = "\r\n"
	}
	lines := splitLines(s)
	if err := doc.checkVersion(lines); err != nil {
		return nil, err
	}
	seenRecord := false
	for i := 0; i < len(lines); {
		start := i
		if isBlank(lines[i].text) {
			for i < len(lines) && isBlank(lines[i].text) {
				i++
			}
			doc.Blocks = append(doc.Blocks, &Block{Kind: KindBlank, Raw: joinFull(lines[start:i]), Line: lines[start].num})
			continue
		}
		// a group ends at a blank line, unless the next non-blank line is
		// indented: then the blank line belongs to a block (RN-9)
		for i < len(lines) {
			if isBlank(lines[i].text) {
				j := i
				for j < len(lines) && isBlank(lines[j].text) {
					j++
				}
				if j == len(lines) || !indented(lines[j].text) {
					break
				}
				i = j
				continue
			}
			i++
		}
		for _, b := range doc.parseGroup(lines[start:i], seenRecord) {
			if b.Kind == KindRecord {
				seenRecord = true
			}
			doc.Blocks = append(doc.Blocks, b)
		}
	}
	return doc, nil
}

func (d *Document) checkVersion(lines []rawLine) error {
	for _, l := range lines {
		t := l.text
		if isBlank(t) || strings.HasPrefix(t, "#") {
			continue
		}
		f := strings.Fields(t)
		if len(f) == 0 || f[0] != "%agentrec" {
			break
		}
		if len(f) != 2 {
			return &FormatError{fmt.Sprintf("line %d: expected '%%agentrec %d'", l.num, Version)}
		}
		v, err := strconv.Atoi(f[1])
		if err != nil || v < 1 {
			return &FormatError{fmt.Sprintf("line %d: invalid format version %q; expected '%%agentrec %d'", l.num, f[1], Version)}
		}
		if v > Version {
			return &FormatError{fmt.Sprintf("this file uses format version %d; this agentrec reads up to version %d (run 'agentrec upgrade')", v, Version)}
		}
		d.Version = v
		return nil
	}
	return &FormatError{fmt.Sprintf("not an agentrec file: the first line must be '%%agentrec %d' (to convert a recfile, CSV or JSON, use 'agentrec import')", Version)}
}

func (d *Document) issue(line int, format string, a ...any) {
	d.Issues = append(d.Issues, SyntaxError{Line: line, Msg: fmt.Sprintf(format, a...)})
}

// parseGroup parses a group of lines without blank separators. A header
// group followed directly by a record (no blank line in between) is split
// into a header block and a record block.
func (d *Document) parseGroup(ls []rawLine, seenRecord bool) []*Block {
	first := -1
	for k, l := range ls {
		if !strings.HasPrefix(l.text, "#") {
			first = k
			break
		}
	}
	if first < 0 {
		b := &Block{Kind: KindComment, Raw: joinFull(ls), Line: ls[0].num}
		for _, l := range ls {
			b.Entries = append(b.Entries, Entry{IsComment: true, Comment: l.text, Line: l.num})
		}
		return []*Block{b}
	}
	if !strings.HasPrefix(ls[first].text, "%") {
		b := &Block{Kind: KindRecord, Raw: joinFull(ls), Line: ls[0].num}
		d.parseRecord(b, ls)
		return []*Block{b}
	}
	end := len(ls)
	for k := first; k < len(ls); k++ {
		t := ls[k].text
		if !isBlank(t) && !indented(t) && !strings.HasPrefix(t, "#") && !strings.HasPrefix(t, "%") {
			end = k
			break
		}
	}
	h := &Block{Kind: KindHeader, Raw: joinFull(ls[:end]), Line: ls[0].num}
	d.parseHeader(h, ls[:end])
	if seenRecord {
		d.issue(h.Line, "directives must come before the first record; %s is ignored", h.Nodes[0].Name)
		h.Nodes = nil
		h.Parts = []Part{{Raw: h.Raw, Directive: -1}}
	}
	out := []*Block{h}
	if end < len(ls) {
		r := &Block{Kind: KindRecord, Raw: joinFull(ls[end:]), Line: ls[end].num}
		d.parseRecord(r, ls[end:])
		out = append(out, r)
	}
	return out
}

// checkIndent reports tabs in the indentation of a line.
func (d *Document) checkIndent(l rawLine) bool {
	for _, c := range l.text {
		if c == '\t' {
			d.issue(l.num, "tab in indentation: indent with two spaces")
			return false
		}
		if c != ' ' {
			break
		}
	}
	return true
}

// splitField splits "name: value", "name:" and "name" (keyOnly allowed).
// The value loses exactly one leading space.
func splitField(s string) (name, value string, hasColon bool) {
	name, value, hasColon = strings.Cut(s, ":")
	return name, strings.TrimPrefix(value, " "), hasColon
}

// blockLines collects the lines of an indented block that starts at ls[i]
// and has at least `indent` spaces; blank lines belong to it while the next
// non-blank line is indented enough. It returns the lines without the
// indentation and the index after the block.
func blockLines(ls []rawLine, i, indent int) ([]string, []int, int) {
	var out []string
	var nums []int
	pad := strings.Repeat(" ", indent)
	for i < len(ls) {
		t := ls[i].text
		if isBlank(t) {
			j := i
			for j < len(ls) && isBlank(ls[j].text) {
				j++
			}
			if j == len(ls) || !strings.HasPrefix(ls[j].text, pad) {
				break
			}
			for ; i < j; i++ {
				out = append(out, strings.TrimPrefix(ls[i].text, pad))
				nums = append(nums, ls[i].num)
			}
			continue
		}
		if !strings.HasPrefix(t, pad) {
			break
		}
		out = append(out, t[indent:])
		nums = append(nums, ls[i].num)
		i++
	}
	return out, nums, i
}

func (d *Document) parseRecord(b *Block, ls []rawLine) {
	before := len(d.Issues)
	defer func() { b.Broken = len(d.Issues) > before }()
	seen := map[string]bool{}
	for i := 0; i < len(ls); {
		l := ls[i]
		t := l.text
		switch {
		case strings.HasPrefix(t, "#"):
			b.Entries = append(b.Entries, Entry{IsComment: true, Comment: t, Line: l.num})
			i++
			continue
		case isBlank(t):
			i++
			continue
		case indented(t):
			if d.checkIndent(l) {
				d.issue(l.num, "indented line outside a block ('name: |' or a list)")
			}
			i++
			continue
		case strings.HasPrefix(t, "@"):
			d.parseMeta(b, l)
			i++
			continue
		}
		name, value, ok := splitField(t)
		i++
		if !ok {
			d.issue(l.num, "expected 'field: value', got %q", t)
			continue
		}
		if !ValidFieldName(name) {
			d.issue(l.num, "invalid field name %q (use letters, digits and '_', starting with a letter)", name)
			continue
		}
		if len(b.Meta) > 0 {
			d.issue(l.num, "field %s after a provenance line (@...): provenance lines must be the last ones of the record", name)
		}
		if seen[name] {
			d.issue(l.num, "field %s appears more than once in the record (a list is written as 'name:' and '  - item' lines)", name)
		}
		seen[name] = true
		e := Entry{Field: Field{Name: name, Value: value}, Line: l.num}
		switch {
		case value == "|":
			lines, _, next := blockLines(ls, i, 2)
			e.Field.Value = strings.Join(lines, "\n")
			i = next
		case value == "" && i < len(ls) && indented(ls[i].text):
			lines, nums, next := blockLines(ls, i, 2)
			list := true
			for k, x := range lines {
				if x == "-" || strings.HasPrefix(x, "- ") {
					continue
				}
				if x == "" {
					continue // blank line inside a list: ignored
				}
				list = false
				if d.checkIndent(ls[i+k]) {
					d.issue(nums[k], "indented line under %s: a list item starts with '- ' (for text over several lines, write '%s: |')", name, name)
				}
				break
			}
			if list {
				e.Field.List = true
				for k, x := range lines {
					if x == "" {
						continue
					}
					e.Field.Items = append(e.Field.Items, strings.TrimPrefix(strings.TrimPrefix(x, "-"), " "))
					e.ItemLines = append(e.ItemLines, nums[k])
				}
			}
			i = next
		}
		b.Entries = append(b.Entries, e)
	}
}

func (d *Document) parseMeta(b *Block, l rawLine) {
	name, value, ok := splitField(strings.TrimPrefix(l.text, "@"))
	known := false
	for _, n := range MetaNames {
		known = known || n == name
	}
	switch {
	case !ok || !known:
		d.issue(l.num, "unknown provenance line %q (only @created and @updated exist)", l.text)
		return
	}
	for _, m := range b.Meta {
		if m.Name == name {
			d.issue(l.num, "@%s appears more than once in the record", name)
			return
		}
	}
	f := strings.Fields(value)
	m := Meta{Name: name, Line: l.num}
	switch len(f) {
	case 0:
		d.issue(l.num, "@%s needs a date and an actor: '@%s: 2026-11-28T10:00:00-03:00 agent:name'", name, name)
		return
	case 1:
		m.At = f[0]
	default:
		m.At, m.By = f[0], strings.Join(f[1:], " ")
		if len(f) > 2 {
			d.issue(l.num, "@%s: the actor cannot contain spaces", name)
		}
	}
	b.Meta = append(b.Meta, m)
}

// parseHeader reads directives and their indented properties into nodes,
// and splits the block into parts (one per directive, loose lines between).
func (d *Document) parseHeader(b *Block, ls []rawLine) {
	loose := func(l rawLine) {
		if n := len(b.Parts); n > 0 && b.Parts[n-1].Directive < 0 {
			b.Parts[n-1].Raw += l.full
		} else {
			b.Parts = append(b.Parts, Part{Raw: l.full, Directive: -1})
		}
	}
	for i := 0; i < len(ls); {
		l := ls[i]
		t := l.text
		switch {
		case strings.HasPrefix(t, "#"), isBlank(t):
			loose(l)
			i++
			continue
		case indented(t):
			if d.checkIndent(l) {
				d.issue(l.num, "indented line without a directive above it")
			}
			loose(l)
			i++
			continue
		case !strings.HasPrefix(t, "%"):
			d.issue(l.num, "expected a directive ('%%field ...') or a blank line before the first record, got %q", t)
			loose(l)
			i++
			continue
		}
		start := i
		name, value, _ := strings.Cut(t, " ")
		n := Node{Name: name, Value: strings.TrimSpace(value), Line: l.num}
		i++
		lines, nums, next := blockLines(ls, i, 2)
		for k := range lines {
			if !isBlank(lines[k]) {
				d.checkIndent(ls[i+k])
			}
		}
		n.Children = d.parseNodes(lines, nums)
		i = next
		b.Parts = append(b.Parts, Part{Raw: joinFull(ls[start:i]), Directive: len(b.Nodes)})
		b.Nodes = append(b.Nodes, n)
	}
}

// parseNodes reads "name: value" lines (already without the parent's
// indentation); deeper lines are children of the line above, and "name: |"
// takes the deeper lines as its value.
func (d *Document) parseNodes(lines []string, nums []int) []Node {
	var out []Node
	for i := 0; i < len(lines); {
		t := lines[i]
		if isBlank(t) {
			i++
			continue
		}
		if indented(t) {
			d.issue(nums[i], "unexpected indentation")
			i++
			continue
		}
		name, value, _ := splitField(t)
		n := Node{Name: strings.TrimSpace(name), Value: value, Line: nums[i]}
		i++
		sub := []rawLine{}
		for j := i; j < len(lines); j++ {
			sub = append(sub, rawLine{text: lines[j], num: nums[j]})
		}
		child, childNums, next := blockLines(sub, 0, 2)
		if value == "|" {
			n.Value = strings.Join(child, "\n")
		} else {
			n.Children = d.parseNodes(child, childNums)
		}
		i += next
		out = append(out, n)
	}
	return out
}
