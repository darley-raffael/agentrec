package agent

import (
	"strings"
	"testing"
	"time"

	"github.com/darley-raffael/agentrec/internal/arec"
	"github.com/darley-raffael/agentrec/internal/schema"
)

func TestStampAndActive(t *testing.T) { // RN-29 to RN-31
	d, err := arec.Parse([]byte("%agentrec 1\n%key Id\n\n%field Id line\n%field Until datetime\n  role: expires\n%field Sub ref\n  record: f.arec\n  role: supersedes\n\n" +
		"Id: a\nUntil: 2026-01-01T00:00:00Z\n\nId: b\nSub: c\n\nId: c\n\nId: d\nUntil: 2026-01-01\n\nId: e\nSub: d\nUntil: 2026-02-01T00:00:00Z\n"))
	if err != nil {
		t.Fatal(err)
	}
	s := schema.Compile(d, "f.arec")
	recs := d.Records()
	now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.FixedZone("", -3*3600))
	var ids []string
	for _, r := range Active(s, recs, now, false, false) {
		v, _ := r.Get("Id")
		ids = append(ids, v)
	}
	// a expired; c superseded; d has no zone (invalid, reported by validate) so it is kept,
	// and its replacement e has expired, so d is visible again
	if len(ids) != 2 || ids[0] != "b" || ids[1] != "d" {
		t.Fatalf("active = %v", ids)
	}
	r := recs[2]
	Stamp(r, "agent:x", now, true)
	Stamp(r, "agent:y", now.Add(time.Hour), false)
	Stamp(r, "agent:z", now.Add(2*time.Hour), false)
	c, _ := r.GetMeta("created")
	u, _ := r.GetMeta("updated")
	if len(r.Meta) != 2 || c.By != "agent:x" || c.At != "2026-06-01T12:00:00-03:00" || u.By != "agent:z" || u.At != "2026-06-01T14:00:00-03:00" {
		t.Fatalf("%+v", r.Meta)
	}
	if got := string(d.Bytes()); !contains(got, "Id: c\n@created: 2026-06-01T12:00:00-03:00 agent:x\n@updated: 2026-06-01T14:00:00-03:00 agent:z\n") {
		t.Fatalf("%s", got)
	}
}

func contains(s, sub string) bool { return strings.Contains(s, sub) }
