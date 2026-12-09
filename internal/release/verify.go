// Package release validates signed release metadata and artifact bytes.
// A successful verification does not install or extract an artifact.
package release

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

const MaxManifest = 16 << 10
const MaxArtifact int64 = 4 << 30

var versionRE = regexp.MustCompile(`^(0|[1-9][0-9]{0,8})\.(0|[1-9][0-9]{0,8})\.(0|[1-9][0-9]{0,8})$`)
var artifactRE = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)
var digestRE = regexp.MustCompile(`^[a-f0-9]{64}$`)

type Manifest struct {
	Schema   int    `json:"schema"`
	Version  string `json:"version"`
	Artifact string `json:"artifact"`
	Size     int64  `json:"size"`
	SHA256   string `json:"sha256"`
}

// Verify requires an independently trusted public key and minimum version.
// The caller must consume the same verified bytes (or reverify at installation).
func Verify(raw, signature []byte, key ed25519.PublicKey, minimum, filename string, artifact io.Reader) (Manifest, error) {
	var m Manifest
	if len(raw) == 0 || len(raw) > MaxManifest || len(key) != ed25519.PublicKeySize || len(signature) != ed25519.SignatureSize {
		return m, errors.New("invalid manifest, key or signature size")
	}
	if !ed25519.Verify(key, raw, signature) {
		return m, errors.New("invalid release signature")
	}
	return verifyContent(raw, minimum, filename, artifact)
}

// verifyContent checks integrity, not origin. Only the explicitly trusted
// local installation path may invoke it without signature authentication.
func verifyContent(raw []byte, minimum, filename string, artifact io.Reader) (Manifest, error) {
 var m Manifest
 if len(raw)==0 || len(raw)>MaxManifest || artifact==nil {return m,errors.New("invalid manifest or artifact")}
 // Reject duplicate fields and unexpected keys before decoding the object.
	d := json.NewDecoder(bytes.NewReader(raw))
	t, err := d.Token()
	if err != nil || t != json.Delim('{') {
		return m, errors.New("manifest must be an object")
	}
	seen := map[string]bool{}
	for d.More() {
		k, err := d.Token()
		if err != nil {
			return m, err
		}
		name, ok := k.(string)
		if !ok || seen[name] || (name!="schema" && name!="version" && name!="artifact" && name!="size" && name!="sha256") {
			return m, errors.New("duplicate or invalid manifest key")
		}
		seen[name] = true
		var value json.RawMessage
		if err := d.Decode(&value); err != nil {
			return m, err
		}
	}
	if _, err := d.Token(); err != nil {
		return m, err
	}
	var extra any
	if err := d.Decode(&extra); err != io.EOF {
		return m, errors.New("trailing manifest data")
	}
	d = json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if err := d.Decode(&m); err != nil {
		return m, err
	}
	if len(seen) != 5 || m.Schema != 1 || !versionRE.MatchString(m.Version) || !versionRE.MatchString(minimum) || !artifactRE.MatchString(m.Artifact) || m.Artifact != filepath.Base(filename) || m.Size < 1 || m.Size > MaxArtifact || !digestRE.MatchString(m.SHA256) {
		return m, errors.New("invalid release metadata or artifact name")
	}
	if lowerVersion(m.Version, minimum) {
		return m, errors.New("release below trusted minimum version")
	}
	h := sha256.New()
	n, err := io.Copy(h, io.LimitReader(artifact, m.Size+1))
	if err != nil {
		return m, err
	}
	if n != m.Size || hex.EncodeToString(h.Sum(nil)) != m.SHA256 {
		return m, errors.New("artifact size or SHA-256 mismatch")
	}
	return m, nil
}

func lowerVersion(a, b string) bool {
	x, y := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < 3; i++ {
		v, _ := strconv.Atoi(x[i])
		w, _ := strconv.Atoi(y[i])
		if v != w {
			return v < w
		}
	}
	return false
}

func DecodeHex(raw []byte, size int) ([]byte, error) {
	b, err := hex.DecodeString(strings.TrimSpace(string(raw)))
	if err != nil || len(b) != size {
		return nil, fmt.Errorf("expected %d-byte hexadecimal value", size)
	}
	return b, nil
}
