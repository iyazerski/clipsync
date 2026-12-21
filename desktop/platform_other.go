//go:build !darwin && !windows && !linux

// clipsync runs on macOS, Windows, and Linux. This lets the views build and
// test on other platforms too.
package main

import (
	"errors"
	"os"

	"github.com/iyazerski/clipsync/internal/syncer"
)

func newPasteboard() (syncer.Board, error) {
	return nil, errors.New("clipsync does not support clipboard sync on this platform")
}

func openAtLogin() bool         { return false }
func setOpenAtLogin(bool) error { return nil }
func wasOpenedAtLogin() bool    { return false }

func computerName() string {
	name, _ := os.Hostname()
	return name
}
