// Package strictjson rejects ambiguous JSON before typed decoding at trust boundaries.
package strictjson

import (
 "bytes"
 "encoding/json"
 "errors"
 "io"
 "strings"
 "unicode"
 "unicode/utf8"
)

var ErrInvalid = errors.New("invalid or ambiguous JSON object")

// foldKey uses the same Unicode case equivalence as encoding/json's struct
// field matching. Rejecting case aliases even in maps is intentional.
func foldKey(s string) string {
 return strings.Map(func(r rune) rune {
  for {
   next := unicode.SimpleFold(r)
   if next <= r { return next }
   r = next
  }
 }, s)
}

// ValidateObject checks a single UTF-8 object, including every nested object.
// Callers must bound the byte length before calling this function.
func ValidateObject(raw []byte) error {
 if !utf8.Valid(raw) { return ErrInvalid }
 d := json.NewDecoder(bytes.NewReader(raw)); d.UseNumber()
 first, err := d.Token()
 if err != nil || first != json.Delim('{') { return ErrInvalid }
 tokens := 1
 if err = walk(d, first, 1, &tokens); err != nil { return err }
 if _, err = d.Token(); err != io.EOF { return ErrInvalid }
 return nil
}

func nextToken(d *json.Decoder, tokens *int) (json.Token, error) {
 *tokens += 1
 if *tokens > 65536 { return nil, ErrInvalid }
 t, err := d.Token(); if err != nil { return nil, ErrInvalid }; return t, nil
}

func walk(d *json.Decoder, token json.Token, depth int, tokens *int) error {
 delim, ok := token.(json.Delim); if !ok { return nil }
 if depth > 32 || (delim != '{' && delim != '[') { return ErrInvalid }
 seen := map[string]struct{}{}
 for d.More() {
  t, err := nextToken(d,tokens); if err != nil { return err }
  if delim == '{' {
   k, ok := t.(string); if !ok { return ErrInvalid }
   k = foldKey(k)
   if _, ok := seen[k]; ok { return ErrInvalid }; seen[k] = struct{}{}
   t, err = nextToken(d,tokens); if err != nil { return err }
  }
  if err = walk(d,t,depth+1,tokens); err != nil { return err }
 }
 end, err := nextToken(d,tokens)
 if err != nil || delim == '{' && end != json.Delim('}') || delim == '[' && end != json.Delim(']') { return ErrInvalid }
 return nil
}

// DecodeObject preserves the existing unknown-field rejection contract.
func DecodeObject(raw []byte, dst any) error {
 if err := ValidateObject(raw); err != nil { return err }
 d := json.NewDecoder(bytes.NewReader(raw)); d.DisallowUnknownFields()
 if err := d.Decode(dst); err != nil { return ErrInvalid }; return nil
}

// ReadObject limits bytes before parsing. An oversized or interrupted body is
// rejected without passing a partial decoded object to any backend.
func ReadObject(r io.Reader, limit int64, dst any) error {
 if limit < 1 || limit > 4<<20 { return ErrInvalid }
 raw, err := io.ReadAll(io.LimitReader(r,limit+1))
 if err != nil || int64(len(raw)) > limit { return ErrInvalid }
 return DecodeObject(raw,dst)
}
