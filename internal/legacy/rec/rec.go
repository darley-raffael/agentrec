// Package rec reads GNU recfiles. It is the parser of agentrec up to 0.3,
// kept read-only for 'agentrec import' (formato-proprio D-2).
package rec

import (
	"fmt"
	"strings"
)

// Kind identifies the type of a block.
type Kind int

const (
	KindBlank Kind = iota
	KindComment
	KindDescriptor
	KindRecord
)

// Field is a name/value pair. Value has continuation markers resolved and
// uses "\n" for line breaks.
type Field struct {
	Name  string
	Value string
}

// Entry is one logical line of a record: a comment or a field.
type Entry struct {
	IsComment bool
	Comment   string // the comment text including the leading '#'
	Field     Field
	Line      int // 1-based line in the original file (0 for new entries)
}

// Block is a contiguous region of the file.
type Block struct {
	Kind    Kind
	Raw     string // exact original text, including line endings
	Line    int    // 1-based line where the block starts (0 for new blocks)
	Entries []Entry
	Dirty   bool // re-emit in canonical form when writing
}

// Document is a parsed recfile.
type Document struct {
	Blocks []*Block
	LE     string // line ending used by the file: "\n" or "\r\n"
}

// SyntaxError reports a malformed line.
type SyntaxError struct {
	Line int
	Msg  string
}

func (e *SyntaxError) Error() string { return fmt.Sprintf("line %d: %s", e.Line, e.Msg) }

// ValidFieldName reports whether name is a valid recfile field name:
// %?[a-zA-Z][a-zA-Z0-9_]* (checked by hand: it runs for every line).
func ValidFieldName(name string) bool {
	name = strings.TrimPrefix(name, "%")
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

// Parse parses a recfile.
func Parse(data []byte) (*Document, error) {
	s := string(data)
	doc := &Document{LE: "\n"}
	if i := strings.IndexByte(s, '\n'); i > 0 && s[i-1] == '\r' {
		doc.LE = "\r\n"
	}
	lines := splitLines(s)
	for i := 0; i < len(lines); {
		start := i
		if isBlank(lines[i].text) {
			for i < len(lines) && isBlank(lines[i].text) {
				i++
			}
			doc.Blocks = append(doc.Blocks, &Block{Kind: KindBlank, Raw: joinFull(lines[start:i]), Line: lines[start].num})
			continue
		}
		for i < len(lines) && !isBlank(lines[i].text) {
			i++
		}
		b, err := parseGroup(lines[start:i])
		if err != nil {
			return nil, err
		}
		doc.Blocks = append(doc.Blocks, b)
	}
	return doc, nil
}

func joinFull(ls []rawLine) string {
	var sb strings.Builder
	for _, l := range ls {
		sb.WriteString(l.full)
	}
	return sb.String()
}

func parseGroup(ls []rawLine) (*Block, error) {
	b := &Block{Raw: joinFull(ls), Line: ls[0].num}
	last := -1 // index in b.Entries of the last field
	for i := 0; i < len(ls); i++ {
		text := ls[i].text
		num := ls[i].num
		// backslash at end of line joins the next physical line
		for strings.HasSuffix(text, "\\") && i+1 < len(ls) && !strings.HasPrefix(text, "#") {
			i++
			text = text[:len(text)-1] + ls[i].text
		}
		switch {
		case strings.HasPrefix(text, "#"):
			b.Entries = append(b.Entries, Entry{IsComment: true, Comment: text, Line: num})
		case strings.HasPrefix(text, "+"):
			if last < 0 {
				return nil, &SyntaxError{num, "continuation line '+' without a field before it"}
			}
			rest := strings.TrimPrefix(text[1:], " ")
			b.Entries[last].Field.Value += "\n" + rest
		default:
			colon := strings.IndexByte(text, ':')
			if colon < 0 {
				return nil, &SyntaxError{num, fmt.Sprintf("expected 'Field: value', got %q", text)}
			}
			name := text[:colon]
			if !ValidFieldName(name) {
				return nil, &SyntaxError{num, fmt.Sprintf("invalid field name %q (use letters, digits and '_', starting with a letter)", name)}
			}
			value := text[colon+1:]
			if value != "" && (value[0] == ' ' || value[0] == '\t') {
				value = value[1:] // GNU recutils strips exactly one blank
			}
			b.Entries = append(b.Entries, Entry{Field: Field{Name: name, Value: value}, Line: num})
			last = len(b.Entries) - 1
		}
	}
	nFields, nSpecial, hasRec := 0, 0, false
	for _, e := range b.Entries {
		if e.IsComment {
			continue
		}
		nFields++
		if strings.HasPrefix(e.Field.Name, "%") {
			nSpecial++
			if e.Field.Name == "%rec" {
				hasRec = true
			}
		}
	}
	switch {
	case nFields == 0:
		b.Kind = KindComment
	case nSpecial == 0:
		b.Kind = KindRecord
	case nSpecial == nFields && hasRec:
		b.Kind = KindDescriptor
	case nSpecial == nFields:
		return nil, &SyntaxError{b.Line, "record descriptor without a %rec field"}
	default:
		return nil, &SyntaxError{b.Line, "record mixes special (%) and regular fields"}
	}
	return b, nil
}

// Fields returns the fields of the block in order.
func (b *Block) Fields() []Field {
	var out []Field
	for _, e := range b.Entries {
		if !e.IsComment {
			out = append(out, e.Field)
		}
	}
	return out
}

// FieldLine returns the original line of the first occurrence of a field
// (optionally with a given value), or the block line.
func (b *Block) FieldLine(name string, value *string) int {
	for _, e := range b.Entries {
		if !e.IsComment && e.Field.Name == name && (value == nil || e.Field.Value == *value) && e.Line > 0 {
			return e.Line
		}
	}
	return b.Line
}

// Get returns the first value of a field.
func (b *Block) Get(name string) (string, bool) {
	for _, e := range b.Entries {
		if !e.IsComment && e.Field.Name == name {
			return e.Field.Value, true
		}
	}
	return "", false
}

// GetAll returns all values of a field.
func (b *Block) GetAll(name string) []string {
	var out []string
	for _, e := range b.Entries {
		if !e.IsComment && e.Field.Name == name {
			out = append(out, e.Field.Value)
		}
	}
	return out
}

// RecordSet is a view of a descriptor and the records that follow it.
type RecordSet struct {
	Name       string // empty for records before the first descriptor
	Descriptor *Block
	Records    []*Block
}

// DescriptorName returns the type name declared by a %rec field.
func DescriptorName(b *Block) string {
	v, _ := b.Get("%rec")
	f := strings.Fields(v)
	if len(f) == 0 {
		return ""
	}
	return f[0]
}

// Sets groups the document into record sets. The anonymous set (records
// before any descriptor) is included only when it has records.
func (d *Document) Sets() []*RecordSet {
	cur := &RecordSet{}
	var out []*RecordSet
	for _, b := range d.Blocks {
		switch b.Kind {
		case KindDescriptor:
			if cur.Descriptor != nil || len(cur.Records) > 0 {
				out = append(out, cur)
			}
			cur = &RecordSet{Name: DescriptorName(b), Descriptor: b}
		case KindRecord:
			cur.Records = append(cur.Records, b)
		}
	}
	if cur.Descriptor != nil || len(cur.Records) > 0 {
		out = append(out, cur)
	}
	return out
}
