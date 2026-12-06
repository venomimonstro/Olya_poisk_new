package release

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"testing"
)

func TestReleaseVerification(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	data := []byte("release bytes")
	sum := sha256.Sum256(data)
	m := Manifest{Schema: 1, Version: "1.10.0", Artifact: "oly.zip", Size: int64(len(data)), SHA256: hex.EncodeToString(sum[:])}
	raw, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	sig := ed25519.Sign(priv, raw)
	if _, err = Verify(raw, sig, pub, "1.9.9", "oly.zip", bytes.NewReader(data)); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, min, file string
		body            []byte
		signature       []byte
	}{
		{"downgrade", "1.11.0", "oly.zip", data, sig},
		{"tamper", "1.0.0", "oly.zip", []byte("release byte!"), sig},
		{"trailing", "1.0.0", "oly.zip", append(append([]byte(nil), data...), 1), sig},
		{"name", "1.0.0", "other.zip", data, sig},
		{"signature", "1.0.0", "oly.zip", data, make([]byte, 64)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := Verify(raw, tc.signature, pub, tc.min, tc.file, bytes.NewReader(tc.body)); err == nil {
				t.Fatal("accepted invalid release")
			}
		})
	}
	dup := append([]byte(`{"schema":1,`), raw[1:]...)
	if _, err := Verify(dup, ed25519.Sign(priv, dup), pub, "1.0.0", "oly.zip", bytes.NewReader(data)); err == nil {
		t.Fatal("accepted duplicate field")
	}
}
