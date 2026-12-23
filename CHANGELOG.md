# Changelog

What changed in each release. Versions before 0.2.1 were shared privately,
not published; they're listed for people who had them.

## Unreleased

- Tested with llama-swap v286. Its video jobs (`/v1/videos`) count as
  requests in flight until their results are downloaded, so Restart on
  update, a renewed certificate's restart, and `llsl restart` and `stop`
  without `-force` wait for them, as for any request.

## 0.3.10 (2026-12-19)

- **A Sign-In tab, for how long browsers stay signed in to llama-swap's
  web UI** (llama-swap v285 or later, with **Config folder: Managed by the
  app**): signed out after a time unused (llama-swap's default is 7 days)
  and after a time in all (30 days), each from 5 minutes to 365 days, or
  never. Tick **Keep browsers signed in when llama-swap restarts**, and the
  app gives llama-swap a secret, kept in your login keychain, so a restart,
  such as the one the app offers after you save Settings, no longer signs
  your browser out.
- **HTTPS with a certificate the app makes (beta).** On the Security tab,
  **Made by the app (beta)** serves llama-swap over HTTPS with a certificate
  for this Mac's own names (`localhost`, `127.0.0.1`, `::1` and its
  `name.local`), so HTTPS on `127.0.0.1` works too. The app signs it with a
  certificate authority of its own, whose key is made in this Mac's Secure
  Enclave and never leaves it, and which is limited to those local names. The
  certificate lasts 90 days; the app makes the next one a month early, and
  restarts llama-swap to use it while nothing is loaded. **Trust on This
  Mac…** trusts the authority here, and **Export Authority Certificate…** or
  `llsl ca` gives it to other devices. Beta: it rests on parts that are new.
- **Your own certificate's renewal is noticed:** when its files change, a
  notification offers to restart llama-swap, which reads them only when it
  starts; and as the certificate llama-swap serves nears its end,
  notifications say so, 14, 7, 3 and 1 days before.
- **A pause outlasts a restart only as the Tweaks settings say, with
  llama-swap v285 too,** which keeps a pause in its store when its config
  has one (`store.path`). With **Keep inference paused when llama-swap
  restarts** off, or after quitting and reopening the app without **Keep
  inference paused when Llama Swap Launcher restarts**, the app resumes a
  pause llama-swap kept, as it already paused llama-swap again when one was
  kept. A model paused on its own in llama-swap's web UI is left as it is.
- **Fixed: a limited API key could get everything** when the app couldn't
  read llama-swap's version as it started it, as after a reboot, when a
  first run can take longer than the app waited: it then gave llama-swap
  every key as plain `apiKeys`, limits and all lost, until llama-swap next
  restarted. Now a limited key is never given to llama-swap without its
  limits: with a llama-swap older than v281, or one whose version is
  unknown, it's left out, and refused. The app also waits longer for the
  version, tries again, and logs it when it can't tell; then it asks the
  running llama-swap, so About, Settings and `llsl status` have it, and the
  log says when a restart would give the keys their limits.
- **After llama-swap exits unexpectedly, the app checks its config before
  restarting it,** as it already did for every start of its own. After an
  upgrade, a llama-swap can refuse the config it ran with; the app now
  stops at once and says why, rather than restarting into the same
  failure until it gives up.
- Tested with llama-swap v285, whose `-validate` now checks an authFile too,
  so a broken one of your own is caught before a restart.

## 0.3.9 (2026-12-17)

- **Fixed: llama-swap after v284 refused the app's API keys,** and didn't
  start ("grant \"root\" was removed"). The app gave each key with full
  access llama-swap's `root` grant, which llama-swap's development version
  has removed, and which its next release, v285, won't have. The app now
  lists the grants instead, as llama-swap does: `operator`, `inference`,
  `upstream`, `model: "**"`, and from v284 `allowHeaderFlag: "*"`. Keys
  limited on the API Keys tab were never affected.
- Tested with llama-swap v284. A peer that wants a key needs one on the
  Peers tab: from v284, llama-swap no longer passes on the key your client
  sent it.

## 0.3.8 (2026-12-12)

- **API keys with limited access** (Settings → API Keys, a new tab, with
  llama-swap v281 or later): each key can be limited to the web UI and
  management, the models through the API, the model servers directly, or
  any of them, and to the models matching patterns such as `qwen*` (`**`
  for all). A chat app's key can then use the models without reading logs
  or unloading them. The key the app uses keeps everything.
- **API key changes without a restart:** the app gives llama-swap its keys
  in a file of their own, which llama-swap reads again by itself, so
  adding, removing or changing a key, or what it may use, takes effect at
  once, and models keep running. With llama-swap v282 or later the file
  holds only each key's SHA-256, never the key. Only the app's own key is
  in llama-swap's environment.
- With the app giving llama-swap its keys, from v282 (or v281 with a key
  limited), llama-swap's own config can't list `apiKeys` too: Start and
  Restart say so, and to move those keys to the API Keys tab.
- Built with Go 1.27.5, which fixes four vulnerabilities in Go's standard
  library; none is serious for an app that only makes requests to
  llama-swap and its peers.
- Tested with llama-swap v282. Since v281, its web UI signs you in with a
  form, which password managers can fill, in place of the browser's login
  prompt. The README describes it under API keys.

## 0.3.7 (2026-11-28)

- **HTTPS** (Settings → Security, off by default): llama-swap can serve
  HTTPS with a certificate and key you have, such as one from a public
  authority for a name on your network. It's offered while llama-swap
  listens beyond this Mac, since a certificate can't name `127.0.0.1`. The
  app checks the pair when you save, and says what it read: the
  certificate's names, its issuer, when it expires, and the address Open
  llama-swap UI will use. The app's own requests trust exactly that
  certificate; browsers, scripts and peers then need `https://`. `llsl
  status` shows it, and the JSON has an `https` object. See
  [HTTPS](https://github.com/alron/llama-swap-mac-launcher#https).
- Settings → General shows the listen address as two fields, **Listen on**
  and **Port**. Ticking HTTPS changes port 8080 to 8443, as llama-swap's own
  default does, and unticking changes it back; any other port stays.
  `prefs.json` still keeps `listen` as one value. A file with the new
  `https` setting can't be read by an older version: remove that key to go
  back.
- The GPU memory limit no longer shows a figure for macOS's default ("about
  78 GB"): it was Metal's estimate of what the GPU should use, not the
  limit itself, and nothing reports that. `llsl status -json` drops
  `gpuMemory.defaultMB`.
- Tested with llama-swap v277. Its security fix (cross-site requests that
  carry a browser's login are refused) closes the gap the README described
  under Web pages, which now says so.

## 0.3.6 (2026-11-10)

- **llama-swap on a disk that mounts after login,** such as a ZFS pool, an
  external drive or a network share: when the app opens before the disk is
  there, it now waits up to 5 minutes for llama-swap's binary, config and
  config folder, with the menu showing `waiting for its files` and the
  path, then starts it. It used to fail at once, with an alert, and leave
  llama-swap stopped. `llsl start` waits along with it, and **Stop** ends
  the wait. See
  [Good to know](https://github.com/alron/llama-swap-mac-launcher#good-to-know).

## 0.3.5 (2026-11-08)

- **Fetch Models** (Settings → Peers) now removes models the peer no
  longer serves, ticked or not, and names them; **Cancel** brings them
  back. Models you add by hand with **Add** are marked **custom**, kept in
  their own list (`customModels` in `prefs.json`), and never removed by a
  Fetch. A Fetch that fails, or finds no models at all, removes nothing.
  Models you added by hand before this version count as the peer's: if a
  Fetch removes one the peer doesn't list, **Add** it again, or **Cancel**.
- **llama-swap isn't responding** no longer flashes up and away, its sound
  cut off, after a Save that changes the peers or anything else llama-swap
  reloads by itself: the reload breaks the app's connection for a moment.
  That notification, and **Llama Swap Launcher can't follow llama-swap**,
  now wait until their problem has lasted 10 seconds.
- Tested with llama-swap v271, so the launcher log no longer notes v270 or
  v271 as newer than the app was tested with.
- Small fixes from security reviews of 0.3.4, none reachable by anything
  else on the Mac:
  - A Save could have returned the GPU's memory limit to macOS's default
    without asking for Touch ID or your password, had macOS's limit been
    unreadable when Settings opened. Now it leaves the limit as it is.
  - **Check for Updates…** quotes at most 40 characters of a release tag
    it can't read, so a bad answer can't fill an alert or the log.
  - Setting the GPU's memory limit gives up after about 15 seconds when
    the helper can't be reached, as meant, rather than up to 21.

## 0.3.4 (2026-11-06)

- **Raise the GPU's memory limit** couldn't be turned on in 0.3.3: on a
  Mac where it had never been used, Settings said "The app's helper is
  missing from it: install the app again" and greyed the box out, though
  the helper was there. macOS reports a helper that has never been set up
  as not found, which the app took for missing. Now it sets the helper up
  the first time you tick the box and Save.

## 0.3.3 (2026-11-06)

- **Raise the GPU's memory limit** (Settings → Tweaks, off by default), so
  bigger models fit: the app sets `iogpu.wired_limit_mb`, in whole GB, and
  sets it again at every startup, through a small helper that macOS runs as
  root once you allow it in System Settings → General → Login Items &
  Extensions. Every change asks for Touch ID, an Apple Watch or your
  password. It always leaves macOS at least 8 GB, suggests leaving more by
  the Mac's size, and isn't offered on Macs with 32 GB or less. Unticking
  returns macOS's default and removes the helper; untick it before
  uninstalling. `llsl status` shows the limit, and only Settings changes
  it. See
  [GPU memory](https://github.com/alron/llama-swap-mac-launcher#gpu-memory).
- **Restart on update** (Settings → Tweaks, on by default): when Homebrew
  installs a newer version over the running app, the app restarts into it
  by itself, once llama-swap has no requests in flight, keeping a pause. It
  checks the new copy's signature first. With it off, the menu's **Restart
  into Version *x.y.z***, or a notification, does it when you choose.
  **Notify after an update restart** says when it has (off by default).
- **Homebrew:** `brew install --cask alron/llama-swap-mac-launcher/llama-swap-launcher`,
  after `brew trust --cask` for it; see
  [With Homebrew](https://github.com/alron/llama-swap-mac-launcher#with-homebrew).
- **Check for Updates…** in the menu, and `llsl check-update` (exit 9 when
  a newer release is out), ask GitHub whether a newer release of the app is
  out; **Check for updates daily** (Settings → Tweaks, off by default) asks
  once a day, with one notification per release. A newer release shows in
  the menu and in `llsl status`, with a link to its page; the app never
  downloads or installs anything. If Homebrew installed the app, it says to
  update with `brew upgrade`. See
  [Updates](https://github.com/alron/llama-swap-mac-launcher#updates).
- **macOS notifications for problems** (Settings → Tweaks, **Native
  notifications**, on by default). llama-swap stopping with a problem or not
  responding, and a model's GPU backend failing, are time-sensitive, so they
  get through a Focus that allows the app; a GPU fault's has an **Unload**
  button. A restart after a crash, a faulted model unloaded automatically,
  and llama-swap refusing the app are ordinary ones. They replace the alerts
  for a failure and a GPU fault (clicking one opens its alert), and go away
  when the problem does. macOS asks once whether the app may post them; see
  [Notifications](https://github.com/alron/llama-swap-mac-launcher#notifications)
  for keeping them on screen and letting them through a Focus.
- **Keep inference paused when Llama Swap Launcher restarts** (Settings →
  Tweaks, off by default): with it and the box above it ticked, a pause
  outlasts quitting and reopening the app, an upgrade, or a restart of the
  Mac with Launch at Login, until **Resume All** or `llsl resume`. A pause
  from llama-swap's web UI counts too.

- Settings' tables: the text in each row is centred in it, where most of
  it sat at the row's top.
- Settings → Secrets: **+** under the API keys starts editing the new key's
  name, as it does under the other tables, where it needed a click.
- In Settings' tables, **Tab** moves from a name to its value, and on to
  the next row, as in a spreadsheet; **Shift-Tab** goes back. It used to
  end the edit. **Return** on a selected row starts editing it, as in the
  Finder, rather than saving, and Tab into a table with nothing selected
  selects its first row, so you can see where you are.
- A long API key name no longer makes the Settings window wider: **The app
  uses:** shortens it with "…".
- Settings shows paths in your home folder as `~/…`, the logs' default
  places included, and saves them so.
- **Settings**, **About** and **Collect Diagnostics…** take the keyboard
  when you open them. The first Settings after the app was opened with
  `open`, or at login, showed in front, but typing still went to the app
  you were in.

## 0.3.2 (2026-11-01)

- **Pause All** and **Resume All** in the menu, and `llsl pause` and
  `llsl resume` (llama-swap v268 or later): pausing unloads every model on
  this Mac and turns requests for them away until resumed, freeing its
  memory and GPU while llama-swap keeps running. Peer models still work,
  and a pause from llama-swap's own web UI shows in the menu too. While
  paused, only the menu bar's letters are faded, `llsl status` says
  `paused` and exits 8 (new), and so does a `-load`. The app pauses
  llama-swap again after any restart it makes, unless **Keep inference
  paused when llama-swap restarts** (Settings → Tweaks) is off.
- **Start** and **Stop** are one menu item, showing whichever applies.
- **Copy** (Settings → Secrets) copies the selected API key or secret
  variable, the way password managers do: only on this Mac, kept out of
  clipboard managers' histories, and cleared after 90 seconds unless you've
  copied something since, and when the app quits. The time, or Never, is
  on the new **Tweaks** tab. The app never reads the clipboard.
- On the Secrets tab, **−**, **Generate** and **Show** are greyed out until
  a row is selected, as Copy is (and **−** under Environment too).
- Settings → Peers: the note beside **Key** is no longer cut off when a
  secret variable has a long name (since 0.3.1). It's shorter, and says
  what matters, that the key is sent to the peer with every request; the
  rest is in its tooltip.
- Settings' tables (Environment, the API keys, the secret variables and the
  peers) show four rows, where some showed two and a half. The models list
  shows four instead of five, and the window is a little taller.
- **About** shows llama-swap's build date, and its whole version for a
  build from source (`v269-2-g581d29`), so only a release reads as a bare
  `v269`. The lines under the version are in the version's size, and the
  license sits apart, so it doesn't read as llama-swap's.
- Every request the app makes to llama-swap, and to a peer for Fetch
  Models, names the app and its version as its User-Agent
  (`llama-swap-launcher/0.3.2`) rather than Go's default. The once-a-minute
  check for outdated model servers is now left out of the app's copy of
  llama-swap's log, like the health checks.
- Tested with llama-swap v269.

Upgrading: quit the running app before replacing it. Going back to 0.3.1
after changing how long a copied secret stays, or turning off keeping a
pause, means removing `clipboardClearSeconds` or `keepPausedOnRestart` from
`prefs.json` by hand, since older versions refuse keys they don't know.

## 0.3.1 (2026-10-24)

- **Environment** (Settings → General) is a table with **+** and **−**, like
  the secret variables, rather than a box of `NAME=value` lines. A name
  listed twice is now refused instead of the last one winning.
- **Turn a peer off** (Settings → Peers) with the checkbox beside its name,
  without removing it: llama-swap stops offering its models, and the app
  keeps everything else for when it's ticked again. Going back to 0.3.0
  after turning one off means removing `"disabled": true` from
  `prefs.json` by hand, since older versions refuse keys they don't know.
- **Settings is shorter:** the explanations that sat in grey under the
  fields are tooltips now, on each field and its label. Warnings, such as
  what listening on `0.0.0.0` exposes, stay on screen.
- With **Reload the config when it changes** on, saving a change to
  **Require these keys**, the peers or the web pages no longer asks to
  restart llama-swap: the app writes its files, and llama-swap reloads them.
  While llama-swap is serving a request it still asks, since a reload cuts
  requests off and a restart lets them finish. Either way, every model is
  unloaded. Settings no longer offers a restart for peer or web-page changes
  that don't apply, without the managed config folder or for a peer that's
  off.
- Built with Go 1.27.3, which refuses a list of intermediate certificates
  that are no longer trustworthy, for the few systems whose own trust store
  hasn't caught up. The app checks certificates only when Fetch Models asks
  an HTTPS peer what it serves.
- Tested with llama-swap v266.

## 0.3.0 (2026-10-18)

The start of the 0.3 series: settings the app manages for llama-swap, so
less of it needs editing by hand.

- **Config folder** (Settings → General): llama-swap can also read a folder
  of config files. Choose your own, or let the app keep one for the
  settings it manages.
- **Require these keys in llama-swap** (Settings → Secrets): with the app's
  folder, the app lists its API keys in llama-swap's `apiKeys` for you, so
  your config needs no change to require them.
- **Peers** (Settings → Peers): with the app's folder, add llama-swap's
  peers, other llama-swaps or servers like OpenRouter, without editing its
  config. A peer's key is one of your secret variables. **Fetch Models**
  asks the peer what it serves, and a checklist with a filter picks the
  ones to offer, however long the list. A peer's timeouts for a reply, a
  connection and keep-alive can be raised for slow machines or long
  prompts.
- **Web pages** (Settings → Security): with the app's folder, limit which
  web pages may use llama-swap from a browser, which by default is any
  page. Cookies and Authorization, Private Network Access and the preflight
  cache time can be set for the pages listed.
- **Reload the config when it changes** replaces the Extra arguments field,
  whose only use was `-watch-config`. Other arguments, for flags newer than
  the app, can still go in `prefs.json` by hand, and Settings shows them.
- `llsl status` shows the config folder, and its JSON has `configDir`,
  `managedConfig` and `apiKeysRequired`, as the running llama-swap was
  started.
- Saving settings that open llama-swap to other machines asks first when
  the app has API keys it isn't listing for llama-swap.

Upgrading: an existing `-watch-config` becomes the new checkbox, ticked.
Going back to 0.2 afterwards means removing the new keys from `prefs.json`
by hand (`watchConfig`, `configDirMode`, `configDir`, `manageApiKeys`,
`peers`, `cors`): 0.2 refuses keys it doesn't know.

## 0.2.2 (2026-10-15)

- Tested with llama-swap v265.
- Settings: the Environment field's hint says values are used exactly as
  typed, quotes included, and the README explains how to use a path with
  spaces in a model's command.
- Built with Go 1.27.2, which fixes eight vulnerabilities in Go's standard
  library. None of them is reachable in how the app uses it: they're in
  HTTP servers, HTTP/2 and TLS (the app is an HTTP client that talks plain
  HTTP to llama-swap), a proxy's CONNECT (the app uses no proxy), and header
  parsing, which would need llama-swap itself to send malicious headers.

Upgrading: quit the running app before replacing it.

## 0.2.1 (2026-10-04)

The first public release.

Llama Swap Launcher is a menu-bar app that runs
[llama-swap](https://github.com/mostlygeek/llama-swap) for you, so its
connections to other machines on your LAN work under macOS's Local Network
privacy however it's started: from tmux, a script or an AI agent too. It
comes with `llsl`, a command-line tool for scripts and agents. See the
[README](https://github.com/alron/llama-swap-mac-launcher#readme) to install and use it.

It needs macOS 15 or later on Apple silicon, and llama-swap v252 or later
(tested with v262), installed separately.

This release fixes what a security assessment found in 0.2.0:

- **The zip works with `unzip`.** Unpacked with `/usr/bin/unzip` rather than
  the Finder, 0.2.0's app failed its signature check.
- **Collect Diagnostics redacts more:** secrets in comment lines, multi-line
  values, `x-api-key` and other credential headers, `curl -u`, `NAME=value`,
  JSON inside a line, and more token formats. Every environment variable's
  value is blanked in the copy of the settings.
- **A warning when llama-swap can be used without a key:** in the menu and
  in `llsl status`, when the app has API keys that llama-swap's config
  doesn't ask for, or llama-swap listens beyond this Mac with none. Settings
  asks before a change that would open it to the network without a key.
- The app's requests to llama-swap no longer go through a proxy set in the
  environment, which could have sent the API key off the Mac.
- A client could keep its requests out of the saved log by sending the app's
  health-check User-Agent. Only the app's own health checks are left out
  now.
- The health monitor stops as soon as llama-swap exits, rather than sending
  the API key to whatever takes the port next.
- `llsl status` shows control characters in text from the network as
  escapes, so it can't redraw the terminal.
- Alerts no longer fail on text that isn't valid UTF-8.
- A second copy of the app can't stop the first one's llama-swap. Requests
  to the control socket are limited in size, and logs aren't opened through
  a symbolic link.
- A warning when the app is run straight from Downloads, where macOS runs it
  from a temporary location that Launch at Login can't use.
- [SECURITY.md](https://github.com/alron/llama-swap-mac-launcher/blob/main/SECURITY.md), and a Security section in the README: how to
  report a problem, and what the app trusts.

Upgrading: quit the running app before replacing it. Settings, keychain
items and the Local Network permission carry over.

## 0.2.0 (2026-10-04)

- **Settings** (renamed from Preferences, as macOS names it) has tabs:
  General; Secrets, for llama-swap API keys and secret environment
  variables, kept in your login keychain rather than in a file; and Logs.
- **API keys:** the app passes them to llama-swap as `LLSL_<NAME>`
  variables for its config's `apiKeys`, and sends one with its own
  requests, so it works with a llama-swap that requires keys.
- **Logs:** the launcher's notes and llama-swap's output share
  `launcher.log` by default; llama-swap's output can have its own file or
  not be saved. Upgrading from 0.1.x, `llama-swap.log` stops growing.
- **About Llama Swap Launcher**, with the app's and llama-swap's versions.
- **Collect Diagnostics…** saves a redacted zip for bug reports.
- **The menu** shows the last request's speed beside each model, the last
  GPU fault, and why llama-swap is refusing the app (a missing key, a
  llama-swap too old). Failure alerts include llama-swap's last lines, and a
  busy port names the program holding it.
- **`llsl`:**
  - `restart`, `stop` and `unload` refuse while requests are in flight
    (exit 7), unless given `-force`;
  - `-load` waits until the model is really ready, and refuses a peer's
    model;
  - `status` checks each peer;
  - `logs -launcher` shows the launcher log;
  - `llsl` warns when the app running is a different version.
- **Optional:** unload a model automatically when its GPU backend fails,
  and mark a model whose server was updated on disk since it loaded.
- If the app crashes, the next launch also stops the model servers its
  llama-swap left running.
- The control socket is now `ctl`, so longer user names work. `llsl` from
  0.2 recognises an app from 0.1.x still running and says to quit it.

## 0.1.2 (2026-09-30)

The Preferences dialog.

## 0.1.1 (2026-09-29)

The app icon, and the status-coloured **L→S** in the menu bar.

## 0.1.0 (2026-09-28)

The first build: the menu-bar app, the health monitor and `llsl`.
