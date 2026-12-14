# Ckiiya Phone

An open source PBX built on **Asterisk 22 LTS**, with a small control service
and a modern web UI for extensions, ring groups, queues, IVR menus, voicemail,
call recording and call history. It is the sister of
[Ckiiya SBC](https://github.com/CinthoDev/ckiiya-sbc): the SBC guards the
edge, Ckiiya Phone runs the calls inside. It runs as a Docker Compose stack or
as a lightweight Debian appliance image.

```
     carriers                          LAN
  ┌───────────┐  :5060  ┌────────────┐  :5080 ⇄ :5060  ┌──────────────────────────┐  SIP / RTP  ┌────────┐
  │ SIP trunk │◀──────▶│ Ckiiya SBC │◀──────────────▶│ Asterisk 22 (PJSIP)      │◀──────────▶│ phones │
  └───────────┘         └────────────┘                 │ extensions, groups,      │             └────────┘
                                                       │ queues, IVR, voicemail,  │
                                                       │ recording                │
                                                       └────────────┬─────────────┘
                                                                    │ AMI (127.0.0.1:5038)
                                                       ┌────────────▼─────────────┐
                                                       │ ckiiya-phone (Go)        │──▶ web UI :8080
                                                       │ API, config generator,   │
                                                       │ presence, CDRs (SQLite)  │
                                                       └──────────────────────────┘
```

## What v1 does

**Calls**
- Extensions with SIP accounts (PJSIP), several phones per extension, ring
  time, caller ID for outside calls, and per-extension recording (in, out, all).
- Voicemail per extension, with message-waiting lights; listen, download and
  delete in the UI. From a phone: `*97` own box, `*98` any box.
- Do not disturb (`*78` / `*79`) and call forwarding (`*72<number>` / `*73`),
  from the phone or the UI. `*8` picks up a ringing colleague, `*43` is an echo test.
- Ring groups: ring everyone, or one after another, then a fallback destination.
- Queues: callers hear music and their place in line; round robin, longest idle,
  fewest calls and more; wrap-up time, maximum wait, pause and resume agents live.
- IVR menus: upload a greeting (any WAV; converted to telephone quality), send
  each key anywhere, optional dial-by-extension, timeout and invalid-key handling.
- Trunks: a **Ckiiya SBC** trunk needs only the SBC's address (no password,
  identified by IP); direct carrier trunks support digest auth and registration.
  Inbound routes by number called (exact or pattern), outbound routes by dial
  pattern with digit strip/prepend, trunk failover and per-trunk call limits.

**Web UI**
- Dashboard: calls now, today's calls by hour (inbound, internal, outbound),
  missed calls, extension presence, queue and trunk health.
- Presence for every extension (available, ringing, on a call, on hold,
  do not disturb, offline), always shown with a glyph and a word, never colour alone.
- Call history: one row per call however many phones rang, who answered,
  recordings to play, search and filters, CSV export.
- System settings, users (admin and read-only), backup and restore. Light and dark mode.

Changes apply **live**: ckiiya-phone rewrites Asterisk's configuration and
reloads only the modules that changed, so calls in progress are not dropped.
Changing the SIP address, port or TCP restarts the call engine, and the UI says so.

## Quick start (Docker Compose)

Requirements: a Linux host with Docker on your LAN. Both services use host
networking.

```sh
git clone https://github.com/CinthoDev/ckiiya-phone && cd ckiiya-phone
docker compose up -d --build
```

Open `http://<host>:8080` and create the admin account. The setup screen asks
for a one-time setup token, which only someone with access to the host can read:

```sh
docker compose logs ckiiya-phone | grep "setup token"
```

Then:

1. **Extensions**: add one per person; *Phone setup* shows what to type into the phone.
2. **Trunks**: add your Ckiiya SBC (its private address, port 5080), then an
   inbound route for your number and an outbound route such as `0XXXXXXXXX`,
   drop 1, add `256`. On the SBC, add this box as a PBX (see [docs/ckiiya-sbc.md](docs/ckiiya-sbc.md)).
3. Ring groups, queues and IVR menus as you need them.

Open these on your firewall, LAN side: UDP 5060 (SIP), UDP 10000-20000 (RTP),
TCP 8080 (UI, restrict to your admin network).

## Appliance image

`image/` builds a Debian 12 disk image (UEFI, qcow2 for KVM/Proxmox, raw for
`dd`) with Asterisk and ckiiya-phone as systemd services, an nftables
firewall, SSH keys only, and automatic security updates. See
[docs/install.md](docs/install.md).

```sh
sudo ./image/build.sh     # or run the "image" job of the CI workflow
tests/boot.sh image/build/ckiiya-phone-1.0.0-amd64.qcow2   # boot it in QEMU and test it
```

The CI "image" run also boot-tests the image in QEMU (UEFI): no failed units,
DHCP, services, firewall, first-run setup, an extension and a call, and a reboot.

## Repository layout

| Path | What |
|---|---|
| `control/` | Go control service: API, Asterisk config generator, AMI client, embedded UI |
| `control/internal/asterisk/render.go` | Every Asterisk `.conf` file, generated from the database |
| `web/` | React + Tailwind UI |
| `asterisk/` | Asterisk 22 LTS container (compiled from source) and its supervisor |
| `image/` | mkosi appliance image |
| `tests/` | End-to-end tests: a Python test phone, SIPp scenarios, `e2e.sh`, `e2e-sbc.sh` |
| `docs/` | Install, Ckiiya SBC and architecture notes |

## Testing

```sh
make test                                                  # Go unit tests
docker compose up -d --build
PHONE_IP=<host ip> ADMIN_PASSWORD=<pw> tests/e2e.sh        # direct call, recording, voicemail,
                                                           # DND, forwarding, ring group,
                                                           # queue, IVR with DTMF
HOST_IP=<host ip> SBC_PASSWORD=<pw> PHONE_PASSWORD=<pw> \
  PHONE_API=http://127.0.0.1:8081 tests/e2e-sbc.sh         # calls both ways through Ckiiya SBC
```

`e2e-sbc.sh` expects a Ckiiya SBC stack on the same host (UI on 8080) and
Ckiiya Phone's UI on another port (`PHONE_LISTEN=:8081`); it moves Ckiiya Phone
to SIP port 5062 for the test. CI runs both.

## Not in v1 (planned)

- Conference rooms, paging and intercom, call parking.
- Time conditions (office hours) and holiday routing.
- Phone provisioning (auto-configuring Yealink, Grandstream and others).
- Voicemail to email, and fax.
- WebRTC softphone in the browser, and high availability with Ckiiya SBC v2.

## License

Ckiiya Phone is GPL-2.0, matching Asterisk. The images also ship Asterisk and
other third-party software as separate programs; see
[THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md) for their licences, source
links and the written source offer.
