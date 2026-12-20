package macos

/*
#cgo CFLAGS: -fobjc-arc
#cgo LDFLAGS: -framework AppKit
#include <stdlib.h>
#include "prefs.h"
*/
import "C"

import (
	"encoding/json"
	"errors"
	"fmt"
	"unsafe"
)

// PreferencesForm is what the Preferences dialog shows and edits: the
// preferences as text, as they appear in its fields. Checking the text is
// up to the caller.
type PreferencesForm struct {
	Binary string `json:"binary"`
	Config string `json:"config"`
	// The listen address, as two fields: its host and its port (TODO item
	// 35). Empty, each is the default.
	ListenHost                string        `json:"listenHost"`
	ListenPort                string        `json:"listenPort"`
	Args                      string        `json:"args"` // one per line; not shown, only kept
	Env                       []SecretField `json:"env"`  // the Environment table's rows
	WatchConfig               bool          `json:"watchConfig"`
	ConfigDirMode             string        `json:"configDirMode"` // "off", "own" or "managed"
	ConfigDir                 string        `json:"configDir"`
	HealthCheckSeconds        string        `json:"healthCheckSeconds"`
	HealthCheckSkipWhenActive bool          `json:"healthCheckSkipWhenActive"`
	UnloadOnGPUFault          bool          `json:"unloadOnGpuFault"`
	MarkUpdatedModels         bool          `json:"markUpdatedModels"`
	AutoStart                 bool          `json:"autoStart"`
	// The API Keys tab (TODO item 96): the keys, each with its access, the
	// name of the one the app uses, and the version number of the
	// llama-swap they're for (0 if unknown), which decides what the tab
	// offers.
	APIKeys          []APIKeyField `json:"apiKeys"`
	AppAPIKey        string        `json:"appApiKey"`
	ManageAPIKeys    bool          `json:"manageApiKeys"`
	LlamaSwapVersion int           `json:"llamaSwapVersion"`
	// The Secrets tab: the secret environment variables.
	SecretEnv []SecretField `json:"secretEnv"`
	// The Peers tab, and the timeouts a new peer starts with: llama-swap's
	// defaults.
	Peers               []PeerField `json:"peers"`
	PeerTimeoutDefaults PeerField   `json:"peerTimeoutDefaults"`
	// The Security tab: which web pages may use llama-swap. The origins
	// are one per line, and maxAge is text, shown as llama-swap's default
	// when it isn't set.
	CORSRestrict            bool   `json:"corsRestrict"`
	CORSOrigins             string `json:"corsOrigins"`
	CORSAllowCredentials    bool   `json:"corsAllowCredentials"`
	CORSAllowPrivateNetwork bool   `json:"corsAllowPrivateNetwork"`
	CORSMaxAge              string `json:"corsMaxAge"`
	// The Security tab's HTTPS (TODO item 35): on, the certificate and key
	// files as shown ("~/"), and the address for links (empty: automatic).
	// The status line under them comes from the describer
	// (SetHTTPSDescriber), as they change.
	HTTPS            bool   `json:"https"`
	HTTPSMadeByApp   bool   `json:"httpsMadeByApp"` // the certificate the app makes (TODO item 95)
	HTTPSCertificate string `json:"httpsCertificate"`
	HTTPSKey         string `json:"httpsKey"`
	HTTPSLinkHost    string `json:"httpsLinkHost"`
	// The Sign-In tab (TODO item 97): how long a browser stays signed in
	// to llama-swap's web UI, in minutes (0 for never), unused and in all,
	// with the stops its sliders move between; whether a sign-in outlasts
	// llama-swap's restarts, and the secret that does it; and the first
	// llama-swap version that has them, beside LlamaSwapVersion.
	SessionTTL         int    `json:"sessionTTL"`
	SessionMaxLifetime int    `json:"sessionMaxLifetime"`
	SessionStops       []int  `json:"sessionStops"`
	SessionKeep        bool   `json:"sessionKeep"`
	SessionSecret      string `json:"sessionSecret"`
	SessionVersion     int    `json:"sessionVersion"`
	// The Logs tab.
	LauncherLog      string `json:"launcherLog"`
	LlamaSwapLog     string `json:"llamaSwapLog"` // "launcher", "file" or "off"
	LlamaSwapLogFile string `json:"llamaSwapLogFile"`
	// The Tweaks tab: how long a secret copied on the Secrets tab stays on
	// the clipboard, in seconds (0 for never), and whether a pause outlasts
	// a restart of llama-swap, and of the app.
	ClipboardSeconds       int  `json:"clipboardSeconds"`
	KeepPausedOnRestart    bool `json:"keepPausedOnRestart"`
	KeepPausedOnAppRestart bool `json:"keepPausedOnAppRestart"`
	// Notifications is the Native notifications box (TODO item 60), and
	// CheckForUpdates the daily update check's (item 64).
	Notifications   bool `json:"notifications"`
	CheckForUpdates bool `json:"checkForUpdates"`
	// RestartOnUpdate and NotifyOnUpdateRestart are item 65's boxes.
	RestartOnUpdate       bool `json:"restartOnUpdate"`
	NotifyOnUpdateRestart bool `json:"notifyOnUpdateRestart"`
	// WiredLimit is the GPU memory limit's box (TODO item 51), and
	// WiredLimitGB its field, in whole GB, as typed.
	WiredLimit   bool   `json:"wiredLimit"`
	WiredLimitGB string `json:"wiredLimitGB"`
	// Tab is the tab to show first, "general", "keys", "secrets", "peers",
	// "security", "signin", "logs" or "tweaks", and comes back as the one
	// showing when the dialog closed.
	Tab string `json:"tab"`

	// Shown but not edited:
	FoundBinary string `json:"foundBinary"` // greyed out in the empty binary field
	// NotificationsBlocked means the user has turned the app's
	// notifications off in System Settings: a hint under the box says so.
	NotificationsBlocked bool `json:"notificationsBlocked"`
	// HomebrewManaged greys out Restart on update when false, with a link
	// to HomebrewHelp, the README's Homebrew instructions.
	HomebrewManaged bool   `json:"homebrewManaged"`
	HomebrewHelp    string `json:"homebrewHelp"`
	// The GPU memory limit's: whether it can be changed here (if not,
	// WiredState says why, and the box is greyed out); the line under it,
	// what's in effect; the Mac's memory; the suggested limit, warned
	// above; and the bounds, which Go checks again on Save.
	WiredUsable      bool   `json:"wiredUsable"`
	WiredState       string `json:"wiredState"`
	WiredTotalGB     int64  `json:"wiredTotalGB"`
	WiredSuggestedGB int64  `json:"wiredSuggestedGB"`
	WiredMinGB       int64  `json:"wiredMinGB"`
	WiredMaxGB       int64  `json:"wiredMaxGB"`
	File             string `json:"file"`      // the preferences file
	Error            string `json:"error"`     // why the last Save didn't work
	KeyPrefix        string `json:"keyPrefix"` // shown before each key's name
	// The app's own config folder, shown greyed out with "Managed by the
	// app".
	ManagedConfigDir string `json:"managedConfigDir"`
	// The logs' default paths, greyed out in their empty fields.
	DefaultLauncherLog  string `json:"defaultLauncherLog"`
	DefaultLlamaSwapLog string `json:"defaultLlamaSwapLog"`
}

// SecretField is one row of a table of variables: the name (for an API
// key, without the prefix) and the value. The Secrets tab's values are
// secret; Environment's, on the General tab, are shown as typed.
type SecretField struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// APIKeyField is one row of the API Keys tab: the key's name (without the
// prefix) and value, as SecretField, and its access, nil for everything.
type APIKeyField struct {
	Name   string       `json:"name"`
	Value  string       `json:"value"`
	Access *AccessField `json:"access,omitempty"`
}

// AccessField is a limited key's access, as the API Keys tab shows it:
// llama-swap's grants as boxes, and the model patterns one per line.
type AccessField struct {
	Operator  bool   `json:"operator"`
	Inference bool   `json:"inference"`
	Upstream  bool   `json:"upstream"`
	Models    string `json:"models"`
}

// PeerField is one peer on the Peers tab: its name, URL, the secret
// variable holding its key ("" for none), and the models ticked for
// llama-swap to offer.
type PeerField struct {
	Name        string `json:"name"`
	URL         string `json:"url"`
	KeyVariable string `json:"keyVariable"`
	// Models are its ticked models from those it lists; CustomModels, those
	// added by hand.
	Models       []string `json:"models"`
	CustomModels []string `json:"customModels"`
	// Its timeouts, in seconds, as typed.
	ResponseHeader string `json:"responseHeader"`
	Connect        string `json:"connect"`
	KeepAlive      string `json:"keepalive"`
	// Disabled is the peer turned off, with its checkbox in the table.
	Disabled bool `json:"disabled"`
}

// PreferencesResult says how the dialog was closed.
type PreferencesResult int

const (
	PreferencesCancel PreferencesResult = iota // Cancel, or closed by CloseDialogs
	PreferencesSave
)

// Preferences shows the Preferences dialog, filled in from form, and returns
// the fields as the user left them and how they closed it. An error means
// the dialog's reply couldn't be read; report it, since treating it as a
// Cancel would silently lose the user's changes.
func Preferences(form PreferencesForm) (PreferencesForm, PreferencesResult, error) {
	in, err := json.Marshal(form)
	if err != nil {
		return form, PreferencesCancel, err
	}
	cin := cString(string(in))
	defer C.free(unsafe.Pointer(cin))
	var result C.int
	cout := C.lsl_preferences(cin, &result)
	if cout == nil {
		return form, PreferencesCancel, errors.New("the Settings window returned nothing")
	}
	defer C.free(unsafe.Pointer(cout))
	out := form // keep the fields the dialog doesn't return
	if err := json.Unmarshal([]byte(C.GoString(cout)), &out); err != nil {
		return form, PreferencesCancel, fmt.Errorf("reading the Settings window's reply: %w", err)
	}
	return out, PreferencesResult(result), nil
}
