# Taking the README's screenshots

What a fresh set needs, so nothing has to be worked out again each time. Keep
it current: when a feature changes the menu or a Settings tab, update that
shot's entry here in the same change.

The shots are taken by hand: macOS draws the menu itself, and the app has no
Screen Recording permission. This file is public, like the images: no machine
names, hostnames, your own domain or LAN addresses, in the shots or here. Your
own name and home folder may show; they're on GitHub and in the About panel
already.

## When

Retake the set with each major feature, not for every small change. Then look
at every shot against the app as it is, since an old one can go stale without
anyone noticing.

## Setting up

Once per session:

1. **The release app, installed with Homebrew,** at the version being
   documented, not the dev build. Its window then says
   `Saved in ~/Library/Application Support/com.my-wang.llama-swap-launcher/prefs.json`,
   and About shows the release's version.
2. **A llama-swap release,** so About shows a plain `vNNN`, not a source
   build's `vNNN-2-g581d29`.
3. **Dark appearance** (System Settings → Appearance), as every shot so far.
4. **A plain black desktop:** System Settings → Wallpaper → Colors, black.
5. **No desktop icons:**

   ```sh
   defaults write com.apple.finder CreateDesktop false && killall Finder
   ```

   (`defaults delete com.apple.finder CreateDesktop && killall Finder` brings
   them back.)
6. **L→S beside Apple's own menu-bar items** (⌘-drag it there), so no other
   app's item sits beside it. Fewest surprises on a Mac without other menu-bar
   items. An open menu can push other apps' items into the shot; those get
   filled with black afterwards.
7. **The stand-in certificate** for the HTTPS section: a throwaway chain for
   `*.home.example.com` from a made-up "Example Authority", in
   `~/cert-example/` (`example-bundle.crt`, `example.key`). If it's gone, ask
   Claude to make it again: a few `openssl` commands.

## Capturing

- **A menu:** open it, then ⌘⇧4 and drag a box around L→S and the menu, with
  some black around it.
- **A window** (About, Settings): ⌘⇧4 and drag a box around it, with black
  around it, as the earlier shots have.
- **Settings shots:** fields that would show personal details get edited for
  the shot, then **Cancel**. Never Save the stand-in values.
- Name each file as below, put them all in one folder, and tell Claude where.

## The shots

### The menu

| File | Set up | Shows |
|---|---|---|
| `menu.png` | llama-swap ready, two local models loaded (a request to each, from the Playground or `curl`, also shows their last speed). Launch at Login ticked. | The status with its pid, two models, Unload All Models, Stop, Restart, Pause All, Check for Updates…, the rest. |
| `menu-loading.png` | Ask for a large model (`llsl start -load <model>` in a terminal, or a request), and open the menu while it loads. | The arrow grey, the model `loading`. |
| `menu-stopped.png` | Stop llama-swap from the menu. | L→S faded; Start enabled, Restart and Pause All greyed out. |
| `menu-paused.png` | Pause All (or `llsl pause`). | L and S faded with the arrow in full colour; `paused`, its explanation, Resume All. Resume All afterwards. |
| `menu-logs.png` | Hover over **Logs**. | The submenu: open and show each log, Log Settings…, Collect Diagnostics…. |

### About

| File | Set up | Shows |
|---|---|---|
| `about.png` | About Llama Swap Launcher, with llama-swap running (a release shows a plain `vNNN`; a source build its git description, which is fine too). | The app's version and build date, llama-swap's version and build date, the licence and link. |

### Settings

Every Settings shot: the release app, any tab, edited as listed, then
**Cancel**. HTTPS throughout, as in 0.3.7's set: llama-swap on port 8443,
peers and web pages at `https://` addresses under `home.example.com` and
`example.com`.

| File | Set up | Shows |
|---|---|---|
| `settings-general.png` | **Binary** `/opt/homebrew/bin/llama-swap`, **Config file** `~/llama-swap/config.yaml`; **Config folder** Managed by the app; **Reload the config** ticked; **Listen on** `0.0.0.0`, **Port** `8443` (as the HTTPS shot has it); **Environment** a few plain examples, such as `HF_HOME` and `LLAMA_SERVER` `llama-server`; all four boxes at the bottom ticked. | The address and port as two fields. |
| `settings-secrets.png` | **Secret variables** `STUDIO_AUTH`, `BIG_STUDIO_AUTH` and others such as `HF_TOKEN` and `BACKEND_API_KEY` (masked). | Names that say what they're for: not `HF_TOKEN` as a peer's key, which an earlier shot had and taught the wrong thing. Since 0.3.8 the tab has only these; the API keys have their own. |
| `settings-keys.png` | **API keys** `LLSL_AUTH`, `LLSL_CLAUDE` and `LLSL_CHAT` (masked), **Require these keys** ticked, **The app uses** `LLSL_AUTH`; `LLSL_CHAT` selected, limited to **Models, through the API**, with `**` (or a pattern such as `qwen*`). llama-swap v282 or later, so the pane isn't greyed out and has no v281 warning. | The Access column (the app's key, one limited, one with everything) and the selected key's access. |
| `settings-peers.png` | Two peers: `studio`, `https://studio.home.example.com:8443`, turned off, and `big-studio`, `https://big-studio.home.example.com:8443`, selected; **Key** `BIG_STUDIO_AUTH`; a long **Wait for a reply** (7200). Some models listed and ticked, and one added by hand with **Add** (such as `my-unlisted-model`), so the grey **custom** label shows. | The peers table, the key and timeouts, the models with the custom column. |
| `settings-security.png` | **Web pages:** ticked, with example pages `http://localhost:3000` and `https://webserver.example.com` (never llama-swap's own address, which an earlier shot had), cookies ticked. **HTTPS:** ticked, the menu beside it on **Your own certificate** (since 0.3.10; the made certificate's buttons stay hidden then), **Certificate** `~/cert-example/example-bundle.crt`, **Private key** `~/cert-example/example.key`, **Address for links** a stand-in such as `medium-studio.home.example.com`, never this Mac's own name. **Listen on** must be `0.0.0.0` (General) for HTTPS to be usable. | Both sections; HTTPS's status line with `*.home.example.com, home.example.com, from Example Authority`, its expiry, and `Open llama-swap UI: https://medium-studio.home.example.com:8443/ui`, with no warning. |
| `settings-signin.png` (new in 0.3.10; its image line goes into the README's [Browser sign-in](../README.md#browser-sign-in) section with it, since `make screenshots` takes only the names the README uses) | **Sign out when unused for** 1 day, **Sign out in any case after** 30 days; **Keep browsers signed in when llama-swap restarts** ticked, the secret masked. llama-swap v285 or later, **Config folder** managed and **Require these keys** ticked, so the tab isn't greyed out and its hint doesn't mention keys. | The two sliders with their values and Never boxes, the box, the masked secret with Generate, Show and Copy, and the hint naming `ui.session`. |
| `settings-logs.png` | The defaults. | The logs' paths as `~/Library/Logs/…`. |
| `settings-tweaks.png` | Every box as you use them; **Raise the GPU's memory limit** ticked with a value. Best on a Mac where the limit is set, so its line says `In effect: N GB, set again by the app's helper at every startup.` | The clipboard time, the pause boxes, notifications, updates and the GPU memory limit. |

## After capturing (Claude's part)

1. **Convert:** `make screenshots DIR=<the folder>` takes each PNG there whose
   name the README uses, converts it to sRGB with `sips --matchTo` (so it
   looks the same in every browser), re-encodes it with Go's `image/png`
   (which drops the display profile, EXIF, XMP and capture time), writes it
   into `docs/images/`, and checks that nothing but the image is left. It
   lists anything it skipped, and any shot that wasn't in the folder.
2. **Look over every one** for anything personal: the privacy check before a
   push reads text, not images.
3. **Fill other apps' menu-bar items with black,** where any crept in, in
   pixels from the image's top left:

   ```sh
   go run ./packaging/screenshots fill docs/images/menu-paused.png 400,0,485,24
   ```

4. **Check the README** around each image: its alt text, and the paragraph
   describing it, against what it now shows.
5. **Record** the date and version in CLAUDE.md's screenshots note, and
   anything new learned here.
