package rankprofile

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"
)

// Install atomically replaces a profile in an operator-owned directory.
// The directory must not be writable by group/others; a setgid directory
// can supply a read-only service group. A single operator/timer owns writes.
func Install(path string, d Document) error {
	p, err := New(d)
	if err != nil || !p.Active(d.Version, time.Now()) {
		return ErrInvalid
	}
	if !filepath.IsAbs(path) || filepath.Clean(path) != path || filepath.Base(path) == "." {
		return errors.New("absolute canonical profile path required")
	}
	dir := filepath.Dir(path)
	resolved, err := filepath.EvalSymlinks(dir)
	if err != nil || resolved != dir {
		return errors.New("profile directory must not contain symlinks")
	}
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() || info.Mode().Perm()&0027 != 0 {
		return errors.New("unsafe profile directory")
	}
	if info, err := os.Lstat(path); err == nil {
		if !info.Mode().IsRegular() || info.Mode().Perm()&0027 != 0 {
			return errors.New("unsafe existing profile")
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	raw, err := json.Marshal(d)
	if err != nil || len(raw)+1 > MaxBytes {
		return ErrInvalid
	}
	f, err := os.CreateTemp(dir, ".siterank-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	if _, err = f.Write(append(raw, '\n')); err != nil {
		return err
	}
	if err = f.Chmod(0640); err != nil {
		return err
	}
	if err = f.Sync(); err != nil {
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	if !p.Active(d.Version, time.Now()) {
		return ErrInvalid
	}
	if err = os.Rename(f.Name(), path); err != nil {
		return err
	}
	// Rename is already visible. A sync failure is reported rather than
	// pretending that persistence across a power loss is guaranteed.
	parent, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer parent.Close()
	return parent.Sync()
}
