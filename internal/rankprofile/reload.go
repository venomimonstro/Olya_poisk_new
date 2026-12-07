package rankprofile

import (
	"context"
	"errors"
	"sync/atomic"
	"time"
)

const ReloadInterval = 30 * time.Second

// Store atomically swaps complete immutable profiles. It never grants access.
// A single refresh loop owns updates; requests only load the pointer.
type Store struct {
	current atomic.Pointer[Profile]
}

func NewStore(initial *Profile) *Store {
	s := &Store{}
	s.current.Store(initial)
	return s
}

func (s *Store) Current() *Profile {
	if s == nil {
		return nil
	}
	return s.current.Load()
}

// Refresh clears the optional signal on any load failure. The original
// profile's observation time is preserved; rereading never extends freshness.
func (s *Store) Refresh(load func() (*Profile, error)) error {
	if load == nil {
		s.current.Store(nil)
		return ErrInvalid
	}
	p, err := load()
	if err != nil || p == nil {
		s.current.Store(nil)
		if err != nil {
			return err
		}
		return ErrInvalid
	}
	s.current.Store(p)
	return nil
}

// RunRefresh is optional and cannot stop search on a bad ranking file.
// report receives only transitions into or out of a load failure, not paths
// or file contents. Cancellation joins the loop through the service group.
func (s *Store) RunRefresh(ctx context.Context, load func() (*Profile, error), report func(bool)) error {
	return s.run(ctx, ReloadInterval, load, report)
}

func (s *Store) run(ctx context.Context, interval time.Duration, load func() (*Profile, error), report func(bool)) error {
	if s == nil || load == nil || interval <= 0 {
		return errors.New("invalid SiteRank refresh loop")
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	failed := false
	for {
		if ctx.Err() != nil {
			return nil
		}
		bad := s.Refresh(load) != nil
		if bad != failed && report != nil {
			report(bad)
		}
		failed = bad
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		}
	}
}
