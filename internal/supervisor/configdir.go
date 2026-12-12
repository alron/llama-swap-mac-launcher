package supervisor

// The files the app manages in llama-swap's config folder (-config-dir):
// written just before llama-swap starts, after any old one has stopped, so
// a llama-swap watching the folder never reads a file naming variables it
// wasn't started with; and checked first in a copy of the folder, so a
// file that fails the check is never left in the real one.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// writeConfigFiles writes spec.ConfigFiles into spec.ConfigDir, creating
// the folder if need be, and spec.AuthFile: before them while they use it,
// after them otherwise.
func writeConfigFiles(spec Spec) error {
	if spec.AuthFile.InUse {
		if err := writeAuthFile(spec.AuthFile); err != nil {
			return err
		}
	}
	if len(spec.ConfigFiles) > 0 {
		if err := os.MkdirAll(spec.ConfigDir, 0o700); err != nil {
			return fmt.Errorf("can't create the config folder: %w", err)
		}
		for _, name := range slices.Sorted(maps.Keys(spec.ConfigFiles)) {
			if err := writeManaged(filepath.Join(spec.ConfigDir, name), spec.ConfigFiles[name]); err != nil {
				return err
			}
		}
	}
	if !spec.AuthFile.InUse {
		return writeAuthFile(spec.AuthFile)
	}
	return nil
}

// writeAuthFile writes f, if the app has one.
func writeAuthFile(f AuthFile) error {
	if f.Path == "" {
		return nil
	}
	return writeManaged(f.Path, f.Data)
}

// writeManaged writes data to path. It only replaces a file the app wrote:
// one whose first line is the new content's, since every file the app
// manages starts with a line saying who writes it. A file that already has
// the content is left alone, so a llama-swap watching it doesn't reload
// for nothing.
func writeManaged(path string, data []byte) error {
	if old, err := os.ReadFile(path); err == nil { // #nosec G304 -- a file the app manages
		if bytes.Equal(old, data) {
			return nil
		}
		if !bytes.Equal(firstLine(old), firstLine(data)) {
			return fmt.Errorf("won't replace %s: the app didn't write it. Move it out of the way", path)
		}
	}
	// Written beside it and renamed, so llama-swap never reads half a
	// file; in a config folder it only reads names ending .yaml or .yml.
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return fmt.Errorf("can't write %s: %w", path, err)
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp) // best effort
		return fmt.Errorf("can't write %s: %w", path, err)
	}
	return nil
}

func firstLine(b []byte) []byte {
	line, _, _ := bytes.Cut(b, []byte("\n"))
	return line
}

// stageConfigDir copies the config folder's YAML files into a new temporary
// folder, with spec.ConfigFiles in place of the app's own, for -validate to
// check what llama-swap will read. The caller removes it.
func stageConfigDir(spec Spec) (string, error) {
	tmp, err := os.MkdirTemp("", "llama-swap-config-")
	if err != nil {
		return "", err
	}
	entries, err := os.ReadDir(spec.ConfigDir)
	if err != nil && !os.IsNotExist(err) {
		_ = os.RemoveAll(tmp)
		return "", err
	}
	files := maps.Clone(spec.ConfigFiles)
	for _, e := range entries {
		name := e.Name()
		// What llama-swap reads: the folder's own *.yaml and *.yml files.
		if e.IsDir() || !(strings.HasSuffix(name, ".yaml") || strings.HasSuffix(name, ".yml")) {
			continue
		}
		if _, ours := files[name]; ours {
			continue
		}
		data, err := os.ReadFile(filepath.Join(spec.ConfigDir, name)) // #nosec G304 -- a file in llama-swap's config folder
		if err != nil {
			// A symlink to nothing, or to a folder: llama-swap would fail
			// on it too, so the check fails here rather than the start.
			_ = os.RemoveAll(tmp) // best effort
			return "", fmt.Errorf("llama-swap would read %s, and it can't be read: %w", filepath.Join(spec.ConfigDir, name), err)
		}
		files[name] = data
	}
	// The authFile in use is checked as a copy too, beside the files under
	// a name llama-swap doesn't read as config, and the app's files point
	// at the copy: they name the real one as a JSON-quoted string, as the
	// app writes every path. (llama-swap's -validate reads it from its pull
	// request #1453 on; before, the copy is just unused.)
	if f := spec.AuthFile; f.InUse && f.Path != "" {
		staged := filepath.Join(tmp, stagedAuthFile)
		if err := os.WriteFile(staged, f.Data, 0o600); err != nil {
			_ = os.RemoveAll(tmp)
			return "", err
		}
		real, copied := jsonString(f.Path), jsonString(staged)
		for name := range spec.ConfigFiles {
			files[name] = bytes.ReplaceAll(files[name], real, copied)
		}
	}
	for name, data := range files {
		if err := os.WriteFile(filepath.Join(tmp, name), data, 0o600); err != nil {
			_ = os.RemoveAll(tmp)
			return "", err
		}
	}
	return tmp, nil
}

// stagedAuthFile is the authFile's copy in a staged folder: not a .yaml or
// .yml name, which llama-swap would read as config.
const stagedAuthFile = "auth-file"

func jsonString(s string) []byte {
	b, _ := json.Marshal(s) // a string always marshals
	return b
}

// withConfigDir returns args with -config-dir's value replaced by dir.
func withConfigDir(args []string, dir string) []string {
	out := slices.Clone(args)
	for i := 0; i+1 < len(out); i++ {
		if out[i] == "-config-dir" {
			out[i+1] = dir
			return out
		}
	}
	return append(out, "-config-dir", dir)
}
