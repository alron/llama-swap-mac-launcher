# Done

The finished TODO items, in number order, each with what was decided, built and verified; the suggestions that were declined, so they aren't proposed again; what reviews checked and found sound; the milestone results; and how the project got here. The open items are in [roadmap.md](roadmap.md), and [CLAUDE.md](../CLAUDE.md) is the project's brief: a section named here (Components §1, "Current status and decisions") is CLAUDE.md's unless this file has one by that name.

The items are grouped as they came, from use, from reviews and from the maintainer, each group with the note it came with. Like CLAUDE.md, this file is public: keep personal details out of it.

## The Preferences dialog

- **A Preferences dialog** (requested 2026-09-28; **done 2026-09-30**, verified hands-on: saving and persisting, paste and the other editing keys, Tab between fields, the error alert and reopened dialog, the restart offer, only Quit enabled while it's open, the menu-bar icon updating while it's open, and Quit with the dialog, a file panel or the error alert open; see Components §1). "Edit Preferences…" should open a modal window in the app instead of opening `prefs.json` in a text editor. It should cover every field in `internal/prefs`: binary and config (with Choose… buttons), listen address, extra args, env vars, auto-start, and the two health-check settings. Keep `prefs.json` as the storage, so hand edits still work. This means more Objective-C in `internal/macos`; one approach is an `NSAlert` with a form as its accessory view, built from an `NSStackView` of rows or an `NSGridView` (which lines up the labels and fields in columns). Keep it as small and commented as the other shims.
  - **Menu changes with it** (decided 2026-09-30): remove Choose Binary… and Choose Config… from the menu, and the greyed-out "Binary: …" and "Config: …" lines too, since the dialog covers all of them. The long config path is also what makes the menu wide today; without it, the status line ("llama-swap: ready (pid …)") sets the width. Launch at Login stays in the menu. Update the README's menu section and Components §1 to match.

## Items 1 to 5

From real use of `llsl` (2026-09-28):

1. **`-load` on a peer model ID returns OK without loading anything** (**done 2026-10-04** with item 4: `-load` refuses a peer's model and a name not in the config (exit 2), and succeeds only when the events report the model ready; verified against the real config's peer models and a local one). `/upstream/<peer>/<model>/health` is answered by the *peer's* llama-swap (`OK`), not by a model server (`{"status":"ok"}`). This matches the code: `loadModel` in `cmd/llama-swap-launcher/control.go` accepts any HTTP 200. Either make it load the model for real (a request that needs it, such as a one-token completion), or refuse `-load` for peer IDs (`health.Model.PeerID` is set for them). If it's refused, item 4 covers what it checks today.
2. **`restart`, `stop` and `unload` refuse while requests are in flight; `-force` overrides** (**done 2026-10-04**: the monitor follows the `inflight` events (checked live: a snapshot with `requests` on connect, `upsert` as a request starts and progresses, `remove` with its `id`; only inference requests (`/v1/…`) count, not `/upstream/…`, so the app's own `-load` and peer checks never block anything). Refusals exit 7 (`busy`); when the app can't see llama-swap, commands go ahead. Verified during a real completion on gemma4-e2b-q4: all four refused with llama-swap untouched, and `restart -force` went ahead. Found then: with a request in flight, llama-swap waits for it after SIGTERM, so a forced stop or the menu's Stop takes the full 15 s stop timeout before the kill and cleanup). llama-swap v260 already sends `inflight` events on `/api/events`: a `snapshot` on connect, then `upsert` and `remove` per request. The monitor ignores them today. The menu bar stays the unconditional stop. This needs a new exit code (and README entry) for "busy".
3. **Optional auto-unload of a model whose GPU backend failed** (**built 2026-10-04**: the `unloadOnGpuFault` preference, a checkbox on the General tab, default off; `lastGpuFault` in `status -json` and a line in `llsl status`; a "Last GPU fault: MODEL at 14:32" menu line, with the time of day rather than "2h ago", since the menu only changes when something else does. All in memory, since the app started. Verified with the faulting stand-in model: detected, unloaded automatically, recorded; the menu line and the checkbox verified hands-on; **done**). Today it's a dialog nobody answers during an overnight run. Also add a timestamped record to `status -json`, since the fault itself clears on unload, and show it in the menu too ("Last GPU fault: gemma4-31b-q8, 2h ago"). This is short-term; the long-term home is llama-swap itself, if its author wants it.
4. **Peer health in `llsl status`** (**done 2026-10-04**: `checkPeers` in `cmd/llama-swap-launcher/peers.go`, one `/upstream/<peer>/<model>/health` per peer through llama-swap, in parallel, 3 s each, for `status` requests only since every response carries a status; `peers` in the JSON. Tested against a real llama-swap with a working, a refusing and a silent peer, and against the real peer: 72 ms for the whole `status`)**:** each peer's `/health`, reported in its own field rather than the exit code, with the Local Network hint on "no route to host". The app knows peer model IDs (`peer/model`) from the events but not the peers' URLs; find out whether llama-swap's API exposes them before resorting to parsing the config.
5. **Behind a config boolean: flag a loaded model whose `llama-server` build differs from the binary now on disk** (after a `brew upgrade`; **how, checked 2026-10-04**: `kern.procargs2` gives the path a process was started as (`/opt/homebrew/bin/llama-server`, a symlink into `Cellar/llama.cpp/<version>/`), readable from Go with `unix.SysctlRaw`, so no Objective-C. Resolve it now and compare the file's ctime with the process's start: a later ctime means the file changed after the process started. ctime, not mtime: a bottle's files can carry an old mtime, but extraction sets ctime. Simulated with a symlinked Go program repointed to a "version 2" with a 2020 mtime and version 1 deleted: flagged; the real running llama-server: not. A model's process is found as the listener on the port in its `/running` proxy URL, with item 9's lsof lookup. **Built 2026-10-04**: `supervisor.ServerChanged`, checked every minute while the `markUpdatedModels` preference (General tab, default off) is on; "— outdated build, unload to update" in the menu, `updated` in `llsl status -json`, a log note. End to end with a symlinked stand-in server in a fake Cellar: not flagged for a minute, flagged at the first check after the symlink was repointed, and cleared at once when the model was unloaded and loaded again (a model's mark is forgotten when it stops, rather than at the next check). The menu line and checkbox verified hands-on; **done**). Work out how to compare them before building it, for example the running process's executable against the file, or the server's reported build against `llama-server --version`.

## Items 6 to 8

From a review of the project by a local model (gemma4-31b, 2026-09-29), the suggestions worth keeping:

6. **Log lines in the failure alert** (**built 2026-10-04**: the supervisor keeps llama-swap's last 100 output lines in memory, cleared at each launch so a failure before llama-swap runs shows none (`Supervisor.RecentOutput`, also what item 22's "not saved" needs); the alert shows the last 10, minus the app's health-check lines, in a scrollable fixed-width box (`macos.AlertWithOutput`). Checked in a harness and hands-on with a stand-in llama-swap that always fails; **done**). When llama-swap fails ("llama-swap stopped with a problem"), include the last ~10 lines of its log in the alert, which is where they're needed to diagnose it. That's cheaper than a log-viewer window, and llama-swap's web UI already has a live log viewer.
7. **"Collect Diagnostics…" in the menu** (**built 2026-10-04**, in the Logs submenu: `internal/diagnostics` redacts in layers, every line of every file (the keychain's own secret values wherever they appear, llama-swap's `redact.go` rules including blocks and inline lists under secret-named keys, token shapes with the `sk-` pattern widened for base64 keys, URL passwords) and builds the zip; the home folder becomes `~`. A Save panel suggests the Desktop, which also spares the app a Desktop access prompt. The maintainer's point, 2026-10-04: people put keys in odd places, macros and such, hence the layers and a test config with keys hidden everywhere. The user's name becomes `<user>` wherever else it appears as a word (it survived the first hands-on test in a scratchpad path); empty values aren't redacted. Verified hands-on with two real zips; **done**). It would zip both logs, the preferences, the app, llama-swap and macOS versions, and the hardware (chip and memory: `sysctl hw.model hw.memsize`, since model performance and GPU faults depend on them) onto the Desktop, for bug reports once others run the app. Redact secrets first: the `env` preference values (`HF_TOKEN`, say), and any API keys in llama-swap's config if that's included. Never upload anything automatically.
8. **Tokens/sec beside each loaded model in the menu** (**built 2026-10-04**. Checked against v262: the stream's `activity` event carries only the request's `id`, not the token counts the audit expected; those are in `/api/metrics/activity` (paginated, newest first; `?limit=10` is a few hundred bytes). The monitor looks the request up there, skips ones that generated nothing, and forgets a model's speed when it stops. Shown in the menu ("— last 114 tok/s"), in `llsl status`, and as `lastTokensPerSecond` in its JSON, all labelled "last" (the maintainer's point, 2026-10-04: it mustn't read as a live figure; it's the latest request's average, not a peak); verified with a real completion on gemma4-e2b-q4), from the model's most recent request. llama-swap tracks timings (`/api/metrics/activity`, and responses carry `timings`); check what the API actually exposes before building it (the timings are in the response body, not headers). Besides the number itself, it would show a model that fell back to running on the CPU.

Considered and declined from the same review: model profiles and auto-load (llama-swap has both: `/api/profiles` and preload hooks in its config), config templates (the config belongs to llama-swap and the hardware, and templates would go stale with llama.cpp releases), a log-viewer window (item 6 plus the web UI cover it), and a health sparkline (too much for a text menu).

## Items 9 to 12

From a review by Qwen3.6-35b-a3b (2026-09-29), checked against the code:

9. **Name what's holding the port** (**built 2026-10-04**: `lsof -t` finds the pids, the supervisor's process lookup gives each one's name and parent, and the message tells apart a llama-swap run by another copy of the app (dev and release on the same port, verified with the installed 0.1.2), one started some other way (with its `kill` command), and anything else. lsof only sees the user's own processes; otherwise the old message stays. Failures before llama-swap runs, this one and a binary that won't execute, are marked `supervisor.ErrNotStarted`, and their alert says "llama-swap couldn't start" rather than "stopped with a problem"; **done**). Today a busy listen address gives "something is already listening on …; is another llama-swap running?". Run `/usr/sbin/lsof -nP -iTCP:<port> -sTCP:LISTEN` to name the process and pid, and say whether it's a llama-swap started outside the app.
10. **`llsl` warns when the running app is a different version** (**done 2026-10-04**, unit-tested and checked against the dev app with an `llsl` built as 9.9.9). `llsl` and the app ship together, so they only differ when a new version is installed while the old app is still running; the new `llsl` then talks to the old app. The protocol tolerates that (unknown fields are ignored), but a new flag such as item 2's `-force` would be silently dropped. Build `llsl` with its version (`-X main.version`) and warn on stderr when `status.appVersion` differs, suggesting a restart of the app.
11. **The versions** (the maintainer noticed on 2026-09-30, after installing 0.1.2, that nothing in the GUI shows the running version; **built 2026-10-04**: `supervisor.BinaryVersion` runs `llama-swap -version` before each start, which needs no API key, unlike `/api/version`. The version goes into the status (`version` in `llsl status -json`), the "started llama-swap" log line and the About panel; `health.TestedVersion` is 262, and the real-llama-swap test says when it can be raised)**:** the app's version and llama-swap's (from `/api/version`). Decided 2026-10-03: they go in the About panel (item 21), not in a greyed-out menu line as first planned. The app's own version is always shown, even with llama-swap stopped or failing, since that's when someone asks which version they have; llama-swap's is added while it answers. Collect Diagnostics (item 7) includes the same. Also record in the code the llama-swap version the app was last tested against (v260 today, the version the API notes in Components §3 were checked on). When the app finds itself running against a newer one, it writes a `[launcher]` note to the log and includes it in diagnostics; no alert. The health monitor is coupled to llama-swap's API, so after a llama-swap upgrade breaks something, that note is the first clue. Bump the recorded version whenever the real-llama-swap test passes against a newer llama-swap.
12. **Stricter preferences loading** (done 2026-09-30 with the Preferences dialog, which needed the same checks; a misspelled key verified hands-on). A value of the wrong type already gets an alert, but a misspelled key (`healthCheckSecond`) is silently ignored and the default used. Decode with `DisallowUnknownFields`, so the alert names the unknown key, and validate `listen` as a host:port. Hand edits stay supported even after the Preferences dialog, so this still matters then.

Declined from the Qwen review:
- An `llsl models` subcommand: `status -json` already lists loaded models with state and fault flags, and peers are item 4.
- Forwarding SIGTERM to llama-swap's children: Stop snapshots the tree before signalling and cleans up survivors right after llama-swap exits (milestone 1's `kill -9` test showed `mactop` cleaned up).
- A 30 s health-check default: 60 s was chosen deliberately and is a preference. It doesn't affect `-wait`, which polls every 250 ms until llama-swap first answers.
- `llsl logs -json`: the log mixes three timestamp formats (llama-swap's, the launcher's, `llama-server`'s relative ones), so a `ts` field would be unreliable, and plain text serves agents fine.
- `launchctl bootout` for leftovers: llama-swap is the app's child, not a launchd job, and cleanup already sends SIGTERM before any SIGKILL.
- Configurable log rotation: not worth a preference at 10 MB × 5. (Tuning the sizes stays declined; an on/off switch is a different case, noted for later under item 22.)
- `-buildvcs=false`: Go only fails when a `.git` exists but can't be read. It may matter in a CI container; note it for milestone 6.

## Item 13

From a blind review by gemma4-26b-a4b (2026-09-30, without CLAUDE.md or the README; it reconstructed the architecture and the Local Network reasoning from the code alone):

13. **A shorter control-socket name** (**done 2026-10-04**: `ctl`; `llsl` recognises an app from 0.1.2 or earlier still listening at `control.sock` and says so, exit 3, rather than reporting it not running or trying to launch it; verified against the old dev build). The socket path's limit is 103 bytes. The release path is 80 bytes plus the username, so `llsl` stops working for usernames over 23 characters (19 for dev builds), and managed Macs' `firstname.lastname` accounts can reach that. The app shows a clear alert, but `llsl` is then unusable. Renaming the file from `control.sock` to `ctl` raises the limit to 32 characters (28 for dev) without moving the folder, which also holds the preferences. During an upgrade, a new `llsl` won't find an old running app's socket; item 10's version warning should explain that case.

Declined from that review: keeping status updates off the main thread (already the case: they run on goroutines, systray and the shims only switch to the main thread briefly to apply changes, and the menu is capped at 8 model slots). Its API-coupling point became the tested-version note in item 11.

## Items 14 to 20

From a full evaluation by Claude Fable 5.1 (2026-10-02), checked against llama-swap v260's source (the route table in `internal/server/server.go`, `auth.go`, `apigroup.go`, `llama-swap.go`) and the installed 0.1.2 build. `make test`, `make lint`, `make sec` and `govulncheck` were all clean, and the installed binaries have hardened runtime, no entitlements, `minos 15.0` and distinct UUIDs:

14. **An `apiKey` preference** (the most valuable item on this list; **done 2026-10-04**, as several keys plus secret environment variables, all in the keychain). In v260 every endpoint the app uses except `/health` is behind the API-key middleware: `/api/events`, `/logs/stream/*`, `/api/models/unload*`, `/api/version`, `/api/metrics/*` and `/upstream/*`. With `apiKeys` in the config the monitor never connects: the status stays "starting" for ever, Open llama-swap UI never enables, `llsl start -wait` exits 6 after the whole timeout, and unload gets a 401. The people who listen on `0.0.0.0` are the ones who set keys. Send it as `Authorization: Bearer` (llama-swap also takes Basic's password and `x-api-key`) on every monitor request and on `-load`. Needs the README's preferences table, and Collect Diagnostics (item 7) must redact it.
    - **Keep the key in the login keychain, not in `prefs.json`** (decided 2026-10-02; worth having for a public release even if the maintainer doesn't set keys). llama-swap substitutes `${env.NAME}` anywhere in its config, `apiKeys` included; its `docs/config.example.yaml` recommends it "to keep secrets out of the config". Verified 2026-10-02 against v260 with a throwaway config: with the variable unset, loading fails with "environment variable 'NAME' is not set" (`-validate` exits 1 with that); with it set, `Bearer <key>` and `x-api-key` get 200 and the literal text `${env.NAME}` gets 401. So the config refers to keys by variable (see the decision below), the app passes them to llama-swap in those variables, and sends one on its own requests. The key then exists on disk only in the keychain: not in the config, `prefs.json`, backups or a diagnostics zip. `supervisor.Validate` already runs with llama-swap's environment (`spec.Env`), so validation sees the key too. A key written literally in the config still works: the user enters the same key in the dialog, and the app uses it only for its own requests.
    - **Protection at rest only, and that's enough for now** (decided 2026-10-02). While llama-swap runs, the key is in its environment, which other processes of the same user can read, and its model servers inherit it. Anything running as the user can read their files anyway.
    - **Decided 2026-10-04: several keys, each passed as `LLSL_<NAME>`.** llama-swap's `apiKeys` is a list, so each client can have its own key and one can be revoked without the others. The forced `LLSL_` prefix keeps a key from ever overwriting a variable llama-swap or its model servers rely on (`PATH`, `HF_TOKEN`) and marks the app's keys in a config: `apiKeys: ["${env.LLSL_ADMIN}", "${env.LLSL_CLAUDE}"]`. `prefs.json` keeps the names (without the prefix) and which one the app sends on its own requests (any works; the first by default); the values live only in the keychain, one item per key. The app passes every key to llama-swap. A name in the config with no key in the app fails validation with llama-swap's own "environment variable … is not set", so a mismatch shows at Start or Restart rather than as a 401. The `env` preference rejects names starting with `LLSL_`.
    - **UI (decided 2026-10-04):** Preferences gets tabs, General (today's settings) and Secrets (named API Keys at first), with Logs to join in item 22. The keys are a table of name (with the `LLSL_` prefix shown fixed) and value (dots), with + and − below it, Generate (the example config's tip: `sk-` plus 48 random bytes, base64) and Show, which reveals the selected key to select and copy with ⌘C; no Copy button, so the app itself never writes to the clipboard (reversed 2026-10-28: item 54 adds one, with password-manager protections). A popup chooses the key the app uses.
    - **Built 2026-10-04, keys part done**, verified hands-on: creating a key, llama-swap reaching "ready" on a config that requires it, the browser login with it, a 401 without it, removing it (validation then refuses, leaving llama-swap running), and the keychain item appearing and disappearing. Also tested: a real v262 llama-swap with `${env.LLSL_TEST}` (monitor connects with the key, not without), and a harness driving the API Keys tab. gosec's G117 on `Prefs.APIKeys` is annotated: it holds names only.
    - **Keychain Access shows long keys cut short** (checked 2026-10-04): its password field wraps at hyphens and shows only the first line, so a generated key shows as just `sk-`. An item written by Apple's `security` tool with the same value shows the same, and the shim reads every value back intact. Not ours to fix; the README needn't mention it unless people ask.
    - **The web UI:** with keys set, llama-swap answers `/ui/` with `401` and `WWW-Authenticate: Basic realm="llama-swap"` (checked 2026-10-04), so the browser asks for a login: any user name, and a key as the password. The README says so.
    - **Secret `env` values** (`HF_TOKEN`, say), a separate step after the keys (decided 2026-10-04; **done 2026-10-04** as a second table on the tab, renamed Secrets; harness-tested, and verified hands-on: a variable added in the dialog reached the restarted llama-swap's environment with the right length (checked with `ps -E`, which also shows the at-rest-only caveat), the plain-and-secret clash was refused, and removing it cleared the environment, the keychain and `prefs.json`), can use the same storage: mark a variable as secret, and its value moves to the keychain while its name stays in `prefs.json`.
    - **One model for both** (2026-10-04): an API key and a secret variable are each just a variable llama-swap gets, so the keychain item's account is the variable's name (`LLSL_ADMIN`, `HF_TOKEN`); `cmd/llama-swap-launcher/secrets.go` reads, writes and deletes them. Secret variable names aren't forced to capitals (`http_proxy` is lower case), can't start with `LLSL_`, and can't also be in `env`. In the dialog, `LSLSecretTable` (`prefs.m`) runs each table; keys add a fixed prefix, capitals and Generate.
    - **Shim:** `internal/macos/keychain.m` with the Security framework (`SecItemAdd`, `SecItemCopyMatching`, `SecItemUpdate`, `SecItemDelete`; a generic password with the bundle ID as its service), so dev and release keep separate items. `llsl` never touches the keychain: it asks the app, which makes every request to llama-swap. Verified 2026-10-04 with two different binaries signed with the Developer ID under one identifier (the legacy login keychain; the data-protection keychain would need entitlements and a provisioning profile): one stored an item and the other read and replaced it, with no prompt, in under 0.3 s each. Apple's `security find-generic-password -w`, as an outsider, got a prompt; denying it left it with nothing (exit 128). So an update keeps access silently, and other programs need the user's consent. Ad-hoc builds will probably prompt after every rebuild.
15. **Orphaned model servers after an app crash** (**done 2026-10-04**. Reproduced first with the dev app: `kill -9` of the app while a model loaded; llama-swap died within a second, before any request, since it was relaying the model's output, and the `llama-server` was left orphaned with its memory and port, which the relaunched app didn't touch; the orphaned `mactop` exited by itself. With the fix, the pidfile listed both, and the relaunch logged "stopping 1 process(es) a previous llama-swap left running" and stopped the `llama-server`. The pidfile is rewritten only when the descendants change, and not after llama-swap has exited, so a late snapshot can't bring back a removed pidfile). When the app dies, llama-swap's stdout pipe closes, and Go ends a program that writes to a broken stdout or stderr with SIGPIPE. llama-swap handles only SIGINT, SIGTERM and SIGHUP (`llama-swap.go`), so it dies without stopping its model servers, which are in their own process groups. At the next launch `CleanupLeftovers` (`internal/supervisor/supervisor.go`) finds the pidfile's llama-swap gone and returns early, so the orphans keep their memory and ports, and the new llama-swap may be handed a port one of them still holds. Fix: write the descendant snapshot that `watchTree` already refreshes every second into the pidfile as well (one `pid start name` line each), and have `CleanupLeftovers` terminate any of those still alive with a matching start time and name.
16. **A non-200 from the event stream is silent** (**built 2026-10-04**: the monitor records the refusal as `Snapshot.Problem` and logs each distinct status once; the state becomes `running` with the reason as the message, the arrow turns red, and `-wait` fails at once. Checked against the dev app with a config holding a key it lacked: `start -wait` failed in 1.2 s instead of timing out. `health.MinimumVersion` is 252, the README says so, and an older llama-swap gets a log note. The menu's explanation under the status now wraps over up to four lines of 64 characters, rather than one line cut at 90 that also widened the menu; verified hands-on; **done**). `streamEvents` (`internal/health/health.go`) returns false on any status without logging, so a 401 (item 14) or a 404 from a llama-swap too old to have `/api/events` leaves no trace, and both look like "starting". Log the status once per connection attempt, and show "needs the API key" or "llama-swap is too old" in the menu and in `status`. The README should also name the minimum llama-swap version. From llama-swap's CHANGELOG (checked 2026-10-02): `/api/events`, peer models and the unload API predate v200, where it starts; `-config-dir` arrived in v230 and `-validate` in v252 (the app tolerates its absence); v259 moved log data off `/api/events` onto `/api/events/logs`, so before that the stream the monitor reads also carried every log line. v252 is a reasonable documented floor; v260 is what it's tested against.
17. **Reject `-listen`, `-config` and `-config-dir` in the `args` preference** (**done 2026-10-04**: `prefs.Validate` rejects them, and also the TLS flags, `-validate` and `-version`, in every form Go's flag package reads, including a flag and its value written on one line). Go's flag package takes the last occurrence, so a second `-listen` makes llama-swap listen somewhere the app isn't watching ("starting" for ever), and a second `-config` changes what was validated. llama-swap also has `-config-dir` (a directory of `*.yaml` files, additive to `-config`), which the app neither offers nor forbids; `-validate` covers both, so it could become a preference later.
18. **Path-escape the model ID in `loadModel`** (**done 2026-10-04** with item 1: `escapeModel` escapes each part of the ID) (`cmd/llama-swap-launcher/control.go`). It builds `/upstream/<model>/health` from the raw ID while `Unload` escapes, so a `?` or `#` in an ID changes the request. Same-user only, so not exploitable. Escape per path segment; part of item 1.
19. **A hung `-validate` is reported as an invalid config** (**done 2026-10-04**: it's now "didn't finish within 30s", not `ErrInvalidConfig`). `supervisor.Validate` kills after 30 s, which comes back as an `exec.ExitError`, so the message says the config is invalid. Check `ctx.Err()` first and say it timed out.
20. **Say what `0.0.0.0` exposes** (**done 2026-10-04**: the dialog's hint, now wrapping, and the README's `listen` row). The dialog's hint (`prefs.m`) and the README's `listen` row nudge people onto all interfaces without saying that llama-swap's API, UI and unload endpoints are then open to the LAN unless the config sets `apiKeys` (item 14).

Noted from the same evaluation, not planned:
- `llsl` isn't gated by `inPrefs`, so a control request can restart llama-swap while the Preferences dialog is open. Acceptable, since the caller is the same user; Components §1 now says so. Gate control requests too if it ever matters.
- The menu-bar icon can take up to `StopTimeout` plus 5 s to appear after a crash, since `CleanupLeftovers` runs before `systray.Run`. The `[launcher]` log line already says why.
- The Makefile's `SIGN_IDENTITY` default: see the scrub notes under "Current status and decisions".

Notes on the earlier items, from the same evaluation:
- **Items 1 and 4 are one piece of work.** v260 has no peers API, and no handler serializes a peer's `proxy` URL (`internal/server/api.go`, `apigroup.go`), so parsing the config would be the only way to get addresses. They aren't needed: the behaviour item 1 complains about is item 4's feature. `GET /upstream/<peer>/<model>/health`, answered by the peer's llama-swap, is a reachability check through llama-swap's own proxy, and a failure carries llama-swap's "no route to host" text with its Local Network hint. So: `-load` refuses peer IDs (`health.Model.PeerID` is set), `status` gains a `peers` field from one such request per peer (the model IDs come from the events), and local loads wait for `modelStatus` to report `ready` instead of trusting HTTP 200, which also covers upstreams without a `/health`.
- **Item 2:** the `inflight` message type exists in v260 (`msgTypeInFlight` in `apigroup.go`, payload `swaputil.InFlightRequestsEvent`), with the snapshot on connect.
- **Item 5:** lowest value. If built, the supervisor's descendant snapshot already names the running `llama-server` pids; compare each one's executable path with the resolved path of the binary on disk. x/sys has no `proc_pidpath`, so it needs a small cgo call or `lsof -p`.
- **Item 7:** llama-swap ships its own redaction rules in `internal/config/redact.go` (`apiKeys`, `peers.<id>.apiKey`, any key named like a credential, Authorization headers). Copy those patterns rather than inventing a list.
- **Item 8:** cheaper than described. The event stream has an `activity` message type (`msgTypeActivity`) carrying the same `tokens` block as `/api/metrics/activity` (`input_tokens`, `cache_tokens`, draft counts and more), so no polling is needed. The endpoint answers on v260 (checked on the running instance, 2026-10-02).

## Items 21 and 22

From the maintainer (2026-10-03):

21. **An About panel**, with "About Llama Swap Launcher" in the menu just above Preferences…. A GUI app without one feels wrong. (**Done 2026-10-04**, verified hands-on: the details, the link, greyed out while Preferences is open, no llama-swap line while it's stopped. The copyright line is Info.plist's `NSHumanReadableCopyright`.)
    - Use macOS's standard panel (`orderFrontStandardAboutPanelWithOptions:`): icon, name and version, plus a credits area of rich text with the build date, a clickable link to the GitHub page, and "MIT License". The build date comes from the Makefile, as the version does. Activate the app first, as the dialogs do.
    - It isn't modal: an ordinary window that stays until closed and blocks nothing, which is what About is everywhere. So it doesn't go through `lsl_run_modal`.
    - It shows llama-swap's version too, while llama-swap answers, which replaces item 11's menu line.
    - Checked 2026-10-04: the panel shows its "Version" option in brackets after the version, defaulting to `CFBundleVersion`, so with both the same it read "Version 0.1.3 (0.1.3)". The shim passes an empty one, which shows just "Version 0.1.3", and `CFBundleVersion` stays as it is. If it's ever changed, keep it increasing from build to build, since Sparkle (later) compares it.
22. **Separate logs, with configurable locations, and the option not to save llama-swap's output** (**built 2026-10-04**: `cmd/llama-swap-launcher/logs.go` owns both files through `logfile.Switch` writers, which swallow write errors so a full disk can't block llama-swap's output pipe; `Rotating.OnOpen` keeps stderr on the current launcher log; a Logs tab and a Logs submenu with Show in Finder; `llsl logs` finds the file through the preferences, `-launcher`, and the in-memory lines when not saved; failure replies carry `output`. Checked with a harness and end to end in all three modes, including stderr's target, the old `llama-swap.log` no longer growing, and hand edits applying at llama-swap's next start, which the plan had missed. `llsl status`'s peer checks now carry the health-check User-Agent, so they're kept out of the log too. Verified hands-on: the Logs submenu, Log Settings…, the tab and both pickers; **done**. The maintainer noticed then that `~` worked in the log fields but not the config field: every path preference now keeps "~" as typed and is expanded where it's used (`Prefs.BinaryPath`, `ConfigPath`, `LogPaths`)). The motivation: if llama-swap's output becomes structured (JSON lines, which the maintainer has considered proposing upstream), a log consumer (Splunk, Elastic) needs it unmixed. A JSON stream must contain only JSON, so the launcher's notes can't be interleaved into it.
    - **Preferences:**
      - **Launcher log:** a path field whose greyed-out default is `launcher.log` in today's log folder, as the binary field shows the binary it found.
      - **llama-swap's output:** a popup, "in the launcher log" / "in its own file" / "not saved", with a path field enabled only for "in its own file", whose greyed-out default is today's `llama-swap.log`. Decided 2026-10-03 over two checkboxes ("enabled", "include in launcher"), one of whose four combinations (off but included) means nothing. JSON keys: `launcherLog` (a path, empty for the default), `llamaSwapLog` (`"launcher"`, `"file"` or `"off"`, default `"launcher"`) and `llamaSwapLogFile`.
    - **The defaults keep today's behaviour, under a new name:** the combined log becomes `launcher.log`, so an upgraded install's `llama-swap.log` stops growing. Say so in the release notes.
    - **`launcher.log` today is the app's stderr** (panics), connected by `dup2` in `main` before the preferences are read. Merging the notes into it means reading the preferences first (falling back to the default location if they're broken), and pointing fd 2 at the new file after every rotation, or panics land in the rotated-away file.
    - **"In its own file" is exactly llama-swap's output.** The only change is `logfile.DropLines` removing the app's own health-check request lines, whole lines, so a JSON-lines stream stays valid.
    - **"Not saved" still reads the pipe and discards it,** since closing it would end llama-swap with SIGPIPE (item 15). Keep the last ~100 lines in memory: `llsl`'s failure output (exit codes 1, 5 and 6) and item 6's alert need them exactly when something has failed. GPU-fault detection reads the API, not the file, so it's unaffected.
    - **Custom locations:**
      - Absolute paths only; the folder must exist and be writable, and the two logs can't be the same file.
      - A log may not exist yet, so a picker would be a Save panel, whose "Replace?" question is wrong for a file the app appends to. Choosing a folder may be simpler; decide when building.
      - A log in Desktop, Documents, Downloads, iCloud Drive or on an external volume makes macOS ask the app for access once, and at login nobody may be there to answer. Say so in the README.
    - **When changes apply:** see the decisions below (immediately, both).
    - **`llsl logs`** reads the locations from `prefs.json` (`internal/prefs` is pure Go) and shows llama-swap's output wherever it goes; a new `-launcher` flag shows the launcher log. With llama-swap's output not saved, it says so, and the failure output comes from the app's in-memory lines. README.
    - **The menu:** a Logs submenu replaces Open Log: Open Launcher Log, Open llama-swap Log (only while it has its own file), a separator, and Log Settings…, which opens Preferences (decided 2026-10-03, rather than a separate log dialog that would duplicate Preferences' saving, checking, restart offer and Quit-only gating). Later, Show in Finder for each log (`/usr/bin/open -R`, no Objective-C needed): the maintainer works with logs in a terminal (vim, grep), and dragging the file from Finder into a terminal gives its path with no clipboard involved, whereas Open Log shows it in Console.
    - **Decided 2026-10-04, before building:** changes apply immediately on Save, both logs, with no restart offer (the app owns the writing, so switching between lines is clean). Failure output in `llsl` (exit 1, 5, 6) comes from the app's memory, llama-swap's last 20 lines in the failure reply, the same in every mode. The Choose… pickers accept an existing file or a folder (the default name is used inside it), so there's no misleading "Replace?". Show in Finder comes now, not later.
    - **If llama-swap's output goes JSON,** the launcher's notes could follow: writing them through `log/slog` makes text or JSON lines the same calls.
    - **Later, not planned yet:** an on/off switch for rotation, default on, labelled with what it does (10 MB × 5). With a log collector, the collector or macOS's `newsyslog` may want to own rotation. Collectors such as Splunk's forwarder and Filebeat follow rename-based rotation, so leaving it on is safe for them.

**Preferences is outgrowing one form** (noted 2026-10-03): logs (item 22), the API key (item 14) and secret environment variables will make it unwieldy. Plan on tabs (General, Logs, API Key), with Log Settings… opening the Logs tab; do it with whichever of items 14 and 22 comes first. Apple's convention since macOS 13 names the menu item "Settings…" rather than "Preferences…"; a cheap rename to make alongside.

Suggested order (2026-10-02; all of them come before publishing, so this is only which to do first): items 13 (the socket path changes, and nothing depends on it yet), 10 and 11 together, 6, 9, 14, 15 and 16. Then 1 with 4, then 2; 17 to 20 as they come up; then 3, 7, 8, and 5 last. Added 2026-10-03: 21 alongside 10 and 11 (it's where the versions go); 22 after 14, sharing the move to tabs.

## Items 23 to 32

From a security assessment by Claude Fable 5.1 (2026-10-04), before the repository goes public. Every Go and Objective-C file was read, and each item marked "verified" was tested, not only read. Nothing found lets a remote machine or another user of the Mac take over the app or read its secrets. These are what to fix, or say, before strangers run it:

23. **The release zip breaks when unpacked with `unzip`** (verified with the 0.2.0 zip; **fixed 2026-10-04**: both `ditto` lines take `--norsrc --noextattr`, and `make release` ends with `packaging/check-zip.sh`, which unpacks the zip with `/usr/bin/unzip` and checks for `._` files, the signature, Gatekeeper and the ticket; it fails the 0.2.0 zip and passes the same app rezipped).
    - `ditto -c -k --keepParent` stores each file's `com.apple.provenance` attribute as a `._name` file beside it. Finder and `ditto -x -k` merge those back. `/usr/bin/unzip` leaves 11 of them inside the bundle, and `codesign --verify` and `spctl` then both report "a sealed resource is missing or invalid".
    - People who live in a terminal are this app's audience. Whether Homebrew unpacks a cask's zip the same way wasn't checked; check before milestone 7.
    - Fix: `ditto -c -k --norsrc --noextattr --keepParent` on both `ditto` lines of `release`. Verified: unpacked with either tool, `codesign --verify --strict`, `spctl` and `stapler validate` all pass, and nothing else is in the zip. The stapled ticket is a file (`Contents/CodeResources`), so dropping attributes loses nothing. Add an `unzip`, `codesign --verify` step to `release` so it can't come back.
24. **Collect Diagnostics leaves secrets in** (verified by running the redactor on samples; **fixed 2026-10-04**: names are secret by a strong word anywhere or a weak one ending them (`peer_key`, `peerKey`, `MYPASS`), comment lines and block scalars are covered, quoted keys mid-line, `NAME=value` without spaces (so llama-server's `n_tokens = 512` stays), `-u`/`--user`, credential headers, flags only at a word's start, and the extra token shapes; `prefs.json` goes in rebuilt with every `env` value blanked; the alert and README say hostnames and prompts stay. Every sample is in `redact_test.go`). People will attach these zips to public issues. What got through:
    - a commented-out line (`# apiKey: old-key`);
    - a block scalar under a secret-named key (`apiKey: |`, with the key on the next line: the `|` is redacted, the key isn't);
    - `x-api-key: …` anywhere, in YAML or in `curl -H "x-api-key: …"`: the hint is `api_?key`, which doesn't match the hyphen, and it's a header llama-swap itself accepts;
    - keys named `key`, `peer_key`, `pass` or `pwd`, and macros with innocent names;
    - `curl -u user:password`, `MYPASS=…`, and a secret-named key inside one-line JSON (`{"api_key":"…"}`), since the key rule only matches at the start of a line;
    - token shapes not listed: `github_pat_…`, `glpat-…`, `AIza…`;
    - `prefs.json`'s `env` values under names that don't look secret (`GH_PAT`, `WANDB_KEY`).

    The first two have one cause: llama-swap's rules, which these copy, run on the parsed YAML, where comments are gone and a block scalar is one value. Here they run on the raw file's lines. Fixes:
    - blank every `env` value in the `prefs.json` copy (the app knows that map exactly; the names stay);
    - apply the rules to comment lines too, and carry a secret-named key's block scalar;
    - widen the hint to `api[-_]?key`, add `-u`, the token shapes, and secret-named keys inside a line;
    - have the alert say, as the README does, that hostnames and addresses stay, and that logs can hold prompts.

    Add each sample to `redact_test.go`.
25. **A client can keep its requests out of the saved log** (verified against v262 on a spare port; **fixed 2026-10-04**: `health.IsCheckLine` needs a `GET` of `/health` or `/upstream/…/health` as well as the User-Agent; `logfile.DropLines` takes a predicate).
    - `logfile.DropLines` drops every line containing `llama-swap-launcher-healthcheck`, and llama-swap's access line quotes the client's User-Agent: `[INFO] Request 127.0.0.1 "POST /api/models/unload HTTP/1.1" 200 13 "llama-swap-launcher-healthcheck" 36µs`.
    - So any client that sends that User-Agent, from the LAN included, is missing from the log, `llsl logs`, the failure alert and diagnostics, whatever it asked for. The query string isn't logged, so only the User-Agent does it.
    - Fix: drop a line only when it's also a health check, `"GET /health HTTP/` or `"GET /upstream/…/health HTTP/`, with the quoted User-Agent. `app.recentOutput` has the same test.
26. **The app's requests to llama-swap obey `HTTP_PROXY`** (verified with a stand-in proxy; **fixed 2026-10-04**: `health.NewClient`, with the transport's `Proxy` nil, for the monitor, `-load` and the peer checks).
    - `health.New` makes a plain `http.Client`, and `control.go` and `peers.go` use `http.DefaultClient`. Both take a proxy from the app's environment, which `open` and `llsl` pass in from the shell.
    - Go skips the proxy for loopback, so the default `127.0.0.1`, and `0.0.0.0` (which the app dials as `127.0.0.1`), aren't affected.
    - With `listen` set to one of the Mac's own LAN addresses, or a host name, every request goes to the proxy with `Authorization: Bearer <key>`: the key leaves the Mac, and the monitor connects only if the proxy can reach the Mac back.
    - Fix: one shared client for all of the app's requests to llama-swap, with the transport's `Proxy` set to nil.
27. **Warn when llama-swap can be used without a key** (**built 2026-10-04**: `Monitor.probeOpen` asks `/api/version` without a key once per connection (`Snapshot.Open`; checked against v262 with and without `apiKeys`); `openWarning` shows it under the status and as `warning` in `llsl status` when the app has keys llama-swap ignores, or it listens beyond this Mac with none, with the arrow left alone; a Save that newly opens llama-swap to the network without a key asks first (`opensWithoutKey`); the README says what `127.0.0.1` without keys allows. Verified hands-on: the warning appears with a key the config doesn't list and goes when it's removed, and the Save confirmation appears; **done**) (a feature, and the one worth adding before going public). The likeliest way a user gets hurt is `0.0.0.0` on a laptop, no keys, then another network. Two checks:
    - On Save: `listen` isn't loopback and the app has no API keys. Confirm, saying what's exposed.
    - Once llama-swap is ready: one request without a key for a route that needs one (`/api/version`). A 200 means llama-swap isn't asking for keys. This matters most when the app *has* keys: someone who adds a key under Secrets but never adds `apiKeys:` to llama-swap's config has a llama-swap that ignores it, and everything looks right, since the monitor's requests succeed either way. Show it in the menu and in `llsl status` when `listen` isn't loopback.

    Verified on v262 with no `apiKeys`: a cross-origin `POST /api/models/unload` gets 200 and `Access-Control-Allow-Origin: *`. So on `127.0.0.1` too, any web page open in the user's browser can use llama-swap (its config's `cors.allowedOrigins` narrows that), and so can the Mac's other users. The README's API keys section reads as if keys only matter on `0.0.0.0`; say this there. It's llama-swap's own behaviour, and worth raising with its developer. (Decided 2026-10-04 not to raise it: a public deployment would put a reverse proxy such as nginx in front of llama-swap and set the headers there. The local case is the README's advice on API keys, which covers it either way: without the header a page can still send an unload, only not read the reply.)
28. **Say what the app trusts: a `SECURITY.md`, and a short Security section in the README** (**done 2026-10-04**: both, a warning at the top of the README's advice for agents, and the fork/ad-hoc bundle ID note under "Building from source"; enabling GitHub's private reporting is the maintainer's, once public). There's neither, and GitHub shows no security policy. What they should say:
    - How to report a vulnerability: GitHub's private reporting (see the checklist below).
    - `prefs.json` and llama-swap's config decide what the app runs. Anything running as the user can write either and reach the control socket, and so can make the app run any program: with its Local Network permission, with any file access macOS has granted it, and with every keychain secret in its environment, without a keychain prompt. That isn't a bug; it's what a launcher is, as with a terminal. But the README's "other programs can only read it with your permission" is half the story: the keychain protects the keys on disk, in backups and from other users, not from programs already running as the user.
    - **For agents:** an agent allowed to edit llama-swap's config and run `llsl restart` can run any command, outside whatever sandbox the agent itself is in, because the app runs it. The README recommends exactly that workflow, so it should say so. `llsl`'s output also carries text from elsewhere (clients' request paths in log lines, a peer's error body), which an agent reads as input.
    - llama-swap speaks plain HTTP, so keys cross the LAN unencrypted, and the app refuses the TLS flags (`reservedFlags`), so under the app there's no way to turn TLS on. A later feature: allow them, and have the monitor speak HTTPS.
29. **`llsl`'s text output prints text from the network as it comes** (**fixed 2026-10-04**: `printStatus` prints a cleaned copy of the status, and `report` cleans the error; control characters show as `\x1b`-style escapes; logs and llama-swap's output stay raw, as `cat` would show them). A peer's error (up to 1000 bytes of the peer's reply), `message`, and model IDs go to the terminal with any escape sequences and newlines they contain, which can redraw the terminal or forge a line such as `llama-swap: ready`. `-json` already escapes them. Replace control characters in `printStatus` and `report`; `logs` can stay as it is, like `cat`.
30. **The monitor keeps sending the key after llama-swap dies** (**fixed 2026-10-04**: `Supervisor.wait` sets Stopping, "llama-swap exited; stopping what it left running", before the cleanup, which stops the monitor; tested with a leftover that ignores SIGTERM). `Supervisor.wait` stops leftover model servers (up to 5 s) before it changes the status, which is what makes `syncMonitor` cancel the monitor. Until then the monitor's reconnects (every 250 ms at first) and the model-log watchers carry the key to whatever listens on the port next, such as another user's program on a shared Mac. Fix: let the app know the process has gone before `terminate` runs.
31. **Text that isn't valid UTF-8 makes the shims raise** (**fixed 2026-10-04**: every string for the shims goes through `macos.cString`, which replaces bad bytes, and `str()` never returns nil, falling back to decoding byte for byte; a harness showed an alert with invalid UTF-8 in its title, text and output box, without an exception) (verified in a harness: `str()` returns nil for it, and `alert.messageText`, `informativeText`, a menu item's title, `NSAttributedString` and a field's `stringValue` each raise an exception on nil).
    - Such bytes can come from llama-swap: `Monitor.post` cuts an error body at 300 bytes, which can split a character, and `Validate` passes llama-swap's output on whole. Both reach `app.problem`.
    - In the app, that's either a crash, which takes llama-swap down with it, or a caller left waiting for ever. Which of the two wasn't tested.
    - Fix: `strings.ToValidUTF8` in the Go wrappers (`Alert`, `Confirm` and the rest), or a `str()` that never returns nil.
    - Today the failure alert's output box is silently left out when a line was cut mid-character (`tail` cuts at 1000 bytes).
32. **Smaller, as they come up** (**done 2026-10-04**: no `CleanupLeftovers` and no automatic start without the socket lock, and a bind lost to a simultaneous launch counts as already running; requests capped at 64 KB; logs opened with `O_NOFOLLOW`; `-listen-tailcat` reserved. The GPU-fault marker item is only noted)**:**
    - Without the control socket, the app carries on without its single-instance lock (`main.go`: any `Listen` error except `ErrAlreadyRunning`), and `CleanupLeftovers` then stops another instance's llama-swap. `Listen` can also lose a race between two launches: both find nothing listening, and the second bind fails. Don't clean up or start llama-swap without the lock.
    - `control.serveConn` reads a request line of any length (the same user only). Cap it at 64 KB.
    - A log in a folder others can write to (`/tmp`, `/Users/Shared`) is opened through whatever symlink is waiting there. `O_NOFOLLOW` would refuse it.
    - The GPU-fault marker is matched anywhere in a model's output, so with `unloadOnGpuFault`, a server that logs prompts unloads on a prompt containing it. Anyone who can send a prompt can call unload too, so this is only noted.
    - `-listen-tailcat` (Components §3) isn't in `reservedFlags`. Decide whether it should be; item 27's check can't see that listener.

**Publishing checklist** from the same assessment (not code):
- **Tag the release commit** (**done 2026-10-04**: `v0.2.1`, with the zip's SHA-256 in its message; `make publish` now creates the tag when there isn't one and checks it when there is) (`v0.2.0`, or the next version's). The binary embeds `vcs.revision`, which should be a commit people can find; 0.2.0's is on `main`, and there are no tags yet. In the release notes: the zip's SHA-256, and how to check a download (`spctl -a -vv`, and Team ID `P56KW9H72P` in `codesign -dv`).
- **Made public 2026-10-04**, after a last check of everything on GitHub (only `main` and `v0.2.1`; every commit's tree and message, the tag and the release notes clean). The settings 1 to 4 below survived the switch. Then turned on: private vulnerability reporting, secret scanning with push protection, Dependabot alerts and security updates (no alerts), approval for every outside contributor's workflow runs, and a ruleset `main` that blocks deletion and force-pushes, with no one able to bypass it (not required checks: the maintainer pushes to `main` directly, and CI skips Markdown-only changes, so a required check would wait for ever).
  - Secret scanning's first pass flagged one thing: the fake Google API key in `redact_test.go`, which has exactly the real shape. The test now puts it together at run time, and the alert was closed as used in tests. **Fake tokens in tests:** build any that match a real provider's pattern at run time (`"AIza"+"…"`), or push protection refuses the push.
- **Repository settings applied 2026-10-04:** Actions may use only GitHub's own actions, pinned to a full commit SHA (a manual CI run passed under it); immutable releases (from 0.2.2 on, a published release's assets and tag can't change; checked at 0.2.2, 2026-10-15: `make publish` worked unchanged, GitHub marks the release immutable with the zip's SHA-256 as its digest, and deleting the tag on GitHub is refused with GH013); squash merging only, with the pull request's title and description, and merged branches deleted; Projects off. Already so: no wiki or Discussions, a read-only workflow token that can't approve pull requests, no webhooks, deploy keys or other collaborators. The About description and topics were set the same day; the Packages section is hidden (GitHub Packages is for package registries, not app downloads).
- **A pull request is a way into the Mac that signs.** Agents build this project on the machine that holds the Developer ID and the notary credentials. A branch that changes `CLAUDE.md`, adds `.claude/` settings or hooks or an `.mcp.json`, or touches the `Makefile` or `packaging/`, steers or runs code there as soon as a session opens it. Read those paths by eye first, and don't check a stranger's branch out in this working copy. For milestone 6: signing secrets only in a protected environment, on tag pushes, never in a workflow a fork's pull request can trigger; pin actions by commit. (Decided 2026-10-04: no signing secrets on GitHub at all; see Signing, notarization, distribution.)
- **Forks and ad-hoc builds** (**said in the README 2026-10-04**) should use their own bundle ID (`make BUNDLE_ID=…`): under this one, an ad-hoc build leaves Local Network entries that can't be removed, and shares this app's folder, socket and keychain service name. Say so under the README's "Building from source".
- **Not security, and not tested here** (**the startup check is done 2026-10-04**: an alert when the executable's path has `/AppTranslocation/`): opened straight from Downloads, a quarantined app runs from a random read-only path (Gatekeeper's app translocation), so Launch at Login and an `llsl` symlink would point at a path that disappears. The README says to move it to `/Applications`; a check at startup (the executable's path contains `/AppTranslocation/`) could say so too.

Noted, not planned: a launcher that runs whatever its preferences name can serve malware already on a Mac as a signed parent, and the same Developer ID signs all the maintainer's work. That's inherent in what the app is, and true of terminals too.

Checked and found sound, so the next review needn't repeat it:
- **The 0.2.0 release app:** hardened runtime, no entitlements (so no injected libraries, no debugger), notarized and stapled, the designated requirement is the bundle ID plus the team ID, no local paths in either binary, and `vcs.modified=false`. `make test`, `make lint`, `make sec` and `govulncheck` are clean.
- **What can reach the app:** only the control socket (mode 0600 in a 0700 folder, plus the peer-UID check; checked on the installed app). It isn't HTTP, so no web page can reach it. The app has no listening port, URL scheme or Apple Events interface.
- **What the app runs:** llama-swap's environment is built from scratch (no `DYLD_*` or proxy variables reach it), every subprocess is started without a shell, and `lsof` and `open` get fixed paths and checked arguments.
- **Secrets:** keys come from `SecRandomCopyBytes` (48 bytes); they aren't synced, never logged, and absent from `prefs.json`, the status and the diagnostics summary (names only); the dialog uses secure fields. (Up to 0.3.1 it never wrote the clipboard. Item 54's Copy writes one value: only for this Mac, marked concealed and transient, and cleared after the Tweaks tab's delay or at Quit if the change count says nothing was copied since. The app never reads the clipboard's contents; to be reviewed with the next security review.)
- **Files:** preferences, pidfile, logs and the diagnostics zip are 0600. The pidfile cleanup checks pid, start time and name before it stops anything.
- **The repository:** the tree and `main`'s commit messages pass `CLAUDE.local.md`'s check, commits carry the noreply address, and the PNGs carry no metadata beyond a colour profile.
- **The 0.3 work** (reviewed 2026-10-18; items 39 to 46 have what wasn't sound):
  - **The managed files' structure:** every name, address, model and origin is written as a JSON string, names as quoted keys too, numbers with `%d` and booleans as fixed text; `${` is refused in all of them, and without it llama-swap's `${env.…}` and macro passes (`macros.go`, run on the raw text and again on the merged document) can't be reached. Duplicate names, origins and models are refused before llama-swap would refuse them.
  - **The first-line check:** a file without the note is left alone and the start fails naming it; the write goes to `name.tmp` (llama-swap reads only `.yaml` and `.yml`) and is renamed over the name, which replaces a symlink rather than writing through it.
  - **Merging as a security property:** the app's lists widen the user's only by entries typed into the app under the same account that owns the config; a switch or `maxAge` set differently is refused by llama-swap naming `security.yaml` (`TestManagedCORSReal`), and a peer in both places is refused. A peer's model can't take a local model's name: llama-swap resolves local IDs and aliases first (`ResolveBaseModel`), and a peer FQN matching a local ID, alias, selector or pin is refused (`ValidatePeerNamespace`).
  - **CORS isn't a lock,** as the README says: `cors.go` passes a non-OPTIONS request from an unlisted origin to the handler and only withholds the headers.
  - **The bridge:** Go copies both C strings before returning and the dialog frees the reply; the fetch runs on a GCD thread and its reply is applied through `main_async`, so it runs during the modal dialog; the block holds only weak references to the tab and the peer. The harness (a reply for a peer removed meanwhile, one arriving while the General tab showed, and one landing after Cancel, after Save and after `lsl_close_dialogs` from another thread) ran clean, with no "pointing at it" line in AppKit's log. The reply's model IDs reach Go for `checkPeers` (CR, LF and `${` are refused; DEL isn't: item 41).
  - **The fetch itself:** TLS verified as Go's default transport does, no proxy, 15 s for the whole exchange including the body, a 16 MB cap, and a redirect loop stops after ten (item 39 is the redirect that doesn't loop).
  - **Diagnostics:** the config folder's files go through the same redaction as the config; `${env.NAME}` references are kept (`envRef`) and a URL's password is blanked (`urlPassword`), by reading the rules.
  - **`args`:** `-config-dir` and `-watch-config` are refused there in every form Go's flag package reads, and the lift handles `-flag`, `--flag` and `-flag=value`.
  - **The keys file:** names are `[A-Z0-9_]+` after `LLSL_`, and values are non-empty and without spaces, the two things llama-swap refuses (tested).
  - **The checks:** `make test lint sec vuln` and the real-llama-swap tests pass on the branch; the new `#nosec G304` annotations cover the app's own folder and the user's config folder.

Suggested order: 23 (two flags), 25, 26 and 31 (a few lines each), then 24 and 27, then 28 with the README changes, then 29, 30 and 32. Items 24 to 31 change the app, so they're a new version (0.2.1), which also gets the fixed zip.

## Items 33 to 38

From use after publishing:

33. **A path with spaces in an environment value breaks a model's command** (reported by the maintainer 2026-10-15; **documented the same day**). Not the app's bug: llama-swap pastes `${env.NAME}` into the config's text (escaping `"` as `\"`), expands macros as text, then splits `cmd` with `shlex`, so `--model ${models_home}/x.gguf` with a path like `/Volumes/Disk - 2/models` became `/Volumes/Disk`, `-`, `2/models/x.gguf`; the lone `-` is what showed. Checked against v262 with a stand-in model that records its arguments: quoting either the value in Settings or the macro in the config (`'${models_home}'`) works, and both together put the quotes into the path. The app passes values exactly as typed and shouldn't strip quotes (a working setup would silently break). Quoting in the config is the better fix, since llama-swap's model servers inherit the variable. The Environment hint (`prefs.m`) and a README "Good to know" entry, with an example tested as written, say so.

34. **Managed configuration: a config folder, and `apiKeys` written by the app** (designed with the maintainer 2026-10-18, for 0.3.0; **built and verified hands-on 2026-10-18** on the `managed-config` branch; **done**):
    - **Where it lives:**
      - `prefs` has `watchConfig`, `configDirMode`, `configDir` and `manageApiKeys`; `Load` lifts `-watch-config` out of `args`.
      - `cmd/llama-swap-launcher/managed.go` makes `api-keys.yaml`. It's always written in the managed folder, holding only the note when the keys aren't managed, so unticking takes effect.
      - `internal/supervisor/configdir.go` writes the files just before launch, replacing only a file whose first line matches, and stages the copy for `Validate`.
      - `stopsRequiringKeys` confirms a Save that drops the managed keys while llama-swap is reachable from other machines.
      - The dialog has the menu, the folder field with Choose… (folders only: `lsl_choose_file`'s `dirs` 2) and Show in Finder, the reload checkbox, and the keys checkbox with a hint that changes with the menu.
    - **Tested:**
      - unit tests for all of it;
      - `TestConfigDirReal` against v265: llama-swap skips a note-only file, the staged check catches an unset variable and names the real folder without touching it, and a llama-swap started this way gets 401 without the key;
      - a test program driving the real dialog through the three folder choices, with the user's own folder kept across switches, the keys checkbox enabled only with the managed folder, and the reply checked.
      - end to end with the dev app through `llsl` and `prefs.json` edits: the lifted `-watch-config`, the managed folder (`0700`, its file `0600`), the user's folder, a missing folder refused with llama-swap left running, and a duplicate model reported by llama-swap's own error.
    - **Verified hands-on by the maintainer:**
      - the reload checkbox, lifted from `args` and turning `-watch-config` off for real;
      - the user's folder: the alert with none chosen, the folders-only picker (New Folder too), used after a restart, not used once off, and its path remembered;
      - the managed folder greyed out, with Show in Finder;
      - the keys checkbox enabled only with it; the file written with a new key and emptied when the box is cleared; `curl` getting 401, the UI's login accepting the key, and `llsl status` showing it;
      - unticked: the UI open, and the warning suggesting the checkbox.
    - **How llama-swap combines `-config` and `-config-dir`** (read in v265's `internal/config/merge.go`, then tested against v265 with throwaway configs):
      - `-config` comes first, then the folder's top-level `*.yaml` and `*.yml` files in name order; each file's `${env.…}` is filled in before merging.
      - Lists join: an `apiKeys` list in each file makes both files' keys work. Sections merge key by key.
      - Errors: a single value set differently in two files (`logLevel`), the same ID twice in `models`, `groups`, `peers`, `profiles` or `matrix`, and a list in one file against a single value in another. The error names the file.
      - Unknown keys are silently ignored: `apikeys:` in lowercase does nothing, and `-validate` still passes.
      - `-validate` and `-watch-config` cover the folder; the watcher polls every 2 s. A failed reload, such as a folder file naming a variable llama-swap doesn't have, logs a warning and keeps the old config.
      - **So managed settings must be lists or new named entries,** which add to the user's own. A single value would break loading whenever the user's config sets it too.
    - **General tab:**
      - **Config folder:** a menu, None (the default; no `-config-dir`), Your own folder (a path and **Choose…**; the app never writes there) or Managed by the app (`llama-swap.d` beside `prefs.json`, shown greyed, with Show in Finder). A menu rather than two checkboxes, as on the Logs tab, because "managed but not enabled" means nothing. In the managed folder the app writes only its own files (`0600`, each starting with a line saying the app writes it) and leaves any others alone; being in Application Support, it never brings a macOS access prompt.
      - **Reload the config when it changes:** a checkbox for `-watch-config`, replacing the Extra arguments field. llama-swap v265 has nine flags, and the app sets or refuses all but this one.
    - **Secrets tab:** a checkbox that makes llama-swap require the app's keys: the app writes `api-keys.yaml` with `apiKeys: ["${env.LLSL_<NAME>}", …]` in the managed folder. It's enabled only with the managed folder, with a hint saying where to set that, and it's off by default, so an update doesn't lock clients out. The values still reach llama-swap only through its environment, and keys in the user's own config keep working, since lists join.
    - **`args` stays in `prefs.json`,** off the dialog, for flags newer than the app. `-watch-config` joins the refused flags: one already in `args`, in any form Go's flag package reads, is lifted into the new setting on load and written the new way at the next Save. Both set and disagreeing (only a hand edit can do that) gets the usual alert. Any flag that becomes a setting later follows the same pattern.
    - **Restarts:** after a change to the keys or what the managed file holds, the app validates against a temporary copy of the folder with the new file, and writes the real one only once the old llama-swap has stopped. A failed check leaves nothing half-done, and a watching llama-swap never sees the new file before it has the new variables.
    - **Also:** item 27's warning and its Save confirmation count the managed keys; Collect Diagnostics includes the folder's files, redacted like the config; `llsl status -json` and the README cover the new settings.
    - **Downgrades:** 0.2.x refuses keys it doesn't know (item 12), so after 0.3.0 has saved `prefs.json`, an older app shows an alert naming the first new key. Going back means deleting the new keys by hand; the changelog says so.

35. **HTTPS, with a certificate and key the user has** (the maintainer, 2026-10-18; decided 2026-11-28; **built and verified hands-on 2026-11-28, released in 0.3.7**). Some people want llama-swap on HTTPS, which the app refuses today (item 28). llama-swap reads `-tls-cert-file` and `-tls-key-file` once, at start, and then serves only HTTPS on the listen address; its own default port with TLS is 8443.
    - **Only beyond this Mac, for now** (the maintainer): a certificate from a public authority can't name `localhost` or `127.0.0.1`, so HTTPS is offered only when llama-swap listens beyond this Mac (not on `127.0.0.1`, `::1` or `localhost`), until self-signed certificates come.
    - **Settings → Security, a section of its own, under Web pages:**
      - **Serve llama-swap over HTTPS**, greyed out while llama-swap listens on this Mac only, with the reason. Save refuses it with a loopback address, pointing to General.
      - **Certificate** and **Private key**, each a path with **Choose…**, shown and saved with `~` (item 62).
      - **Address for links:** empty means automatic, the placeholder showing what that is: this Mac's own hostname when the certificate covers it, otherwise the certificate's first name that isn't a wildcard. Typed, it's used as given (the maintainer: "more options for people to do things their weird own ways").
      - **A status line** says what the app read: the name, the issuer, the expiry date, and the link that Open llama-swap UI will use.
      - **Needs no managed config folder:** these are command-line flags, unlike Web pages.
    - **Settings → General: the port as a field of its own,** beside the address (the maintainer). Ticking HTTPS changes port 8080 to 8443, and unticking changes 8443 back, at once, in the dialog. Any other port is the user's choice and is left alone. `prefs.json` keeps `listen` as one `host:port` string, so older versions still read it.
    - **Checked at Save, refused:** a file that can't be read, a key that doesn't match the certificate (`tls.LoadX509KeyPair`), an expired certificate. llama-swap's `-validate` doesn't check TLS, so a bad pair would otherwise only show as llama-swap stopping at start.
    - **Checked, warned in the status line:**
      - a certificate file without its intermediates (one certificate, not self-signed): choose the bundle;
      - a key readable by other users;
      - a certificate that names neither this Mac nor the address for links.
    - **Without UI:**
      - **The app's own requests** (the monitor, `-load`, the peer checks) go to `127.0.0.1` over HTTPS and trust exactly the configured certificate, compared byte for byte, not by name. So the name doesn't matter to them, and a self-signed certificate will work the same way.
      - **Open llama-swap UI** uses `https://<address for links>:<port>/ui`.
      - **The flags leave `args`' refused list** and become settings, as `-watch-config` did (item 34). In `args` they stay refused, pointing to the setting.
      - **Item 91's wait at launch** covers the certificate and key too.
      - **`llsl status`** shows `https://` in the listen line and a line with the certificate's name and expiry; the JSON gets the same fields (README).
    - **Testing:** the maintainer has a wildcard certificate from a public authority, with its bundle, for the LAN's domain.
    - **With it:**
      - **README:** the Security and General sections, `llsl status`, the JSON.
      - **The screenshots of both tabs,** the maintainer's to retake.
      - **Peers and scripts** that point at this llama-swap switch to `https://`.
    - **Built:** as decided.
      - `internal/certs` reads the pair as llama-swap will (`tls.X509KeyPair`) and makes the status line's facts and warnings.
      - The supervisor's status carries the certificate llama-swap was started with. The app's requests trust exactly it, through `health.NewClientTrusting`: `InsecureSkipVerify` with a byte-for-byte `VerifyConnection`, annotated for gosec; `VerifyConnection` still runs with the usual checks off, which a test shows. Fetch Models keeps normal trust.
      - The dialog's status line comes from Go as the fields change (`lsl_describe_https`, as Fetch Models' bridge).
      - The address for links, left empty, picks this Mac's own name when the certificate covers it, then this Mac's short name under a wildcard's domain, then a plain name.
      - The status JSON's `https` object has `names`, `expires` and `url`.
    - **Tested:**
      - **Unit tests:** test-made chains (a bundle and a certificate alone, a mismatched, an expired and a self-signed pair), the pinned client against `httptest`, the split address, Save's checks and the status line.
      - **A test program on the real dialog:** the port switch (8080 and 8443, any other port left alone, an empty one following), the loopback rule, the status line, and the reply.
      - **The real-llama-swap test `TestRealLlamaSwapHTTPS`:** llama-swap v277 serving HTTPS with a test-made certificate for another name; a monitor trusting exactly it follows it at `127.0.0.1`, one with ordinary trust can't.
    - **Verified hands-on (2026-11-28,** the dev app on `0.0.0.0` with the maintainer's wildcard certificate from a public authority):
      - **Serving:** ready over HTTPS, with the peer check going through it. The whole chain was served and verified at the Mac's name, `127.0.0.1` was refused by name, and plain HTTP was refused.
      - **In the browser:** Open llama-swap UI opened with no warnings, and the browser's certificate inspection showed no errors.
      - **The Security tab:**
        - the certificate-alone file was warned about;
        - the authority's intermediates file, chosen as the certificate, was refused at Save as not the key's;
        - the port switched only from 8080 or an empty field;
        - `127.0.0.1` turned the section's status red, and the box greyed out once unticked.
      - **The first connection** from the network was held by macOS's firewall and Little Snitch until allowed, as for anything listening beyond this Mac.
    - **Deferred:** self-signed certificates, noticing a renewed certificate, and a notification before expiry are item 95.
    - **Found at release:** CI's govulncheck reported GO-2026-6859, a `net/http` HTTP/1 server crash fixed in Go 1.27.4. It's unreachable, as the app serves no HTTP, but `go.mod` moved to 1.27.4 and the release was rebuilt with it.

36. **Managed peers** (decided with the maintainer 2026-10-18, the next 0.3 item; **built and verified hands-on 2026-10-18** on `managed-config`; **done**):
    - **Verified hands-on by the maintainer** with a real peer and its key as a secret variable:
      - the key menu listing an unsaved secret variable;
      - Fetch without a key refused, with one working, and refused again without;
      - the checklist, filter, Tick/Untick All Shown and Add;
      - `/v1/models` listing what was ticked, and a request through the dev app to the peer working;
      - `llsl status` showing the peer, and Show in Finder finding both files;
      - a removed key variable flagged in the menu and refused at Save;
      - greyed out without the managed folder, with the peer's models gone after a restart.
    - **Timeouts** (asked for by the maintainer 2026-10-18, after looking at their own peer, which waits 600 s for a reply): three of llama-swap's six, `responseHeader`, `connect` and `keepalive`. The other three (`tlsHandshake`, `expectContinue`, `idleConn`) wait until one is needed.
      - The fields show llama-swap's v265 defaults (60, 30, 30; `prefs.DefaultResponseHeader` and the rest) and take 0 for no limit.
      - `prefs.PeerTimeouts` holds pointers: nil, from a blank field or one left at the default, keeps llama-swap's default and isn't written, so an untouched peer follows if llama-swap changes it. In `prefs.json` they're `"timeouts": {"responseHeader": 600}`, llama-swap's names.
      - A timeout being typed belongs to the peer selected then: `selectionShouldChangeInTableView:` finishes the edit before the selection moves.
      - `TestManagedPeersReal` shows llama-swap applying one: a stand-in peer taking 3 s fails after about 1 s with `responseHeader: 1`.
      - Verified hands-on by the maintainer with their real peer:
        - the defaults shown;
        - 600 written alone;
        - `connect: 0` written, and gone again when cleared;
        - bad values refused on the Peers tab;
        - an edit staying with its peer when another is clicked;
        - no crash after switching the folder and adding and removing peers.
    - **A crash found while adding the timeouts:** closing the window could crash in AppKit's teardown of the Tab order (`_recursiveBreakKeyViewLoop`), after the log said a view "has N views pointing at it that can't be found". The "editable while greyed out" fix below replaced the peers table's cells (`reloadDataForRowIndexes:`) when the managed folder changed. Cells replaced while the window's Tab order included them left pointers AppKit lost track of. `enable` now changes the cells on screen in place (`viewAtColumn:row:makeIfNecessary:NO`). Six runs of both test programs were clean afterwards, with no complaints and no crash. The 0.3 commit with the peers had the bug; it never left the branch.
    - **Two bugs found then, both fixed and in the test program:**
      - The fetch status was cut short beside the button. It now has its own line, the tab's width, up to two lines, with the whole text in a tooltip.
      - A peer's name and URL stayed editable while the tab was greyed out: each cell is a field of its own, which disabling the table doesn't reach. They now follow the tab, redrawn in place, since reloading or reselecting rows reports a selection change, and the first try at this recursed until the test program's stack overflowed.
    - **Where it lives:**
      - `prefs.Peer` (`name`, `url`, `keyVariable`, `models`) and `checkPeers`. Names match `[A-Za-z0-9][A-Za-z0-9._-]*`; URLs are http(s) with a host; the key is a secret variable that llama-swap can name as `${env.NAME}`; there's at least one model; no `${` anywhere.
      - `peersFile` in `managed.go` writes `peers.yaml`, every string JSON-quoted.
      - `fetchPeerModels` in `peers.go` makes the request. The dialog reaches it through `lsl_fetch_peer_models`, exported in `internal/macos/peers.go` and set by `SetPeerModelsFetcher`; it's called off the main thread, with the reply applied on it.
      - `LSLPeers` in `prefs.m`: two tables, a key menu following the Secrets tab, a filter, Tick/Untick All Shown, and Add. Return in the filter or Add field doesn't press Save.
    - **Tested:**
      - unit tests;
      - `TestManagedPeersReal` against v265: llama-swap reads `peers.yaml`, offers `studio/big-model` and `studio/org/other`, sends the stand-in peer `Bearer` plus `x-api-key` from the secret variable, and refuses a peer defined in both places;
      - a test program with a stand-in fetch of 3,000 models (off the main thread; the filter, the ticks, Return in Add, greyed out without the managed folder, the reply checked).
    - **HTTPS peers** (checked 2026-10-18, before 0.3.0, at the maintainer's question):
      - Fetch Models fetched OpenRouter's public list over HTTPS: 471 models, none left out.
      - llama-swap v265, given the same peer as the app writes it, proxied a request to OpenRouter over HTTPS and got OpenRouter's own 401 for the missing key.
      - A self-signed peer is refused by both: llama-swap with a 502 ("peer proxy error: tls: failed to verify certificate: x509: certificate signed by unknown authority"), Fetch Models with a plain message saying a self-signed certificate needs macOS to trust it (`tls.CertificateVerificationError`; tested).
      - Go verifies through macOS, so a certificate trusted in Keychain Access should do for both; that wasn't tried, to leave the keychain alone.
    - **Found while building:** a llama-swap's `/v1/models` needs the key when it has `apiKeys` (401 without), marks its own peers' models (`meta.llamaswap.type: "peer"`, left out by Fetch), and leaves out `unlisted` models (hence Add). A server that isn't llama-swap has no `meta`, and all its models are offered.
    - **What llama-swap takes** (v265's `internal/config/peer.go` and `docs/config.example.yaml`): `peers` maps a peer's name to:
      - `proxy`, a URL (required);
      - `apiKey` (optional), sent to the peer as `Authorization: Bearer` and `x-api-key`;
      - `models`, the models it serves (required, not empty);
      - optionally `filters` (`stripParams`, `setParams`) and `timeouts`;
      - `tailcatKey`, for `tailcat://` proxies (item 37).

      A peer is another llama-swap or any server with the `/v1/` API (the example uses OpenRouter). Its models are `peer/model`, or the bare name when only one peer has it.
    - **The whole peer lives in one place.** `peers` is merged by name (item 34), so a peer's name can appear in only one file: the app can't add a key to a peer from the user's config, and a managed peer can't take filters or timeouts from it. So a peer is either the app's, with what the UI offers, or the user's. Advanced options stay in the user's config until the app offers them.
    - **Plan:**
      - A Peers tab in Settings, with a table of peers: name, URL, key (secure, optional) and models.
      - The app writes them to `peers.yaml` in the managed folder, which it requires, like Require these keys.
      - **A peer's key is one of the Secrets tab's secret environment variables** (the maintainer's call, 2026-10-18), picked from a menu (None, or the variables). There's no second kind of secret: `peers.yaml` gets `apiKey: "${env.NAME}"`, as written by hand, and an existing peer whose key is already a secret variable moves over unchanged. The menu follows the Secrets table while the dialog is open, as "The app uses" follows the keys; a peer whose variable is gone is refused at Save. Plain Environment variables aren't offered.
      - URLs are `http://` or `https://` (Tailcat later).
      - Collect Diagnostics redacts the peer keys like the others; `peers.yaml` holds only URLs and variable names.
    - **To settle when building:**
      - the table's layout, since a provider like OpenRouter lists many models;
      - **Fetch models** (wanted, 2026-10-18): asks the peer's `/v1/models` and offers what it serves. The request is made in Go (the dialog calls back into it), with the proxy-free client, sending the chosen variable's value as it stands in the Secrets table (unsaved edits included) as `Authorization: Bearer` and `x-api-key`, as llama-swap does. It runs from the app, which has the Local Network permission. Check what another llama-swap's `/v1/models` lists for its own peers' models before deciding whether to offer them.

Item 37, Tailcat, is open: see the [roadmap](roadmap.md).

38. **Managed CORS: which web pages may use llama-swap** (asked for by the maintainer 2026-10-18, "the last of the low-hanging fruit", reversing item 27's decision not to raise llama-swap's default; **built and verified hands-on 2026-10-18** on `managed-config`; **done**). Four of `security.cors`'s settings: `allowedOrigins`, `allowCredentials`, `allowPrivateNetwork` and `maxAge`. `allowedMethods`, `allowedHeaders` and `exposedHeaders` wait until someone asks.
    - **llama-swap's rules** (v265's `internal/config/security.go` and `internal/server/cors.go`):
      - Without `allowedOrigins`, any page may use it (`*`), its long-standing default. With it, only those pages, and an empty list is an error.
      - The other settings require `allowedOrigins`. `"*"` can't go with `allowCredentials` or `allowPrivateNetwork`.
      - Origins are `scheme://host[:port]`, nothing after.
      - `maxAge` 0 means its default, 86400.
      - Private Network Access is answered only on a preflight that asks (`Access-Control-Request-Private-Network: true`).
    - **Checked against v265:**
      - a folder file's origins add to the main config's;
      - an unlisted origin's preflight gets no `Access-Control-Allow-Origin`, but its plain `GET` still gets 200: CORS stops a page reading replies or sending JSON, not a simple request such as an unload, so the README says API keys are the lock.
    - **Where it lives:**
      - `prefs.CORS`: `restrict`, with the origins kept while it's off, and `maxAge` as a pointer like the peer timeouts.
      - `checkCORS` mirrors llama-swap's checks and refuses `"*"`, since unticking already means any page.
      - `securityFile` writes `security.yaml`: the two switches only when on and `maxAge` only when changed, since each is a single value that would clash with a different one in the user's config.
      - A **Security** tab, named after llama-swap's `security:` block, so TLS (item 35) can join it: the checkbox, the origins one per line, the two switches, and the cache time. All need the managed folder; the last three also need the box ticked.
    - **Tested:**
      - unit tests;
      - `TestManagedCORSReal` against v265: a listed page and the user's own both allowed, an unlisted one refused, Private Network Access and `maxAge` applied, and a switch set differently in the user's config refused, naming `security.yaml`;
      - the dialog test program: enabling, typing origins, the reply, and no Tab-order complaints in AppKit's log.
      - Verified hands-on by the maintainer with a real browser and a test page on another origin (`http://localhost:18300`, fetching `/v1/models`):
        - allowed by default, blocked once restricted to another page, and allowed once listed;
        - `security.yaml` listing both origins;
        - Private Network Access and a 600 s cache in a real preflight's headers;
        - a trailing slash, `*` and a word for the cache time each refused with its own message;
        - the tab greyed out without the managed folder.

## Items 39 to 46

From a security review of the 0.3 work by Claude Fable 5.1 (2026-10-18), before `managed-config` is merged and released as 0.3.0. The branch's whole diff against `main` was read and checked against llama-swap v265's source (`internal/config/merge.go`, `load.go`, `macros.go`, `peer.go` and `security.go`, `internal/router/peer.go`, `internal/server/cors.go`), and every item marked "tested" was tried, not only read: Go programs replicating `fetchPeerModels` and the managed files against stand-in servers and a real v265 on spare ports, and a clang-built harness driving the real Peers tab (Components §1, "Testing shims"). `make test lint sec vuln` and the real-llama-swap tests pass on the branch. Nothing found lets a peer or a web page take over the app or read a secret it wasn't given. What to fix, or say, before 0.3.0:

39. **Fetch Models follows redirects, and the key goes with them** (**fixed 2026-10-18**: `noRedirects`, `direct` with `CheckRedirect` returning `http.ErrUseLastResponse`; a 3xx is reported as "the peer redirects to …; use that address instead", with the address's password redacted. The maintainer, on load balancing: a peer behind one is reached through the balancer, nginx say, at one address; no redirects. Tested: a redirect to another server never reaches it, one on the same server is reported) (tested with a replica of `fetchPeerModels` and `health.NewClient` against stand-in servers): a 3xx from the peer is followed, up to ten times. Go drops `Authorization` (and cookies) when a redirect leaves the hostname, but `x-api-key` isn't on its list, so a redirect to another host delivers the key there; a redirect to the same hostname on another port, or from `https://` to plain `http://`, keeps both headers. llama-swap's own peer proxy (`httputil.ReverseProxy`, `internal/router/peer.go`) never follows a redirect, so a peer that redirects is no use to it anyway. Who could exploit it: the peer itself, which has the key already, or whoever can answer for it, which over plain `http://` means the key was in the clear regardless. So it's low, and two lines: give the fetch a `CheckRedirect` that returns `http.ErrUseLastResponse` (on a client of its own, or on `direct`; llama-swap doesn't redirect either), and report a 3xx as "the peer redirects to …; use that address". If following is ever wanted, follow only within the same scheme, host and port, and drop both headers otherwise.
40. **A password in a peer URL is a second kind of secret, kept in the clear** (**fixed 2026-10-18**: `checkPeers` refuses a URL with a user name or password, saying to put the key under Secrets and choose it as the peer's key) (tested: the fetch sends it; read: llama-swap doesn't): `checkPeers` accepts `http://user:pass@host`, while `checkCORS` refuses userinfo in an origin. Go's client turns the URL's userinfo into `Authorization: Basic` when no key is chosen (the Bearer wins when one is), so Fetch Models works with such a URL and the user need never add a secret variable; the password then sits in `prefs.json` and `peers.yaml`, outside the keychain, and llama-swap's proxy, whose `Rewrite` uses `SetURL`, drops the userinfo, so requests through llama-swap get a 401 that looks like the peer's doing. Fix: refuse `u.User != nil` in `checkPeers`, saying to put the key under Secrets and choose it as the peer's Key. Collect Diagnostics would blank it (`urlPassword`; read, not run).
41. **A model ID with a control character makes `peers.yaml` unreadable** (**fixed 2026-10-18**: `prefs.UsableModelID` refuses control characters (`unicode.IsControl`, so tab and NUL too), more than `MaxModelID` (1,000) characters, spaces at either end and `${`; `checkPeers` uses it, and Fetch Models leaves such IDs out and says how many ("3 left out, with names llama-swap's config can't take"), so a peer can't plant one. The status line now wraps to its two lines: a truncating line-break mode had kept it to one) (tested against v265, and through the dialog): `quoted` is `json.Marshal`, which escapes only characters below U+0020 (plus `"`, `\`, `<`, `>`, `&`, U+2028 and U+2029); DEL (U+007F) and the C1 controls U+0080 to U+009F, except U+0085, are written as they are, and yaml.v3 refuses the file with "control characters are not allowed", naming `peers.yaml` and not the model. `checkPeers` refuses only CR, LF, leading or trailing space, an empty ID and `${`. The IDs come from the peer's `/v1/models` through Fetch Models (the harness showed DEL and a 20,000-character ID arriving in the dialog's reply for Go to check), so a peer can plant one; once the user ticks it, llama-swap won't start, or reload, until it's unticked. The same `quoted` writes names, URLs and origins, whose own checks (`validPeerName`, `url.Parse`) happen to exclude these. Fix: refuse `unicode.IsControl` runes in model IDs, and cap their length (1,000 characters, say), or have `quoted` escape them. For the record, what v265 takes written this way: NUL and tab (escaped as `\u0000` and `\t`), U+2028, `- a: b #c [d] {e} 'f' "g" \h <i> & j`, `$ {env.X}`, `../../etc/passwd`, `/upstream/x` and a 200 KB ID, each listed back as `studio/…`.
42. **A secret's value isn't inert in llama-swap's config** (**fixed 2026-10-18** for the values the app's own files point to: Save refuses `${` in an API key and in the secret variable chosen as a peer's key. Other secret variables are left alone, since nothing the app writes names them) (tested against v265): llama-swap fills in `${env.…}` once per file (`merge.go`, `parseSource`) and again on the merged document (`load.go`), so a secret variable whose value holds `${env.OTHER}` reaches the peer with OTHER's value spliced in, and one holding `${PORT}` stops llama-swap loading ("peers.studio.apiKey: unknown macro"). A newline is refused by llama-swap's own check, and `\` and `"` are escaped correctly (`sanitizeEnvValueForYAML`), so `a\b"c'd` arrives intact. Only the user's own values, and the same happens to a `${env.…}` in their own config, so this is a note: refuse `${` in a secret's value at Save, as the app does for everything it writes, or leave it to llama-swap's message.
43. **The staged check can pass where the real start fails** (**fixed 2026-10-18**: `stageConfigDir` fails on a YAML name it can't read, naming it ("llama-swap would read …, and it can't be read"), so Restart refuses and leaves the running llama-swap alone. Tested with a dangling symlink) (llama-swap's side tested, the app's read): `stageConfigDir` skips an entry it can't read ("a symlink to nothing, say"), but llama-swap doesn't: a dangling symlink, or a symlink to a folder, named `*.yaml` in the config folder makes v265 fail with "failed to read config …: no such file or directory" (or "is a directory"), at `-validate` and at start alike. So Save and Restart validate a copy without it and pass, and the start then fails with "stopped with a problem" instead of the alert that leaves the old llama-swap running. Only a hand-made symlink in the managed folder, or the user's own, does it. Fix: pass the read error on as a validation failure naming the file. The copy itself is sound: `os.MkdirTemp` in the per-user `TMPDIR` (0700), files 0600, removed after `-validate`, and messages name the real folder.
44. **`llsl status` and the Save confirmations describe the preferences, not the llama-swap that's running** (**fixed 2026-10-18**: the spec carries `KeysRequired`, and the supervisor's status hands it and `ConfigDir` on from what was started; `llsl status` uses them while llama-swap runs, and the preferences only while it doesn't. A Save that opens llama-swap to other machines while the app has keys it isn't listing asks first (`opensWithUnlistedKeys`)) (read): `apiKeysRequired`, `configDir` and `managedConfig` come from the current preferences, so after a Save answered with "Later", `llsl status` prints "api keys: required, as the app manages them" while its `warning` says llama-swap isn't asking for keys yet; an agent reading the first line believes it. Derive `apiKeysRequired` from what the supervisor started (the spec's `ConfigFiles`, carried in its status as `APIKey` is), or from `!snap.Open`. Likewise `opensWithoutKey` counts keys that nothing requires: with keys in the app, `manageApiKeys` off and no `apiKeys` in the config, moving `listen` to `0.0.0.0` asks nothing, and only item 27's warning catches it after the restart. That's how 0.2 behaved; now that the app can know it isn't managing them, the confirmation could say so.
45. **`args` is invisible** (**fixed 2026-10-18**: a greyed-out "Extra arguments" line at the end of the General tab when there are any, with the whole text in a tooltip and a hint to change them in `prefs.json`; and a line in the diagnostics summary) (read): a flag in `args` changes what llama-swap runs, and Settings no longer shows it. `prefs.Load` still refuses the reserved flags, and Save keeps the value (`macos.Preferences` decodes the reply over the form it was given; checked). Show a greyed-out "Extra arguments (prefs.json): …" line on the General tab when there are any, and list them in the diagnostics summary; `prefs.json` is in the zip, so they aren't hidden there.
46. **Smaller, as they come up:** (**all done 2026-10-18**: `str()` for the reply; Show in Finder opens only a folder, and beeps otherwise; the Key hint says the secret is sent to that peer with every request; the README's Peers section says so too, with `http://` sending it unencrypted, and refuses a URL password and a redirect; the app's managed folder is refused as "Your own folder", compared with `os.SameFile`; and the README's Web pages section has a hedged line on a browser that's logged in to llama-swap's UI)
    - `fetched:` makes the reply an `NSString` with `stringWithUTF8String:` rather than `str()`; nil (not reachable, since Go's `json.Marshal` always yields valid UTF-8) would make `JSONObjectWithData:nil` raise. One word.
    - `showConfigDir:` opens whatever the field names with `openURL:`, which for a file means its application, as a double-click would. The picker (`dirs` 2) can't return a file, so only a path typed by hand does it; reveal with `activateFileViewerSelectingURLs:` instead, or check it's a folder first.
    - The Peers tab's Key hint ("one of the secret variables on the Secrets tab, or None") doesn't say the value is sent to that peer with every request, `HF_TOKEN` included if chosen; one more clause. The README's Peers section should say that with `http://` the key crosses the network unencrypted, as item 28 says of llama-swap's own keys.
    - Choosing the managed folder as "Your own folder" keeps the files the app wrote there in effect while the Peers, Security and Require-these-keys settings show greyed out. Refuse that path for "own", or say so.
    - `-watch-config false` as two words isn't a form Go's flag package reads for a bool, so the lift rightly leaves it alone. Nothing to do.

    A note on web pages, not tested (no GUI control): a browser that has logged into llama-swap's UI (Basic, a key as the password) may attach that login to a cross-origin request from another page when the page asks for credentials; CORS then withholds the reply, but a simple request such as an unload has been sent. So on a Mac where the UI is used from a browser, "API keys stop that" in the README's Web pages section holds only for pages the browser carries no login for. Whether current browsers still send a cached Basic login cross-origin wasn't checked; worth a line if someone asks.

Suggested order: 39, 40 and 41 (a few lines each; 41 closes the only way a peer reaches the config), then 43, 44 and 45, then 42 and 46.

**The fixes for 39 to 46 were verified hands-on by the maintainer (2026-10-18):**
- a password in a peer URL refused at Save, and at Fetch Models too, before anything is sent;
- the Key hint;
- the managed folder refused as "Your own folder";
- a hand-written `args` entry shown greyed out on the General tab, with the restart refusing the unknown flag and leaving llama-swap running;
- the new "Open llama-swap to the network?" question, with Back;
- `llsl status` and the menu saying llama-swap isn't asking for the keys yet, after a Save answered "Later".

The same check found three things about the dialog's look, not new with 0.3 but worth fixing while its size was changing:
- the Show in Finder button had widened the General tab, and with it every tab, leaving an empty band on the right;
- the tab labels looked soft on a non-Retina display;
- the lists on Secrets, Peers and Security didn't reach the right margin.

All three are fixed (Components §1).

## Items 48 to 52

From use after publishing, continued. Item 47, the next configuration push, is open: see the [roadmap](roadmap.md).

48. **Environment as a table, and the hints on hover** (the maintainer, 2026-10-20; **the table built and verified hands-on 2026-10-24**; **the hints built and verified hands-on 2026-10-24**; **done**).
    - **Built:** `LSLSecretTable`'s `plain` (no dots, no Show), on the General tab filling the grid cell the fields above set (`secretTable`'s width 420), so the dialog stays 664 × 851. `env` crosses as rows (`SecretField`); the dialog refuses a row without a name and a name listed twice (before, the last one won), and `prefs.Validate` checks the names as before. Values are used as typed, untrimmed. Tested: unit tests, and a test program in the app's threading (plain cells, no Show, + and −, the reply, tab switches, six runs with Save and Cancel, nothing in AppKit's log). Verified hands-on by the maintainer: existing rows shown, + and −, rows kept across app restarts, a duplicate and a nameless row each refused with its message, and the restart offer after a change.
    - **Environment:** the General tab's Environment is the only set of name and value pairs typed into a multi-line `NAME=value` field. The API keys and secret variables on the Secrets tab are tables with + and −. The field works, but it's the odd one out, so make it a table like theirs:
      - `LSLSecretTable` (`prefs.m`) with plain values: no dots and no Show, the value in the same fixed-width font, and the same + and −.
      - The dialog sends `env` as rows of `name` and `value`, as it does `secretEnv`, so Go keeps every check, and an error names the variable rather than "environment, line 3". `prefs.json` keeps its map, so hand edits are unchanged.
      - Item 33's advice on quoting a path with spaces moves into the table's tooltip (below). The README's `env` row keeps it, and its Settings intro's "one per line" changes.
    - **The hints, built:** `explain(tip, views)` (`prefs.m`) puts each explanation on its field and label: on General the binary, config folder, Environment (with item 33's quoting advice) and Extra arguments; on Secrets both tables and The app uses; on Peers the table; on Security the origins; on Logs all three. Still on screen, as `hint`s: what `0.0.0.0` exposes, Require these keys', the Peers tab's and the Security tab's managed-folder texts (they change with the folder), the Security tab's simple-request warning, and the Peers tab's key warning. The stacks name their views for spacing and stretching, rather than counting them. The dialog went from 664 × 851 to 664 × 817; the Peers tab now sets its height. Tested with the test program: every tooltip in place, the hints that remain, six runs with nothing in AppKit's log.
    - **After the maintainer's first look (2026-10-24):** the Secrets tooltips moved from the tables to their whole boxes, so the column headers show them, as Environment's do; llama-swap's output describes all three choices; Environment has a bold title above it and spans the tab's width like the other tabs' lists; and the four checkboxes at the bottom of General start at the labels' left edge. Measured in the test program: Environment and the Secrets tables both 580 wide from 16 points in, the checkboxes at 16.
    - **After the second look:** the binary, config file, config folder and listen rows moved left, their widest label at the left edge as on the Logs tab (it had started 42 points in; now 14, like Logs'), and Health check every is a row from the left edge, like the Security tab's cache time. Verified hands-on by the maintainer: every tooltip (the Secrets boxes with their headers, llama-swap's output describing all three choices), Environment full width, and the alignment. The reload checkbox stays in the field column under the config folder (decided 2026-10-24): it's llama-swap's `-watch-config`, belonging to the config above it, while the four at the bottom are the app's own; left-aligned where it is, it would belong to nothing. Headings over the two groups are the next step if that ever reads badly.
    - **Hints on hover:** most of the grey text under the fields explains what a field is for, and takes room every time the dialog opens. Move it into tooltips on the field and its label, and use the room to tidy the layout.
      - **Into tooltips:** the explanations, such as "Leave empty to look in the usual install locations", the config folder's, the logs', "Any of the keys works…", "One per line, as the browser shows it…", and the Peers tab's description.
      - **Kept on screen, shorter if need be:** the warnings, several of them added by security reviews so that they'd be seen: what `0.0.0.0` exposes (item 20), that a peer's key is sent with every request (item 46), and that a web page can still send a simple request such as an unload (item 38). The same goes for the hints that say why something is greyed out ("Needs Config folder: Managed by the app"), which change with the settings.
      - **Tooltips are easy to miss:** they appear only after a pause and can't be reached from the keyboard. If that proves too hidden, the usual alternative is the round ? button beside a field, opening a popover with the text. Check first that a popover works inside the modal dialog.
      - **Tooltips work in the dialog** (the maintainer, 2026-10-20: the Peers tab's timeout fields, which explain themselves only in theirs). They're the only tooltips on a field that's always there: the others show the whole text of something cut short, so most fields show none.
    - **Then:** run the dialog test program (Components §1) and check for the Tab-order complaints. Every Settings screenshot in the README changes, the General tab's most, so retake them when the maintainer chooses.

49. **Turning a peer off without removing it** (the maintainer, 2026-10-23; **built and verified hands-on 2026-10-24**; **done**).
    - **Built:** `Peer.Disabled` (`"disabled": true`, written only when set); `peersFile` skips it and `ManagesPeers` counts only peers that are on; `checkPeers` lets its key's variable be gone, and the dialog skips item 42's `${` check for it; `samePeer` compares it, so it gets the restart offer. In `LSLPeers`, an `on` column first, a tooltip on each checkbox, and a peer that's off greyed, restyled in place. Tested: unit tests; `TestManagedPeersReal` against v266 with a peer that's off and whose variable is gone (llama-swap starts and doesn't list its models); the test program (the boxes from the preferences, toggling greys and ungreys, a new peer ticked with its name being edited, the boxes greyed without the managed folder, the reply's booleans). Verified hands-on by the maintainer: a peer greyed when unticked, the restart offer, the peer gone from `peers.yaml` and back when ticked again, turning one on with its key's variable removed refused, the boxes greyed without the managed folder, and the checkbox's tooltip. In a hand-kept config a peer can be commented out and back in. The Peers tab has only + and −, so stopping a peer for a while loses its address, key, models and timeouts.
    - **The dialog:** a checkbox column on the left of the peers table, without a heading, like the models checklist's. New peers start ticked.
    - **`prefs.json`:** `"disabled": true` on a peer that's off, and nothing on one that's on. Files from before the change then mean every peer is on, with no migration, and a hand-edited file only mentions the exception. The maintainer suggested `"enable"`, with missing meaning on; `disabled` gives the same result with Go's zero value as the default and no pointer. Either works; decide when building. 0.3.0 refuses the new key (item 12), as it does 0.3's other keys after a downgrade, so the changelog says so.
    - **What off means:** the peer isn't written to `peers.yaml`, so llama-swap doesn't offer its models, as if it were commented out. With every peer off, the file holds only the note (`ManagesPeers` counts the peers that are on). Turning one on or off changes what llama-swap runs, so it gets the restart offer (`samePeer` compares it).
    - **Checks:**
      - A peer that's off still has its name, URL and models checked, and its name stays taken, so turning it back on can't fail on those.
      - Its key's variable needn't exist while it's off, so removing a secret variable doesn't mean changing a peer's key first. Turning the peer back on with that variable gone is refused at Save, as today.
      - Fetch Models works on a peer that's off, so it can be fixed up before going back on.
    - **API keys and variables, with the fully managed config (item 47) rather than now** (the maintainer, 2026-10-23): the same switch for API keys and for environment variables, secret or not. Once the app writes the config that names them, it can catch a reference to one that's off itself, before llama-swap does, and say where: by showing that part of the config in the alert, or by opening Settings on the tab that holds it, with the offending entry highlighted (red, say). Today an entry that doesn't check out only brings the dialog back on its tab with the reason shown.
      - The stored form is less work than it looks: beside `apiKeys`, `env` and `secretEnv`, which keep their shapes, a list of the names that are off, with a missing list meaning all on.
      - Once Environment uses the secret table (item 48), one checkbox column in that class serves all three tables.
      - The work is in the rules. The key the app uses can't be off, nor a variable that a peer that's on uses as its key. A key or variable that's off but still named as `${env.…}` in the user's own config fails llama-swap's check ("environment variable … is not set"), which is right for something switched off, but needs a clear message.
      - The use that would justify it is turning a client's key off for a while, to lock that client out without losing its key.

50. **No restart offer for what a watching llama-swap reloads itself** (the maintainer, 2026-10-24; **built and verified hands-on 2026-10-24**; **done**). When "Reload the config when it changes" is on, and the running llama-swap was started with it, a Save should offer a restart only for changes a reload can't pick up. Before, `llamaSwapChanged` (`prefsdialog.go`) offered one for any change to a setting llama-swap runs with.
    - **Built:**
      - `applyPrefs` splits the old test in two: `restartNeeded` (binary, flags, environment, keys, secret variables, the key the app uses) keeps the prompt; `managedFilesChanged` compares what `managedFiles` makes before and after, only with the managed folder. So a change that writes nothing (a peer's details while it's off, peers or pages without the managed folder) no longer prompts at all.
      - With only the files changed, a running llama-swap started with `-watch-config` (`Spec.WatchConfig`, in the status), and the monitor seeing no request in flight, `reloadConfigFiles` checks them with `prepare` (the staged copy) and `Supervisor.UpdateConfigFiles` writes them under the supervisor's locks, updating its spec (so a crash restart writes them too) and `KeysRequired` (so `llsl status` follows). A failed check is an alert, leaving llama-swap as it was.
      - Busy, or not seen: the prompt, which says which requests a reload would cut off.
      - `writeConfigFiles` skips a file that already has the content, at launch too.
      - A reload ends llama-swap's event stream (checked against v266), so the monitor reconnects and probes again, and the "isn't asking for keys" warning (item 27) follows by itself.
    - **Tested:** unit tests (the split, the unchanged file's time, `UpdateConfigFiles` with nothing running, running and watching, a crash restart writing the new files, and `ErrNotWatching`); `TestUpdateConfigFilesReal` against v266: llama-swap started watching, the keys file updated live, a 401 about 2 s later, same pid.
    - **Verified hands-on by the maintainer:** a peer unticked and ticked with no prompt, the same pid, and the peer gone from and back in `llsl status`; Require these keys ticked and unticked with no prompt, `curl` and `llsl status` agreeing, and a new key prompting; the Security tab with no prompt; the prompt naming a request in progress on the dev instance, and Restart Now waiting for it; an environment change prompting; and with the reload checkbox off, peer changes prompting. A peer change without the managed folder can't be made in Settings (the tab is greyed out); only a hand edit reaches it, and `TestManagedFilesChanged` covers it.
    - **Why a restart lets requests finish and a reload doesn't** (read in v266's `llama-swap.go`, `internal/server/server.go` and `internal/router/base.go`): on SIGTERM, llama-swap closes its event streams, lets its HTTP server finish the requests in progress (`httpServer.Shutdown`), then stops the models, all within its 30 s `shutdownTimeout`. A reload (a file change, or SIGHUP) calls the old server's `Shutdown` directly: the router sends every model process SIGTERM at once, with 30 s before SIGKILL, and doesn't wait for requests. One survives only if its model server finishes it after SIGTERM, which the stand-in didn't; whether `llama-server` does wasn't checked. `unloadTimeout` (default 10 s) is the grace for an ordinary unload (the API, a TTL, a swap), not for a reload.
    - **Still a restart:**
      - The environment, which llama-swap reads only when it starts: Environment, the secret variables, and the API keys' names and values.
      - The flags: the binary, the config file, the config folder choice, the listen address, `args`, and the reload checkbox itself.
      - Whether the running llama-swap watches comes from what was started (the spec, carried in the supervisor's status as `KeysRequired` is; item 44), not from the preferences.
    - **Left to the reload:** what the app writes in its managed folder (the peers, Require these keys, and the Security tab), when nothing above changed with it.
    - **This changes when the managed files are written.** Today they're written only just before a launch, after the old llama-swap has stopped, so a watching llama-swap never reads a file naming variables it wasn't started with (item 34). Without a restart, Save writes them instead: checked first in a staged copy with the running llama-swap's environment, then written in place, each through a temporary file and a rename as now. The environment hasn't changed, so the files can only name variables llama-swap already has.
    - **Checked against v266 (2026-10-24)**, with a stand-in model, on a spare port:
      - A reload applies all three files, both ways: `apiKeys` (401 without a key, and open again when emptied), `peers` (the model listed and gone again), and `security.cors` (a listed page allowed, another refused, and `*` again when emptied). A file naming a variable llama-swap doesn't have fails the reload, logs "failed to reload config", and keeps the old config.
      - **Any reload unloads every loaded model**, even one whose settings didn't change; touching a file without changing it is enough. So a reload saves the prompt and keeps llama-swap running, not the models.
      - **A reload cuts off a request in progress:** a 6 s completion failed with a 502 at the reload, about 2.6 s in, while the same request without a reload finished. Stopping llama-swap (`SIGTERM`, as a restart does) waits for it: the request finished with a 200 at 6 s, then llama-swap exited.
      - So the plan becomes: with nothing in progress (the monitor's `inflight` count, item 2), Save writes the files and lets llama-swap reload, with no prompt; with requests in progress, the restart prompt as today, since a restart lets them finish. Environment and flag changes keep the prompt either way. Write only the files whose content changed: llama-swap reloads on any change to a file's time.
    - **The status:** `llsl status`'s `apiKeysRequired` comes from what llama-swap started with (item 44). After a Save that only reloads, it has to follow what was written (done: `UpdateConfigFiles`).
    - **A failed reload** logs a warning in llama-swap's output and keeps the old config (item 34), and the app doesn't see it. The staged check makes it unlikely, so the app doesn't watch for the warning; noted, not built.

51. **The GPU's wired memory limit, kept across reboots** (the maintainer, 2026-10-26; decided the same day, below; **built and verified hands-on 2026-11-05**; **done**; its security reviews are items 66 to 72 and 74 to 80, below, and after 0.3.4, items 81 to 84). `sysctl iogpu.wired_limit_mb=N` lets the GPU wire more memory, so bigger models fit. It needs root, and it resets at every boot. Today the maintainer sets it with a LaunchDaemon written by hand in `/Library/LaunchDaemons`. The app should do it through **`SMAppService.daemon`** (the maintainer's choice, over an `osascript` password prompt at every change; SMJobBless is deprecated).
    - **What it takes** (from Apple's documentation as remembered; check it in the spike below):
      - A daemon plist in the bundle's `Contents/Library/LaunchDaemons/`, registered with `[SMAppService daemonServiceWithPlistName:]`. Its `BundleProgram` names an executable inside the bundle, and `AssociatedBundleIdentifiers` makes System Settings show the app's name.
      - The user approves it once, in System Settings → General → Login Items & Extensions (`SMAppService.openSystemSettingsLoginItems`); the status goes from `requiresApproval` to `enabled`.
      - A helper executable: a static plist can't carry a value that changes, so a small, single-purpose program in the bundle, signed with the rest, runs as root.
      - Dev and release builds get separate daemons (the label from the bundle ID, generated like `Info.plist`). Both enabled on one Mac would fight at boot.
    - **How the value reaches root** (decided: A, "more secure, more Apple style"):
      - **A:** the helper offers an XPC Mach service (`MachServices`) and accepts only the signed app, via `xpc_connection_set_peer_code_signing_requirement` (Team ID `P56KW9H72P` and the bundle ID). It keeps the value in a root-owned file, applies it on request, and again at every boot (`RunAtLoad`). The helper is Go, with a short C shim for XPC's blocks.
      - **B:** the helper reads a value the app writes in a file the user owns. Simpler, but any program running as the user could change the limit, within the bounds below.
    - **Safety** (decided by the maintainer): bounds checked in the app and again in the helper.
      - Always at least 8 GB left for macOS: the helper refuses less, whatever it's sent.
      - Refused outright on Macs with 32 GB or less.
      - The default reserve, which Settings suggests (total minus reserve) and warns below: 8 GB for 36, 48 and 64 GB; 12 GB for 96; 16 for 128; 20 for 192; 24 for 256; 32 for 512. A size between takes the row below it (384 GB: 24).
      - 0 means macOS's default. The helper retries for a few seconds when the setting doesn't exist yet early in boot, rather than the manual daemon's `sleep 10`.
    - **Reading needs no root:** `iogpu.wired_limit_mb` and `hw.memsize` with `unix.Sysctl…`, as item 5 does. Metal's `recommendedMaxWorkingSetSize` follows the setting (checked 2026-11-05: 79626 MB at 0, 81920 at 80 GB, on a 96 GB Mac), so with the setting at 0 it shows macOS's default; but a process fixes it when it first uses the GPU, so the app reads it once at launch and trusts it only if the limit was 0 then.
    - **Turning it off** unregisters the daemon and sets 0 at once. Deleting the app leaves nothing in effect after the next reboot. Milestone 7's cask may need an `uninstall launchctl:` entry; check then. (Checked in Homebrew's source, 2026-11-05: every `uninstall` directive but `signal:` also runs on upgrade, so `launchctl:` would unload the helper, with a sudo prompt, at every `brew upgrade`, and `delete:` would erase the limit. The cask has neither: the helper's two root files are under `zap delete:`, and the caveats and README say to untick the limit before uninstalling.)
    - **The maintainer's own LaunchDaemon** and the app's would both apply at boot, in no set order: remove it once the app's works. The app could note a value it didn't set.
    - **Also:** `llsl status` shows the limit, and only Settings changes it (with A, that's what keeps the change behind the signed app). Collect Diagnostics includes the current and stored values. The non-goal "Running as a launchd daemon or agent" is about the launcher itself; reword it so the helper doesn't read as a contradiction.
    - **The first root code in the project:** a security review before it ships, as before 0.2.1 and 0.3.0.
    - **Later:** with item 47's managed models, the app knows each model's files, and could warn when one won't fit under the limit.
    - **First, a spike** (validate before building): register a minimal daemon from the dev build, with the maintainer approving it in System Settings. Check that it runs as root, whether the app must be in `/Applications`, that the XPC signature check accepts the dev app and refuses another program, and, after a reboot, whether the setting exists when the daemon starts.
      - **The spike** (2026-11-05; its code uncommitted until the feature is built: `cmd/wired-limit` (the helper: Go, with `xpc.c` for XPC's blocks), `packaging/wired-limit.plist.in`, `internal/macos/wired.m`, the Makefile's `TEAM`, and temporary menu items in `spike51.go`):
        - **Registering:** `register` returns "Operation not permitted" while the status becomes *requires approval*: that's waiting for the user, not a failure. macOS posts a persistent notification, "App Background Activity: … can run in the background for all users", and allowing it asks for an administrator's password.
        - **Approved, it runs as root:** launchd started the helper at once (`RunAtLoad`), as uid 0, from the dev app in the home folder, while logged in. Its `info` answered over XPC (uid 0, limit 0).
        - **Only the app gets through:** an ad-hoc-signed program asking it to set the limit got "Connection interrupted"; XPC dropped it before the helper saw it, and nothing changed.
        - **Setting works:** 86016 MB (84 of 96 GB) from the app's menu: `sysctl` showed it, the helper logged it, and stored it in `/Library/Application Support/<label>/wired-limit-mb`, root's, mode 0644.
        - **The approval survives a rebuild** of the dev app (same designated requirement): the status was *enabled* at the next launch, and the helper answered it.
        - **At boot it applies the stored limit:** after a reboot, launchd started the helper as root 28 seconds after the kernel, in the same second as Little Snitch's daemon (a LaunchDaemon from an app in `/Applications`), with no one opening the app. `iogpu.wired_limit_mb` already existed (it waited 0 seconds), and 86016 was applied again. With FileVault on, as on the development Mac, the password at startup unlocks the disk and logs in, so daemons and the login start together: whether the helper starts before login, with the app in a home folder, on a Mac without FileVault is untested. The cask and the README put the app in `/Applications`, as Apple's header recommends.
        - **So the plan holds:** `SMAppService.daemon`, an XPC Mach service that answers only the app (and that the app checks in turn), a value stored by root and applied at every start. The early-boot retry stays, as cheap insurance for other Macs. After the spike the maintainer set the limit back to 0 and unregistered the helper, so the feature's own test starts from a first approval.
    - **Confirmed with Touch ID, an Apple Watch or the password** (the maintainer, 2026-11-05: "It's a setting that has (small) potential to impact system stability, so requiring permission to make that change makes sense"): before the app sends the helper any change to the limit, turning it off included, LocalAuthentication asks (`LAPolicyDeviceOwnerAuthentication`: Touch ID or a paired Apple Watch, falling back to the login password, as on a Mac Studio without Touch ID). The check happens in the Secure Enclave, and the app learns only yes or no. It adds no privilege (the helper already answers only the app); it makes sure a person, not a script, confirmed the change.
      - **Declined, failed or unavailable** (cancelled, the wrong finger, no password set, or the framework refusing): the limit isn't changed, the rest of the Save is kept, and Settings shows the limit still in effect with a note that the change wasn't confirmed. Nothing retries by itself; the next Save asks again. Never a silent apply.
      - **macOS's own approval prompt** (allowing the helper to run in the background, with an administrator's password) is macOS's: the app can't choose how it asks. It accepts Touch ID where a sensor is set up; whether it takes an Apple Watch is to see.
    - **Decided when building** (proposed 2026-11-05, unobjected): the limit in whole GB in Settings (stored as GB × 1024 MB), with the suggestion and the warning in GB; after a Save that turns it on, Settings says it's waiting for approval in System Settings, and the app watches for the approval for 5 minutes, applying the limit as soon as it's given. Also, from building:
      - **A floor of 8 GB,** in the helper too (`wired.MinMB`): a tiny limit, a typo say, could starve the window server of GPU memory.
      - **The limit is never in `prefs.json`:** it lives only in the helper's root-owned file, and Settings shows what's in effect. A value anything running as the user could write would be applied without anyone confirming it.
      - **A declined confirmation** ends in an alert saying the limit wasn't changed (and what it still is), rather than reopening Settings; Settings shows the limit in effect when next opened.
      - **A limit waiting for approval is kept in memory only:** quitting the app before the approval drops it, and the user saves again.
      - **Turning it off when nothing of the app's is in effect** (the helper not allowed, or with no limit stored) just unregisters it, with no confirmation, since the limit doesn't change; if the app's limit is still in effect and the helper can't be reached, an alert says it lasts until the Mac restarts.
    - **Where:** a new **Tweaks** tab (the maintainer), for settings that are risky or fit no other tab; General has no room.
    - **When:** a 0.3.x release, before item 47's 0.4 work, is fine. Before it ships, the maintainer has Claude Fable (at Max effort) and some local models with million-token context review it hard.
    - **Built** (`internal/wired`, `cmd/wired-limit`, `cmd/llama-swap-launcher/wired.go`, `internal/macos/wired.m` and `auth.m`):
      - **The helper** (`cmd/wired-limit`): Go, with `xpc.c` for XPC's blocks (Go waits for requests in `lsl_helper_next` rather than being called). At start it applies the stored limit, waiting up to a minute for the setting to exist; then it listens on its Mach service with the app's code signing requirement set on the listener, and answers `info` and `set`. `set` checks the bounds against `hw.memsize` (`wired.Check`), applies, and stores the limit, or removes the file for 0. Built with the app's bundle ID and team (`-X main.client`, `main.team`), signed as `<bundle id>.wired-limit`; its plist comes from `packaging/wired-limit.plist.in`.
      - **The app's side** (`wired.go`): `wiredState` reads the Mac's memory, the limit, the stored limit, the helper's state, and macOS's default (from Metal at launch); `describe` is Settings' line under the box (in effect; waiting for approval; not allowed; allowed but not running; set by something else, such as a LaunchDaemon of one's own; or set by the helper, since turned off); `wiredPlan` decides what a Save needs (nothing, set, retry, off, or drop), and `applyWired` confirms a change with `macos.ConfirmOwner`, then registers, waits, sets, or sets 0 and unregisters. The answer the helper gives is checked: from root, with the limit macOS reports.
      - **Settings:** **Raise the GPU's memory limit** on the Tweaks tab, with **Up to: [ ] GB of N GB** indented under it, the line saying what's in effect, and a warning that follows the field (below the suggestion, or out of bounds). Greyed out, with the reason, on a Mac of 32 GB or less, without `iogpu.wired_limit_mb`, in an ad-hoc build (no team), or with the helper missing. The field is checked again on Save, which comes back on Tweaks if it doesn't check out.
      - **Confirming:** `auth.m`, `LAPolicyDeviceOwnerAuthentication`, waited for off the main thread; Quit cancels one in progress (`CloseDialogs`).
      - **`llsl status`:** a `gpu memory:` line, and `gpuMemory` in the JSON (`control.GPUMemory`: total, limit, default, stored, the helper's status, whether it's running, a pending limit, whether the app set it, and why it can't be changed here). **Collect Diagnostics:** the limit, the stored limit, the helper's status, whether it answers (`info`), and the helper's last 200 log lines.
      - **Also:** the Makefile (`TEAM`, the helper, its plist), `check-build.sh` checking every helper, the README (a GPU memory section; the JSON; Files; Homebrew; Diagnostics; Security), the CHANGELOG, CLAUDE.md (Components §1, the bundle layout, signing, the cask, and the non-goal reworded), and the cask (`zap delete:`, a caveat; committed in the tap's clone, to be pushed with 0.3.3).
    - **Found in hands-on testing** (2026-11-05, macOS 27), each handled in `wired.go`:
      - **The helper answering is the truth, not `SMAppService.status`.** In the running app the status didn't follow an approval given in System Settings (it stayed "requires approval" while launchd ran the helper); it said "enabled" while launchd wasn't running it; and "not registered" just after a refused register. `helperState` asks the helper (`info`, over XPC; one local round trip, which fails at once when launchd has no such job) whenever the status says enabled or requires approval.
      - **Switching the helper off in System Settings quits the app:** loginwindow force-quits an app whose background item is turned off, and llama-swap gets a SIGTERM with it. The app's `onExit` ran (its socket and pidfile were removed), and llama-swap stopped its models.
      - **Switched back on, macOS often doesn't start it** (four times in six): Background Task Management keeps a copy of the app's record in the daemons' store, which the switch-off disallows and the switch-on doesn't update, so launchd refuses ("Job is not allowed to bootstrap"), and plain registers are refused too (six in a row). Unregistering, then registering two or three times, puts the copies back in step a second or so after a register, and the register after that starts the helper. Every row of System Settings' list of background items flickers meanwhile, so the app does it only on a Save (`registerHelper` with repair), never by itself; saving again while waiting retries it without a second confirmation, and the waiting text says so. The README tells users to untick the box rather than switch it off.
      - **macOS remembers the permission:** unregistered, the app stays listed under Allow in the Background, switched on, and registering again starts the helper without asking. So the first-ever approval, with macOS's notification and an administrator's password, was seen only in the spike.
      - **Unregistering from the app doesn't quit it,** unlike the switch.
    - **Tested:**
      - unit tests: the bounds (`wired.Check`: the floor, the reserve, a 32 GB Mac, the M5 Ultra's 224 of 256), the suggested reserve table, the two requirement strings, `wiredPlan` (each state against on, off, the same, another, waiting, not running), `describe`'s lines, reading the field (`wiredFrom`: units, out of bounds, not a number, a greyed box), the form's starting values, and `llsl`'s line;
      - a new dialog test program for the Tweaks tab (22 checks): the box, the field greyed and enabled, each warning as typed, the reply's booleans, a 32 GB Mac greyed with its reason, and the pages' sizes (Tweaks 437 × 296, so the window keeps its size), rendered to PNGs;
      - `make test vet`, and `go vet` and `gofmt` on every package.
    - **Verified hands-on** by the maintainer (2026-11-05), with the dev build, confirming with an Apple Watch on a Mac without Touch ID:
      - a decline changed nothing, with the alert, and the log said so; confirmed, 84 GB was set (86016 MB) and stored, the helper answering as root, and changed to 80 at once; Metal then reported the new limit;
      - turning it off: declined once (still 84 GB), then confirmed: 0, the stored limit removed, launchd's job and the helper's process gone, the app still running;
      - the helper switched off in System Settings (the app quit) and on again: the stale status, the stuck copy, and each repair above, until a Save after switching it on set the limit; then turning it on again, and a fresh set with one register;
      - the whole wait, at last: switched off, saved (System Settings opening within a few seconds, with no repair first), and switched on; macOS started the helper itself this time, which applied its stored 84 GB, and 2 seconds later the app saw it answer, set 84 GB, and posted **"The GPU's memory limit is set"**. Then unticked and confirmed: 0, and the helper removed.
      
      Not tried hands-on then: the first-ever approval since the spike (macOS remembers it), done with 0.3.4 (below); the 5-minute timeout; a Mac without FileVault starting the helper before login; and a reboot with the feature's own build (the spike's helper applied its limit at boot).

    - **Found after release, fixed in 0.3.4** (2026-11-06): on a fresh install of 0.3.3, Settings said "The app's helper is missing from it" and greyed the box out. macOS reports a LaunchDaemon that has never been registered as *not found* (`SMAppServiceStatusNotFound`: "record not found", Background Task Management having no record of it yet), not as not registered, and the app read that as missing. The dev helper had had a record since the spike, so no test on the development Mac reached the state. Now "not found" with the plist in the bundle counts as not registered (`neverRegistered`). Verified with the notarized 0.3.4 in `/Applications`, where the release helper had never been registered: the first-ever approval (macOS's "Background Items Added", allowed with an administrator's password), 84 GB set 18 seconds after the Save, then turned off. Then on the maintainer's 256 GB Mac, its main machine for models (installed through Homebrew, its own LaunchDaemon for the limit removed first): 232 GB, the suggestion, set and applied again after a reboot, with nobody opening the app. FileVault is on there too, so a Mac without it, where the helper would start before anyone logs in, is still untested.
52. **Taller tables in Settings** (the maintainer, 2026-10-26; **built and verified hands-on 2026-10-26**; **done**: `tableHeight` in `prefs.m`, 126 points, for all five, and `secretTable` lost its height parameter. Measured in the test program: every table 4.00 rows, the window 664 × 839; six runs clean. The maintainer: "no more half rows"). Environment, the secret variables and the peers are "a touch claustrophobic": every table should show 4 full rows, header not counted.
    - **Measured** in the dialog test program: rows are 24 points, the header 28, and the border 2, so 4 rows is a 126-point table. Today: Environment 90 (2.5 rows), API keys 110 (3.3), secret variables 90 (2.5), peers 80 (2.1), and the Peers tab's models 150 (5).
    - **The change:** all five at 126 (`secretTable`'s height, and `peersTab`'s two). The models list gives up a row to make room for the peers'.
    - **The window:** General grows to 557 points, Secrets to 504, and Peers to 561, the tallest, so the window grows 22 points, from 817 to about 839: still shorter than 0.3.0's 851 (item 48 freed 34).

## Items 53 to 57

For the release after 0.3.1. Item 53 waited for llama-swap, whose v281 did it (2026-12-11).

53. **Browser login through a form** (the maintainer, 2026-10-28; **done by llama-swap v281**, 2026-12-11, which signs browsers in with a form of its own and has nothing to set, so the app's part is the README). With API keys, llama-swap asked a browser for one with the Basic auth dialog. The maintainer proposed a form in its place (llama-swap's issue #1103: the `form-auth` branch, then `auth-handlers`), with session options for the app to set on the Security tab; v281 shipped a form of llama-swap's own design, without them.
    - **What v281 does** (read in its source, 2026-12-11: `internal/server/ui_auth.go` and `auth.go`):
      - With keys required, the UI shows a sign-in form, always: there's no setting for it. The key goes in a same-origin `POST` to `/api/ui/session` as a Bearer token (rate-limited), and comes back as a cookie holding the key itself, encrypted (AES-GCM) with a key llama-swap makes at random once per process: `HttpOnly`, `SameSite=Strict`, and `Secure` over HTTPS.
      - Each request checks the key in the cookie against the current keys, so removing a key signs its browsers out, and so does restarting llama-swap; a config reload doesn't. Signing in needs the `operator` grant, which every `apiKeys` key has (item 96).
      - There's no session lifetime, no secret to set, and no sign-out.
    - **The app's own requests are unaffected:** it sends its key as Bearer, with none of a browser's headers, and the keyless probe (item 27) still gets a 401: the real-llama-swap tests pass against v281, `TestRealLlamaSwapWithAPIKey` included (2026-12-11).
    - **The security review's question** (how item 38's `allowCredentials` combines with session cookies): it doesn't. llama-swap honours the cookie only on requests from its own origin (`sameOriginUIRequest`), and since v277 it refuses a browser's Basic login on requests another site starts. A page listed under Web pages has to send a key of its own.
    - **In the app:** the README's API keys section describes the form (and the Basic dialog, for a llama-swap older than v281), and its Web pages section says what "Let them send cookies and Authorization headers" is still for.
    - **Kept for later** (decided by the maintainer, 2026-10-28, for the session options of their proposal). The maintainer's own llama-swap patch adds a session lifetime, a secret to set and a sign-out button (2026-12-11, to be submitted after issue #1448). If llama-swap takes options like those, a new item offers them on the Security tab, written to `security.yaml` in the managed folder, so:
      - **The lifetimes** as sliders moving between fixed stops (5, 15 and 30 minutes, 1, 2, 6 and 12 hours, 1, 2, 3, 7, 14 and 30 days, and on up), the value written beside each, with a checkbox for llama-swap's 0 that greys the slider out. Where llama-swap requires one lifetime to be at least the other, moving one pushes the other along, so the dialog can't be set to something llama-swap refuses.
      - **The secret** in the keychain, shown and copied like an API key (dots, Show, item 54's Copy, Generate with `SecRandomCopyBytes`), so the same one can go on several llama-swaps, and passed in an environment variable the app reserves. It matters more under the app than by hand, since every restart the app offers would otherwise sign browsers out.
      - **Each written only when it differs from llama-swap's default,** since single values clash with the user's own config (item 34); Collect Diagnostics redacts a literal secret; the section greyed out, with a hint, for a llama-swap without it; tested by a `TestManagedAuthReal` against the release.

54. **A Copy button for API keys and secret variables** (the maintainer, 2026-10-28; **built and verified hands-on 2026-11-01**; **done**). In the row with + and − (and Generate and Show) under the API keys and the secret variables: select a row, click Copy, and its value is on the clipboard. Today it takes Show, selecting the revealed text, and ⌘C.
    - **Built:** `internal/macos/clipboard.m` (`lsl_copy_secret`, `lsl_clear_copied`, and `lsl_use_pasteboard` for test programs); Copy in `LSLSecretTable` beside Show, enabled for a selected row with a value, finishing an edit in progress first; the Tweaks tab's menu; `prefs.ClipboardClearSeconds` (`clipboardClearSeconds`, written only when it isn't the default 90, so 0.3.1 can still read a file saved with the default); `macos.ClearCopiedSecret` in Quit (before `systray.Quit`, while the run loop runs, and not on the path where a dialog won't close) and in `onExit`.
    - **Tested:**
      - unit tests: the values allowed, the default not written, the form's round trip;
      - a test program driving the real dialog, three runs (and three more after the changes below), with nothing in AppKit's log. It checks the button's enabling, that an unsaved edit is what's copied, the markers, and the current-host-only option (recorded by intercepting the call, since it leaves no trace on the pasteboard). It also checks the clear after the unsaved 10-second choice, a newer copy left alone, the Quit clear both ways, a timer firing after the dialog has closed, and the Save reply.
    - **Why** (the maintainer): their password manager handles Basic auth poorly, so they copy a key from the launcher every time they open llama-swap's web UI. Item 53's login page, once llama-swap has it, lets a password manager fill the key itself; this covers the time until then, and every other use of a key or secret.
    - **This reverses item 14's "no Copy button"**, which kept the app from ever writing the clipboard (the maintainer limits clipboard access where they can). Show and ⌘C put the value there anyway, with no protection at all, so a Copy button that adds the protections password managers use leaves a secret less exposed than today's way, not more:
      - **Not synced:** `prepareForNewContentsWithOptions:NSPasteboardContentsCurrentHostOnly`, so Universal Clipboard doesn't send it to the user's other Apple devices.
      - **Kept out of clipboard histories:** the `org.nspasteboard.ConcealedType` and `org.nspasteboard.TransientType` markers (nspasteboard.org's conventions), which clipboard managers such as Raycast, Alfred and Paste honour by not recording the item.
      - **Cleared after a while:** when the time is up, the app empties the clipboard, but only if nothing has been copied since. `NSPasteboard`'s `changeCount` goes up with every write by anyone, and can be read without reading the contents: the app keeps the count from its own write, and clears only if it's unchanged. So it never reads what else is on the clipboard, and anything copied since is left alone. Quitting the app clears it too, on the same condition. Clearing bumps the count itself, so a clipboard manager may record an empty entry, never the secret.
      - **How long** (the maintainer, 2026-10-28): a setting on the Tweaks tab (item 51; whichever of the two is built first creates the tab). A menu of fixed choices, in keeping with item 53's sliders: 10, 30, 60 and 90 seconds, 2 and 5 minutes. The default is 90 seconds (decided by the maintainer, 2026-10-28: time to click through an interface before pasting; the exposure is no more than the secrets already have in llama-swap's environment, item 14). No "Never" (decided by the maintainer, 2026-10-28): it would turn the protection off, and Copy is one click again when the key is needed later. **Reversed by the maintainer, 2026-11-01**, after the hands-on check: "Not my personal use case, but likely something that others will want." **Never** comes last in the menu, and is `0` in `prefs.json`. A copy made with it isn't cleared, not even at Quit, and keeps the other protections.
    - **The button:** "Copy", acting on the selected row like Show, greyed out with no row selected or an empty value. It copies the value as it stands in the table, unsaved edits included, as Fetch Models uses them (item 36). Nothing is logged.
    - **Also** for a session secret, if llama-swap takes one (item 53, "Kept for later"). Not for Environment, whose values are on screen already.
    - **Testing:** the test program mustn't touch the real clipboard (the maintainer's rule). The copy goes through a pasteboard the shim is given, so the test program passes `[NSPasteboard pasteboardWithUniqueName]` and checks it: the value, the two markers, the current-host-only option, and the clear after a shortened delay, with a newer copy left alone. The maintainer checks the real one by hand.
    - **Verified hands-on by the maintainer** (2026-11-01):
      - Copy in its place, greyed out until a row is selected;
      - a copied key pasted, with no macOS prompt about clipboard access;
      - cleared after the time, and at Quit;
      - something copied since left alone;
      - the Tweaks setting saved and removed with no restart offer;
      - not sent through Universal Clipboard.
    - **Changes asked for then, both built 2026-11-01:**
      - the Never choice above;
      - **−**, **Generate** and **Show** greyed out without a selected row, as Copy is. They're the shared table code's (`updateButtons`), so Environment's **−** follows.

      The prefs field became a pointer (`*int`): unset is the default and isn't written, and `0` is Never. The test program checks both: the seven choices, Never surviving Quit, and the buttons in all three tables.
    - **After it's built,** the "Checked and found sound" line on secrets ("never writes the clipboard") changes to what the app writes and how, and the README's API keys section mentions the button and the 90 seconds.

55. **Name the app in every request it makes to llama-swap** (the maintainer, 2026-10-29, noticed in llama-swap's log; **built and verified hands-on 2026-11-01**; **done**). Only the `/health` checks and `llsl status`'s peer checks carry a User-Agent (`health.CheckUserAgent`, `llama-swap-launcher-healthcheck`), which exists only so their lines can be dropped from the app's copy of the log (item 25). Everything else goes out as Go's default, `Go-http-client/1.1`: the event stream, the `/api/metrics/activity` lookups (item 8), the model log streams (the GPU-fault watch), unloads, `-load`, and the keyless `/api/version` probe (item 27). The `/running` poll of item 5's outdated-build check is the one that shows: once a minute while Mark models whose server program was updated is ticked, a `Go-http-client` line in the log.
    - **Every request names the app and its version:** `llama-swap-launcher/0.3.1`, set once in `health.NewClient`'s transport (a `RoundTripper` that adds the header when a request has none), so nothing can be missed. The `health` package gets the version from `main.version` (set by the Makefile; "dev" in a plain `go build`).
    - **The checks carry it too:** `llama-swap-launcher-healthcheck/0.3.1` (the maintainer: "tagging the version of the launcher in the poll is a nice touch"). `IsCheckLine` matches the tag with or without a version, so lines logged by an older app are still recognised.
    - **The `/running` poll counts as a check:** it gets the check tag, and `checkRequest` also matches `GET /running`, so the once-a-minute poll stays out of the app's copy of the log like `/health`. Item 25's rule stands: the tag and the request must match together, so a client spoofing the tag could hide only its own reads of `/running`, which change nothing.
    - **Fetch Models' requests to a peer** (another llama-swap, or a service such as OpenRouter) are the app's too, so they carry `llama-swap-launcher/<version>` as well; the peer's log then shows what's asking (the maintainer, 2026-10-29: fine to name the app to outside services). They go through their own client (`noRedirects`, item 39), so it needs the same transport.
    - **Tests:** every request through the shared client carries the tag unless it set one; `IsCheckLine` with and without the version, and with `GET /running`; a `POST` or another path with the check tag still kept. The real-llama-swap test reads the access lines back to check what llama-swap logs. The README's health-check notes, if any, and Components §3's line on the User-Agent change with it.
    - **Built:**
      - `health.AppVersion`, set first thing in `main`;
      - `NewClient`'s transport wrapped in `named`, which adds the app's User-Agent to a request without one, on a clone, so the caller's request is left as it was;
      - `health.MarkCheck` for `/health`, `/running` and the peer checks;
      - `IsCheckLine`'s tag matched with or without a version (`checkAgent`), and `checkRequest` taking `GET /running`.
      
      Fetch Models' `noRedirects` shares `direct`'s transport, so it carries the name too.
    - **Tested:**
      - unit tests: the client's User-Agents, the caller's request untouched, `IsCheckLine` with 16 lines, and Fetch Models' User-Agent;
      - `TestRealLlamaSwapLogsTheApp` against v269, with `logToStdout: "proxy,http"`. llama-swap's access lines show the check tag on `/health` and `/running`, recognised as checks, and the app's tag on `/api/version`, kept. Nothing shows as `Go-http-client`.
    - **Verified hands-on by the maintainer** (2026-11-01): every poll and request named in llama-swap's log (the checks with the check tag and version, the rest with the app's), and Fetch Models showing as `llama-swap-launcher/0.3.1` in the peer's log.

56. **The About panel: the credits' size, and llama-swap's whole version and build date** (the maintainer, 2026-10-31; **built and verified hands-on 2026-11-01**; **done**).
    - **What's wanted, top to bottom** (below the icon and name):
      - **Version,** as AppKit draws it.
      - **The app's Built line** directly under it.
      - **llama-swap's version:** `Running: llama-swap v269` for a release, or the whole version for a build from source: `v269-2-g581d29`. The point (the maintainer, 2026-10-31) is that only a release reads as a bare `vNNN`.
      - **llama-swap's build date,** where Built is today: `llama-swap built 2026-11-01`. Its wording was confirmed by the maintainer from a mock-up (2026-10-31): a second plain "Built" would be ambiguous.
      - **A blank line,** then MIT License and the link, so the license doesn't read as llama-swap's.
      
      The two llama-swap lines show only while it runs, as today.
    - **The credits in 10 pt** (decided by the maintainer, 2026-10-31), with their colour unchanged.
      - **Why:** a test program that opens the standard panel and lists its views showed what AppKit uses. The name is bold 14 pt, and the version and the copyright line are regular 10 pt, in the primary text colour. The credits were 11 pt (`smallSystemFontSize`, item 21), larger than the version above them, which is what made the version look small.
      - **The result:** at 10 pt the whole panel is in AppKit's size. The version differs from the credits only in colour, theirs being secondary.
      - **Considered first, and dropped:** a 12 pt version, made by setting AppKit's label's font after the panel opens. It worked, but it relies on the panel's undocumented layout. This way needs only the panel's public options.
      - **The gap:** between the version and Built it's the panel's 8 points, a little more than between the credits' lines.
    - **llama-swap's version:**
      - **The problem:** `versionPattern` stops at `v269`, dropping a build's `-2-g581d29`.
      - **The fix:** widen it to git's describe form, `-<count>-g<hash>` with an optional `-dirty`.
      - **No bracketed commit in the panel** (the maintainer, 2026-10-31): the describe form names the commit already, and a release's is its tag. The panel shows the version's first word, as `llsl status`'s line already does.
      - **Elsewhere:** `llsl status -json` and diagnostics keep llama-swap's whole text, commit included. `VersionNumber` still reads 269.
      - **The width:** at 10 pt, a long one such as `Running: llama-swap v269-12-g581d29c-dirty` fits the panel's 268 points. With the bracket it would be 277 and wrap.
    - **llama-swap's build date:** `-version` already prints it (`built at 2026-11-01T03:36:54Z`, in v260's wording and v262's).
      - `BinaryVersion` returns it from the same run, and the status carries it beside the version, from the llama-swap that was started.
      - It's shown as the date in UTC, like the app's own Built line. Both read a day ahead for a build in the evening in the Americas.
      - The line is left out when the output has no date.
    - **Tests:**
      - the parser with git's describe forms and the date;
      - the test program, for the credits' size and order.
    - **Built:**
      - `BinaryVersion` returns the build time too;
      - `Spec.Built` and `Status.Built`;
      - `aboutCredits` in `app.go`, a pure function, so it's unit-tested;
      - 10 pt in `about.m`;
      - llama-swap's build time in the diagnostics summary, beside its version.
    - **Tested:**
      - the parser with v260's and v262's wording, the describe forms with and without `-dirty`, a time zone and fractions;
      - both real binaries: Homebrew's v269 reads as `v269 (9fbc47c)`, and the maintainer's build from source as `v269-2-g581d29 (581d29c)`, each with its build time;
      - `aboutCredits` in six cases: a release, a build from source built in another time zone, no build time, stopped, no version, and a plain `go build`;
      - a test program opening the real panel: the version and every credit 10 pt, the lines in order, and `v269-12-g581d29c-dirty` on one line, with no scroll bar.
    - **Verified hands-on by the maintainer** (2026-11-01): the fonts, positions and sizes, and a build from source showing as `v269-2-g581d29`.

57. **Pause and resume inference, from the menu** (the maintainer, 2026-11-01; **built and verified hands-on 2026-11-01**; **done**). llama-swap v268 added both: pausing unloads every local model and turns requests for them away until resumed, freeing the Mac's memory and GPU while llama-swap keeps running (for a game, say). Today a paused llama-swap looks "ready" in the menu.
    - **What llama-swap does** (read in v269's `internal/server/pause.go` and `apigroup.go`; tested against v269 on a spare port, 2026-11-01):
      - `POST /api/models/pause` and `/resume`, both behind the API key, each answering `{"paused": …}`. Pause returns once every local model has stopped. Requests in progress stop with their model.
      - **While paused:** a request for a local model gets `503` with "all inference is paused". That includes `/upstream/<model>/…`, so the app's `-load` gets it too. `/health` still answers `200`, and `/running` is empty. Peer models aren't affected.
      - **The event stream** sends `pauseChanged` (`{"paused": true}`) with the snapshot on connect and with every change, so the monitor follows it as it follows model states. Before v268 there's no such event.
      - **A reload** (`-watch-config`) keeps the pause. **A restart** starts unpaused: llama-swap keeps it only in memory.
      - The log says "inference paused" and "inference resumed".
    - **The menu:** one item whose title says what a click does (the maintainer, 2026-11-01): **Pause All** while llama-swap serves, **Resume All** while it's paused. "All", as llama-swap's own "all inference is paused" says, and as Unload All Models does; a tooltip says peer models still work.
      - It sits with Start, Stop and Restart, since it's an action on llama-swap as a whole.
      - It's enabled while llama-swap is running and answers, and shown only for a llama-swap that sent `pauseChanged` (v268 or later).
      - Like Stop and the menu's unloads, it doesn't refuse while requests are in flight (item 2).
    - **Start and Stop become one item too** (the maintainer, 2026-11-01, for consistency): **Start** while llama-swap is stopped or failed, **Stop** while it's running or waiting to restart after a crash. It's greyed out with its current title while llama-swap is stopping, or while another action is under way, as both are today. systray's `SetTitle` and `SetTooltip` do it, while the menu is open too. Restart stays its own item. The README's menu section and Components §1's menu line change with it. So the group reads:
      ```
      Stop
      Restart
      Pause All
      ```
    - **While paused:** the status line says "llama-swap: paused (pid …)". The explanation under it says local models are unloaded and refused until resumed, and peers still work. **The menu bar** (decided by the maintainer, 2026-11-01): **L** and **S** dimmed (`secondaryLabelColor`, as when stopped), the arrow in the letters' usual colour. No other state looks like that: llama-swap is running, but not taking requests. `lookFor` (`icon.go`) gets the case.
    - **Restarts** (the maintainer, 2026-11-01: "Good idea", with a checkbox for it on the Tweaks tab):
      - **Keep inference paused when llama-swap restarts**, on by default: the app remembers the pause until Resume, or until the app quits. It pauses llama-swap again as soon as it answers after any start the app makes: Restart, a restart from Settings, crash recovery, Stop then Start. Otherwise a crash or a Settings restart during a game would quietly load models again.
      - Unticked, a restart resumes, as llama-swap itself does.
      - A request arriving in the moment before the app re-pauses could start a model.
      - Quitting forgets the pause, as llama-swap does, so a launch at login starts unpaused.
      - In `prefs.json` it's `keepPausedOnRestart`, written only when it's off, the exception to the default, so 0.3.1 can still read a file saved with the default.
    - **`llsl`:**
      - `llsl pause` and `llsl resume`, with `-json`. `pause` refuses while requests are in flight (exit 7, `busy`) unless given `-force`, like `stop` and `unload`.
      - `status` shows `paused` in its text and as `"paused": true` in its JSON.
      - **A new exit code, 8 (`paused`)** (the maintainer, 2026-11-01: a distinct, unused one, "that way script callers can directly identify when things are paused"). `status` exits 8 while paused, not 0, since llama-swap won't serve local models. So do `start -load` and `restart -load`, which fail at once while paused, saying to resume first, rather than waiting out the timeout.
      - The README covers all of it.
    - **Tests:** the monitor following `pauseChanged` (a fake stream); a real-llama-swap test pausing, checking the 503 and the event, reloading, resuming, and re-pausing after a restart; the menu and status text; `llsl` against a fake app.
    - **Built:**
      - **The monitor:** `health.Snapshot` gains `CanPause` and `Paused`, from `pauseChanged`, and `Monitor.Pause` and `Resume`. `health.PauseVersion` is 268.
      - **Following the pause:** `followPause` (`models.go`), from each monitor's `watchHealth`, keeps `app.pauseWanted` in step with what llama-swap says, so a pause made in llama-swap's web UI is adopted too. The first word from a new pid is the exception: `pauseAgain` (wanted, not paused, a new llama-swap, the preference on) pauses it again.
      - **Refusing a load:** `-load` is refused while `inferencePaused` (paused, or about to be paused again), so it can't slip in before the re-pause.
      - **The menu:** `startStop` and `pauseItem`, each retitled in `render`.
      - **The paused look:** a case in `lookFor` after the busy case, so a pause shows grey while its models stop. The fallback text title gets "‖".
      - **The status:** `describe` says `paused`, and the menu's explanation shows when no warning does.
      - **The control socket:** `pause` and `resume`. Pause refuses while local requests are in flight, like `unload -all`, and waits up to 2 seconds for the event, so the reply's status shows it. `control.CodePaused`, `Status.Paused`, and `llsl`'s `exitPaused` (8).
      - **The setting:** `prefs.KeepPausedOnRestart` (`*bool`, unset meaning on), and a checkbox on the Tweaks tab.
    - **Tested:**
      - unit tests: the monitor against a fake stream (no `CanPause` before the event, then `Paused`, and the two requests), the look (paused, pausing, and paused but not responding), `describe`, `pauseAgain`'s five cases, the setting's round trip, and `llsl`'s exit codes;
      - `TestRealLlamaSwapPause` against v269: the event on connect, a model stopping and a 503 while paused, the pause outlasting a reload (with the monitor reconnecting), and a 200 after resuming;
      - the dialog test program, for the Tweaks checkbox and its reply, two runs with nothing in AppKit's log.
    - **Verified hands-on by the maintainer** (2026-11-01):
      - Stop, Restart and Pause All enabled while running, and only Start while stopped;
      - Pause All unloading the models, with the menu-bar look, the explanation, and Resume All;
      - 503 with llama-swap's message while paused;
      - Resume All loading models again;
      - a resume from llama-swap's web UI followed;
      - the pause kept across restarts, and not with the Tweaks checkbox off;
      - `llsl status` saying paused and exiting 8, and `-load` exiting 8;
      - `llsl resume`, and `llsl pause` exiting 7 with a request in flight, and going ahead with `-force`.

**Found while taking 0.3.2's screenshots** (2026-11-01): the Peers tab's note beside Key was cut off at the dialog's edge ("sent to this pee"), since item 48 narrowed the dialog in 0.3.1. A long item widens the Key menu, and both it and the note resisted squeezing equally, so AppKit cut either one: here, a secret variable named `LLAMA_SWAP_SESSION_SECRET`. The note is now the warning alone ("sent to this peer with every request"), with the explanation in a tooltip on Key (item 48's rule), and the menu gives way first, shortening its title with "…" (`NSLayoutPriorityDefaultLow`). The dialog test program checks the note is whole and inside the tab with each of two peers selected, one with a 50-character key name and one whose variable is gone.

## Items 58 to 65

For 0.3.3, with milestone 7 (see the [roadmap](roadmap.md)).

58. **Table text centred in its row** (the maintainer, 2026-11-01, from 0.3.2's screenshots; **built and verified hands-on 2026-11-03**; **done**). In Environment, the secret variables, the peers and the models list, a cell's text sat at the top of its row, against the header and the next row's stripe. In the API keys, the key's value did too, but its name didn't.
    - **Why** (measured in the dialog test program): every text cell was a bare `NSTextField`, which the table stretched to the row's 24 points and which draws its text at the top: 4 points above the row's middle, 5.5 for the values' smaller fixed-width font. The API keys' name was the exception: its `LLSL_` prefix and the name were in an `NSStackView`, which centred them.
    - **Built:** `tableCell` in `prefs.m` puts every text cell's field in an `NSTableCellView`, as its `textField`, centred by a constraint; the field's frame still runs edge to edge, as the bare field's did, so the text stays in line with the column's heading. With a prefix, the prefix comes first, then the field. The cell view passes a selected row's look on to the text, and `rowForView:` finds a row from any view inside it, so the fields' actions are unchanged. `fieldOf` finds the field again for the peers' greying and enabling, which change cells in place (Components §1).
    - **Found on the way:** `editColumn:row:` makes the cell view itself the first responder. A container declines, and AppKit moved on to the next view in the dialog's Tab order: on General, an empty field outside the table; elsewhere, none. The prefix's stack declined the same way, which is why **+** under the API keys never started editing the new key's name, as it does under the other tables. **+** now makes the field the first responder (`editCell`), as a click on it does.
    - **And:** a long API key name made the whole dialog wider (93 points, with a 60-character name), through **The app uses:**, a menu as wide as its longest item. It now gives way, shortening its title with "…", as the Peers tab's Key menu has since 0.3.2.
    - **Tested** with the dialog test program, six runs, with nothing in AppKit's log:
      - every text cell's text within half a point of its row's middle, in all five tables, with a peer added and with a key shown (0.3.2's dialog, run the same way: 4 to 5.5 points above it, except the keys' names);
      - every cell's fields spanning its column edge to edge, as before; the `LLSL_` prefix moved 2 points right, in line with the other tables' text;
      - edits reaching the rows and the reply, in Environment, both Secrets tables and the peers; **+** editing the new row's name under the API keys and the peers; Show; a peer greyed and ungreyed in place;
      - a click on a selected row's URL, posted through the run loop, starts editing it; one in the 4 points above the text now selects the row instead, as in Finder's lists;
      - with a 300-character model ID, a 60-character key name and a long URL, the dialog stays 663 points wide;
      - every table drawn to a PNG at 2× (the app's own views, drawn in the test program), before and after, and looked over.
    - **Unchanged:** Tab from a name ends editing and selects the table, rather than moving to the value, as in 0.3.2 (item 61).
    - **Verified hands-on** by the maintainer: the text centred in all five tables and in line with the headings, **+** editing the new row's name under every table, a click on a selected row's text editing it and one in the margin selecting the row, and a peer greyed and ungreyed. In a selected row of a focused table the text turns white on the blue, but `LLSL_` stays grey, a little brighter: "It doesn't look bad", and it stays.

59. **Keep a pause across the app's own restarts, as a choice** (the maintainer, 2026-11-01: "I see both sides of the pause as legitimate"; **built and verified hands-on 2026-11-03**; **done**). Item 57 keeps a pause across restarts of llama-swap that the app makes, but only in memory, so quitting the app forgot it: an upgrade through `brew` (milestone 7), a Quit and reopen, a reboot with Launch at Login.
    - **Decided by the maintainer** (2026-11-01):
      - **A second Tweaks checkbox, off by default,** so a fresh start is unpaused, as before, unless the user chooses otherwise.
      - **It depends on item 57's checkbox,** greyed out unless **Keep inference paused when llama-swap restarts** is ticked: "two sides of the same coin". An app restart restarts llama-swap too.
      - **A pause made in llama-swap's web UI counts the same** as one made in the app or with `llsl`. Item 57 already adopts such a pause, so the file follows it too.
      - **A pause never expires.** The only times inference is resumed without being asked are a restart of llama-swap, or of the app, whose checkbox isn't ticked. A long pause is the user's choice, and a useful one: a llama-swap that stays paused still serves its peers' models and its web UI, without its local models using the Mac's memory.
    - **Built:**
      - **The setting:** **Keep inference paused when Llama Swap Launcher restarts**, on the Tweaks tab under the first box, indented to its title (`underTitle`), greyed while the first is off and keeping its tick. In `prefs.json` it's `keepPausedOnAppRestart`, written only when on, so 0.3.2 can still read a file saved with the default; `Prefs.KeepsPauseOnAppRestart` counts it only with `keepPausedOnRestart`.
      - **The file:** `paused` beside `prefs.json` (`Paths.PauseFile`), holding the time the pause began; only its being there counts. It's state, not a preference, so it isn't in `prefs.json`, which the dialog and hand edits own. `recordPause` keeps it in step whenever `pauseWanted` changes (Pause All, Resume All, `llsl`, a pause or resume seen from llama-swap's web UI) and whenever the preferences do, in Settings or by hand: there while a pause is wanted and both boxes are ticked, gone otherwise.
      - **At launch,** `restorePause` reads it, after the preferences and before llama-swap starts, and sets `pauseWanted`, so item 57's `followPause` pauses the first llama-swap again. It logs "inference was paused when the app last quit; llama-swap is paused again when it starts". Until then nothing writes or removes the file, so loading the preferences can't tidy it away first. Without autostart, the pause waits for the first Start.
      - **A llama-swap too old to pause:** `inferencePaused`, which refuses `-load` while paused, no longer counts a wanted pause once llama-swap's version shows it can't pause. A kept pause would otherwise refuse `-load` for good there, since Resume All is hidden for it.
      - **Also:** Collect Diagnostics shows "Pause kept: since …" while the file is there, and the README's Pause All and `llsl pause` paragraphs, the Tweaks summary and the settings table say it. `llsl status -json` doesn't say a pause was carried over: once llama-swap is paused again, `status` says `paused`, as for any pause.
    - **Tested:**
      - unit tests (`pause_test.go`): recorded and restored across simulated launches, the pause's time kept through a launch, a resume forgetting it, unticking either box (in Settings or by hand) forgetting it, ticking again while paused recording it, and nothing removed before the launch has read the file; the preference written only when on, and in effect only with the first box; the dialog's form round-tripping it, kept ticked while greyed;
      - the dialog test program, six runs, 67 checks, nothing in AppKit's log: the box unticked by default with its tooltip, greyed and enabled with the first, keeping its tick, its left edge at the first box's title (38 points), the window still 663 × 839, and both in Save's reply as JSON booleans.
    - **Verified hands-on** by the maintainer with the dev app: the box indented under the first, unticked by default and greyed with the first unticked; a pause kept through quitting and reopening the app, with the log's line; Resume All forgetting it; a pause from llama-swap's web UI kept the same way; and unticking the box while paused forgetting it.

60. **macOS notifications for problems, at a high priority** (the maintainer, 2026-11-02; **built and verified hands-on 2026-11-05**; **done**). Today a problem shows as text in the menu and a red arrow, and two of them also open an alert: llama-swap stopping with a problem, and a model's GPU backend failing. Neither reaches anyone who isn't looking at the Mac's screen. The app should post macOS notifications for anything that needs a person.
    - **They stay on the Mac** (checked 2026-11-02). The maintainer hoped they'd reach every device on the iCloud account, but macOS doesn't forward a Mac app's notifications anywhere. Apple's forwarding only goes from iPhone to Mac (iPhone Mirroring). The maintainer: notifications on the Mac alone are still worth having, and fit the app's other macOS touches. Reaching a phone takes something else: see "Later" below.
    - **How:** `UNUserNotificationCenter`, in a small shim (`notify.m`).
      - **Permission:** macOS asks once (`requestAuthorizationWithOptions:`, for alerts and sounds); asked at launch (below). After that, what gets through (banners or alerts, sounds, time-sensitive) is the user's choice, in System Settings → Notifications, under the app's name. The dev and release apps are separate entries there.
      - **While the app is active** (it activates itself for dialogs), macOS shows no banner unless the centre's delegate answers `willPresentNotification:` with banner, list and sound. So it does.
      - **Clicks and action buttons** reach the delegate's response handler. Go waits for them in a goroutine, through a C function that blocks until the next one, so no Go function is exported to Objective-C.
      - **One per kind:** each kind of problem has its own identifier. A new one replaces the last of its kind, so a crash loop is one notification, not one per restart. When the problem clears, the app removes it from Notification Centre.
    - **High priority is the time-sensitive level** (`UNNotificationInterruptionLevelTimeSensitive`), which gets through a Focus. It needs the entitlement `com.apple.developer.usernotifications.time-sensitive`. Without it, macOS posts at the ordinary level instead.
      - **On macOS that takes a provisioning profile:** an App ID for each bundle ID (release and `.dev`) in the developer account, with the Time Sensitive Notifications capability (which the account holder turns on, with no request to Apple), and a Developer ID provisioning profile for each, embedded as `Contents/embedded.provisionprofile`. Signing then needs an entitlements file (`codesign --entitlements`), the project's first.
      - **Ad-hoc builds sign without it.** An app that claims the entitlement without a matching profile won't launch, so CI's builds and those of contributors without the certificate leave it out, and post at the ordinary level.
      - **Granted** (the spike, 2026-11-05): the maintainer made explicit App IDs for both bundle IDs with the Time Sensitive Notifications capability, and a Developer ID profile for each, valid until 2044. Both profiles grant `com.apple.developer.usernotifications.time-sensitive`, beside the App ID and team, and name the maintainer's Developer ID certificate.
      - **Profiles:** turning a capability on for an App ID invalidates that App ID's existing profiles, so adding one later means downloading them again. A profile holds no private key, but it's tied to the developer account and useless without its certificate, so they're kept out of git, in `packaging/profiles/<bundle id>.provisionprofile` (git-ignored). `packaging/entitlements.sh` writes the entitlements from the profile (App ID, team, time-sensitive; not the team's `keychain-access-groups`, which the app doesn't use) after checking it's for this bundle ID, names the signing certificate and hasn't expired; `bundle` in the Makefile embeds it as `Contents/embedded.provisionprofile` and signs with them. Without a profile (ad-hoc builds, CI) it signs as before and says notifications won't be time-sensitive.
      - **Not critical alerts,** the level above: Apple grants those to health and safety apps.
    - **What notifies** (decided by the maintainer, 2026-11-05: "That list is fine"):
      - **Time-sensitive:**
        - llama-swap stopped with a problem: the crash-loop cap, a quarantined binary, or one that couldn't start.
        - llama-swap not responding.
        - A model's GPU backend failed, with automatic unloading off.
      - **Ordinary:**
        - llama-swap restarted after an unexpected exit.
        - A faulted model was unloaded automatically.
        - llama-swap refused the app, over its API key.
      - **Nothing** for what the user just did in the menu or Settings, for `llsl` requests (whose caller gets the answer), or for a pause.
    - **Actions:**
      - The GPU fault's notification offers **Unload**, as its alert does (`UNNotificationCategory`).
      - Clicking a failure's notification shows the alert with llama-swap's last lines.
    - **A Tweaks checkbox, on by default** (the maintainer, 2026-11-02), worded something like **Native notifications**, so turning them off doesn't mean blocking the app in System Settings.
      - **In `prefs.json`:** `notifications`, a `*bool` like item 57's checkbox, written only when it's off. A file saved with the default then stays readable by older versions, whose `prefs.Load` rejects keys it doesn't know.
      - **Permission:** macOS asks at the first launch with the box ticked. By default, that's the first launch of the version that has notifications; otherwise, when the box is ticked again. Never at the first problem, which is the worst moment for the question.
      - **When macOS doesn't allow them** (the user said no, or turned them off in System Settings), the box stays ticked, and a hint under it says so and where to change it. It's a warning that changes with the settings, so it's a hint, not a tooltip (item 48).
      - **Unticking** stops new notifications and clears the app's notifications from Notification Centre.
    - **Decided by the maintainer** (2026-11-02):
      - **Notifications replace those two alerts while the box is ticked.** Unticked, the alerts come back as today. Clicking a failure's notification still opens its alert, with llama-swap's last lines.
      - **No Send Test Notification button,** unless notifications turn out to be troublesome and users need a way to check them.
    - **The spike** (2026-11-05), with `notify.m` and a temporary menu item in the dev build, then a release build:
      - **The app still launches** with the profile and entitlements, and its secrets in the keychain stay readable with no prompt: the signature's designated requirement (bundle ID and team) is unchanged.
      - **The permission prompt** names the app. When the first time-sensitive notification arrived, macOS also asked whether to keep allowing time-sensitive ones; the app's settings then show a **Time sensitive notifications** switch, which appears only with the entitlement.
      - **Time-sensitive works:** marked *Time Sensitive* in Notification Centre. **Through a Focus, only if the Focus allows it:** on macOS 27, a Do Not Disturb with no allowed apps silenced it too. Once the app was allowed in it (or with Intelligent Breakthrough & Silencing on), it came through with its sound. The README must say so.
      - **Clicks reach the app:** **Unload** came back as action `unload`, a click on a notification as `default`.
      - **One per kind:** posting with the same identifier replaced the earlier one.
      - **The style is the user's:** every app starts on **Temporary** (banners, which go to Notification Centre after a few seconds). `NSUserNotificationAlertStyle = alert` in Info.plist isn't honoured by `UNUserNotificationCenter` (the settings came back `banner`), so it's not used; **Persistent** (alerts, which stay until dismissed) is the user's choice in System Settings, which the README should suggest for problems.
      - **Notarization accepts it:** a release build carrying its profile and entitlements was accepted with no issues, stapled, and passed `spctl` and `check-zip.sh`.
    - **Built:**
      - **The shim** (`notify.m`, `notify.go`): the centre's delegate (banners while the app is active, clicks queued for Go), the GPU fault's category with **Unload**, asking permission, posting at the ordinary or time-sensitive level, removing one or all, waiting for the next click, and what macOS allows (`NotificationPermission`, with `Shown` and `Blocked`).
      - **The decisions** (`notices.go`): `standingNotices` maps llama-swap's state and the health snapshot to the notices it calls for; `watchNotices`, woken by every `render`, posts those that begin or change and removes those that end. Events are posted where they happen: `restartedNotice` when the supervisor goes from waiting to running, `unloadedNotice` when a faulted model is unloaded automatically. All of the app's notifications are cleared at launch (leftovers from a crash) and at quit.
      - **Replacing the alerts:** the failure alert and the GPU fault's are skipped while `notifying()`: the box ticked **and** macOS showing the app's notifications. If macOS doesn't (the user said no, or turned them off), the alerts stay, so a problem is never left unseen; not in the decision as written, but what it was for. Clicking the failure's notification opens its alert with llama-swap's last lines; the fault's **Unload** unloads the model, and a click on the fault's notification opens its Unload or Later alert (`offerUnload`).
      - **Settings:** **Native notifications** first on the Tweaks tab, with its tooltip, and the hint, shown while the box is ticked and macOS blocks them, grouped with it so a hidden hint leaves no gap. `notifications` in `prefs.json` is written only when off (`Prefs.Notifies`). macOS is asked at launch if it never has been, and when the box is ticked again; unticking clears Notification Centre.
      - **Also:** Collect Diagnostics shows the box and what macOS allows (authorization, alerts and style, time-sensitive, sound); the README has a Notifications section (what notifies, Persistent, letting time-sensitive ones through a Focus) and the build section says what the profiles are for; the CHANGELOG.
    - **Tested:**
      - unit tests: `standingNotices` for ready, paused, starting, stopped, waiting to restart, failed, not responding, refused and GPU faults, with and without automatic unloading, and which are time-sensitive, and that only faults get **Unload**; the failure's titles; the restart's text; the box through the dialog's form, written only when off;
      - the dialog test program: the box ticked with its tooltip, the hint shown while blocked and the box ticked, hidden when it's unticked and back when it's ticked again, the reply's boolean, the window still 663 × 839, nothing in AppKit's log;
      - `make test lint sec`, and an ad-hoc build, as CI's, which leaves the profile out and says so.
    - **Verified hands-on** by the maintainer (2026-11-05), with the dev app, a stand-in model that reports a GPU fault (a file in its managed config folder, removed afterwards) and signals to its llama-swap:
      - a GPU fault: a time-sensitive notification with **Unload** and no alert; **Unload** unloaded the model and the notification went; a click on the next one opened the Unload or Later alert;
      - SIGKILL: "llama-swap restarted", with "signal 9, killed"; the fault's notification went with the old llama-swap;
      - SIGSTOP: "llama-swap isn't responding" 35 seconds later (a 60-second health check); SIGCONT: ready again 18 seconds later, and the notification went;
      - five SIGKILLs: "llama-swap stopped with a problem" and no alert; a click opened the alert with llama-swap's last lines; **Start** removed the notification (macOS also removes one when it's clicked);
      - the box unticked: Notification Centre cleared, and a SIGKILL notified nothing; ticked again, it notified again.
      
      Not tried hands-on: the hint and the alerts' return with notifications turned off in System Settings (the hint is in the test program), and the prompt at the release app's first launch (seen with the dev app in the spike).
    - **Later, reaching a phone** (noted, not planned): a command, chosen by the user, that the app runs for each notification with its title and text. The user's own script sends it on, through ntfy, Pushover, Home Assistant or a message. It would run as the app's child, with the app's Local Network permission. A command keeps any third-party service out of the app itself.

61. **Tab from a name to its value, in Settings' tables** (the maintainer, 2026-11-03, while checking item 58: "a UI/UX element that is fairly baked into my brain, likely from dealing with spreadsheets"; **built and verified hands-on 2026-11-03**; **done**). Tab while editing a cell ended the edit and selected the table, in 0.3.2 too. It should move to the next cell, as in a spreadsheet.
    - **Built:** `tabAcross` in `prefs.m`, from the cell fields' delegate (`control:textView:doCommandBySelector:`, in `LSLSecretTable` and `LSLPeers`): Tab moves editing to the next cell with an editable field, a name to its value, a peer's name to its URL, and from a row's last to the next row's first, selecting it (as Numbers does; the maintainer: "Wrapping to the next row is fine"); Shift-Tab goes back. The peers' checkboxes, and fields that are off, are skipped. Past the table's last cell, or before its first, Tab leaves the table as before. The edit being left is kept, as a click elsewhere keeps it.
    - **Then, from the maintainer's first look,** with a row selected but not being edited (decided 2026-11-03):
      - **Return starts editing** the row's first field, as Return renames in the Finder, rather than pressing Save. The Save button takes Return before the table sees it, so a local key monitor (`returnEdits`), only while the dialog is open and only for this app's events, catches it when the focus is on a table with a selected row that has a field to edit. Anywhere else, the models list included, Return is still Save.
      - **Typing keeps type-select,** jumping to a matching row: typing over a name, as a spreadsheet would, could overwrite one with a stray key.
      - **Tab keeps leaving the table,** so getting past one takes one press.
    - **"Tab skips a table until something in it has been selected"** (the maintainer): it didn't. Every table is in the dialog's Tab order from the start (walked in the test program), but these tables draw no focus ring and show the focus only through a selected row, so with none selected it arrived unseen. `LSLTableView` now selects the first row when a key (Tab, Shift-Tab) brings the focus to a table with none selected; a click picks its own row, and one below the rows still selects none.
    - **Tested** with the dialog test program, six runs, 59 checks, nothing in AppKit's log. Tab is sent as the key sends it (`doCommandBySelector:`), since calling `insertTab:` on the field editor skips the delegate; Return, Enter and Tab are posted as key events through the run loop, which reaches the dialog although the test program's window isn't key:
      - Tab and Shift-Tab across Environment, both Secrets tables and the peers: name to value and back, the wrap to the next row's name with that row selected, back across it, and out of the table past either end; the name typed before Tab kept, through to Save's reply;
      - Return on a selected secret variable and Enter on a selected peer edit its name, with Settings still open;
      - Tab from the listen address into Environment, with nothing selected, selects its first row, and Return then edits it; a click below the rows leaves none selected.
      
      Run against item 58's commit, every one of these fails.
    - **Verified hands-on** by the maintainer: Tab across cells to the table's end and out, Shift-Tab back, the values as dots while edited, Tab into a table showing its first row, Return editing a selected row, Return still saving outside the tables (and from the models list), and clicks as before.

62. **Paths shown with `~`** (the maintainer, 2026-11-03: "All of the fields that show a default `/Users/<username>/...` should follow the standard `~/...` we show elsewhere"; **built and verified hands-on 2026-11-03**; **done**). The Logs tab's two fields showed their default places as whole paths, and a path chosen for the binary or the config file came back whole, though the config folder's and the logs' choosers already gave `~/…`.
    - **Built:** `prefs.AbbreviateHome`, `ExpandHome`'s reverse, for every path the dialog shows from Go: the binary, config, config folder and both logs, the logs' default places, and the binary found on its own (greyed in an empty field). Choose… for the binary and the config file abbreviates what it gets, as the other choosers did. A path is saved as shown, `~/` included; everything that uses one already expanded it, and 0.3.2 reads them. Paths outside the home folder, and the home folder alone (which `ExpandHome` doesn't take as `~`), stay as they are.
    - **Found on the way:** `restartNeeded` compared the binary and config as stored, so a path saved with `~` where the file had it whole would have offered a needless restart. It compares them expanded now, as it did the config folder.
    - **Tested:** unit tests: `AbbreviateHome` and back through `ExpandHome`, the form showing home paths with `~` and others as they are, saving them so, and no restart for the same path written either way.
    - **Verified hands-on** by the maintainer: both Logs placeholders with `~/Library/Logs/…`, the binary and config with `~`, Choose… giving `~`, and Save without a restart offer, with `~` in `prefs.json`.

63. **Windows the user asks for take the focus** (the maintainer, 2026-11-03: "The window pops up always on top, but it doesn't pop up focused"; **built and verified hands-on 2026-11-03**; **done**). Settings showed above other windows, as dialogs do, but typing still went to the app before.
    - **Why**, found with the maintainer's help: the dialog asked to be the active app (`[NSApp activate]`) only once it was built, and macOS declined it: the first Settings after a launch with `open` wasn't focused, and later ones were (a launch from the Finder activates the app, which hid it). Forcing it there (`activateIgnoringOtherApps:YES`) still failed the first time. Asked for at the click, before the slow work of building the dialog (rereading the preferences, the keychain, the dialog itself), it was honoured every time, so the delay is the likely cause. Launch at Login starts the app as `open` does; not checked with a reboot.
    - **Built:** `macos.ActivateForUser` (`lsl_activate_for_user` in `dialogs.m`: `activateIgnoringOtherApps:YES`, which the SDK says activates "regardless"), called first in the flows the menu opens: Settings (and Log Settings…), About and Collect Diagnostics…. The windows' own `activate` stays, for the dialog shown again after a Save that didn't check out. The alerts the app raises by itself only ask, as before, so they never take the keyboard from someone typing elsewhere. The dialog test program counts activation requests instead of making them, so it never takes the maintainer's focus.
    - **Verified hands-on** by the maintainer, with the dev app launched with `open` and another app clicked into first: Settings focused the first time and every time after, About in front and focused, and Collect Diagnostics…' Save panel taking the keyboard.

64. **Check for updates** (the maintainer, 2026-11-04; **built and verified hands-on 2026-11-05**; **done**). Once a day the app asks GitHub for the latest release, and when it's newer than the running app, tells the user, with a link to its page.
    - **A Tweaks checkbox, off by default** (the maintainer), worded something like **Check for updates daily**: `checkForUpdates` in `prefs.json`, written only when it's on, so an older app can still read a file saved with the default. Its tooltip says what a check sends: a request to GitHub naming the app and its version, from the Mac's address.
    - **The check:** `GET https://api.github.com/repos/alron/llama-swap-mac-launcher/releases/latest`, the newest release that isn't a draft or a pre-release, whose `tag_name` is `v` and the version (release titles and tags are the same, `v0.3.3`).
      - GitHub's API wants a User-Agent: the app's own, `llama-swap-launcher/<version>`, as for its other requests (item 55), with nothing personal in it.
      - Without a token GitHub allows 60 requests an hour from an address; one a day is nowhere near it.
      - The other way, weighed and set aside: `https://github.com/alron/llama-swap-mac-launcher/releases/latest` redirects to the newest release's page, naming the tag. The API leaves out drafts and pre-releases itself, and its answer is plain JSON.
      - It's a connection to the internet, not the LAN, so Local Network privacy doesn't apply; a firewall such as Little Snitch asks about it once, naming the app.
    - **When:** a minute or so after launch, so the network is up after a login, then every 24 hours while the app runs. The time of the last check is kept beside `prefs.json` (state, like item 59's `paused`), so quitting and reopening doesn't check again within the day. A failed check (offline, GitHub down, the rate limit) is a line in the launcher log, never an alert, and is tried again in an hour.
    - **Newer:** the tag, without its `v`, compared with the app's version as three numbers. A tag that isn't `major.minor.patch` is ignored, as no release.
    - **Telling the user:**
      - **A notification** (item 60's), at the ordinary level, not time-sensitive, once for each new version: "Llama Swap Launcher 0.3.4 is available". Clicking it opens the release's page in the browser. With item 60's box unticked, only the menu says so: an update isn't worth an alert the user didn't ask for.
      - **A menu item** near About, something like **Version 0.3.4 Is Available…**, which opens the same page. It stays until the app is that version or newer.
      - **The link is the app's own:** `https://github.com/alron/llama-swap-mac-launcher/releases/tag/v<version>`, built from a version that checked out as three numbers, not taken from the response (its `html_url`), so a tampered response can't send the user elsewhere. It opens as **Open llama-swap UI** does.
    - **A link, nothing more** (the maintainer: "Definitely more secure that way, less chances of compromises feeding malware in an automatic update"): the app doesn't download or install the update. That would be Sparkle (CLAUDE.md, "Later / optional").
    - **Decided by the maintainer** (2026-11-04):
      - **Homebrew installs get their own note,** if the app can tell Homebrew installed it: they update with `brew upgrade --cask llama-swap-launcher` (which quits the app; item 65 restarts it), so the notice and the menu item say that, beside the link. It's told as item 65 tells it: a link in the Caskroom that resolves to the app's own bundle. The cask needs no `auto_updates true`, which is for apps that update themselves.
      - **A Check for Updates… menu item,** which checks at once and says what it found, "up to date" included, in a dialog: the user asked, so it takes the focus (item 63). As an explicit request, it works with the daily box unticked too.
      - **`llsl` keeps parity,** if it isn't a heavy lift: `status` shows a newer version the app knows of (an `update` field in its JSON, and a line in its text), and a command checks at once, as the menu item does (name and exit status to decide; README too). The app makes the request, through the control socket, so there's one check, with one User-Agent and one record of the last check.
    - **Built:**
      - **`internal/update`**, pure Go: `ParseVersion` (three numbers, `v` optional, nothing else), `Newer`, `ReleaseURL` (built from the version), `Latest` (GitHub's API with its `Accept` and version headers and the app's User-Agent from `health.NewClient`; only `tag_name` read, from at most 1 MB; drafts and pre-releases refused), `State` in `update.json` beside `prefs.json` (`checked`, `failed`, `latest`, `notified`) with `Due` (24 hours after a good check, an hour after a failed one, at once if never or the clock went back) and `Available`, and `HomebrewManaged` (a link in `/opt/homebrew/Caskroom/llama-swap-launcher/<version>/` that resolves to the app's own bundle; item 65 uses it too).
      - **The app** (`updates.go`): the daily check, a minute after launch (or at once when a Save turns it on) and then every 10 minutes it looks whether one is due; one check at a time; the result logged and kept; one ordinary notification per release from the daily check, while item 60's box is ticked, whose click opens the release page. **Check for Updates…** (under About) checks at once and says what it found: newer (with **Open Release Page** and **Later**), up to date, or the check's error. **Version *x.y.z* Is Available…** (above About) shows what the last check found, with no new request. Both dialogs take the focus (item 63). The text for a copy Homebrew manages says to update with `brew upgrade --cask llama-swap-launcher`; otherwise, to download the zip and replace the app.
      - **`llsl check-update [-json]`** asks the app, which makes the request (one check, one User-Agent, one record): exit 9 when a newer release is out (new), 0 when not, 1 when the check failed, 3 with no app, which it doesn't launch. `status` has an `update` field, and line, while a newer release is known. Decided while building (2026-11-05), within the maintainer's "if it isn't a heavy lift": the command's name and exit 9.
      - **Settings:** **Check for updates daily** on the Tweaks tab, under Native notifications, with a tooltip saying what a check sends.
      - **Also:** Collect Diagnostics' Updates line (the box, the last check and what it found, and whether Homebrew manages the copy); the README (the menu, `llsl`, exit 9, the JSON, an Updates section, the settings table, Files, and Security, which now says the app's only own internet connections are this check and Fetch Models to a peer on the internet); the CHANGELOG.
    - **Tested:**
      - unit tests (`internal/update`): versions read and refused (a pre-release tag, four numbers, spaces, a newline, `0.0.0-test`), compared and linked; the request against a stand-in server, its headers, and the answers it refuses (a pre-release, a draft, a tag that isn't a version, no tag, not JSON, 2 MB, HTTP 403 for the rate limit); `Due` on a fixed clock; `Available`; the state file, mode 0600, and a broken one; `HomebrewManaged` against a fake Caskroom, with another copy and the dev build not counted. In `llsl`: `check-update` against a stand-in app, newer (exit 9, the brew line), `-json`, up to date (exit 0), a failed check (exit 1), no app (exit 3), an argument (exit 2). The setting written only when on, and through the dialog's form;
      - the dialog test program: the box unticked by default with its tooltip, its reply's boolean, the window still 663 × 839, three runs with nothing in AppKit's log;
      - `HomebrewManaged` on the development Mac: true for the maintainer's adopted `/Applications` copy, false for the dev build;
      - `make test lint sec vuln`.
    - **Verified hands-on** by the maintainer (2026-11-05), with the dev app built as 0.3.1 against the real 0.3.2: **Check for Updates…** offered 0.3.2, and **Open Release Page** opened `…/releases/tag/v0.3.2`; **Version 0.3.2 Is Available…** then in the menu, opening the same dialog; with `update.json` removed and the box ticked, the daily check notified once, and the notification opened the release page; no second notification after quitting and reopening. `llsl check-update` exit 9, its JSON, and `status`'s line. Then built as 0.3.2: **Check for Updates…** said up to date. Found then: a Save in the first minute after launch waited out the minute before checking (seen as 30 to 60 seconds); it now ends the wait, and the check ran in the same second as the Save.

65. **The app restarts into a new version installed over it** (the maintainer, 2026-11-04, for milestone 7; **built and verified hands-on 2026-11-05**; **done**). Homebrew 7 can't reopen the app after `brew upgrade` without Automation access (milestone 7, below), so the app does it: when a newer version lands where it's running from, it restarts into it.
    - **Replacing a running app:** the Finder refuses ("in use"), so a zip install dragged in by the Finder still needs a Quit first. Homebrew moves the running app's bundle aside and installs the new one without complaint (seen with the stand-in, milestone 7), as `ditto` or `unzip` in Terminal would. Nothing in the app stops either; the maintainer's "file in use" error was the Finder's.
    - **Noticing:** the app watches its own bundle's path, for a different version in its `Info.plist` (a periodic check, or a watch on the folder), and ignores a copy that's older or the same.
    - **Restarting:** a Quit as usual (llama-swap stopped first), then the new copy opened by its path through Launch Services, as at login, once the old one has exited: its control socket is the single-instance lock, so a new copy started earlier would exit at once. A small detached helper (a shell command) can wait for the old process and then `open` the app.
    - **A Tweaks checkbox, on by default** (the maintainer, 2026-11-04), worded something like **Restart on update (requires a Homebrew install)**. Unticked, the app keeps running the old version until it's quit, and the menu could say a newer one is installed. In `prefs.json`, a `*bool` written only when it's off, like item 57's box, so an older app can still read a file saved with the default.
      - **Only for a copy Homebrew manages** (decided by the maintainer, 2026-11-04): in-place replacement is what Homebrew does; the Finder won't replace a running app. Elsewhere the box is greyed out, and beside it a link, **Requires a Homebrew install**, opens the README's Homebrew instructions in the browser. Where Homebrew manages the app, the box is enabled and the link isn't shown. The link changes with the install, so it's on screen like a hint, not in a tooltip (item 48).
      - **"Homebrew manages this copy," not "Homebrew is installed"** (the maintainer's point): each version's folder in the Caskroom holds a link to the app it manages (seen after the maintainer's `--adopt`: `/opt/homebrew/Caskroom/llama-swap-launcher/0.3.2/Llama Swap Launcher.app` → `/Applications/Llama Swap Launcher.app`). The app checks whether such a link resolves to its own bundle, which needs no `brew` command (slow, and it may update itself). Only `/opt/homebrew` is checked: Homebrew's prefix on Apple Silicon since 2021, where the app runs; `/usr/local` is Intel Homebrew's, which the cask's `arch: :arm64` refuses, and other prefixes are ones Homebrew doesn't support. Item 64's Homebrew note uses the same check. The dev build is never Homebrew's, so it shows the link.
    - **And under it, once item 60's notifications are in** (the maintainer): a checkbox worded something like **Notify after an update restart**, indented under the first as item 59's is (`underTitle`), and greyed out unless both it and item 60's box are ticked. It posts an ordinary notification, not a time-sensitive one: "Llama Swap Launcher restarted into 0.3.4". **Off by default** (decided by the maintainer, 2026-11-04): the user most likely started the upgrade themselves, so less noise, and someone who wants it will find it, as anyone who looks through every tab does.
    - **The Tweaks tab fills up:** the clipboard's time, two pause boxes, item 60's notifications, item 64's update check and these two. If it gets long, group them under small bold titles, as the Secrets tab does, and check the window's height in the dialog test program.
    - **Decided by the maintainer** (2026-11-05):
      - **Wait until idle:** the restart waits until llama-swap has no requests in flight, however long that takes; the old version keeps working meanwhile. (Also waiting, by the app's own rule: while a dialog is open, whose unsaved edits a Quit would close.)
      - **A pause always carries over** an update restart, whatever item 59's box says: the user didn't choose to restart.
      - **A notification when a newer version is installed but the app won't restart into it by itself** (asked after the first hands-on round, where none came): once per version, ordinary; clicking it restarts at once.
    - **Gatekeeper:** Homebrew quarantines the new copy and passes on the old copy's approval (`inherit_user_approval!`), so no prompt is expected when it's opened; that's checked at the first real upgrade from 0.3.3 (the test below used local builds, which aren't quarantined). Confirmed on 2026-11-06, upgrading to 0.3.4: no prompt.
    - **From 0.3.3 the cask drops `on_upgrade: :signal`,** keeping the signal for uninstalling. The 0.3.2 → 0.3.3 upgrade still quits 0.3.2 (its cask decides) and needs one manual open.
    - **Built** (`restart.go`, `internal/update`, `codesign.m`):
      - **Watching:** every 10 seconds the app reads the version in its own bundle's `Info.plist` on disk (`update.InstalledVersion`); a newer one there is logged, shown in the menu as **Restart into Version *x.y.z*** (in place of item 64's line) and in `llsl status` (`installed`), and, when the app won't restart by itself, posted once as a notification. A bundle missing mid-upgrade, or the same or an older version, is nothing.
      - **When:** `shouldRestart`: a newer version, Restart on update on, a copy Homebrew manages (`update.HomebrewManaged`, as item 64), seen for 15 seconds (Homebrew still has steps after moving the copy in, such as passing on the Gatekeeper approval), llama-swap idle, and no dialog open.
      - **The signature:** at launch the app reads its own designated requirement from the running code (`SecCodeCopySelf`), which stays known after the bundle is replaced; before restarting it checks the new copy against it, strictly and with nested code (`SecStaticCodeCheckValidityWithErrors`). A half-copied copy, or one signed by anyone else, isn't opened; it's looked at again next time, and logged once.
      - **Restarting:** the app writes `restarted.json` (from, to, and whether a pause was wanted) beside its preferences, starts a detached shell (its own session, a plain environment) that waits up to two minutes for the app to exit and then `open`s the bundle by its path, and quits as usual. The new copy reads and removes the marker before restoring a pause, pauses llama-swap again if it was, logs "restarted into …", and posts the notification if its box is in effect.
      - **Settings:** **Restart on update** (`restartOnUpdate`, a `*bool` written only when off), greyed out where Homebrew doesn't manage the copy, with a **Requires a Homebrew install** link beside it (to the README's With Homebrew section); **Notify after an update restart** (`notifyOnUpdateRestart`, written only when on), indented under it and greyed out unless it, Restart on update and Native notifications are all on. A greyed box keeps its tick but doesn't count (`notifyAfterRestart`): found hands-on, when a manual restart notified with the box greyed.
      - **For testing:** `EXTRA_LDFLAGS` in the Makefile, and `update.Caskroom` a var, so a test build can count a scratch Caskroom's link as Homebrew's.
      - **Also:** the README (a With Homebrew section under Installing, which the link opens; the menu; Settings; Updates; the notifications; `installed` in the JSON), the CHANGELOG.
    - **Tested:**
      - unit tests: `shouldRestart` (each condition alone stopping it), `notifyAfterRestart` (each greyed case), the installed version read from a bundle (a version that isn't three numbers, a missing bundle), the marker read once, the boxes through the dialog's form and written only when they aren't the defaults;
      - the dialog test program, with Homebrew managing the copy and not: the boxes, their tooltips and defaults, the greying and the link, the notification box following both boxes above it, the reply's booleans, the window still 663 × 839, two runs each with nothing in AppKit's log;
      - `make test lint sec`.
    - **Verified hands-on** by the maintainer (2026-11-05), with dev builds counted as Homebrew's through a scratch Caskroom, and each newer copy moved into the running copy's place as Homebrew does (the old bundle moved aside, the new one moved in):
      - 0.3.3, paused, with item 59's box off and the notification box on: 0.3.4 swapped in; noticed 3 seconds later, restarted 20 seconds after that (stopping llama-swap), 0.3.4 up a second later with llama-swap paused again, and the notification;
      - Restart on update off: 0.3.5 swapped in and not restarted into after 40 seconds; the menu offered **Restart into Version 0.3.5** and `llsl status` said it was installed; the menu restarted into it at once, paused still. (It notified, with its box greyed: the bug fixed above.)
      - with the fix, a menu restart into 0.3.6 posted nothing; then 0.3.7 swapped in, **"Llama Swap Launcher 0.3.7 is installed"** posted, and clicking it restarted into 0.3.7, posting nothing after.
      
      Not tried hands-on: waiting while requests are in flight (unit-tested).
    - **The real thing** (2026-11-06): `brew upgrade` from 0.3.3 to 0.3.4 on the development Mac. The app noticed 0.3.4 10 seconds after Homebrew installed it, and restarted into it 20 seconds later, llama-swap stopped and started again (milestone 7's results).

## Items 66 to 72: the security review of 0.3.3

From a security review by Claude Fable 5.1 and Claude Opus 5.5 (2026-11-05), before 0.3.3 is released. Begun by Fable 5.1 at Max effort; partway through, Fable's safeguards flagged it (a false positive, which the maintainer reported) and the session went on with Opus 5.5. **All handled the same day:** 66, 68, 69 and 70 fixed as suggested; 67 tested live with the maintainer, with no change needed; 71 and 72's keychain note documented (the README, and the cask's caveat). Testing 67 also found a hang, fixed below. The review's text follows, each item with what came of it.

Item 51's review, before 0.3.3 is released, with the rest of the release
(items 58 to 65, milestone 7 and item 54's clipboard) alongside it. Every
file of `v0.3.2..main` was read, claims were checked against the SDK headers
(`xcrun --show-sdk-path`) and Homebrew's own source, and each item below says
whether it was tested or only read. `make test lint sec vuln` is clean on the
branch. Nothing found lets another user of the Mac, a web page or a hostile
answer from GitHub reach the helper or change the limit. The one thing that
can't be settled by reading is item 67, which needs a live test with the
maintainer.

66. **Medium: the code signing requirement is identifier-and-team, not
    Developer ID** (`internal/wired/wired.go:93`, `AppRequirement` and
    `HelperRequirement`; **tested**; **fixed**: both requirements now carry the two markers, checked with `codesign --verify -R` against the dev build, accepted, and an ad-hoc build, refused; hands-on, the app and the helper still talk). The requirement is `anchor apple
    generic and identifier "<id>" and certificate leaf[subject.OU] =
    "<team>"`. It omits the two certificate markers that codesign's own
    designated requirement for the same binary carries: `certificate
    1[field.1.2.840.113635.100.6.2.6]` (the Developer ID intermediate) and
    `certificate leaf[field.1.2.840.113635.100.6.1.13]` (the Developer ID
    Application leaf). So it accepts *any* Apple-issued certificate whose
    leaf OU is the team, Apple Development and Apple Distribution included,
    not only the Developer ID Application certificate that signs releases.
    - **Tested:** a throwaway program of my own, signed with the team's
      Developer ID but with `--identifier com.my-wang.llama-swap-launcher.dev`,
      satisfies the helper's listener requirement (`codesign --verify -R=…`);
      the same program ad-hoc signed is refused. So identity rests on the
      identifier string alone, which any signing certificate can claim.
    - **Failure scenario:** an Apple Development certificate leaks, which is
      a weaker secret than the Developer ID key (one is issued per team
      member, lives on each developer's Mac, and is easy to re-download).
      Its holder signs a ten-line program with the app's bundle ID, connects
      to the helper's Mach service and sets the limit to anything within the
      bounds, with no Touch ID and no dialog. Development certificates can
      also sign debuggable (`get-task-allow`) binaries, so such a program
      can be driven by anything running as the user.
    - **It cuts both ways:** `HelperRequirement` has the same shape, so a
      team-signed binary with the identifier `<id>.wired-limit` would be
      accepted by the app as its helper. Lower impact (the app only reads
      `uid`, `limit` and `stored` from it) but the same one-line fix.
    - **Fix:** add both marker clauses to `requirement`, so only a Developer
      ID Application certificate passes; `codesign -d -r- <binary>` prints
      the exact form. Keep the identifier and team clauses as they are.
67. **Medium, and untested: does launchd re-validate the helper before
    running it as root?** (`packaging/wired-limit.plist.in`, `BundleProgram`; **tested live with the maintainer, 2026-11-05: it does; no change needed**, results at the end of the item.)
    The app installs into `/Applications`, where the bundle is owned by the
    user who installed it, not root: that's how every Homebrew cask installs,
    and how the maintainer's copy is (checked with `ls -l`). The
    LaunchDaemon's program is a path *inside* that bundle, so anything
    running as the user can rewrite `Contents/Helpers/wired-limit` between
    one start of the helper and the next.
    - **What's known:** Background Task Management's record for the job
      carries `BTMConfigSHA256Checksum`, and that checksum is the *plist's*
      SHA-256, not the helper's or the app's (**tested**: compared all three
      against the record in the system log). The plist is public and
      deterministic, so its checksum is no obstacle to anyone.
    - **Evidence it is enforced anyway, read not tested:** `SMAppService.h`
      says an app that updates the plist or the executable must re-register
      "or it may not launch", and that apps containing LaunchDaemons must be
      notarized; and the maintainer already saw launchd refuse to bootstrap
      the job when BTM's copy of the record was out of step. So macOS very
      probably checks the code signature at launch. It isn't written down,
      and the project shouldn't rest on an assumption for its only root code.
    - **Failure scenario if it isn't enforced:** same-user code replaces the
      helper binary in the bundle (the app's signature then fails, but
      nothing the user sees changes) and waits for the next boot, when
      launchd runs it as root. That is a local root escalation, and it would
      be macOS's bug rather than the app's, but the app is what exposes it.
      A sharper variant: after `brew uninstall` without `--zap` the BTM
      record survives while the bundle is gone, so the path is free for
      anyone to create.
    - **The test to run** (the maintainer's call; roughly ten minutes, and it
      needs their approval in System Settings and their Watch): with the dev
      helper registered and allowed, confirm the bundle verifies
      (`codesign --verify --strict`), replace `Contents/Helpers/wired-limit`
      with a stand-in that appends a line to its own log and exits,
      `launchctl kickstart -k system/<label>` (and ideally a reboot), and see
      whether the stand-in ran as root. Then `make dev` to restore it.
      Afterwards, unregister and check whether switching the row back on in
      System Settings alone brings the job back (item 71).
    - **Results** (with stand-ins that only write which user they ran as, and exit; stand-in A ad-hoc signed with the helper's identifier, stand-in B signed with the team's Developer ID under another identifier):
      - **launchd's job carries a launch constraint** (`launchctl print`, "LWCR"): signing identifier `<id>.wired-limit`, the team, and validation category 6, a Developer ID signature. It comes from the helper's signature when it's registered. So an Apple Development signature wouldn't pass at launch either, whatever item 66's requirement said.
      - **A silent swap is refused:** with A swapped in by a rename (no privileges needed: the bundle is the user's) and `sudo launchctl kickstart -k`, amfid refused it ("adhoc signed or signed by an unknown certificate chain") and launchd logged `OS_REASON_CODESIGNING | Launch Constraint Violation … (Constraint not matched)`, then removed the job. Nothing ran; it refused 24 more starts that the app's requests set off.
      - **Re-registering a tampered bundle is refused:** with A still there, a confirmed Save made the app register again. Background Task Management made a new record for the changed helper, found it disallowed, and, with the bundle's seal broken, turned the app off in System Settings, so nothing was bootstrapped.
      - **Approving the tampered bundle anyway** (the maintainer switching it back on, as an unwary user might) wasn't settled: launchd's job still named the old record, which BTM had replaced, so every start failed before any program was chosen ("record not found"). Nothing ran as root in any of some 70 attempts. Even if approval let it run, it would take two explicit authentications (the confirmed Save, and approving in System Settings after the switch turned itself off): left as a residual risk, not probed further. Stand-in B wasn't needed.
      - **Cleaned up:** `make dev` restored the helper, `sudo launchctl bootout` cleared the stale job, and a Save (after re-allowing, then the repair) set the limit again; unticking turned it off.
    - **If launchd doesn't check:** report it to Apple, and say in the README
      that the app's folder should not be writable by the user it protects
      against. There is no fix inside the app: a helper can't meaningfully
      verify itself.
68. **Low: a `set` whose `mb` is missing or of another type turns the limit
    off** (`cmd/wired-limit/xpc.c:77`, with `cmd/wired-limit/main.go:92`;
    **tested** with a standalone XPC program; **fixed**: `mb` must be an `XPC_TYPE_INT64`, or the request is refused, and the helper cancels a peer's connection when it becomes invalid). `xpc_dictionary_get_int64`
    answers 0 for a string, a double, an absent key and an out-of-range
    `uint64`. `check(0)` allows 0 as macOS's default, so the helper applies
    the default and deletes its stored limit. Only the app can send a
    request, so nothing malicious reaches this today; but the one privileged
    operation can't tell "set 0" from "malformed", which is the wrong
    default for root code, and a future caller (or a future field) inherits
    it.
    - **Fix:** read the value with `xpc_dictionary_get_value` and require
      `xpc_get_type(v) == XPC_TYPE_INT64`, passing a flag to Go for a
      malformed request, which `answer` reports as an error.
    - **Smaller, in the same file:** peer connections are never cancelled or
      released (`lsl_helper_listen`), so each connect leaks a connection
      object in a process that runs for the life of the Mac. Only the app
      connects, so it grows slowly; cancelling the peer on
      `XPC_ERROR_CONNECTION_INVALID` closes it.
69. **Low: the helper writes its stored limit through symlinks**
    (`cmd/wired-limit/main.go:184`, `store`; **tested** with a replica of the
    function; **fixed**: the helper writes with `O_NOFOLLOW` into a folder it checks is root's, not a link and not writable by others, and `wired.Stored` reads with `O_NOFOLLOW`, refuses anything but a plain file, and no longer repeats what it found in its error, since the helper's log is readable by all; unit-tested). `os.MkdirAll` succeeds through a symlinked folder and
    `os.WriteFile` writes through a symlinked file, as root, leaving 0755 and
    0644. It can't be reached today: `/Library/Application Support` is
    root-owned 0755 (group `admin`, without write) and `/Library/Logs`
    root-owned 0755, so nothing running as the user can plant either link,
    and once the helper's own folder exists it is root's. It matters if
    anything ever loosens those folders, which third-party installers do.
    - **Fix, as item 32 did for the logs:** open the file with
      `O_NOFOLLOW|O_CREAT|O_TRUNC` and refuse anything that isn't a plain
      file, and create the folder with `os.Mkdir` after an `os.Lstat` check.
      0600 would also do, since only root reads it; `llsl` reads it as the
      user, so 0644 is deliberate, and worth a comment saying so.
70. **Low: turning the limit off trusts a reply that `sendWired` wouldn't**
    (`cmd/llama-swap-launcher/wired.go:566`, `turnOffWired`; read; **fixed**: it now requires root and a limit of 0 too; verified hands-on). It checks
    the error and `r.OK` only, while `sendWired` also requires `r.UID == 0`
    and the limit macOS reports to match what was asked. So a reply claiming
    success would have the app log "back to macOS's default", unregister and
    tell the user the limit is off while it isn't. Unreachable, since owning
    the privileged Mach name needs root (item 72), but the two paths should
    agree. **Fix:** check `r.UID == 0` there too, and say in the alert what
    the limit is now.
71. **Low: an unregistered helper keeps its stored limit, and a later
    register applies it before anything is confirmed**
    (`cmd/llama-swap-launcher/wired.go:342` and `:565`, with the cask's
    `zap`; read; **documented, no code change**: every way back to a registered helper is a confirmed Save, whose own limit follows within a second or two, or a reinstall after uninstalling without unticking, where the limit was never turned off. The README says so, and the README and the cask's caveat say how to recover from uninstalling without unticking). `wiredDrop` unregisters without clearing the stored file,
    and `turnOffWired` unregisters even when the helper couldn't be reached
    to set 0, which the alert says. `brew uninstall` without `--zap` leaves
    both the file and the BTM record.
    - **Failure scenario:** the user turns the limit off while the helper is
      switched off in System Settings, so it can't be reached; months later
      they tick the box again (or reinstall), the helper starts, applies the
      *old* stored limit at startup, and only then does the app send the new
      one. Nobody confirmed the old value this time, and on a Mac whose
      memory has since been judged differently it may be the wrong one.
    - **Fix:** remember that the limit should be gone and clear it at the
      next successful contact, or have the app send 0 before it unregisters
      and refuse to unregister until that succeeds (it already tells the user
      when it can't). At the least, say it in the README's uninstall note.
    - **The cask:** `zap` accepts `launchctl:` and does not run on upgrade
      (**tested** by reading Homebrew 7's `cask/artifact/zap.rb` and
      `abstract_uninstall.rb`), so a `zap launchctl:` line would unload the
      job. It would *not* clear the BTM record (only the app's own
      unregister does), so the caveat to untick first stays the real
      mitigation; the caveats should also say what to do if someone forgot:
      install the app again, untick, Save, then uninstall.
72. **Notes, no change needed** (all read, the first two from the headers; the keychain note is now in the README's With Homebrew section):
    - **The Mach name can't be squatted.**
      `XPC_CONNECTION_MACH_SERVICE_LISTENER` "may only be passed for services
      which are advertised in the process' launchd.plist(5). You may not use
      this flag to dynamically add services to the Mach bootstrap namespace",
      and the app looks the name up with
      `XPC_CONNECTION_MACH_SERVICE_PRIVILEGED`, the privileged bootstrap. So
      only a job launchd started from the daemon plist can answer, whatever
      item 66 says about certificates.
    - **The requirement is enforced before the handler:** "For a listener
      connection, requests that do not satisfy the requirement are dropped",
      which matches the spike's ad-hoc client being dropped before the helper
      saw it.
    - **`llsl status` makes the app talk to the root helper:**
      `controlStatus` → `wiredState` → `helperState` sends an `info` request
      on every status call, so any script can drive one XPC round trip per
      call into a daemon that answers one at a time. `info` only reads, so
      the effect is noise.
    - **Item 65's check and open are not atomic** (`restart.go:198`): the
      bundle could be swapped between `MatchesSelf` and `open`. Since the
      same code could launch itself anyway, nothing is gained by it;
      `restarted.json` is likewise plantable and only makes the app believe
      it restarted into an update and keep a pause.
    - **Uninstalling leaves the secrets:** `zap trash:` removes the support
      folder, the logs and the preferences, but the API keys and secret
      variables stay in the login keychain, which Homebrew can't reach. Worth
      a line in the README's uninstall note.

**Checked and found sound** (for done.md when 0.3.3 ships), beyond the notes
in item 72:

- **Only Settings changes the limit.** `applyWired` is called from
  `editPreferences` alone, and nothing else reaches `askHelper("set", …)`
  (`turnOffWired` is `applyWired`'s). The control socket's commands are
  status, start, restart, stop, unload, pause, resume, output and
  check-update, with no command for the limit, and `prefs.json` holds no
  limit at all, so `llsl` and a hand edit can only read it.
- **The confirmation can't be skipped.** `wiredSet` and `wiredOff` both go
  through `macos.ConfirmOwner` before anything is sent; `wiredRetry` resends
  only a limit equal to `pendingMB`, which lives in memory and is set only by
  `waitForHelper`, itself reached only after a confirmation; `wiredDrop`
  changes no limit, and unregistering needs none.
- **Nothing can get into the app** (checked with `codesign` on both builds):
  hardened runtime, and the entitlements the new provisioning profile brings
  are exactly `application-identifier`, `developer.team-identifier` and
  `usernotifications.time-sensitive`. No `get-task-allow`, no
  `disable-library-validation`, no dyld exceptions, so no library injection
  and no debugger. The designated requirement is unchanged by the profile, so
  keychain items and the Local Network grant carry over.
- **An ad-hoc build can't reach the helper at all:** the Makefile leaves
  `TEAM` empty, the helper exits at once without its app and team,
  `helperState` won't ask without `teamID`, and Settings greys the box out
  with that reason.
- **The bounds hold at the extremes** (**tested** against the real
  `wired.Check` through a `go test -overlay`, so the repository was
  untouched): `MaxInt64`, `MinInt64`, one MB over the reserve, exactly the
  reserve, a 40 GB Mac, and a Mac whose memory couldn't be read (which
  refuses rather than allows). `apply` refuses anything above `MaxInt32`
  before narrowing to `C.int`; the app's `wiredFrom` caps the field at
  `MaxInt32>>10` GB; and the stored value is checked again when it's read,
  so a hand-edited file can't widen it.
- **The helper's request loop** is serial, one request at a time; `enqueue`
  retains the message and the peer, `reply` releases both and frees the node,
  and a reply to a peer that has gone is dropped by XPC. A missing `op` reads
  as `""`, which is answered as an unknown request.
- **LocalAuthentication:** `LAPolicyDeviceOwnerAuthentication` is biometry or
  the login password (the header: "If Touch ID is not available, not enrolled
  or locked out, then the user is asked for password right away"), evaluated
  by the system, with the app learning only yes or no. The reply arrives on
  the framework's own queue and is waited for off the main thread, as Go
  calls it from a goroutine; Quit invalidates the context, whose reply then
  comes back as `LAErrorAppCancel`, which the shim reads as cancelled.
  Forging a yes would need code inside the app, which the hardened runtime
  prevents.
- **The update check** (item 64): a fixed GitHub URL, the proxy-free client
  with the app's own User-Agent, a 30-second timeout, the body read under a
  1 MB limit, drafts and pre-releases refused, the tag parsed as three
  numbers and nothing else, and the release page built from the parsed
  version rather than taken from the answer. So the worst a tampered answer
  can do is misstate a version number.
- **The entitlements script** (item 60) refuses a profile that isn't for this
  bundle ID, that has expired (ISO 8601 in UTC, so the strings compare as
  times), or that doesn't name the signing certificate, and claims only what
  the app uses.
- **Publishing** (milestone 7): `publish.sh` checks the zip, the version, a
  clean committed tree whose commit is on `origin/main`, the tag and any
  SHA-256 in its message, and that no such release exists, before anything
  leaves the Mac. `tap.sh` checks the tap's origin, that its commits use the
  noreply address, that it's on `main`, clean and not behind GitHub, that
  GitHub's asset digest is this zip's, and that the change is the two
  expected lines, putting the cask back on any failure. Both honour
  `DRY_RUN`. The two unpushed commits in the tap, and the unpushed commits
  here, pass `CLAUDE.local.md`'s personal-details check (**run**).
- **The clipboard** (item 54, carried over from 0.3.2): the write is
  current-host-only, concealed and transient, the change count is kept from
  the app's own write and the clipboard is cleared only if it hasn't changed
  since, and the app never reads what's there. The timer runs in the common
  modes, so it fires while a dialog is open, and Quit clears it while
  AppKit's loop is still running. "Never" leaves the value, which the Tweaks
  tab says.

**Found while testing item 67:** the app's request to the helper had no timeout (`xpc_connection_send_message_with_reply_sync`). While launchd had the job but kept refusing to start it, Settings hung before its window appeared, the menu offering only Quit (which worked), and `llsl status` and Collect Diagnostics would have too. **Fixed:** the request is sent asynchronously and waited for up to 3 seconds for `info` and 10 for `set`, then cancelled; the retries that relied on quick failures are bounded by time (about 15 seconds for a set, 2 per register in a repair). Also reworded: the alert when macOS has the helper allowed but won't start it, and `llsl status` when macOS's default is unknown ("macOS's default (the Mac has 96 GB)").

## Item 73

73. **The helper after an upgrade that changes it** (found 2026-11-05; **checked 2026-11-08** with the upgrade to 0.3.5, the first over a registered release helper; **no change needed**). Every release changes the helper's binary, even with its source unchanged: Go stamps the commit into it (`vcs.revision`), so 0.3.4's and 0.3.5's code hashes differ (checked 2026-11-08). 0.3.3's helper was never registered anywhere, since it couldn't be turned on, so 0.3.4 to 0.3.5 is the first such upgrade where it matters. If a Save then asks to allow the helper again, building it with `-buildvcs=false` would keep its hash until its code or Go changes. When the dev helper's binary changed, Background Task Management made a new record for it, and the next register waited for approval although the switch in System Settings was on; a second Save's repair started it, with nothing to approve. `SMAppService.h` says an app that updates its daemon's executable must register again "or it may not launch". To see, with the release app and the limit on: after `brew upgrade` to a version with a changed helper, does the limit still apply at the next boot (the launch constraint is the identifier, team and Developer ID, not the binary's hash, so it should), and does a Save set a new limit without asking to allow the helper again? If not, the app could register again when it finds its helper changed, or the release notes say to allow it again. Also then (the second security review, item 79's live tests): after `brew uninstall` without `--zap`, with the limit on, what `launchctl print system/<label>` and the system log show for the job, and that nothing is applied at the next boot once the stored file is gone.
    - **Checked (2026-11-08), on the Mac with the limit at 232 GB:**
      - `brew upgrade` to 0.3.5, with the app restarting into it by itself. The helper launchd had started at the last boot, two days before, kept running from memory: the 0.3.4 build. Two confirmed Saves from the 0.3.5 app (231 GB, then 232) went to it and were applied, since each side checks the other's identifier, team and Developer ID, not its build.
      - After a reboot, launchd started the 0.3.5 helper, with its new code hash, 27 seconds after boot, as root. It applied the stored 237568 MB at once, and `llsl status` showed "232 GB of 256 GB, set by the app". Nothing asked for approval.
    - **So:** an upgrade needs nothing from the user. The launch constraint is the identifier, team and Developer ID, not the hash. And with the helper running, a Save only sends it a request; it never registers it again, which is when the dev Mac saw a changed helper wait for approval. `-buildvcs=false` for the helper isn't needed.
    - **Left open:** what `brew uninstall` without `--zap` leaves, now item 90.

## Items 74 to 80: the second security review of 0.3.3

From a security review by Qwen 3.8 Flash Next (2026-11-05), one of the maintainer's local models, the second pass before 0.3.3 is released. **Handled the same day:** 74, 75 and 77 fixed (verified hands-on with the fixed build: a limit set on the first try, then turned off through the new path, `sysctl` showing 86016, then 0); 78 noted in CLAUDE.md; 76 and 80 checked and found not to be bugs (below); the first live test it suggests was done in item 51's spike, and the second joins item 73. The review's text follows, each item with what came of it.

The second pass over 0.3.3 before release, after the fixes of items 66 to 72 landed (`v0.3.2..332cd55`, deepest on item 51's root helper: `cmd/wired-limit`, `internal/wired`, the app's side in `wired.go`, `wired.m`/`auth.m`, the LaunchDaemon plist and the Makefile; then items 65, 64, 60, milestone 7's scripts and the tap's two unpushed commits, and item 54's clipboard). Threat model as the round before: code running as the logged-in user first, other local users, a hostile or half-installed copy where Homebrew installs, a hostile answer from GitHub; root and theft of the signing keys out of scope. Method: the diffs and the fixed files re-read whole, claims checked against the SDK headers (`xcrun --show-sdk-path`: `xpc/connection.h`, `xpc/peer_requirement.h`) and TN3127, throwaway programs in a scratch directory for the requirement strings and the helper's file handling, the existing tests, and `make test lint sec vuln` (all clean). Items below say **tested** or **read**; no live test registered, unregistered or approved the helper, and none changed the limit.

Nothing found reaches the helper or changes the limit without the device owner's confirmation: for every question the round was asked (a to h), the answer held. What follows are small robustness findings and two things worth a second pass in code, not doorways.

**Answers, in brief** (detail and evidence under the findings and in "checked and found sound"):

- **a.** No. The listener's requirement compiles promptly and XPC drops non-meeting peers before the handler (the header says it in as many words; round 1's live drop agrees); `set` is the only capable operation, `check` re-enforces the bounds, and a `set` without a 64-bit integer `mb` is refused (68's fix, read in place). The requirement identifies *the team's Developer ID code with this identifier* — tighter than round 1 asked and equal to `codesign`'s own designated requirement for the app, but see item 78 for who that admits.
- **b.** No. `askHelper("set", …)` is reached only from `applyWired` (Settings' Save, one call site) — `wiredRetry` and `waitForHelper` resend only the in-memory `pendingMB` that a confirmed Save set — and the control socket has no command for the limit, `prefs.json` holds no limit, and an ad-hoc build fails safe (`main.go:49` exits without a uid check, the app greys the box, `helperState` skips the probe). In-process attack closed on the built dev bundle: exactly three entitlements, no `get-task-allow`, no `com.apple.security.cs.*` softening, hardened runtime on both binaries (`codesign -d --entitlements :-`, **tested**).
- **c.** Only root: the listener flag needs a launchd-advertised service and the app looks the name up in the privileged bootstrap (round 1, item 72); the app's side additionally requires the helper's identifier, team and Developer ID markers, which the release helper meets and the dev one does not (**tested**; the variants can't impersonate each other).
- **d.** 69's fix is complete as written — `O_NOFOLLOW`, a plain-file check, a folder that must be root's own and not writable by group or other; and the read checks the bounds again. On the development Mac `/Library/Application Support` and `/Library/Logs` are both `root:admin 0755`, admin without write (**tested**), so nothing same-user can plant either link today; A group-writable `/Library` is third-party-installer folklore, not a macOS configuration. One gap, item 74's note (the helper assumes uid 0) and item 75 (the *stored* limit's bounds are only enforced at read time).
- **e.** Sound. `Check`'s floor, reserve and 32 GB refusal are unit-tested at the edges; `apply` refuses over `1<<31-1` before the `int` conversion, and `wiredFrom` caps the dialog's GB at `MaxInt32>>10`; `hw.memsize` is read as `uint64` and shifted; the single request loop can only be kept busy by the app itself.
- **f.** `LAPolicyDeviceOwnerAuthentication` evaluates in the Secure Enclave and the dialog is drawn by `com.apple.LocalAuthentication.UIAgent`, a separate system process seen in the unified log during the app's own confirmations (**tested**, log only); nothing in-process can answer for it without task port access the hardened runtime refuses. The reply block runs on LA's private queue, and Quit cancels through `CloseDialogs` → `cancelConfirmOwner`. One lifecycle wobble, item 76.
- **g.** No *new* sequence: every way back to a running helper is a confirmed Save (register, repair and `wiredRetry` all follow one) or a boot that applies the stored limit, which is item 71's documented behaviour, and `describe()` shows a stored limit that isn't in effect. But see item 77 for one order of operations in `turnOffWired`, and the uninstall question under "live tests".
- **h.** The cask is right: `uninstall signal:` only (by bundle ID, so the dev build is untouched), the helper's two root paths under `zap delete:` with no `uninstall launchctl:`/`delete:` to fire at every upgrade, and the caveat to untick first. `zap` names exactly the files the helper uses (`wired.StoredPath`, `wired.LogPath`). What zap does *not* remove is the BTM/launchd job record of an un-ticked-but-still-registered helper — see "live tests".

74. **Low (`cmd/wired-limit/main.go:94` to `:115`, `answer`/`reply`; read; **fixed**: the helper's error says the limit is set for now but not kept, and the app, seeing the limit applied, reports it as lasting only until the Mac restarts; the helper refuses to start unless it runs as root)** — a `set` whose `store` fails reports a plain refusal, and the two sides then disagree. `err = store(mb)` is returned like any other error, but by then `apply` has *already* raised the limit, and `reply` still reports it (`limit`, read fresh from the sysctl) with `ok = 0`. `sendWired` (`cmd/llama-swap-launcher/wired.go:551`) returns on `!r.OK` before its checks, and the user gets "Refused: <why>" while the limit is in effect until the Mac restarts; `wiredState().describe()` then lands on "The app's helper is allowed, but has no limit to set: Save to set one", because `storedMB` is 0 — text that hides that the GPU can already wire more. Failure scenario: with the helper's folder in a state `store` refuses (its own new not-root/not-group-writable check, a read-only volume, a disk full), every confirmed Save says it was refused while quietly setting the limit, and the next boot forgets it. Suggested fix: on a `store` failure after a good `apply`, say so distinctly — a field in the reply, or an error that names the limit as set-and-not-kept — and have the app's message match; if the folder check refuses, `describe()` shouldn't claim there's nothing to set.
    - Related, same function (**read**): nothing verifies the helper runs as root before it acts. launchd's plist is what makes it root, and the app checks `UID == 0` on the *reply* — but by then the `set` has been applied. A `geteuid() != 0` refusal at the top of `main`, and again in `answer` for `set`, costs three lines and turns "the app notices a lying or misplaced helper" into "the helper can't run wrongly in the first place".
75. **Low (`internal/wired/wired.go:82`, `stored`; read; suggested hardening; **fixed**: the app checks a stored limit's bounds when it reads it, and the diagnostics say if one is out of them)** — the stored limit's bounds are only enforced when the *helper* re-reads its file at startup (`readStored` → `check`), not when the app reads it for display. Reachable only if root's own write was redirected before 69's fix or by a bug, so today: defence in depth. Suggested fix: `Check` the value in `wired.Stored` too (the caller passes `hw.memsize`), or have `store` re-read after writing, so a stored value outside the bounds is loudly wrong to both sides rather than shown as fact by the app.
76. **Low (`internal/macos/auth.m:13`, `:24`, `:48`; read; **not a bug, no change**: `current` is a strong reference, read and written only under the same `@synchronized` lock, so `invalidate` is never sent to a freed context, and to nil it's a no-op. LocalAuthentication always replies once invalidated, and a goroutine waiting in C doesn't hold up the app's exit: Quit ends the process)** — `static LAContext *current` is a strong (retaining) static, so the only owner releases it when the `@synchronized` block at `:48` sets nil after the reply; a `lsl_cancel_confirm_owner` racing that window messages a freed object (`:57` guards the *value*, not the lifetime), and macOS force-quits apps at logout. Scenario: the Touch ID dialog is up when the user logs out; `onExit` → `CloseDialogs` → cancel lands just as the system cancels the evaluation. Secondarily: at `:45` the function waits `DISPATCH_TIME_FOREVER`, so a reply that never comes parks the Save goroutine and the app's exit with it. Suggested fix: `__weak LAContext *current` (or clear it under the lock only after `invalidate`), and a generous bounded wait with the same `ErrNotConfirmed` answer as a cancel — nothing should hang the app's exit forever.
77. **Low (`cmd/llama-swap-launcher/wired.go:580` to `:596`, `turnOffWired`; read; **fixed**: turning off sets 0 through `sendWired`, retried for about 15 seconds and checked as a set is, before it unregisters)** — the unregister runs whenever it itself succeeds, even when `set 0` failed for a *clearable* reason: a 10-second timeout while launchd is slow to start the helper, after which the helper is usually reachable. The stored limit then survives an explicit "off", and applies at the next boot or the next re-register (the user believes it's off; item 71's documented case, minus the confirmation, and `turnOffWired` already has the reply to know better). Suggested fix: when `r.OK` is false, still unregister (the user asked for off) but keep the stored file's fate visible — retry `set 0` once after a short wait, or say in the alert that the helper may still set the old limit at startup until it's cleared.
78. **Suggestion (design note, `internal/wired/wired.go:105` to `:121`; tested as far as reading allows; **noted** in CLAUDE.md, Components §1, as a deliberate choice)** — the mutual requirements pin *Developer ID + identifier + team*, so any Developer ID binary the team signs with the matching identifier (a stray CLI, an older build, another product) can drive the helper, and any such binary answering in the system domain can satisfy the app. That's exactly the semantics of macOS code identity (the app's own designated requirement is the same string — **tested**: `codesign -d -r-` on the built dev app), so this is a choice, not a bug; the alternative is documented in the same SDK the app already builds against: macOS 14+ *launch environment constraints* (`kSecLaunchConstraint*`) would pin a cdhash, and macOS 26's `xpc_peer_requirement_create_team_identity` (`xpc/peer_requirement.h`) is the modern API — the app's floor is macOS 15, so the latter needs an availability check either way. No action asked for 0.3.3; worth one line in CLAUDE.md's item 51 notes so the choice stays deliberate. (The helper's *launch* is already pinned by launchd's own launch constraint from its signature — round 1, item 67, tested live.)
79. **Notes, no change needed** (all read unless marked):
    - Requirement strings (**tested**): a throwaway program calling `xpc_connection_set_peer_code_signing_requirement` accepts the exact strings `internal/wired` produces (app, helper, and the dev variants) and refuses nonsense and truncations promptly (`EINVAL`), matching the header's "will return an error promptly if the … string is invalid". The marker clauses are TN3127's Developer ID DR form verbatim. The helper's label/identifier/plist key agree (`wired.Label` = the codesign identifier's suffix; `plutil -lint` on the generated plist).
    - Enforcement-before-handler on a *listener* is documented word for word in `connection.h` ("For a listener connection, requests that do not satisfy the requirement are dropped"); it could not be reproduced locally without launchd — Mach-service listeners must be advertised in a job's plist (the header: "You may not use this flag to dynamically add services to the Mach bootstrap namespace") — which is exactly why the live ad-hoc-client test below is the open one.
    - Client-side failure handling in `wired.m:33` fails safe: a reply that isn't a dictionary never sets `*ok`, so Go reads `OK: false`; a missing `error` key becomes `""`; the timeout path returns `set 0`-refusing behaviour upstream. `xpc.c`: the `mb`-must-be-`XPC_TYPE_INT64` check (68) is correct, a message with no reply token still releases the request, and the queue is mutex + semaphore with the single Go consumer; a `NULL` `op` becomes `""` and is refused as unknown.
    - The dev app is `spctl`-rejected as "Unnotarized Developer ID" (**tested**) — as designed for dev builds; the release path is notarized and `check-zip.sh` re-verifies signature, Gatekeeper and the stapled ticket on the unzipped artifact, which is also what Homebrew unpacks.
    - Item 64: the GitHub answer is read under a 1 MiB limit, HTTP 200 exactly, a tag that must parse as three number groups of at most six digits, drafts and pre-releases refused; `ReleaseURL` is built from the parsed struct, so a hostile answer can name no host or path; nothing is ever downloaded. Item 65: `MatchesSelf` is the strict check (`kSecCSStrictValidate | kSecCSCheckNestedCode`) against the DR read from the *running* code, gated additionally on Homebrew-managing-the-copy, settled, idle and no dialog; the detached reopen is a fixed script with argv-separated arguments (no interpolation of the path into the script text). The check-then-open window stays round 1's note: crossing it needs a team Developer ID signature, i.e. the out-of-scope key.
    - `publish.sh`/`tap.sh`: both refuse to act unless the tree/clone is clean and pushed, the built zip's version, commit and `vcs.modified=false` line up with `origin/main`, the tag matches the built commit and its embedded SHA-256 matches the zip, and GitHub's asset digest matches this zip before the cask moves; the cask change must be the two lines alone or the file is restored. `DRY_RUN` stops before any push. They only run at the maintainer's call, and nothing in the release *artifacts* depends on them.
    - Clipboard (item 54): `lsl_copy_secret` has exactly one caller (`prefs.m:283`), so it runs on the main thread while the dialog is open (no static races with `lsl_clear_copied`); current-host-only, concealed and transient markers, clearing gated on `changeCount` so a later copy by anyone is left alone, `Never` leaving it deliberately, and the clipboard is never read. Consistent with what CLAUDE.md claims.
    - Notifications: model IDs are put in notification identifiers and cut back at `\n` (`notify.go:88`) — a model whose ID contains a newline would misroute a click (harmless: unload needs the exact ID); noted under the findings' theme rather than itemised. `lsl_notify_next_response` indexes its queue unsynchronised against first-signal — unreachable, since `watchNoticeClicks` only starts after `SetUpNotifications`; item 80 below.
    - The Tweaks tab re-reads the state on Save (`wired.go:332`), so a helper allowed while the dialog was open isn't overwritten by stale form values; greyed-out fields (unusable) round-trip unchanged, and `wiredFrom` re-checks the helper's exact bounds regardless of what Obj-C drew.

80. **Low (`internal/macos/notify.m:108`; read; latent; **not reachable, no change**: the delegate is installed in `lsl_notify_setup` after the queue and semaphore exist, and every signal follows an entry added under the lock, so a wait always finds one; a stray signal would cost one empty wake, not a spin)** — `lsl_notify_next_response` waits on the semaphore and then assumes the array has an entry: an empty `responses` would crash on `removeObjectAtIndex:0`, and a click delivered before `lsl_notify_setup` (`:46`) signals without ever queueing (messages to a nil `NSMutableArray` are dropped, the signal still fires), after which Go's `NextNotificationResponse` would return an empty id for every wake and `watchNoticeClicks` would hot-spin on the main-adjacent goroutine forever. Nothing reaches either today — setup runs before the delegate exists, and the clicks loop starts after it. Suggested fix: check `responses.count` under the lock and return without signalling a phantom, or signal while holding the same lock that queues.

**Live tests worth running, each needing the maintainer** (none change the limit permanently; every one of these would settle a read-only doubt):

1. **The ad-hoc client against a registered dev helper** (**done in item 51's spike**: an ad-hoc-signed program got "Connection interrupted" and the helper never saw it; item 66 has tightened the requirement since): register and allow the dev helper, then point an ad-hoc-signed XPC client at its Mach service and confirm the handler logs nothing while a correctly-signed client from the dev app works. This is the only remaining way to *test*, not just read, that requests drop before the handler.
2. **A registered-but-not-allowed helper** (**the switched-off states were exercised on 2026-11-05**, items 51 and 67; what survives `brew uninstall` without `--zap` joins item 73's check at the first real upgrade): with the dev helper registered and the switch off in System Settings, run `launchctl print system/<label>` and read what BTM holds for a *disabled* job — including after `brew uninstall` without `--zap` in the scratch test tap, to pin down what survives an uninstall (scope h's one unknown: `zap delete:` names the files, not the job record).
3. **Item 73** at the first real helper-changing upgrade, as written above.

**Checked and found sound** (for done.md when 0.3.3 ships), beyond the notes in item 79:

- `make test lint sec vuln` clean on `332cd55`; the wired unit tests (`TestCheck`, `TestStored`, `TestRequirements`, `TestWiredPlan`, `TestWiredFrom`, `TestWiredDescribe`) cover the bounds' edges, the symlink/plain-file refusals (including that an error never repeats the file's contents), the exact requirement shape, and the Save decision table, with `wiredRetry`'s "same confirmed value" the only unconfirmed resend.
- The confirmation story end to end: one Settings-Save call site; `ConfirmOwner` before any capable request; `sendWired`/`turnOffWired` both requiring a root answer with macOS reporting exactly the asked limit (70's fix in place); `wiredDrop` changing no limit; the wait for approval bounded (5 minutes, one pending value in memory only).
- Registration/repair: the unregister + up-to-four-register repair only ever runs after a confirmed Save (or an `info`-only `helperState` probe), so it can't bootstrap an unconfirmed limit; `waitForHelper`'s goroutine is counted (`wait`) so an old wait can't clear a newer one, and its timeout path alerts rather than sets.
- The helper's stored folder checks the *directory's* ownership and write bits, which closes the symlinked-parent variant of 69's attack; `store` at 0 also removes only the one link/file, never a folder's contents.
- `SuggestedReserveGB`'s table and `gbText`'s rounding are display-only; every decision uses the MB values checked against `wired.Check`.
- `health.NewClient` naming, the User-Agent on the GitHub request, and the redaction of secrets from `llsl`/diagnostics all unchanged from round 1's sound list.

## Item 81: a security review of 0.3.4

From a security review by Ornith 1.5 122B (2026-11-06), another of the maintainer's local models, after 0.3.4's release. It covered `v0.3.2..v0.3.4` and item 51's questions a to f: the 0.3.4 fix, the request's timeout, the confirmation paths, the helper's files, the requirement strings, and what leaves in diagnostics and `llsl status`. It then covered items 60, 64 and 65, publishing, the cask and item 54's clipboard. Method: it read the code and checked its claims against the SDK headers (`xpc/connection.h`, `os/object.h`). It compiled small programs with `-fobjc-arc`, as `wired.go` builds, for the XPC request's object lifetimes, and ran `make test lint sec vuln` with an ad-hoc identity (clean). It found nothing that reaches the helper or changes the limit, and made one note, declined. **Handled the same day:** 81 declined (below). The rest was checked against the code and is recorded as sound, with the few details it got wrong corrected.

<!-- Item 81 starts a list of its own. -->
81. **Note: the provisioning profile's expiry is compared as a string** (`packaging/entitlements.sh:31` and `:32`; read; **declined, no change**: the review's premise is wrong). The script compares the profile's `ExpirationDate` with the current time as ISO 8601 strings in UTC.
    - **What the review said:** it took the date for an ASN.1 time decoded to midnight. It suggested checking that the date matches `T00:00:00Z`, so that a change of format fails loudly.
    - **Why that's wrong:** the profile's payload is a property list, and `ExpirationDate` is a plist `<date>`. XML plists always write one as ISO 8601 in UTC, and `plutil -extract … raw` prints it the same way: `2044-10-31T22:50:55Z` and `2044-10-31T22:49:57Z` in the two profiles (**tested**). The suggested check would refuse both. The format is fixed by the plist format, not by Apple's profile service, and the profile is the maintainer's own, downloaded from the developer account.
    - **If it ever did change:** the script could accept an expired profile. A string starting with a letter sorts after digits, so this wouldn't "fail safe" as the review said. But an app claiming entitlements its profile doesn't grant won't launch, so the release build would fail loudly at its first launch rather than quietly.

**Checked and found sound** (from the review, checked against the code):

- **The app's request to the helper** (`lsl_helper_request` in `internal/macos/wired.m`) leaks nothing and uses nothing freed.
  - Under ARC (`wired.go`'s `-fobjc-arc`), the connection, message and semaphore are Objective-C objects, released on each of the three returns: the invalid requirement, the timeout, and the answer.
  - The `__block` reply lives in the block's heap copy once XPC copies the handler, so a reply arriving after the timeout's cancel writes to live memory. The handler also holds the semaphore, so a late signal is safe.
  - The helper's `xpc.c` is plain C, with explicit `xpc_release`. Each file's ownership style is right for it.
- **a.** The 0.3.4 fix (`neverRegistered`, `helperInBundle`): a plist in the bundle only makes "not found" read as "not registered", so the setting can be offered. Registering still needs the user's approval, the helper's launch constraint and its Developer ID signature (item 67). If `bundlePath()` can't find the bundle, the helper reads as missing and the setting is greyed out.
- **c.** The confirmation chain:
  - The only path to a `set` is `applyWired` (one call site, in `prefsdialog.go`), after `ConfirmOwner`.
  - `wiredRetry` and `waitForHelper` resend only the `pendingMB` that a confirmed Save set, and the repair sends only `info`.
  - None of the control socket's commands (`status`, `start`, `restart`, `stop`, `unload`, `pause`, `resume`, `output`, `check-update`) touches the limit, and `prefs.json` never holds it.
- **d.** The helper:
  - The root check comes before it reads or applies anything.
  - `store` checks the folder's owner and write bits with `Lstat` and opens with `O_NOFOLLOW`, and `readStored` checks the bounds again before applying.
  - A `set` without an integer `mb` is refused (item 68), and a limit applied but not kept is reported as such (item 74).
  - Item 69's residual risk, a group-writable `/Library/Application Support` (which macOS doesn't ship), is unchanged.
- **e.** The requirement strings have the same clauses as the release app's designated requirement, in another order: identifier, `anchor apple generic`, the Developer ID intermediate and leaf markers, and the team. The helper's uses `<bundle id>.wired-limit`. This is item 78's deliberate choice.
- **f.** The helper's log holds timestamps, sentences, uids and limits in MB, never request payloads or anything from the preferences. Collect Diagnostics adds its last 200 lines through the same redaction as every other file. `llsl status` costs one `info` request, bounded to 3 seconds (item 72).
- Items 60, 64 and 65, `publish.sh` and `tap.sh`, the cask and item 54's clipboard are unchanged since item 79's notes, which still hold.

**Live tests:** none new; item 73 stays the open one.

## Items 82 to 84: a security review of 0.3.4 by Laguna S 2.1

From a security review by Laguna S 2.1 (2026-11-06), another of the maintainer's local models, the second after 0.3.4's release.

- **Scope:** `v0.3.2..v0.3.4`, with item 51's questions a to f as for item 81; then items 65, 64, 60 and 54, and publishing.
- **Method:**
  - it read the code;
  - it checked claims against the SDK headers;
  - a throwaway C program confirmed that the requirement strings compile and that malformed ones are refused;
  - `codesign -d -r-` confirmed the requirements match the binaries' designated requirements;
  - a test plist confirmed `entitlements.sh`'s date compare;
  - `make test lint sec vuln` was clean.
- **Result:** nothing lets another user, a web page or a hostile GitHub answer reach the helper or change the limit, and the fixes of items 66 to 72, 74 to 80 and 81 are in place.
- **Its three notes:**
  - 82 holds;
  - 83 and 84 restate items 71, 77 and 79, which the handoff had listed as settled;
  - 84 is still worth one line, since reviews keep raising it.
- **Handled:** 83 declined the same day (below); 82 and 84 fixed in 0.3.5.

<!-- Items 82 to 84 start a list of their own. -->
82. **`sendWired`'s retries can run to about 21 seconds, not 15** (Note; read, and confirmed in the code; **fixed in 0.3.5**).
    - **The problem:** `sendWired` (`cmd/llama-swap-launcher/wired.go`) retries a `set` until 15 seconds have passed, but a try that starts before then runs to its own 10-second timeout. A first try that times out at 10 seconds leaves time for a second, which ends near 21 seconds.
    - **When it happens:** only while launchd holds the request without starting the helper. A helper that isn't registered fails at once.
    - **Fix:** give each try the time left, at most 10 seconds and at least 1. The whole wait is then about 15 seconds, as the comment says, and as CLAUDE.md and done.md ("about 15 seconds for a set") already say.
    - **Fixed:** `tryWithin` gives each try what's left of the 15 seconds, at most 10 and at least 1. `TestTryWithin` checks that a try that times out, the pause and the rest stay within 15 seconds.
83. **Note: turning the limit off unregisters the helper even when `set 0` fails, leaving its stored limit** (`turnOffWired`, `cmd/llama-swap-launcher/wired.go`; read; **declined, no change**: items 71 and 77).
    - **What the review said:** if the limit is turned off while launchd can't start the helper, the app removes the helper but the stored limit stays. Registered again later, the helper applies it at startup. It suggested clearer wording, or logging it.
    - **Why it's declined:** this is item 71's documented behaviour, which item 77's retries already narrowed. The alert's text is true: an unregistered helper doesn't run, so macOS's default returns at the next restart. The helper is only registered again through a confirmed Save with a new limit, which it receives a moment after applying the old one. The README's GPU memory section already says so ("Turned off while the helper couldn't run…"), and Settings shows a stored limit that isn't in effect.
84. **A notification click's ID is cut at the first newline** (Note; read; item 79 noted it as harmless, and reviews keep raising it; **fixed in 0.3.5**).
    - **The problem:** `NextNotificationResponse` (`internal/macos/notify.go`) splits `notify.m`'s `<identifier>\n<action>` at the first `\n`. A model whose ID contains a newline, possible only as a quoted key in the user's own YAML, gets its click routed to the ID's first line, and the action is lost.
    - **At worst:** an offer to unload another model that has faulted, which the user still confirms.
    - **Fix:** split at the last newline, since the action (`default` or `unload`) never contains one.
    - **Fixed:** `parseResponse` splits at the last newline. `TestParseResponse` is the `macos` package's first test.

**Checked and found sound** (from the review, checked against the code; beyond item 81's list, which it confirmed):

- **b.** A reply arriving after the timeout's cancel reaches the handler as `XPC_ERROR_CONNECTION_INVALID`, and each request has its own reply and semaphore, so no reply is taken for another request's.
- **c.** `pendingMB` is set only when a confirmed Save starts the wait, and cleared when the wait ends or is replaced. A counter keeps an older wait from clearing a newer one.
- **Item 65:** `MatchesSelf` (`codesign.m`) checks the new copy with `kSecCSStrictValidate | kSecCSCheckAllArchitectures | kSecCSCheckNestedCode` against the running app's designated requirement, read at launch. `reopenAfterExit` passes the bundle's path to its fixed shell script as an argument, never inside the script's text.
- **Item 64:** a tampered answer can only misstate a version, as item 79 says: HTTP 200, a 1 MiB limit, drafts and pre-releases refused, and the tag parsed.
- **Item 60:** `entitlements.sh`'s compare holds for a plist `<date>` (item 81).
- **Item 54:** as item 79 says.
- **Publishing:** as item 79 says.

**Live tests:** none new; item 73 stays the open one.

## Items 85 to 87: a second security review of 0.3.4 by Qwen 3.8 Flash Next

The second pass by this model, run on a different inference engine from items 74 to 80's. It covered `v0.3.2..v0.3.4` with item 51's questions a to f, then items 65, 64, 60 and 54, publishing and the cask.

Its method:
- the code read whole, with claims checked against the SDK headers;
- `codesign --verify -R=` with `internal/wired`'s requirement strings against the installed release app and helper;
- a scratch Mach listener in the user's own launchd domain, to see which error a peer gets;
- probes of `wiredPlan`, `wiredFrom` and `update.Latest` through `go test -overlay`, without changing the tree;
- `make test lint sec vuln`, clean.

It found three things the earlier reviews hadn't, all checked against the code (2026-11-07), and none urgent. **Fixed in 0.3.5**, each with a unit test. It re-verified the earlier fixes in place. Its sound list adds three points to item 81's:
- the code seal covers the helper's plist (`CodeResources` has its `hash2`);
- XPC errors are `XPC_TYPE_ERROR`, so `wired.m`'s dictionary-first order can't confuse an error with a reply;
- a cancelled or exited client shows up in the helper as `XPC_ERROR_CONNECTION_INVALID`, as `xpc.c`'s comment says.

<!-- Items 85 to 87 start a list of their own. -->
85. **Low: a Save can send an unconfirmed `set 0` when the GPU memory box was greyed out at open but isn't at Save** (`cmd/llama-swap-launcher/wired.go`: `wiredFrom`, `wiredPlan`; tested by the review with `go test -overlay`, and read).
    - **The path:**
      - `wiredFrom` checks the form against the state when Settings opened (`wiredNow` in `prefsdialog.go`). A greyed-out box comes back as `{on: s.managed(), mb: s.storedMB}`, which is `{on: true, mb: 0}` when the helper is registered with nothing stored.
      - `applyWired` plans against a fresh read. If that's usable, and the helper isn't running, `wiredPlan`'s retry case (`want.on && s.pendingMB == want.mb && !s.running`) matches on 0 == 0.
      - `wiredRetry` skips `ConfirmOwner`, since it's meant only for a limit a Save already confirmed. `setWired(0, …)` then registers or repairs the helper and sends `set 0`, or waits for approval and opens Login Items.
    - **How likely:** only if `iogpu.wired_limit_mb` can't be read when Settings opens and can at Save. The other reasons the box is greyed out (a small Mac, an ad-hoc build) don't change while the dialog is open, and nothing a user or another program can do makes the sysctl unreadable.
    - **At worst:** it returns the limit to macOS's default, possibly another LaunchDaemon's limit, without the confirmation every change should have. It can't raise the limit: a non-zero `want.mb` never matches `pendingMB`'s 0, and goes to `wiredSet`, which confirms. The review rated it Medium for breaking that rule; Low, since nothing can arrange it.
    - **Fix, both parts:**
      - a greyed-out box means the limit is left as it is, so `wiredFrom` should return a want that `wiredPlan` turns into `wiredNothing` (a `keep` field), rather than one re-planned against a newer state;
      - the retry case should require `s.pendingMB != 0`, since a wait only starts after a confirmed Save set a non-zero value.
      - Add `wired_test.go` rows for both.
    - **Fixed:** both parts. `wiredFrom` returns `wiredWant{keep: true}` for a greyed-out box, which `wiredPlan` turns into nothing, and the retry case needs a non-zero `pendingMB`. `TestWiredPlan` has a row for each.

86. **Low: a hostile answer to the update check puts up to 1 MiB of its own text in an alert, `launcher.log` and `update.json`** (`internal/update/update.go`, `Latest`; tested by the review with an overlay probe, and read).
    - **The path:** a tag that isn't a version is echoed whole: `fmt.Errorf("the latest release's tag, %q, isn't a version", release.Tag)`, bounded only by the body's 1 MiB limit. The error reaches:
      - Check for Updates…'s alert ("Couldn't check for updates");
      - `launcher.log`;
      - `update.json`'s `failed`;
      - the diagnostics summary.
    - **What it can't do:** `%q` escapes control characters and newlines, so it can't forge log lines (the review said the alert and log don't escape; they get the quoted form). What a hostile answer controls is length and printable text in an alert, such as instructions to run something. Go's own decode errors don't echo values (the review checked).
    - **Who could send one:** GitHub itself, or a TLS interception the Mac trusts. Item 79's "a hostile answer can name no host or path" still holds: `ReleaseURL` is built from the parsed version.
    - **Fix:** bound the echo (`%.40q`, which truncates before quoting), so a mis-tagged release stays recognisable. Any future error built from an answer's field should do the same.
    - **Fixed:** `%.40q`. `TestLatest` sends a 500 KB tag and gets a short error.

87. **Note: `llsl`'s `plistBundleID` reads its `Info.plist` without a size limit** (`cmd/llsl/bundle.go`; read).
    - **The problem:** `update.PlistString` wraps its XML decoder in `io.LimitReader(f, 1<<20)`, and this one doesn't.
    - **Why it's minor:** the file is in the bundle `llsl` runs from, so anything that can grow it can replace `llsl` too. This is consistency, not defence.
    - **Fix:** the same `LimitReader`. `llsl` doesn't import `internal/update` (which would bring in `net/http`), so the two readers stay separate.
    - **Fixed:** the `LimitReader`. `TestPlistBundleID` checks that a key past the first MiB isn't read.

## Items 88 and 89

Two changes the maintainer asked for after 0.3.4, from using it (2026-11-07), built for 0.3.5.

88. **Fetch Models removes what the peer no longer serves, and models added by hand are kept apart, as `customModels`** (the maintainer, 2026-11-07; decided the same day; **built 2026-11-08 and verified hands-on; released in 0.3.5**).
    - **The problem:**
      - Fetch Models only adds. A model the peer has dropped stays ticked, llama-swap keeps offering it, and requests for it fail at the peer. Today the only way to remove it is to untick it by hand.
      - Fetch can't remove it safely, because a peer's `models` mixes the models the peer listed with ones typed into Add, and nothing says which is which. Typed models include llama-swap's `unlisted: true` models, aliases, and models from providers whose `/v1/models` is incomplete.
    - **Decided:**
      - **The new list:** each peer in `prefs.json` gets `customModels` beside `models`: the models typed into Add. Like `disabled`, it's only written when it isn't empty. `models` keeps its shape and meaning, the peer's own models. The maintainer's reasons: it's the easiest change, and going back to an older version, which rejects keys it doesn't know, means deleting one key rather than editing a list.
      - **llama-swap's config** (`peers.yaml`) gets both lists. A model in both (only possible through a hand edit) is refused when the preferences load, naming it, as a model listed twice in one list already was (changed from "kept once, as custom" while building it, for consistency). Save's "tick at least one model" counts both lists.
      - **Fetch:**
        - it adds new models to `models` unticked, as now, and removes any in `models` that the peer no longer lists, ticked or not;
        - it never touches `customModels`;
        - the status line names every model it removed, and Cancel undoes the Fetch along with the rest of the dialog;
        - a Fetch that fails, or comes back with no models, removes nothing, so a peer answering in the middle of a reload can't wipe the ticks.
      - **Add** puts a new model in `customModels`, ticked; a model the peer already lists is just ticked, as now. A custom model the peer later lists stays custom. Unticking a model removes it at Save, as it does for any model.
      - **The model table** gets a third column, right-aligned, in secondary grey: `custom` on custom rows and blank on the peer's, with a tooltip saying what it means.
    - **Upgrading:**
      - Models added by hand before this version are in `models`, so a Fetch treats them as the peer's, and removes any the peer doesn't list.
      - The status line names them. Cancel brings them back, and so does adding them again with Add, which makes them custom.
      - The changelog says so.
    - **With it:**
      - **README:** step 3 of the Peers steps, and the `peers` row of the preferences table.
      - **Go tests:** for the load-time merge, the config written, and the dialog's split into the two lists.
      - **The dialog test program:** for Fetch's merge, with a stand-in for `lsl_fetch_peer_models`.
      - **The new column** follows CLAUDE.md's table notes: `NSTableCellView` cells, styled in place.
    - **Built:** as decided. Fetch names up to three removed models, then how many more ("Removed 3 it no longer serves: a, b, c."), and says "It serves no models, so none were removed." for an empty answer; "It serves 1 model" is singular now. Only the ID's column takes up a change of width (uniform autoresizing, the other two fixed).
    - **Tested:**
      - **Go tests:** the checks (custom only, one in both lists, twice, unusable), `customModels` left out of the JSON when empty, the form round trip, and `peers.yaml` listing a custom model after the peer's own.
      - **A test program on the real dialog,** with a stand-in for `lsl_fetch_peer_models`:
        - both lists shown sorted, custom marked and right-aligned with its tooltip;
        - a Fetch removing one model, naming it, and adding one unticked;
        - an empty and a failed Fetch removing nothing;
        - Add marking a new model custom, and only ticking one listed;
        - three named of many;
        - Save returning the lists apart;
        - rendered to PNGs, with no lost-view warning in its log.
    - **Verified hands-on (2026-11-08, the dev build, a real peer):**
      - a Fetch removed a model the peer no longer served and named it ("It serves 31 models; 27 new, unticked. Removed 1 it no longer serves: …");
      - `test-custom`, added with Add, was marked custom, survived a Fetch, was saved as `customModels` and written to `peers.yaml`, and was still marked when Settings reopened;
      - unticked and saved, it left no `customModels` key in `prefs.json`.

89. **A config reload flashes "llama-swap isn't responding"** (the maintainer, 2026-11-07; found with the release app, diagnosed from its log the same day; **fixed 2026-11-08 and verified hands-on; released in 0.3.5**).
    - **Seen:** after a Save that changed a peer's models, a notification started, often with its sound, and vanished before it could be read, with no explanation.
    - **The cause:**
      - With Watch config on, such a Save only rewrites the files in the config folder (`UpdateConfigFiles`), and llama-swap reloads them itself ("updated the files in llama-swap's config folder; llama-swap reloads them itself").
      - The reload closes every `/api/events` stream, the app's included. `streamEvents` marks the monitor disconnected the moment its stream ends, and `Run` reconnects 250 ms later.
      - Meanwhile `Healthy` (connected and `/health` OK) is false while `WasHealthy` is true. `describe` calls that "not responding", and `watchNotices` posts that notice at once. It's time-sensitive, so it breaks through a Focus with its sound.
      - A moment later the stream is back, the problem has ended, and the notice is removed.
    - **Not affected:**
      - A real restart: the supervisor goes to Stopping, and the new process gets a new monitor, which reads "starting".
      - The 401 on `/api/version` just after the reload: that's `probeOpen`, asking without a key on purpose to learn whether keys are required.
    - **Affected too:** any reload, including the user's own config edits with Watch config on, and any other brief drop of the stream.
    - **Fix:**
      - **A grace period:** a standing notice for a condition that can pass in a moment ("not responding", and "can't follow llama-swap") is posted only once the condition has lasted a grace period, about 10 seconds, and is still removed as soon as it ends. `watchNotices` notes when each first appeared, and wakes itself when the grace runs out, since a condition that just lasts sends no change.
      - **Immediate as before:** llama-swap failing and a GPU fault, which are definite when they happen.
      - **What that buys:** a real hang still gets its time-sensitive notice, 10 seconds later than now (hang detection already takes up to the health-check interval plus 3 s), and its text ("stopped answering the app's health checks") is then true.
      - **Tests:** Go tests of the decisions with a stand-in clock: a condition shorter than the grace posts nothing; a longer one posts once, and is removed when it ends.
    - **The menu** shows the same 250 ms of "not responding", with the red arrow, but too briefly to see. If it ever shows, the same grace could apply there.
    - **Built:** as planned. `notice.grace` marks the two notices, `noticeGrace` is 10 seconds, and `due()` decides, keeping when each graced notice was first wanted. `watchNotices` sets a timer for the first one still waiting. The README's Notifications section says so.
    - **Tested:** `TestDue`, with a stand-in clock: a reload's quarter second posts nothing; a hang is held back, then posted at 10 seconds, counted from when it began; a failure is posted at once, beside a problem still in its grace. `TestStandingNotices` checks which notices are marked grace.
    - **Verified hands-on (2026-11-08, the dev build):**
      - two Saves that changed a peer's models made llama-swap reload (the log shows the event stream closing each time), and posted no notification;
      - llama-swap frozen with `kill -STOP`: the app marked it not responding at its next health check (36 s), and the notification appeared about 10 seconds later, with its sound;
      - resumed with `kill -CONT`, it was ready at the following check (35 s), and the notification went away.

## Item 90

90. **What `brew uninstall` without `--zap` leaves of the helper** (from item 73, 2026-11-08; the second security review's live test, item 79; **checked 2026-11-10** on the Mac with the limit at 232 GB; the README's advice changed, nothing else). With the limit on, after `brew uninstall` without `--zap`: what `launchctl print system/<label>` and the system log show for the helper's job, and that nothing is applied at the next boot once the stored file is gone. The cask's caveats say to untick the limit first; this checks what happens when someone doesn't.
    - **Checked (2026-11-10), with the release app 0.3.6 and the limit at 232 GB, the helper running since boot:**
      - **`brew uninstall` without `--zap`:** Homebrew sent the app SIGTERM and removed it. The helper kept running from memory, launchd still had its job, and the limit stayed at 232 GB until the reboot. About a minute after the uninstall, Background Task Management's garbage collector removed the helper's daemon record by itself (`gc … removing … name=wired-limit, type=daemon`).
      - **System Settings** kept both entries, Open at Login and Allow in the Background (switched on, "Not running in background"), with blank icons.
      - **After a reboot:** launchd had no job ("Could not find service"), with no attempt to start it and no error. Nothing applied the stored limit, so it was macOS's default again. The stored file stayed, as only `--zap` removes it.
      - **`brew install` again:** before the first open, still no job and no helper. The first open asked the usual first-open question, then for notifications and for Local Network access again: macOS had forgotten both when the app was deleted. The entries got their icon back. The Tweaks box came up unticked.
      - **Another reboot, without touching Settings:** still no job, no helper, the limit at macOS's default. The leftover registration never brings the helper back; only a confirmed Save does.
      - **Turned on again:** the Save's confirmation, then macOS asked again to allow the helper in the background, with an administrator's password, as on a fresh install. Unticking and ticking again keeps that approval; an uninstall doesn't, since Background Task Management dropped the helper's record. The helper then applied the stored 232 GB and set the 232 GB saved.
    - **So** forgetting to untick before uninstalling is harmless. The README's "If you forgot, install the app again, untick, Save, then uninstall" was wrong (after a reinstall there's nothing to untick), and now says so; the cask's caveat says the same and changes with the next tap update.
    - **Found with it:** the default the app shows with the limit at 0, Metal's figure, may not be macOS's default (item 92).

## Item 91

91. **Wait at launch for llama-swap's files** (the maintainer, 2026-11-10; decided the same day; **released in 0.3.6, confirmed on the Mac with the pool the same day**). On a Mac whose llama-swap, config and models are on a ZFS pool imported after login (15 to 20 seconds), the app opened first: its validation found no binary, it showed "Can't start llama-swap" in an alert, and left llama-swap stopped until someone clicked Start.
    - **Decided** (from a suggestion the maintainer brought, adapted):
      - At launch, the app waits for the files the preferences name: the binary (unless the app finds it itself), the config, and the user's own config folder. The binary itself is the marker file, so a bare mountpoint can't fool it.
      - It checks once a second for up to 5 minutes.
      - Meanwhile the state is `waiting for its files`, a new one, naming the missing path in the menu and in `llsl status`, with a busy arrow. Stop ends the wait, and `llsl start` waits along with it. After the timeout it fails, naming the path, as "llama-swap couldn't start".
      - Only an opening waits (launch at login and the restart into an update included); a Start from the menu fails at once.
      - No list of extra paths, and no Start Anyway: both only matter for models on another disk than the binary and config, which nobody has yet.
    - **Built:** `supervisor.AwaitFiles` and the `Pending` state; `startAtLaunch` and `launchFiles` in the app.
    - **Tested:** Go tests, five cases under the race detector, run 100 times (all there, appearing, a timeout, Stop, Start taking over), and the files waited for, a fresh install included (it names no binary or config, so it never waits). README and CHANGELOG say so.
    - **Verified with the dev build (2026-11-10):** with its binary moved aside, the app showed `waiting for its files`, naming it, and a `llsl start -wait` waited along. When the binary came back 22 seconds later, the app started llama-swap within a second; it was ready 2 seconds after, and the `llsl` call exited 0.
    - **Confirmed (2026-11-10)** on the Mac whose llama-swap, config and models are on a ZFS pool: after `brew upgrade` to 0.3.6 and a reboot, the menu showed "waiting for its files" after login, the pool's volumes mounted 10 to 15 seconds later, and llama-swap started by itself, with no alert and nothing to click.

## Item 92

92. **Don't show Metal's figure as macOS's default** (the maintainer, 2026-11-10; found with item 90's check; **done 2026-11-28, released in 0.3.7**).
    - **The problem:** with the limit at 0, Settings → Tweaks and `llsl status` say "macOS's default, about N GB". N is Metal's `recommendedMaxWorkingSetSize`, read at launch. On the Mac with 256 GB it said about 240 GB, which the maintainer doubts is the real default wired limit; on the development Mac it said 79626 MB of 96 GB (81%). The two don't fit one rule, and nothing exposes the true default: `sysctl iogpu` only shows the 0. Metal's figure is its estimate of what the GPU can use without hurting performance; it follows a limit once one is set, but at 0 nothing says it equals the kernel's default.
    - **It decides nothing:** the suggestion is the Mac's memory less a reserve. It only shows in the Tweaks line, in `llsl status`, in the JSON's `defaultMB` and in the diagnostics.
    - **Decided (the maintainer):** drop it. "It doesn't buy anything keeping it there other than a number that may or may not be valid. The number we set, we absolutely can display." So: "Now macOS's default." in Tweaks, "macOS's default" in `llsl status`, no `defaultMB` in the JSON (the README's field list follows, and the changelog says so), and none in the diagnostics. Remove `noteDefault`, `GPUWorkingSetMB` and the Metal framework, if nothing else uses them.
    - **Done:** as decided. `noteDefault`, `GPUWorkingSetMB`, the Objective-C that read Metal, and the Metal framework are gone; Tweaks says "Now macOS's default.", `llsl status` "macOS's default (the Mac has N GB)", and `gpuMemory.defaultMB` is gone from the JSON (the README and changelog say so). Tested: the tests that showed the figure now expect none; on the development Mac, `llsl status` says "macOS's default (the Mac has 96 GB)".

## Item 96

For 0.3.8: per-key access through llama-swap v281's auth hooks, with v282's hashed keys.

96. **API keys with limited access, through llama-swap's `authFile`** (the maintainer, 2026-12-11; **built 2026-12-12, verified hands-on the same day, released in 0.3.8**): v281's `authFile` with the keys themselves, and v282's with their hashes, from the maintainer's llama-swap pull request #1449.
    - **What llama-swap has** (read in v281's guide, `docs/kb/guides/api-integration/api-keys-and-auth.md`, and its source, 2026-12-11; v282's hashed keys, 2026-12-12):
      - **`auth:`,** a list of hooks run in order until one allows the request: `apiKeys` (every key gets `root`, which is everything; the top-level `apiKeys` is shorthand for this hook), `authFile`, and `allow` (everything, and only last). `apiKeys` and `auth` can't both be set.
      - **An `authFile`** (at an absolute `path`) lists `roles` and `keys`, each key with a name, the key and its grants: `root`; `operator` (the web UI, `/api/*`, the logs, `/metrics`, `/running`); `inference` and `upstream`, which reach only the models a `model: <pattern>` grant matches (`**` for all of them; a peer's as `<peer>/<model>`). The logs name the key, never show it.
      - **It's re-read** on requests, at most every 2 seconds, by its path, and parsed again only when a SHA-256 of its contents changed (`hook_authfile.go`). So keys come and go without a reload, and a file replaced by a rename is seen, at the first request after the change. Invalid at start, llama-swap doesn't start; invalid while running, every key in it is refused, and the hooks after it still run.
      - **Hashed keys (v282):** a key's `key` takes a prefix: `sha256:` and the key's SHA-256 in 64 hex digits, either case; `plain:` or none for the key itself; any other prefix makes the file invalid, and so does a `sha256:` that isn't 64 hex digits, or is the hash of nothing or of a line ending alone. A key with a colon must be written `plain:<key>`, or the part before the colon is read as a prefix.
      - **`-validate` doesn't read the authFile** (v281 to v284; it does from v285, the maintainer's #1453, merged 2026-12-18, which `TestValidateAuthFileReal` checks the app's staging against): it only loads the config, and the hooks, which read the file, are built when the server starts. So it passes a config whose authFile is missing or invalid, which llama-swap then refuses to start with, and a Restart with the user's own authFile stops the running llama-swap before finding out. The maintainer's fix is llama-swap pull request #1453 (2026-12-12): `runValidate` builds the hooks too (`auth.NewHooks` with no logger; the `authFile` hook reads and checks the file when built, starts no goroutine, and never quotes a key), and a failure is exit 1 with startup's wording, "building auth hooks: …", which Start and Restart show as they show any refusal. Once a release has it, the app relies on `-validate` for a user's own authFile from that version on; it checks the file it writes itself either way, for v281 and v282.
    - **Hashes or the keys themselves** (decided by the maintainer, 2026-12-11):
      - **With v282 and later, hashes:** the app writes `sha256:` and the lowercase hex of `sha256.Sum256` of the key, so no file holds a key, as with `apiKeys` today (item 14), and a copy of it gives no access. Always, with no checkbox (decided 2026-12-12, below).
      - **With v281, the keys themselves:** its file takes no hashes, and no `${env.…}`. The app supports it anyway: `0600`, in the managed folder only the user can open, with Settings saying the keys are in it. Copies are the risk (a backup, a config repository, a pasted issue), not the Mac's other users.
      - **Nothing else differs,** so writing an entry is the one place they change. Hashing keeps the keys secret, not the file unchanged: whoever can write it can add a key of their own with `root`, as they could edit the config today.
      - **Telling which llama-swap it is:** since `-validate` doesn't read the file, no probe file shows whether llama-swap reads hashes, and one that doesn't takes `sha256:…` as a plain key: the file is valid, and every hashed key is refused without a word. So it goes by the version number. The maintainer's patched builds report `v282-N-g…`, which the app reads as 282 (checked 2026-12-12). A check once llama-swap is ready, that one of the file's keys is accepted (the app has them all in the keychain), as item 27's probe checks the keys, would also catch a llama-swap swapped for an older one: worth it if it's cheap.
      - The maintainer keeps their own configs, written by hand, until it's proved.
    - **Decided by the maintainer, 2026-12-12, starting the build:**
      - **An API Keys tab of its own:** the keys move off Secrets, with Require these keys and The app uses; the selected key's access shows below the table, as the Peers tab shows the selected peer. Secrets keeps the secret environment variables.
      - **Everything, or ticked parts:** a key has everything (`root`), or any of the web UI and management (`operator`), models through the API (`inference`) and model servers directly (`upstream`), with the models it may use as patterns (`**` for all). Each key's grants are written on it; no roles.
      - **Always hashes on v282 and later,** no checkbox: nothing there is better off with the keys on disk, and the app keeps them in the keychain for Show and Copy. On v281, the keys themselves, and only while a key has limited access; with every key having everything, `apiKeys` from the environment as today. Older, `apiKeys` as today, with access greyed out.
    - **Built** (2026-12-12): `cmd/llama-swap-launcher/authfile.go` (the key modes, the file, the environment's keys, `explainInvalid`), the supervisor's `AuthFile` (written before the config files that use it and emptied after them once they don't, staged for `-validate`, `UpdateAuthFile` for live changes), the `apiKeyAccess` preference (`internal/prefs/access.go`), `health.AuthFileVersion` and `HashedKeysVersion`, the API Keys tab (`prefs.m`), and Collect Diagnostics' copy of the file with every key and hash left out. Not built: the check after start that a key in the file is accepted.
    - **Verified:**
      - **Tests:** unit tests for the modes, the file (the SHA-256 test vector), what needs a restart, the preference's checks, and the supervisor's order and staging; `TestManagedAuthFileReal` against v282: the app's key through its own hook, a key with everything from the file, a limited key listing only its `qwen*` model and refused `/running` (403), unknown and missing keys refused (401), a key added and access changed applied within seconds with no restart, and a broken file refusing its keys while the app's still works. v281's keys-as-they-are untested, with no v281 at hand.
      - **The dialog:** a test program opening the real dialog in its own window, drawing the tab: it fits under the Peers tab's height, so the window keeps its size (663 × 839); limiting and unlimiting update the Access column in place, with no lost-view warnings; Save returns each key's access; the greyed-out states and hints for the app's key, v281, v280 and an unknown version.
      - **Hands-on** (the maintainer, the dev app with their patched v282): the tab looks right; `auth.yaml` is `0600` beside `llama-swap.d` with `LLSL_CLAUDE` as `root` and a `sha256:` hash, the same hash the maintainer's own authFile has for that key (`printf %s "$KEY" | shasum -a 256`); `api-keys.yaml` has the two hooks with the quoted path; and of the two keys, only `LLSL_AUTH` is in the running llama-swap's environment.
      - **Fixed in 0.3.9** (2026-12-17): a key with everything was written as `root`, which llama-swap removed after v284 (its pull request #1497), so on the maintainer's build of `main` llama-swap refused the file and didn't start. Full access is now the list of grants llama-swap itself uses (`operator`, `inference`, `upstream`, `model: "**"`, and from v284 `allowHeaderFlag: "*"`; `fullAccess`), checked against v284, a build of `main` and the maintainer's patched build.
      - **Fixed for 0.3.10** (2026-12-17, found by the maintainer on the development Mac after a reboot): the app read llama-swap's version once as it started it, with a 5-second limit, and dropped it silently on failure; the first run after the reboot took longer, so the version was unknown, the app gave llama-swap every key as `apiKeys` (`keysEnv`), and a limited key had everything until the next start, while About lacked llama-swap's version and Settings said it couldn't tell. Now: `supervisor.ReadVersion` tries again for 30 seconds and the failure is logged; a limited key the app manages is never given as `apiKeys` (`leftOutKey`): left out, and refused, below v281 or with the version unknown; and the monitor asks the running llama-swap's `/api/version`, which `supervisor.SetVersion` fills in, logging when a restart would give the keys their limits.
      - **Not covered:** after `brew upgrade` from v281, a llama-swap that crashes restarts (the supervisor's own restart) with the file written for v281; a key with a colon, possible only if pasted, then makes it invalid for v282 until the app's next start rewrites it. The app's own key keeps working meanwhile.
      - **Before the release:** `settings-keys.png` is new (the README shows it; `docs/screenshots.md` says how). `settings-secrets.png` was dropped from the README at first, and put back after the release at the maintainer's word (2026-12-12): the tab changed, so it's worth showing as it is now.
    - **Found starting the build (2026-12-12):**
      - **The file goes beside the managed folder, not in it:** `auth.yaml` in the app's Application Support folder. In `llama-swap.d`, a watching llama-swap would reload its whole config at every key change, unloading every model; beside it, llama-swap re-reads it by itself.
      - **Only the app's own key stays in llama-swap's environment,** so adding, removing or changing any other key, or its access, rewrites the file with no restart and no reload. Changing which key the app uses still restarts.
      - **`plain:` is never needed:** v282 and later get hashes, and v281 doesn't read prefixes. The file is rewritten at every start, from the version starting.
      - **Live changes follow the running llama-swap's version, not the binary's:** after `brew upgrade` and before a restart, a running v281 would take `sha256:` entries as plain keys and refuse them all.
    - **In the app:**
      - **Each API key gets its access:** everything, as today, or limited: whether it reaches the web UI and `/api/*`, and which models it may use. The key the app uses keeps everything, since it reads the events and logs, and unloads and pauses.
      - **The app writes `auth:` in the managed folder,** in place of `apiKeys:`: an `authFile` hook reading `auth.yaml` beside it (`0600`), then an `apiKeys` hook with the app's own key from the environment, as llama-swap's guide suggests, so the app keeps working if the file is broken.
      - **No restart for keys:** a Save that changes only keys or their access rewrites the file, which llama-swap picks up itself. Today a new key needs a restart, since llama-swap reads its environment only at start; only the app's own key would stay there.
      - **Version gate:** a llama-swap older than v281 ignores `auth` (unknown keys are ignored, item 34) and would run with no keys at all: write `auth` only for v281 and later, and `apiKeys` as today otherwise, with per-key access greyed out and a hint. Item 27's probe would catch it anyway. Hashes only for v282 and later, as the running llama-swap's version says.
      - **The app checks the file it writes:** since `-validate` doesn't read it, Start and Restart can't catch a bad one, and llama-swap won't start with it. Build it from the settings each time, checked in Go to llama-swap's rules (names, unique keys, every role defined, every key with a grant), so a hand edit to it doesn't last.
      - **A user's own `apiKeys` or `auth`:** llama-swap refuses both set, and joins `auth` lists from several files in filename order (`-config-dir`). Built: Start and Restart add to llama-swap's refusal ("apiKeys and auth cannot both be set") to keep the keys in one place, moving those in llama-swap's config to the API Keys tab (`explainInvalid`; checked against v282).
      - **Collect Diagnostics:** leaves the file's keys out, hashes included.

## Milestone 7 results (2026-11-06)

The Homebrew cask, from our own tap: the plans are in CLAUDE.md, "Signing, notarization, distribution". From our own tap only, with no submission to Homebrew's own repository, so installs and upgrades are managed by `brew`. **Done before 0.3.3's release** (the maintainer, 2026-11-01 and 2026-11-03), so that release tested `make publish` updating the cask in the tap, made public that day; its real tests were 0.3.3's and 0.3.4's upgrades (below).

- **The cask uses the zip** (the maintainer, 2026-11-04). The DMG comes later, as an optional download beside the zip, and the cask stays on the zip if it works well (it does, below).
- **0.3.2's cask is in the tap** (2026-11-04), written by hand: `Casks/llama-swap-launcher.rb` in `alron/homebrew-llama-swap-mac-launcher`, still private, with a README. Token `llama-swap-launcher`, so `brew install --cask alron/llama-swap-mac-launcher/llama-swap-launcher`. It has `depends_on arch: :arm64` and `macos: :sequoia`, `livecheck` from GitHub's latest release, `binary` for `llsl`, `zap` for the support folder, logs and preferences file, and caveats that llama-swap isn't included and that an upgrade quits the app. `brew style` is clean, and so is `brew audit --cask --online --strict` once the maintainer trusted it.
- **Found in Homebrew 7.0.12** (read in its source, 2026-11-04):
  - **Zips are unpacked with `unzip`**, as `check-zip.sh` does (item 23), unless they hold `__MACOSX` or `._` entries, when `ditto` is used; ours have none.
  - **The old cask in an upgrade is the copy Homebrew kept at install,** so each version's cask decides how the upgrade after it quits the app.
  - **Flight blocks are deprecated** (`preflight do … end`, with a warning now) for declarative `*_steps` (`run`, `terminate_process`, `touch`, path guards), which **run in a sandbox**: Unix sockets are always denied (`(deny network-outbound (to unix-socket))`, network access or not), and so are opening apps (`lsopen`) and Apple Events; the home folder can't be read and `HOME` is a temporary folder. So a cask can't run `llsl` (it finds the control socket through `HOME`, and couldn't connect anyway) and can't reopen the app. Signals are allowed.
  - **`uninstall quit:`** quits through Apple Events, which needs Automation access for the terminal, and is the only way Homebrew reopens an app after an upgrade.
  - **`uninstall signal:`** runs in `brew` itself, outside the sandbox: it finds the app's process by bundle ID in `launchctl list` (the dev build's longer ID doesn't match), signals it, waits 3 seconds and carries on. It's skipped in an upgrade unless the cask says `on_upgrade: :signal`. The app takes SIGTERM as Quit, stopping llama-swap first ([main.go](../cmd/llama-swap-launcher/main.go)), which can take up to 20 seconds.
  - **`--adopt`** keeps an app already in place, unmoved and unquarantined, when its Info.plist's two versions match the cask's: how a zip install of the same version moves to Homebrew without a restart.
  - **Every download is quarantined,** `file://` included, with no way to skip it. Running anything inside an app that isn't notarized then trips Gatekeeper, as the stand-in below did once, with a dialog. The release is notarized, so a cask install gets macOS's one-time "downloaded from the Internet" check.
  - **A tap that isn't Homebrew's needs `brew trust`** before Homebrew loads its casks; the tap's README says so.
- **Tested with a stand-in** (2026-11-04): an app with its own bundle ID whose SIGTERM handler takes 8 seconds, two versions zipped as a release is, and a test cask made from the real one by substitution (token, version, checksum, `file://` URL, app name, bundle ID, and the `llsl` link renamed), through a temporary local tap, into a scratch Applications folder:
  - install: unpacked, the app moved, `llsl` linked and run;
  - upgrade while running: SIGTERM, Homebrew carried on after 3 seconds, the new version installed and the old bundle purged while the old copy was still quitting; it exited 5 seconds later;
  - uninstall while running: SIGTERM, then everything removed;
  - afterwards the test tap untapped and nothing left in the Caskroom; the maintainer's running release app untouched throughout.
- **Decided by the maintainer** (2026-11-04):
  - **The cask quits the app with `uninstall signal:`,** SIGTERM by bundle ID, so uninstalling never leaves it running without its files; 0.3.2's cask also does it on upgrade (`on_upgrade: :signal`), so the 0.3.2 → 0.3.3 upgrade quits it, and it's opened again by hand, once.
  - **The app restarts itself after an upgrade** (item 65), rather than the cask reopening it. From 0.3.3, the cask drops `on_upgrade: :signal`: the upgrade replaces the running app's bundle, and the app restarts into the new version.
  - **`llsl quit` is set aside:** a cask can't run it, which was its reason.
- **Built for 0.3.3** (2026-11-05):
  - **`make publish` updates the tap** (`packaging/tap.sh`, also `make tap` on its own; the clone is `TAP`, `../homebrew-llama-swap-mac-launcher` by default): after the release is created, it sets the cask's version and SHA-256, commits as the noreply address and pushes. First it checks the clone's origin is the tap, its commits use the noreply address (its global one would leak), it's on `main`, clean and not behind GitHub, the release's zip on GitHub has this zip's SHA-256 (the cask's URL names the tag), and the change is those two lines alone, passing `brew style`. `DRY_RUN=1` shows the change and any commits waiting in the tap, and puts the cask back. The personal-details check can't live in a public script; a version-and-hash change can't carry those details anyway. Tested: a dry run against the real tap for 0.3.2 (every check passed, nothing to change); the whole run against a scratch copy of the tap, pushing to a scratch remote (one commit, as the noreply address, two lines); refused for another commit address, uncommitted changes, and a zip that isn't GitHub's.
  - **The tap's 0.3.3 change, committed in the tap but not pushed:** the cask no longer quits the app on upgrade (item 65 restarts it), only on uninstall, and its caveats and README say how upgrades go, from 0.3.2 too. It must reach GitHub with the 0.3.3 bump, which `make publish` pushes with it, not before: installs of 0.3.2 need the cask that quits it.
  - **The README's With Homebrew section**, under Installing, with `brew trust` (and item 65's Settings link to it).
  - **Telling a copy Homebrew manages** (items 64 and 65): `update.HomebrewManaged`, a link in `Caskroom/llama-swap-launcher/<version>/` that resolves to the app's own bundle; true for the maintainer's adopted copy.
  - **The tap made public** (2026-11-06), by the maintainer, ahead of 0.3.3's release: issues, projects, wiki, Actions, releases and packages off; a description, the project as its homepage, and topics; a LICENSE (MIT) and a README section sending problems to the project's issues and vulnerabilities to its SECURITY.md (committed in the clone, pushed with 0.3.3's bump). Then, as on the main repository: a ruleset on `main` (no deletion, no force pushes, no bypass), secret scanning and push protection, and private vulnerability reporting. An anonymous clone, as `brew tap` makes, works.
  - **Item 51's helper** (2026-11-05): no `uninstall launchctl:` or `uninstall delete:`, which also run on upgrade (only `signal:` is skipped there), so they'd unload the helper or erase its limit at every `brew upgrade`. Its root files are under `zap delete:`, and the caveats say to untick the limit before uninstalling; committed in the tap's clone, to be pushed with 0.3.3's bump.
- **The real tests** (2026-11-06):
  - **From 0.3.2 to 0.3.3:** the maintainer's own 0.3.2 was the cask's (2026-11-04: `brew trust --cask`, then `brew install --cask --adopt`, which kept the running app in place, untouched, and linked `llsl`). `brew upgrade` quit it, as 0.3.2's cask still does, installed 0.3.3, and it was opened by hand once; no Gatekeeper prompt.
  - **From 0.3.3 to 0.3.4,** the first upgrade where the app restarts itself (item 65): `brew upgrade` (after a `brew update`, since Homebrew's automatic update fetched only its own API data, not the tap) installed 0.3.4 without quitting the app; 10 seconds later it noticed, 20 seconds after that it stopped llama-swap and restarted into 0.3.4, which started llama-swap again; no Gatekeeper prompt, the old copy's approval passed on as expected. Run from VS Code, Homebrew was first blocked by macOS's App Management protection (an app changing another app's bundle) until the maintainer allowed it there; from a terminal that has it, as most do, nothing to do.
  - **A fresh install** (2026-11-06), on another of the maintainer's Macs, where an older copy from the zip had to go to the Trash first (`--adopt` takes over only the same version): macOS asked its one-time question for an app downloaded from the internet, noting Apple had checked it, as it does for any quarantined download opened the first time; upgrades inherit the approval and don't ask. Both READMEs now say so.
  - **`make publish` updated the tap** both times: the cask's version and SHA-256, and for 0.3.3 the three commits waiting in the clone, and anyone's anonymous fetch of the cask saw each new version.

## Milestone 0 results (2026-09-28)

Test app: `spike/localnet/` (removed 2026-10-18; in Git history up to dad4e08), Developer ID-signed under the `.dev` bundle ID, launched with `open` from tmux, connecting to the LAN peer.

- **The app's permission covers its children.** The first LAN connection came from a child (`nc`). The prompt named "Llama Swap Launcher Dev" and showed our `NSLocalNetworkUsageDescription`. Until Allow, children got "no route to host"; after it, everything got through: `nc`, a Go child and its `nc` grandchild, and llama-swap proxying a real completion from the peer through its `peers:` entry.
- **The permission survives a rebuild.** A new build under the same bundle ID got no prompt and reached everything.
- **A newly built binary's first connection can fail once.** After the rebuild, the new binary's first connection got "no route to host" and worked 3 seconds later. Unchanged binaries got through at once. Expect the same once after a llama-swap upgrade.
- **Running the executable directly from tmux also worked**, children included, although third-party binaries are otherwise blocked in that tmux. macOS applied the app's permission anyway. This is undocumented, so `llsl` still launches the app with `open -b`.
- **`open` passes on the caller's environment.** llama-swap found `mactop` on `PATH` when the app was launched with `open`. See Supervisor → Child environment.
- **Little Snitch prompts separately** for llama-swap's connection and holds it while the prompt is up, so the first request timed out rather than failing.

## Milestone 1 results (2026-09-28)

Hands-on test of the dev app with the maintainer's real config:

- **Launch:** both `make run` (`open` from a shell) and a Finder double-click work. llama-swap was found automatically, and the built PATH resolved `llama-server` and `mactop` even from Finder, where the app gets launchd's bare environment.
- **LAN:** from tmux, a request for a peer model (`peer/model`) through `127.0.0.1:8080` reached the peer with no prompt. The permission carried over from milestone 0's `.dev` build.
- **Crash:** after `kill -9` of llama-swap with a model loaded, the supervisor stopped the orphaned `llama-server` and `mactop` with SIGTERM (they had exited within 3 s), then restarted llama-swap after 1 s. No duplicate model server.
- **Stop and Quit** with a model loaded: llama-swap exited 0 after SIGTERM and stopped its own `llama-server`; nothing was left running.

## Milestone 2 results (2026-09-28)

Hands-on test of the dev app with the real config:

- **Status:** "starting" turns into "ready" too quickly to see on this machine. A large model showed "loading", then ready.
- **Models:** several models listed at once with their own states. Per-model Unload and Unload All Models both worked.
- **Hung llama-swap:** after `kill -STOP`, the menu showed "not responding" and "LS ⚠"; after `kill -CONT`, it went back to "ready" and "LS ●".
- **GPU fault:** with a stand-in model that prints the fault marker, the model got a ⚠ and the alert offered to unload it; unloading cleared it.
- **Bad config:** choosing an invalid config while running gave the validation alert with llama-swap's reason, and left the running llama-swap untouched.

## Milestone 3 results (2026-09-28)

Hands-on test of `llsl` from a tmux pane, with the real config:

- `llsl status` with the app not running: "not running", exit 3.
- `llsl start -wait` launched the app through LaunchServices and returned once llama-swap was ready (exit 0).
- **End-to-end:** from the same tmux pane, a request for a peer model through `127.0.0.1:8080` returned HTTP 200. llama-swap started from tmux via `llsl` reaches the LAN, which is the problem this project exists to solve.
- `start -load gemma4-e2b-q4` loaded the model and reported it ready; `status` listed it; `unload` unloaded it.
- `restart -wait` came back ready with a new llama-swap pid while `logs -f` followed along in another pane.
- `stop` stopped llama-swap; `status` then reported "stopped" with exit 1.

## Milestone 4 results (2026-09-28)

Hands-on test of the dev app, with placeholder icons:

- **Menu-bar icon:** the icon alone when ready, faded when stopped, `…` beside it while restarting.
- **App icon:** shown in Finder and in System Settings' Local Network list.
- **Launch at Login:**
  - Ticking it adds the app to System Settings → General → Login Items; unticking it removes it.
  - Switching it off in System Settings shows as unticked in the menu (see Components → Launch at login for why there's no note). After the menu-open refresh was added, the change shows as soon as the menu opens.
- **Launch at login after a reboot:** verified 2026-09-28 on the second Mac with the release build.

## Milestone 5 results (2026-09-28)

- `make release` built 0.1.0. Apple notarized it at the first submission (log: "Ready for distribution", no issues). The ticket is stapled, `spctl` reports "accepted, source=Notarized Developer ID", `syspolicy_check distribution` passes, and neither binary contains local paths.
- **Installed from the zip on two Macs:**
  - the development Mac, where the dev build had run;
  - the second Mac, which had never run the app. The zip was marked as downloaded (quarantine attribute), and opening it showed only the normal "downloaded from the Internet" question; Gatekeeper didn't block it.
  
  Both worked.
- **LAN traffic both ways through the release app:**
  - Outgoing: the development Mac's llama-swap proxying to the peer.
  - Incoming: a browser on the development Mac reaching the llama-swap the peer's app runs, listening on all interfaces.
- **Firewall prompts:** each Mac's firewall prompted once, naming **Llama Swap Launcher.app** (for llama-swap's connections too), and hasn't asked again. A stable signature also keeps third-party firewall rules working.

## History

The status section's account of the project, as it stood on 2026-10-31, when the TODO list moved out of CLAUDE.md, which keeps a short version.

- **Stage:** milestones 0 to 5 passed on 2026-09-28 (see their results sections). The notarized 0.1.0 release runs on both the development Mac and a second Mac, the LAN peer. The icons are done (2026-09-29; see Components → Icons). Every TODO item up to 22 was done by 2026-10-04 (version 0.2.0), and the scrubbed history pushed to GitHub. A security assessment the same day added items 23 to 32 and a publishing checklist (the end of "TODO"); they were fixed in 0.2.1, tagged `v0.2.1`. Milestone 6 followed the same day: CI on GitHub Actions with no secrets, and `make publish` for releases (see "Milestone 6 results"). The repository was made public the same day (see the publishing checklist), and 0.2.2 and 0.3.0 followed (see Releases). Next: milestone 7, once the repository has been public a while without major problems. The milestone-0 test app lived in `spike/localnet/` until 2026-10-18, when it was removed: unused, it built under the real dev bundle ID, and its findings are in "Milestone 0 results". It's in Git history, last in dad4e08.
- **The primary goal is met** (2026-09-28): llama-swap runs under a signed, notarized app and reaches the LAN from anywhere, tmux included. What's left is polish and publishing, with the aim of sharing the project with llama-swap's developer. The order:
  1. the items in "TODO" below: all of them, before the project goes public on GitHub (decided 2026-10-03; the Preferences dialog is done);
  2. publishing: done 2026-10-04 as a single fresh commit of the scrubbed tree, rather than rewriting history, so nothing depends on a rewrite being complete. The detailed history stays on a local branch that's never pushed, and personal context (machines, hostnames, the setup before the launcher) is in `CLAUDE.local.md`, which Claude Code loads alongside this file and `.gitignore` keeps out of the repo. That file also has the check to run before any push. The Makefile's `SIGN_IDENTITY` default carries the maintainer's name and team ID; both are in `LICENSE` and in every signed binary already, so it stays. `README.md` (usage, the full `llsl` reference, settings) and `LICENSE` (MIT, like llama-swap's) were added 2026-09-28;
  3. milestone 6 (GitHub Actions; done 2026-10-04) and milestone 7 (Homebrew cask), which waits until the repository has been public a while without major problems (the maintainer, 2026-10-04).
- **0.3.x: managed configuration** (decided 2026-10-18). The 0.2 series meets the original goal: llama-swap runs under a signed app with the Local Network permission, much as a launchd job would, but with a UI and status. The 0.3 series adds configuration the app manages for the user, to make llama-swap easier for less technical Mac users. It starts with a config folder and `apiKeys` (TODO item 34). The 0.3 work was kept on a local branch, `managed-config`, until the easy managed options were in (the maintainer, 2026-10-18): the config folder and keys (item 34), peers (36) and CORS (38). It was merged into `main` for 0.3.0 on 2026-10-18, after a security review whose items 39 to 46 were all fixed. A security review of the 0.3 work (2026-10-18) added TODO items 39 to 46, all fixed the same day.
- **Releases:** a notarized `.zip` (`Llama-Swap-Launcher-<version>.zip`) for GitHub Releases and later a Homebrew cask. A `.dmg` joins it with milestone 7 (see Signing, notarization, distribution). The first version was 0.1.0; 0.1.1 added the real icons and the status-coloured menu bar; 0.1.2 the Preferences dialog, the first the maintainer was happy to share with close friends (2026-09-30). 0.1.x was proof of concept and pre-release; 0.2.0 (2026-10-04), with every TODO item up to 22 done, was built, notarized and installed on both Macs, and checked hands-on (Settings…, the new options off until enabled). **0.2.1** (2026-10-04) fixes what the security assessment found (items 23 to 32) and is the first release for the public; its commit is tagged `v0.2.1`. Anyone given 0.1.2 or 0.2.0 should move to it. **0.2.2** (2026-10-15): the Environment hint about quoting (item 33), built with Go 1.27.2 (eight standard-library fixes, none reachable in the app), tested with llama-swap v265; the first release under immutable releases. **0.3.0** (2026-10-18): managed configuration (items 34, 36 and 38), with the security review's fixes (39 to 46) and a plain message for an untrusted HTTPS peer; tagged `v0.3.0` on 955df40 and published as an immutable release, the downloaded zip matching. Its README screenshots were retaken from it the same day. **0.3.1** (2026-10-24): Environment as a table and the explanations as tooltips (item 48), turning a peer off (49), reloads instead of restarts for the app's own files (50), Go 1.27.3, tested with llama-swap v266; tagged `v0.3.1` on 7ed21cb and published as an immutable release, the downloaded zip matching. The README's Settings screenshots are to be retaken from it. The Makefile's `VERSION` sets it.
- **0.3.2** (2026-11-01): pause and resume (item 57), Copy and the Tweaks tab (54), the app named in every request (55), About's credits and llama-swap's whole version (56), the taller tables (52), and the Peers tab's Key note fixed, found in its screenshots; tested with llama-swap v269. Tagged `v0.3.2` on 6bf3fcc and published as an immutable release, the downloaded zip matching (SHA-256 `c7050626…`). The README's screenshots were retaken from it.
- **0.3.3** (2026-11-06), finishing the 0.3 series: the GPU's wired memory limit through a root helper (item 51), after two security reviews whose findings were all handled (items 66 to 72, by Claude Fable 5.1 and Opus 5.5, and 74 to 80, by Qwen 3.8 Flash Next); macOS notifications (60); checking for updates (64) and restarting into one Homebrew installs (65); and the smaller Settings fixes (58, 59, 61 to 63). With it, milestone 7: the cask in our own tap, made public the same day, which `make publish` updated for the first time. Built with Go 1.27.3 and notarized; `make test lint sec vuln` and CI clean; tagged `v0.3.3` on a4f8af0 and published as an immutable release, the downloaded zip matching (SHA-256 `bf7c5daf…`). Its Tweaks screenshot predates the GPU memory limit.
- **0.3.4** (2026-11-06): item 51's helper on a Mac where it had never been registered, which 0.3.3 took for missing (item 51, "Found after release"). The first release through a release branch and a pull request (#1), merged with a merge commit; the repository now allows only merge commits, since `make publish` needs the commit the tested zip was built from on `main`. The zip was tested before publishing, in `/Applications`, then published as built: tagged `v0.3.4` on 1c84bd8, immutable, SHA-256 `206d1640…`. Its `brew upgrade` from 0.3.3 was the first in which the app restarted itself (item 65; milestone 7's results).
- **0.3.5** (2026-11-08): Fetch Models removes models a peer no longer serves, with models added by hand kept apart as `customModels` (item 88); a config reload no longer flashes "llama-swap isn't responding" (item 89); and small fixes from three security reviews of 0.3.4, by local models (items 81 to 87: Ornith 1.5 122B's single note declined, Laguna S 2.1's, and Qwen 3.8 Flash Next's second pass); tested with llama-swap v271. Built on `release/0.3.5` (#2, merged with a merge commit), notarized; `make test lint sec vuln` and CI clean; tagged `v0.3.5` on 0fd6f5b and published as an immutable release, the downloaded zip matching (SHA-256 `cf993146…`); the tap's cask updated by `make publish` (5425b62). Its upgrade was item 73's first real test, since Go stamps the commit into every binary and every release changes the helper's code hash: after a reboot, launchd ran the new helper, which applied the stored limit, with nothing to approve.
- **0.3.6** (2026-11-10), with one change, as it fixed something the maintainer met at every login: the app waits at launch for llama-swap's files on a disk that mounts after login, such as a ZFS pool (item 91). Built on `release/0.3.6` (#3, merged with a merge commit), notarized; `make test lint sec vuln` and CI clean; tagged `v0.3.6` on c8af11f and published as an immutable release, the downloaded zip matching (SHA-256 `e45cbee1…`); the tap's cask updated by `make publish` (6aa82e1), which the maintainer ran, since Claude Code's auto mode blocks creating a public release.
- **0.3.7** (2026-11-28): HTTPS with the user's own certificate and key, on the Security tab, with the listen address shown as an address and a port (item 35); no Metal figure for macOS's GPU memory default (item 92); tested with llama-swap v277, HTTPS included; Go 1.27.4, after CI's govulncheck caught GO-2026-6859. Built on `release/0.3.7` (#4, merged with a merge commit), notarized; `make test lint sec vuln` and CI clean; tagged `v0.3.7` on 962649d and published as an immutable release, the downloaded zip matching (SHA-256 `c7c0313f…`); the tap's cask updated by `make publish` (6a83839), run by the maintainer. The first merge was refused by Claude Code's auto mode, and done once the maintainer said to go ahead.
- **0.3.8** (2026-12-12): API keys with limited access, on a new API Keys tab, given to llama-swap through its auth hooks and an authFile beside the managed folder, each key's SHA-256 from v282, so a key change needs no restart (item 96); item 53 done by llama-swap v281's own sign-in form, which the README describes; tested with llama-swap v282; Go 1.27.5, after CI's govulncheck on the pull request caught four standard-library vulnerabilities the development Mac's Go already had fixed. Built on `release/0.3.8` (#6, merged with a merge commit), notarized; `make test lint sec vuln` and CI clean; tagged `v0.3.8` on 603eed1 and published as an immutable release, the downloaded zip matching (SHA-256 `de227e35…`) and passing `check-zip.sh`; the tap's cask updated by `make publish` (1746176), run by the maintainer. `settings-keys.png` came after the release, the same day, with `settings-secrets.png` and `about.png` retaken.
- **0.3.9** (2026-12-17): a key with full access written as llama-swap's own list of grants (`operator`, `inference`, `upstream`, `model: "**"`, from v284 `allowHeaderFlag: "*"`), not `root`, which llama-swap removed after v284 (its pull request #1497): on the maintainer's build of its `main`, 0.3.8's `auth.yaml` stopped llama-swap starting; tested with llama-swap v284, a build of `main` and the maintainer's patched build; the README notes that from v284 llama-swap no longer passes a client's key on to peers. Built on `release/0.3.9` (#7, merged with a merge commit), notarized; `make test lint sec vuln` clean, and CI on the third attempt: GitHub cancelled the first two after 15 minutes each without assigning a macOS runner, as on 2026-12-01; tagged `v0.3.9` on 958fcd1 and published as an immutable release, the downloaded zip matching (SHA-256 `a1a64822…`) and passing `check-zip.sh`; the tap's cask updated by `make publish` (e6fd180), run by the maintainer. Verified hands-on on the LAN peer, whose llama-swap (a build of its `main`) had refused 0.3.8's keys: upgraded, llama-swap started, and the key set back to everything worked.
