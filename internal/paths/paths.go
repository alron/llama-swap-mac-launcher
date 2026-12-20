// Package paths derives the app's per-user file locations from its bundle
// ID, so a dev build and an installed release never share files.
package paths

import (
	"fmt"
	"os"
	"path/filepath"
)

type Paths struct {
	// SupportDir holds the preferences, the pidfile and the control socket.
	SupportDir string
	// LogDir holds the logs, unless the preferences put them elsewhere.
	LogDir string
}

func New(bundleID string) (Paths, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return Paths{}, err
	}
	return Paths{
		SupportDir: filepath.Join(home, "Library", "Application Support", bundleID),
		LogDir:     filepath.Join(home, "Library", "Logs", bundleID),
	}, nil
}

// Create makes the directories, readable only by the user.
func (p Paths) Create() error {
	for _, dir := range []string{p.SupportDir, p.LogDir} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return fmt.Errorf("create %s: %w", dir, err)
		}
	}
	return nil
}

// Socket is the control socket. Its name is short because a socket's whole
// path is limited to 103 bytes, and this folder's path already takes about
// 80 plus the username.
func (p Paths) Socket() string  { return filepath.Join(p.SupportDir, "ctl") }
func (p Paths) Prefs() string   { return filepath.Join(p.SupportDir, "prefs.json") }
func (p Paths) PidFile() string { return filepath.Join(p.SupportDir, "llama-swap.pid") }

// PauseFile is there while inference is paused and the preferences keep a
// pause across the app's restarts (TODO item 59). It's state, not a
// preference, so it isn't in prefs.json, which the dialog and hand edits own.
func (p Paths) PauseFile() string { return filepath.Join(p.SupportDir, "paused") }

// UpdateFile is what the last check for a newer release found (TODO item
// 64): state, like PauseFile.
func (p Paths) UpdateFile() string { return filepath.Join(p.SupportDir, "update.json") }

// RestartedFile is written by an app quitting to restart into a newer
// version, and read (and removed) by that version at launch (TODO item 65).
func (p Paths) RestartedFile() string { return filepath.Join(p.SupportDir, "restarted.json") }

// ManagedConfigDir is the config folder the app manages for llama-swap
// (-config-dir), with the settings it writes for it.
func (p Paths) ManagedConfigDir() string { return filepath.Join(p.SupportDir, "llama-swap.d") }

// AuthFile is the API keys' authFile, with each key's access (TODO item
// 96). It's beside the managed folder, not in it: llama-swap reads every
// YAML file there as config, and reloads all of it, unloading every model,
// when one changes; it re-reads this one by itself.
func (p Paths) AuthFile() string { return filepath.Join(p.SupportDir, "auth.yaml") }

// CertificateDir holds the HTTPS certificate the app makes for llama-swap
// and its local authority's (TODO item 95; localca.Store). The authority's
// key isn't here: it's in the Secure Enclave.
func (p Paths) CertificateDir() string { return filepath.Join(p.SupportDir, "certificate") }

// OldSocket is where versions up to 0.1.2 put the control socket. llsl only
// checks it to recognise an older app still running after an upgrade.
func (p Paths) OldSocket() string { return filepath.Join(p.SupportDir, "control.sock") }
