package main

// The Preferences dialog: turning the preferences into the dialog's text
// fields and back, checking what was entered, and applying it.

import (
	"bytes"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/alron/llama-swap-mac-launcher/internal/health"
	"github.com/alron/llama-swap-mac-launcher/internal/macos"
	"github.com/alron/llama-swap-mac-launcher/internal/prefs"
	"github.com/alron/llama-swap-mac-launcher/internal/supervisor"
)

// openPreferences shows the Preferences dialog, unless it's already open.
// While it, or an alert it led to, is up, the menu offers only Quit (see
// render), so nothing else changes the preferences or llama-swap meanwhile.
// tab is the tab to show first: "general", "secrets" or "logs".
func (a *app) openPreferences(tab string) {
	if !a.inDialog.CompareAndSwap(false, true) {
		return
	}
	macos.ActivateForUser() // first, while the click still counts
	a.render()
	restart := a.editPreferences(tab)
	a.inDialog.Store(false)
	a.render()
	if restart {
		a.restartLlamaSwap() // a new process gets a new monitor, with the new health settings
	}
}

// editPreferences shows the dialog until it's cancelled, or what was
// entered checks out and is saved. Entries that don't check out get an
// alert saying why, then the dialog comes back with them and the reason.
// It reports whether the user chose to restart llama-swap with the result.
func (a *app) editPreferences(tab string) (restart bool) {
	if err := a.reloadPrefs(); err != nil {
		macos.Alert("Can't open Settings",
			sentence(err.Error())+". Fix it in a text editor, or delete the file to start from the defaults.")
		return false
	}
	old := a.currentPrefs()
	oldSecrets, err := readSecrets(old)
	if err != nil {
		macos.Alert("Can't open Settings", sentence(err.Error()))
		return false
	}
	home, _ := os.UserHomeDir()
	form := formFrom(old, oldSecrets)
	form.Tab = tab
	launcherLog, ownLog := prefs.Prefs{}.LogPaths(a.paths.LogDir)
	form.DefaultLauncherLog, form.DefaultLlamaSwapLog = prefs.AbbreviateHome(launcherLog), prefs.AbbreviateHome(ownLog)
	form.FoundBinary = prefs.AbbreviateHome(supervisor.FindBinary("llama-swap", supervisor.SearchDirs(home)))
	form.ManagedConfigDir = a.paths.ManagedConfigDir()
	form.LlamaSwapVersion = a.llamaSwapVersion(old, home)
	form.File = a.paths.Prefs()
	form.NotificationsBlocked = macos.NotificationSettings().Blocked()
	form.HomebrewManaged, form.HomebrewHelp = a.updates.homebrew, homebrewHelp
	wiredNow := a.wiredState()
	fillWiredForm(&form, wiredNow)

	for {
		edited, result, err := macos.Preferences(form)
		if err != nil {
			a.problem("The Settings window failed", err)
			return false
		}
		if result == macos.PreferencesCancel {
			return false
		}
		p, secrets, err := prefsFrom(edited)
		if err == nil {
			err = checkPaths(p, a.paths.ManagedConfigDir())
		}
		var wiredWanted wiredWant
		if err == nil {
			wiredWanted, err = wiredFrom(edited, wiredNow)
		}
		if err != nil {
			form = edited
			form.Error = sentence(err.Error())
			form.Tab = "general"
			switch {
			case errors.As(err, new(keyError)):
				form.Tab = "keys"
			case errors.As(err, new(secretError)):
				form.Tab = "secrets"
			case errors.As(err, new(logError)):
				form.Tab = "logs"
			case errors.As(err, new(peerError)):
				form.Tab = "peers"
			case errors.As(err, new(corsError)), errors.As(err, new(httpsError)):
				form.Tab = "security"
			case errors.As(err, new(signInError)):
				form.Tab = "signin"
			case errors.As(err, new(tweakError)):
				form.Tab = "tweaks"
			}
			macos.Alert("These preferences can't be saved", form.Error)
			continue
		}
		// Opening llama-swap to the network without a key is worth a
		// second look, when this Save is what does it.
		if opensWithoutKey(old, p) && !macos.Confirm("Open llama-swap to the network without an API key?",
			"Listening on "+p.ListenAddr()+", llama-swap can be reached from other machines, and with no API key, "+
				"anyone who can reach it, on this network or any other this Mac joins, can use it: run and unload "+
				"models, and read its logs. To require a key, add one under API Keys, and list it in llama-swap's "+
				`config as apiKeys: ["${env.`+prefs.KeyPrefix+`NAME}"].`,
			"Save Anyway", "Back") {
			form = edited
			form.Error = ""
			form.Tab = "general"
			continue
		} else if opensWithUnlistedKeys(old, p) && !macos.Confirm("Open llama-swap to the network?",
			"Listening on "+p.ListenAddr()+", llama-swap can be reached from other machines. The app has API keys, "+
				"but isn't listing them for llama-swap (Require these keys in llama-swap, on the API Keys tab, is off), "+
				"so they protect it only if its own config lists them. Otherwise anyone who can reach it can use it.",
			"Save Anyway", "Back") {
			form = edited
			form.Error = ""
			form.Tab = "general"
			continue
		} else if stopsRequiringKeys(old, p) && !macos.Confirm("Stop requiring the API keys?",
			"llama-swap listens on "+p.ListenAddr()+", where other machines can reach it. Without the keys the app "+
				"manages, it asks for none unless its own config lists some, and anyone who can reach it can use it.",
			"Save Anyway", "Back") {
			form = edited
			form.Error = ""
			form.Tab = "keys"
			continue
		}
		// The secrets first: preferences naming one the keychain lacks
		// would stop llama-swap from starting.
		if err := saveSecrets(oldSecrets, secrets); err != nil {
			a.problem("Couldn't save the secrets", err)
			return false
		}
		if err := p.Save(a.paths.Prefs()); err != nil {
			a.problem("Couldn't save the preferences", err)
			return false
		}
		a.sup.Logf("preferences saved")
		a.mu.Lock()
		a.prefs = p
		a.recordPause() // kept on disk, or not, as the Tweaks tab now says
		a.mu.Unlock()
		a.notificationsSaved(old.Notifies(), p.Notifies())
		a.updatesChanged() // a daily check just turned on is due at once
		// The logs move at once; the writers switch between lines.
		if err := a.logs.apply(p); err != nil {
			a.problem("A log couldn't be opened", err)
		}
		a.render() // the Logs submenu
		// The GPU's memory limit last, once the rest is saved: it asks the
		// person to confirm a change, and declining keeps the rest.
		a.applyWired(wiredWanted)
		return a.applyPrefs(old, p, oldSecrets, secrets)
	}
}

// llamaSwapVersion is the version number of the llama-swap that p's API
// keys are for, which decides what the API Keys tab offers (TODO item 96):
// the running one's, or else the binary's; 0 if unknown.
func (a *app) llamaSwapVersion(p prefs.Prefs, home string) int {
	if st := a.sup.Status(); st.State == supervisor.Running || st.State == supervisor.Waiting {
		return supervisor.VersionNumber(st.Version)
	}
	bin := p.BinaryPath()
	if bin == "" {
		bin = supervisor.FindBinary("llama-swap", supervisor.SearchDirs(home))
	}
	if bin == "" {
		return 0
	}
	v, _ := supervisor.BinaryVersion(bin)
	return supervisor.VersionNumber(v)
}

// applyPrefs puts changed settings into effect, with the secrets' values
// before and after (by variable). If llama-swap is running and something
// it runs with changed, either it takes the change itself (the authFile,
// or with a watching llama-swap the app's config files), or the app offers
// to restart it and reports whether the user wants that. If only the
// health settings changed, it restarts the health monitor.
func (a *app) applyPrefs(old, p prefs.Prefs, oldSecrets, secrets map[string]string) (restart bool) {
	st := a.sup.Status()
	if st.State != supervisor.Running && st.State != supervisor.Waiting {
		return false // the next start uses the new settings
	}
	// The API keys as the running llama-swap takes them (TODO item 96):
	// only those in its environment need a restart to change.
	running := supervisor.VersionNumber(st.Version)
	oldMode, mode := keyModeFor(old, running), keyModeFor(p, running)
	detail := "It keeps running with the old ones until it restarts."
	switch {
	case restartNeeded(old, p) || !maps.Equal(llamaSwapSecrets(old, oldSecrets, oldMode), llamaSwapSecrets(p, secrets, mode)):
	case !managedFilesChanged(old, p, oldMode, mode, a.paths.AuthFile()):
		detail = ""
		if mode != keysEnv && authFileChanged(old, p, oldSecrets, secrets, oldMode, mode, running) {
			a.updateAuthFile(st.Version)
		}
	case st.State == supervisor.Running && st.WatchConfig:
		// llama-swap would reload the files itself, but a reload cuts off
		// requests in progress, where a restart lets them finish (v266).
		// So it only reloads while idle; otherwise, or if the app can't
		// tell, it asks as before.
		snap, ok := a.healthFor(st.Pid)
		if ok && snap.Healthy && len(snap.InFlight) == 0 {
			a.reloadConfigFiles()
			detail = ""
		} else if busy := snap.Busy(""); ok && len(busy) > 0 {
			detail = "llama-swap would reload them itself, but that would cut off " + describeRequests(busy) +
				"; a restart lets them finish first. Until it restarts, it keeps running with the old settings."
		}
	}
	if detail != "" && macos.Confirm("Restart llama-swap with the new settings?", detail, "Restart Now", "Later") {
		return true
	}
	if old.HealthCheckSeconds != p.HealthCheckSeconds || old.HealthCheckSkipWhenActive != p.HealthCheckSkipWhenActive {
		a.restartMonitor()
	}
	return false
}

// reloadConfigFiles writes the app's files in its config folder for a
// running llama-swap that watches it, which reloads them. They're checked
// first, as for a restart, so a bad one leaves llama-swap as it was.
func (a *app) reloadConfigFiles() {
	spec, err := a.prepareFor(a.sup.Status().Version)
	if err == nil {
		err = a.sup.UpdateConfigFiles(spec)
	}
	if err != nil {
		a.problem("Can't apply the new settings", fmt.Errorf("%w. llama-swap was left running as it was", err))
		return
	}
	a.sup.Logf("updated the files in llama-swap's config folder; llama-swap reloads them itself")
}

// updateAuthFile writes the authFile for a running llama-swap of version,
// which re-reads it itself: no restart, no reload (TODO item 96). The app
// checks the file as it makes it, since llama-swap's -validate doesn't.
func (a *app) updateAuthFile(version string) {
	spec, err := a.spec(version)
	if err == nil {
		err = a.sup.UpdateAuthFile(spec)
	}
	if err != nil {
		a.problem("Can't apply the new API keys", fmt.Errorf("%w. llama-swap keeps the keys it had", err))
		return
	}
	a.sup.Logf("updated the API keys' file; llama-swap re-reads it itself")
}

// restartNeeded reports whether a setting changed that llama-swap only
// reads when it starts: its binary, flags or environment. The secrets in
// its environment (llamaSwapSecrets) the caller compares, values included:
// the API keys there, and the secret variables.
func restartNeeded(old, p prefs.Prefs) bool {
	// The paths compared expanded: Settings shows and saves one in the home
	// folder starting "~/", which is no change from the whole path.
	return old.BinaryPath() != p.BinaryPath() || old.ConfigPath() != p.ConfigPath() || old.ListenAddr() != p.ListenAddr() ||
		!slices.Equal(old.Args, p.Args) || old.WatchConfig != p.WatchConfig ||
		old.ConfigDirPath("") != p.ConfigDirPath("") || old.ConfigDirSetting() != p.ConfigDirSetting() ||
		!maps.Equal(old.Env, p.Env) ||
		// HTTPS's files are read only at start (TODO item 35); the address
		// for links isn't llama-swap's.
		old.HTTPS.On != p.HTTPS.On || (p.HTTPS.On && (old.HTTPS.MadeByApp != p.HTTPS.MadeByApp ||
		(!p.HTTPS.MadeByApp && (old.CertificatePath() != p.CertificatePath() || old.KeyPath() != p.KeyPath()))))
}

// managedFilesChanged reports whether the files the app writes in its
// managed config folder change, with the API keys given to llama-swap in
// oldMode and mode, and authPath the authFile's: the keys, the peers and
// the web pages. Without the managed folder they aren't used, and nothing
// changes.
func managedFilesChanged(old, p prefs.Prefs, oldMode, mode keyMode, authPath string) bool {
	return p.ConfigDirSetting() == prefs.ConfigDirManaged &&
		!maps.EqualFunc(managedFiles(old, oldMode, authPath), managedFiles(p, mode, authPath), bytes.Equal)
}

// authFileChanged reports whether the authFile changes, with the secrets'
// values before and after (by variable), for a llama-swap of version. One
// that can't be made counts as changed, so writing it reports why.
func authFileChanged(old, p prefs.Prefs, oldSecrets, secrets map[string]string, oldMode, mode keyMode, version int) bool {
	before, err1 := authFileData(old, oldSecrets, oldMode, version)
	after, err2 := authFileData(p, secrets, mode, version)
	return err1 != nil || err2 != nil || !bytes.Equal(before, after)
}

// shownTimeout is a peer timeout as the dialog shows it: llama-swap's
// default when it isn't set.
func shownTimeout(v *int, def int) string {
	if v == nil {
		return strconv.Itoa(def)
	}
	return strconv.Itoa(*v)
}

// timeoutFrom reads a peer timeout from the dialog. Blank, or the default,
// is nil: it's left to llama-swap.
func timeoutFrom(peer, name, s string, def int) (*int, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, nil
	}
	n, err := strconv.Atoi(s)
	if err != nil || n < 0 {
		return nil, peerError{fmt.Errorf("peers: %s's %s: %q isn't a whole number of seconds; 0 means no limit", peer, name, s)}
	}
	if n == def {
		return nil, nil
	}
	return &n, nil
}

// keyError, secretError, logError, peerError, corsError and signInError
// are problems on the API Keys, Secrets, Logs, Peers, Security and Sign-In
// tabs, so the dialog comes back there.
type (
	keyError    struct{ error }
	secretError struct{ error }
	logError    struct{ error }
	peerError   struct{ error }
	corsError   struct{ error }
	signInError struct{ error }
)

// formFrom shows p, with its secrets' values (by variable), as the
// dialog's fields.
func formFrom(p prefs.Prefs, secrets map[string]string) macos.PreferencesForm {
	keys := []macos.APIKeyField{}
	for _, name := range p.APIKeys {
		k := macos.APIKeyField{Name: name, Value: secrets[prefs.KeyPrefix+name]}
		if a, ok := p.APIKeyAccess[name]; ok {
			k.Access = &macos.AccessField{Operator: a.Operator, Inference: a.Inference, Upstream: a.Upstream, Models: strings.Join(a.Models, "\n")}
		}
		keys = append(keys, k)
	}
	vars := []macos.SecretField{}
	for _, name := range p.SecretEnv {
		vars = append(vars, macos.SecretField{Name: name, Value: secrets[name]})
	}
	peers := []macos.PeerField{}
	for _, peer := range p.Peers {
		peers = append(peers, macos.PeerField{
			Name: peer.Name, URL: peer.URL, KeyVariable: peer.KeyVariable, Models: peer.Models, CustomModels: peer.CustomModels,
			Disabled:       peer.Disabled,
			ResponseHeader: shownTimeout(peer.Timeouts.ResponseHeader, prefs.DefaultResponseHeader),
			Connect:        shownTimeout(peer.Timeouts.Connect, prefs.DefaultConnect),
			KeepAlive:      shownTimeout(peer.Timeouts.KeepAlive, prefs.DefaultKeepAlive),
		})
	}
	env := []macos.SecretField{}
	for _, name := range slices.Sorted(maps.Keys(p.Env)) {
		env = append(env, macos.SecretField{Name: name, Value: p.Env[name]})
	}
	seconds := ""
	if p.HealthCheckSeconds > 0 {
		seconds = strconv.Itoa(p.HealthCheckSeconds)
	}
	listenHost, listenPort := splitListen(p.Listen)
	return macos.PreferencesForm{
		ListenHost: listenHost,
		ListenPort: listenPort,
		// Paths in the home folder are shown starting "~/", and saved so
		// (TODO item 62); everything that uses them expands it.
		Binary:                    prefs.AbbreviateHome(p.Binary),
		Config:                    prefs.AbbreviateHome(p.Config),
		Args:                      strings.Join(p.Args, "\n"),
		Env:                       env,
		WatchConfig:               p.WatchConfig,
		ConfigDirMode:             p.ConfigDirSetting(),
		ConfigDir:                 prefs.AbbreviateHome(p.ConfigDir),
		ManageAPIKeys:             p.ManageAPIKeys,
		HealthCheckSeconds:        seconds,
		HealthCheckSkipWhenActive: p.HealthCheckSkipWhenActive,
		UnloadOnGPUFault:          p.UnloadOnGPUFault,
		MarkUpdatedModels:         p.MarkUpdatedModels,
		AutoStart:                 p.AutoStart,
		APIKeys:                   keys,
		AppAPIKey:                 p.AppKey(),
		SecretEnv:                 vars,
		Peers:                     peers,
		CORSRestrict:              p.CORS.Restrict,
		CORSOrigins:               strings.Join(p.CORS.AllowedOrigins, "\n"),
		CORSAllowCredentials:      p.CORS.AllowCredentials,
		CORSAllowPrivateNetwork:   p.CORS.AllowPrivateNetwork,
		CORSMaxAge:                shownTimeout(p.CORS.MaxAge, prefs.DefaultCORSMaxAge),
		HTTPS:                     p.HTTPS.On,
		HTTPSMadeByApp:            p.HTTPS.MadeByApp,
		HTTPSCertificate:          prefs.AbbreviateHome(p.HTTPS.Certificate),
		HTTPSKey:                  prefs.AbbreviateHome(p.HTTPS.Key),
		HTTPSLinkHost:             p.HTTPS.LinkHost,
		SessionTTL:                p.UISession.TTL(),
		SessionMaxLifetime:        p.UISession.MaxLifetime(),
		SessionStops:              prefs.SessionStops,
		SessionKeep:               p.UISession.KeepSignedIn,
		SessionSecret:             secrets[prefs.SessionSecretVariable],
		SessionVersion:            health.UISessionVersion,
		PeerTimeoutDefaults: macos.PeerField{
			ResponseHeader: strconv.Itoa(prefs.DefaultResponseHeader),
			Connect:        strconv.Itoa(prefs.DefaultConnect),
			KeepAlive:      strconv.Itoa(prefs.DefaultKeepAlive),
		},
		LauncherLog:            prefs.AbbreviateHome(p.LauncherLog),
		LlamaSwapLog:           p.LogMode(),
		LlamaSwapLogFile:       prefs.AbbreviateHome(p.LlamaSwapLogFile),
		ClipboardSeconds:       p.ClipboardSeconds(),
		KeepPausedOnRestart:    p.KeepsPause(),
		KeepPausedOnAppRestart: p.KeepPausedOnAppRestart,
		Notifications:          p.Notifies(),
		CheckForUpdates:        p.CheckForUpdates,
		RestartOnUpdate:        p.RestartsOnUpdate(),
		NotifyOnUpdateRestart:  p.NotifyOnUpdateRestart,
		KeyPrefix:              prefs.KeyPrefix,
		Tab:                    "general",
	}
}

// prefsFrom reads the dialog's fields back into preferences and the
// secrets' values (by variable), and checks them.
func prefsFrom(f macos.PreferencesForm) (prefs.Prefs, map[string]string, error) {
	p, err := generalFrom(f)
	if err != nil {
		return p, nil, err
	}
	secrets := map[string]string{}
	p.APIKeys = []string{}
	owner := map[string]string{} // variable by key
	var access map[string]prefs.KeyAccess
	for i, k := range f.APIKeys {
		name, value := strings.TrimSpace(k.Name), strings.TrimSpace(k.Value)
		v := prefs.KeyPrefix + name
		switch {
		case name == "":
			return p, nil, keyError{fmt.Errorf("API keys, row %d: give the key a name", i+1)}
		case !prefs.ValidKeyName(name):
			return p, nil, keyError{fmt.Errorf("API keys: %s can only have capital letters, digits and underscores after %s", v, prefs.KeyPrefix)}
		case secrets[v] != "":
			return p, nil, keyError{fmt.Errorf("API keys: %s is listed twice", v)}
		case value == "":
			return p, nil, keyError{fmt.Errorf("API keys: %s has no key. Type or paste one, or use Generate", v)}
		case strings.ContainsFunc(value, unicode.IsSpace):
			return p, nil, keyError{fmt.Errorf("API keys: %s's key has spaces in it", v)}
		case strings.Contains(value, "${"):
			// llama-swap fills in ${…} in its config, values included.
			return p, nil, keyError{fmt.Errorf("API keys: %s's key has ${ in it, which llama-swap would try to fill in", v)}
		case owner[value] != "":
			// llama-swap's authFile takes each key once (TODO item 96).
			return p, nil, keyError{fmt.Errorf("API keys: %s and %s are the same key; give each its own", owner[value], v)}
		}
		owner[value] = v
		secrets[v] = value
		p.APIKeys = append(p.APIKeys, name)
		if a := k.Access; a != nil {
			if access == nil {
				access = map[string]prefs.KeyAccess{}
			}
			ka := prefs.KeyAccess{Operator: a.Operator, Inference: a.Inference, Upstream: a.Upstream}
			for _, m := range lines(a.Models) {
				ka.Models = append(ka.Models, strings.TrimSpace(m))
			}
			access[name] = ka
		}
	}
	if _, ok := secrets[prefs.KeyPrefix+f.AppAPIKey]; ok && f.AppAPIKey != "" {
		p.AppAPIKey = f.AppAPIKey
	}
	// The app's own key keeps everything, whatever its row said before it
	// became the app's.
	delete(access, p.AppKey())
	if len(access) > 0 {
		p.APIKeyAccess = access
	}
	p.SecretEnv = []string{}
	for i, sv := range f.SecretEnv {
		name, value := strings.TrimSpace(sv.Name), strings.TrimSpace(sv.Value)
		_, plain := p.Env[name]
		switch {
		case name == "":
			return p, nil, secretError{fmt.Errorf("secret variables, row %d: give the variable a name", i+1)}
		case !prefs.ValidVariable(name):
			return p, nil, secretError{fmt.Errorf("secret variables: %q isn't a valid variable name", name)}
		case strings.HasPrefix(name, prefs.KeyPrefix):
			return p, nil, secretError{fmt.Errorf("secret variables: %s starts with %s, which is kept for API keys", name, prefs.KeyPrefix)}
		case plain:
			return p, nil, secretError{fmt.Errorf("secret variables: %s is in Environment on the General tab too; keep one", name)}
		case secrets[name] != "":
			return p, nil, secretError{fmt.Errorf("secret variables: %s is listed twice", name)}
		case value == "":
			return p, nil, secretError{fmt.Errorf("secret variables: %s has no value", name)}
		}
		secrets[name] = value
		p.SecretEnv = append(p.SecretEnv, name)
	}
	p.Peers = []prefs.Peer{}
	for i, f := range f.Peers {
		peer := prefs.Peer{Name: strings.TrimSpace(f.Name), URL: strings.TrimSpace(f.URL), KeyVariable: f.KeyVariable, Models: f.Models,
			CustomModels: f.CustomModels, Disabled: f.Disabled}
		switch {
		case peer.Name == "":
			return p, nil, peerError{fmt.Errorf("peers, row %d: give the peer a name", i+1)}
		case peer.URL == "":
			return p, nil, peerError{fmt.Errorf("peers: give %s's URL, such as http://192.168.1.20:8080", peer.Name)}
		case len(peer.Models) == 0 && len(peer.CustomModels) == 0:
			return p, nil, peerError{fmt.Errorf("peers: tick at least one of %s's models. Fetch Models lists them", peer.Name)}
		}
		var err error
		if peer.Timeouts.ResponseHeader, err = timeoutFrom(peer.Name, "wait for a reply", f.ResponseHeader, prefs.DefaultResponseHeader); err != nil {
			return p, nil, err
		}
		if peer.Timeouts.Connect, err = timeoutFrom(peer.Name, "connect timeout", f.Connect, prefs.DefaultConnect); err != nil {
			return p, nil, err
		}
		if peer.Timeouts.KeepAlive, err = timeoutFrom(peer.Name, "keep-alive", f.KeepAlive, prefs.DefaultKeepAlive); err != nil {
			return p, nil, err
		}
		if !peer.Disabled && strings.Contains(secrets[peer.KeyVariable], "${") {
			// llama-swap fills in ${…} in the key it sends.
			return p, nil, peerError{fmt.Errorf("peers: %s's key, the secret variable %s, has ${ in it, which llama-swap would try to fill in",
				peer.Name, peer.KeyVariable)}
		}
		p.Peers = append(p.Peers, peer)
	}
	p.CORS = prefs.CORS{
		Restrict:            f.CORSRestrict,
		AllowedOrigins:      []string{},
		AllowCredentials:    f.CORSAllowCredentials,
		AllowPrivateNetwork: f.CORSAllowPrivateNetwork,
	}
	for _, line := range lines(f.CORSOrigins) {
		p.CORS.AllowedOrigins = append(p.CORS.AllowedOrigins, strings.TrimSpace(line))
	}
	if p.CORS.MaxAge, err = timeoutFrom("", "", f.CORSMaxAge, prefs.DefaultCORSMaxAge); err != nil {
		return p, nil, corsError{fmt.Errorf("security: the preflight cache, %q, isn't a whole number of seconds", strings.TrimSpace(f.CORSMaxAge))}
	}
	if p.HTTPS, err = httpsFrom(f); err != nil {
		return p, nil, err
	}
	if p.UISession, err = sessionFrom(f, secrets); err != nil {
		return p, nil, err
	}
	if err := checkLogs(p); err != nil {
		return p, nil, logError{err}
	}
	if err := p.Validate(); err != nil {
		switch {
		case strings.HasPrefix(err.Error(), "apiKeys:"), strings.HasPrefix(err.Error(), "apiKeyAccess:"),
			strings.HasPrefix(err.Error(), "appApiKey:"):
			return p, nil, keyError{err}
		case strings.HasPrefix(err.Error(), "peers:"):
			return p, nil, peerError{err}
		case strings.HasPrefix(err.Error(), "cors:"):
			return p, nil, corsError{err}
		case strings.HasPrefix(err.Error(), "https:"):
			return p, nil, httpsError{err}
		case strings.HasPrefix(err.Error(), "uiSession:"):
			return p, nil, signInError{err}
		}
		return p, nil, err
	}
	return p, secrets, nil
}

// sessionFrom reads the Sign-In tab (TODO item 97) into p.UISession, and
// the secret into secrets. A lifetime left at llama-swap's default isn't
// set, so it isn't written into its config. The secret is checked while
// sign-ins are kept across restarts, which is when llama-swap uses it;
// with the box unticked it's kept as it is (the maintainer, 2026-12-19),
// so ticking it again brings back the same one, which other llama-swaps
// may share. Only an empty field removes it from the keychain.
func sessionFrom(f macos.PreferencesForm, secrets map[string]string) (prefs.UISession, error) {
	s := prefs.UISession{KeepSignedIn: f.SessionKeep}
	if v := f.SessionTTL; v != prefs.DefaultSessionTTL {
		s.TTLMinutes = &v
	}
	if v := f.SessionMaxLifetime; v != prefs.DefaultSessionMaxLifetime {
		s.MaxLifetimeMinutes = &v
	}
	secret := strings.TrimSpace(f.SessionSecret)
	if s.KeepSignedIn {
		if err := prefs.CheckSessionSecret(secret); err != nil {
			return s, signInError{fmt.Errorf("sign-in: %w", err)}
		}
	}
	if secret != "" {
		secrets[prefs.SessionSecretVariable] = secret
	}
	return s, nil
}

// checkLogs checks the Logs tab's paths: whole paths, in folders that
// exist, and two different files.
func checkLogs(p prefs.Prefs) error {
	for _, f := range []struct{ name, path string }{
		{"launcher log", p.LauncherLog},
		{"llama-swap log", p.LlamaSwapLogFile},
	} {
		if f.path == "" {
			continue
		}
		full := prefs.ExpandHome(f.path)
		if !filepath.IsAbs(full) {
			return fmt.Errorf("%s: %q isn't a whole path, such as ~/Logs/%s; Choose… gives one", f.name, f.path, filepath.Base(full))
		}
		if info, err := os.Stat(filepath.Dir(full)); err != nil || !info.IsDir() {
			return fmt.Errorf("%s: the folder %s isn't there", f.name, filepath.Dir(full))
		}
		if info, err := os.Stat(full); err == nil && info.IsDir() {
			return fmt.Errorf("%s: %s is a folder; give the file's name too", f.name, f.path)
		}
	}
	if launcher, own := p.LogPaths("/"); p.LogMode() == prefs.LogToFile && filepath.Clean(launcher) == filepath.Clean(own) {
		return errors.New("llama-swap log: it's the launcher log too. Give llama-swap's output a file of its own, or put it in the launcher log")
	}
	return nil
}

// generalFrom reads the General tab's fields into preferences.
func generalFrom(f macos.PreferencesForm) (prefs.Prefs, error) {
	p := prefs.Prefs{
		Binary:                    strings.TrimSpace(f.Binary),
		Config:                    strings.TrimSpace(f.Config),
		Listen:                    joinListen(f.ListenHost, f.ListenPort, f.HTTPS),
		Args:                      []string{},
		Env:                       map[string]string{},
		WatchConfig:               f.WatchConfig,
		ConfigDirMode:             f.ConfigDirMode,
		ConfigDir:                 strings.TrimSpace(f.ConfigDir),
		ManageAPIKeys:             f.ManageAPIKeys,
		AutoStart:                 f.AutoStart,
		HealthCheckSkipWhenActive: f.HealthCheckSkipWhenActive,
		UnloadOnGPUFault:          f.UnloadOnGPUFault,
		MarkUpdatedModels:         f.MarkUpdatedModels,
		LauncherLog:               strings.TrimSpace(f.LauncherLog),
		LlamaSwapLog:              f.LlamaSwapLog,
		LlamaSwapLogFile:          strings.TrimSpace(f.LlamaSwapLogFile),
		// Kept as ticked while it's greyed out, with the box above off.
		KeepPausedOnAppRestart: f.KeepPausedOnAppRestart,
		CheckForUpdates:        f.CheckForUpdates,
		NotifyOnUpdateRestart:  f.NotifyOnUpdateRestart,
	}
	// The default isn't written, so an older app can still read the file.
	if s := f.ClipboardSeconds; s != prefs.DefaultClipboardSeconds {
		p.ClipboardClearSeconds = &s
	}
	if !f.KeepPausedOnRestart {
		p.KeepPausedOnRestart = &f.KeepPausedOnRestart
	}
	if !f.Notifications {
		p.Notifications = &f.Notifications
	}
	if !f.RestartOnUpdate {
		p.RestartOnUpdate = &f.RestartOnUpdate
	}
	// Not in the dialog any more, but kept as the file has them, for flags
	// newer than the app.
	for _, line := range lines(f.Args) {
		p.Args = append(p.Args, strings.TrimSpace(line))
	}
	if p.ConfigDirMode == prefs.ConfigDirOwn && p.ConfigDir == "" {
		return p, errors.New("config folder: choose your folder, or pick None or Managed by the app")
	}
	// prefs.Validate checks the names; a value is used exactly as typed.
	for i, v := range f.Env {
		name := strings.TrimSpace(v.Name)
		if name == "" {
			return p, fmt.Errorf("environment, row %d: give the variable a name", i+1)
		}
		if _, twice := p.Env[name]; twice {
			return p, fmt.Errorf("environment: %s is listed twice", name)
		}
		p.Env[name] = v.Value
	}
	if s := strings.TrimSpace(f.HealthCheckSeconds); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n < 1 {
			return p, fmt.Errorf("health check every: %q isn't a whole number of seconds", s)
		}
		p.HealthCheckSeconds = n
	}
	return p, nil
}

// sameFolder reports whether a and b are the same folder, however each is
// written.
func sameFolder(a, b string) (bool, error) {
	ia, err := os.Stat(a)
	if err != nil {
		return false, err
	}
	ib, err := os.Stat(b)
	if err != nil {
		return false, err
	}
	return os.SameFile(ia, ib), nil
}

// sentence capitalizes s's first letter, for showing an error on its own.
func sentence(s string) string {
	r := []rune(s)
	if len(r) > 0 {
		r[0] = unicode.ToUpper(r[0])
	}
	return string(r)
}

// lines returns the non-blank lines of s.
func lines(s string) []string {
	var out []string
	for _, line := range strings.Split(s, "\n") {
		if line = strings.TrimRight(line, "\r"); strings.TrimSpace(line) != "" {
			out = append(out, line)
		}
	}
	return out
}

// checkPaths checks that the binary, config and config folder, if set,
// are there, and that the user's own folder isn't the app's managed one,
// whose files would then apply with their settings greyed out.
func checkPaths(p prefs.Prefs, managed string) error {
	if p.ConfigDirSetting() == prefs.ConfigDirOwn {
		dir := p.ConfigDirPath("")
		if info, err := os.Stat(dir); err != nil || !info.IsDir() {
			return fmt.Errorf("config folder: %s isn't a folder", p.ConfigDir)
		}
		if same, err := sameFolder(dir, managed); err == nil && same {
			return errors.New("config folder: that's the app's own folder; choose Managed by the app instead")
		}
	}
	if p.Binary != "" && !supervisor.IsExecutable(p.BinaryPath()) {
		return fmt.Errorf("llama-swap binary: %s isn't an executable file", p.Binary)
	}
	if p.Config != "" {
		if info, err := os.Stat(p.ConfigPath()); err != nil || !info.Mode().IsRegular() {
			return fmt.Errorf("config file: %s isn't a file that can be read", p.Config)
		}
	}
	return nil
}
