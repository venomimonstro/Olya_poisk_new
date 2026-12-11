package fetch

import "errors"

// ErrOriginUnavailable indicates an unsuccessful fetch-agent response.
// It is a scheduling signal only: never proof of robots permission,
// a missing page, or an indexing restriction.
var ErrOriginUnavailable = errors.New("origin fetch failed")
