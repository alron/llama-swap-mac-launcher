package main

import (
	"bytes"
	"context"
	"crypto/x509"
	"errors"
	"fmt"
	"maps"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"fyne.io/systray"

	"github.com/alron/llama-swap-mac-launcher/internal/certs"
	"github.com/alron/llama-swap-mac-launcher/internal/control"
	"github.com/alron/llama-swap-mac-launcher/internal/health"
	"github.com/alron/llama-swap-mac-launcher/internal/logfile"
	"github.com/alron/llama-swap-mac-launcher/internal/macos"
	"github.com/alron/llama-swap-mac-launcher/internal/paths"
	"github.com/alron/llama-swap-mac-launcher/internal/prefs"
	"github.com/alron/llama-swap-mac-launcher/internal/supervisor"
)

type app struct {
	paths paths.Paths
	logs  *logs
	sup   *supervisor.Supervisor
	ctl   *net.UnixListener // the control socket, if it could be opened
	// startupErr and logErr are problems found before the menu existed,
	// shown once it does.
	startupErr, logErr error

	mu    sync.Mutex
	prefs prefs.Prefs
	// The health monitor for the current llama-swap process; see models.go.
	mon       *health.Monitor
	monCancel context.CancelFunc
	monPid    int
	alerted   map[string]bool // faulted models already reported
	lastFault *control.Fault  // the latest GPU fault since the app started
	updated   map[string]bool // models whose server program changed since they loaded
	// pauseWanted is whether inference should be paused, as last seen or
	// asked for, and pausePid the llama-swap last seen saying so: a new one
	// is paused again, or resumed (followPause); resumingPid is one being
	// resumed. pauseRestored is set once the launch has read a pause kept
	// on disk (restorePause).
	pauseWanted   bool
	pausePid      int
	resumingPid   int
	pauseRestored bool
	// cert is the HTTPS certificate's watch (TODO item 95; localcert.go).
	cert certState
	// notices are the macOS notifications posted for problems; see notices.go.
	notices notices
	// updates is what the app knows of newer releases; see updates.go.
	updates updates
	// install is a newer version installed over the running app; see
	// restart.go.
	install installed
	// wired is a GPU memory limit waiting for the helper's approval; see
	// wired.go.
	wired wiredFlow

	status              *systray.MenuItem
	details             []*systray.MenuItem // the status's explanation, wrapped over several lines
	faultItem           *systray.MenuItem   // the last GPU fault, once there's been one
	noModels, unloadAll *systray.MenuItem
	models              []*modelSlot
	// startStop is Start or Stop, and pauseItem Pause All or Resume All,
	// whichever a click would do.
	startStop, restart, pauseItem *systray.MenuItem
	openUI                        *systray.MenuItem
	// The Logs submenu. The llama-swap log's items show only while its
	// output has its own file.
	logsMenu                         *systray.MenuItem
	openLauncherLog, showLauncherLog *systray.MenuItem
	openOwnLog, showOwnLog           *systray.MenuItem
	logSettings, collectItem         *systray.MenuItem
	aboutItem, prefsItem             *systray.MenuItem
	// updateItem is a newer release's line, shown once one is known;
	// checkItem is Check for Updates… (TODO item 64).
	updateItem, checkItem *systray.MenuItem
	quitItem              *systray.MenuItem

	loginItem *systray.MenuItem
	shownLook *menuBarLook // the menu-bar look last shown, guarded by renderMu

	// inDialog is set while a dialog flow is open (Preferences, and any
	// alert it led to, or Collect Diagnostics…). The menu then offers only
	// Quit, so nothing opens a second one or changes things underneath.
	inDialog atomic.Bool

	renderMu     sync.Mutex // render runs from both status and health updates
	quitOnce     sync.Once
	shutdownOnce sync.Once
}

func newApp(p paths.Paths, lg *logs) *app {
	return &app{
		paths: p,
		logs:  lg,
		sup: supervisor.New(supervisor.Options{
			Log: lg.notes,
			// The monitor's own health checks would otherwise be a line
			// in the log every interval, when the config logs requests.
			Output:  logfile.DropLines(lg.output, health.IsCheckLine),
			PidFile: p.PidFile(),
		}),
		prefs: prefs.Defaults(),
	}
}

// onReady builds the menu. systray calls it on its own goroutine.
func (a *app) onReady() {
	systray.SetTooltip("Llama Swap Launcher")

	a.status = disabledItem("llama-swap: stopped")
	// systray can only append items, so the explanation's lines are made
	// now and shown as needed.
	for range detailLines {
		item := disabledItem("")
		item.Hide()
		a.details = append(a.details, item)
	}
	a.faultItem = disabledItem("")
	a.faultItem.Hide()
	systray.AddSeparator()
	// systray can only append items, so the model list is a fixed set of
	// slots, shown and hidden as models load and unload.
	a.noModels = disabledItem("No models loaded")
	for range maxModelSlots {
		a.models = append(a.models, a.newModelSlot())
	}
	a.unloadAll = systray.AddMenuItem("Unload All Models", "")
	systray.AddSeparator()
	a.startStop = systray.AddMenuItem("Start", "")
	a.restart = systray.AddMenuItem("Restart", "")
	a.pauseItem = systray.AddMenuItem("Pause All",
		"Unloads every local model, and turns requests for them away until resumed. Peer models still work.")
	systray.AddSeparator()
	a.logsMenu = systray.AddMenuItem("Logs", "")
	a.openLauncherLog = a.logsMenu.AddSubMenuItem("Open Launcher Log", "")
	a.showLauncherLog = a.logsMenu.AddSubMenuItem("Show Launcher Log in Finder", "")
	a.openOwnLog = a.logsMenu.AddSubMenuItem("Open llama-swap Log", "")
	a.showOwnLog = a.logsMenu.AddSubMenuItem("Show llama-swap Log in Finder", "")
	a.logsMenu.AddSeparator()
	a.logSettings = a.logsMenu.AddSubMenuItem("Log Settings…", "")
	a.logsMenu.AddSeparator()
	a.collectItem = a.logsMenu.AddSubMenuItem("Collect Diagnostics…", "")
	a.openUI = systray.AddMenuItem("Open llama-swap UI", "")
	systray.AddSeparator()
	a.updateItem = systray.AddMenuItem("", "")
	a.updateItem.Hide()
	a.aboutItem = systray.AddMenuItem("About Llama Swap Launcher", "")
	a.checkItem = systray.AddMenuItem("Check for Updates…", "")
	a.prefsItem = systray.AddMenuItem("Settings…", "")
	a.loginItem = systray.AddMenuItemCheckbox("Launch at Login", "", false)
	systray.AddSeparator()
	a.quitItem = systray.AddMenuItem("Quit", "")
	// Without this, no menu item (not even Quit) works while a dialog is open.
	// Settings' Fetch Models asks a peer for its models from Go.
	// Settings' HTTPS section asks what its files and address make (TODO
	// item 35).
	macos.SetHTTPSDescriber(a.describeHTTPS)
	macos.SetPeerModelsFetcher(func(url, key string) ([]string, int, error) {
		return fetchPeerModels(context.Background(), url, key)
	})
	if !macos.MenuWorksDuringDialogs() {
		a.sup.Logf("the menu won't work while a dialog is open: systray's menu target wasn't found")
	}

	err := a.reloadPrefs()
	a.takeRestarted() // whether this launch is an update restart
	a.restorePause()  // before llama-swap starts, below
	a.startNotices()
	a.startUpdates()
	a.startInstallWatch()
	a.startCertificateWatch() // TODO item 95
	a.render()
	go a.watchStatus()
	go a.handleClicks()
	go a.watchMenuOpens()
	go a.watchUpdatedModels()

	// Not on this goroutine: systray waits for onReady to return before it
	// can quit, and an alert would block it.
	go func() {
		if a.startupErr != nil {
			a.problem("The control socket isn't available", a.startupErr)
		}
		if a.logErr != nil {
			a.problem("A log couldn't be opened", a.logErr)
		}
		if exe, err := os.Executable(); err == nil && strings.Contains(exe, "/AppTranslocation/") {
			a.problem("Move Llama Swap Launcher to Applications", errors.New(
				"macOS is running it from a temporary copy, as it was opened where it was downloaded. "+
					"Launch at Login and llsl would point at a place that disappears. Quit, move the app "+
					"to the Applications folder, and open it from there"))
		}
		switch {
		case err != nil:
			a.problem("Couldn't read the preferences", err)
		case a.currentPrefs().AutoStart && a.ctl != nil: // not without the lock; see main
			a.startAtLaunch()
		}
	}()
}

// onExit runs when macOS terminates the app, at logout for instance.
// systray's own Quit doesn't call it: that just makes systray.Run return,
// and main calls shutdown then.
func (a *app) onExit() {
	macos.ClearCopiedSecret() // on the main thread, so at once
	a.shutdown()
}

// shutdown closes the control socket (removing its file), then stops
// llama-swap. It's safe to call more than once.
func (a *app) shutdown() {
	a.shutdownOnce.Do(func() {
		if a.ctl != nil {
			_ = a.ctl.Close() // best effort at exit; it removes the socket file
		}
		a.sup.Stop()
		// Its problems end with it: none of its notices still apply.
		macos.RemoveAllNotifications()
	})
}

func (a *app) quit() {
	a.quitOnce.Do(func() {
		// Close any open dialog first. systray quits by stopping AppKit's
		// event loop, and while a dialog is open that stops only the
		// dialog's, so the app would keep running. If one won't close,
		// shut down and exit directly: Quit has to quit.
		if !macos.CloseDialogs(5 * time.Second) {
			a.sup.Logf("a dialog wouldn't close; exiting directly")
			a.shutdown()
			os.Exit(0)
		}
		a.sup.Stop()
		// While AppKit's event loop still runs: clearing happens there.
		macos.ClearCopiedSecret()
		systray.Quit()
	})
}

func (a *app) handleClicks() {
	for {
		select {
		case <-a.startStop.ClickedCh:
			if up(a.sup.Status()) {
				go a.sup.Stop()
			} else {
				go a.startLlamaSwap()
			}
		case <-a.pauseItem.ClickedCh:
			go a.togglePause()
		case <-a.restart.ClickedCh:
			go a.restartLlamaSwap()
		case <-a.unloadAll.ClickedCh:
			go a.unloadAllModels()
		case <-a.openLauncherLog.ClickedCh:
			launcher, _ := a.logs.paths()
			a.open(launcher)
		case <-a.showLauncherLog.ClickedCh:
			launcher, _ := a.logs.paths()
			a.reveal(launcher)
		case <-a.openOwnLog.ClickedCh:
			_, own := a.logs.paths()
			a.open(own)
		case <-a.showOwnLog.ClickedCh:
			_, own := a.logs.paths()
			a.reveal(own)
		case <-a.logSettings.ClickedCh:
			go a.openPreferences("logs")
		case <-a.collectItem.ClickedCh:
			go a.collectDiagnostics()
		case <-a.openUI.ClickedCh:
			a.open(uiURL(a.currentPrefs(), a.sup.Status()))
		case <-a.aboutItem.ClickedCh:
			go a.showAbout()
		case <-a.updateItem.ClickedCh:
			go a.updateItemClicked()
		case <-a.checkItem.ClickedCh:
			go a.checkForUpdatesNow()
		case <-a.prefsItem.ClickedCh:
			go a.openPreferences("general")
		case <-a.loginItem.ClickedCh:
			go a.toggleLoginItem()
		case <-a.quitItem.ClickedCh:
			go a.quit()
			return
		}
	}
}

func (a *app) startLlamaSwap() {
	spec, err := a.prepare()
	if err != nil {
		a.problem("Can't start llama-swap", err)
		return
	}
	_ = a.sup.Start(spec) // failures show up through the status
}

// launchWait is how long the app waits at launch for llama-swap's files.
// A ZFS pool imported after login took 15 to 20 seconds on the Mac this
// was made for.
const launchWait = 5 * time.Minute

// startAtLaunch starts llama-swap as the app opens, once its files are
// there: on a disk that mounts after login, such as a ZFS pool, an external
// drive or a network share, they may not be yet (TODO item 91). Meanwhile
// the menu says what it's waiting for, and Stop ends the wait; after
// launchWait it fails, naming the file. A Start from the menu doesn't wait,
// so a mistyped path fails at once.
func (a *app) startAtLaunch() {
	if !a.sup.AwaitFiles(launchFiles(a.currentPrefs()), launchWait) {
		return // the status says why, or Stop or Start ended the wait
	}
	spec, err := a.prepare()
	if err != nil {
		a.sup.Stop() // out of waiting, if it was
		a.problem("Can't start llama-swap", err)
		return
	}
	_ = a.sup.Start(spec) // failures show up through the status
}

// launchFiles are the files llama-swap starts with that the preferences
// name: its binary (unless the app finds it), its config, and the user's
// own config folder. The app's managed folder is the app's own.
func launchFiles(p prefs.Prefs) []string {
	var files []string
	for _, path := range []string{p.BinaryPath(), p.ConfigPath()} {
		if path != "" {
			files = append(files, path)
		}
	}
	if dir := p.ConfigDirPath(""); p.ConfigDirSetting() == prefs.ConfigDirOwn && dir != "" {
		files = append(files, dir)
	}
	if p.HTTPS.On && !p.HTTPS.MadeByApp { // they may be on the same disk (TODO item 35)
		for _, path := range []string{p.CertificatePath(), p.KeyPath()} {
			if path != "" {
				files = append(files, path)
			}
		}
	}
	return files
}

// restartLlamaSwap validates the config first, so a broken config leaves
// the running llama-swap alone.
func (a *app) restartLlamaSwap() {
	spec, err := a.prepare()
	if err != nil {
		a.problem("Can't restart llama-swap", fmt.Errorf("%w. llama-swap was left running as it was", err))
		return
	}
	_ = a.sup.Restart(spec) // failures show up through the status
}

// prepare builds the spec and validates the config.
func (a *app) prepare() (supervisor.Spec, error) {
	return a.prepareFor("")
}

// prepareFor is prepare for files a running llama-swap of version
// (Status.Version) reads without a restart, when it's given: the binary on
// disk may be newer, after "brew upgrade", and the API keys must be given
// as the running one reads them (TODO item 96).
func (a *app) prepareFor(running string) (supervisor.Spec, error) {
	spec, err := a.spec(running)
	if err != nil {
		return spec, err
	}
	return spec, explainInvalid(supervisor.Validate(spec))
}

// spec builds llama-swap's command line from the preferences. It rereads
// the preferences file first, so hand edits apply. The API keys go to
// llama-swap as the binary's version takes them, or running's if given.
func (a *app) spec(running string) (supervisor.Spec, error) {
	if err := a.reloadPrefs(); err != nil {
		return supervisor.Spec{}, err
	}
	p := a.currentPrefs()
	// Hand edits of the log settings apply now too. A log that can't be
	// opened mustn't stop llama-swap: the one before it is kept.
	if err := a.logs.apply(p); err != nil {
		a.sup.Logf("%v; keeping the log as it was", err)
		go a.problem("A log couldn't be opened", err)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return supervisor.Spec{}, err
	}

	bin := p.BinaryPath()
	if bin == "" {
		bin = supervisor.FindBinary("llama-swap", supervisor.SearchDirs(home))
	}
	switch {
	case bin == "":
		return supervisor.Spec{}, errors.New("llama-swap isn't in any of the usual places. Set its location in Settings…")
	case !supervisor.IsExecutable(bin):
		return supervisor.Spec{}, fmt.Errorf("%s isn't an executable file. Set llama-swap's location in Settings…", bin)
	case p.Config == "":
		return supervisor.Spec{}, errors.New("no llama-swap config is set. Choose one in Settings…")
	}
	config := p.ConfigPath()
	if _, err := os.Stat(config); err != nil {
		return supervisor.Spec{}, fmt.Errorf("can't read the config: %w", err)
	}

	// For a start, read patiently, since the version decides how the keys
	// go to llama-swap; a live update goes by the running one's anyway.
	var v, built string
	if running != "" {
		v, built = supervisor.BinaryVersion(bin)
	} else if v, built, err = supervisor.ReadVersion(bin); err != nil {
		a.sup.Logf("can't tell llama-swap's version (%v); the app will ask llama-swap once it's running", err)
	}
	switch n := supervisor.VersionNumber(v); {
	case n > health.TestedVersion:
		a.sup.Logf("llama-swap %s is newer than v%d, the last version this app was tested with. "+
			"If the menu or llsl misbehave, that may be why", v, health.TestedVersion)
	case n > 0 && n < health.MinimumVersion:
		a.sup.Logf("llama-swap %s is older than v%d, the oldest this app works with. "+
			"Parts of the menu and llsl may not work", v, health.MinimumVersion)
	}

	secrets, appKey, err := secretEnv(p)
	if err != nil {
		return supervisor.Spec{}, err
	}
	versionFor := v
	if running != "" {
		versionFor = running
	}
	mode := keyModeFor(p, supervisor.VersionNumber(versionFor))
	if left := leftOut(p, mode); len(left) > 0 && running == "" {
		a.sup.Logf("%s can't be given %s's limits, which take v%d or later, so %s left out until it can: refused, rather than given everything",
			describeVersion(versionFor), strings.Join(left, " and "), health.AuthFileVersion, map[bool]string{true: "it's", false: "they're"}[len(left) == 1])
	}
	auth, err := authFileData(p, secrets, mode, supervisor.VersionNumber(versionFor))
	if err != nil {
		return supervisor.Spec{}, err
	}
	env := map[string]string{}
	maps.Copy(env, p.Env)
	maps.Copy(env, llamaSwapSecrets(p, secrets, mode)) // can't clash: the preferences can't name a variable twice

	listen := p.ListenAddr()
	args := []string{"-config", config, "-listen", listen}
	if p.WatchConfig {
		args = append(args, "-watch-config")
	}
	// HTTPS (TODO item 35): checked here as llama-swap will check it when it
	// starts, which its -validate doesn't, so a pair that doesn't work is
	// refused before the running llama-swap is touched.
	var certificate []byte
	if p.HTTPS.On {
		// The app's own certificate is made or renewed here if need be
		// (TODO item 95).
		certPath, keyPath, err := a.httpsFiles(p)
		if err != nil {
			return supervisor.Spec{}, fmt.Errorf("HTTPS: %w", err)
		}
		info, err := certs.Load(certPath, keyPath, time.Now())
		if err != nil {
			return supervisor.Spec{}, fmt.Errorf("HTTPS: %w. Choose them again under Settings… → Security", err)
		}
		certificate = info.Leaf.Raw
		args = append(args, "-tls-cert-file", certPath, "-tls-key-file", keyPath)
	}
	var files map[string][]byte
	dir := p.ConfigDirPath(a.paths.ManagedConfigDir())
	switch p.ConfigDirSetting() {
	case prefs.ConfigDirOwn:
		if info, err := os.Stat(dir); err != nil || !info.IsDir() {
			return supervisor.Spec{}, fmt.Errorf("the config folder %s isn't there. Choose it again in Settings…", dir)
		}
	case prefs.ConfigDirManaged:
		files = managedFiles(p, mode, a.paths.AuthFile())
	}
	// The authFile while it's used; once it isn't, one written before is
	// emptied, so no keys are left on disk, and none is made.
	authFile := supervisor.AuthFile{Path: a.paths.AuthFile(), Data: auth, InUse: mode != keysEnv}
	if _, err := os.Stat(authFile.Path); !authFile.InUse && err != nil {
		authFile = supervisor.AuthFile{}
	}
	if dir != "" {
		args = append(args, "-config-dir", dir)
	}
	args = append(args, p.Args...)
	return supervisor.Spec{
		Binary:      bin,
		Args:        args,
		Env:         supervisor.BuildEnv(os.Environ(), home, filepath.Dir(bin), env),
		Dir:         filepath.Dir(config),
		Listen:      listen,
		Version:     v,
		Built:       built,
		APIKey:      appKey,
		ConfigDir:   dir,
		ConfigFiles: files,
		AuthFile:    authFile,
		// What the keys file just made lists, for the status.
		KeysRequired: p.ConfigDirSetting() == prefs.ConfigDirManaged && p.ManagesAPIKeys() && len(p.APIKeys) > 0,
		WatchConfig:  p.WatchConfig,
		Certificate:  certificate,
	}, nil
}

func (a *app) currentPrefs() prefs.Prefs {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.prefs
}

func (a *app) reloadPrefs() error {
	p, err := prefs.Load(a.paths.Prefs())
	if err != nil {
		return fmt.Errorf("the preferences file has an error: %w", err)
	}
	a.mu.Lock()
	a.prefs = p
	a.recordPause() // a hand edit may have changed whether it's kept
	a.mu.Unlock()
	return nil
}

func (a *app) watchStatus() {
	last := a.sup.Status()
	for range a.sup.Changed() {
		st := a.sup.Status()
		a.syncMonitor(st)
		a.render()
		// With notifications showing, its notice replaces the alert, and
		// clicking it opens the alert (notices.go).
		if st.State == supervisor.Failed && last.State != supervisor.Failed && !a.notifying() {
			go macos.AlertWithOutput(failureTitle(st), st.Message, a.recentOutput(10))
		}
		if st.State == supervisor.Running && last.State == supervisor.Waiting {
			a.postEvent(noticeRestarted, restartedNotice(last.Message))
		}
		last = st
	}
}

// render updates the whole menu from the supervisor's status and the
// health monitor's snapshot. Both can change at any time, so it always
// reads both.
func (a *app) render() {
	a.renderMu.Lock()
	defer a.renderMu.Unlock()
	st := a.sup.Status()
	snap := a.snapshot()

	a.showMenuBar(lookFor(st, snap))
	text := "llama-swap: " + describe(st, snap)
	if st.Pid != 0 {
		text += fmt.Sprintf(" (pid %d)", st.Pid)
	}
	a.status.SetTitle(text)
	msg := message(st, snap)
	if msg == "" {
		msg = openWarning(a.currentPrefs(), st, snap)
	}
	if msg == "" && describe(st, snap) == "paused" {
		msg = "Inference is paused: llama-swap has unloaded its local models, and turns requests for them away " +
			"until Resume All. Peer models still work."
	}
	a.showDetail(msg)
	a.mu.Lock()
	fault := a.lastFault
	a.mu.Unlock()
	if fault != nil {
		a.faultItem.SetTitle(faultLine(fault, time.Now()))
		a.faultItem.Show()
	}
	// Everything but Quit waits while Preferences is open.
	idle := !a.inDialog.Load()
	a.renderModels(st, snap, idle)
	a.renderLoginItem()

	if up(st) {
		a.startStop.SetTitle("Stop")
	} else {
		a.startStop.SetTitle("Start")
	}
	enable(a.startStop, idle && (up(st) || st.State == supervisor.Stopped || st.State == supervisor.Failed))
	enable(a.restart, idle && up(st) && st.State != supervisor.Pending) // nothing to restart yet
	// Pause All or Resume All, except for a llama-swap known to be too old
	// to have them.
	if n := supervisor.VersionNumber(st.Version); n > 0 && n < health.PauseVersion {
		a.pauseItem.Hide()
	} else {
		if snap.Paused {
			a.pauseItem.SetTitle("Resume All")
		} else {
			a.pauseItem.SetTitle("Pause All")
		}
		enable(a.pauseItem, idle && st.State == supervisor.Running && snap.Healthy && snap.CanPause)
		a.pauseItem.Show()
	}
	enable(a.logsMenu, idle)
	// llama-swap's own log, only while its output has a file of its own.
	launcher, own := a.logs.paths()
	for _, item := range []*systray.MenuItem{a.openOwnLog, a.showOwnLog} {
		if own != "" && own != launcher {
			item.Show()
		} else {
			item.Hide()
		}
	}
	enable(a.openUI, idle && st.State == supervisor.Running && snap.Healthy)
	enable(a.aboutItem, idle)
	enable(a.prefsItem, idle)
	enable(a.checkItem, idle)
	if title := a.updateMenuTitle(); title != "" {
		a.updateItem.SetTitle(title)
		enable(a.updateItem, idle)
		a.updateItem.Show()
	} else {
		a.updateItem.Hide()
	}
	a.noticesChanged() // the standing notices follow the same state
}

// showAbout shows the About panel.
func (a *app) showAbout() {
	macos.ActivateForUser()
	macos.ShowAbout(version, aboutCredits(buildDate, a.sup.Status()), homepage)
}

// aboutCredits returns the About panel's lines under the app's version:
// the app's build date, then llama-swap's version and build date while it
// runs, then the license, a line apart so it doesn't read as llama-swap's.
func aboutCredits(buildDate string, st supervisor.Status) []string {
	var credits []string
	if buildDate != "" {
		credits = append(credits, "Built "+buildDate)
	}
	if st.State == supervisor.Running && st.Version != "" {
		// The version's first word, without the commit in brackets: a
		// release is then a bare "v269", and a build from source shows
		// git's "v269-2-g581d29".
		credits = append(credits, "Running: llama-swap "+strings.Fields(st.Version)[0])
		if t, err := time.Parse(time.RFC3339, st.Built); err == nil {
			// In UTC, like the app's own build date.
			credits = append(credits, "llama-swap built "+t.UTC().Format(time.DateOnly))
		}
	}
	if len(credits) > 0 {
		credits = append(credits, "")
	}
	return append(credits, "MIT License")
}

// recentOutput returns up to n of llama-swap's last output lines, leaving
// out the app's own health checks, as its log does.
func (a *app) recentOutput(n int) []string {
	lines := slices.DeleteFunc(a.sup.RecentOutput(n+20), func(l string) bool {
		return health.IsCheckLine([]byte(l))
	})
	return lines[max(0, len(lines)-n):]
}

// describe says what llama-swap is doing, in a few words.
func describe(st supervisor.Status, snap health.Snapshot) string {
	if st.State != supervisor.Running {
		return st.State.String()
	}
	switch {
	case snap.Healthy && snap.Paused:
		return "paused"
	case snap.Healthy:
		return "ready"
	case snap.Problem != "":
		return "running" // but the app can't follow it; message says why
	case snap.WasHealthy:
		return "not responding"
	}
	return "starting"
}

// message explains the state, when that's worth saying: the supervisor's
// reason, or why llama-swap refused the app.
func message(st supervisor.Status, snap health.Snapshot) string {
	if st.Message == "" && st.State == supervisor.Running {
		return snap.Problem
	}
	return st.Message
}

// problem shows err in the menu and in an alert.
func (a *app) problem(title string, err error) {
	a.sup.Logf("%s: %v", title, err)
	a.showDetail(err.Error())
	macos.Alert(title, err.Error())
}

// reveal shows a file in the Finder, selected, so it can be dragged into a
// terminal for its path.
func (a *app) reveal(path string) {
	if err := exec.Command("/usr/bin/open", "-R", path).Run(); err != nil { // #nosec G204 -- fixed binary; path is one of the app's logs
		a.sup.Logf("can't show %s in the Finder: %v", path, err)
	}
}

// open hands a file or URL to LaunchServices, which opens it in the
// default app.
func (a *app) open(target string) {
	if err := exec.Command("/usr/bin/open", target).Run(); err != nil { // #nosec G204 -- fixed binary; target is the app's log file or llama-swap's UI URL
		a.sup.Logf("can't open %s: %v", target, err)
	}
}

// uiURL is the web UI's address, for the menu's Open llama-swap UI. Over
// HTTPS it uses a name the certificate covers (linkHost), as a browser
// checks it, where plain HTTP keeps the local address.
func uiURL(p prefs.Prefs, st supervisor.Status) string {
	if !st.HTTPS() {
		return "http://" + localAddr(p.ListenAddr()) + "/ui"
	}
	_, port, _ := net.SplitHostPort(st.Listen)
	return "https://" + net.JoinHostPort(linkHost(p, st.Certificate), port) + "/ui"
}

// linkHost is the name for links to a llama-swap serving HTTPS with the
// certificate leaf (DER): the preference's, or one the certificate covers
// (certs.Info.LinkHost), or else the local address.
func linkHost(p prefs.Prefs, leaf []byte) string {
	if p.HTTPS.LinkHost != "" {
		return p.HTTPS.LinkHost
	}
	if p.HTTPS.MadeByApp {
		return madeLinkHost(p, leaf)
	}
	if cert, err := x509.ParseCertificate(leaf); err == nil {
		hostname, _ := os.Hostname()
		if h := (certs.Info{Leaf: cert}).LinkHost(hostname); h != "" {
			return h
		}
	}
	host, _, _ := net.SplitHostPort(localAddr(p.ListenAddr()))
	return host
}

// baseURL is where the app's own requests reach the running llama-swap:
// its local address, over HTTPS when it serves that.
func baseURL(st supervisor.Status) string {
	if st.HTTPS() {
		return "https://" + localAddr(st.Listen)
	}
	return "http://" + localAddr(st.Listen)
}

// trusting caches clientFor's HTTPS client, for the certificate it trusts.
var trusting struct {
	sync.Mutex
	leaf   []byte
	client *http.Client
}

// clientFor is the client for the app's requests to the running llama-swap:
// direct, and over HTTPS trusting exactly the certificate it was started
// with (health.NewClientTrusting).
func clientFor(st supervisor.Status) *http.Client {
	if !st.HTTPS() {
		return direct
	}
	trusting.Lock()
	defer trusting.Unlock()
	if trusting.client == nil || !bytes.Equal(trusting.leaf, st.Certificate) {
		trusting.leaf, trusting.client = st.Certificate, health.NewClientTrusting(st.Certificate)
	}
	return trusting.client
}

// localAddr turns a listen address into one to connect to: a wildcard host
// means this machine.
func localAddr(listen string) string {
	host, port, err := net.SplitHostPort(listen)
	if err != nil {
		return prefs.DefaultListen
	}
	if host == "" || host == "0.0.0.0" || host == "::" {
		host = "127.0.0.1"
	}
	return net.JoinHostPort(host, port)
}

func disabledItem(title string) *systray.MenuItem {
	item := systray.AddMenuItem(title, "")
	item.Disable()
	return item
}

// up reports whether llama-swap is running, about to be again after a
// crash, or waiting at launch for its files: what Stop acts on.
func up(st supervisor.Status) bool {
	return st.State == supervisor.Running || st.State == supervisor.Waiting || st.State == supervisor.Pending
}

func enable(item *systray.MenuItem, on bool) {
	if on {
		item.Enable()
	} else {
		item.Disable()
	}
}

// detailLines and detailWidth bound the status's explanation in the menu:
// menu items don't wrap, and one long item makes the whole menu that wide.
const detailLines, detailWidth = 4, 64

// showDetail shows msg under the status, wrapped over the detail lines, or
// hides them if it's empty. The full text is also each line's tooltip.
func (a *app) showDetail(msg string) {
	msg = strings.ToValidUTF8(msg, "\uFFFD") // it can quote llama-swap's output; see macos.cString
	lines := wrap(msg, detailWidth, len(a.details))
	for i, item := range a.details {
		if i < len(lines) {
			item.SetTitle(lines[i])
			item.SetTooltip(msg)
			item.Show()
		} else {
			item.Hide()
		}
	}
}

// wrap breaks s into lines of at most width characters, at spaces where it
// can, and keeps at most max of them, ending the last with "…" if any text
// is left out.
func wrap(s string, width, max int) []string {
	var lines []string
	var line []rune
	for _, word := range strings.Fields(s) {
		w := []rune(word)
		if len(line) > 0 && len(line)+1+len(w) > width {
			lines = append(lines, string(line))
			line = nil
		}
		for len(w) > width { // a word too long for a line, such as a path
			lines = append(lines, string(w[:width]))
			w = w[width:]
		}
		if len(line) > 0 {
			line = append(line, ' ')
		}
		line = append(line, w...)
	}
	if len(line) > 0 {
		lines = append(lines, string(line))
	}
	if len(lines) > max {
		lines = lines[:max]
		last := []rune(lines[max-1])
		lines[max-1] = string(last[:min(len(last), width-1)]) + "…"
	}
	return lines
}
