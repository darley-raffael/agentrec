package schema

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/darley-raffael/agentrec/internal/legacy/rec"
)

// Type is a compiled %type / %typedef description.
type Type struct {
	Kind     string // int, real, range, bool, date, enum, line, size, regexp, email, uuid, field, rec
	Min, Max int64  // range
	Enum     []string
	Size     int            // size
	Re       *regexp.Regexp // regexp (nil when not supported by RE2)
	ReSrc    string
	Ref      string // rec: referenced type
	Desc     string // original description
}

// Describe returns a short human/LLM-readable description of the type.
func (t *Type) Describe() string {
	switch t.Kind {
	case "enum":
		return "enum: " + strings.Join(t.Enum, ", ")
	case "range":
		return fmt.Sprintf("int %d..%d", t.Min, t.Max)
	case "size":
		return fmt.Sprintf("line, max %d chars", t.Size)
	case "regexp":
		return "text matching /" + t.ReSrc + "/"
	case "rec":
		return "reference to " + t.Ref
	}
	return t.Kind
}

var simpleKinds = map[string]bool{"int": true, "real": true, "bool": true, "date": true, "line": true,
	"email": true, "uuid": true, "field": true}

// parseType compiles a type description. lookup resolves typedef names.
func parseType(desc string, lookup func(string) (*Type, error)) (*Type, error) {
	desc = strings.TrimSpace(desc)
	words := strings.Fields(desc)
	if len(words) == 0 {
		return nil, fmt.Errorf("empty type description")
	}
	kind, rest := words[0], strings.TrimSpace(strings.TrimPrefix(desc, words[0]))
	t := &Type{Kind: kind, Desc: desc}
	switch {
	case simpleKinds[kind]:
		return t, nil
	case kind == "range":
		args := strings.Fields(rest)
		if len(args) == 1 {
			args = []string{"0", args[0]}
		}
		if len(args) != 2 {
			return nil, fmt.Errorf("range needs 1 or 2 bounds")
		}
		var err error
		if t.Min, err = rangeBound(args[0], math.MinInt64); err != nil {
			return nil, err
		}
		if t.Max, err = rangeBound(args[1], math.MaxInt64); err != nil {
			return nil, err
		}
		return t, nil
	case kind == "enum":
		// enum values may carry (comments) in parentheses
		clean := regexp.MustCompile(`\([^)]*\)`).ReplaceAllString(rest, " ")
		t.Enum = strings.Fields(clean)
		if len(t.Enum) == 0 {
			return nil, fmt.Errorf("enum without values")
		}
		return t, nil
	case kind == "size":
		n, err := strconv.Atoi(strings.TrimSpace(rest))
		if err != nil || n < 0 {
			return nil, fmt.Errorf("size needs a non-negative integer")
		}
		t.Size = n
		return t, nil
	case kind == "regexp":
		if len(rest) < 2 {
			return nil, fmt.Errorf("regexp needs a delimited pattern, e.g. /^[A-Z]+$/")
		}
		delim := rest[:1]
		end := strings.LastIndex(rest, delim)
		if end <= 0 {
			return nil, fmt.Errorf("regexp pattern is not closed with %q", delim)
		}
		t.ReSrc = rest[1:end]
		t.Re, _ = regexp.Compile(t.ReSrc) // nil => not supported by RE2 (plan D-11)
		return t, nil
	case kind == "rec":
		args := strings.Fields(rest)
		if len(args) != 1 || !rec.ValidFieldName(args[0]) {
			return nil, fmt.Errorf("rec needs the name of a record type")
		}
		t.Ref = args[0]
		return t, nil
	}
	if lookup != nil && len(words) == 1 {
		return lookup(kind)
	}
	return nil, fmt.Errorf("unknown type %q", kind)
}

func rangeBound(s string, def int64) (int64, error) {
	switch s {
	case "MIN":
		return math.MinInt64, nil
	case "MAX":
		return math.MaxInt64, nil
	}
	n, err := parseInt(s)
	if err != nil {
		return def, fmt.Errorf("invalid range bound %q", s)
	}
	return n, nil
}

func parseInt(s string) (int64, error) {
	s = strings.TrimSpace(s)
	neg := strings.HasPrefix(s, "-")
	body := strings.TrimPrefix(strings.TrimPrefix(s, "-"), "+")
	base := 10
	if strings.HasPrefix(body, "0x") || strings.HasPrefix(body, "0X") {
		base, body = 16, body[2:]
	}
	n, err := strconv.ParseInt(body, base, 64)
	if err != nil || body == "" {
		return 0, fmt.Errorf("not an integer")
	}
	if neg {
		n = -n
	}
	return n, nil
}

// ParseInt parses integers as GNU recutils does (decimal or 0x hex).
func ParseInt(s string) (int64, bool) {
	n, err := parseInt(s)
	return n, err == nil
}

// ParseReal parses a real number.
func ParseReal(s string) (float64, bool) {
	f, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	return f, err == nil
}

// ParseBool parses the boolean spellings accepted by GNU recutils.
func ParseBool(s string) (bool, bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "true", "yes", "1":
		return true, true
	case "false", "no", "0":
		return false, true
	}
	return false, false
}

var dateLayouts = []string{
	time.RFC3339Nano, "2006-01-02T15:04:05Z07:00", "2006-01-02T15:04Z07:00",
	"2006-01-02 15:04:05Z07:00", "2006-01-02T15:04:05", "2006-01-02 15:04:05",
	"2006-01-02T15:04", "2006-01-02",
}

// ParseDate parses ISO 8601 / RFC 3339 dates (plan D-10). hasZone reports
// whether the value carries an explicit time zone.
func ParseDate(s string) (t time.Time, hasZone bool, ok bool) {
	s = strings.TrimSpace(s)
	// fast reject: every accepted layout starts with YYYY-MM-DD
	if len(s) < 10 || s[4] != '-' || s[7] != '-' || s[0] < '0' || s[0] > '9' {
		return time.Time{}, false, false
	}
	for i, l := range dateLayouts {
		if v, err := time.Parse(l, s); err == nil {
			return v, i < 4, true
		}
	}
	return time.Time{}, false, false
}

var (
	emailRe = regexp.MustCompile(`^[^@\s]+@[^@\s]+\.[^@\s]+$`)
	uuidRe  = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
)

// Check validates a value. It returns an error message (empty when valid) and
// whether the problem is only a warning (value could not be checked).
func (t *Type) Check(v string) (msg string, warning bool) {
	switch t.Kind {
	case "int":
		if _, ok := ParseInt(v); !ok {
			return fmt.Sprintf("%q is not an integer", v), false
		}
	case "real":
		if _, ok := ParseReal(v); !ok {
			return fmt.Sprintf("%q is not a number", v), false
		}
	case "range":
		n, ok := ParseInt(v)
		if !ok {
			return fmt.Sprintf("%q is not an integer", v), false
		}
		if n < t.Min || n > t.Max {
			return fmt.Sprintf("%d is out of range %d..%d", n, t.Min, t.Max), false
		}
	case "bool":
		if _, ok := ParseBool(v); !ok {
			return fmt.Sprintf("%q is not a boolean; use true or false", v), false
		}
	case "date":
		if _, _, ok := ParseDate(v); !ok {
			return fmt.Sprintf("date %q not checked: agentrec understands ISO 8601 (e.g. 2026-12-31 or 2026-12-31T23:59:00-03:00)", v), true
		}
	case "enum":
		for _, e := range t.Enum {
			if v == e {
				return "", false
			}
		}
		return fmt.Sprintf("%q is not allowed; allowed: %s", v, strings.Join(t.Enum, ", ")), false
	case "line":
		if strings.Contains(v, "\n") {
			return "value must be a single line", false
		}
	case "size":
		if strings.Contains(v, "\n") {
			return "value must be a single line", false
		}
		if n := len([]rune(v)); n > t.Size {
			return fmt.Sprintf("value has %d characters; maximum is %d", n, t.Size), false
		}
	case "regexp":
		if t.Re == nil {
			return fmt.Sprintf("pattern /%s/ not checked: not supported by agentrec", t.ReSrc), true
		}
		if !t.Re.MatchString(v) {
			return fmt.Sprintf("%q does not match /%s/", v, t.ReSrc), false
		}
	case "email":
		if !emailRe.MatchString(v) {
			return fmt.Sprintf("%q is not an email address", v), false
		}
	case "uuid":
		if !uuidRe.MatchString(v) {
			return fmt.Sprintf("%q is not a UUID", v), false
		}
	case "field":
		if !rec.ValidFieldName(v) {
			return fmt.Sprintf("%q is not a valid field name", v), false
		}
	}
	return "", false
}

// Numeric reports whether values of the type compare as numbers.
func (t *Type) Numeric() bool { return t.Kind == "int" || t.Kind == "real" || t.Kind == "range" }
