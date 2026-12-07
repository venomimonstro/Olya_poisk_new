package rankprofile

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func TestRefreshNeutralOnFailure(t *testing.T) {
	d := fixture()
	p, err := New(d)
	if err != nil {
		t.Fatal(err)
	}
	s := NewStore(p)
	if s.Current() != p {
		t.Fatal("initial")
	}
	if err := s.Refresh(func() (*Profile, error) { return p, errors.New("bad file") }); err == nil || s.Current() != nil {
		t.Fatal("failure retained old profile")
	}
	if err := s.Refresh(func() (*Profile, error) { return nil, nil }); err == nil || s.Current() != nil {
		t.Fatal("nil load accepted")
	}
	if err := s.Refresh(func() (*Profile, error) { return p, nil }); err != nil || s.Current() != p || s.Current().Active(d.Version, d.ObservedAt.Add(Lifetime)) {
		t.Fatal("refresh extended expiry")
	}
}

func TestRefreshLoopTransitions(t *testing.T) {
	p, err := New(fixture())
	if err != nil {
		t.Fatal(err)
	}
	s := NewStore(p)
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	calls := 0
	var states []bool
	err = s.run(ctx, time.Millisecond, func() (*Profile, error) {
		calls++
		if calls <= 2 {
			return nil, ErrInvalid
		}
		return p, nil
	}, func(bad bool) {
		states = append(states, bad)
		if !bad {
			cancel()
		}
	})
	if err != nil || calls != 3 || len(states) != 2 || !states[0] || states[1] || s.Current() != p {
		t.Fatal(err, calls, states)
	}
}

func TestConcurrentProfileReaders(t *testing.T) {
	p, err := New(fixture())
	if err != nil {
		t.Fatal(err)
	}
	s := NewStore(p)
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 1000; j++ {
				v := s.Current().Multiplier("good.example")
				if v != 1 && v != 1.03 {
					t.Error(v)
				}
			}
		}()
	}
	for i := 0; i < 1000; i++ {
		_ = s.Refresh(func() (*Profile, error) {
			if i%2 == 0 {
				return nil, ErrInvalid
			}
			return p, nil
		})
	}
	wg.Wait()
}

func TestInstallAtomicProfile(t *testing.T) {
	dir := t.TempDir()
	if err := os.Chmod(dir, 0750); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "profile.json")
	d := fixture()
	if err := Install(path, d); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0640 {
		t.Fatal(info, err)
	}
	old, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	bad := d
	bad.ObservedAt = d.ObservedAt.Add(-2 * Lifetime)
	if err = Install(path, bad); err == nil {
		t.Fatal("expired installed")
	}
	got, err := os.ReadFile(path)
	if err != nil || string(got) != string(old) {
		t.Fatal("old profile lost", err)
	}
	d.Version++
	if err = Install(path, d); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	p, err := Decode(f)
	if err != nil || !p.Active(d.Version, time.Now()) {
		t.Fatal(p, err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 {
		t.Fatal(entries, err)
	}
}

func TestInstallRejectsUnsafePaths(t *testing.T) {
	d := fixture()
	dir := t.TempDir()
	path := filepath.Join(dir, "profile.json")
	if err := os.Chmod(dir, 0777); err != nil {
		t.Fatal(err)
	}
	if err := Install(path, d); err == nil {
		t.Fatal("writable directory")
	}
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(dir, "target"), path); err != nil {
		t.Fatal(err)
	}
	if err := Install(path, d); err == nil {
		t.Fatal("symlink accepted")
	}
	if err := Install("relative.json", d); err == nil {
		t.Fatal("relative path accepted")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("old"), 0666); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0666); err != nil {
		t.Fatal(err)
	}
	if err := Install(path, d); err == nil {
		t.Fatal("unsafe existing file")
	}
}
