package supervisor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestParseVersion(t *testing.T) {
	for out, want := range map[string][2]string{
		"Version: v260 (fcefa7b), built at 2026-09-26T15:25:50Z\n":         {"v260 (fcefa7b)", "2026-09-26T15:25:50Z"}, // v260's wording
		"version: v262 (079c35a), built at 2026-10-03T06:29:19Z\n":         {"v262 (079c35a)", "2026-10-03T06:29:19Z"}, // v262's
		"version: v269-2-g581d29 (581d29c), built at 2026-11-01T03:36:54Z": {"v269-2-g581d29 (581d29c)", "2026-11-01T03:36:54Z"},
		"version: v270-12-g581d29c-dirty (581d29c)\n":                      {"v270-12-g581d29c-dirty (581d29c)", ""},
		"version: v269-dirty, built at 2026-11-01T03:36:54.5+02:00\n":      {"v269-dirty", "2026-11-01T03:36:54.5+02:00"},
		"version: v269-rc1\n":                       {"v269", ""},
		"version: v263\n":                           {"v263", ""},
		"flag provided but not defined: -version\n": {"", ""},
		"built at sometime\n":                       {"", ""},
		"":                                          {"", ""},
	} {
		if v, built := parseVersion(out); v != want[0] || built != want[1] {
			t.Errorf("parseVersion(%q) = %q, %q, want %q, %q", out, v, built, want[0], want[1])
		}
	}
}

func TestVersionNumber(t *testing.T) {
	for v, want := range map[string]int{"v262 (079c35a)": 262, "v269-2-g581d29 (581d29c)": 269, "v7": 7, "": 0, "dev": 0} {
		if got := VersionNumber(v); got != want {
			t.Errorf("VersionNumber(%q) = %d, want %d", v, got, want)
		}
	}
}

// With LLAMA_SWAP_BIN set, BinaryVersion runs the real llama-swap.
func TestBinaryVersionReal(t *testing.T) {
	bin := os.Getenv("LLAMA_SWAP_BIN")
	if bin == "" {
		t.Skip("set LLAMA_SWAP_BIN to run against a real llama-swap")
	}
	v, built := BinaryVersion(bin)
	t.Logf("%s reports %q, built %q", bin, v, built)
	if VersionNumber(v) == 0 {
		t.Errorf("no version from %s", bin)
	}
	if built == "" {
		t.Errorf("no build time from %s", bin)
	}
}

// ReadVersion tries again, for longer, when the first try is too slow, as
// the first run of a binary after a reboot can be, and says why when both
// fail.
func TestReadVersionTriesAgain(t *testing.T) {
	saved := versionTries
	versionTries = []time.Duration{300 * time.Millisecond, 5 * time.Second}
	defer func() { versionTries = saved }()
	dir := t.TempDir()
	bin := filepath.Join(dir, "llama-swap")
	// Slow the first time only.
	os.WriteFile(bin, []byte(`#!/bin/sh
if [ ! -e "`+dir+`/ran" ]; then touch "`+dir+`/ran"; sleep 2; fi
echo "version: v284 (d243996), built at 2026-12-17T06:14:48Z"
`), 0o755)
	v, built, err := ReadVersion(bin)
	if err != nil || v != "v284 (d243996)" || built != "2026-12-17T06:14:48Z" {
		t.Errorf("got %q, %q, %v", v, built, err)
	}
	if v, _ := BinaryVersion(bin); v != "v284 (d243996)" {
		t.Errorf("BinaryVersion: %q", v)
	}

	silent := filepath.Join(dir, "silent")
	os.WriteFile(silent, []byte("#!/bin/sh\necho nothing useful\n"), 0o755)
	if _, _, err := ReadVersion(silent); err == nil || !strings.Contains(err.Error(), "printed no version") {
		t.Errorf("a binary that prints no version: %v", err)
	}
	if _, _, err := ReadVersion(filepath.Join(dir, "missing")); err == nil {
		t.Error("a missing binary has no version")
	}
}
