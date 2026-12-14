# Architecture

Two processes share one data directory (`/var/lib/ckiiya-phone`) and run as
the same unprivileged user (uid 10001):

- **ckiiya-phone** (Go, one static binary): the web UI and REST API, the
  SQLite database, and the generator of every Asterisk configuration file.
- **Asterisk 22 LTS** (PJSIP): calls, media, voicemail, queues and recording.
  It is started by a small supervisor that waits until ckiiya-phone has
  written `asterisk.conf`, and restarts Asterisk if it exits.

```
browser ──HTTP──▶ ckiiya-phone ──writes──▶ DATA/asterisk/*.conf ◀──reads── Asterisk
                       │  ▲                                                  │
                       │  └──────── AMI events (CDRs, presence, queues) ─────┤
                       └─────────── AMI actions (reload, DB, status) ───────▶┘
```

## Configuration is generated, never edited

All PBX objects (extensions, ring groups, queues, IVRs, prompts, trunks,
inbound and outbound routes) live in one SQLite table, `objects`, as JSON with
a shared unique `number` column, so an extension and a queue can never claim
the same number. On every change ckiiya-phone renders all `.conf` files
(`control/internal/asterisk/render.go`), writes only the files whose content
changed (atomically), and reloads only the matching modules over AMI
(`module reload res_pjsip.so`, `dialplan reload`, …). Calls in progress
continue. A change of SIP address, port or TCP needs `core restart now`,
because PJSIP transports cannot be reloaded; the UI warns first.

Rendering is a pure function of the database and the settings, so it is
unit-tested without Asterisk, and the same input always gives byte-identical
files.

## Dialplan in brief

| Context | Role |
|---|---|
| `ckp-internal` | where phones' calls start: feature codes, numbers, outbound routes |
| `ckp-numbers` | every number (extension, group, queue, IVR) with BLF hints |
| `ckp-ext-N` | an extension: DND, forwarding, ring, then voicemail on no answer or busy |
| `ckp-agent` | how a group or queue rings an extension (skips DND, rings all its phones) |
| `ckp-group-ID`, `ckp-queue-ID`, `ckp-ivr-ID` | ring groups, queues, IVR menus |
| `ckp-from-ckp-trunk-ID` | calls from a trunk, matched by number called |
| `ckp-out-ID` | an outbound route: rewrite, caller ID, trunks in order with failover |
| `ckp-record` | MixMonitor, with an optional notice prompt for callers |

DND and call forwarding live in AstDB (`CKP/dnd/N`, `CKP/cf/N`), so the phone
feature codes and the UI change the same state.

## Live data

ckiiya-phone holds one AMI connection to `127.0.0.1:5038` (bound to loopback
only, with a random secret stored in the database). From its events it keeps:

- **Call history**: each `Cdr` event is stored; legs that share a `LinkedID`
  are shown as one call, with who answered and the recording if any.
- **Presence**: contact status (registered or not), device state (ringing,
  in use, on hold) and DND give each extension one state for the UI.
- **Queues and calls in progress** are read on demand (`QueueStatus`,
  `CoreShowChannels`).

## Ckiiya SBC hand-off

A trunk of kind `sbc` renders a PJSIP endpoint with no authentication, an AOR
pointing at the SBC's private port (5080), an `identify` section matching the
SBC's address, and `send_connected_line = no` so no mid-call re-INVITEs are
sent just to rename the far end. On the SBC side, Ckiiya Phone is a plain
**PBX** endpoint. See [ckiiya-sbc.md](ckiiya-sbc.md).

## Security

- AMI listens on 127.0.0.1 only; ARI and the HTTP server are not loaded.
- The UI needs a login (admin or read-only); the first admin is created with a
  one-time setup token from the log. Login attempts are rate limited.
- Extension secrets are random 20-character strings by default; Asterisk only
  accepts phones that authenticate, and trunks only from their addresses.
- Read-only users never see SIP passwords, voicemail or recordings.
