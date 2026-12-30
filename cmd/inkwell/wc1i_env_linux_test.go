//go:build wc1ispec

package main

import (
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"

	"github.com/ebitengine/purego"
)

// TestOpenedProgramsKeepTheirPlugins (block WC1i, WC1I-3): the setting that spares the web process the plugin scan is
// in the C environment, which WebKitGTK gives its processes, and not in Go's, which every program the app starts gets
// (Wails' xdg-open, the sidecars, the restarted image): a browser opened from a link keeps its media plugins.
func TestOpenedProgramsKeepTheirPlugins(t *testing.T) {
	const name = "GST_REGISTRY_DISABLE"
	t.Setenv(name, "") // os.Unsetenv, here and at the end, clears both environments
	if err := os.Unsetenv(name); err != nil {
		t.Fatal(err)
	}
	if err := skipPluginScan(); err != nil {
		t.Fatal(err)
	}
	address, err := purego.Dlsym(purego.RTLD_DEFAULT, "getenv")
	if err != nil {
		t.Fatal(err)
	}
	var getenv func(string) string
	purego.RegisterFunc(&getenv, address)
	if got := getenv(name); got != "yes" {
		t.Errorf("the C environment holds %s=%q, want \"yes\"", name, got)
	}
	leaks := func(env []string) bool {
		return slices.ContainsFunc(env, func(entry string) bool { return strings.HasPrefix(entry, name+"=") })
	}
	if leaks(os.Environ()) {
		t.Errorf("Go's environment holds %s", name)
	}
	out, err := exec.Command("env").Output() // as Wails runs xdg-open: no Env of its own
	if err != nil {
		t.Fatal(err)
	}
	if leaks(strings.Split(string(out), "\n")) {
		t.Errorf("a program the app opens inherits %s", name)
	}
	if _, env := restartCommand(t.TempDir(), os.Environ()); leaks(env) {
		t.Errorf("the restarted image inherits %s", name)
	}
}
