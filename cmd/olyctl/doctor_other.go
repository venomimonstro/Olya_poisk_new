//go:build !linux

package main

import "errors"

func doctor(_ []string) error { return errors.New("VPS preflight requires Linux") }
