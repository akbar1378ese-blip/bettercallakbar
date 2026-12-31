# Changelog

Notable bettercallakbar changes are documented here.

## 3.3.26

### Added

- Clients page: owner toggle for automatic cleanup of expired/depleted clients (`clientCleanupEnabled`, enabled by default to preserve existing behavior). Disabling auto-cleanup stops scheduled deletions and clears pending 5-day markers so re-enabling starts a fresh grace period.
- Clients page: one-click “Delete expired now (test)” action that immediately removes clients whose quota is exhausted or whose expiry has passed, and reports how many clients were deleted.
- Admins page: owner quick volume adjustment dialog (`+/- GB`) for representative/reseller admins, with validation (quota must remain above zero and within limits) and audit logging.

### Changed

- Client/admin remaining traffic display is unified across panel header tooltip and add/edit client modal using the same free allocatable pool (`data limit - allocated bytes - deleted/orphan used`, clamped to zero).
- Manual “delete depleted clients” now uses the same client+traffic eligibility view as scheduled cleanup (including `total_gb` fallback / missing traffic-row cases), keeping immediate and delayed cleanup behavior consistent.
- Xray/panel logging defaults hardened: access log disabled by default (`none`), log level normalized to `warning`, legacy noisy stored Xray log templates migrated, routine Xray INFO/connection lines kept out of syslog/journald, and syslog console output floored at warning while file logs remain detailed.
- Install/update scripts now install log limits (logrotate for `/var/log/x-ui/*.log` and journald size/retention caps). `x-ui` log cleanup clears panel log files only and no longer wipes the whole system journal.

### Fixed

- Scheduled expired/depleted client cleanup now marks Xray restart when deleted clients were attached to running inbounds.

## 3.3.25

### Fixed

- Missing `blocked` blackhole outbound no longer produces repeated `app/dispatcher: non existing outTag: blocked` warnings. When a routing rule references the reserved `blocked` outbound tag but the generated outbounds array has no such outbound, the panel now appends `{"protocol":"blackhole","settings":{},"tag":"blocked"}` during config generation, so the blocked rules resolve and traffic that should be dropped is dropped.
## 3.3.24

### Added

- Automatic compatibility normalization for legacy nested outbound settings removed in xray-core v26.12.22 (`settings.servers` for Shadowsocks/Trojan/SOCKS/HTTP and `settings.vnext` for VMess/VLESS). Saved outbounds are lifted into the flat format at panel startup (database migration), on template save, and at runtime config generation, so old Shadowsocks outbounds (such as `turk tun`) keep working instead of stopping Xray with `The feature Shadowsocks outbound "settings.servers" has been removed`.

### Fixed

- Shadowsocks outbound editor now writes the flat settings format required by the bundled core while still reading legacy `settings.servers` outbounds.
- Outbound probing and endpoint extraction understand flat Shadowsocks/Trojan/SOCKS/HTTP settings as well as legacy nested lists.
## 3.3.23

### Added

- Richer connected-IP report: IP log modal now shows unique IP count, last seen summary, known device/app metadata for the client, per-IP GeoIP lookup, and clearer node/local labels.
- Iran direct routing rules for subscription outputs (client-side "use user's own internet", not VPN/server):
  - JSON/Xray subscription default routing now includes direct rules for `.ir` / Iranian geosite categories and `geoip:ir` + private IPs before the proxy catch-all rule.
  - Clash subscription output now includes default Iran direct rules (`DOMAIN-SUFFIX,ir`, `GEOSITE,category-ir`, `GEOIP,IR`, `GEOIP,PRIVATE`) before `MATCH,PROXY`.

### Changed

- Subscription JSON routing default `domainStrategy` set to `IPIfNonMatch` for more reliable domain/IP routing decisions.
## 3.3.22

### Added

- Device/app metadata section in client info: when a subscription request includes HWID and device headers (`X-HWID`, `X-Device-OS`, `X-Ver-OS`, `X-Device-Model`), the panel records and shows the reported device/app details and last-seen timestamps.
- Automatic cleanup for clients that remain expired (time) or depleted (traffic) for 5 days. The 5-day timer starts when the panel first detects the bad state (not from old expiry timestamps), so restored backups do not trigger immediate deletion.

### Fixed

- Connected-IP reporting: increased the cached Xray online-snapshot freshness window so the IP-scan job can read the presence snapshot produced by the 10s presence poll. This fixes empty/stale client IP reports where connected IPs were not recorded.
- Auto-cleanup Telegram notification: before deleting each expired/depleted client, the bot sends a full record to admins (email/name, reason, sub ID, UUID/password, traffic totals, expiry/created/updated timestamps, group/comment, inbound names, and subscription link).
- Backup/restore timestamp preservation: migration no longer overwrites existing client `updated_at` values in inbound settings during restore/import/migration, and legacy owner backfill no longer resets client `updated_at`. Restored backups keep original timestamps.
## 3.3.21

### Added

- Expanded the Reality target/site list from 10 to about 78 curated TLS 1.3/HTTP2/X25519 domains and raised scan concurrency for faster discovery.
- Telegram bot backups now send the same panel database backup as the first-page Backup button, plus a database backup from every enabled node server. Per-node failures are reported in one localized summary without stopping the remaining nodes.
- Panel and core actions now show confirmation, a spinning progress state, and a success check mark: Stop Xray, Restart Xray, Start all cores, Restart all cores, panel restart, and the restart that follows a database restore.

### Changed

- Bundled Xray core updated to `v26.12.22` (`cb0b20ee851d7fd68a903756b0c6ae3cd6486349`), with the plaintext VLESS compatibility and Shadowsocks UDP buffer patches reapplied and smoke-tested.
- Ultra theme is now a true neutral charcoal mode independent of the selected palette: near-black grayscale surfaces, neutral borders and accents, muted charts/gauges, and no blue Aero tint, glow, or gradient bleed. Aero Blue, palette selection, and all other theme modes are unchanged.
- Added the new progress/confirmation strings to all 13 panel locales.

### Fixed

- Pasting an `@MTProxybot` proxy link into the MTProto client form now fills the secret field again instead of calling an undefined form reference.
- Client GeoIP lookup failures now report a readable error instead of referencing an undefined HTTP response object.

## 3.3.20

### Fixed

- Patched the bundled Xray core to avoid a Shadowsocks UDP panic (`panic: extending out of bound` in `proxy/shadowsocks.EncodePacket` / `EncodeUDPPacket`) when a UDP packet needs more room than the default buffer during AEAD sealing. This prevents intermittent Xray crashes/restarts seen in panel logs.

## 3.3.19

### Fixed

- Panel Xray settings no longer reject legacy public plaintext VLESS outbounds (`security=none`, `encryption=none`) with the `xray core rejects outbound ... vless without TLS or other encryption is prohibited ...` error. The panel accepts this VLESS compatibility case again (Trojan/malformed configs are still rejected), and the bundled Xray core build is patched so the released runtime also accepts the same legacy outbound.

## 3.3.18

### Added

- Telegram bot outbound picker in Settings → Telegram: choose the Xray outbound (or balancer) the bot routes through directly from the Telegram tab. A dedicated loopback SOCKS bridge (`tgbot-egress`) is added to the running config and applied live, so the bot connects through your Xray tunnel without entering a manual SOCKS/shadowsocks proxy.

### Changed

- Telegram routing order is now: Telegram Bot Outbound (when selected) → manual Proxy field → Panel Outbound → direct connection with automatic DoH fallback. Changing the Telegram outbound reconciles Xray and reloads the bot immediately after saving.

## 3.3.17

### Added

- Theme picker at the top of the panel (desktop sidebar, collapsed sidebar and mobile drawer): choose Light, Dark or Ultra Dark plus 7 palettes — Aero Blue (default), Midnight, Emerald, Amethyst, Crimson, Amber and Graphite. The approved default dark Aero Blue look is unchanged.
- Independent Telegram backup schedule (`tgBackupRunTime`): send database backups on their own cron schedule (for example every 1 hour) instead of only together with the periodic report. Leaving it on "Same as report schedule" keeps the previous behavior.

### Fixed

- Telegram bot API connectivity on servers with restricted or poisoned DNS (such as Iranian servers): direct connections now skip blocked/private system DNS answers and fall back to DNS-over-HTTPS, so `api.telegram.org` resolving to `10.x.x.x` no longer breaks the bot or the API test.
- Telegram settings now expose the bot proxy field (supports `socks5://`, `socks5h://`, `http://` and `https://`), show a restricted-network hint, reload the bot immediately when the proxy changes, and accept custom API server URLs pointing at local tunnels without rejecting private DNS.
- Light mode is now a real sky-glass light theme instead of a dark-on-dark wash.
- Telegram report and backup schedules update immediately after saving settings without restarting the panel.

## 3.3.16

### Changed

- UI theme: deep Windows 7 Aero blue palette (dark blue wallpaper, blue glass cards/sidebar, white readable text, glossy highlights).
- Dashboard layout: single-column full-width cards on the overview page for a cleaner stacked view.

## 3.3.15

### Changed

- UI theme: Windows 7 Aero Glass style (translucent gradient cards with real backdrop blur, glossy top-edge highlights, subtle blue inner glow, glass sidebar with light edge, neutral glass icon chips instead of colored ones).
- Dashboard layout: equal-height cards in each row, vertically centered card content, and card action buttons wrap cleanly into rows instead of overlapping/overflowing.
- Dashboard: "User Region Lookup" card is now translated (new i18n keys added to all 13 locales).

### Fixed

- Glass effect actually applies: unprefixed `backdrop-filter` now survives CSS minification (previously only the `-webkit-` prefix remained, so Chrome computed `backdrop-filter: none`).

## 3.3.14

### Changed

- UI theme: Soft Glass style (frosted glass cards, softer gradient background, rounder surfaces, cleaner spacing).

## 3.3.13

### Changed

- UI theme cleanup: replaced heavy/gaudy polish with a cleaner modern style, fixed sidebar menu spacing/gaps, and simplified brand styling.

## 3.3.12

### Fixed

- Outbound subscription URL validation: transient DNS lookup timeout/failure no longer blocks save/preview for public hostnames (private/internal resolved IPs are still blocked).

### Changed

- UI visual polish: subtle animated gradient background, livelier sidebar/menu hover, smoother card/button transitions, and refreshed brand styling.

## 3.3.11

### Fixed

- Inbound Egress IP was saved by API but lost in frontend DBInbound model (field missing), so edit form always showed Default. Added `egress` to DBInbound model/type/constructor so saved value is preserved and displayed.

## 3.3.10

### Fixed

- Inbound form: Egress IP selector now uses explicit controlled state (watch/setValue) so IPv4/IPv6 selection is reliably saved instead of reverting to Default.

## 3.3.9

### Fixed

- Sidebar brand/header: cleaned up "Better Call Akbar" title (clearer, smaller, two-line layout).

## 3.3.8

### Fixed

- Inbound egress IPv4/IPv6 enforcement made stronger: injected freedom outbounds now use both `settings.domainStrategy` (UseIPv4/UseIPv6) and `streamSettings.sockopt.domainStrategy` (ForceIPv4/ForceIPv6).
- Managed egress outbounds are upserted (replaced) so older weak injected outbounds are not reused.

## 3.3.7

### Fixed

- Inbound egress IP family option was not persisted on inbound update (missing field copy in UpdateInbound), so IPv4/IPv6 selection could appear not to apply. Fixed persistence and kept config injection for selected inbounds.

## 3.3.6

### Added

- Inbound form/API: added per-inbound egress IP family option (`Default` / `IPv4` / `IPv6`). When set to IPv4/IPv6, panel injects dedicated freedom outbounds and routing rules so traffic from that inbound exits using the selected IP family.

## 3.3.5

### Fixed

- Admin/reseller quota: active client traffic usage no longer reduces the free allocatable pool. Free quota now stays locked to `limit - allocated` (only deleted-client consumed traffic in the permanent ledger reduces it), fixing the case where consuming an allocated subscription also shrank remaining quota.

## 3.3.4

### Changed

- Bumped bundled Xray core to v26.11.9 (latest Xray-core tag at release time).

## 3.3.3

### Changed

- Bumped bundled Xray core to v26.9.30 for newer fixes/performance.
- Reduced background job pressure for high-user panels: lowered Xray/traffic/presence/node/MTProto/IP-scan cadences, removed duplicate scheduled jobs, and increased client IP/speed limit scan interval from 2s to 5s.

## 3.3.2

### Fixed

- Panel web server: tuned HTTP timeouts (ReadHeaderTimeout/IdleTimeout) to shed stuck connections faster under high API load.

## 3.3.1

### Changed

- MTProto client form: added a separate "Bot proxy link" field (paste @MTProxybot tg://proxy / t.me/proxy link) so the original secret field is not replaced.

## 3.3.0

### Changed

- MTProto: accept pasted @MTProxybot proxy links (tg://proxy / t.me/proxy) in client secret field and auto-extract secret on save.
- MTProto: keep plain 32-hex secrets as-is (bot-compatible / same link as bot), while still normalizing FakeTLS ee/dd secrets when domain is present.

### Removed

- Removed experimental Docker official-sponsor auto-manage feature from panel (UI/backend/job). Use normal MTProto/mtg flow.

## 3.2.9

### Fixed

- Official Sponsor Proxy (per-client docker): track approximate traffic/online by sampling container network bytes in mtproto job (so usage/online no longer stays empty).

## 3.2.8

### Added

- MTProto client: per-client Official Sponsor Proxy (telegrammessenger/proxy via Docker) settings (enable/port + ad tag) with auto-apply on save/delete; supports separate sponsor port per client.

### Fixed

- Preserve/merge MTProto sponsor fields (ad tag / sponsor settings) in client records.

## 3.2.7

### Added

- MTProto inbound: optional Official Sponsor Proxy (telegrammessenger/proxy via Docker) settings (enabled/port/secret/tag) and auto-apply on save.

## 3.2.6

### Fixed

- Prevent MTProto sponsor/ad-tag from being applied to mtg-multi config (temporary safety guard) because ad-tag caused connection hangs; tag is still saved in panel for later compatible apply.

## 3.2.5

### Fixed

- Reordered MTProto mtg config sections (`secret-limits` before `secret-ad-tags`, `secrets` last) to avoid ad-tag config parsing issues causing `incorrect client random`.

## 3.2.4

### Changed

- Clarified MTProto sponsor flow: use panel/client share link (not @MTProxybot's plain-secret link) when proxy secret is FakeTLS.

## 3.2.3

### Fixed

- Bundle `mtg-multi v1.17.0` in release assets (replaces old bundled mtg binary) to support MTProto per-secret sponsor/ad-tag config without breaking proxy startup.

## 3.2.2

### Changed

- MTProto client form now shows the 32-hex secret to give to @MTProxybot (copy button) and clarifies the sponsor-tag flow (bot returns 32-char proxy tag to paste as Ad Tag; Telegram confirmation may take ~1 hour).

## 3.2.1

### Changed

- Improved MTProto client form for sponsor/ad-tag flow (copy secret, clearer adTag hint).

### Changed

- Node sync/heartbeat tuned for unstable links: lower cadence, higher timeouts, one retry before marking offline, reduced client-IP/global push frequency to reduce flapping and load.

### Fixed

- Made client “User Region” lookup reliable by adding a backend GeoIP endpoint and clearer UI states/errors.

### Changed

- Added main-page toggle for auto User Region lookup (approx, IP-based) and auto-lookup in client info when enabled.

### Fixed

- Improved “User Region (approx)” in client info: auto-loads client IPs when missing, shows clear no-IP/error states, and uses HTTPS GeoIP lookup.

### Added

- Added approximate IP-based “User Region” lookup in client info (IP log section). GPS/phone model are not available from server-side.

### Changed

- Removed dashboard “Charts / System History / Xray Metrics” sections from the index page to reduce UI clutter.

### Notes

- MTProto sponsor/channel panel setting, VLESS speed tuning defaults, and “client GPS/phone model” collection require additional design work and are not included in this release (server-side cannot obtain precise GPS/device model without client app changes).

### Fixed

- WireGuard raw `wireguard://` links are no longer injected into normal subscription link lists, preventing Telegram bots like MirzaBot from failing when a WireGuard client is present. Use JSON subscription or WireGuard `.conf` download for WireGuard configs.

## 3.0.1

### Fixed

- Outbound/subscription configs that contain public plaintext VLESS are now rejected by panel validation (matching stock Xray-core behavior) instead of being accepted and crashing Xray on startup.
- Subscription outbound merge now filters invalid outbounds as a safety net so bad stored entries cannot break config generation.

## 3.0.0

### Fixed

- WireGuard subscriptions now work correctly in Telegram bots. The panel generates WireGuard configs with the client's specific allowed IPs, ensuring Telegram clients can parse and use them.
- Routing saves are no longer treated as restart-worthy when they only reformat the rules, or when the settings UI writes an empty `domainStrategy`/`domainMatcher` value that the user never set.
- OpenVPN clients are no longer rerouted to the server's default interface while the panel's Xray TUN (`xuiovpneg0`) is briefly missing during an Xray restart. Existing rules are kept until the interface returns, and the warning is logged once instead of every reconcile tick.
- Changing an OpenVPN inbound's egress interface now removes the firewall rules that targeted the previous interface, so stale masquerade/forward rules can no longer shadow the new egress.
- Bare empty core log lines no longer show up as blank `ERROR - X-UI:` entries in the panel log.
- Adding or editing an outbound no longer restarts Xray on a shared-port (one-port multi-protocol) setup. Outbound and routing changes are applied through the core API, so existing VLESS connections stay up instead of dropping for the length of a core restart.
- Routing saves are no longer treated as restart-worthy when they only reformat the rules, or when the settings UI writes an empty `domainStrategy`/`domainMatcher` value that the user never set.

## 2.1.19

### Fixed

- Adding or editing an outbound no longer restarts Xray on a shared-port (one-port multi-protocol) setup. Outbound and routing changes are applied through the core API, so existing VLESS connections stay up instead of dropping for the length of a core restart.
- Routing saves are no longer treated as restart-worthy when they only reformat the rules, or when the settings UI writes an empty `domainStrategy`/`domainMatcher` value that the user never set.
- OpenVPN clients are no longer rerouted to the server's default interface while the panel's Xray TUN (`xuiovpneg0`) is briefly missing during an Xray restart. Existing rules are kept until the interface returns, and the warning is logged once instead of every reconcile tick.
- Changing an OpenVPN inbound's egress interface now removes the firewall rules that targeted the previous interface, so stale masquerade/forward rules can no longer shadow the new egress.
- Bare empty `[Error]` lines from the Xray core no longer show up as blank `ERROR - X-UI:` entries in the panel log.

## 2.1.18

### Added

- The dashboard swap gauge now has an edit action. You can resize the managed `/swapfile`, disable swap with `0`, and the panel updates `/etc/fstab` so the setting survives reboots. After saving, the panel asks whether to restart all cores so they run with the new memory limits.

### Fixed

- Adding multiple outbounds can no longer persist a config with empty or duplicate outbound tags. Validation now rejects the save with a clear error instead of letting Xray fail on the next start.
- Subscription outbounds whose tags collide with a manual outbound or another subscription are dropped while building the runtime config, instead of shipping ambiguous handlers to Xray.
- A config that saves but fails to start is now rolled back to the previous template, so a bad outbound cannot survive in the database and break every later restart.
- The Xray health job now probes the core API in addition to checking the process. A running-but-unresponsive core is restarted automatically instead of waiting for a manual restart.

## 2.1.17

### Fixed

- Fixed security monitor toggle failing with "invalid security configuration" when saving settings from the dashboard.

## 2.1.16

### Fixed

- Fixed broken Persian text in security/core controls and repaired README Persian encoding.
- Fixed collapsed sidebar brand display so the panel name is readable.

### Changed

- Further refreshed panel theme (colors, spacing, and modernized card/menu styling).

## 2.1.15

### Added

- Security monitor can now be turned on or off from the dashboard and settings modal. When disabled, flood sampling and request counting are skipped to reduce system load.
- Dashboard core controls: added "Start all cores" and "Restart all cores" actions for Xray, MTProto, and OpenVPN sidecars.

### Changed

- Refreshed dashboard card styling with a more modern look and cleaner hover states.
- Rewrote README with updated project overview, features, and installation instructions.

## 2.1.14

### Added

- Dashboard security card and manager: a new monitor samples the kernel connection table every 5 seconds and flags IPs that flood the panel or open too many concurrent / half-open (SYN-RECV) connections on any port, not just the panel port.
- Flagged IPs can be blocked and unblocked from the dashboard. Blocks use iptables/ip6tables with an nftables fallback, are persisted in the settings table, and survive restarts. Automatic blocking is available but off by default. Block and unblock actions are owner-only.

### Fixed

- Subscription pages now render correctly on mobile: the date formatter falls back safely when a WebView lacks Intl date styles, and heavy background effects (matrix rain, large blurs, backdrop filters) are disabled on small screens. Added responsive layouts for the built-in subscription page so long links, tables, and QR codes no longer overflow.

### Changed

- Panel hardening: repeated TLS handshake errors are aggregated instead of flooding the log, request headers are capped at 32 KB, the release build uses gin recovery without per-request debug logging, and a per-IP request guard rejects panel request floods with HTTP 429 before they reach the router.

## 2.1.13

### Added

- OpenVPN inbounds now expose client-attachment actions in the inbound list (attach existing clients / attach clients to other inbounds), making it easy to attach users to OpenVPN.

## 2.1.12

### Fixed

- Fixed build break in OpenVPN coexistence helper and kept dedicated x-ui-openvpn binary path to avoid conflicts with other OpenVPN managers.

## 2.1.11

### Fixed

- OpenVPN now runs via a dedicated x-ui binary path (x-ui-openvpn) to avoid conflicts with other OpenVPN managers on the same host.
- Added best-effort coexistence patching for ovpn-exclusive.sh (when present) so x-ui OpenVPN processes are not killed by external exclusivity watchdogs.

## 2.1.10

### Fixed

- OpenVPN process exit is detected immediately and state is cleared for fast restart, reducing downtime when the OpenVPN process is terminated unexpectedly.

## 2.1.9

### Fixed

- OpenVPN health check/reconcile runs every 5 seconds (instead of 10) to recover faster if the OpenVPN process exits unexpectedly, reducing client reconnect downtime.

## 2.1.8

### Fixed

- OpenVPN no longer restarts every ~30 seconds when egress/routing-related settings are refreshed. Egress interface changes are applied by reapplying routing rules only (no process restart), preventing client disconnect/reconnect loops.

## 2.1.7

### Added

- Built-in OpenVPN egress TUN: the panel auto-ensures a reserved Xray TUN inbound (	ag: tun-ovpn-egress, interface xuiovpneg0) so OpenVPN can use a stable egress path without conflicting with user-created xray0 interfaces.

### Changed

- New OpenVPN inbounds default their egress interface to xuiovpneg0. To route OpenVPN clients to a foreign exit, add an Xray routing rule that sends inbound tag 	un-ovpn-egress to the desired foreign outbound.
- OpenVPN routing falls back to the server default route (with a warning) if the configured egress interface does not exist, instead of leaving half-applied routing rules.

## 2.1.6

### Fixed

- OpenVPN egress routing is now reliable when a custom egress interface is set. The policy rule matches the VPN client subnet directly (no iif dependency) and stale rules from older versions are removed before reinstalling, so client traffic is actually routed through the selected tunnel/interface instead of falling back to the server's default IP.
- OpenVPN routing setup now waits briefly for the TUN device to appear before installing policy routes, preventing intermittent "connected but no traffic / wrong exit IP" after startup.

## 2.1.5

### Added

- OpenVPN inbounds accept an egress interface. When set, only that inbound's client subnet is policy-routed into the chosen interface (for example an Xray TUN inbound such as `xray0` or a WireGuard device), so OpenVPN clients exit through the foreign tunnel instead of the Iran server IP. Each inbound uses its own routing table and firewall comment, so it coexists with other OpenVPN or VPN daemons on the same host.

### Fixed

- Every Xray policy level now forces per-user uplink, downlink and online stats. A level that only defined timeouts silently disabled quota accounting and presence for every client on that level; WireGuard peers in particular could connect without their traffic being deducted.
- The release now bundles an Xray core built from the pinned `go.mod` commit instead of reusing the older core from a previous release, so WireGuard per-user session stats and the online-stats API match the panel code.

### Changed

- OpenVPN configs with a tunnel egress clamp MSS to 1360 to avoid fragmentation over tunnel-in-tunnel paths.

## 1.9.9.9

### Fixed

- Reseller and admin quota summaries now subtract the traffic already allocated to clients, so a 100 GB quota with a 10 GB client reports 90 GB remaining instead of 100 GB.
- Deleting a client now burns its allocated quota instead of refunding it; the remaining quota stays unchanged after deletion.
- Restored the Persian and other non-Latin UI translations that were corrupted into question marks, including the remaining-quota hint and the delete-client warning.

## 1.9.9

### Fixed

- WireGuard inbounds now always include a server tunnel address in generated Xray config. New WireGuard inbounds default to `10.0.0.1/24`, the inbound form exposes the local address field, and existing WireGuard inbounds missing an address are migrated automatically. This fixes WireGuard clients connecting but passing no traffic on some deployments.
- Admin and reseller panel quotas are now enforced when creating or updating clients. Client allocation cannot exceed the admin's remaining panel quota, and the client form shows the remaining quota for account creation.
- Deleting a client or bulk-deleting clients now warns that remaining traffic will be burned and not refunded to the admin quota.

## 1.9.0

### Fixed

- OpenVPN connected clients now appear online in the panel and their upload/download traffic is deducted from the client quota. The status parser supports OpenVPN status-version 1 files, so live sessions are counted correctly.
- WireGuard and OpenVPN subscription config downloads now use the correct `.conf`/`.ovpn` file names and content types, and subscription info URLs are generated from the active request host instead of an empty host.
- The subscription template now shows the WireGuard/OpenVPN section above the regular config list, making VPN configs easier to find.

## 1.8.1

### Fixed

- OpenVPN inbounds now default to full-tunnel routing (`redirectGateway: true`). New panel-managed OpenVPN clients receive a pushed default route, so their public IP changes to the server IP as users expect, instead of keeping the mobile/ISP IP while only DNS went through the tunnel. Existing inbounds keep their saved setting.

## 1.8.0

### Added

- The installer and the updater now create a 1 GiB swap file (`/swapfile-x-ui`) with `vm.swappiness=10`, so small servers stay responsive while the panel and Xray peak.
- Installations and updates tune the kernel for throughput: BBR with the `fq` qdisc, a larger accept backlog and local port range, TCP Fast Open, MTU probing, and a 1M file-descriptor limit for the panel service. VLESS/Xray transfers benefit without any change to server configs or features.
- Every OpenVPN inbound now runs on its own `tun-x<id>` device with its own firewall comment, so panel-managed tunnels no longer share a device or rules with other VPN servers on the same host.
- When an OpenVPN subnet already exists on the server (for example another panel's OpenVPN), the panel automatically assigns the inbound a free `10.180.0.0/16` subnet and regenerates client static IPs, so routes never collide.
- New OpenVPN inbounds automatically move to a free UDP/TCP port when the requested port is already bound by another service.

### Fixed

- Panel-managed OpenVPN clients connected but exchanged no traffic: the panel now enables IPv4 forwarding and installs MASQUERADE plus FORWARD rules for each tunnel subnet, and removes them when the inbound stops or is deleted.
- The installer and updater now install `iptables` and `iproute2`, which the OpenVPN routing setup needs.

## 1.7.1

### Fixed

- OpenVPN server startup no longer fails on OpenVPN 2.6+ with `Options error: the --auth-user-pass-verify directive should have at most 2 parameters`. The generated `auth-user-pass-verify` command is now passed as a single quoted argument, so panel-managed OpenVPN inbounds actually start and accept connections.

## 1.7.0

### Fixed

- OpenVPN `.ovpn` profiles no longer trigger the Android/iOS "Select Certificate" dialog: the client config now emits `setenv CLIENT_CERT 0` because the server runs with `verify-client-cert none`.
- OpenVPN profiles now inline the client's username and password inside `<auth-user-pass>`, so a downloaded profile connects with one tap instead of asking for credentials again.
- OpenVPN client configs now advertise `data-ciphers`, matching the server, which fixes handshakes on OpenVPN 2.5+ clients.
- The bundled subscription theme shipped a corrupted VPN section (unbalanced template tags, missing username/password block); it is now valid and identical to the embedded theme, so the panel no longer falls back and silently drops the OpenVPN details.
- OpenVPN username/password no longer truncate on mobile: each field is its own row with wrapping values and a one-tap copy button.

### Changed

- Background OpenVPN and MTProto reconcilers now recover from panics instead of taking the whole panel process (and systemd unit) down.
- The installer and updater now install the `openvpn` package, and a missing OpenVPN binary is reported with an actionable error instead of a bare start failure.

## Unreleased

### Changed

- Removed the vendored Windows OpenSSL installer from source and release archives; Windows users obtain third-party OpenSSL separately when needed.
- Reorganized packaging and localized documentation.
- Established bettercallakbar-owned documentation, CI, release, and container links.

## 1.5.3

### Changed

- Moved bettercallakbar's operational repository, release, installer, updater, and documentation links to `akbar1378ese-blip/bettercallakbar`.

### Fixed

- Reset client quota counters before automatic re-enable to prevent the expiry job from disabling the client again.
- Removed the duplicate success notification shown after resetting client traffic.
- Preserved `EMAIL`, `INBOUND`, and `HOST` remark-template identity variables across every generated configuration.
- Added complete client Activity JSON export instead of limiting downloads to the normal paginated API view.

## 1.5.2

### Added

- Added connection-aware client presence tracking with stable logical `ClientGuid` identity.
- Added Strict-B global logical-client IP-limit enforcement with same-IP deduplication across inbounds and nodes.
- Added root-authority Unix-socket coordination for IP-limit and client activity state.

### Fixed

- Fixed an Xray startup self-deadlock by separating lifecycle locking from configuration generation and correcting lock ordering.

## 1.5.1

### Changed

- Negotiated runtime-profile capabilities with remote nodes so mixed-version deployments select compatible synchronization behavior.
- Applied public plaintext VLESS outbounds through a full restart of the audited custom Xray core instead of the panel's embedded hot-apply validator.
- Updated the audited linux-amd64 release recipe to reproduce the release CGO-enabled, stripped panel binary and package the exact custom Xray runtime.

### Fixed

- Preserved multi-profile state correctly for tunnel and WireGuard inbounds while preventing unsupported profile payloads from leaking into their wire configuration.
- Made node inbound import opt-in and durable across legacy updates, preventing selection policy from being overwritten by omitted fields.
- Prevented reconciliation from deleting newly selected remote inbounds before their first safe import and adoption pass.
- Detached local mirrors that fall outside a reduced node selection without deleting the corresponding remote inbounds.
- Removed stale client, traffic, host, fallback, and ownership dependencies when local mirrors are detached, and invalidated all affected frontend caches.
- Retained plaintext VLESS entries received through outbound subscriptions while continuing to reject malformed outbounds and public plaintext Trojan outbounds.

## 1.5.0

### Added

- Runtime-backed multi-profile inbounds with automatic per-profile listeners and subscription generation for TCP/RAW, mKCP, WebSocket, HTTPUpgrade, gRPC, and XHTTP transports.
- Independent per-profile transport, TLS/REALITY, header, Sockopt, and runtime-binding controls.
- Runtime listener collision validation before inbound persistence, including safe use of the same numeric port across TCP and UDP.
- Start-after-first-use client expiration synchronization.

### Changed

- Reworked the subscription-profile editor, transport layouts, field ownership, and security controls across supported transports.
- Canonicalized the linux-amd64 release process to reproduce the validated live panel and package the audited bettercallakbar custom Xray runtime.
- Refined CLI menu borders, spacing, usage rows, and terminal alignment.

### Fixed

- Corrected profile header-map editing, TCP HTTP obfuscation, TLS and REALITY SNI synchronization, mKCP/finalmask ownership, and runtime shared-port routing.
- Prevented duplicate or conflicting runtime listeners from being persisted.
- Improved validation and synchronization between inbound profiles, generated runtime listeners, and subscription output.




