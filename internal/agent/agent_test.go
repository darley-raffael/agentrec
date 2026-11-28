package agent

import (
	"testing"
	"time"

	"github.com/darley-raffael/agentrec/internal/rec"
	"github.com/darley-raffael/agentrec/internal/schema"
)

func TestStampAndActive(t *testing.T) {
	d, _ := rec.Parse([]byte("%rec: F\n%key: Id\n%agentrec_expires: Until\n\nId: a\nUntil: 2026-01-01T00:00:00Z\n\nId: b\nSupersedes: c\n\nId: c\n\nId: d\nUntil: 2026-01-01\n"))
	set := d.Sets()[0]
	s := schema.Compile(set)
	now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.FixedZone("", -3*3600))
	var ids []string
	for _, r := range Active(s, set.Records, now, false, false) {
		v, _ := r.Get("Id")
		ids = append(ids, v)
	}
	// a expired; c superseded; d has no zone (invalid, reported by validate) so it is kept
	if len(ids) != 2 || ids[0] != "b" || ids[1] != "d" {
		t.Fatalf("active = %v", ids)
	}
	r := set.Records[2]
	Stamp(s, r, "agent:x", now, true)
	Stamp(s, r, "agent:y", now.Add(time.Hour), false)
	got := r.Fields()
	want := []rec.Field{{Name: "Id", Value: "c"}, {Name: "Created_by", Value: "agent:x"},
		{Name: "Created_at", Value: "2026-06-01T12:00:00-03:00"}, {Name: "Updated_by", Value: "agent:y"},
		{Name: "Updated_at", Value: "2026-06-01T13:00:00-03:00"}}
	if len(got) != len(want) {
		t.Fatalf("%v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("field %d: %v", i, got[i])
		}
	}
}
