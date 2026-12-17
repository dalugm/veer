# Veer

**Where to next?** A terminal proxy manager built with Go and Bubble
Tea.

Veer runs Xray as an external core and provides a full-screen
interface for local profiles, connections, traffic, logs, Geo assets
and VLESS QR sharing. It runs on macOS, Linux and Windows.

## Quick start

Install Go 1.27+ and Xray, then build and run:

```sh
go build -o bin/veer .
./bin/veer
```

On Windows:

```powershell
go build -o bin/veer.exe .
.\bin\veer.exe
```

Use a terminal with at least **60 columns × 18 rows**; Windows
Terminal is recommended on Windows.

1. Press **5**, then **e**, to set the Xray executable.
   Enter `xray` if the executable is in PATH, or
   provide its full path.
2. Press **Ctrl+S** to save. Press **v** to check the core version.
3. Press **a** to add an existing Xray JSON configuration.
4. In **Profiles**, focus a row and press **c** to select and connect.
   While disconnected, **Enter** saves the selection without starting Xray.
   While connected, **Enter** or **c** on another row asks to switch the
   connection to that profile.
5. Press **3** to inspect logs, **s** to disconnect, and **q** to
   quit.

Profiles show the mode, connection status, source and file path for each
configuration. The arrow marks keyboard focus. **Selected** marks the saved
choice and **Running** marks the live session. Local profiles reference
existing files. URL subscriptions import VLESS nodes
using built-in client defaults or an existing Xray JSON configuration. Veer does
not install Xray automatically or provide a built-in JSON editor.

### Client subscriptions

In **Profiles**, press **u**, enter a subscription name and its HTTP(S)
URL, then choose **Mixed** (default) or **TUN + Mixed** with **←/→**.
Press **Ctrl+S** to download and import. No local template or outbound tag
is required. Plain and Base64-encoded VLESS
lists are supported, including the per-user `subscription.txt` URLs served
by Caddy. Other subscription protocols and Clash YAML are rejected.

Each node becomes a native JSON profile. Both defaults provide a loopback
mixed HTTP/SOCKS listener on `127.0.0.1:10808`; TUN also captures IPv4 and IPv6
with MTU 1500 and automatic outbound interface selection. DNS queries and
node dialing use IPv4. Capturing IPv6 does not guarantee that a node can reach
IPv6 destinations; literal IPv6 requests still depend on the node's capabilities.

The routing baseline is inspired by v2rayN's
[bypass-China preset](https://github.com/2dust/v2rayN/blob/57f17d5939e88c8e643ab49b90869d637765e75a/v2rayN/ServiceLib/Sample/custom_routing_white):
Google domains use the proxy before China rules, private/China traffic is
direct, unmatched traffic uses the proxy, and UDP port 443 is blocked. There
is no default ad-blocking policy. DNS domain rules are derived from these same
ordered routes: AliDNS IP-based DoH serves direct domains, Cloudflare DoH serves
proxy domains and fallback queries. China DNS answers are checked against
`geoip:cn`. Every domain-based node gets its own direct AliDNS bootstrap rule,
without a China IP restriction or a fallback through the proxy. Refreshing or
switching nodes rebuilds that rule automatically. Personal domains are never
hardcoded into the defaults.

Default configs require `geoip.dat` and `geosite.dat`. Veer uses the assets installed with Xray. Use **Tools → g** to update them explicitly.

Choose **Existing JSON** to supply your own local DNS, routing, listeners and
logging instead. Its path is offered from the focused profile. Leave its
outbound tag blank when the JSON has exactly one VLESS outbound; otherwise
specify the tag. Only that outbound's connection settings are replaced; routing
tags and local socket options are retained. This custom configuration must
already contain the DNS/bootstrap policy appropriate for the node. Existing
local native JSON profiles remain available through **a** without conversion.

Focus any profile from a subscription and press **r** to refresh its entire
subscription, **e** to edit its URL/name/configuration, or **d** to remove the
subscription and all its profile entries after confirmation. Subscriptions
are downloaded only on submission or manual refresh, never at startup.
Nodes must have unique names; names identify profiles across refreshes, so
reordering a feed retains selection. Unsupported or invalid nodes reject
the whole refresh and preserve the previous profiles.

Generated `.veer-sub-*.json` files are private. Default profiles live in the
`profiles` directory beside Veer's settings file; custom profiles live beside
their base JSON, preserving relative log, script and other file paths.
The destination must be writable. Refreshes create new files for changed nodes,
retain unchanged files, and keep previous configs as local backups. Removal
retains the files too. Subscription URLs are stored in private Veer settings.
The editing form displays the URL so its address can be checked; **Ctrl+R**
toggles hiding while that field is focused. General views and download errors
omit the URL and its access tokens.

Refreshing keeps an existing connection running. Its current configuration
is retained until you restart from **Overview** with **r**. If the feed removes
or renames the active node, disconnect before refreshing so the running
profile is not silently replaced by another node.

## Pages and keyboard controls

| Page           | Contents and actions                                                                                                                                                                            |
|----------------|-------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------|
| **1 Overview** | Connection status beside the selected profile, core version, traffic chart, mode, DNS and listeners. **i** opens process and path details.                                                      |
| **2 Profiles** | **/** searches names, modes, sources and paths. **[** and **]** filter by source. **Enter** selects, **a** adds a local config, **u** adds a subscription, **r** refreshes its nodes. **e** edits and **d** removes a local profile or an entire subscription. **c** connects and **y** shares the focused profile. |
| **3 Logs**     | Console output and newly appended file logs, with severity, timestamps and sources. **/** searches the current session; **G** follows the latest output.                                        |
| **4 Tools**    | Geosite and GeoIP versions or file timestamps. **g** updates Geo assets; **u** opens the Xray core updater. |
| **5 Settings** | **e** edits the core path and DNS preferences. **v** checks the core version. The shared Geo directory is shown here. |

Outside forms and search:

| Keys                                  | Action                                                 |
|---------------------------------------|--------------------------------------------------------|
| Click a tab, **1–5**, **h/l**, **Tab / Shift+Tab** | Switch pages                                           |
| **j/k**, **↑/↓**                      | Move through profiles or scroll                        |
| **gg / G**, **Home / End**            | First/last row in Profiles and Logs                    |
| **Ctrl+d/u**                          | Half-page down/up                                      |
| **Ctrl+f/b**, **Page Down / Page Up** | Full-page down/up                                      |
| **c / s**                             | Connect the focused row in Profiles or the saved selection elsewhere / stop |
| **?** or **F1**                       | Contextual help. Use **F1** in text fields to keep **?** available for typing. |
| **q**, **Ctrl+C**                     | Quit; an active connection may prompt for confirmation |

**1–5** also switch pages from the Xray updater and during an operation,
without cancelling it. Text inputs and confirmation dialogs retain keyboard focus.

In Profiles and Logs search, **Enter** keeps the filter, **Ctrl+U**
clears the input, and **Esc** cancels editing. Outside search, **Esc**
clears the applied filters. In Profiles, click a source or press **[** and **]**
to cycle through All, Local and individual subscriptions. The focused row
shows when its subscription was last refreshed successfully, if known.
Press **i** to see the full path and source details.

Click a profile or release row to move focus. Use the mouse wheel to
navigate lists, scroll logs and read details. Clicking a row leaves the
connection and installed core unchanged.

### Log files and read access

Xray continues writing the configured `log.access` and `log.error` files.
Veer follows new entries from connection startup into Logs, including file
rotation and final shutdown output. Existing file history is not loaded.
Each connection clears the previous session's entries; disconnecting preserves
the last session for inspection. The live view retains up to 400 recent entries.
Search covers all entries captured during the current connection, including
entries older than the live window. Results load in pages as you scroll;
**gg/Home** and **G/End** jump to the first and most recent matches.
Veer keeps the complete sanitized session log in a private temporary file,
removing it on reconnect or application exit. Xray's original log files remain.
Relative log paths resolve against the original configuration's directory.

For elevated sessions, the helper grants the account that started Veer
read access to log files in directories owned by that account. macOS and
Linux use a per-user file ACL; Windows uses a file DACL. Ownership is
preserved and logs are not made readable by every user. Linux requires
`setfacl` from the `acl` package. Access failures appear as warnings in
Logs; file monitoring continues through the helper. Reconnect after
upgrading Veer to activate monitoring and access grants for a running session.

### Forms and path completion

Use **Tab / Shift+Tab** to move between fields, **Ctrl+S** to submit,
and **Esc** to cancel.

All filesystem path fields support asynchronous completion: profile
JSON, Xray executable, Geo settings and Geo download
destination. Absolute paths, relative paths and `~/` are supported.

- **↑/↓** selects a suggestion; **Tab** completes it.
- Completing a directory adds a separator so you can continue into it.
- **Enter** advances to the next field or submits the last field.
- With no matches, **Tab** advances normally. You can still enter new
  or unreadable paths manually.

Directory fields suggest directories; file fields also suggest regular
files. Executable completion browses the filesystem; bare commands
from PATH can still be entered manually.

### Traffic

Overview shows upload/download rates, cumulative outbound bytes and a
chart with upload above the axis and download below it. New samples
enter from the right, with a gap between bars; older samples move left
and eventually disappear. Up to 120 one-second rate samples are
retained, resetting on reconnect.

Upload and download scale independently. Each rate includes the peak
for its currently visible samples. Waiting, unavailable and stale
statistics are distinct from zero traffic. Counters include direct
Xray outbounds; they do not represent whole-machine traffic.

Traffic sampling reuses a loopback gRPC connection to Xray's
`StatsService` for each session. It requires
simplified API listener support (Xray 1.8.12+). Veer enables
statistics in a private temporary runtime configuration, preserves the
original profile, and removes the temporary file on
shutdown. Compatible numeric loopback API listeners are reused;
unsupported existing API configurations remain unchanged and
statistics show as unavailable.

### QR sharing

Press **y** on Overview to share the active profile, or on Profiles to
share the focused profile. Sharing supports VLESS outbounds. In the QR
dialog, **h/l** switches between VLESS outbounds and **Esc/q** closes
it.

The QR code appears in a compact modal. If it cannot fit, Veer asks
for a larger terminal. Share URIs are not printed in notices or logs.

## TUN and DNS

TUN connections request elevation through sudo on macOS/Linux or UAC
on Windows. Only the TUN helper is elevated. Exiting Veer stops the
managed core.

On macOS/Linux, cached sudo authorization is reused when
available. Otherwise, a masked password dialog opens in the TUI:
**Enter** submits, **Esc** cancels, and **Ctrl+T** switches to the
system terminal prompt for Touch ID, MFA or other authentication
policies. Passwords travel through sudo stdin, are not saved or
logged, and are cleared from the input on submission.

On Windows, approve or cancel in the system UAC dialog while Veer
displays a waiting modal.

| DNS mode           | Behavior                                                                                                                                                                                                                    |
|--------------------|-----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------|
| **auto** (default) | On macOS/Linux, save the active network's DNS settings, wait for the new TUN interface, then use `1.1.1.1` and `8.8.8.8`. Restore the previous settings on disconnect. On Windows, leave DNS to the Xray TUN configuration. |
| **custom**         | Use the DNS IPs entered in Settings.                                                                                                                                                                                        |
| **off**            | Leave system DNS unchanged.                                                                                                                                                                                                 |

DNS changes occur only for TUN connections. The macOS network service
setting is an optional override. Linux requires `ip` and `resolvectl`;
DNS changes apply to the default network interface while preserving
other links' DNS routing policies. Existing settings with custom DNS
retain their servers; previously blank DNS settings use auto mode.

With Xray v26.9.30+ on Linux, a TUN inbound with
`"autoSystemDnsToGateway": true` delegates system DNS entirely to
Xray.  Veer does not apply or restore its own DNS override, regardless
of the DNS mode in Settings. Configure upstream servers in the Xray
`dns` section. This requires systemd-resolved, a TUN `gateway`, and a
port 53 routing rule to a DNS outbound.  Without that option, Veer
retains its DNS override behavior. macOS still requires Veer's DNS
management; Xray's TUN `dns` field does not modify macOS system DNS.

When a configuration has no TUN inbound but has a loopback SOCKS or
mixed inbound, Veer also applies that listener as the system SOCKS
proxy while the session is running. Listeners requiring authentication
are excluded from automatic system proxy selection. The previous proxy settings are
captured and restored on disconnect, startup failure or exit. macOS
uses `networksetup`, Windows uses the current-user Internet Settings
registry, and Linux uses GNOME-compatible `gsettings`. A TUN inbound
takes precedence, so a configuration containing both TUN and SOCKS
does not change the system proxy; a Shadowsocks inbound is not itself
a system SOCKS proxy and is left unchanged.

On Linux without `gsettings` or the required GNOME proxy schemas, the local
listener still starts and Logs explains that applications must configure their
proxy explicitly. Errors reading or modifying an available backend remain fatal;
restoration failures still require retrying cleanup.

If restoring DNS or proxy settings fails, the session retains the
original settings and blocks reconnecting. Press **s** again to retry
disconnecting and restoring them.
If cleanup fails during a keyboard-requested quit, Veer stays open and keeps
the original settings available for the same retry. Quit again after cleanup
succeeds.

Native Windows UAC/window behavior and real TUN networking require
testing on the target host; cross-compilation does not validate them.

TUN captures the IP families listed in `autoSystemRoutingTable`. To capture
both, configure `["0.0.0.0/0", "::/0"]` and use DNS `queryStrategy: "UseIP"`.
Configure both gateway prefixes for Windows/Linux; macOS only applies the IPv4
gateway. Keep `autoOutboundsInterface: "auto"` to avoid outbound routing loops.
Overview's **i** details show the configured route families; this is not a
connectivity test. Verify IPv4 and IPv6 separately after reconnecting.

Veer preserves native DNS/routing Lua scripts and resolves relative paths from
the profile directory, even when statistics use a temporary configuration.
Xray's `XRAY_LOCATION_CONFDIR` and `XRAY_LOCATION_CONFIG` environment overrides
take precedence. Lua requires Xray v26.10.10+; Linux `autoSystemDnsToGateway`
requires v26.9.30+. Veer checks these explicitly enabled features before native
validation and network changes, without imposing a global minimum version.
Lua-based client-template generation is not supported; use ordinary routing
rules for templates that generate both proxy and TUN variants.
Proxy generation removes only the TUN tag from shared inbound rules, preserving
the remaining routing policy and any DNS outbound those rules still reference.

Keep `log.access: "access.log"` for routing diagnosis and `log.error:
"error.log"` with `loglevel: "warning"` for diagnostics. Both appear in Logs.
Before starting each connection, Veer rotates configured log files of at least
50 MiB, retaining three archives (`.1` newest through `.3` oldest). Archived
files retain their permissions and elevated-session read access. Rotation
failures appear as warnings and do not prevent connection. Veer does not
truncate or rotate files while the core is running; a long connection can
exceed the threshold. The complete current-session search remains separate
from these file archives.

## Geo assets

In Tools, press **g** to choose **Xray official** (GeoIP Lite and GeoSite) or
**Loyalsoldier**. Use **↑/↓** to focus the ruleset or mirror and **←/→** to change it.
**Enter** or **Ctrl+S** downloads and verifies both files in the displayed directory.
Veer remembers the ruleset after a successful update.

Connections and updates use the same directory. An explicit `XRAY_LOCATION_ASSET`
takes priority, followed by existing assets beside Xray or in standard Unix share
directories. Existing Veer-managed assets remain usable if the installation has
none. For a fresh installation without assets, the download destination is beside
the resolved executable. Updating requires write access to the displayed directory.

- Existing files display their local modification time.
- Downloads record their source, update time and SHA-256 in
  `.veer-geo.json` alongside the assets.
- A release version is displayed only when the content matches the
  upstream release digest and the saved metadata still matches the
  installed file.
- If release lookup is unavailable or CDN content does not match, the
  display falls back to timestamps. Larger terminals also show the
  last update time.

Veer manages client-side assets. Server-user management and subscription
publication belong to separate tools or services; Veer consumes their URLs.

Geo and Xray downloads show a progress bar above the keyboard hints, with
downloaded bytes and a percentage when the total size is known. Geo progress
combines both files. Unknown sizes use an animated bar; after downloading,
the status shows verification until the update finishes. **Esc** cancels.

## Xray core updates

Veer checks [XTLS/Xray-core
releases](https://github.com/XTLS/Xray-core/releases) only when you
request it. Starting Veer, opening the updater, changing channels or
changing the Xray path does not check for updates.  In **Tools**,
press **u** to open the core updater, **r** to check, and **j/k** or
**↑/↓** to select a version. Only compatible versions newer than the
installed core are listed, newest first. Wide terminals preview the selected
version's release notes alongside the list. Press **i** to read them at full
width, scroll with **j/k**, **Page Up/Down** or the mouse wheel, and press
**Esc** to return. Notes come from the same GitHub response as the version
list. Viewing them makes no additional requests.

Press **Enter** on the version list to review and
confirm downloading and replacing the configured Xray executable with
the selected version. **Esc** cancels an active check or download and returns
to Tools when the updater is idle. Press **?** for updater controls, including while downloading.

Choose **Stable** with **h/←**, or explicitly select **Preview** with
**l/→**.  **Stable** is the default and excludes prereleases;
**Preview** includes stable and prerelease releases. The choice is
saved. Versions are compared numerically and never downgraded, so
switching to Stable waits for a stable release newer than the
installed preview.

You can stay connected while downloading and installing. The updater
resolves the Xray path from Settings (including a command in PATH or a
symlink), downloads the matching official ZIP, verifies SHA-256, and
extracts only `xray` or `xray.exe`. Existing Geo assets, configuration
and other bundled files are retained. Each successful update keeps the
previous executable in its `.veer-update-*` directory beside Xray. A
failed download or verification preserves the executable; failed
Windows replacement attempts to restore the old file and retains any
recovery backup.

Press **b** in the core updater to confirm restoring the previous
local backup.  Recovery works offline and remains available after
restarting Veer. It preserves the replaced version as another backup
and takes effect on the next connection.  The release list still
offers only newer versions; explicit backup recovery can return to an
older version. Retained backups are not automatically deleted.

The current connection continues using the old core. After updating,
Veer offers **Restart now** or **Later**. Choosing Later keeps the
connection and its running version unchanged. Press **r** on Overview
whenever you want to restart the connection. Overview shows the
running core's version while connected, and the installed version
while disconnected. Veer itself does not need to restart.  The
executable's directory must be writable. Updates do not request
elevation.  For package-manager installations, use the package manager
when its directory is not writable. Missing or unrecognized local Xray
versions must be resolved in Settings before updating.

Overview and connection details label the running core as Stable or Preview;
Settings and the updater label the installed core. Numeric versions show Unknown
until a manual release check confirms their status. Explicit prerelease suffixes
can be identified locally. Confirmed labels are shared across pages for this
Veer session; viewing them does not perform another network check.

## Settings storage

Settings live in `veer/settings.json` under the OS user-config
directory. Set `VEER_CONFIG_DIR` to override the directory. Profiles
remain at their original paths.

## Development

Install Go 1.27+, [just](https://github.com/casey/just) and
golangci-lint v2, then run:

```sh
just fmt
just lint
just test
just build
```

Tests use subprocesses and fakes at OS boundaries and must not change
the host network. To test against an installed Xray core using a local
HTTP proxy:

```sh
VEER_TEST_XRAY=/path/to/xray go test ./session -run TestNativeXrayLocalHTTPProxy -v
```

Keep core integration in `engine`, process lifecycle in `session`, OS
integration in `network`/`privilege`, and terminal interaction in
`tui`. Veer is TUI-only; argument dispatch is reserved for the private
elevation helper.

Veer is a client application. Server-user management, subscription publication
and remote administration APIs belong to separate projects. `sharelink` is a
pure share-link codec. `profile` owns client subscription downloads and
publication of native profiles. `settings` persists their references
and source metadata. Xray configuration transformations and validation belong
to `engine`.

`download` reports streaming byte progress. `geofile` and `engine/coreupdate`
own their download and validation workflows; `tui` combines and renders progress.
