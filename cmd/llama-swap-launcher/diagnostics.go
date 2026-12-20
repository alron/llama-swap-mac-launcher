package main

// Collect Diagnostics…: a zip for bug reports, with what whoever helps
// would ask for, and secrets redacted (see internal/diagnostics). Nothing
// is sent anywhere; the user decides where it goes.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"os/user"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"golang.org/x/sys/unix"

	"github.com/alron/llama-swap-mac-launcher/internal/diagnostics"
	"github.com/alron/llama-swap-mac-launcher/internal/health"
	"github.com/alron/llama-swap-mac-launcher/internal/macos"
	"github.com/alron/llama-swap-mac-launcher/internal/prefs"
	"github.com/alron/llama-swap-mac-launcher/internal/supervisor"
	"github.com/alron/llama-swap-mac-launcher/internal/update"
	"github.com/alron/llama-swap-mac-launcher/internal/wired"
)

// collectDiagnostics asks where to save the zip, writes it, and shows it
// in the Finder. Like Preferences, it keeps the menu to Quit meanwhile.
func (a *app) collectDiagnostics() {
	if !a.inDialog.CompareAndSwap(false, true) {
		return
	}
	macos.ActivateForUser() // first, while the click still counts
	a.render()
	defer func() {
		a.inDialog.Store(false)
		a.render()
	}()
	home, _ := os.UserHomeDir()
	name := "Llama Swap Launcher diagnostics " + time.Now().Format("2006-01-02 15.04") + ".zip"
	path := macos.SaveFile("Save the diagnostics, for a bug report", filepath.Join(home, "Desktop"), name)
	if path == "" {
		return
	}
	files, err := a.diagnosticFiles()
	if err != nil {
		a.problem("Couldn't collect the diagnostics", err)
		return
	}
	var b bytes.Buffer
	if err := diagnostics.Zip(&b, strings.TrimSuffix(filepath.Base(path), ".zip"), files); err != nil {
		a.problem("Couldn't collect the diagnostics", err)
		return
	}
	if err := os.WriteFile(path, b.Bytes(), 0o600); err != nil {
		a.problem("Couldn't save the diagnostics", err)
		return
	}
	a.sup.Logf("diagnostics saved in %s", path)
	a.reveal(path)
	macos.Alert("Diagnostics saved",
		"They're shown in the Finder. Keys, tokens and passwords are replaced with "+diagnostics.Redacted+
			", your home folder with ~ and your name with <user>. Hostnames, addresses and paths stay, and the logs "+
			"can hold prompts and replies. Look the files over before you share them: no redaction can promise "+
			"to catch everything. Nothing has been sent anywhere.")
}

// diagnosticFiles gathers the zip's files, redacted.
func (a *app) diagnosticFiles() ([]diagnostics.File, error) {
	p := a.currentPrefs()
	secrets, err := readSecrets(p)
	if err != nil {
		return nil, err
	}
	// Every known secret's exact value goes, wherever it turns up.
	r := diagnostics.NewRedactor(slices.Collect(maps.Values(secrets))...)
	home, _ := os.UserHomeDir()
	username := ""
	if u, err := user.Current(); err == nil {
		username = u.Username
	}
	clean := func(b []byte) []byte {
		return []byte(r.Text(diagnostics.Anonymize(string(b), home, username)))
	}
	var files []diagnostics.File
	add := func(name string, data []byte) {
		files = append(files, diagnostics.File{Name: name, Data: clean(data)})
	}

	add("summary.txt", []byte(a.diagnosticSummary(p, secrets)))
	if status, err := json.MarshalIndent(a.controlStatus(), "", "  "); err == nil {
		add("status.json", status)
	}
	// The preferences as the app reads them, with every env value blanked,
	// whatever its name: the app knows that map exactly. A file that
	// doesn't load goes in as it is (redacted), since that's what needs
	// looking at.
	if _, err := prefs.Load(a.paths.Prefs()); err != nil {
		if b, err := os.ReadFile(a.paths.Prefs()); err == nil { // #nosec G304 -- the app's own preferences
			add("prefs.json (as on disk; it doesn't load)", b)
		}
	} else {
		shown := p
		shown.Env = map[string]string{}
		for name := range p.Env {
			shown.Env[name] = diagnostics.Redacted
		}
		if b, err := json.MarshalIndent(shown, "", "  "); err == nil { // #nosec G117 -- APIKeys holds names only, and env values are blanked above
			add("prefs.json", b)
		}
	}
	if config := p.ConfigPath(); config != "" {
		if b, err := os.ReadFile(config); err == nil { // #nosec G304 -- the user's llama-swap config, from the preferences
			add("llama-swap config/"+filepath.Base(config), b)
		}
	}
	// The config folder's files, as llama-swap reads them: the top-level
	// *.yaml and *.yml.
	if dir := p.ConfigDirPath(a.paths.ManagedConfigDir()); dir != "" {
		entries, _ := os.ReadDir(dir)
		for _, e := range entries {
			if name := e.Name(); !e.IsDir() && (strings.HasSuffix(name, ".yaml") || strings.HasSuffix(name, ".yml")) {
				if b, err := os.ReadFile(filepath.Join(dir, name)); err == nil { // #nosec G304 -- llama-swap's config folder, from the preferences
					add("llama-swap config/"+filepath.Base(dir)+"/"+name, b)
				}
			}
		}
	}
	// The API keys' file (TODO item 96), every key or hash left out: the
	// redactor knows the keys, but not their hashes.
	if b, err := os.ReadFile(a.paths.AuthFile()); err == nil { // #nosec G304 -- the app's own file, beside its managed folder
		add("llama-swap config/auth.yaml", authKeysLeftOut(b))
	}
	launcher, output := a.logs.paths()
	logs := []string{launcher}
	if output != "" && output != launcher {
		logs = append(logs, output)
	}
	for _, log := range logs {
		for _, f := range []string{log, log + ".1"} { // the current file and the one before
			if b, err := os.ReadFile(f); err == nil { // #nosec G304 -- the app's own logs, from its preferences
				add("logs/"+filepath.Base(f), b)
			}
		}
	}
	add("llama-swap output (in memory).txt", []byte(strings.Join(a.sup.RecentOutput(100), "\n")+"\n"))
	// The wired limit helper's own log, root's but readable: its last
	// lines, from its starts and the app's requests (TODO item 51).
	if b, err := os.ReadFile(wired.LogPath(bundleID)); err == nil { // #nosec G304 -- the helper's log, from the bundle ID
		lines := strings.SplitAfter(string(b), "\n")
		add("logs/"+filepath.Base(wired.LogPath(bundleID)), []byte(strings.Join(lines[max(0, len(lines)-200):], "")))
	}
	return files, nil
}

// diagnosticSummary is what a bug report needs first: versions, hardware,
// and how the app is set up. Secrets appear by name only.
func (a *app) diagnosticSummary(p prefs.Prefs, secrets map[string]string) string {
	var b strings.Builder
	line := func(label, format string, args ...any) {
		fmt.Fprintf(&b, "%-17s %s\n", label+":", fmt.Sprintf(format, args...))
	}
	fmt.Fprintf(&b, "Llama Swap Launcher diagnostics, collected %s\n\n", time.Now().Format("2006-01-02 15:04:05 -0700"))
	line("App", "%s, built %s (%s)", version, orUnknown(buildDate), bundleID)
	osVersion, _ := unix.Sysctl("kern.osproductversion")
	osBuild, _ := unix.Sysctl("kern.osversion")
	line("macOS", "%s (%s)", orUnknown(osVersion), orUnknown(osBuild))
	model, _ := unix.Sysctl("hw.model")
	chip, _ := unix.Sysctl("machdep.cpu.brand_string")
	memory, _ := unix.SysctlUint64("hw.memsize")
	line("Hardware", "%s, %s, %d GB", orUnknown(model), orUnknown(chip), memory>>30)

	st := a.sup.Status()
	bin := p.BinaryPath()
	if bin == "" {
		home, _ := os.UserHomeDir()
		bin = supervisor.FindBinary("llama-swap", supervisor.SearchDirs(home))
	}
	v, built := st.Version, st.Built
	if v == "" && bin != "" {
		v, built = supervisor.BinaryVersion(bin)
	}
	if v != "" && built != "" {
		v += ", built " + built
	}
	line("llama-swap", "%s at %s (tested with v%d; v%d at least)", orUnknown(v), orUnknown(bin), health.TestedVersion, health.MinimumVersion)
	line("State", "%s", describe(st, a.snapshot()))
	if msg := message(st, a.snapshot()); msg != "" {
		line("", "%s", msg)
	}
	// What macOS allows the app's notifications (TODO item 60), the first
	// thing to look at when one didn't show.
	n := macos.NotificationSettings()
	setting := "off"
	if p.Notifies() {
		setting = "on"
	}
	line("Notifications", "%s in Settings; macOS: %s, alerts %s (%s), time-sensitive %s, sound %s", setting,
		orUnknown(n.Authorization), orUnknown(n.Alerts), orUnknown(n.Style), orUnknown(n.TimeSensitive), orUnknown(n.Sound))
	// The update check (TODO item 64): whether it's on, and what it last found.
	u, us := a.updateInfo(), update.Load(a.paths.UpdateFile())
	checks := "daily check off"
	if p.CheckForUpdates {
		checks = "daily check on"
	}
	switch {
	case us.Checked.IsZero():
		checks += "; never checked"
	case us.Failed != "":
		checks += fmt.Sprintf("; last check %s failed: %s", us.Checked.Format("2006-01-02 15:04"), us.Failed)
	default:
		checks += fmt.Sprintf("; last check %s: newest %s", us.Checked.Format("2006-01-02 15:04"), orUnknown(us.Latest))
	}
	if u.Homebrew {
		checks += "; Homebrew manages this copy"
	}
	line("Updates", "%s", checks)
	// The GPU's memory limit (TODO item 51): now, the helper's, and macOS's.
	g := a.wiredState()
	gpu := fmt.Sprintf("iogpu.wired_limit_mb %d of %d MB; stored by the helper %d; helper %s", g.limitMB, g.totalMB, g.storedMB, helperStatusName(g.helper))
	if g.pendingMB != 0 {
		gpu += fmt.Sprintf("; %d waiting for the helper's approval", g.pendingMB)
	}
	if g.storedErr != nil {
		gpu += "; the stored limit can't be read: " + g.storedErr.Error()
	}
	if g.unusable != "" {
		gpu += "; " + g.unusable
	}
	if g.helper == macos.LoginItemEnabled {
		// Whether it's running and answering, as root, over XPC.
		switch r, err := a.askHelper("info", 0); {
		case err != nil:
			gpu += "; the helper doesn't answer: " + err.Error()
		default:
			gpu += fmt.Sprintf("; the helper answers as uid %d, limit %d, stored %d", r.UID, r.Limit, r.Stored)
		}
	}
	line("GPU memory", "%s", gpu)
	if since, err := os.ReadFile(a.paths.PauseFile()); err == nil { // #nosec G304 -- the app's own state file
		line("Pause kept", "since %s, for the app's next launch (Settings → Tweaks)", strings.TrimSpace(string(since)))
	}
	line("Config", "%s", orUnknown(p.ConfigPath()))
	switch dir := p.ConfigDirPath(a.paths.ManagedConfigDir()); p.ConfigDirSetting() {
	case prefs.ConfigDirOwn:
		line("Config folder", "%s", dir)
	case prefs.ConfigDirManaged:
		line("Config folder", "%s, managed; API keys required: %v", dir, p.ManagesAPIKeys() && len(p.APIKeys) > 0)
	}
	line("API keys", "%s", describeKeysForDiagnostics(p, st)) // TODO item 96
	line("Reload on change", "%v", p.WatchConfig)
	if len(p.Args) > 0 {
		line("Extra arguments", "%s", strings.Join(p.Args, " "))
	}
	line("Listen", "%s", p.ListenAddr())
	line("HTTPS", "%s", describeHTTPSForDiagnostics(p, st, a.certStore())) // TODO items 35, 95
	line("Browser sign-in", "%s", describeSessionForDiagnostics(p))        // TODO item 97
	launcher, output := a.logs.paths()
	line("Logs", "launcher %s; llama-swap's output %s", launcher, describeOutput(p.LogMode(), output))
	line("Launch at login", "%v", macos.LoginItem() == macos.LoginItemEnabled)
	a.mu.Lock()
	fault := a.lastFault
	a.mu.Unlock()
	if fault != nil {
		line("Last GPU fault", "%s", faultLine(fault, time.Now()))
	}
	names := slices.Sorted(maps.Keys(secrets))
	// Not labelled "Secrets": the redaction would take that for a secret.
	line("In the keychain", "%d, by name only: %s", len(names), orUnknown(strings.Join(names, ", ")))
	fmt.Fprintf(&b, "\nKeys, tokens and passwords are replaced with %s in every file here, the home folder with ~, and the user's name with <user>.\n", diagnostics.Redacted)
	return b.String()
}

// authKeysLeftOut is an authFile with every key's value replaced.
func authKeysLeftOut(b []byte) []byte {
	return authKeyLine.ReplaceAll(b, []byte("${1}"+diagnostics.Redacted))
}

var authKeyLine = regexp.MustCompile(`(?m)^(\s*-?\s*key:\s*).*$`)

// describeSessionForDiagnostics says how long browsers stay signed in to
// llama-swap's web UI, as the Sign-In tab sets it (TODO item 97), and
// whether a sign-in outlasts a restart; the secret itself never.
func describeSessionForDiagnostics(p prefs.Prefs) string {
	if !p.ManagesUISession() {
		return "llama-swap's own config or defaults (the config folder isn't the managed one)"
	}
	limit := func(m int) string {
		if m == 0 {
			return "none"
		}
		return prefs.DescribeMinutes(m)
	}
	s := p.UISession
	return fmt.Sprintf("idle limit %s, lifetime limit %s; kept across restarts: %v", limit(s.TTL()), limit(s.MaxLifetime()), s.KeepSignedIn)
}

// describeKeysForDiagnostics says how many API keys there are, how many
// limited, and how the running llama-swap gets them.
func describeKeysForDiagnostics(p prefs.Prefs, st supervisor.Status) string {
	limited := 0
	for _, name := range p.APIKeys {
		if p.Limited(name) {
			limited++
		}
	}
	s := fmt.Sprintf("%d, %d limited", len(p.APIKeys), limited)
	switch {
	case !p.ManagesAPIKeys() || len(p.APIKeys) == 0:
		return s + "; not required by the app"
	case st.State != supervisor.Running && st.State != supervisor.Waiting:
		return s
	}
	switch keyModeFor(p, supervisor.VersionNumber(st.Version)) {
	case keysFile:
		return s + "; in auth.yaml as they are, for llama-swap " + st.Version
	case keysHashed:
		return s + "; in auth.yaml as hashes, for llama-swap " + st.Version
	}
	return s + "; as apiKeys, for llama-swap " + st.Version
}

func describeOutput(mode, path string) string {
	switch mode {
	case prefs.LogOff:
		return "not saved"
	case prefs.LogToFile:
		return "in " + path
	}
	return "in the launcher log"
}

func orUnknown(s string) string {
	if s == "" {
		return "(none)"
	}
	return s
}
