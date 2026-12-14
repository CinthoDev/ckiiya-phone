#!/usr/bin/env bash
# End-to-end test against a running Ckiiya Phone stack (docker compose up).
#
# Starts two test phones (tests/phone.py) that register and answer, and uses
# SIPp as a third phone that places calls with digest auth. Configures the PBX
# through its API, then checks a direct call, recording, voicemail, do not
# disturb, call forwarding, a ring group, a queue and an IVR menu with DTMF,
# and the call history for each.
#
#   PHONE_IP=<host ip> ADMIN_USER=admin ADMIN_PASSWORD=... tests/e2e.sh
set -euo pipefail

PHONE_IP="${PHONE_IP:?set PHONE_IP to the Ckiiya Phone host address the test phones should use}"
SIP_PORT="${SIP_PORT:-5060}"
API="${API:-http://127.0.0.1:8080}"
ADMIN_USER="${ADMIN_USER:-admin}"
ADMIN_PASSWORD="${ADMIN_PASSWORD:?set ADMIN_PASSWORD}"
SIPP="${SIPP_IMAGE:-ctaloi/sipp}"
PY="${PYTHON_IMAGE:-python:3.12-alpine}"
NET=phone-e2e
A=172.31.98.11   # ext 2101, test phone
B=172.31.98.12   # ext 2102, test phone
C=172.31.98.13   # ext 2103, SIPp caller
HERE="$(cd "$(dirname "$0")" && pwd)"
JAR=$(mktemp); SCEN=$(mktemp -d)
pass=0; fail=0

ok()   { echo "  PASS  $*"; pass=$((pass+1)); }
bad()  { echo "  FAIL  $*"; fail=$((fail+1)); }
api()  { curl -fsS -b "$JAR" -c "$JAR" -H 'Content-Type: application/json' "$@"; }
py()   { python3 -c "import json,sys; d=json.load(sys.stdin); $1"; }
id()   { py 'print(d["item"]["id"])'; }
# call <number> [digit|talk] [seconds]: ext 2103 calls <number>, presses the
# digit 1.5 s after answer (or, with "talk", speaks again after the voicemail
# greeting), and hangs up after the given time in all (default 6 s).
# Prints SIPp's exit code. Each run gets its own Call-ID: SIPp's default
# repeats across containers, as its process id is always the same.
call() {
  local f=call-${2:-x}-${3:-0}.xml hold=$(( ${3:-6} * 1000 - 1500 ))
  local mark=""
  case "${2:-}" in
    "") ;;
    talk) mark='<pause milliseconds=\"13000\"/><nop><action><exec play_pcap_audio=\"pcap/g711a.pcap\"/></action></nop>' ;;
    *) mark="<nop><action><exec play_pcap_audio=\\\"pcap/dtmf_2833_$2.pcap\\\"/></action></nop>" ;;
  esac
  sed -e "s|<!--DTMF-->|$mark|" \
      -e "s|<pause milliseconds=\"4000\"/>|<pause milliseconds=\"$hold\"/>|" "$HERE/sipp/call.xml" > "$SCEN/$f"
  docker run --rm --network $NET --ip $C -v "$SCEN:/scen" --entrypoint sh "$SIPP" -c \
    "mkdir -p pcap && cp *.pcap pcap/ 2>/dev/null; sipp $PHONE_IP:$SIP_PORT -sf /scen/$f -s $1 -set caller 2103 -au 2103 -ap $SECRET_C -i $C -p 5064 -m 1 -aa -timeout 60 -cid_str %u-$RANDOM$RANDOM-%p@%s -nostdin -trace_err -error_file /scen/err.log >/dev/null 2>&1; r=\$?; [ \$r = 0 ] || grep -h -A3 'Aborting\|Timeout' /scen/err.log | sed 's/^/        /' >&2; rm -f /scen/err.log; echo \$r"
}
answered() { docker logs "$1" 2>&1 | grep -c '^ANSWERED' || true; }
# last_call: the newest row of the call history as "status answered_by recorded".
last_call() { api "$API/api/calls?limit=1" | py 'r=d["rows"][0]; print(r["status"], r["answered_by"] or "-", "rec" if r["recording"] else "norec")'; }
wait_cdr() { sleep 3; }
cleanup() { docker rm -f e2e-ph2101 e2e-ph2102 >/dev/null 2>&1 || true; docker network rm $NET >/dev/null 2>&1 || true; rm -rf "$JAR" "$SCEN"; }
trap cleanup EXIT

echo "== setup"
docker network inspect $NET >/dev/null 2>&1 || docker network create --subnet 172.31.98.0/24 $NET >/dev/null
api -X POST "$API/api/login" -d "{\"username\":\"$ADMIN_USER\",\"password\":\"$ADMIN_PASSWORD\"}" >/dev/null
# Remove leftovers from an interrupted run, users of extensions first.
for kind in inbound outbound ivrs queues ringgroups extensions; do
  for o in $(api "$API/api/$kind" | py 'print(" ".join(str(o["id"]) for o in d if o["name"].startswith("E2E")))'); do api -X DELETE "$API/api/$kind/$o" >/dev/null; done
done
ext() { api -X POST "$API/api/extensions" -d "{\"number\":\"$1\",\"name\":\"E2E $1\",\"secret\":\"$2\",\"vm_enabled\":true,\"vm_pin\":\"1234\",\"ring_seconds\":${3:-15},\"record\":\"${4:-none}\",\"max_contacts\":1,\"enabled\":true}" | id; }
SECRET_A=e2eSecretA12345; SECRET_B=e2eSecretB12345; SECRET_C=e2eSecretC12345
EA=$(ext 2101 $SECRET_A 15 all); EB=$(ext 2102 $SECRET_B 15); EC=$(ext 2103 $SECRET_C 15); ED=$(ext 2104 e2eSecretD12345 5)
G=$(api -X POST "$API/api/ringgroups" -d '{"number":"6101","name":"E2E group","strategy":"ringall","members":["2104","2102"],"ring_seconds":15,"fail_dest":"hangup:"}' | id)
Q=$(api -X POST "$API/api/queues" -d '{"number":"7101","name":"E2E queue","strategy":"rrmemory","members":["2102"],"agent_seconds":10,"max_wait":30,"announce_position":false,"wrapup":0,"fail_dest":"hangup:"}' | id)
I=$(api -X POST "$API/api/ivrs" -d '{"number":"5101","name":"E2E menu","prompt":0,"options":{"1":"ext:2101","2":"queue:'"$Q"'"},"timeout":5,"repeats":1,"timeout_dest":"hangup:","invalid_dest":"hangup:","direct_dial":false}' | id)

phone() { docker run -d --name "e2e-ph$1" --network $NET --ip "$2" -v "$HERE:/t:ro" "$PY" python -u /t/phone.py --server "$PHONE_IP:$SIP_PORT" --user "$1" --password "$3" --ip "$2" >/dev/null; }
phone 2101 $A $SECRET_A; phone 2102 $B $SECRET_B
# Wait until both phones are registered and answer qualify pings.
for _ in $(seq 30); do
  n=$(api "$API/api/presence" | py 'print(sum(1 for p in d.values() if p["number"] in ("2101","2102") and p["state"]=="available"))')
  [ "$n" = 2 ] && break; sleep 1
done
[ "$n" = 2 ] && ok "two test phones registered" || { bad "test phones did not register"; docker logs e2e-ph2101; exit 1; }

echo "== direct call 2103 -> 2101, recorded"
r=$(call 2101); wait_cdr
[ "$r" = 0 ] && [ "$(answered e2e-ph2101)" = 1 ] && ok "answered by 2101" || bad "direct call failed (sipp exit $r)"
[ "$(last_call)" = "answered 2101 rec" ] && ok "call history: answered by 2101, recorded" || bad "call history shows: $(last_call)"
rec=$(api "$API/api/calls?limit=1" | py 'print(d["rows"][0]["recording"])')
size=$(curl -fsS -b "$JAR" "$API/api/recordings/audio?path=$rec" | wc -c)
[ "$size" -gt 10000 ] && ok "recording plays ($size bytes)" || bad "recording is $size bytes"

echo "== voicemail: 2104 has no phone"
r=$(call 2104 talk 10); wait_cdr
[ "$r" = 0 ] && ok "call answered by voicemail" || bad "voicemail call failed (sipp exit $r)"
[ "$(last_call | cut -d' ' -f1)" = voicemail ] && ok "call history: voicemail" || bad "call history shows: $(last_call)"
n=$(api "$API/api/voicemail/2104" | py 'print(len(d))')
[ "$n" -ge 1 ] && ok "message left in box 2104" || bad "no voicemail message in 2104"
new=$(api "$API/api/voicemail" | py 'print(next(b["new"] for b in d if b["number"]=="2104"))')
[ "$new" -ge 1 ] && ok "box 2104 shows $new new" || bad "box 2104 shows no new messages"

echo "== do not disturb"
api -X PUT "$API/api/extensions/$EA/dnd" -d '{"on":true}' >/dev/null
before=$(answered e2e-ph2101); r=$(call 2101); wait_cdr
[ "$(answered e2e-ph2101)" = "$before" ] && [ "$(last_call | cut -d' ' -f1)" = voicemail ] && ok "2101 on DND: phone did not ring, caller reached voicemail" || bad "DND call: $(last_call)"
api -X PUT "$API/api/extensions/$EA/dnd" -d '{"on":false}' >/dev/null

echo "== call forwarding 2101 -> 2102"
api -X PUT "$API/api/extensions/$EA/forward" -d '{"to":"2102"}' >/dev/null
before=$(answered e2e-ph2102); r=$(call 2101); wait_cdr
[ "$r" = 0 ] && [ "$(answered e2e-ph2102)" -gt "$before" ] && ok "forwarded call answered by 2102" || bad "forwarded call failed (sipp exit $r)"
api -X PUT "$API/api/extensions/$EA/forward" -d '{"to":""}' >/dev/null

echo "== ring group 6101 (2104 has no phone, 2102 answers)"
before=$(answered e2e-ph2102); r=$(call 6101); wait_cdr
[ "$r" = 0 ] && [ "$(answered e2e-ph2102)" -gt "$before" ] && ok "group call answered by 2102" || bad "group call failed (sipp exit $r)"
[ "$(last_call | cut -d' ' -f1-2)" = "answered 2102" ] && ok "call history: answered by 2102" || bad "call history shows: $(last_call)"

echo "== queue 7101 (agent 2102)"
before=$(answered e2e-ph2102); r=$(call 7101); wait_cdr
[ "$r" = 0 ] && [ "$(answered e2e-ph2102)" -gt "$before" ] && ok "queue call answered by agent 2102" || bad "queue call failed (sipp exit $r)"
done_=$(api "$API/api/queues/status" | py "print(next(q['completed'] for q in d if q['id']==$Q))")
[ "$done_" -ge 1 ] && ok "queue status counts $done_ answered" || bad "queue status shows $done_ answered"

echo "== IVR 5101, caller presses 1"
before=$(answered e2e-ph2101); r=$(call 5101 1); wait_cdr
[ "$r" = 0 ] && [ "$(answered e2e-ph2101)" -gt "$before" ] && ok "key 1 reached 2101" || bad "IVR call failed (sipp exit $r)"

echo "== unknown number"
r=$(call 2999)
[ "$r" != 0 ] && ok "rejected" || bad "call to an unknown number was answered"

echo "== live status"
api "$API/api/status" | py 'sys.exit(0 if d["asterisk_up"] and d["last_apply"]["ok"] else 1)' && ok "engine up, last apply clean" || bad "status: $(api "$API/api/status")"

echo "== clean up"
for o in $I; do api -X DELETE "$API/api/ivrs/$o" >/dev/null; done
api -X DELETE "$API/api/queues/$Q" >/dev/null; api -X DELETE "$API/api/ringgroups/$G" >/dev/null
for e in $EA $EB $EC $ED; do api -X DELETE "$API/api/extensions/$e" >/dev/null; done

echo
echo "$pass passed, $fail failed"
[ "$fail" = 0 ]
