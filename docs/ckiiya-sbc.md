# Connecting Ckiiya Phone to Ckiiya SBC

Ckiiya SBC already knows Asterisk as its **PBX** endpoint type, and Ckiiya
Phone has a trunk type for the SBC, so the two need no passwords or SIP
tuning: each trusts the other by IP address.

```
carrier ──5060──▶ Ckiiya SBC ──(private side, from :5080)──▶ Ckiiya Phone :5060 ──▶ extension
extension ──▶ Ckiiya Phone ──▶ Ckiiya SBC :5080 ──(public side)──▶ carrier
```

Example addresses below: SBC private address `10.0.0.2`, Ckiiya Phone `10.0.0.20`,
your numbers `0414 000 100` to `0414 000 199` (`2564140001XX` in international form).

## 1. On Ckiiya SBC

**Trunks & PBXs → Add PBX**

| Field | Value |
|---|---|
| Name | Ckiiya Phone |
| Host | `10.0.0.20` |
| Port | `5060` (Ckiiya Phone's SIP port, under System) |
| Network side | Private (LAN) |
| Max concurrent calls | 0, or your channel limit |

**Routing**

- *Outbound*: from **Ckiiya Phone**, any number → your carrier.
- *Inbound*: from **your carrier**, prefix `256414000` → **Ckiiya Phone**.

## 2. On Ckiiya Phone

**Trunks → Add trunk**: type **Ckiiya SBC**, address `10.0.0.2`, port `5080`.
Set *Caller ID sent* to your main number, e.g. `256414000100`.

**Inbound routes → Add route**

| Number called | Goes to |
|---|---|
| `256414000100` | IVR *Main menu* (or a ring group, queue, extension) |
| `2564140001XX` | anything else in the range, e.g. reception |

Numbers arrive as the SBC sends them; a leading `+` is dropped before matching.
An exact number wins over a pattern, and a route with no number takes the rest.

**Outbound routes → Add route**

| Numbers dialled | Drop | Add | Trunks |
|---|---|---|---|
| `0XXXXXXXXX` | 1 | `256` | Ckiiya SBC |
| `00.` | 2 | | Ckiiya SBC |

Extension numbers always win over these patterns.

## 3. Check

- **Trunks** shows the SBC trunk *Up* within 30 seconds (Ckiiya Phone pings
  it with SIP OPTIONS).
- On the SBC, the Ckiiya Phone endpoint shows healthy too.
- Call your number from a mobile: the call history on both sides shows it, and
  the SBC's SIP trace shows the hand-off.

`tests/e2e-sbc.sh` runs exactly this set-up with SIPp as the carrier and checks
calls both ways, the number rewrite, the caller ID and that the carrier never
sees a phone's address.

## Both on one host

For a lab, both stacks can share a host: move Ckiiya Phone to SIP port 5062
(System → Network), point the SBC's PBX endpoint at port 5062, and run the
Phone UI on another port (`PHONE_LISTEN=:8081` in `.env`). The RTP ranges do
not overlap by default (SBC 20000-30000, Phone 10000-20000).
