// Package rec implements a lossless recfile parser and writer.
//
// Every block of the file (blank lines, comments, descriptors and records)
// keeps its original bytes in Raw. Writing a document emits Raw for blocks
// that were not modified, so untouched content is preserved byte for byte;
// only blocks marked Dirty are re-emitted in canonical form.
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

// Bytes serializes the document.
func (d *Document) Bytes() []byte {
	var sb strings.Builder
	for _, b := range d.Blocks {
		out := b.Raw
		if b.Dirty {
			out = b.Canonical(d.LE)
		}
		if out == "" {
			continue
		}
		if s := sb.String(); s != "" && !strings.HasSuffix(s, "\n") {
			sb.WriteString(d.LE)
		}
		sb.WriteString(out)
	}
	return []byte(sb.String())
}

// Canonical renders a record or descriptor block in canonical form.
func (b *Block) Canonical(le string) string {
	if b.Kind == KindBlank {
		return le
	}
	var sb strings.Builder
	for _, e := range b.Entries {
		if e.IsComment {
			sb.WriteString(e.Comment + le)
			continue
		}
		parts := strings.Split(e.Field.Value, "\n")
		sb.WriteString(e.Field.Name + ":")
		if parts[0] != "" {
			sb.WriteString(" " + parts[0])
		}
		sb.WriteString(le)
		for _, p := range parts[1:] {
			if p == "" {
				sb.WriteString("+" + le)
			} else {
				sb.WriteString("+ " + p + le)
			}
		}
	}
	return sb.String()
}

// CheckValue reports whether a value can be written so that it reads back
// identically.
func CheckValue(v string) error {
	if strings.Contains(v, "\r") {
		return fmt.Errorf("value contains a carriage return (\\r)")
	}
	for _, line := range strings.Split(v, "\n") {
		if strings.HasSuffix(line, "\\") {
			return fmt.Errorf("a value line cannot end with a backslash (it means line continuation in recfiles)")
		}
	}
	return nil
}

// NewRecord builds a new dirty record block.
func NewRecord(fields []Field) *Block {
	b := &Block{Kind: KindRecord, Dirty: true}
	for _, f := range fields {
		b.Entries = append(b.Entries, Entry{Field: f})
	}
	return b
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

// insertPos returns where a new field should go: before the first entry whose
// field name is in tail, or at the end.
func (b *Block) insertPos(tail map[string]bool) int {
	for i, e := range b.Entries {
		if !e.IsComment && tail[e.Field.Name] {
			return i
		}
	}
	return len(b.Entries)
}

func (b *Block) insertAt(pos int, name string, values []string) {
	add := make([]Entry, 0, len(values))
	for _, v := range values {
		add = append(add, Entry{Field: Field{Name: name, Value: v}})
	}
	b.Entries = append(b.Entries[:pos], append(add, b.Entries[pos:]...)...)
}

// Set replaces all occurrences of a field with values. Existing fields keep
// their position; new fields go before any field listed in tail. An empty
// values slice removes the field.
func (b *Block) Set(name string, values []string, tail map[string]bool) {
	pos := -1
	kept := b.Entries[:0:0]
	for _, e := range b.Entries {
		if !e.IsComment && e.Field.Name == name {
			if pos < 0 {
				pos = len(kept)
			}
			continue
		}
		kept = append(kept, e)
	}
	b.Entries = kept
	if pos < 0 {
		if tail[name] {
			pos = len(b.Entries)
		} else {
			pos = b.insertPos(tail)
		}
	}
	b.insertAt(pos, name, values)
	b.Dirty = true
}

// Append adds values after the last occurrence of a field (or where a new
// field would go).
func (b *Block) Append(name string, values []string, tail map[string]bool) {
	pos := -1
	for i, e := range b.Entries {
		if !e.IsComment && e.Field.Name == name {
			pos = i + 1
		}
	}
	if pos < 0 {
		pos = b.insertPos(tail)
	}
	b.insertAt(pos, name, values)
	b.Dirty = true
}

// Clone returns a deep copy of the document.
func (d *Document) Clone() *Document {
	c := &Document{LE: d.LE, Blocks: make([]*Block, len(d.Blocks))}
	for i, b := range d.Blocks {
		nb := *b
		nb.Entries = append([]Entry(nil), b.Entries...)
		c.Blocks[i] = &nb
	}
	return c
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

func (d *Document) index(b *Block) int {
	for i, x := range d.Blocks {
		if x == b {
			return i
		}
	}
	return -1
}

// InsertAfter inserts a new record after block `after`, separated by a blank
// line. If after is nil, the record is appended at the end of the document.
func (d *Document) InsertAfter(after *Block, rec *Block) {
	blank := &Block{Kind: KindBlank, Raw: d.LE}
	if after == nil {
		if len(d.Blocks) == 0 {
			d.Blocks = []*Block{rec}
			return
		}
		lastBlank := d.Blocks[len(d.Blocks)-1].Kind == KindBlank
		if lastBlank {
			d.Blocks = append(d.Blocks, rec)
		} else {
			d.Blocks = append(d.Blocks, blank, rec)
		}
		return
	}
	i := d.index(after)
	rest := append([]*Block{blank, rec}, d.Blocks[i+1:]...)
	d.Blocks = append(d.Blocks[:i+1], rest...)
}

// Remove deletes a record block and one adjacent blank separator.
func (d *Document) Remove(b *Block) {
	i := d.index(b)
	if i < 0 {
		return
	}
	lo, hi := i, i+1
	if i > 0 && d.Blocks[i-1].Kind == KindBlank {
		lo = i - 1
	} else if hi < len(d.Blocks) && d.Blocks[hi].Kind == KindBlank {
		hi++
	}
	d.Blocks = append(d.Blocks[:lo], d.Blocks[hi:]...)
}

// AppendDescriptor adds a new "%rec: name" descriptor at the end.
func (d *Document) AppendDescriptor(name string) *Block {
	desc := &Block{Kind: KindDescriptor, Dirty: true, Entries: []Entry{{Field: Field{Name: "%rec", Value: name}}}}
	d.InsertAfter(nil, desc)
	return desc
}
