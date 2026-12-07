package runtimecfg

import (
	"bytes"

	"github.com/venomimonstro/Olya_poisk_new/internal/rankprofile"
)

// ReadRankProfile loads an explicitly selected private operator file using
// the existing regular-file and permission checks. No remote URL is accepted.
func ReadRankProfile(path string) (*rankprofile.Profile, error) {
	raw, err := readFile(path, rankprofile.MaxBytes, true)
	if err != nil {
		return nil, err
	}
	return rankprofile.Decode(bytes.NewReader(raw))
}
