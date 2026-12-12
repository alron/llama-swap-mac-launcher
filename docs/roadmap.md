# Roadmap

The open TODO items, grouped by the release they're meant for. Finished items are in [done.md](done.md), and [CLAUDE.md](../CLAUDE.md) is the project's brief: a section named here (Components §1, "Signing, notarization, distribution") is CLAUDE.md's. An item cited by number that isn't here is in done.md.

Items keep their numbers; a new one takes the next, from 96. When one is done, it moves to done.md, in number order, with what was built and how it was verified, and CLAUDE.md's list of open items changes with it. A review adds its findings here as a dated group, introduced by what it covered and how. Like CLAUDE.md, this file is public: keep personal details out of it.

## Next release

0.3.7 was published on 2026-11-28: HTTPS with the user's own certificate (item 35), and no Metal figure for macOS's GPU memory default (item 92). 0.3.6 (2026-11-10) waits at launch for llama-swap's files on a disk that mounts after login (item 91); 0.3.5 (2026-11-08) has Fetch Models remove what a peer no longer serves (item 88), stops a config reload flashing a notification (item 89), and fixes what three security reviews of 0.3.4 found (items 81 to 87). The finished items are in [done.md](done.md). Planned for the next release: item 96, API keys with limited access. The next big step after it is 0.4 ([below](#04), item 47).

<!-- Item 96 starts a list of its own. -->
96. **API keys with limited access, through llama-swap's `authFile`** (the maintainer, 2026-12-11; for the next release: v281's `authFile` with the keys themselves, and v282's with their hashes, from the maintainer's llama-swap pull request #1449; decided by the maintainer, 2026-12-11, below).
    - **What llama-swap has** (read in v281's guide, `docs/kb/guides/api-integration/api-keys-and-auth.md`, and its source, 2026-12-11; v282's hashed keys, 2026-12-12):
      - **`auth:`,** a list of hooks run in order until one allows the request: `apiKeys` (every key gets `root`, which is everything; the top-level `apiKeys` is shorthand for this hook), `authFile`, and `allow` (everything, and only last). `apiKeys` and `auth` can't both be set.
      - **An `authFile`** (at an absolute `path`) lists `roles` and `keys`, each key with a name, the key and its grants: `root`; `operator` (the web UI, `/api/*`, the logs, `/metrics`, `/running`); `inference` and `upstream`, which reach only the models a `model: <pattern>` grant matches (`**` for all of them; a peer's as `<peer>/<model>`). The logs name the key, never show it.
      - **It's re-read** on requests, at most every 2 seconds, by its path, and parsed again only when a SHA-256 of its contents changed (`hook_authfile.go`). So keys come and go without a reload, and a file replaced by a rename is seen, at the first request after the change. Invalid at start, llama-swap doesn't start; invalid while running, every key in it is refused, and the hooks after it still run.
      - **Hashed keys (v282):** a key's `key` takes a prefix: `sha256:` and the key's SHA-256 in 64 hex digits, either case; `plain:` or none for the key itself; any other prefix makes the file invalid, and so does a `sha256:` that isn't 64 hex digits, or is the hash of nothing or of a line ending alone. A key with a colon must be written `plain:<key>`, or the part before the colon is read as a prefix.
      - **`-validate` doesn't read the authFile** (v281 and v282): it only loads the config, and the hooks, which read the file, are built when the server starts. So it passes a config whose authFile is missing or invalid, which llama-swap then refuses to start with, and a Restart with the user's own authFile stops the running llama-swap before finding out. The maintainer's fix is llama-swap pull request #1453 (2026-12-12): `runValidate` builds the hooks too (`auth.NewHooks` with no logger; the `authFile` hook reads and checks the file when built, starts no goroutine, and never quotes a key), and a failure is exit 1 with startup's wording, "building auth hooks: …", which Start and Restart show as they show any refusal. Once a release has it, the app relies on `-validate` for a user's own authFile from that version on; it checks the file it writes itself either way, for v281 and v282.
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
    - **Built 2026-12-12,** waiting for the maintainer's hands-on test: `authfile.go`, the supervisor's `AuthFile`, the `apiKeyAccess` preference, and the API Keys tab. Tested by `TestManagedAuthFileReal` against v282 (hashes, the app's key through its own hook, a limited key's models and refusals, a change applied without a restart, a broken file leaving the app's key working; v281's plain keys untested, with no v281 at hand), and the dialog by a test program drawing the tab (it fits under the Peers tab's height). **Before the release:** `settings-keys.png` is new (the README shows it; `docs/screenshots.md` says how), and `settings-secrets.png` is no longer shown.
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
      - **A user's own `apiKeys` or `auth`:** llama-swap refuses both set, and joins `auth` lists from several files in filename order (`-config-dir`); check how the user's config and the managed folder combine against the release, and say so in Settings as Require these keys does today.
      - **Collect Diagnostics:** leaves the file's keys out, hashes included.
    - **Tested by:** a `TestManagedAuthFileReal` against the release (keys against v281, hashes against v282): a limited key refused a model outside its patterns and the UI, the app's key unaffected, a broken file leaving the app's key working, and a key added and revoked without a restart.

## Blocked

<!-- Item 93 starts a list of its own. -->
93. **Keys for model servers, through llama-swap's `proxyApiKey`** (the maintainer, 2026-11-13; **blocked** on the maintainer's `proxy-api-key` branch of their llama-swap fork reaching a llama-swap release; it cites llama-swap's issue #1103, with no pull request yet. The maintainer runs it on v281 and means to submit it after issue #1448, item 96's, 2026-12-11).
    - **What the branch adds:** `models.<id>.proxyApiKey`, the key llama-swap presents to a model's own server, for one started with a key of its own (llama-server reads `LLAMA_API_KEY`).
      - It's sent as `Authorization: Bearer` and `x-api-key` on every request llama-swap makes to that server, health checks and capability detection included, and replaces any key the client sent.
      - So a browser signed in to llama-swap's UI (with the Basic dialog, or v281's form; item 53) can use the Playground and `/upstream/<model>/` against a server that requires a key.
      - A key with whitespace is refused when the config loads, and llama-swap's redaction covers it.
    - **Already fine in the app (checked 2026-11-13):**
      - **Collect Diagnostics' redaction:** a literal `proxyApiKey` value is redacted, a `${env.…}` reference kept, and `LLAMA_API_KEY=…` in `env` redacted.
      - **Usable by hand, and in use:** the maintainer's own config, run with a llama-swap built from the branch, gives every model one shared key. It's a secret variable under Settings → Secrets, which the app passes to llama-swap's environment. Each model passes it to its server under the engine's own variable in `env` (`LLAMA_API_KEY=${env.NAME}` for llama-server, `SPLASH_API_KEY=${env.NAME}` for Inco AI Splash, both checked by the maintainer), with `proxyApiKey: ${env.NAME}` beside it. The README's Secret environment variables section can say so once it's released.
    - **For item 47, models managed by the app:**
      - **A per-model option, "the server requires a key":** the app generates the key, keeps it in the keychain as it does its own API keys, and writes both lines.
      - **Through `env`, never `--api-key` in `cmd`:** a command line is visible to every user on the Mac; a process's environment only to its owner and root.
      - **Engine-specific:** the variable's name belongs in item 47's description of each engine: `LLAMA_API_KEY` for llama-server, `SPLASH_API_KEY` for Splash; an engine without one doesn't offer the option.
      - **One shared key to start with,** as the maintainer uses: one keychain item for every model's server. A key per model only if someone asks for it.
    - **Version gate:** llama-swap ignores config keys it doesn't know (checked with v272: a config with `proxyApiKey` validates), so on an older llama-swap a key-protected model would just fail with 401. Offer the option only for a llama-swap version that has it, as the menu hides Pause before v268. The version is known once it's released.

## 0.4

47. **The next configuration push** (the maintainer, 2026-10-18; not planned in detail yet, "a lot more work").
    - **The order follows the dependencies:** models, with the app's presets, then routing (groups, matrix, profiles and selectors, which name models).
    - **No macros** (decided by the maintainer, 2026-11-02). The app writes no `macros:` section. Shared settings are the app's own **presets**, written out in full into each model that uses one. llama-swap expands macros when it loads the config, so what runs is the same either way; only the file differs.
      - **Why:** macros keep hand edits consistent, and nobody hand-edits files the app writes. A preset can do more than a macro: set keys such as `ttl` or `capacities`, which a macro can't add, and override a flag another preset sets, where `${a} ${b}` would pass it twice. Each model's `cmd` then shows exactly what runs, `-validate`'s errors point at the model, and the app's names can't clash with the user's own macros.
      - **What stays:** llama-swap's own `${PORT}`, `${MODEL_ID}` and `${PID}`, which it assigns, and `${env.NAME}` for secrets, so their values never reach the file (the app already passes the Secrets tab's as environment variables; llama-swap refuses a config naming one that isn't set).
      - **Importing a config that has macros** is where the app has to understand them: it reads them, never writes them. The maintainer's own show three kinds. Machine paths through `${env.…}` (the server binary, the models folder) become settings. Half an argument (`--model '${models_home}'`, with the path after it) becomes a file picker. Only groups of flags become presets.
      - **A preset is a model without the model's own parts** (its file, aliases, capacities), so one editor serves both. A model lists its presets in order, its own settings override theirs, and a preview shows the final command, which preset each flag came from, and what was overridden: what macros gave a person reading the YAML.
    - **Not only llama.cpp** (the maintainer, 2026-11-02). Other inference engines run under llama-swap on macOS, MLX's among them, so the form needs enough that's generic not to be tied to llama-server. Only a model's `cmd` depends on the engine: everything else llama-swap has per model (aliases, `ttl`, `capacities`, `filters`, `useModelName`, `checkEndpoint`, …) means the same for any of them.
    - **The form's shape** (agreed as the starting design, 2026-11-02; the maintainer expects to adjust it once it's built and seen):
      - **The model's llama-swap settings,** the same for every engine: its ID, description, aliases, `ttl`, `capacities`, `evict_cost`, `useModelName`, `filters`, `capabilities`, `concurrencyLimit`, `env`, `unlisted`, timeouts.
      - **An engine,** the only part that knows a particular server:
        - its program, with any fixed arguments before the rest (Splash's `serve`), or a launcher such as `uv run`. Finding it also searches `~/.local/bin`, where uv and pipx put tools;
        - how it's given the port and host (`--port ${PORT}`, …);
        - how it's given the model, and what it takes: a file (GGUF), a folder (MLX's safetensors), or a Hugging Face name it downloads itself. That picks the form's field: a file picker, a folder picker or text. An engine can take more than one way, each with its own flags;
        - what llama-swap needs for it: the health path (`checkEndpoint`), and `useModelName` when the server expects its own name for the model in requests.
        
        The app ships llama-server's, and others once checked against the real program; **Other** lets the user answer the same questions for anything else.
      - **Arguments,** generic underneath:
        - an ordered list of flags and values (`--ctx-size 131072`, `--jinja`). A later preset, or the model's own setting, replaces an earlier one by the flag's name, which works for any program taking `--flag value` without the app knowing what the flag means. Free text at the end takes anything else, such as positional arguments.
        - **An engine's flag table,** optional, adds what the generic list can't: aliases (`-c` is `--ctx-size`), flags that add up rather than replace (`--lora`), and each value's type (a number, on or off, a choice, a file; Splash's `--max-context` takes `100K`), for proper fields and checking. llama-server's comes first; an engine without one works as plain rows.
      - **Presets:** one holding arguments belongs to an engine (llama.cpp's flags mean nothing to MLX); one holding only llama-swap settings (`ttl`, `filters`) suits every engine.
      - **llama.cpp only, as now:** the GPU-fault watch and measuring capacity read llama-server's log.
    - **Engines to check when building** (only llama-server is installed on the development Mac):
      - **MLX's `mlx_lm.server`:** its flags for port, host and model, its health path, and whether it serves whichever model a request names, which would make `useModelName` matter.
      - **Splash** (https://github.com/incoai/splash; Homebrew, `incoai/tap/splash`; Apple silicon M3 or newer on macOS 26.4 or later, so not every Mac the app supports): `splash serve`, listening on `127.0.0.1:8000` by default. `--model` takes a Hugging Face `OWNER/REPO:VARIANT`, or, with `--model-dir` (a GGUF file, or a GGUF or MLX folder), just the name the API reports. Also `--draft-model`, `--mmproj` and `--max-context` (`100K`, up to `1M`; sized automatically by default). Its `--port` and any host flag, its health path, and whether it checks the model name in requests, are in `splash serve --help`, not on its page (read 2026-11-02).
    - **No finding or downloading models** (the maintainer, 2026-11-03). Other Mac apps already do it, in a crowded field, and it isn't worth competing. The app uses the folders those apps download into instead, for its model pickers. Seen on the development Mac:
      - **LM Studio** records its folder in `~/.lmstudio/settings.json` as `downloadsFolder` (by default `~/.lmstudio/models`), laid out as publisher, repository, file. Read the setting rather than assume the default: the maintainer's is on another drive.
      - **The Hugging Face cache,** `~/.cache/huggingface/hub` (or wherever `HF_HUB_CACHE` or `HF_HOME` puts it), as `models--<owner>--<repo>/snapshots/<revision>/`. MLX models land there too.
      - **Unsloth Studio** keeps its own llama.cpp build in `~/.unsloth/llama.cpp`, so it's somewhere to find an engine, as well as models.
      - Which others (Jan, Ollama's blobs, llama.cpp's own `-hf` downloads) is to check when building.
    - **Routing: the capacity router only, at first** (the maintainer, 2026-11-01). It's the easiest of llama-swap's routers to manage from a UI: no expressions such as `(model1 | model2) & +list`, only numbers. The maintainer's own large-model Mac runs it, and their other Macs are to move to it from the matrix.
      - **Pools:** `routing.router.settings.capacity.pools`, named by the user, each with a size the user chooses: memory in MB, say, for a pool such as `unified`.
      - **Each model's size:** `models.<id>.capacities.<pool>`, its real requirement: as llama-server reports it, configured context included.
      - **Each model's `evict_cost`,** optional: by default its size in the first pool in GB (MB with the last three digits dropped), and left out when that's 0, which is llama-swap's own default. A cost in proportion to size fits the router's plan: it evicts the set with the lowest total cost, so it keeps big models, which are slow to reload, rather than small ones.
      - **What llama-swap enforces** (read in v269's `internal/config/capacity.go`, `model_config.go` and `docs/config.example.yaml`):
        - pools are named and have positive integer sizes, at least one;
        - a model's sizes and `evict_cost` are non-negative integers (YAML `!!int`: a fraction is refused, not rounded);
        - a model's size can't exceed its pool's, nor name a pool that isn't defined;
        - **a model with no `capacities` uses nothing**, so it loads on top of a full pool. The app should require a size in every pool for each model it manages.
        - The router plans to minimise the evicted models' total cost, then their number, then their IDs, and only among the models already loaded.
        - `capacity` can't be mixed with groups or a matrix, and `routing.router.use` is a single value, so the user's own config can't keep a matrix beside it: this belongs in the fully managed mode below.
      - **With item 51:** the app knows the GPU's wired memory limit, so it could suggest a `unified` pool of that size, and warn when a pool is bigger than the limit.
      - **Sizing a model,** to fill in its capacity rather than the user typing it. From research the maintainer had another Claude session do (2026-11-03, kept outside the repository), checked on the development Mac the same day.
        - **By hand so far** (the maintainer, 2026-11-01): load the model and read llama-server's log, which prints its projected use (`common_memory_breakdown_print`, "projected to use N MiB") when `--fit` is on, as it is by default.
        - **`llama-fit-params --fit-print on`** prints the same projection without loading anything. It runs llama-server's own fitting code on the file's metadata, takes llama-server's arguments (`-c`, `-ngl`, `-fa`, the cache types, `-np`, …), and prints `MTL0 <model> <context> <compute>` and `Host …` in MiB on stdout. Homebrew's llama.cpp installs it beside `llama-server`; feature-detect `--fit-print` in its `--help`.
          - **Measured:** 0.25 to 0.5 s a run, for a 12B and a 35B model at 32k and 128k context, so it can run as settings change. Gemma 4 31B's model figure, 33,382 MiB, is the one llama-server logged when it loaded it.
        - **The plain KV formula is far off for current models.** 2 × layers × context × KV heads × head size × bytes gives 24,576 MiB of context for Gemma 4 12B at 32k, where llama.cpp projects 992, because its sliding-window layers cache only their window. For Qwen3.6-35B-A3B it gives 2,624 MiB, where llama.cpp projects 702: it's a hybrid, and only every fourth layer keeps a cache that grows.
          - Reading the metadata layer by layer matched llama.cpp to the MiB for both, at 32k and 128k: `head_count_kv` as a per-layer array, `sliding_window_pattern` and `key_length_swa`, `full_attention_interval`, and the `ssm.*` state sizes. But those rules differ by architecture, and new architectures keep arriving.
        - **Neither counts a draft model or a vision projector.** For an MTP draft, llama-server's log says "failed to measure the memory of the extra model, fitting without it", and `llama-fit-params` refuses `-md` outright. So the app adds them itself, at least their file sizes (Gemma 4 31B's MTP draft is 491 MiB, its F32 projector 2,196 MiB), and passes `llama-fit-params` only the arguments it takes.
        - **`gguf-parser`** (gpustack/gguf-parser-go, MIT) estimates from a file's header, even remotely before a download.
          - As a Go library it would bring about a dozen direct dependencies (gonum, json-iterator, `x/crypto`, `x/exp`, `x/tools`, …) to an app that has two. As its 9 MB binary, it's someone else's code signed with the maintainer's Developer ID.
          - What it alone offers is estimating before a download, and the app won't download models (below).
        - **Decided by the maintainer** (2026-11-03, after the measurements above; the first take had been the formula by default, with `llama-fit-params` behind a Tweaks checkbox):
          - **`llama-fit-params` by default,** whenever it's beside the engine's `llama-server`. It's then the same build as the server, so its projection matches what runs. A model's size is its projection, plus the file sizes of any draft model and vision projector. There's no checkbox.
          - **The formula when it's missing** (LM Studio's bundled `llama-server`, say, or a custom build): read layer by layer for the architectures it knows, labelled an estimate, and otherwise the plain formula, labelled rough, which always errs high.
          - **No `gguf-parser`,** since the app won't help find or download models (below).
        - **`--fit` and models that share memory:** llama-server's `--fit`, on by default, adjusts arguments that aren't set, context included, to fit the GPU's free memory. On Metal that's counted per process, so (per the research, from llama.cpp's source; to check) each llama-server sees the whole budget free, whatever else is loaded. The app should therefore write `-c` and `-ngl` for every llama.cpp model it manages, so that what runs matches the size the router was given.
        - **The budget:** Metal's `recommendedMaxWorkingSetSize` (79,626 MiB on the development Mac's 96 GB, as llama-server's log also shows), or the wired limit when item 51 sets one. A pool sized to the GPU's limit compares with the `MTL0` figures; `Host` is ordinary memory.
        - **Other engines** (MLX, Splash, …) report no projection. Their sizes are typed in, or estimated from the size of their weights and labelled rough.
      - Groups, the matrix, profiles and selectors wait until the capacity router is in, if they're wanted at all.
    - **After those, the root single values:** `logLevel`, `logToStdout`, `logTimeFormat`, `logRequests`, `store`, `captureBuffer`, `startPort`, `globalTTL`, `healthCheckTimeout` and the rest.
    - **Things to settle then:**
      - `models`, `groups`, `profiles`, `selectors` and `matrix` merge by ID, so each entity lives wholly in one file, as peers do (item 36).
      - `macros` merge by name, and a name set differently in two files is an error. The app writes none, so the user's own can't clash with it.
      - Single values clash whenever the user's config sets them too, which may argue for a mode where the app writes the whole config rather than adding to the user's.
    - **The maintainer's direction (2026-10-18):**
      - Keep the folder (`llama-swap.d`) for every section except the root config, one file per section, numbered: `01-api-keys.yaml`, `02-security.yaml`, `03-models.yaml`, `04-routing.yaml`, `05-peers.yaml` (`01-macros.yaml` dropped with the macros, 2026-11-02).
      - In fully managed mode, the root config sits beside `prefs.json` in Application Support, and so does llama-swap's SQLite `store` when it's on. The logs stay in `~/Library/Logs`.
      - Fully managed means conflicts are resolved in Settings before anything is written. llama-swap's `-validate` stays the check before every start.
    - **Checked against v265's `merge.go`:**
      - The folder's files are read in name order (`sort.Strings`), so the numbers set it.
      - The order matters only for where list entries land (API keys, origins): macros are resolved after the merge, on the whole document, so the user's own macros work from any file, whatever the order.
      - The numbers are mainly for whoever opens the folder.
    - **Renaming today's files** (`api-keys.yaml`, `peers.yaml`, `security.yaml`) needs the app to delete its own old-named ones, those starting with its note, when it switches. Otherwise llama-swap reads both, and a peer defined twice stops it loading.
    - **Preloading models at startup** (set aside below) belongs with the managed models.
    - **Tailcat** stays later (item 37).

## Later

### Self-signed certificates (the maintainer, 2026-11-28)

<!-- Item 95 starts a list of its own. -->
95. **HTTPS with a certificate the app makes, and keeping certificates current** (the maintainer, 2026-11-28; later; the follow-up to item 35).
    - **Self-signed, through a local CA** (the maintainer, 2026-11-28, with ideas from a conversation in another project; to validate before building):
      - **A CA the app makes, and leaf certificates it signs:** the CA lives for years, the leaf for weeks to a few months. The app renews the leaf unattended before it expires, and restarts llama-swap to use it once it's idle, as Restart on update waits (item 65). Clients trust the CA once, so rotation doesn't reach them, and the app's own requests can verify against the CA rather than pin the leaf. Generated with Go's `crypto/x509`, no `openssl` needed. HTTPS on `127.0.0.1` then becomes possible.
      - **Only local names:** `localhost`, `127.0.0.1` and `::1`, and this Mac's `name.local` (its Bonjour name). A name on the network wants a certificate from an authority, Let's Encrypt, or one made by hand (item 35's way).
        - **In the CA itself, as X.509 name constraints, marked critical** (decided, the maintainer: "constraints are critical"), not only the app's policy: a client trusting the CA then trusts it for those names alone, and even a stolen CA key couldn't sign for anything else.
        - **All of `.local`** (decided, the maintainer): the Mac can be renamed without clients trusting a new CA, and `.local` names only exist on the LAN. The constraints are what make the wider name safe.
        - **To check:** that macOS's trust evaluation (`SecTrust`, so Safari, Chrome and other apps) enforces name constraints as Go's `crypto/x509` does, with a throwaway CA, before relying on them.
      - **The CA's private key kept by macOS's own security, never on disk** (decided, the maintainer: whatever the system offers that's strongest, since browsers and llama-swap's clients will trust the CA, some with system-wide trust the user turns on):
        - **a Secure Enclave key (P-256), first choice:** bound to this Mac's hardware, never extractable. It needs the team's keychain access group, which the app's provisioning profile allows (item 60) and the app hasn't used yet. To try first, as it decides between this and the keychain (the maintainer suspects the Enclave will want Touch ID or the password): signing unattended, since renewal runs then. As far as known, a prompt comes from the key's access-control flags, not from the Enclave: created with only `kSecAccessControlPrivateKeyUsage` (CryptoKit's default for Enclave keys), it should sign without one, and only `.userPresence` or a biometry flag adds it. The accessibility class matters too: `kSecAttrAccessibleAfterFirstUnlockThisDeviceOnly` signs any time after the first login since boot, screen locked or not; `WhenUnlocked` may not. The test: such a key, signing from a test program with the screen locked, and whether anything prompts.
        - **otherwise, a non-extractable keychain key,** where the Secure Enclave isn't available.
        - Either way it signs through `SecKeyCreateSignature`, behind a Go `crypto.Signer` that `x509.CreateCertificate` takes, so the key never reaches Go's memory either.
        - The leaf's key stays a file, since llama-swap reads it: `0600` in the app's folder, short-lived, and limited by the CA's constraints.
      - **Getting clients to trust it:**
        - exporting the CA's certificate (PEM), from `llsl` and from Settings;
        - optionally trusting it on this Mac, behind macOS's own password prompt (`SecTrustSettings`);
        - the README saying how other Macs, iPhones and Firefox-based browsers (which keep their own store unless told to use the system's) trust it.
      - **Apple's rules for trusted certificates** (macOS 10.15 on): a leaf needs a subject alternative name and the server-auth extended key usage, and at most 825 days for a user-added CA. Short leaves are well inside that.
    - **Renewal, for both kinds** (the maintainer: self-signed certificates get the industry's ever-shorter lifetimes, "get ready to install new certs constantly"):
      - noticing the certificate's files change on disk and offering Restart, since llama-swap reads them only at start;
      - a notification before expiry.
    - **Pie in the sky:** Let's Encrypt. It needs a public DNS name. For a llama-swap on a LAN, only the DNS-01 challenge works, through a DNS provider's API.

### Peers' catalogs (llama-swap v276, 2026-11-28)

<!-- Item 94 starts a list of its own. -->
94. **llama-swap discovering a peer's models itself** (found 2026-11-28, reading llama-swap's v276 release notes; not decided). Since v276, a peer can advertise its models from its own `/v1/models` instead of the config listing each one. `peers.*.models` takes `add <regex>` and `remove <regex>` rules, applied in order, and an omitted list means all of them. A `peers.*.catalog` block sets the path, how often it's fetched, a limit, and whether a peer's own peers count. The list updates without a restart, keeping the last good one when a fetch fails. `GET /api/peers` lists the peers, and `POST /api/peers/{peer}/refresh` fetches again.
    - **What it overlaps:** the Peers tab's Fetch Models and its ticks (items 38 and 88) do the same once, by hand, and the app requires at least one model per managed peer.
    - **Questions for when it's taken up:**
      - a per-peer choice between "these models" (today's list) and "everything it serves", with optional rules, for a llama-swap from v276 on;
      - whether `llsl status`'s peer checks should use `/api/peers`;
      - what an older llama-swap does with an empty `models` list: it refuses the config today, so the choice needs a version gate.

### Tailcat

37. **Tailcat** (the maintainer, 2026-10-18; later, not planned yet, as the maintainer doesn't use it). llama-swap's own tunnel: a peer whose `proxy` is `tailcat://<token>`, with an optional `tailcatKey` file, and the `-listen-tailcat` flag (refused in `args` today, item 32). Peers (item 36) start with `http://` and `https://` only; Tailcat peers, and perhaps the listener, can follow.

## Considered and set aside

Considered for 0.3 and set aside (the maintainer, 2026-10-18):
- **Preloading models at startup** (`hooks.on_startup.preload`, a list, so it would merge safely): it names models the app doesn't manage, which can change between starts and reloads. It belongs with a managed model config, if one comes. The maintainer has ideas for that, from their own configs, but it needs a fully managed config, macros included; not now.
- **Single values** such as `logLevel`: llama-swap refuses to load when two files set one differently, so they'd need a "here or in your config, not both" hint. Hold until one is needed.
