#!/usr/bin/env bash
# Boot test for the appliance image: boots it in QEMU with UEFI firmware and
# checks it the way a new owner would use it.
#
#   tests/boot.sh image/build/ckiiya-phone-1.0.0-amd64.qcow2
#
# Checks: boots to multi-user with no failed units, the network comes up by
# DHCP, the root partition grew, ckiiya-phone and Asterisk run as the phone
# user, the firewall is on, the web UI and API answer, first-run setup with
# the token works, an extension can be added and goes live in Asterisk, and a
# SIPp call from that extension to the echo test (*43) is answered and lands
# in the call history.
#
# Needs: qemu-system-x86_64, OVMF, ssh, curl, python3, docker (for SIPp).
# Uses KVM when /dev/kvm is usable, which makes it about ten times faster.
set -euo pipefail

IMG="$(realpath "${1:?usage: tests/boot.sh <image.qcow2>}")"
HERE="$(cd "$(dirname "$0")" && pwd)"
SIPP="${SIPP_IMAGE:-ctaloi/sipp}"
first() { for f in "$@"; do [ -e "$f" ] && { echo "$f"; return 0; }; done; return 0; }
CODE="${OVMF_CODE:-$(first /usr/share/OVMF/OVMF_CODE_4M.fd /usr/share/OVMF/OVMF_CODE.fd)}"
VARS="${OVMF_VARS:-$(first /usr/share/OVMF/OVMF_VARS_4M.fd /usr/share/OVMF/OVMF_VARS.fd)}"
SSH_PORT=2222 WEB_PORT=18080 SIP_PORT=15060
API="http://127.0.0.1:$WEB_PORT"
W=$(mktemp -d); JAR="$W/jar"
pass=0; fail=0
ok()  { echo "  PASS  $*"; pass=$((pass+1)); }
bad() { echo "  FAIL  $*"; fail=$((fail+1)); }
# One shared SSH connection: the image's firewall allows 10 new SSH
# connections a minute per address, which one per check would exceed.
vm()  { ssh -q -i "$W/key" -p $SSH_PORT -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null -o ConnectTimeout=5 \
          -o ControlMaster=auto -o ControlPath="$W/ssh-%C" -o ControlPersist=120 root@127.0.0.1 "$@"; }
ast() { vm "cd / && runuser -u phone -- asterisk -C /var/lib/ckiiya-phone/asterisk/asterisk.conf -rx '$1'"; }
api() { curl -fsS -b "$JAR" -c "$JAR" -H 'Content-Type: application/json' "$@"; }
py()  { python3 -c "import json,sys; d=json.load(sys.stdin); $1"; }
cleanup() {
  [ -f "$W/qemu.pid" ] && kill "$(cat "$W/qemu.pid")" 2>/dev/null || true
  if [ "$fail" != 0 ] || [ "${KEEP_CONSOLE:-}" ]; then echo "== serial console (last 80 lines)"; tail -n 80 "$W/console.log" 2>/dev/null || true; fi
  rm -rf "$W"
}
trap cleanup EXIT

echo "== boot $(basename "$IMG")"
[ -n "$CODE" ] && [ -n "$VARS" ] || { echo "OVMF firmware not found; install the ovmf package"; exit 2; }
cp "$VARS" "$W/vars.fd"
qemu-img create -q -f qcow2 -b "$IMG" -F qcow2 "$W/disk.qcow2" 8G   # a bigger disk, to see the root partition grow
ssh-keygen -q -t ed25519 -N '' -f "$W/key"
accel=(-accel tcg); [ -w /dev/kvm ] && accel=(-accel kvm -cpu host)
# The SSH key reaches root through a systemd credential (SMBIOS type 11), the
# way a cloud or Proxmox user can provision it without touching the image.
qemu-system-x86_64 -machine q35 "${accel[@]}" -m 2048 -smp 2 \
  -drive if=pflash,format=raw,readonly=on,file="$CODE" -drive if=pflash,format=raw,file="$W/vars.fd" \
  -drive file="$W/disk.qcow2",if=virtio \
  -netdev user,id=n0,hostfwd=tcp:127.0.0.1:$SSH_PORT-:22,hostfwd=tcp:127.0.0.1:$WEB_PORT-:8080,hostfwd=udp:0.0.0.0:$SIP_PORT-:5060 \
  -device virtio-net-pci,netdev=n0 \
  -smbios "type=11,value=io.systemd.credential.binary:ssh.authorized_keys.root=$(base64 -w0 "$W/key.pub")" \
  -display none -serial file:"$W/console.log" -daemonize -pidfile "$W/qemu.pid"
start=$(date +%s)
for _ in $(seq 60); do vm true 2>/dev/null && break; sleep 10; done
vm true 2>/dev/null && ok "booted, SSH with the provisioned key after $(( $(date +%s) - start )) s (${accel[1]})" || { bad "no SSH after 10 minutes"; exit 1; }

echo "== system"
if vm 'systemctl is-system-running --wait' >/dev/null 2>&1; then ok "system running, no failed units"; else
  bad "failed units: $(vm 'systemctl --failed --no-legend --plain' | tr '\n' ' ')"
  for u in $(vm 'systemctl --failed --no-legend --plain' | awk '{print $1}'); do echo "        -- $u:"; vm "journalctl -b -u $u --no-pager -o cat | tail -n 15" | sed 's/^/        /'; done
fi
[ "$(vm hostname)" = ckiiya-phone-01 ] && ok "hostname ckiiya-phone-01" || bad "hostname is $(vm hostname)"
ip=$(vm "ip -4 -o addr show scope global | awk '{print \$4}'" | head -1)
[ -n "$ip" ] && ok "network up by DHCP ($ip on $(vm "ip -4 -o addr show scope global | awk '{print \$2}'" | head -1))" || bad "no IPv4 address"
size=$(vm "df -BG --output=size / | tail -1 | tr -dc 0-9")
[ "$size" -ge 6 ] && ok "root partition grew to ${size} GB" || { bad "root partition is ${size} GB"; vm 'lsblk; journalctl -b -u ckiiya-growroot --no-pager -o cat | tail -n 15' | sed 's/^/        /'; }
for u in ckiiya-phone ckiiya-phone-asterisk nftables ssh; do
  [ "$(vm systemctl is-active $u)" = active ] && ok "$u active" || bad "$u is $(vm systemctl is-active $u)"
done
owner=$(vm 'for p in /proc/[0-9]*; do [ "$(cat $p/comm 2>/dev/null)" = asterisk ] && stat -c %U $p; done | sort -u')
[ "$owner" = phone ] && ok "Asterisk runs as user phone" || bad "Asterisk runs as: $owner"
v=$(ast "core show version" || true)
grep -q "Asterisk 22" <<<"$v" && ok "$v" || bad "Asterisk did not answer: $v"
vm 'nft list ruleset' | grep -q 'policy drop' && ok "firewall loaded (default drop)" || bad "firewall not loaded"
vm 'ss -ltn' | grep -q '127.0.0.1:5038' && ! vm 'ss -ltn' | grep -q '0.0.0.0:5038' && ok "AMI on 127.0.0.1 only" || bad "AMI listening: $(vm 'ss -ltn | grep 5038')"

echo "== web UI and first-run setup"
curl -fsS "$API/" | grep -q "<title>Ckiiya Phone" && ok "web UI served on :8080" || bad "web UI not served"
api "$API/api/setup" | py 'sys.exit(0 if d["needs_setup"] else 1)' && ok "asks for first-run setup" || bad "setup not offered"
token=$(vm cat /var/lib/ckiiya-phone/setup-token)
[ -n "$token" ] && vm 'journalctl -u ckiiya-phone' | grep -q "$token" && ok "setup token in the log and the token file" || bad "setup token missing"
api -X POST "$API/api/setup" -d "{\"username\":\"admin\",\"password\":\"boot-test-pw-123\",\"token\":\"$token\"}" >/dev/null && ok "admin created with the token" || bad "setup failed"
api -X POST "$API/api/login" -d '{"username":"admin","password":"boot-test-pw-123"}' >/dev/null
api "$API/api/status" | py 'sys.exit(0 if d["asterisk_up"] else 1)' && ok "API reports the call engine up" || bad "status: $(api "$API/api/status")"

echo "== extension and a call"
api -X POST "$API/api/extensions" -d '{"number":"2001","name":"Boot test","secret":"bootTestSecret123","vm_enabled":true,"vm_pin":"1234","ring_seconds":15,"record":"none","max_contacts":1,"enabled":true}' >/dev/null
sleep 2
ast "pjsip show endpoint 2001" | grep -q "Endpoint:  2001" && ok "extension 2001 live in Asterisk" || bad "extension 2001 not in Asterisk"
cp "$HERE/sipp/call.xml" "$W/call.xml"
# SIPp runs on Docker's bridge, as in e2e.sh, and reaches the VM through the
# host's bridge address and QEMU's forwarded SIP port.
gw=$(docker network inspect bridge -f '{{(index .IPAM.Config 0).Gateway}}')
r=$(docker run --rm -v "$W:/scen" --entrypoint sh "$SIPP" -c \
  "mkdir -p pcap && cp *.pcap pcap/ 2>/dev/null; sipp $gw:$SIP_PORT -sf /scen/call.xml -s '*43' -set caller 2001 -au 2001 -ap bootTestSecret123 -p 5064 -m 1 -aa -timeout 40 -nostdin -trace_err -error_file /scen/err.log >/dev/null 2>&1; r=\$?; [ \$r = 0 ] || grep -h -A3 'Aborting\|Timeout' /scen/err.log | sed 's/^/        /' >&2; echo \$r")
[ "$r" = 0 ] && ok "call from 2001 to the echo test answered" || bad "echo test call failed (sipp exit $r)"
sleep 3
n=$(api "$API/api/calls?limit=5" | py 'print(sum(1 for c in d["rows"] if c["status"]=="answered"))')
[ "$n" -ge 1 ] && ok "call in the call history" || bad "call history is empty"

echo "== reboot"
vm 'systemctl reboot' || true
ssh -O exit -o ControlPath="$W/ssh-%C" -p $SSH_PORT root@127.0.0.1 2>/dev/null || true
sleep 10
for _ in $(seq 30); do vm true 2>/dev/null && break; sleep 10; done
api -X POST "$API/api/login" -d '{"username":"admin","password":"boot-test-pw-123"}' >/dev/null 2>&1 || sleep 10
api -X POST "$API/api/login" -d '{"username":"admin","password":"boot-test-pw-123"}' >/dev/null 2>&1 \
  && api "$API/api/extensions" | py 'sys.exit(0 if any(e["number"]=="2001" for e in d) else 1)' \
  && ok "back after reboot, admin and extension kept" || bad "not back after reboot"

echo
echo "$pass passed, $fail failed"
[ "$fail" = 0 ]
