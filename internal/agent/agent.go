// Package agent implements the agent-specific features: provenance,
// expiration and supersession (RN-22..26, RN-32).
package agent

import (
	"time"

	"github.com/darley-raffael/agentrec/internal/rec"
	"github.com/darley-raffael/agentrec/internal/schema"
)

// TimeFormat is used for provenance timestamps (RFC 3339 with zone).
const TimeFormat = time.RFC3339

// Stamp records who changed a record and when. created=true stamps the
// creation fields; otherwise the update fields.
func Stamp(s *schema.Schema, r *rec.Block, actor string, now time.Time, created bool) {
	tail := s.Agent.Provenance()
	by, at := s.Agent.UpdatedBy, s.Agent.UpdatedAt
	if created {
		by, at = s.Agent.CreatedBy, s.Agent.CreatedAt
	}
	r.Set(by, []string{actor}, tail)
	r.Set(at, []string{now.Format(TimeFormat)}, tail)
}

// Expired reports whether a record's expiration is in the past.
func Expired(s *schema.Schema, r *rec.Block, now time.Time) bool {
	v, ok := r.Get(s.Agent.Expires)
	if !ok {
		return false
	}
	t, zone, ok := schema.ParseDate(v)
	return ok && zone && !t.After(now)
}

// Superseded returns the keys of records superseded by another record of the
// same set.
func Superseded(s *schema.Schema, recs []*rec.Block) map[string]bool {
	out := map[string]bool{}
	if s.Key == "" {
		return out
	}
	for _, r := range recs {
		for _, v := range s.Values(r, s.Agent.Supersedes) {
			out[s.KeyNorm(v)] = true
		}
	}
	return out
}

// Active filters out expired and superseded records unless asked to keep them.
func Active(s *schema.Schema, recs []*rec.Block, now time.Time, inclExpired, inclSuperseded bool) []*rec.Block {
	sup := map[string]bool{}
	if !inclSuperseded {
		// a replacement that has expired no longer hides the record it replaced
		var live []*rec.Block
		for _, r := range recs {
			if inclExpired || !Expired(s, r, now) {
				live = append(live, r)
			}
		}
		sup = Superseded(s, live)
	}
	var out []*rec.Block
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
