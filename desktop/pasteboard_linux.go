//go:build linux && !android

package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"unicode/utf8"

	"github.com/iyazerski/clipsync/internal/syncer"
)

// linuxTextMIMEs lists the text clipboard MIME types in preference order.
var linuxTextMIMEs = [...]string{
	"text/plain;charset=utf-8",
	"UTF8_STRING",
	"text/plain",
	"STRING",
}

// isConcealedMIME reports whether mime marks a password-manager or private copy.
func isConcealedMIME(mime string) bool {
	return mime == "x-kde-passwordManagerHint" || mime == "text/x-kde-passwordManagerHint"
}

// hasConcealedMIME reports whether any offered MIME type marks a private copy.
func hasConcealedMIME(mimes []string) bool {
	return slices.ContainsFunc(mimes, isConcealedMIME)
}

// preferredTextMIME picks the best text MIME type from mimes, or "".
func preferredTextMIME(mimes []string) string {
	for _, want := range linuxTextMIMEs {
		if slices.Contains(mimes, want) {
			return want
		}
	}
	return ""
}

// decodeLinuxText turns raw clipboard bytes for mime into valid UTF-8 text.
func decodeLinuxText(mime string, data []byte) string {
	if len(data) == 0 {
		return ""
	}
	if utf8.Valid(data) {
		return string(data)
	}
	if mime == "STRING" {
		// X11 STRING is ISO-8859-1; each byte maps directly to its Unicode code point.
		runes := make([]rune, len(data))
		for i, b := range data {
			runes[i] = rune(b)
		}
		return string(runes)
	}
	return ""
}

// waylandSocketPath returns the Wayland display socket path if WAYLAND_DISPLAY
// is set and resolves to an existing socket.
func waylandSocketPath() string {
	display := os.Getenv("WAYLAND_DISPLAY")
	if display == "" {
		return ""
	}
	path := display
	if !filepath.IsAbs(path) {
		runtimeDir := os.Getenv("XDG_RUNTIME_DIR")
		if runtimeDir == "" {
			return ""
		}
		path = filepath.Join(runtimeDir, display)
	}
	if _, err := os.Stat(path); err != nil {
		return ""
	}
	return path
}

func newPasteboard() (syncer.Board, error) {
	if sock := waylandSocketPath(); sock != "" {
		board, err := newWaylandPasteboard(sock)
		if err != nil {
			return nil, fmt.Errorf("wayland clipboard: %w", err)
		}
		return board, nil
	}
	if os.Getenv("DISPLAY") != "" {
		board, err := newX11Pasteboard()
		if err != nil {
			return nil, fmt.Errorf("x11 clipboard: %w", err)
		}
		return board, nil
	}
	return nil, errors.New("no Wayland or X11 display found")
}
