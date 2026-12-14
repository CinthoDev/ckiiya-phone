# Third-party software

Ckiiya Phone itself is GPL-2.0 (see [LICENSE](LICENSE)). The container images
and the appliance image built from this repository also contain the
third-party software below, under their own licences.

## Programs shipped in the images

| Component | Licence | Where it comes from | Source code |
|---|---|---|---|
| Asterisk 22 LTS | GPL-2.0 | Compiled from the upstream git tag by [asterisk/Dockerfile](asterisk/Dockerfile) (`ASTERISK_VERSION`) | <https://github.com/asterisk/asterisk> (tag matching the shipped version) |
| pjproject (bundled with Asterisk) | GPL-2.0-or-later | Cloned at the version Asterisk pins in `third-party/versions.mak`, with Asterisk's patches | <https://github.com/pjsip/pjproject> |
| Asterisk core sounds (English) and music on hold | CC-BY-SA 3.0 (see each package's copyright file) | Debian packages `asterisk-core-sounds-en-wav`, `asterisk-moh-opsound-wav` | <https://sources.debian.org/src/asterisk-core-sounds/>, <https://sources.debian.org/src/asterisk-moh-opsound/> |
| Debian 12 and Alpine base systems | Various (mostly GPL, LGPL, MIT, BSD) | Base layers of the images | <https://sources.debian.org>, <https://gitlab.alpinelinux.org/alpine/aports> |

Each container image keeps its upstream licence files (for example under
`/usr/share/doc/*/copyright` on Debian-based images).

### Written offer

For at least three years after we last distribute a given image, the
Ckiiya Phone maintainers will give anyone who asks a complete copy of the
corresponding source code for the GPL-licensed programs in it (Asterisk,
pjproject and the GPL parts of the base system), on a medium customarily used
for software interchange, for no more than the cost of making the copy. Ask
by opening an issue at <https://github.com/CinthoDev/ckiiya-phone/issues> and
naming the image and version.

## Bundled with the web UI

| Component | Licence | Licence text |
|---|---|---|
| DM Sans (via @fontsource/dm-sans) | SIL Open Font License 1.1 | [licenses/OFL-1.1-dm-sans.txt](licenses/OFL-1.1-dm-sans.txt) |
| DM Mono (via @fontsource/dm-mono) | SIL Open Font License 1.1 | [licenses/OFL-1.1-dm-mono.txt](licenses/OFL-1.1-dm-mono.txt) |
| Sora (via @fontsource/sora) | SIL Open Font License 1.1 | [licenses/OFL-1.1-sora.txt](licenses/OFL-1.1-sora.txt) |
| React, React Router | MIT | <https://github.com/facebook/react>, <https://github.com/remix-run/react-router> |
| Lucide icons (lucide-react) | ISC | <https://github.com/lucide-icons/lucide> |

The font licences are also served by the UI at `/licenses/`.

## Go modules in the control service

See [control/go.mod](control/go.mod). All are under licences compatible with
GPL-2.0 (BSD-style or MIT); their licence texts are in the module sources.

## Test tools (not shipped)

The end-to-end tests use SIPp (GPL-2.0) and Python container images at test time only.
