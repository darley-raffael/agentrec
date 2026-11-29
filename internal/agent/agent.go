// Package agent implements the agent-specific features: provenance,
// expiration and supersession (formato-proprio RN-29 to RN-33).
package agent

import (
	"time"

	"github.com/darley-raffael/agentrec/internal/arec"
	"github.com/darley-raffael/agentrec/internal/schema"
)

// TimeFormat is used for provenance timestamps (RFC 3339 with zone).
const TimeFormat = time.RFC3339

// Stamp records who changed a record and when: @created for a new record,
// @updated otherwise.
func Stamp(r *arec.Block, actor string, now time.Time, created bool) {
	name := "updated"
	if created {
		name = "created"
	}
	r.SetMeta(name, now.Format(TimeFormat), actor)
}

// Expired reports whether a record's expiration (role expires) is in the
// past.
func Expired(s *schema.Schema, r *arec.Block, now time.Time) bool {
	if s.Expires == "" {
		return false
	}
	v, ok := r.Get(s.Expires)
	if !ok {
		return false
	}
	t, ok := schema.ParseDateTime(v)
	return ok && !t.After(now)
}

// Superseded returns the keys of records superseded by another record.
func Superseded(s *schema.Schema, recs []*arec.Block) map[string]bool {
	out := map[string]bool{}
	if s.Key == "" || s.Supersedes == "" {
		return out
	}
	for _, r := range recs {
		for _, v := range s.Values(r, s.Supersedes) {
			out[s.KeyNorm(v)] = true
		}
	}
	return out
}

// Active filters out expired and superseded records unless asked to keep them.
func Active(s *schema.Schema, recs []*arec.Block, now time.Time, inclExpired, inclSuperseded bool) []*arec.Block {
	sup := map[string]bool{}
	if !inclSuperseded {
		// a replacement that has expired no longer hides the record it replaced
		var live []*arec.Block
		for _, r := range recs {
			if inclExpired || !Expired(s, r, now) {
				live = append(live, r)
			}
		}
		sup = Superseded(s, live)
	}
	var out []*arec.Block
	for _, r := range recs {
		if !inclExpired && Expired(s, r, now) {
			continue
		}
		if k, ok := r.Get(s.Key); ok && s.Key != "" && sup[s.KeyNorm(k)] {
			continue
		}
		out = append(out, r)
	}
	return out
}
