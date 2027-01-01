# Installing Ckiiya Phone

## Option A: Docker Compose (any Linux host)

```sh
git clone https://github.com/CinthoDev/ckiiya-phone && cd ckiiya-phone
cp .env.example .env              # optional: time zone, UI port, pre-create the admin
docker compose up -d --build
```

The first build compiles Asterisk and takes a few minutes. Data (settings,
call history, voicemail, recordings, prompts and the generated Asterisk
configuration) lives in the `ckiiya-phone_phone-data` volume. Back up the
settings and objects with the UI (System → Backup); copy the volume to keep
voicemail and recordings too.

Set `TZ` in `.env` (default `Africa/Kampala`): call history, voicemail and
recording times use it.

Upgrading: `git pull && docker compose up -d --build`.

## Option B: Appliance image (VM or bare metal)

Download `ckiiya-phone-<version>-amd64.qcow2` from the
[latest release](https://github.com/CinthoDev/ckiiya-phone/releases/latest),
or build it yourself:

```sh
sudo apt install mkosi qemu-utils zstd systemd-boot systemd-boot-efi mtools dosfstools  # mkosi >= 24, plus docker
sudo ./image/build.sh
```

Debian 12 no longer packages Asterisk, so `build.sh` compiles it with
`asterisk/Dockerfile` (on Debian 12, as the container does) and copies the
result into the image. You get `image/build/ckiiya-phone-1.0.0-amd64.qcow2`.

- **Proxmox / KVM**: create a VM with UEFI (OVMF) firmware, 2 vCPU, 2 GB RAM,
  and import the qcow2 as its disk
  (`qm importdisk <vmid> ckiiya-phone-1.0.0-amd64.qcow2 <storage>`).
- **Bare metal**: `zstd -dc ckiiya-phone_1.0.0.raw.zst | sudo dd of=/dev/sdX bs=4M status=progress`.

The root partition grows to the disk size on first boot. Every wired NIC
uses DHCP (systemd-networkd). A PBX is better on a static address: replace
`/etc/systemd/network/80-dhcp.network` with, for example,

```
[Match]
Name=en* eth*

[Network]
Address=10.0.0.20/24
Gateway=10.0.0.1
DNS=1.1.1.1
DNS=8.8.8.8
```

and run `systemctl restart systemd-networkd`.

The root account has no password and SSH accepts keys only. Add your key from
the VM console: `mkdir -p /root/.ssh && nano /root/.ssh/authorized_keys`.

Then open `http://<address>:8080` and create the admin account. The setup
screen asks for a one-time setup token, printed in the service log
(`journalctl -u ckiiya-phone | grep "setup token"`) and saved in
`/var/lib/ckiiya-phone/setup-token` until the admin exists.

Services: `ckiiya-phone`, `ckiiya-phone-asterisk`
(`journalctl -u ckiiya-phone -f`; Asterisk's own log is
`/var/lib/ckiiya-phone/log/messages`). The firewall is `/etc/nftables.conf`;
adjust the SIP port or RTP range there if you change them under System.

## Sizing

| Extensions | Concurrent calls | vCPU | RAM | Disk |
|---|---|---|---|---|
| up to 50 | 15 | 1 | 1 GB | 20 GB |
| up to 300 | 60 | 2 | 2 GB | 50 GB |
| 300+ | 100+ | 4 | 4 GB | size for recordings |

Recordings use about 1 MB per call minute (WAV, 8 kHz). Retention is set
under System and old files are deleted every night.

## Securing the web UI

The UI listens on port 8080 over plain HTTP. Restrict it to your management
network in the firewall, or serve it over HTTPS by setting `PHONE_WEB_CERT` and
`PHONE_WEB_KEY` (in `.env` or `/etc/default/ckiiya-phone`).

## Phones

Any SIP phone or softphone works. Per extension, *Phone setup* in the UI shows
the server address, user name and password. Use G.711 a-law (the default) and
RFC 2833 / RFC 4733 DTMF.

## Releases

Each release is made by the Release workflow when `VERSION` changes on
`main` (or by hand from the Actions tab). It checks that `VERSION` matches
`ImageVersion` in `image/mkosi.conf`, runs CI with the image build and boot
test, and publishes the image and its checksum as a GitHub release. To
release, bump both and merge.

