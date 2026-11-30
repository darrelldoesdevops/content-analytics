# Daily pass on the Mac: start, catch up, reach a logged-in browser

Answers [How the daily pass starts, catches up and reaches a logged-in browser on the Mac](https://github.com/darrelldoesdevops/content-analytics/issues/22). Sources checked 2026-11-30 on macOS 26.5.1 (man pages read locally) and Google Chrome 158. Facts and options only; nothing here is decided.

**Short answer**

| Question | What the sources say |
|---|---|
| Start once a day, catch up after sleep | A user **LaunchAgent** with `StartCalendarInterval` runs a missed slot when the Mac wakes. Several missed slots collapse into one run. A slot missed while the Mac was **off** is skipped. `StartInterval` firings missed during sleep are lost. |
| Catch up after shutdown | launchd does not do this. Options: `RunAtLoad` (runs at login), several calendar slots a day, or a short `StartInterval`, each with the binary checking "already ran today". |
| Wake the Mac | `pmset repeat wake` / `wakeorpoweron` needs root and allows one repeating wake. Apple does not document lid-closed behaviour. |
| Run where a browser can show | LaunchAgents run per user, only while that user is logged in. Daemons "should not attempt to display UI". |
| Drive Chrome from Go | chromedp (pure Go, uses installed Chrome) or playwright-go (ships a Node driver and downloads browsers). Both need a **dedicated** `--user-data-dir`: Chrome 136+ ignores remote debugging on the default profile. |
| Keep logins | Both libraries pass `--use-mock-keychain` by default, which changes the cookie encryption key on macOS. Log in and run with the **same** flags and the same browser build, or the login is not readable. |
| Detect expired logins | Nothing built in. Check for a redirect to a login URL, the API response, or the session cookie's `expires` via CDP `Storage.getCookies`. |

## 1. Starting the job: launchd

### Keys that matter

| Key | Documented behaviour | Source |
|---|---|---|
| `StartCalendarInterval` | "Unlike cron which skips job invocations when the computer is asleep, launchd will start the job the next time the computer wakes up. If multiple intervals transpire before the computer is woken, those events will be coalesced into one event upon wake from sleep." Takes `Minute`, `Hour`, `Day`, `Weekday`, `Month`, or an array of such dictionaries. A missing key is a wildcard. | `man 5 launchd.plist` |
| ...when the Mac is off | "if the machine is off when the job should have run, the job does not execute until the next designated time occurs." | [Apple, Scheduling Timed Jobs][timed] |
| `StartInterval` | Runs every N seconds. "If the system is asleep during the time of the next scheduled interval firing, that interval will be missed due to shortcomings in kqueue(3). If the job is running during an interval firing, that interval firing will likewise be missed." | `man 5 launchd.plist` |
| Both together | "StartInterval and StartCalendarInterval are not aware of each other. They are evaluated completely independently by the system." | `man 5 launchd.plist` |
| `RunAtLoad` | Runs the job once when it is loaded, which for a user agent is at login. Default false. Apple: "This key should be avoided, as speculative job launches have an adverse effect on system-boot and user-login scenarios." | `man 5 launchd.plist` |
| `KeepAlive` | Keeps a job running, and "implicitly implies RunAtLoad". Wrong shape for a pass that should run and exit. | `man 5 launchd.plist` |
| `ProcessType` | If unset, launchd applies "light resource limits ... throttling its CPU usage and I/O bandwidth". `Background` throttles harder. `Interactive` has no limits. | `man 5 launchd.plist` |
| `LimitLoadToSessionType` | Agents only. `Aqua` (the default) loads "only when a user has logged in at the GUI". `Background` agents "may be loaded independently of a GUI login". | `man 5 launchd.plist`, `man 1 launchctl` (`load -S`) |
| `StandardOutPath` / `StandardErrorPath` | Send stdout and stderr to files. | `man 5 launchd.plist` |
| Process model | "You must not daemonize your process" (no `fork` then `exit`). launchd kills leftover processes in the job's process group when it exits, unless `AbandonProcessGroup` is true. | [Creating Launch Daemons and Agents][create], `man 5 launchd.plist` |

cron is "not a recommended solution. It has been deprecated in favor of launchd", and cron jobs are skipped on sleep and on shutdown alike ([timed]).

### Agent or daemon

| | LaunchAgent (`~/Library/LaunchAgents`) | LaunchDaemon (`/Library/LaunchDaemons`) |
|---|---|---|
| Runs as | The user, with that user's full identity. Apple: running as an agent "is the only way to run a process with a complete identity of that user" (`man 8 launchd`) | root, or `UserName` |
| Loaded | At login. Ends at logout with `SIGTERM` ([create]) | At boot |
| UI | Can show windows when in the `Aqua` session | "Daemons should not attempt to display UI or interact directly with a user's login session" (`man 8 launchd`) |
| Install | `launchctl bootstrap gui/$(id -u) <plist>`; run now with `launchctl kickstart gui/$(id -u)/<label>`; inspect with `launchctl print gui/$(id -u)/<label>` (`man 1 launchctl`) | `sudo launchctl bootstrap system <plist>` |

On macOS 13 and later, background items are listed under **System Settings > General > Login Items** ("App Background Activity": "Allow apps to perform tasks when the app isn't open"), and Apple's deployment guide describes a notification when one is added. `sfltool dumpbtm` prints what is registered ([Apple deployment guide][btm], [Login Items help][loginitems]). `SMAppService` (macOS 13+) is the app-bundle way to register "login items, launch agents and launch daemons". It only matters if the pass ships as an `.app` ([SMAppService][smapp]).

### Catch-up patterns (options, not a choice)

| Option | Covers sleep | Covers shutdown | Cost |
|---|---|---|---|
| A. One `StartCalendarInterval` slot | Yes: runs once on wake | No: skipped until tomorrow's slot | Simplest |
| B. A + `RunAtLoad` | Yes | Yes, at next login | Runs at every login. Binary must skip if today's pass already ran |
| C. Several calendar slots (e.g. 09:00, 13:00, 18:00) + "already ran today" check | Yes | Partly: next slot after power-on | Binary owns the idempotency check |
| D. `StartInterval` (e.g. 3600) + "already ran today" check | Only at the next firing after wake | Yes, within one interval of login | Firings missed while asleep are dropped, not queued |
| E. A or C + `pmset repeat wake` | Wakes the Mac to run | `wakeorpoweron` can also power on | Needs `sudo`; one repeating pair only; see section 2 |

Any option that can fire more than once a day needs the binary to keep its own "last successful pass" record. launchd keeps no such state. This matches the existing rule that each pass reads whatever has crossed 7d or 28d.

## 2. Keeping the Mac awake or waking it

| Tool | Documented behaviour | Source |
|---|---|---|
| `pmset repeat wake MTWRFSU 09:00:00` | Daily or weekly wake. Types: `sleep`, `wake`, `poweron`, `shutdown`, `wakeorpoweron`. "you may only have one pair of repeating events scheduled - a 'power on' event and a 'power off' event". `pmset -g sched` lists them; `pmset repeat cancel` clears them. Apple's guide runs it with `sudo`. | `man 1 pmset`, [Schedule your Mac to turn on or off][pmsetguide] |
| `pmset schedule wake "MM/dd/yy HH:mm:ss"` | One-off wake | `man 1 pmset` |
| `caffeinate -i <cmd>` | Holds an assertion "to prevent the system from idle sleeping" for as long as `<cmd>` runs. `-s` prevents system sleep, but "only when system is running on AC power". | `man 8 caffeinate` |
| IOKit power assertions | What `caffeinate` uses. A Go binary can call it as a wrapper (`caffeinate -i ./pass`) instead of linking IOKit. | `man 1 pmset`, `man 8 caffeinate` |
| FileVault | "If FileVault is turned on, you must log in every time your Mac starts up". So `poweron` lands at the login window, where no user agent runs. | [pmsetguide] |

**Not documented (needs a test on this MacBook):**

- Whether a scheduled wake with the **lid closed** gives a full wake or a brief dark wake, and whether launchd fires the coalesced calendar job in a dark wake. `pmset -g log` shows what actually happened.
- Whether a lid close during a pass is overridden by `caffeinate`. Apple documents idle-sleep assertions only.

## 3. Driving a logged-in Chrome from Go

### Chrome facts that apply to any library

| Fact | Source |
|---|---|
| Chrome 136+: `--remote-debugging-port` and `--remote-debugging-pipe` "will no longer be respected if attempting to debug the default Chrome data directory". They "must now be accompanied by the `--user-data-dir` switch to point to a non-standard directory". | [Chrome blog][rdp] |
| "two running Chrome instances cannot share the same user data directory". Darrell's normal Chrome and the pass cannot use one directory at the same time. A second dedicated directory is unaffected by his everyday Chrome. | [Chromium user_data_dir.md][udd] |
| Default Mac user data dir: `~/Library/Application Support/Google/Chrome`. Chrome for Testing uses `.../Google/Chrome for Testing`. | [udd] |
| `--headless` is now the "new" headless mode, which shares code with normal Chrome. Since Chrome 132.0.6793.0 the old headless mode exists only as the separate `chrome-headless-shell` binary. | [Chrome Headless][headless] |
| Chrome for Testing is a Chrome flavour "without auto-update", "created purely for browser automation and testing purposes". Branded Chrome updates itself. | [Chrome for Testing][cft] |
| macOS cookie encryption key comes from the Keychain item **"Chrome Safe Storage"** (branded) or **"Chromium Safe Storage"** (other builds). | [keychain_password_mac.mm][kpm] |
| With `--use-mock-keychain`, Chrome uses a fake in-memory keychain instead of the real one ("Uses mock keychain for testing purposes, which prevents blocking dialogs from causing timeouts"). | [os_crypt_switches.h][sw], [keychain_key_provider.mm][kkp] |

**Inferred from the last two rows (not stated by Google):** cookies saved by a run that uses the real Keychain cannot be decrypted by a run that uses the mock keychain, or a different brand of build, and the reverse. In practice: if Darrell logs in by opening the profile in plain Chrome, then runs the pass through chromedp or Playwright with their default flags, the pass may see itself as logged out. Two consistent setups:

1. Log in **through the automation** (headed, same flags, same browser build) and run the pass with those flags.
2. Remove `use-mock-keychain` from the library defaults so every run uses the real Keychain item, then log in with plain Chrome on the same directory while the pass is not running. The agent then needs the login keychain unlocked (inferred to hold in the `Aqua` session; untested).

Either way, a login held in a session cookie (no expiry) does not outlive the browser: Meta's cookie policy describes session cookies as "deleted when you close your browser" ([Meta Cookies Policy][meta]). Each pass starts and stops Chrome, so such a login would be lost every pass. CDP reports this per cookie (`session: true`, `expires: -1`) ([CDP Network.pdl][netpdl]). Chrome's session restore may keep them; not verified.

### Go libraries

| | **chromedp** | **playwright-go** |
|---|---|---|
| Version / activity (2026-11-30) | v0.24.1, pushed 2026-11-30, 13.4k stars | v0.6401.0, released 2026-11-05, 3.6k stars. README banner: "Looking for maintainers" |
| Dependencies | Standard library + `cdproto` only. "It needs no external driver." Talks to the browser over a pipe; websocket and attach-to-running-browser live in the `remote` package | Ships "a Node.js runtime combined with Playwright" (~50 MB). `playwright.Install()` downloads the driver and browsers. "Each minor version upgrade requires a specific Playwright driver version" |
| Which browser | Finds `/Applications/Chromium.app` then `/Applications/Google Chrome.app`; `ExecPath` overrides (e.g. Chrome for Testing) | Bundled Chromium, Chromium headless shell (default when headless), or `channel: "chrome"` for installed Chrome |
| Persistent profile | `UserDataDir(dir)`. Without it, a temp dir under `/tmp` that is deleted on exit | `LaunchPersistentContext(userDataDir, ...)`. "automating the default Chrome user profile is not supported ... Create and use a separate directory" |
| Headless default | `DefaultExecAllocatorOptions` includes `Headless`. `VisibleWindow` removes `headless`, `hide-scrollbars`, `mute-audio`, `enable-automation`, `disable-extensions` | `headless` defaults to true |
| Keychain flags passed by default | `password-store=basic`, `use-mock-keychain` | `--password-store=basic`, `--use-mock-keychain` (unconditional) |
| Removing them | Build the option list without them (`Flag(...)` options are plain values) | `ignoreDefaultArgs: ["--use-mock-keychain"]` ("Dangerous option") |
| API stability | Large breaking changes from v0.16 to v0.21 (typed `cdproto`, generic actions, pipe transport): see `docs/MIGRATION.md` | Tracks upstream Playwright |
| Saved login outside the profile | Read and set cookies with CDP (`Storage.getCookies`, `Network.setCookies`) | `storageState` saves "cookies, local storage, IndexedDB" (IndexedDB not by default). The file "may contain sensitive cookies". "Playwright does not provide API to persist session storage" |

A third Go option, go-rod, last released v0.116.2 on 2024-07-12 (GitHub API) and was not examined further.

Sources: [chromedp allocate.go][cdpalloc], chromedp v0.24.1 `README.md` and `allocate_darwin.go`, [playwright-go][pwgo], [Playwright launchPersistentContext][pwlpc], [Playwright chromiumSwitches.ts][pwsw], [Playwright browsers][pwbrowsers], [Playwright auth][pwauth]. Repo activity from the GitHub API.

### Headed or headless, from a LaunchAgent

| Mode | What it needs | Notes |
|---|---|---|
| Headed (window shown) | `Aqua` session: Darrell logged in at the GUI. chromedp does no display check on macOS (`allocate_darwin.go`: `checkDisplay` "does nothing on this platform") | A window opens while Darrell may be working. Logging in by hand works in the same window. |
| New headless (`--headless`) | Same Chrome code as headed ([headless]); no window | Same profile and cookies as headed, if the keychain flags match. Sites may treat headless differently; not documented by Chrome. |
| `chrome-headless-shell` (Playwright's headless default) | Separate old-headless binary | A different build from the one Darrell logs in with, so the keychain mismatch above applies unless the mock keychain is used for both. |

A user LaunchAgent in the `Aqua` session is the documented place for a job that runs as Darrell and may show a window. A LaunchDaemon is not.

## 4. Detecting an expired login

No library or Chrome feature reports "logged out". The options, each checkable from Go:

| Signal | How | Source / status |
|---|---|---|
| Redirect to a login page | After navigation, read the page URL and compare it with each platform's known login path | General CDP/library behaviour; the login paths are to be observed per platform |
| API response | The pass already reads TikTok Studio's `/aweme/v2/data/insight/` JSON ([Automate or export, per platform](https://github.com/darrelldoesdevops/content-analytics/issues/11)). Check its HTTP status and error body when logged out | Logged-out response shape not documented; to be observed |
| Session cookie gone or past `expires` | CDP `Storage.getCookies` (or `Network.getCookies` with URLs) returns each cookie's `expires` (seconds since epoch, `-1` if unset) and `session` flag. `Network.getAllCookies` is deprecated in favour of `Storage.getCookies` | [CDP Network.pdl][netpdl], [CDP Storage.pdl][storpdl]. Cookie names per platform to be observed |
| Warn before it expires | Same cookie read; report days left on the Overview page | Only works if the login cookie has a fixed expiry and the server does not end the session early |

Each pass can run the cheapest check first (cookie present and unexpired), then confirm with the real request. On failure, the pass skips that platform, as [Automate or export, per platform](https://github.com/darrelldoesdevops/content-analytics/issues/11) already decided.

## 5. Open questions for a prototype

1. Lid closed: does `pmset repeat wake` plus a calendar slot run the pass, or only a dark wake? (`pmset -g log`)
2. Logging in once in the automation profile: how long do TikTok, Instagram and Business Suite sessions last, and are their login cookies persistent or session cookies?
3. With the default mock keychain, do cookies survive across runs of the same library? (Expected yes; untested.)
4. Do the platforms behave differently in new headless than headed?

[timed]: https://developer.apple.com/library/archive/documentation/MacOSX/Conceptual/BPSystemStartup/Chapters/ScheduledJobs.html
[create]: https://developer.apple.com/library/archive/documentation/MacOSX/Conceptual/BPSystemStartup/Chapters/CreatingLaunchdJobs.html
[btm]: https://support.apple.com/guide/deployment/manage-login-items-background-tasks-mac-depdca572563/web
[loginitems]: https://support.apple.com/guide/mac-help/mtusr003/mac
[smapp]: https://developer.apple.com/documentation/servicemanagement/smappservice
[pmsetguide]: https://support.apple.com/guide/mac-help/schedule-your-mac-to-turn-on-or-off-mchl40376151/mac
[rdp]: https://developer.chrome.com/blog/remote-debugging-port
[udd]: https://chromium.googlesource.com/chromium/src/+/main/docs/user_data_dir.md
[headless]: https://developer.chrome.com/docs/chromium/headless
[cft]: https://developer.chrome.com/blog/chrome-for-testing
[kpm]: https://chromium.googlesource.com/chromium/src/+/main/components/os_crypt/common/keychain_password_mac.mm
[sw]: https://chromium.googlesource.com/chromium/src/+/main/components/os_crypt/common/os_crypt_switches.h
[kkp]: https://chromium.googlesource.com/chromium/src/+/main/components/os_crypt/async/browser/keychain_key_provider.mm
[netpdl]: https://github.com/ChromeDevTools/devtools-protocol/blob/master/pdl/domains/Network.pdl
[storpdl]: https://github.com/ChromeDevTools/devtools-protocol/blob/master/pdl/domains/Storage.pdl
[cdpalloc]: https://github.com/chromedp/chromedp/blob/v0.24.1/allocate.go
[pwgo]: https://pkg.go.dev/github.com/playwright-community/playwright-go
[pwlpc]: https://playwright.dev/docs/api/class-browsertype#browser-type-launch-persistent-context
[pwsw]: https://github.com/microsoft/playwright/blob/main/packages/playwright-core/src/server/chromium/chromiumSwitches.ts
[pwbrowsers]: https://playwright.dev/docs/browsers
[pwauth]: https://playwright.dev/docs/auth
[meta]: https://privacycenter.instagram.com/policies/cookies/
