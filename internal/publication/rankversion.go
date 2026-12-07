package publication

import "time"

// RankVersion exposes a fresh publication version for optional ranking
// hints. It does not authorize any document and cannot replace Check.
func (r *Registry) RankVersion() (int64, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.version, r.valid && fresh(r.observed, time.Now())
}
