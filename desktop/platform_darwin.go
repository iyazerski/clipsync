package main

import (
	"os"
	"os/exec"
	"strings"

	"github.com/egoist/mygo"
)

func openAtLogin() bool            { return mygo.App.OpenAtLogin() }
func setOpenAtLogin(on bool) error { return mygo.App.SetOpenAtLogin(on) }
func wasOpenedAtLogin() bool       { return mygo.App.WasOpenedAtLogin() }

func computerName() string {
	if out, err := exec.Command("/usr/sbin/scutil", "--get", "ComputerName").Output(); err == nil {
		if name := strings.TrimSpace(string(out)); name != "" {
			return name
		}
	}
	name, _ := os.Hostname()
	return strings.TrimSuffix(name, ".local")
}
