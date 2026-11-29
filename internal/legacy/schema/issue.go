package schema

import (
	"fmt"
	"strings"
)

// Issue is a validation problem.
type Issue struct {
	Line    int
	Type    string
	Record  string // key value, or "" for descriptor/set-level issues
	Field   string
	Rule    string
	Msg     string
	Warning bool
	ident   string // stable identity of the record (independent of line numbers)
}

func (i Issue) String() string {
	var sb strings.Builder
	if i.Warning {
		sb.WriteString("warning: ")
	}
	if i.Line > 0 {
		fmt.Fprintf(&sb, "line %d: ", i.Line)
	}
	if i.Type != "" {
		sb.WriteString(i.Type)
		if i.Record != "" {
			sb.WriteString(" " + i.Record)
		}
		sb.WriteString(": ")
	} else if i.Record != "" {
		sb.WriteString("record " + i.Record + ": ")
	}
	if i.Field != "" {
		sb.WriteString("field " + i.Field + ": ")
	}
	sb.WriteString(i.Msg)
	return sb.String()
}
