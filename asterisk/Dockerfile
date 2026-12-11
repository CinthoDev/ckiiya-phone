# syntax=docker/dockerfile:1
# Asterisk LTS for Ckiiya Phone, built from the official source release.
#
# Debian does not ship a current Asterisk, so it is compiled here with only
# the modules Ckiiya Phone uses (PJSIP, queues, voicemail, MixMonitor, AMI).
# The "dist" stage holds just the installed files; image/build.sh copies it
# into the appliance image so Compose and the appliance run the same build.

ARG BASE=debian:bookworm-slim
ARG ASTERISK_VERSION=22.12.0

FROM ${BASE} AS build
ARG ASTERISK_VERSION
ENV DEBIAN_FRONTEND=noninteractive
RUN apt-get update && apt-get install -y --no-install-recommends \
      build-essential pkg-config ca-certificates curl bzip2 patch python3 \
      libedit-dev libjansson-dev libxml2-dev uuid-dev libsqlite3-dev libssl-dev \
      libsrtp2-dev libcurl4-openssl-dev libopus-dev \
 && rm -rf /var/lib/apt/lists/*
WORKDIR /src
# An optional "ca" build secret lets builds work behind a TLS-intercepting proxy.
# Sources come from git (Asterisk and its bundled pjproject), so the build
# only needs github.com. An optional "ca" build secret lets it work behind a
# TLS-intercepting proxy.
RUN --mount=type=secret,id=ca,target=/run/secrets/ca,required=false \
    set -e; \
    if [ -s /run/secrets/ca ]; then cp /run/secrets/ca /usr/local/share/ca-certificates/build-ca.crt && update-ca-certificates; fi; \
    apt-get update && apt-get install -y --no-install-recommends git && rm -rf /var/lib/apt/lists/*; \
    git -c advice.detachedHead=false clone -q --depth 1 --branch "${ASTERISK_VERSION}" https://github.com/asterisk/asterisk.git .; \
    . third-party/versions.mak; \
    git -c advice.detachedHead=false clone -q --depth 1 --branch "${PJPROJECT_VERSION}" https://github.com/pjsip/pjproject.git third-party/pjproject/source; \
    third-party/apply_patches "$PWD/third-party/pjproject/patches" "$PWD/third-party/pjproject/source"
RUN set -e; \
    ./configure --prefix=/usr --sysconfdir=/etc --localstatedir=/var --libdir=/usr/lib \
      --with-pjproject-bundled --with-jansson --without-x11 --without-gtk2 >/tmp/configure.log; \
    make menuselect.makeopts; \
    menuselect/menuselect \
      --disable-category MENUSELECT_CORE_SOUNDS --disable-category MENUSELECT_MOH --disable-category MENUSELECT_EXTRA_SOUNDS \
      --disable BUILD_NATIVE --disable chan_iax2 --disable chan_unistim \
      --disable app_festival --disable cdr_radius --disable cel_radius --disable res_snmp \
      menuselect.makeopts; \
    make -j"$(nproc)"; \
    make install DESTDIR=/dist; \
    rm -rf /dist/usr/include /dist/usr/share/man; \
    find /dist -name '*.so*' -type f -exec strip --strip-unneeded {} +
# /var/run is a symlink in the runtime image; Ckiiya Phone keeps run files in its data directory.
RUN rm -rf /dist/var/run

FROM scratch AS dist
COPY --from=build /dist/ /

FROM ${BASE}
ENV DEBIAN_FRONTEND=noninteractive
# Runtime libraries. Newer releases renamed some to *t64; pick whichever exists.
RUN apt-get update \
 && pick() { for p in "$@"; do apt-cache show "$p" >/dev/null 2>&1 && { echo "$p"; return; }; done; }; \
    apt-get install -y --no-install-recommends \
      libedit2 libjansson4 libxml2 libuuid1 libsqlite3-0 libsrtp2-1 libopus0 ca-certificates tzdata \
      $(pick libssl3t64 libssl3) $(pick libcurl4t64 libcurl4) \
      asterisk-core-sounds-en-wav asterisk-moh-opsound-wav \
 && rm -rf /var/lib/apt/lists/* \
 && groupadd -r -g 10001 phone && useradd -r -M -u 10001 -g 10001 -d /var/lib/ckiiya-phone phone
COPY --from=dist / /
# Sounds and music on hold come from the distribution's packages.
RUN (test -e /usr/share/asterisk/sounds/en || ln -s en_US_f_Allison /usr/share/asterisk/sounds/en) \
 && rm -rf /var/lib/asterisk/sounds && ln -s /usr/share/asterisk/sounds /var/lib/asterisk/sounds
COPY supervise.sh /usr/local/bin/supervise.sh
USER phone
ENTRYPOINT ["/usr/local/bin/supervise.sh"]
