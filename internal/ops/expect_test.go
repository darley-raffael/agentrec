package ops

import (
	"errors"
	"testing"

	"github.com/darley-raffael/agentrec/internal/query"
)

func intp(n int) *int { return &n }

func TestExpect(t *testing.T) { // escritas-e-esquema RN-1, RN-2
	d := doc(t, tasks)
	before := string(d.Bytes())
	// CA-1: optimistic lock fails -> conflict, nothing written
	_, err := Update(d, Request{Where: []query.Cond{w("Id", "eq", "t1"), w("Status", "eq", "done")}, Set: map[string]any{"Status": "doing"}, Expect: intp(1)}, env())
	mustErr(t, err, "expected 1 record(s) to change, 0 matched; nothing was written")
	var oe *Error
	if !errors.As(err, &oe) || oe.Code != CodeConflict {
		t.Fatalf("want conflict code, got %v", err)
	}
	if string(d.Bytes()) != before {
		t.Fatal("document changed")
	}
	if out, err := Update(d, Request{Where: []query.Cond{w("Id", "eq", "t1"), w("Status", "eq", "pending")}, Set: map[string]any{"Status": "doing"}, Expect: intp(1)}, env()); err != nil || out != "1 record updated: t1" {
		t.Fatalf("%q %v", out, err)
	}
	// CA-2: delete with a different count deletes nothing
	before = string(d.Bytes())
	_, err = Delete(d, Request{Where: []query.Cond{w("Id", "present", nil)}, Expect: intp(1)}, env())
	mustErr(t, err, "expected 1 record(s) to change, 2 matched")
	if string(d.Bytes()) != before {
		t.Fatal("delete changed the document")
	}
	// expect 0: confirms nothing matches
	if _, err := Delete(d, Request{Where: []query.Cond{w("Id", "eq", "zz")}, Expect: intp(0)}, env()); err != nil {
		t.Fatal(err)
	}
	_, err = Delete(d, Request{Where: []query.Cond{w("Id", "eq", "t1")}, Expect: intp(-1)}, env())
	mustErr(t, err, "expect must be 0 or more")
	// CA-4: without expect, 0 updated is fine
	if out, err := Update(d, Request{Where: []query.Cond{w("Id", "eq", "zz")}, Set: map[string]any{"Status": "done"}}, env()); err != nil || out != "0 records updated" {
		t.Fatalf("%q %v", out, err)
	}
}

func TestExpectHidden(t *testing.T) {
	d := doc(t, "%agentrec 1\n%type F\n%key Id\n\n%field Id line\n%field S line\n%field Expires datetime\n  role: expires\n\nId: a\nS: x\nExpires: 2020-01-01T00:00:00Z\n\nId: b\nS: x\n")
	_, err := Update(d, Request{Where: []query.Cond{w("S", "eq", "x")}, Set: map[string]any{"S": "y"}, Expect: intp(2)}, env())
	mustErr(t, err, "expected 2 record(s) to change, 1 matched; nothing was written (1 more matching records are expired or superseded")
}
