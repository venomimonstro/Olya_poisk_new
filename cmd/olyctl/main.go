package main

import (
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/venomimonstro/Olya_poisk_new/internal/release"
)

func readLimited(path string, limit int64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > limit {
		return nil, errors.New("file too large")
	}
	return b, nil
}

func verify(args []string) error {
	fs := flag.NewFlagSet("verify", flag.ContinueOnError)
	manifest := fs.String("manifest", "", "signed JSON manifest")
	sigfile := fs.String("signature", "", "detached signature in hex")
	keyfile := fs.String("public-key", "", "independently trusted public key in hex")
	minimum := fs.String("minimum-version", "", "trusted minimum version")
	artifact := fs.String("artifact", "", "release artifact path")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 || *manifest == "" || *sigfile == "" || *keyfile == "" || *minimum == "" || *artifact == "" {
		return errors.New("manifest, signature, public-key, minimum-version and artifact are required")
	}
	raw, err := readLimited(*manifest, release.MaxManifest)
	if err != nil {
		return err
	}
	sigraw, err := readLimited(*sigfile, 256)
	if err != nil {
		return err
	}
	sig, err := release.DecodeHex(sigraw, ed25519.SignatureSize)
	if err != nil {
		return err
	}
	keyraw, err := readLimited(*keyfile, 256)
	if err != nil {
		return err
	}
	key, err := release.DecodeHex(keyraw, ed25519.PublicKeySize)
	if err != nil {
		return err
	}
	f, err := os.Open(*artifact)
	if err != nil {
		return err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return err
	}
	if !st.Mode().IsRegular() {
		return errors.New("artifact must be a regular file")
	}
	m, err := release.Verify(raw, sig, ed25519.PublicKey(key), *minimum, *artifact, f)
	if err != nil {
		return err
	}
	return json.NewEncoder(os.Stdout).Encode(map[string]any{"verified": true, "manifest": m, "installed": false})
}

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: olyctl doctor | verify | stage | install | rollback | sign")
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "doctor":
		err = doctor(os.Args[2:])
	case "verify":
		err = verify(os.Args[2:])
	case "stage":
		err = stage(os.Args[2:])
	case "install":
		err = install(os.Args[2:])
	case "rollback":
		err = rollback(os.Args[2:])
	case "sign":
		err = sign(os.Args[2:])
	default:
		err = errors.New("unknown command")
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
