//go:build linux && !android

package main

import (
	"bufio"
	"os"
	"strconv"
	"strings"

	"github.com/egoist/mygo"
)

func openAtLogin() bool            { return mygo.App.OpenAtLogin() }
func setOpenAtLogin(on bool) error { return mygo.App.SetOpenAtLogin(on) }
func wasOpenedAtLogin() bool       { return mygo.App.WasOpenedAtLogin() }

func computerName() string {
	if name := readPrettyHostname("/etc/machine-info"); name != "" {
		return name
	}
	name, _ := os.Hostname()
	return name
}

// readPrettyHostname returns PRETTY_HOSTNAME from a systemd machine-info file,
// or "" if the file is absent or has no entry.
func readPrettyHostname(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()

	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		val, ok := strings.CutPrefix(line, "PRETTY_HOSTNAME=")
		if !ok {
			continue
		}
		val = strings.TrimSpace(val)
		if unquoted, err := strconv.Unquote(val); err == nil {
			val = unquoted
		}
		if val != "" {
			return val
		}
	}
	return ""
}
