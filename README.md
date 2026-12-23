# Llama Swap Launcher

A macOS menu-bar app that runs, supervises and monitors
[llama-swap](https://github.com/mostlygeek/llama-swap), with a command-line
tool, `llsl`, for scripts and AI agents.

It exists because of macOS's **Local Network privacy** (macOS 15 and later):
a process can only connect to other machines on your LAN if the app
responsible for it has been given permission. Started from a plain Terminal
window, llama-swap works. Started from tmux, a script or a background job,
its LAN connections fail with "no route to host": peers, remote upstreams,
anything on the LAN. This app is llama-swap's parent, so the permission
belongs to the app. It's signed and notarized, so the permission survives
updates, and it works however you asked it to start llama-swap.

The app doesn't include llama-swap; install that separately.

![The menu, with llama-swap ready and two models loaded](docs/images/menu.png)

## Requirements

- macOS 15 or later, Apple Silicon.
- llama-swap v252 or later (tested with v286), and whatever its config runs
  (such as llama.cpp's `llama-server`). With Homebrew, as
  [llama-swap's README](https://github.com/mostlygeek/llama-swap/blob/main/README.md)
  describes:

  ```sh
  brew tap mostlygeek/llama-swap
  brew install llama-swap
  ```

## Installing

With Homebrew, or from the zip on the
[Releases](https://github.com/alron/llama-swap-mac-launcher/releases) page
(what changed is in [CHANGELOG.md](CHANGELOG.md)): the same signed and
notarized app either way.

### With Homebrew

```sh
brew trust --cask alron/llama-swap-mac-launcher/llama-swap-launcher
brew install --cask alron/llama-swap-mac-launcher/llama-swap-launcher
```

The app comes from the project's own tap
([alron/homebrew-llama-swap-mac-launcher](https://github.com/alron/homebrew-llama-swap-mac-launcher));
Homebrew loads a cask from a tap other than its own only once you've
trusted it, and the first line trusts this cask alone. It installs the app
in `/Applications` and links `llsl` into Homebrew's `bin`, so it's on your
`PATH`. llama-swap isn't included; install it separately, for instance:

```sh
brew install mostlygeek/llama-swap/llama-swap
```

The first time a new install opens, macOS asks once whether to open an
app downloaded from the internet, saying Apple checked it for malicious
software: click **Open**. Upgrades don't ask, since Homebrew passes the
approval on.

`brew upgrade` replaces the app while it runs, and the app restarts itself
into the new version once llama-swap has no requests in flight (see
[Updates](#updates)). Upgrading from 0.3.2, the app quits instead, and you
open it again once. To remove it, see [Uninstalling](#uninstalling).

If you installed the zip before, Homebrew can take over that copy in
`/Applications`, when it's the same version as the cask:

```sh
brew install --cask --adopt alron/llama-swap-mac-launcher/llama-swap-launcher
```

If it's an older version, Homebrew won't replace it: quit it, move it to
the Trash, then install as above. Your settings, logs, keychain items and
the Local Network permission carry over, as they belong to the app's
bundle ID and its developer, not to the copy.

Then follow steps 2 and 3 below.

### From the zip

1. Download `Llama-Swap-Launcher-<version>.zip` from
   [Releases](https://github.com/alron/llama-swap-mac-launcher/releases),
   unzip it, and move **Llama Swap Launcher** to `/Applications`. Open it.
2. The first time, it asks for your llama-swap config: open **Settings…**,
   choose the config file, and **Save**, then **Start**. It finds llama-swap
   itself in `/opt/homebrew/bin`, `/opt/homebrew/sbin`, `/usr/local/bin` or
   `~/go/bin`; if yours is elsewhere, set it in Settings too.
3. The first time llama-swap connects to something on your LAN, macOS asks
   whether **Llama Swap Launcher** may find and connect to devices on your
   local network. Allow it. (A third-party firewall such as Little Snitch
   asks separately.)
4. Put `llsl` on your `PATH`:

   ```sh
   sudo mkdir -p /usr/local/bin
   sudo ln -s "/Applications/Llama Swap Launcher.app/Contents/Helpers/llsl" /usr/local/bin/llsl
   ```

   `/usr/local/bin` is on macOS's default `PATH`, and keeps the link out of
   Homebrew's own folder; the first line only creates it if it isn't there.
   `llsl` follows the symlink to find the app it belongs to.

### Uninstalling

First, while the app is still there, untick **Launch at Login** in its menu
and, if you raised it, the GPU memory limit (Settings → Tweaks, then Save).
Only the app can unregister itself from macOS's login items, and only while
it's installed.

- **With Homebrew:** `brew uninstall --cask llama-swap-launcher` quits the
  app (stopping llama-swap first), removes it, and removes `llsl`'s link.
  Add `--zap` to remove the app's files too (the first four rows below),
  with your password for the GPU memory limit's, which are root's.
- **From the zip:** quit the app, move it to the Trash, and remove `llsl`'s
  link (`sudo rm /usr/local/bin/llsl`).

Everything the app leaves, and how to remove it:

| What | Where | Removed by |
|---|---|---|
| Settings, the managed config folder, the API keys' file (`auth.yaml`: their hashes, or with llama-swap v281 and a key limited, the keys themselves), the last update check | `~/Library/Application Support/com.my-wang.llama-swap-launcher/` | `--zap`, or delete the folder |
| Logs | `~/Library/Logs/com.my-wang.llama-swap-launcher/`, or wherever you put them (see [Logs](#logs)) | `--zap` (the default folder only), or delete them |
| macOS's own preferences file for the app (the file chooser's size and last folder) | `~/Library/Preferences/com.my-wang.llama-swap-launcher.plist` | `--zap`, or delete it |
| The GPU memory limit's helper: the limit it keeps, and its log | `/Library/Application Support/com.my-wang.llama-swap-launcher.wired-limit/`, `/Library/Logs/com.my-wang.llama-swap-launcher.wired-limit.log` | `--zap`, or `sudo rm -r` both |
| API keys and secret variables | Your login keychain (see [Files](#files)) | Keychain Access; Homebrew can't reach the keychain |
| Login items | System Settings → General → Login Items & Extensions, with a blank icon once the app is gone: **Open at Login**, if Launch at Login was on, and **Allow in the Background**, if you ever raised the GPU memory limit | **−** removes an Open at Login entry. macOS gives no way to remove an Allow in the Background entry by hand; it's harmless, as it lost its permission with the app |
| Permissions | Local Network, and notifications | Nothing to do: macOS forgets them when the app is deleted, so a reinstall asks again |

Forgetting to untick the GPU memory limit is harmless: macOS drops the
helper once the app is gone, and its default returns when the Mac restarts.

## The menu

- **Status:** starting, ready, paused, not responding, running (but
  refusing the app; the line below says why, such as a missing API key),
  stopping, restarting (after a crash), waiting for its files (at launch; see
  [Good to know](#good-to-know)), stopped or failed, with llama-swap's
  pid.
- **Last GPU fault**, once a model's GPU backend has failed since the app
  started: which model, when, and whether it was unloaded automatically. A
  fault otherwise brings a notification with an **Unload** button (see
  [Notifications](#notifications)), or an alert offering to unload the
  model, or, with the `unloadOnGpuFault` preference, the app unloads it
  without asking.
- **Models:** the models loaded on this Mac, each with an **Unload** submenu,
  plus **Unload All Models**. Once a model has answered a request, the
  average generation speed of its latest one shows beside it ("last 119
  tok/s"; not a live reading). A model that's much slower than usual may
  have fallen back to the CPU. With the `markUpdatedModels` preference, a
  model whose server program was updated since it loaded (by `brew
  upgrade`, say) shows "outdated build, unload to update".
- **Start** or **Stop**, whichever applies, and **Restart**.
- **Pause All** or **Resume All** (llama-swap v268 or later): pausing
  unloads every model on this Mac and turns requests for them away (HTTP
  503) until you resume, while llama-swap keeps running, so the Mac's memory
  and GPU are free for something else, such as a game. Requests in progress
  stop with their model. Peer models still work. A pause or resume from
  llama-swap's own web UI shows here too. After any restart the app makes
  (Restart, a restart from Settings, after a crash), it pauses llama-swap
  again until you resume, unless **Keep inference paused when llama-swap
  restarts** is off (Settings → Tweaks). Quitting the app forgets the pause,
  unless **Keep inference paused when Llama Swap Launcher restarts** is
  ticked too: then it outlasts quitting and reopening the app, an upgrade,
  or a restart of the Mac with Launch at Login. These settings decide with
  any llama-swap: up to v284 it forgets a pause when it restarts, and from
  v285 it keeps one in its store, if its config has one (`store.path`),
  which the app resumes when the settings don't keep it; llama-swap then
  skips preloading models that time, and they load on their first request.
  A single model paused in llama-swap's web UI (v285) is llama-swap's own:
  it isn't shown here, Resume All doesn't resume it, and with a store it
  stays paused across restarts.
- **Logs:** open the launcher log in Console, or show it in the Finder
  (drag it into a terminal for its path); the same for llama-swap's log while
  its output has a file of its own; **Log Settings…**, which opens
  Settings on its Logs tab (see [Logs](#logs)); and **Collect
  Diagnostics…** (see [Reporting a problem](#reporting-a-problem)).
- **Open llama-swap UI**, over HTTPS at a name its certificate covers (see
  [HTTPS](#https)).
- **About Llama Swap Launcher** (the app's version and build date, and
  while llama-swap runs, its version and build date: a release shows as
  `v269`, a build from source as git describes it, such as
  `v269-2-g581d29`), **Check for Updates…**, **Settings…**, **Launch at
  Login**, **Quit** (which stops llama-swap).
- **Version *x.y.z* Is Available…**, above About, once a check has found a
  newer release: what to do about it, and its release page; or **Restart
  into Version *x.y.z***, once a newer version is installed over the
  running app. See [Updates](#updates).

![About Llama Swap Launcher: the app's version, llama-swap's, and the build date](docs/images/about.png)

In the menu bar, the app shows **L→S**, and the arrow's colour is the status:

- **the same colour as the letters:** llama-swap is working;
- **grey:** something is in progress: llama-swap starting, stopping or
  restarting, waiting for its files at launch, or a model loading or
  unloading;
- **red:** something needs attention: llama-swap failed or isn't responding,
  it refuses the app (over its API key, say), or a model's GPU backend has
  failed.

When llama-swap is stopped, the whole **L→S** is faded. While its
inference is paused, only the letters are, and the arrow keeps its colour:
llama-swap is running, but not taking requests.

<p>
  <img src="docs/images/menu-stopped.png" width="366" alt="The menu with llama-swap stopped: L→S faded, Start enabled, Restart and Pause All greyed out">
  <img src="docs/images/menu-loading.png" width="365" alt="The menu while a model loads: the arrow grey">
</p>

![The menu while inference is paused: L and S faded with the arrow in full colour, the status paused with its explanation, and Resume All](docs/images/menu-paused.png)

## `llsl`

```
llsl status                                  llama-swap's state, loaded models and peers
llsl start   [-wait] [-load MODEL] [-timeout D]
llsl restart [-wait] [-load MODEL] [-timeout D] [-force]
llsl stop    [-force]                        stop llama-swap and everything it started
llsl unload  MODEL | -all [-force]           unload one model, or all of them
llsl pause   [-force]                        pause inference: unload every local model, refuse requests
llsl resume                                  let requests through again
llsl logs    [-n N] [-f] [-launcher]         the end of llama-swap's log, or follow it
llsl check-update [-json]                    ask GitHub, through the app, for a newer release
llsl ca                                      the app's local authority's certificate (beta), for trusting it
```

`llsl` never starts llama-swap itself. It asks the app to. If the app isn't
running, `start` and `restart` launch it first, the way the Finder would, so
the app, and not your terminal, owns llama-swap and its LAN access. The other
commands never launch the app.

### Flags

| Flag | Meaning |
|---|---|
| `-wait` | Return once llama-swap is ready (answering requests), or has failed. |
| `-load MODEL` | Also load `MODEL` and wait until llama-swap reports it ready, or it has failed. Implies `-wait`. `MODEL` is a model ID from your llama-swap config, and one of this Mac's: a peer loads its own models when a request needs them, so a peer's model (`peer/model`) is refused, like a name that isn't in the config (exit 2). |
| `-timeout D` | How long `-wait` and `-load` may take, e.g. `90s`, `5m`. Default `10m`, since big models can take minutes to load. |
| `-json` | Print the result as JSON (every command but `logs`). |
| `-all` | With `unload`: every model. |
| `-force` | With `restart`, `stop`, `unload` and `pause`: go ahead even while llama-swap is serving requests, cutting them off. Without it they refuse (exit 7). |
| `-n N` | With `logs`: how many lines. Default 50. |
| `-f` | With `logs`: keep following the log, across rotations. |
| `-launcher` | With `logs`: the launcher log instead of llama-swap's output. |

Flags can be written with one dash or two.

### What each command does

- **`status`** prints the app, llama-swap's state, pid, listen address
  (`https://` before it over HTTPS, with a line for the certificate and the
  address to use) and version, the config and binary, the loaded models, its peers, the log
  file, and the GPU's memory limit (see [GPU memory](#gpu-memory)). A model
  whose GPU backend has failed shows as `GPU BACKEND FAILED`.
  Each peer (another llama-swap in the config's `peers:`) is checked through
  llama-swap, the way requests reach it, and shows as `ok`, or as `NOT
  ANSWERING:` and why, such as `connection refused`. "No route to host" usually means macOS is
  blocking the app's local network access. A peer doesn't affect the exit
  code, and one that's off takes up to 3 seconds to give up on.
- **`start`** starts llama-swap unless it's already running. With `-wait` or
  `-load`, it still waits either way.
- **`restart`** first checks the config with `llama-swap -validate`. If the
  config is invalid, it reports why, exits 4, and leaves the running
  llama-swap exactly as it was. Otherwise it stops llama-swap and everything
  it started, then starts it again. If llama-swap wasn't running, it just
  starts it.
- **`stop`** stops llama-swap and all its model servers. If the app isn't
  running, there's nothing to stop, and it exits 0.
- **`unload`** unloads a model. llama-swap loads it again, in a new process,
  on the next request for it.
- **`pause`** pauses inference, as **Pause All** does: llama-swap unloads
  every model on this Mac and answers requests for them with 503 until
  **`resume`**. Peer models still work. While paused, `status` says
  `paused` and exits 8, and `start -load` and `restart -load` fail at once
  with exit 8 rather than waiting. The pause outlasts a restart the app
  makes, and the app's own restarts if you choose, as in the menu. Both need llama-swap v268 or later; with an older
  one they say so and exit 1.
- **While llama-swap is serving requests,** `restart` and `stop` refuse, and
  so does `unload` if one of the requests is for that model (`-all`, and
  `pause`: for any of this Mac's models). They say what's in flight, such as "1 request
  (gemma4-31b-q8 for 1m12s)", do nothing, and exit 7, so one script or agent
  doesn't cut off another's work. From llama-swap v286, a video job
  (`/v1/videos`) counts as a request until its result is downloaded, and so
  holds back Restart on update and a renewed certificate's restart too.
  `-force` goes ahead anyway; llama-swap then
  waits for its requests for up to 15 seconds before the app stops it and
  everything it started. If the app can't see llama-swap (it isn't
  answering, say), they go ahead, so a stuck llama-swap can always be
  stopped. The menu's Stop, Restart and Pause All never ask.
- **`logs`** prints the end of the file llama-swap's output goes to (see
  [Logs](#logs)), or with `-launcher` the launcher log. It reads the file
  directly, so it works even when the app isn't running. When llama-swap's
  output isn't saved, it prints the last lines the app keeps in memory
  instead (up to 100), and `-f` has nothing to follow.
- **`check-update`** asks GitHub, through the app, whether a newer release
  of the app is out (see [Updates](#updates)). It exits 9 if one is, 0 if
  not, 1 if the check failed, and 3 if the app isn't running: it never
  launches the app. `-json` gives what it found under `update`.
- **`ca`** prints the certificate of the app's local authority, in PEM, for
  other devices and browsers to trust when llama-swap serves the certificate
  the app makes (beta; see [HTTPS](#a-certificate-the-app-makes-beta)):
  `llsl ca > llama-swap-authority.pem`. It reads the app's file, so it works
  while the app isn't running, and exits 1 if the app hasn't made one yet.
  `status` says `made by the app` on its `https` line, and `-json` gives
  `madeByApp` under `https`.

On failure, `llsl` prints the reason on stderr. For exit codes 1, 5, 6 and 8
it also prints llama-swap's last lines of output (up to 20), which the app
keeps in memory whatever the log settings.

`llsl` comes inside the app, and if the running app is a different version,
it says so on stderr: that happens after an update while the old app is still
running, so quit the app and open it again. An app from 0.1.2 or earlier
can't be reached at all by a newer `llsl`; it says that too, and exits 3.

### Exit codes

| Code | Meaning |
|---|---|
| 0 | OK. For `status`: llama-swap is ready and no model's GPU backend has failed. |
| 1 | Failed: llama-swap couldn't start, or exited. For `status`: it isn't ready, or a model's GPU backend has failed. |
| 2 | Usage error, including `-load` naming a peer's model or one that isn't in the config. |
| 3 | The app isn't running (`status`, `unload`, `pause`, `resume`, `check-update`, and `logs` when llama-swap's output isn't saved), or couldn't be launched (`start`, `restart`). |
| 4 | The config isn't valid. llama-swap was left as it was. |
| 5 | The model given to `-load` didn't load. |
| 6 | Timed out. |
| 7 | Busy: llama-swap is serving requests, so `restart`, `stop`, `unload` or `pause` did nothing. See `-force`. |
| 8 | Paused: for `status`, llama-swap's inference is paused; for `-load`, the model couldn't load because of that. See `llsl resume`. |
| 9 | For `check-update`: a newer release of the app is out. |

### JSON output

```json
{
  "ok": true,
  "status": {
    "appPid": 31539,
    "appVersion": "0.3.8",
    "bundleID": "com.my-wang.llama-swap-launcher",
    "state": "ready",
    "pid": 31590,
    "listen": "127.0.0.1:8080",
    "version": "v282 (d7950a9)",
    "binary": "/opt/homebrew/bin/llama-swap",
    "config": "/path/to/llama-swap.yaml",
    "configDir": "/Users/you/Library/Application Support/com.my-wang.llama-swap-launcher/llama-swap.d",
    "managedConfig": true,
    "apiKeysRequired": true,
    "logFile": "/Users/you/Library/Logs/com.my-wang.llama-swap-launcher/launcher.log",
    "launcherLog": "/Users/you/Library/Logs/com.my-wang.llama-swap-launcher/launcher.log",
    "models": [
      { "id": "qwen3.5-9b-q8", "state": "ready", "lastTokensPerSecond": 118.7 },
      { "id": "gemma4-31b-q8", "state": "ready", "faulted": true }
    ],
    "peers": [
      { "id": "studio", "ok": true },
      { "id": "laptop", "ok": false, "error": "HTTP 502: peer proxy error: dial tcp 192.168.1.20:8080: connect: connection refused" }
    ],
    "gpuMemory": { "totalMB": 98304, "limitMB": 86016, "storedMB": 86016, "helper": "enabled", "running": true, "setByApp": true }
  }
}
```

- `state` is one of `stopped`, `starting`, `ready`, `paused`, `not
  responding`, `running`, `stopping`, `restarting`, `waiting for its files`
  or `failed`. `paused`
  comes with `"paused": true`: llama-swap answers, but its inference is
  paused (see [`pause`](#what-each-command-does)), and `status` exits 8. `running` means
  llama-swap runs but refuses the app, so the app can't see its models or
  health: usually an API key the app doesn't have (see
  [API keys](#api-keys)). A `message` field explains the failure, or the
  refusal, when there is one. `start -wait` and `restart -wait` fail (exit 1)
  with that message rather than wait.
- `version` is the running llama-swap's, as `llama-swap -version` reports
  it; `appVersion` is the app's.
- `warning`, when llama-swap can be used without an API key and it
  matters: the app has keys that llama-swap's config doesn't list, or it
  listens beyond this Mac with none. It doesn't change the exit code.
- `configDir` is the config folder llama-swap reads, if any.
  `managedConfig` means it's the app's own, and `apiKeysRequired` that the
  app gives llama-swap its API keys to require (see [API keys](#api-keys)).
- `logFile` is where llama-swap's output goes (`""` when it isn't saved), and
  `launcherLog` the app's own log; they're the same file by default.
- A failure's reply has `output`: llama-swap's last lines (up to 20).
- Model states are llama-swap's: `starting` (loading), `ready`, `stopping`
  (unloading). Only models loaded on this Mac are listed; peers' models
  aren't. `faulted` means the model's GPU backend has failed.
  `lastTokensPerSecond` is the model's average generation speed in its
  latest request since it loaded (not a live reading), once it has
  generated something. `updated` (with the `markUpdatedModels` preference)
  means its server program has changed on disk since it loaded; unloading
  it makes the next request start the new build.
- `peers` comes only from `status`, while llama-swap is ready: each peer,
  whether it answered, and if not, why.
- `lastGpuFault`, once a model's GPU backend has failed since the app
  started: `model`, `at`, and `autoUnloaded` if the `unloadOnGpuFault`
  preference unloaded it. It stays after the model is unloaded, when
  `faulted` has cleared, so a script can see that a fault happened.
- `update`, once a check has found a newer release of the app: `current`
  (this app's version), `latest`, `available` (`true` when GitHub has a
  newer release; with only `installed`, it may be `false`), `url` (its release
  page), `checked` (when) and `homebrew` if Homebrew manages this copy, so
  it updates with `brew upgrade --cask llama-swap-launcher`. `installed`
  is a newer version installed over the running app, which it hasn't
  restarted into yet; `update` is there for that too. `llsl check-update
  -json` answers with the same, whatever it found, under `update` rather
  than in `status`.
- `https` is there while llama-swap serves HTTPS (see [HTTPS](#https)):
  `names`, what its certificate is for; `expires`; and `url`, llama-swap's
  address at a name the certificate covers, such as
  `https://llama.example.com:8443`. `listen` stays the address it listens
  on.
- `gpuMemory` is the GPU's memory limit (see [GPU memory](#gpu-memory)):
  `totalMB`, the Mac's memory; `limitMB`, the limit now, where `0` is
  macOS's default, which macOS doesn't report as a number; `storedMB`, the limit the
  app's helper sets at every startup; `helper`, the helper's status (`not
  registered`, `enabled`, `requires approval` or `not found`), and
  `running`, whether it answers; `pendingMB`, a limit waiting for the
  helper to be allowed; `setByApp`, whether the limit now is the helper's;
  and `unavailable`, why the app can't change it here, on a Mac with 32 GB
  or less, say. Only Settings changes it.
- On failure, `ok` is `false`, and `code` and `error` say why. `code` is one
  of `usage`, `invalid_config`, `start_failed`, `load_failed`, `timeout`,
  `busy`, `paused` or `error`, or `not_running` from `status` when the app
  isn't running.

### For scripts and AI agents

**Read [Security](#security) first.** An agent allowed to edit llama-swap's
config and run `llsl restart` can run any command on this Mac, outside
whatever sandbox the agent itself runs in, because the app runs what the
config says.

- **Don't start llama-swap directly** (`llama-swap -config …`) from tmux, a
  script or an agent. It would run without the app's Local Network
  permission, and its LAN connections would fail. Use `llsl`.
- **Make sure it's up:** `llsl start -wait`.
- **After editing llama-swap's config:** `llsl restart -wait`. Exit 4 means
  the config is invalid; the reason is on stderr, and the previous llama-swap
  is still running. Exit 1 means the new one didn't come up; check the log
  lines printed with it. It can also mean the restart was refused before it
  began, such as for a missing binary or an HTTPS certificate that has
  expired: stderr says why, and the previous llama-swap is still running.
- **Check that a model actually works:** `llsl start -load MODEL`, which
  exits 5 if it doesn't load. llama-swap loads models on demand, so a
  successful restart alone doesn't prove every model's command line is right.
- **Health check:** `llsl status` exits 0 only when llama-swap is ready and
  no model's GPU backend has failed. Use `llsl status -json` to see which.
  Exit 8 means someone has paused inference, perhaps to free the Mac for
  something else: don't resume it unasked.
- **A model's GPU backend failed** (after a Metal error, its requests return
  HTTP 500 while llama-swap itself looks healthy): `llsl unload MODEL`. The
  next request loads it again in a fresh process. For long unattended runs,
  the `unloadOnGpuFault` preference does that automatically, and
  `lastGpuFault` in `llsl status -json` records it.
- **Logs:** `llsl logs -n 100`, or `llsl logs -f` in another terminal.
- **Free the GPU memory:** `llsl unload -all` unloads the models and keeps
  llama-swap running; `llsl stop` stops everything.

## Settings

**Settings…** in the menu edits them, and saves them as preferences. The **General** tab has the
llama-swap binary and config (each with a **Choose…** button), the config
folder (see [Config folder](#config-folder)), the address llama-swap listens on and its port,
environment variables (a table, with **+** and **−**), and the settings below; the **API Keys** tab has llama-swap's API keys and
what each may use (see [API keys](#api-keys)), the **Secrets** tab secret
environment variables, the **Peers** tab the peers the app manages (see
[Peers](#peers)), the **Security** tab which web pages may use llama-swap
(see [Web pages](#web-pages)) and HTTPS (see [HTTPS](#https)), the **Sign-In**
tab how long browsers stay signed in to llama-swap's web UI (see
[Browser sign-in](#browser-sign-in)), the **Logs** tab where the logs go (see
below), and the **Tweaks** tab settings that fit no other tab: whether
problems come as macOS notifications (see [Notifications](#notifications)),
whether the app checks daily for a newer release, and restarts into one
Homebrew installs (see [Updates](#updates)),
how long a copied secret stays on the clipboard (see [API keys](#api-keys)),
whether a pause outlasts a restart of llama-swap, or of the app (see
[The menu](#the-menu)), and the GPU's memory limit (see
[GPU memory](#gpu-memory)).
Rest the pointer on a setting, or its label, for what it's for;
warnings stay on screen. Save checks
them first: if something's wrong, an alert says what, and the dialog comes back
with your entries and the problem shown until it's fixed. If llama-swap is
running when you save a change it runs with, the app offers to restart it.
With **Reload the config when it changes** on, changes to what the app writes
in its config folder (the peers, which web pages may use llama-swap, and,
before llama-swap v281, **Require these keys**) need no restart: Save writes
the files and llama-swap reloads them itself. While llama-swap is serving a
request, the app still asks, since a reload would cut the request off and a
restart lets it finish. From llama-swap v282, changes to the API keys need
neither a restart nor a reload; see [API keys](#api-keys).
Health-check changes take effect straight away. While the dialog is open, the
menu offers only **Quit**.

![Settings, General tab: the llama-swap binary and config, the managed config folder, listening on 0.0.0.0 port 8443, the environment, and the health-check settings](docs/images/settings-general.png)

They're stored in
`~/Library/Application Support/com.my-wang.llama-swap-launcher/prefs.json`,
which you (or a script) can also edit by hand in any text editor. The file is
reread whenever llama-swap starts. A key it doesn't know, usually a
misspelling, is reported as an error rather than ignored.

| Key | Default | Meaning |
|---|---|---|
| `binary` | `""` | The llama-swap executable. Empty: look in the usual install locations. Like every path here, it may start with `~/`. |
| `config` | `""` | llama-swap's config file. |
| `listen` | `"127.0.0.1:8080"` | Passed to llama-swap as `-listen`. Use `"0.0.0.0:8080"` for other machines to reach it; they can then use all of it, including unloading models and reading logs, unless its config sets API keys (see [API keys](#api-keys)). Settings shows it as two fields, **Listen on** and **Port**. |
| `watchConfig` | `false` | Pass `-watch-config`, so llama-swap reloads its config when the file, or the config folder, changes. It checks every 2 seconds. A reload unloads every model, and cuts off any request in progress (checked with llama-swap v266). |
| `configDirMode` | `"off"` | Whether llama-swap also reads a folder of config files (`-config-dir`): `"off"`, `"own"` (`configDir`) or `"managed"` (the app's own folder). See [Config folder](#config-folder). |
| `configDir` | `""` | Your own config folder, with `"own"`. The app never writes there. |
| `https` | not set | llama-swap serving HTTPS (see [HTTPS](#https)): `on`, `certificate` and `key` (PEM files), optionally `linkHost`, the name for links, and `madeByApp`, for the certificate the app makes (beta; written only when `true`). With `on` and your own files, `listen` must be beyond this Mac (not `127.0.0.1`, `::1` or `localhost`); with `madeByApp`, it must be on this Mac only or on every interface, not one network address; otherwise the file doesn't load. Only written once something's set. |
| `manageApiKeys` | `false` | With the managed folder, give llama-swap the API keys, so it requires them: as its `apiKeys`, or from llama-swap v282 (v281 with a key limited) as `auth:` hooks with the keys in `auth.yaml`. See [API keys](#api-keys). |
| `peers` | `[]` | The peers the app manages, each with `name`, `url`, `keyVariable` (a secret variable, or `""`), `models` (from those it lists), `customModels` (added with **Add**; only written when there are some), optionally `timeouts` (`responseHeader`, `connect`, `keepalive`, in seconds, as llama-swap names them), and `"disabled": true` for one that's turned off. Used with the managed folder; see [Peers](#peers). |
| `cors` | off | Which web pages may use llama-swap: `restrict`, `allowedOrigins`, `allowCredentials`, `allowPrivateNetwork` and `maxAge`, as llama-swap's `security.cors` names them. Used with the managed folder; see [Web pages](#web-pages). |
| `uiSession` | not set | How long browsers stay signed in to llama-swap's web UI (v285): `ttlMinutes` (unused this long, signed out) and `maxLifetimeMinutes` (signed out this long after signing in), each `0` for never or at least `5`, the second no shorter than the first, and not set for llama-swap's defaults (7 and 30 days); and `keepSignedIn`, to stay signed in when llama-swap restarts, with a secret kept in the keychain. Used with the managed folder; see [Browser sign-in](#browser-sign-in). Only written once something's set. |
| `args` | `[]` | Extra llama-swap arguments, for flags newer than the app. Settings shows them, greyed out, on the General tab when there are any, but they're changed here. Not `-config`, `-listen`, `-config-dir`, `-watch-config` or the TLS flags, which are settings (`https` for the TLS flags), nor `-validate`, `-version` or `-listen-tailcat` (a second listener, which the app can't watch); a file with one doesn't load. A `-watch-config` here from an earlier version becomes `watchConfig` when the file is read. |
| `env` | `{}` | Environment variables for llama-swap and the commands its config runs, e.g. `{"HF_TOKEN": "…"}`. Values are used exactly as typed, quotes included; for a path with spaces, see [Good to know](#good-to-know). |
| `autoStart` | `true` | Start llama-swap when the app opens. |
| `healthCheckSeconds` | `60` | How often to check that llama-swap still answers. |
| `healthCheckSkipWhenActive` | `true` | Skip a check when llama-swap has been busy since the last one. |
| `markUpdatedModels` | `false` | Mark a loaded model whose server program (such as `llama-server`) has changed on disk since it loaded, after `brew upgrade llama.cpp`, say: it runs the old build until it's unloaded. Checked every minute. |
| `unloadOnGpuFault` | `false` | Unload a model as soon as its GPU backend fails, instead of asking. For runs nobody is watching: every request to such a model fails until it's unloaded. |
| `launcherLog` | `""` | The launcher log. Empty: `launcher.log` in the app's log folder. |
| `llamaSwapLog` | `"launcher"` | Where llama-swap's output goes: `"launcher"` (into the launcher log), `"file"` (its own file) or `"off"` (not saved). |
| `llamaSwapLogFile` | `""` | llama-swap's own log, with `"file"`. Empty: `llama-swap.log` in the app's log folder. |
| `apiKeys` | `[]` | The names of llama-swap's API keys, without `LLSL_`. The keys themselves are in the keychain; see below. |
| `appApiKey` | `""` | Which of them the app uses for its own requests. Empty: the first. |
| `apiKeyAccess` | not set | Limits on API keys, by name as in `apiKeys`: each with `operator`, `inference` and `upstream` (`true` or `false`) and `models`, a list of patterns, which `inference` and `upstream` need. A key not listed has everything; the app's own key can't be listed. Only written once set. See [What a key may use](#what-a-key-may-use). |
| `secretEnv` | `[]` | The names of secret environment variables. Their values are in the keychain; see below. |
| `keepPausedOnRestart` | `true` | After **Pause All** or `llsl pause`, pause llama-swap again whenever the app restarts it, until it's resumed. Off, a restart resumes it, even a pause llama-swap v285 kept in its store. Not written while it's the default. |
| `restartOnUpdate` | `true` | Restart into a newer version Homebrew installs over the running app, once llama-swap is idle; see [Updates](#updates). Not written while it's the default. |
| `notifyOnUpdateRestart` | `false` | Post a notification after such a restart. Not written while it's the default. |
| `checkForUpdates` | `false` | Ask GitHub once a day for a newer release of the app; see [Updates](#updates). Not written while it's the default. |
| `notifications` | `true` | Post problems that need you as macOS notifications, in place of the alerts for them; see [Notifications](#notifications). Not written while it's the default. |
| `keepPausedOnAppRestart` | `false` | With `keepPausedOnRestart`, a pause also outlasts quitting and reopening the app: it's kept in a file named `paused` beside `prefs.json` until it's resumed. Not written while it's the default. |
| `clipboardClearSeconds` | `90` | How long a key or secret variable copied in Settings stays on the clipboard: `10`, `30`, `60`, `90`, `120` or `300`, or `0` to leave it there (Never). Not written while it's the default. |

![Settings, Tweaks tab: notifications, checking for updates and restarting into one, how long a copied secret stays on the clipboard, keeping inference paused across restarts, and the GPU's memory limit raised to 84 GB](docs/images/settings-tweaks.png)

**llama-swap doesn't inherit your shell's environment.** It gets `HOME`,
`USER`, `LOGNAME`, `SHELL` and `TMPDIR`, a `PATH` made of llama-swap's own
folder, the install locations above, and the system folders, and then the
`env` preference. A config that runs `llama-server` by bare name finds it
through that `PATH`. Anything else your config relies on from your shell
belongs in `env`. llama-swap runs in the config file's folder, so relative
paths in the config work.

### Config folder

Besides its config file, llama-swap can read a folder of config files, and
**Config folder** on the General tab chooses one:

- **None:** just the config file.
- **Your own folder:** a folder you choose, for splitting your config into
  several files. The app never writes there.
- **Managed by the app:** the app's own folder,
  `~/Library/Application Support/com.my-wang.llama-swap-launcher/llama-swap.d/`.
  The app writes the settings it manages for llama-swap there, each time it
  starts llama-swap, such as **Require these keys in llama-swap** (see
  [API keys](#api-keys)). **Show in Finder** opens it. Files of your own
  there are read too, and left alone; the app won't overwrite a file with
  one of its names that it didn't write.

How llama-swap combines them: the config file first, then the folder's
`.yaml` and `.yml` files (not those in subfolders), in name order.

- **Lists add up.** An `apiKeys` list in the config and another in the
  folder: either file's keys work. (From llama-swap v282, the app gives the
  keys as `auth:` hooks, which can't be combined with `apiKeys`; see
  [API keys](#api-keys).)
- **Sections merge**, key by key.
- **A single value set differently in two files is an error.** So is the
  same model, group, peer or profile ID in two files. llama-swap names the
  file, and Start and Restart report it, leaving the running llama-swap as
  it was.
- **Names must match exactly.** llama-swap ignores a key it doesn't know,
  silently: `apikeys:` in lower case does nothing.

With **Reload the config when it changes**, llama-swap rereads the folder
too.

### Peers

A peer is another llama-swap, on this network or elsewhere, or any server
with the same API (OpenRouter, say), whose models llama-swap offers as
`name/model`. The **Peers** tab manages them for you, with **Config folder**
set to **Managed by the app**:

![Settings, Peers tab: two peers over HTTPS, one turned off; the selected one with its key, timeouts and models, one of them added by hand and marked custom](docs/images/settings-peers.png)

1. Click **+**, and give the peer a name (letters, digits, dots, dashes and
   underscores) and its URL, such as `http://192.168.1.20:8080`.
2. If it needs a key, add the key under **Secrets → Secret environment
   variables**, and choose that variable as the peer's **Key**.
3. **Fetch Models** asks the peer what it serves, with the key, and lists
   it. Tick the models llama-swap should offer. **Filter** narrows a long
   list, and **Tick All Shown** and **Untick All Shown** act on what it
   shows. Fetching again adds new models unticked, keeps your ticks, and
   removes models the peer no longer serves, ticked or not, naming them
   under the button; **Cancel** brings them back. For a model the peer
   doesn't list (llama-swap's unlisted models, say), type its name and
   click **Add**: it's marked **custom**, and fetching never removes it.
   Untick it to remove it.
4. If the peer is slow to start answering (slower hardware, or long prompts
   at a large context), raise **Wait for a reply** above llama-swap's 60
   seconds. **Connect** and **Keep-alive** are there too. They start at
   llama-swap's defaults; 0 means no limit, which llama-swap advises
   against. Only values you change are written.
5. Save, and let the app restart llama-swap.

The checkbox beside each peer's name turns it off without removing it, as
commenting it out of a config would: llama-swap stops offering its models,
and the app keeps its address, key, models and timeouts for when you tick
it again. While it's off, its key's secret variable can be removed.

The app writes them to `peers.yaml` in its config folder each time it
starts llama-swap; the key goes in as `${env.NAME}`, never the key itself.
llama-swap sends that key to the peer with every request, so choose a
variable meant for that peer. A peer that wants a key needs one here: from
v284, llama-swap no longer passes on the key your client sent it. With an `http://` URL, the key crosses the
network unencrypted (see [Security](#security)).
An `https://` peer works when macOS trusts its certificate: a public
service's does; a self-signed one has to be trusted on this Mac first, or
both Fetch Models and llama-swap refuse it.
A user name or password in the URL is refused: put the key under Secrets
instead. Fetch Models doesn't follow a redirect, since it would carry the
key elsewhere; give the address the peer redirects to.
Another llama-swap also lists its own peers' models; Fetch Models leaves
those out.

**Keep each peer in one place.** llama-swap refuses to load when its config
and the app's folder both define a peer of the same name, and Start and
Restart say so. To move a peer from your config into the app, delete it
from the config and add it on the Peers tab. A peer that needs llama-swap's
`filters`, its other timeouts (`tlsHandshake`, `expectContinue`,
`idleConn`) or a `tailcat://` address stays in your config for now.

### Web pages

By default llama-swap lets any web page use it, including pages open in
your browser right now. The **Security** tab, with **Config folder** set to
**Managed by the app**, limits that:

![Settings, Security tab: the web pages allowed to use llama-swap, and HTTPS with your own certificate chosen, its certificate and key files, the address for links, and what the app read from the certificate](docs/images/settings-security.png)

- **Only let these web pages use llama-swap:** the pages allowed, one per
  line, as the browser shows them: `http://localhost:3000`, with no path and
  no trailing slash. A front end such as Open WebUI goes here. llama-swap's
  own UI doesn't need to: it's the same site.
- **Let them send cookies and Authorization headers:** for a page that
  makes its requests with the browser's credentials included
  (`credentials: "include"`), whose replies the browser lets it read only
  with this. A page that sends a key itself, as `Authorization: Bearer`,
  doesn't need it, and no page can use your own sign-in to llama-swap's UI
  (with a llama-swap older than v277, see below).
- **Let them reach llama-swap on this network from a public site:** Chrome
  asks before a page on a public site uses a server on your network
  (Private Network Access), and llama-swap answers yes only with this.
- **Browsers may cache a check for:** how long a browser may remember
  llama-swap's answer before asking again. It starts at llama-swap's 86400
  seconds; only a changed value is written.

The last three apply only while the first is ticked, as llama-swap requires.

**This isn't a lock.** A page that isn't listed can't read llama-swap's
replies, or send it JSON, but it can still send a simple request, such as
an unload. API keys stop that; see [API keys](#api-keys). With a llama-swap
older than v277 there's one exception: a browser that's logged in to its UI
may send that login along with another page's request, so keys don't fully
protect against pages open in that same browser. v277 and later refuse such
requests.

The app writes this to `security.yaml` in its config folder. Pages your own
config lists in `security.cors.allowedOrigins` are allowed too, but a switch
or cache time your config sets to a different value stops llama-swap from
loading, and Start and Restart say so. Set each in one place.

### HTTPS

llama-swap can serve HTTPS instead of HTTP, with a certificate and key you
have, such as one from a public authority for a name on your network, or
with one the app makes (beta; see below). The **Security** tab's **HTTPS**
section sets it up, in any config-folder mode:

- **Serve llama-swap over HTTPS**, with your own certificate only while
  llama-swap listens beyond this Mac (**Listen on** `0.0.0.0`, or one of
  this Mac's addresses, on the General tab): a certificate from an authority
  can't name `127.0.0.1`. Ticking it changes the port from 8080 to 8443,
  llama-swap's own default for HTTPS, and unticking changes it back; any
  other port is left alone. The menu beside it chooses **Your own
  certificate**, the files below, or **Made by the app (beta)**.
- **Certificate:** a PEM file, best the bundle: your certificate followed by
  its authority's intermediates. A file with the certificate alone works in
  browsers that already have the intermediates, and fails in the rest.
- **Private key:** the certificate's key, a PEM file, unencrypted, that only
  you can read (`chmod 600`).
- **Address for links:** the name Open llama-swap UI uses, which the
  certificate must cover. Empty, the app picks one: this Mac's own name when
  the certificate covers it (`studio.home.example.com`, say), this Mac's name
  under a wildcard's domain, or a name from the certificate.

Under them, the app says what it read: the certificate's names, who issued
it, when it expires, and the address Open llama-swap UI will use, with
anything worth a second look. Save refuses a key that isn't the
certificate's, an expired certificate, or files it can't read, so a bad pair
never stops a running llama-swap. llama-swap reads the files when it starts,
so a renewed certificate needs a restart: the app notices new files within
an hour and says so in a notification, which offers the restart. As the
certificate llama-swap is serving nears its end, notifications say so, 14,
7, 3 and 1 days before.

The app reaches llama-swap at its local address, and trusts exactly the
certificate you chose, so its own checks work whatever names the
certificate has. Everything else that uses llama-swap needs `https://` and
the certificate's name: browsers, scripts, and other llama-swaps that list
this one as a peer (their peer's URL changes too). `llsl status` shows the
address to use.

#### A certificate the app makes (beta)

With **Made by the app (beta)**, the app makes llama-swap's certificate
itself, for this Mac's own names: `localhost`, `127.0.0.1`, `::1`, and its
Bonjour name, `name.local` (System Settings → General → Sharing → Local
hostname), which other devices on your network reach it by. So llama-swap
can serve HTTPS on `127.0.0.1` too; it can listen on `127.0.0.1`, or on
`0.0.0.0` to be reached as `name.local`, but not on one network address,
which the certificate can't name. It's beta: it rests on parts that are new,
and it hasn't yet run through many renewals.

- **Its own authority.** The app signs the certificate with a certificate
  authority of its own, made once per Mac and valid for 10 years. The
  authority's private key is made in this Mac's Secure Enclave and never
  leaves it, not even to the app, which only asks it to sign. The
  authority's own certificate limits it to `localhost`, names ending in
  `.local`, `127.0.0.0/8` and `::1`, and to websites: a device that trusts
  it trusts it for those alone, so even its key couldn't vouch for any other
  site. A build without the app's provisioning profile (built ad hoc, from
  source) can't reach the Secure Enclave, and the choice says so.
- **Short-lived, renewed by itself.** The certificate lasts 90 days, and the
  app makes the next one 30 days before it ends, and when the Mac's name
  changes. llama-swap reads its certificate only when it starts, so the app
  restarts it to use the new one, once no request is in flight and no model
  is loaded, so nothing is unloaded; failing such a moment, at the first
  with no request in flight once a week is left. A notification says when
  it has.
- **Trusting it.** Devices trust the authority once, and every certificate
  after that is accepted. **Trust on This Mac…** adds it to your login
  keychain, trusted for websites, after macOS asks for your password (**Stop
  Trusting on This Mac…** undoes it). For other devices, **Export Authority
  Certificate…** saves it, or `llsl ca > llama-swap-authority.pem` prints
  it. It's public: it holds no key.
  - Another Mac: open the file, which adds it to Keychain Access, then
    double-click it there and set **Trust → When using this certificate** to
    **Always Trust**.
  - An iPhone or iPad: send the file to it (AirDrop, say), install the
    profile in Settings → General → VPN & Device Management, then turn it on
    under Settings → General → About → Certificate Trust Settings.
  - Firefox, which keeps its own store: Settings → Privacy & Security →
    Certificates → View Certificates → Authorities → Import, with
    **Trust this CA to identify websites**.
  - Scripts: `curl --cacert llama-swap-authority.pem https://name.local:8443/health`,
    or Python's `SSL_CERT_FILE`.
- **A new authority.** The authority's key stays in this Mac's Secure
  Enclave, so on another Mac, a restored backup included, the app makes a
  new authority, which devices must trust instead, and says so in its log.

### API keys

Without `apiKeys` in its config, llama-swap answers anyone who can reach it:
they can use its models, unload them, and read its logs. If it listens
beyond this Mac (`0.0.0.0`, or a LAN address), that's anyone on your network,
and on any network the Mac joins later. Even on `127.0.0.1` it's more than
you might think: llama-swap allows requests from any web page by default
(`Access-Control-Allow-Origin: *`), so a page open in your browser can use
it too, as can other users of this Mac; see [Web pages](#web-pages) to
narrow that. The app keeps those keys in your login keychain rather than in a
file, and hands them to llama-swap as environment variables, so your config
names a variable instead of holding the key:

```yaml
apiKeys:
  - "${env.LLSL_ADMIN}"
  - "${env.LLSL_CLAUDE}"
```

**Or let the app give them to llama-swap.** With **Config folder** set to
**Managed by the app** on the General tab, tick **Require these keys in
llama-swap** on the API Keys tab. The app then writes them into
`api-keys.yaml` in its config folder each time it starts llama-swap, so
your config needs no `apiKeys` at all, and each key can be limited to parts
of llama-swap (see below). From llama-swap v282 (or v281 with a key
limited), that file gives llama-swap `auth:` hooks, so your own config can't
list `apiKeys` as well; with v281 and no key limited, it gives `apiKeys`, so
your config can't have `auth:` hooks. llama-swap refuses a config that gives
it keys both ways, and Start and Restart say so: move those keys to the API
Keys tab. `auth:` hooks of your own do add to the app's `auth:` hooks, yours
first.

An authFile of your own (one your `auth:` hooks read) is checked before a
restart from llama-swap v285, whose `-validate` reads authFiles: a broken one
is reported and the running llama-swap left alone, as for a broken config.
Up to v284 it isn't: a broken one lets the restart go ahead, and llama-swap
then fails to start, and says why in its log. The app checks the file it
writes itself, with any version.

![Settings, API Keys tab: the keys, each with its access, Require these keys in llama-swap, the key the app uses, and what the selected key may use](docs/images/settings-keys.png)

1. In **Settings… → API Keys**, click **+** for each key. It gets a new
   random key; name it to match the config (`ADMIN` for `LLSL_ADMIN`), or
   paste a key you already use. **Generate** makes a new random key for the
   selected one.
2. To give a key to a client, select it and click **Copy**, or **Show** to
   see it.
3. Save. The first time, let the app restart llama-swap.

#### What a key may use

From llama-swap v281, with **Require these keys** on, each key can be
limited. Select it, and under **What … may use**, choose **Only what's
ticked**:

- **The web UI, its logs, and unloading and pausing models:** signing in to
  llama-swap's UI, its activity and logs (llama-swap's `operator` grant).
- **Models, through the API (/v1/…):** chat, completions, embeddings and
  the rest, for the models below (`inference`).
- **Model servers directly (/upstream/…):** each model's own server, such as
  llama-server's own page (`upstream`).
- **Models:** the models those two may reach, one pattern per line: `*`
  matches within one part of a model's name, `**` across parts, so `**` is
  every model, and a peer's models are `peer/model`. `/v1/models` lists only
  those a key may use.

A chat app needs only **Models, through the API** with `**`; its Playground
in llama-swap's UI needs the web UI too. The key the app uses always has
everything, since it reads llama-swap's events and logs, and unloads and
pauses models. A key that isn't limited has everything, as before.

**No restart.** From llama-swap v282 (v281 while a key is limited), the
app gives llama-swap the keys in a file, `auth.yaml`, beside its config
folder, which llama-swap reads again by itself within a few seconds of a
change. So adding, removing or changing a key, or what it may use, takes
effect without a restart, and models keep running. The app's own key is
the exception: it's in llama-swap's environment, so changing it (which key
**The app uses**, or its value) restarts llama-swap, and so does turning
**Require these keys** on or off while there are other keys. Otherwise, as
before, any change to the keys does.

What's in that file depends on llama-swap's version:

- **v282 and later:** each key's SHA-256, not the key, so the file is no use
  to anyone who copies it.
- **v281:** the keys themselves, since it can't read hashes, and only while
  a key is limited; otherwise the keys reach llama-swap as before. The file
  is readable only by you, and the API Keys tab says so.
- **Older:** no file; keys can't be limited, and a key that's limited isn't
  given to llama-swap at all, so it's refused rather than given everything.
  The same goes while the app can't tell llama-swap's version: it reads it
  when starting llama-swap, and if that fails, asks llama-swap once it's
  running, and its log says when a restart would give the keys their
  limits.

**Copy** puts the key (or a secret variable's value) on the clipboard the
way password managers do: only on this Mac, so Universal Clipboard doesn't
send it to your other devices; marked so that clipboard managers that follow
the usual convention (such as Raycast, Alfred and Paste) don't record it;
and cleared after 90 seconds, unless you've copied something else since.
Quitting the app clears it too. The time is on the **Tweaks** tab, from 10
seconds to 5 minutes, or **Never**, which leaves it there until something
else is copied, Quit included. The app never reads the clipboard: it only checks
whether anything has been copied since, which macOS tells it without
showing what.

- Every key's variable starts with `LLSL_`, so a key can't replace another
  variable llama-swap needs. The `env` preference can't use the prefix.
- Any key works for the app's own requests; **The app uses** picks which.
- A variable the config names but the app has no key for stops llama-swap
  from starting: Start and Restart report
  `environment variable 'LLSL_…' is not set` and leave the running
  llama-swap as it was.
- With keys set, **Open llama-swap UI** opens llama-swap's sign-in page:
  enter one of the keys, which a password manager can fill. A limited key
  needs the web UI box ticked to sign in. The browser stays signed in until
  the key is removed, until llama-swap restarts, or from v285, until the
  times on the Sign-In tab are up, and, if you choose, across restarts
  too (see [Browser sign-in](#browser-sign-in)); a config reload keeps it
  signed in. A llama-swap older than v281 has your browser ask instead: any
  user name, and one of the keys as the password.
- **The app checks.** Once llama-swap is ready, it asks it, without a key,
  for something that needs one. If llama-swap answers, the menu and
  `llsl status` (`warning`) say so when it matters: the app has keys that
  llama-swap's config doesn't list (so it ignores them), or llama-swap
  listens beyond this Mac with no key at all. Saving settings that would
  open it to the network without a key asks first, and so does turning off
  the managed keys while other machines can reach it.
- `llsl` never needs a key: it asks the app, which sends one.
- The keychain keeps each key encrypted on disk, and other programs can only
  read it with your permission. While llama-swap runs, the keys it gets
  through its environment are there, where your own programs could read
  them: with v282 and the app giving it the keys, only the app's own.

### Browser sign-in

From llama-swap v285, the **Sign-In** tab sets how long a browser stays
signed in to llama-swap's web UI, with **Config folder** set to **Managed by
the app**. It matters only while llama-swap requires an API key: with
none, there's nothing to sign in to.

![Settings, Sign-In tab: signed out after 1 day unused and after 30 days in all, Keep browsers signed in when llama-swap restarts ticked, and its secret hidden, with Generate, Show and Copy](docs/images/settings-signin.png)

- **Sign out when unused for:** a browser that hasn't used the UI for this
  long is signed out; using it renews the time. From 5 minutes to 365
  days, or **Never**. llama-swap's default is 7 days.
- **Sign out in any case after:** however much it's used, a browser is
  signed out this long after signing in. llama-swap's default is 30 days.
  It's never shorter than the time above: moving one slider past the other
  moves both.
- **Keep browsers signed in when llama-swap restarts:** without it,
  llama-swap seals its sign-in cookies with a key it makes each time it
  starts, so every restart signs browsers out, the restarts the app offers
  after a Save included. Ticked, the app makes a random secret (or paste
  your own: at least 32 characters), keeps it in your login keychain, and
  gives it to llama-swap in the variable `LLSL_UI_SESSION_SECRET`, so
  browsers stay signed in. llama-swaps given the same secret take each
  other's sign-ins. **Generate** makes a new one, which signs every browser
  out once; **Show** and **Copy** work as they do for keys. Unticking it
  keeps the secret in the keychain, unused, so ticking it again brings back
  the same one; Keychain Access can delete it ("Llama Swap Launcher:
  browser sign-in secret").

The app writes these into llama-swap's `ui.session`, in `ui.yaml` in its
config folder, each only when it isn't llama-swap's default. Your own
config can set `ui.session` instead, with the tab left at the defaults; set
differently in both, llama-swap won't load, and Start and Restart say so.
Changing the times takes effect when llama-swap rereads its config;
changing the secret needs a restart, which the app offers. A llama-swap
older than v285 ignores all of it, and the tab is greyed out.

### Secret environment variables

A variable whose value shouldn't sit in a file, such as `HF_TOKEN`, goes in
**Settings… → Secrets** instead of **Environment** on the General tab. llama-swap and the commands its config
runs get it the same way, but its value is kept in your login keychain, and
`prefs.json` holds only its name. **Show** reveals a value, and **Copy**
copies it as it does a key; a variable can't be both plain and secret, and
names starting with `LLSL_` are kept for API keys.

![Settings, Secrets tab: the secret environment variables, their values hidden](docs/images/settings-secrets.png)

### Logs

The **launcher log** has the app's own notes (lines marked `[launcher]`:
each start of llama-swap with its version, crashes, what `llsl` asked for,
and a note when llama-swap is newer than the version the app was tested
with) and its crash reports. llama-swap's output goes, as **Settings… →
Logs** says:

- **In the launcher log** (the default), among the app's notes.
- **In its own file**, exactly as llama-swap writes it, with nothing added:
  for a log collector (Splunk, Elastic) to read, especially once llama-swap
  writes structured lines.
- **Not saved.** The app still keeps its last 100 lines in memory, for the
  failure alert, `llsl logs` and the output `llsl` prints on a failure.

![Settings, Logs tab](docs/images/settings-logs.png)

The app's own checks are left out of llama-swap's output: its `/health`
checks, `llsl status`'s peer checks, and the once-a-minute look at
`/running` for **Mark models whose server program was updated**. In
llama-swap's own log and web UI, every request the app makes names it and
its version as the User-Agent (`llama-swap-launcher/0.3.8`), and the checks
as `llama-swap-launcher-healthcheck/0.3.8`. Each log is rotated at 10 MB,
keeping 5 old files.
Changes apply when you save, or, for hand edits of `prefs.json`, at
llama-swap's next start. A log in Desktop, Documents, Downloads, iCloud Drive
or on an external disk makes macOS ask the app for access, once; at login
nobody may be there to answer, so the app's own log folder is the safe
choice. If a log can't be opened, the app says so and keeps writing where it
was.

Up to version 0.1.2, the launcher log was called `llama-swap.log`; later
versions call it `launcher.log`, and an old `llama-swap.log` simply stops
growing.

### Notifications

With **Native notifications** ticked (Settings… → Tweaks; the default),
problems that need you come as macOS notifications:

| Notification | When |
|---|---|
| **llama-swap stopped with a problem**, **llama-swap couldn't start** or **macOS blocked llama-swap** (time-sensitive) | It kept crashing; it never ran (its files still missing after the wait at launch, say); or Gatekeeper refused it. Click it for the alert with llama-swap's last lines. |
| **llama-swap isn't responding** (time-sensitive) | It stopped answering the app's health checks. |
| ***model*'s GPU backend has failed** (time-sensitive) | A model's Metal backend failed, so every request to it fails. **Unload** unloads it; click it for the alert offering the same. |
| **llama-swap restarted** | It exited unexpectedly, and the app started it again. |
| ***model*'s GPU backend failed**, unloaded | The same, with `unloadOnGpuFault` on, so the app has already unloaded it. |
| **Llama Swap Launcher can't follow llama-swap** | llama-swap refused the app, over its API key for instance. |

Updates add three ordinary ones: a newer release found by the daily check,
a newer version installed that the app won't restart into by itself, and,
if you ask, the restart into one (see [Updates](#updates)). One more says
**The GPU's memory limit is set** once you've allowed its helper in System
Settings, since that finishes later than the Save (see
[GPU memory](#gpu-memory)).

These replace the alerts for the first and third problems. A notification goes
away when its problem does, and all of them when the app quits. **Not
responding** and **can't follow** wait until their problem has lasted 10
seconds, so a moment's break, such as llama-swap reloading its config after
a Save, posts nothing. Otherwise nothing notifies for what you did yourself
in the menu or Settings, for `llsl`'s requests (its caller gets the answer),
or for a pause.

macOS asks once whether the app may post them. After that, what gets
through is up to System Settings → Notifications → Llama Swap Launcher:

- **Persistent** keeps a notification on screen until you dismiss it;
  **Temporary**, the default, slides it into Notification Centre after a few
  seconds. Persistent suits problems you shouldn't miss.
- **Time-sensitive** ones get through a Focus only if the Focus allows
  them: in System Settings → Focus, add Llama Swap Launcher to the Focus's
  allowed apps, or turn on its intelligent breakthrough.

If macOS doesn't show the app's notifications, the alerts stay, so a
problem is never missed; the Tweaks tab says so under the box. Untick it
to have the alerts back: that also clears the app's notifications from
Notification Centre.

### Updates

The app can tell you when a newer release is out; it never downloads or
installs one itself. **Check for Updates…** in the menu, or `llsl
check-update`, asks at once. With **Check for updates daily** (Settings… →
Tweaks; off by default), it asks once a day, a minute after it opens and
then every 24 hours while it runs, or an hour after a check that failed (no
network, say: that's only a line in the launcher log).

A check is one request to GitHub's API
(`api.github.com/repos/alron/llama-swap-mac-launcher/releases/latest`),
naming the app and its version in its User-Agent, from your Mac's address;
a firewall such as Little Snitch asks about it once. A newer release shows
as **Version *x.y.z* Is Available…** in the menu, in `llsl status`, and,
from the daily check, as one notification per release (see
[Notifications](#notifications)). Each links to the release's page on
GitHub, a link the app makes from the version number rather than taking
one from GitHub's answer.

If Homebrew installed the app, it says so, as that copy updates with
`brew upgrade --cask llama-swap-launcher`. Otherwise, download the new zip,
quit the app, and replace it in Applications. When the last check was,
and what it found, is kept in `update.json` beside the preferences.

**Restart on update** (Settings… → Tweaks; on by default): when Homebrew
installs a newer version over the running app, the app restarts into it by
itself, about half a minute later, once llama-swap has no requests in
flight and no Settings window or other dialog is open. llama-swap is
stopped and started again; a pause carries over, whatever **Keep inference
paused when Llama Swap Launcher restarts** says, since you didn't choose
the restart, as long as **Keep inference paused when llama-swap restarts**
is on (the default). The app first checks the new copy's signature against its
own (its bundle ID and the team that signed it), and never opens a copy
that's half-copied or signed by anyone else. **Notify after an update
restart**, under it, posts a notification when it has.

It's only for a copy Homebrew manages: the Finder won't replace a running
app, so elsewhere the box is greyed out, with a link to these
instructions. With it off, or a copy replaced some other way (by `ditto` in
Terminal, say), the old version keeps running until you restart it: the
menu offers **Restart into Version *x.y.z***, and a notification, clicked,
does the same.

### GPU memory

On Apple Silicon the GPU shares the Mac's memory, and macOS lets it use
only part of it, without saying how much. A bigger model fits
if the GPU may use more. `sudo sysctl iogpu.wired_limit_mb=…` raises the
limit until the Mac restarts; **Raise the GPU's memory limit** (Settings… →
Tweaks) does it for you, and again at every startup. Set it in whole GB.

- **A helper that runs as root.** The setting needs root, so the app
  carries a small helper that macOS runs as root once you allow it. The
  first time you tick the box and Save, macOS asks: System Settings opens
  at General → Login Items & Extensions, where you turn on the app under
  **Allow in the Background**, with an administrator's password. The app
  waits up to 5 minutes, and sets the limit once it's allowed. The helper
  only ever sets this one limit, answers only the app (signed by the same
  developer, which the app checks of the helper in turn), and sets the
  limit again at every startup. It keeps the limit in `/Library/Application
  Support/com.my-wang.llama-swap-launcher.wired-limit/` and logs to
  `/Library/Logs/com.my-wang.llama-swap-launcher.wired-limit.log`.
- **Every change is confirmed** with Touch ID, an Apple Watch or your
  password, turning it off included. Declined, the limit stays as it was,
  and the rest of what you saved is kept. The limit isn't in the
  preferences file, and `llsl` only shows it, so nothing running as you
  can change it without that confirmation.
- **Bounds:** at least 8 GB, always leaving macOS 8 GB or more, and only on
  Macs with more than 32 GB. Settings suggests leaving more, and warns
  below that: 8 GB on Macs up to 64 GB, 12 on 96 GB, 16 on 128, 20 on 192,
  24 on 256, 32 on 512. With a big model loaded, a Mac left too little
  memory swaps or stalls.
- **Turning it off** (untick, Save, confirm) returns the GPU to macOS's
  default at once and removes the helper. macOS still lists the app under
  Allow in the Background, switched on: that's your permission,
  remembered, so turning the limit on again doesn't ask. Untick it before
  you delete the app, so the helper goes with it; `brew uninstall --zap`
  deletes its files. If you forgot, no harm is done: macOS drops the helper
  once the app is gone, and its default returns when the Mac restarts. Only
  the helper's file with the limit stays, which `--zap` removes (install
  the app again first, if you've uninstalled it). Installed again, the app
  starts with the box unticked, and turning the limit on asks for macOS's
  approval again, as the first time did. Turned off while the helper couldn't run (switched off in
  System Settings, say), the helper keeps its last limit, and applies it
  when it next starts, a moment before the app sets the one you've just
  saved.
- **Another LaunchDaemon setting the limit,** one of your own say: Settings
  notes a limit the app didn't set. Remove the other before ticking the
  box, so they don't both set it at startup.
- **Don't switch it off in System Settings.** macOS quits an app whose
  background item you turn off there, so the app quits, and llama-swap
  with it; untick the box in Settings instead. Switched back on, macOS
  often doesn't start the helper. If Settings still says it's waiting a few
  seconds later, Save again: the app registers the helper again, which
  starts it. System Settings' list flickers meanwhile.

## Files

| What | Where |
|---|---|
| The launcher log | `~/Library/Logs/com.my-wang.llama-swap-launcher/launcher.log` by default; see [Logs](#logs). |
| llama-swap's own log | `~/Library/Logs/com.my-wang.llama-swap-launcher/llama-swap.log` by default, when its output has a file of its own. |
| Preferences, the managed config folder (`llama-swap.d`), the API keys' file (`auth.yaml`), the certificate the app makes and its authority's (`certificate/`), control socket, pidfile, a kept pause (`paused`), the last update check | `~/Library/Application Support/com.my-wang.llama-swap-launcher/` |
| macOS's own preferences file for the app (the file chooser's size and last folder) | `~/Library/Preferences/com.my-wang.llama-swap-launcher.plist` |
| The GPU memory limit's helper | Its limit in `/Library/Application Support/com.my-wang.llama-swap-launcher.wired-limit/`, its log in `/Library/Logs/com.my-wang.llama-swap-launcher.wired-limit.log`; root's (see [GPU memory](#gpu-memory)). |
| API keys, secret variables and the browser sign-in secret | Your login keychain, as "Llama Swap Launcher: llama-swap API key LLSL_…", "Llama Swap Launcher: secret environment variable …" and "Llama Swap Launcher: browser sign-in secret" (Keychain Access can show and delete them). |

## Good to know

- **Local Network access denied?** Look in System Settings → Privacy &
  Security → Local Network, and turn on Llama Swap Launcher. The symptom is
  "no route to host" in llama-swap's log.
- **One llama-swap per address.** If something else is already listening on
  the listen address, such as a llama-swap you started some other way, or
  the other build of this app, the app refuses to start another and says
  what's holding it.
- **Crashes:** if llama-swap crashes, the app stops any model servers it left
  running (they'd otherwise keep their memory), then restarts it after 1, 2,
  4, 8 seconds. After five crashes within five minutes, it stops trying and
  tells you, with the last lines llama-swap wrote, which usually say why. If
  the app itself crashes, llama-swap usually stops with it, but its model
  servers don't; the next time the app opens, it stops them first.
- **llama-swap on a disk that mounts after login,** such as a ZFS pool, an
  external drive or a network share: when the app opens and llama-swap's
  binary (if Settings names one), its config, your own config folder, or,
  with HTTPS on, the certificate or its key isn't there yet, it waits for
  them, for up to 5 minutes, with the menu showing `waiting for its files`
  and the path; **Stop** ends the wait. Then it starts llama-swap as usual.
  If they're still missing after 5 minutes, it says which, and you can
  **Start** once the disk is mounted. `llsl start` and `llsl restart` wait
  along with it. Keep
  models on the same disk as the binary or the config, so that once those
  are there, the models are too. Only an opening waits: **Start** fails at
  once if a file is missing.
- **A llama-swap downloaded with a browser** may be blocked by Gatekeeper the
  first time. The app explains how to allow it.
- **A path with spaces in a model's command** needs quotes in llama-swap's
  config, where the path is used. llama-swap puts `${env.NAME}` values and
  macros into a model's `cmd` as plain text, then splits the `cmd` into
  arguments the way a shell does, so `/Volumes/My Disk/models` becomes two
  arguments. With `MODELS_HOME` set to the plain path in Settings:

  ```yaml
  macros:
    models: "${env.MODELS_HOME}"
  models:
    my-model:
      cmd: llama-server --port ${PORT} --model '${models}/my-model.gguf'
  ```

  Quoting the value in Settings instead also works, but the quotes then
  become part of the variable, for anything else that reads it (llama-swap's
  model servers inherit it). Quote in one place only: with both, the quotes
  end up in the path.
- **Open the app, don't run its executable.** Use the Finder, `open`, or
  `llsl`. Running `…/Contents/MacOS/llama-swap-launcher` directly isn't
  supported.

## Reporting a problem

![The Logs submenu, with Collect Diagnostics…](docs/images/menu-logs.png)

**Logs → Collect Diagnostics…** saves a zip, wherever you choose (the Desktop
is suggested), with what's needed to look into a problem:

- a summary: the app's and llama-swap's versions, macOS, the Mac's model,
  chip and memory, the state, how the app is set up (how many API keys, how
  many limited, and how llama-swap gets them), and the GPU's memory limit,
  with whether its helper answers;
- the status, as `llsl status -json` gives it;
- the preferences, llama-swap's config and its config folder's files, the
  API keys' `auth.yaml` with every key and hash left out, and the logs (each
  current file and the one before it, and the GPU memory helper's last 200
  lines);
- llama-swap's last 100 lines of output, from the app's memory.

Secrets are redacted first, in every file: the values of your API keys and
secret variables wherever they appear, keys and lists named like
credentials, `--api-key`-style flags, Authorization headers, variables named
like secrets, passwords in URLs, and anything shaped like a Hugging Face,
OpenAI, GitHub, Slack or AWS key. Your home folder becomes `~`, and your
user name, wherever else it appears, `<user>`. Still, look
the files over before you share them: no redaction can promise to catch
everything, the config has your hostnames and paths, and the logs can hold
prompts and replies. Nothing is ever
sent anywhere by the app.

## Security

To report a vulnerability, see [SECURITY.md](SECURITY.md).

What the app trusts, and what it doesn't protect against:

- **Its settings and llama-swap's config decide what it runs.** Anything
  running as your user can change either, and can reach `llsl`'s control
  socket, so it can make the app run any program: with the app's Local
  Network permission, with any file access macOS has granted the app, and
  with every API key and secret variable in its environment, without a
  keychain prompt. That's what a launcher is, as with a terminal; the app
  isn't a sandbox. Other users of the Mac can't: the socket and files are
  yours alone, and the app refuses other users' connections.
- **Agents:** for the same reason, an agent allowed to edit llama-swap's
  config and run `llsl restart` can run any command, outside whatever
  sandbox the agent runs in. Give an agent that only if you'd let it run
  commands. `llsl`'s output also carries text from elsewhere (request
  paths in log lines, a peer's error), which an agent reads as input.
- **The GPU memory helper runs as root,** once you've allowed it (see
  [GPU memory](#gpu-memory)). It does one thing: set
  `iogpu.wired_limit_mb`, within the bounds, which it checks again
  whatever it's sent, and again at startup. It answers only code signed as
  the app by the same developer, and the app accepts answers only from the
  helper signed so. Each change asks for Touch ID, an Apple Watch or your
  password, so it takes a person at the Mac.
- **The keychain protects keys at rest:** in files, backups and diagnostics
  they're never in plain text, with one exception: llama-swap v281's
  `auth.yaml` while a key is limited (see [What a key may use](#what-a-key-may-use)).
  From v282 that file holds only hashes. While llama-swap runs, the keys in
  its environment can be read by your own programs.
- **Encryption on the network is up to you.** llama-swap speaks plain HTTP
  unless you turn on [HTTPS](#https), so by default API keys and prompts
  cross the LAN unencrypted: on an untrusted network, use HTTPS, or keep
  llama-swap on `127.0.0.1`. With HTTPS, what crosses the network between
  clients and llama-swap is encrypted, but llama-swap's own requests to a
  peer with an `http://` URL still aren't. The certificate's private key is
  a file llama-swap reads: keep it readable by you alone (Settings warns
  otherwise). The app's own requests trust exactly the certificate you
  chose, whatever its names.
- **Keys matter even locally:** see [API keys](#api-keys) for what a
  llama-swap without them allows, on `127.0.0.1` too.
- **The internet:** the app itself connects to it only to check GitHub for
  a newer release, when you ask or with the daily check on (see
  [Updates](#updates)), and to a peer you've given an internet address,
  for Fetch Models. It never downloads or runs an update.

## Building from source

Needs Go 1.27.5 or later and Apple's Command Line Tools. Signing needs a
Developer ID Application certificate; notarizing needs a `notarytool`
keychain profile.

```sh
make test      # unit tests
make lint      # go vet, gofmt and staticcheck
make sec       # gosec
make vuln      # govulncheck
make dev       # build/Llama Swap Launcher Dev.app: separate bundle ID, signed, not notarized
make run       # build and open the dev app
make release   # build/release/Llama-Swap-Launcher-<version>.zip: signed, notarized, stapled
```

GitHub Actions runs the tests, the checkers and an ad-hoc build for every
push to `main` and every pull request, except changes to Markdown alone, on
macOS 15
([`.github/workflows/ci.yml`](.github/workflows/ci.yml), which also names
the checkers' versions). It holds no secrets: releases are signed,
notarized and published on the maintainer's Mac (`make release`, then `make
publish`), so the signing keys aren't on GitHub.

Override `SIGN_IDENTITY` (use `-` for an unsigned, ad-hoc build) and
`NOTARY_PROFILE` on the `make` command line. The dev app is a separate app,
**Llama Swap Launcher Dev**, with its own preferences, logs and Local Network
permission. Its `llsl` talks to it rather than to the release app.
`LLSL_BUNDLE_ID` overrides which app `llsl` talks to.

**Time-sensitive notifications need a provisioning profile** for the bundle
ID: a Developer ID profile from an App ID with the Time Sensitive
Notifications capability, as `packaging/profiles/<bundle id>.provisionprofile`
(git-ignored; `PROFILES` points elsewhere). With one, the build embeds it
and signs with the entitlements it grants
([`packaging/entitlements.sh`](packaging/entitlements.sh) checks it first);
without one, as in an ad-hoc build, the app signs without them and its
notifications post at the ordinary level.

**Forks and ad-hoc builds should use their own bundle ID** (`make
BUNDLE_ID=com.example.llama-swap-launcher …`). Under this one, an ad-hoc
build gets a new identity each time, leaving Local Network entries in System
Settings that can't be removed, and shares this app's folders, control
socket and keychain items.

## How it was made

Llama Swap Launcher was built with generative AI, and this is how.

- **The code, tests and documentation were written by Claude**, Anthropic's
  AI model, working in Claude Code under the maintainer's direction. Commits
  say so with a `Co-Authored-By: Claude` line.
- **The maintainer** set the goal, made the design decisions, and signs and
  notarizes the releases with their own Developer ID, on their own Mac. Every feature was
  tested on real Macs before it was committed, by hand or by Claude driving
  the real app.
- **Checks and reviews:** unit tests, tests against a real llama-swap,
  `go vet`, `staticcheck`, `gosec` and `govulncheck`, also run by GitHub
  Actions for every push and pull request. On top of those, reviews of the
  project by local models (Gemma 4 and Qwen 3.6) and by a second Claude
  model, whose accepted suggestions are recorded in
  [docs/done.md](docs/done.md).
- **[CLAUDE.md](CLAUDE.md)** is the working brief the AI sessions follow:
  the goal, each decision and why, and what was tried and found.
  [docs/roadmap.md](docs/roadmap.md) is what's left, and
  [docs/done.md](docs/done.md) what was done and how it was checked. They
  stay in the repository, so how the project was built is open to read.

## License

MIT; see [LICENSE](LICENSE). Not affiliated with the llama-swap project; just
a fan of it.
