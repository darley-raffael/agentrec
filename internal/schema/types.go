package schema

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// Kinds are the field types of the format (formato-proprio RN-18).
var Kinds = []string{"text", "line", "int", "decimal", "bool", "date", "datetime", "email", "uuid", "enum", "ref"}

func knownKind(k string) bool {
	for _, x := range Kinds {
		if x == k {
			return true
		}
	}
	return false
}

// Type is the type of a field (of each item, for lists).
type Type struct {
	Kind   string
	Values []EnumValue // enum
}

// EnumValue is one value of an enum, with its documentation.
type EnumValue struct {
	Value, Doc string
	Line       int
}

// Has reports whether v is a value of the enum (compared in NFC, RN-16).
func (t *Type) Has(v string) bool {
	v = NFC(v)
	for _, e := range t.Values {
		if e.Value == v {
			return true
		}
	}
	return false
}

// EnumValues lists the values of an enum.
func (t *Type) EnumValues() []string {
	out := make([]string, len(t.Values))
	for i, e := range t.Values {
		out[i] = e.Value
	}
	return out
}

// NFC normalizes text to Unicode NFC (formato-proprio D-7).
func NFC(s string) string { return norm.NFC.String(s) }

// ValidEnumValue reports whether v can be an enum value: letters (any
// script), digits, '-' and '_' (RN-16).
func ValidEnumValue(v string) bool {
	if v == "" {
		return false
	}
	for _, r := range v {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && !unicode.Is(unicode.Mn, r) && r != '-' && r != '_' {
			return false
		}
	}
	return true
}

var (
	intRe     = regexp.MustCompile(`^[+-]?[0-9]+$`)
	decimalRe = regexp.MustCompile(`^[+-]?([0-9]+(\.[0-9]*)?|\.[0-9]+)$`)
	emailRe   = regexp.MustCompile(`^[^@\s]+@[^@\s]+\.[^@\s]+$`)
	uuidRe    = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
)

// ParseInt parses a decimal integer with an optional sign.
func ParseInt(s string) (int64, bool) {
	if !intRe.MatchString(s) {
		return 0, false
	}
	n, err := strconv.ParseInt(strings.TrimPrefix(s, "+"), 10, 64)
	return n, err == nil
}

// ParseDecimal parses a number written with a point (an integer is also a
// decimal). No exponent, Inf or NaN.
func ParseDecimal(s string) (float64, bool) {
	if !decimalRe.MatchString(s) {
		return 0, false
	}
	f, err := strconv.ParseFloat(s, 64)
	return f, err == nil
}

// CommaDecimal turns a decimal written with a comma ("72,6") into the stored
// form ("72.6"); other values are returned unchanged (RN-19).
func CommaDecimal(s string) string {
	if strings.Count(s, ",") != 1 || strings.Contains(s, ".") {
		return s
	}
	if c := strings.Replace(s, ",", ".", 1); decimalRe.MatchString(c) {
		return c
	}
	return s
}

// ParseBool parses true or false.
func ParseBool(s string) (bool, bool) {
	switch s {
	case "true":
		return true, true
	case "false":
		return false, true
	}
	return false, false
}

// ParseDate parses a date: YYYY-MM-DD.
func ParseDate(s string) (time.Time, bool) {
	if len(s) != 10 {
		return time.Time{}, false
	}
	t, err := time.Parse("2006-01-02", s)
	return t, err == nil
}

// ParseDateTime parses a date and time with time zone (RFC 3339).
func ParseDateTime(s string) (time.Time, bool) {
	if len(s) < 20 || (s[10] != 'T' && s[10] != 't') {
		return time.Time{}, false
	}
	t, err := time.Parse(time.RFC3339Nano, s)
	return t, err == nil
}

// ParseTime parses a date or a date and time, for comparisons between dates
// (filters, sort, nearest): a date is midnight UTC.
func ParseTime(s string) (time.Time, bool) {
	if t, ok := ParseDate(s); ok {
		return t, true
	}
	return ParseDateTime(s)
}

// Check validates one value. It returns an error message, empty when valid.
func (t *Type) Check(v string) string {
	switch t.Kind {
	case "line":
		if strings.Contains(v, "\n") {
			return "value must be a single line"
		}
	case "int":
		if _, ok := ParseInt(v); !ok {
			return fmt.Sprintf("%q is not an integer", v)
		}
	case "decimal":
		if _, ok := ParseDecimal(v); !ok {
			return fmt.Sprintf("%q is not a number (use a point: 72.6)", v)
		}
	case "bool":
		if _, ok := ParseBool(v); !ok {
			return fmt.Sprintf("%q is not a boolean; use true or false", v)
		}
	case "date":
		if _, ok := ParseDate(v); !ok {
			return fmt.Sprintf("%q is not a date; use YYYY-MM-DD, e.g. 2026-12-31", v)
		}
	case "datetime":
		if _, ok := ParseDateTime(v); !ok {
			return fmt.Sprintf("%q is not a date and time with time zone; use e.g. 2026-12-31T23:59:00-03:00", v)
		}
	case "email":
		if !emailRe.MatchString(v) {
			return fmt.Sprintf("%q is not an email address", v)
		}
	case "uuid":
		if !uuidRe.MatchString(v) {
			return fmt.Sprintf("%q is not a UUID", v)
		}
	case "enum":
		if !t.Has(v) {
			return fmt.Sprintf("%q is not allowed; allowed: %s", v, strings.Join(t.EnumValues(), ", "))
		}
	case "ref":
		if strings.Contains(v, "\n") {
			return "a reference must be a single line"
		}
	}
	return ""
}

// Numeric reports whether values of the type compare as numbers.
func (t *Type) Numeric() bool { return t.Kind == "int" || t.Kind == "decimal" }

// Temporal reports whether values of the type compare as dates.
func (t *Type) Temporal() bool { return t.Kind == "date" || t.Kind == "datetime" }
