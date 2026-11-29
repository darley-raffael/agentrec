package arec

import (
	"fmt"
	"strings"
)

// Bytes serializes the document.
func (d *Document) Bytes() []byte {
	var sb strings.Builder
	if d.BOM {
		sb.WriteString("\ufeff")
	}
	for _, b := range d.Blocks {
		out := b.Raw
		if b.Dirty {
			out = b.Canonical(d.LE)
		}
		if out == "" {
			continue
		}
		if s := sb.String(); s != "" && s != "\ufeff" && !strings.HasSuffix(s, "\n") {
			sb.WriteString(d.LE)
		}
		sb.WriteString(out)
	}
	return []byte(sb.String())
}

// needsBlock reports whether a value must be written as "name: |": text
// over several lines, or the value "|" itself. Blanks at the ends survive
// the one-line form ("name:  x" is " x").
func needsBlock(v string) bool { return strings.Contains(v, "\n") || v == "|" }

// Canonical renders a block in canonical form (formato-proprio RN-34):
// one line per field, text over several lines as a "|" block, lists as "- item" lines, provenance last.
func (b *Block) Canonical(le string) string {
	var sb strings.Builder
	switch b.Kind {
	case KindBlank:
		return le
	case KindHeader:
		if b.Parts == nil {
			for _, n := range b.Nodes {
				writeNode(&sb, n, "", le, 0)
			}
			return sb.String()
		}
		for _, p := range b.Parts {
			if s := sb.String(); s != "" && !strings.HasSuffix(s, "\n") {
				sb.WriteString(le) // the last line of the file may have no line ending
			}
			switch {
			case p.Directive < 0:
				sb.WriteString(p.Raw)
			case p.Dirty || p.Raw == "":
				writeNode(&sb, b.Nodes[p.Directive], "", le, 0)
			default:
				sb.WriteString(p.Raw)
			}
		}
		return sb.String()
	}
	for _, e := range b.Entries {
		if e.IsComment {
			sb.WriteString(e.Comment + le)
			continue
		}
		f := e.Field
		switch {
		case f.List:
			sb.WriteString(f.Name + ":" + le)
			for _, it := range f.Items {
				if it == "" {
					sb.WriteString("  -" + le)
				} else {
					sb.WriteString("  - " + it + le)
				}
			}
		case needsBlock(f.Value):
			sb.WriteString(f.Name + ": |" + le)
			for l := range strings.SplitSeq(f.Value, "\n") {
				if l == "" {
					sb.WriteString(le)
				} else {
					sb.WriteString("  " + l + le)
				}
			}
		case f.Value == "":
			sb.WriteString(f.Name + ":" + le)
		default:
			sb.WriteString(f.Name + ": " + f.Value + le)
		}
	}
	for _, m := range b.Meta {
		line := "@" + m.Name + ": " + m.At
		if m.By != "" {
			line += " " + m.By
		}
		sb.WriteString(line + le)
	}
	return sb.String()
}

// writeNode writes a directive (depth 0), a property (depth 1, always
// "name:" even when empty) or a nested item such as an enum value (depth 2,
// "name" alone when it has no value). A value over several lines, or the
// value "|", is written as a "|" block.
func writeNode(sb *strings.Builder, n Node, indent, le string, depth int) {
	line := indent + n.Name
	switch {
	case depth == 0:
		if n.Value != "" {
			line += " " + n.Value
		}
	case needsBlock(n.Value):
		sb.WriteString(line + ": |" + le)
		for l := range strings.SplitSeq(n.Value, "\n") {
			if l == "" {
				sb.WriteString(le)
			} else {
				sb.WriteString(indent + "  " + l + le)
			}
		}
		return
	case n.Value != "":
		line += ": " + n.Value
	case len(n.Children) > 0 || depth == 1 || n.Name == "":
		line += ":"
	}
	sb.WriteString(line + le)
	for _, c := range n.Children {
		writeNode(sb, c, indent+"  ", le, depth+1)
	}
}

// CheckValue reports whether a field value can be written so that it reads
// back identically.
func CheckValue(v string) error {
	if strings.Contains(v, "\r") {
		return fmt.Errorf("value contains a carriage return (\\r)")
	}
	if i := strings.LastIndexByte(v, '\n'); i >= 0 && strings.TrimSpace(v[i+1:]) == "" {
		return fmt.Errorf("text over several lines cannot end with an empty line")
	}
	return nil
}

// CheckItem reports whether a list item can be written: one line only.
func CheckItem(v string) error {
	if strings.ContainsAny(v, "\r\n") {
		return fmt.Errorf("a list item cannot contain a line break")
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

func (b *Block) find(name string) int {
	for i, e := range b.Entries {
		if !e.IsComment && e.Field.Name == name {
			return i
		}
	}
	return -1
}

// Field returns a field of the block.
func (b *Block) Field(name string) (Field, bool) {
	if i := b.find(name); i >= 0 {
		return b.Entries[i].Field, true
	}
	return Field{}, false
}

// Get returns the value of a field (the first item of a list).
func (b *Block) Get(name string) (string, bool) {
	f, ok := b.Field(name)
	if !ok {
		return "", false
	}
	if f.List {
		if len(f.Items) == 0 {
			return "", false
		}
		return f.Items[0], true
	}
	return f.Value, true
}

// GetAll returns the values of a field: the items of a list or the value.
func (b *Block) GetAll(name string) []string {
	f, ok := b.Field(name)
	if !ok {
		return nil
	}
	return f.Values()
}

// FieldLine returns the original line of a field, or the block line.
func (b *Block) FieldLine(name string) int {
	if i := b.find(name); i >= 0 && b.Entries[i].Line > 0 {
		return b.Entries[i].Line
	}
	return b.Line
}

// ItemLine returns the original line of the n-th value of a field (the item
// of a list), or the line of the field.
func (b *Block) ItemLine(name string, n int) int {
	if i := b.find(name); i >= 0 {
		if e := b.Entries[i]; n < len(e.ItemLines) && e.ItemLines[n] > 0 {
			return e.ItemLines[n]
		}
	}
	return b.FieldLine(name)
}

// insertPos returns where a new field goes (formato-proprio D-5): after the
// last field of the record declared before it, or before the first field;
// fields not in order go at the end.
func (b *Block) insertPos(name string, order []string) int {
	idx := map[string]int{}
	for i, n := range order {
		idx[n] = i
	}
	mine, ok := idx[name]
	if !ok {
		return len(b.Entries)
	}
	pos, firstField := -1, -1
	for i, e := range b.Entries {
		if e.IsComment {
			continue
		}
		if firstField < 0 {
			firstField = i
		}
		if j, ok := idx[e.Field.Name]; ok && j < mine {
			pos = i + 1
		}
	}
	switch {
	case pos >= 0:
		return pos
	case firstField >= 0:
		return firstField
	}
	return len(b.Entries)
}

// Set replaces a field. With list, values are the items of a list;
// otherwise values must have one value. No values removes the field. An
// existing field keeps its position; a new one goes by order (the declared
// field order).
func (b *Block) Set(name string, values []string, list bool, order []string) {
	i := b.find(name)
	if len(values) == 0 {
		if i >= 0 {
			b.Entries = append(b.Entries[:i:i], b.Entries[i+1:]...)
			b.Dirty = true
		}
		return
	}
	f := Field{Name: name, List: list}
	if list {
		f.Items = append([]string(nil), values...)
	} else {
		f.Value = values[0]
	}
	if i >= 0 {
		b.Entries[i] = Entry{Field: f, Line: b.Entries[i].Line}
	} else {
		pos := b.insertPos(name, order)
		b.Entries = append(b.Entries[:pos:pos], append([]Entry{{Field: f}}, b.Entries[pos:]...)...)
	}
	b.Dirty = true
}

// Append adds items to a list field, creating it when missing.
func (b *Block) Append(name string, values []string, order []string) {
	f, ok := b.Field(name)
	if !ok {
		b.Set(name, values, true, order)
		return
	}
	items := append(append([]string(nil), f.Values()...), values...)
	b.Set(name, items, true, order)
}

// GetMeta returns a provenance line of the record.
func (b *Block) GetMeta(name string) (Meta, bool) {
	for _, m := range b.Meta {
		if m.Name == name {
			return m, true
		}
	}
	return Meta{}, false
}

// SetMeta sets a provenance line, keeping the canonical order.
func (b *Block) SetMeta(name, at, by string) {
	var out []Meta
	for _, n := range MetaNames {
		if n == name {
			out = append(out, Meta{Name: name, At: at, By: by})
		} else if m, ok := b.GetMeta(n); ok {
			out = append(out, m)
		}
	}
	b.Meta = out
	b.Dirty = true
}

// Clone returns a deep copy of the document.
func (d *Document) Clone() *Document {
	c := &Document{BOM: d.BOM, Version: d.Version, LE: d.LE, Blocks: make([]*Block, len(d.Blocks)), Issues: d.Issues}
	for i, b := range d.Blocks {
		nb := *b
		nb.Entries = append([]Entry(nil), b.Entries...)
		nb.Meta = append([]Meta(nil), b.Meta...)
		if b.Nodes != nil {
			nb.Nodes = make([]Node, len(b.Nodes))
			for j, n := range b.Nodes {
				nb.Nodes[j] = cloneNode(n)
			}
		}
		nb.Parts = append([]Part(nil), b.Parts...)
		c.Blocks[i] = &nb
	}
	return c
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
		if d.Blocks[len(d.Blocks)-1].Kind == KindBlank {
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
