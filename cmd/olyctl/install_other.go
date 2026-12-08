//go:build !linux

package main

import "errors"

func install([]string)error{return errors.New("installation requires Linux and systemd")}

func rollback(args []string)error{return errors.New("rollback requires Linux")}
