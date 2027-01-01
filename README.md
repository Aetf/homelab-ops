# homelab-ops

Host-side maintenance scripts for Aetf's homelab server. Each script is
driven by a systemd user timer that lives in the (separate) dotfiles repo,
scoped to the homelab host via a yadm `##h.<hostname>` alternate.

## Scripts

- `bin/check-gateway` — daily gateway health check against the cluster's
  declaration of the device: relays the findings of `gateway-health`, which
  the cluster renders onto the UDM-SE; probes each certificate the
  reverse proxy obtains from the LAN (served, verified for its name, three
  weeks or more left); and checks that the controller's autobackups are
  copied off the device and recent. Every run writes its findings to
  `/var/lib/host-checks/check-gateway.prom`, which the host's node_exporter
  serves to the cluster's rules. Mails each finding with the playbook
  that answers it, an entry of §3 of
  [kluster's gateway document](https://github.com/Aetf/kluster/blob/main/docs/physical/gateway.md).
- `bin/check-in <job>` — a job's check-in to its Home Assistant dead-man
  timer: one POST, with no body, to the webhook URL in
  `~/.config/check-in/<job>.url`, whose automation restarts that job's timer.
  A unit runs it as `ExecStartPost=`, so only a run that succeeded checks in;
  the timer expiring tells the operator the job stopped. The URL is the
  credential, so it is read from the file and never passed as an argument.
- `bin/gateway-backup-pull` — weekly pull of the UniFi controller's
  autobackups from the gateway into `~/.config/gw-backups`; a transfer that
  fails is named on stderr and in the exit status. The AdGuard resolvers'
  configuration is declared by the cluster and not copied.
- `bin/bili-cdn-probe` — measures the Bilibili video CDN edges reachable
  from the LAN on the cache-miss path (fresh ranges of moderately watched
  videos; cache hits are fast everywhere) and prints the AdGuard DNS
  rewrites that would steer each mirror name to its fastest edges, or answer
  NXDOMAIN for a name whose streams carry an Akamai backup when Akamai is
  decisively faster. Overseas, Bilibili spreads a video's streams over Akamai
  and its cloud mirrors at random, and the edge pool behind each mirror name
  spans an order of magnitude in throughput. It writes no rule: AdGuard's
  rules are declared by the cluster. Needs `uvx` (`yt-dlp` fetches
  freshly signed stream URLs) and `curl`.

## Phone

- `touchlock/` — keeps the touchscreen of a rooted (Magisk) Android phone
  locked while `adb shell input` keeps working, for a phone that is driven
  remotely and has no screen lock. It holds the input device exclusively;
  `SIGUSR1` opens the touchscreen for half an hour, `SIGUSR2` locks it again.
  `touchlock/install <adb serial>` builds it and installs it as a Magisk boot
  script. It stops casual use, not an attacker: a USB mouse or a reflash gets
  around it.

- `wechat/wx` — reads and sends WeChat messages on that phone over adb.
  WeChat hides its accessibility tree, so `wx watch` reads incoming text from
  the system notifications, and `wx send` checks the chat window by pixels: it
  types only when the open chat's title bar matches the one recorded with
  `wx learn`, and does not send the same text twice within ten minutes.
  The coordinates are for a 1080x2340 screen with Gboard. Needs `adb` and the
  `mobilecli` that the mobile-mcp plugin downloads; `wx --help` lists the
  commands.

## Containerized jobs

- `dmarc-check/` — daily DMARC aggregate-report triage. Unlike the `bin/`
  scripts (host shims), this runs in a self-contained image built from
  `dmarc-check/Containerfile` by the mise `projects:sync` task and fired by
  a `podman run` oneshot service + `.timer`. A Gmail filter labels incoming
  reports `DMARC/Reports` outside the inbox; the job triages the unread
  ones over IMAP. A senders inventory (`senders.json`: the domain's own
  DKIM/SPF identities and networks, plus notes) decides deterministically
  whether a failing record is the domain's own mail; a Claude model, asked
  through one Messages API request per report, gets the raw per-record auth
  results and the inventory and returns ACTION or NOTICE, and can raise but
  not lower that floor. Every report with failures yields
  a summary mail whose `List-Id` names its tier, so Gmail files notices
  outside the inbox and lets only actions in. Credentials are injected at
  runtime (`~/.config/dmarc-check/env`), including the Console API key
  (`ANTHROPIC_API_KEY`) the requests authenticate with. See
  `dmarc-check/dmarc_check.py`.
- `seedwatch/` — qBittorrent seed lifecycle reconciler with a small web
  UI. The download client hardlinks completed torrents into the media
  library, so `st_nlink == 1` on every media file of a settled torrent
  means the library dropped it: such torrents are auto-tagged `ToDelete`
  (a `Keep` tag vetoes), and `ToDelete` torrents whose per-tracker share
  ratio target is met are deleted through the qB API, cross-seed aware
  (the last torrent holding a shared file is the one that deletes it).
  The tag is the sole delete authorization; the web UI serves the report
  (partial deletions, anomalies, orphan files) and one-click tag
  adjudication. Policy lives in a mounted `config.toml`; `dry_run` mode
  logs intended actions to an audit journal without mutating anything.
  Runs as a long-lived quadlet service; see `seedwatch/`.

## Installation

This repo is its own [vfox tool plugin](https://mise.jdx.dev/tool-plugin-development.html),
installed and pinned globally with [mise](https://mise.jdx.dev):

```toml
[tools]
"vfox:Aetf/homelab-ops" = "<git commit sha or tag>"
```

`mise install` downloads the pinned ref and exposes `bin/` through mise
shims (`~/.local/share/mise/shims/…`), which is the stable path the systemd
units use. `HOMELAB_OPS_HOME` points at the installed copy.
