#!/usr/bin/env bash
# End-to-end test of Ckiiya Phone behind Ckiiya SBC, both on this host.
#
#   carrier (SIPp) --5060--> Ckiiya SBC --5080 / 5062--> Ckiiya Phone --> test phone 2101
#   SIPp as ext 2103 --> Ckiiya Phone --> Ckiiya SBC --> carrier (SIPp)
#
# Both stacks use host networking, so Ckiiya Phone moves to SIP port 5062 for
# the test (the SBC holds 5060/5080) and its UI must listen elsewhere than the
# SBC's, e.g. PHONE_LISTEN=:8081. The Phone side is set up the way the docs
# describe: a trunk of type "Ckiiya SBC" with just the SBC's address. The SBC
# side is one PBX endpoint with Phone's address, and two routes.
#
#   HOST_IP=<host ip> SBC_PASSWORD=... PHONE_PASSWORD=... tests/e2e-sbc.sh
set -euo pipefail

HOST_IP="${HOST_IP:?set HOST_IP to the address of this host}"
SBC_API="${SBC_API:-http://127.0.0.1:8080}"
PHONE_API="${PHONE_API:-http://127.0.0.1:8081}"
SBC_USER="${SBC_USER:-admin}"; SBC_PASSWORD="${SBC_PASSWORD:?set SBC_PASSWORD}"
PHONE_USER="${PHONE_USER:-admin}"; PHONE_PASSWORD="${PHONE_PASSWORD:?set PHONE_PASSWORD}"
PHONE_PORT=5062
SIPP="${SIPP_IMAGE:-ctaloi/sipp}"
PY="${PYTHON_IMAGE:-python:3.12-alpine}"
NET=phone-sbc-e2e
CARRIER=172.31.97.20
A=172.31.97.11   # ext 2101, test phone
C=172.31.97.13   # ext 2103, SIPp caller
DID=256414000100
HERE="$(cd "$(dirname "$0")" && pwd)"
SJAR=$(mktemp); PJAR=$(mktemp); SCEN=$(mktemp -d)
pass=0; fail=0

ok()   { echo "  PASS  $*"; pass=$((pass+1)); }
bad()  { echo "  FAIL  $*"; fail=$((fail+1)); }
sbc()  { curl -fsS -b "$SJAR" -c "$SJAR" -H 'Content-Type: application/json' "$@"; }
pbx()  { curl -fsS -b "$PJAR" -c "$PJAR" -H 'Content-Type: application/json' "$@"; }
py()   { python3 -c "import json,sys; d=json.load(sys.stdin); $1"; }
sipp() { local ip=$1; shift; docker run --rm --network $NET --ip "$ip" -v "$SCEN:/scen" --entrypoint sh "$SIPP" -c \
  "mkdir -p pcap && cp *.pcap pcap/ 2>/dev/null; sipp $* -aa -cid_str %u-$RANDOM$RANDOM-%p@%s -nostdin -trace_err -error_file /scen/err.log >/dev/null 2>&1; r=\$?; [ \$r = 0 ] || grep -h -A3 'Aborting\|Timeout' /scen/err.log | sed 's/^/        /' >&2; rm -f /scen/err.log; echo \$r"; }
answered() { docker logs "$1" 2>&1 | grep -c '^ANSWERED' || true; }
last_call() { pbx "$PHONE_API/api/calls?limit=1" | py 'r=d["rows"][0]; print(r["direction"], r["status"], r["answered_by"] or "-")'; }
OLD_PORT=""
cleanup() {
  docker rm -f e2e-sbc-ph2101 e2e-sbc-carrier >/dev/null 2>&1 || true
  docker network rm $NET >/dev/null 2>&1 || true
  if [ -n "$OLD_PORT" ] && [ "$OLD_PORT" != "$PHONE_PORT" ]; then
    pbx "$PHONE_API/api/settings" | py 's=d["settings"]; s["sip_port"]='"$OLD_PORT"'; print(json.dumps(s))' | pbx -X PUT "$PHONE_API/api/settings" -d @- >/dev/null || true
  fi
  rm -rf "$SJAR" "$PJAR" "$SCEN"
}
trap cleanup EXIT

echo "== setup"
docker network inspect $NET >/dev/null 2>&1 || docker network create --subnet 172.31.97.0/24 $NET >/dev/null
sbc -X POST "$SBC_API/api/login" -d "{\"username\":\"$SBC_USER\",\"password\":\"$SBC_PASSWORD\"}" >/dev/null
pbx -X POST "$PHONE_API/api/login" -d "{\"username\":\"$PHONE_USER\",\"password\":\"$PHONE_PASSWORD\"}" >/dev/null

# Leftovers from an interrupted run.
for r in $(sbc "$SBC_API/api/routes" | py 'print(" ".join(str(r["id"]) for r in d if r["name"].startswith("E2E")))'); do sbc -X DELETE "$SBC_API/api/routes/$r" >/dev/null; done
for e in $(sbc "$SBC_API/api/endpoints" | py 'print(" ".join(str(e["id"]) for e in d if e["name"].startswith("E2E")))'); do sbc -X DELETE "$SBC_API/api/endpoints/$e" >/dev/null; done
for kind in inbound outbound trunks extensions; do
  for o in $(pbx "$PHONE_API/api/$kind" | py 'print(" ".join(str(o["id"]) for o in d if o["name"].startswith("E2E")))'); do pbx -X DELETE "$PHONE_API/api/$kind/$o" >/dev/null; done
done

# Ckiiya Phone on port 5062, since the SBC holds 5060 and 5080 on this host.
OLD_PORT=$(pbx "$PHONE_API/api/settings" | py 'print(d["settings"]["sip_port"])')
if [ "$OLD_PORT" != "$PHONE_PORT" ]; then
  pbx "$PHONE_API/api/settings" | py 's=d["settings"]; s["sip_port"]='"$PHONE_PORT"'; print(json.dumps(s))' | pbx -X PUT "$PHONE_API/api/settings" -d @- >/dev/null
  for _ in $(seq 30); do pbx "$PHONE_API/api/status" | py 'sys.exit(0 if d["asterisk_up"] and d["sip_port"]=='"$PHONE_PORT"' else 1)' 2>/dev/null && break; sleep 1; done
  sleep 2
fi

# SBC side: the carrier, Phone as a PBX endpoint, and a route each way.
CID=$(sbc -X POST "$SBC_API/api/endpoints" -d "{\"name\":\"E2E carrier\",\"kind\":\"carrier\",\"host\":\"$CARRIER\",\"port\":5070,\"probe\":false,\"enabled\":true}" | py 'print(d["endpoint"]["id"])')
PID=$(sbc -X POST "$SBC_API/api/endpoints" -d "{\"name\":\"E2E Ckiiya Phone\",\"kind\":\"pbx\",\"host\":\"$HOST_IP\",\"port\":$PHONE_PORT,\"enabled\":true}" | py 'print(d["endpoint"]["id"])')
sbc -X POST "$SBC_API/api/routes" -d "{\"name\":\"E2E out\",\"sources\":[$PID],\"destinations\":[{\"endpoint\":$CID}],\"enabled\":true}" >/dev/null
sbc -X POST "$SBC_API/api/routes" -d "{\"name\":\"E2E in\",\"prefix\":\"256414\",\"sources\":[$CID],\"destinations\":[{\"endpoint\":$PID}],\"enabled\":true}" >/dev/null

# Phone side: a "Ckiiya SBC" trunk with only the SBC's address, a DID and a dial plan.
T=$(pbx -X POST "$PHONE_API/api/trunks" -d "{\"name\":\"E2E SBC\",\"kind\":\"sbc\",\"host\":\"$HOST_IP\",\"outbound_cid\":\"$DID\",\"enabled\":true}" | py 'print(d["item"]["id"])')
ext() { pbx -X POST "$PHONE_API/api/extensions" -d "{\"number\":\"$1\",\"name\":\"E2E $1\",\"secret\":\"$2\",\"vm_enabled\":false,\"ring_seconds\":15,\"record\":\"none\",\"max_contacts\":1,\"enabled\":true}" >/dev/null; }
ext 2101 e2eSecretA12345; ext 2103 e2eSecretC12345
pbx -X POST "$PHONE_API/api/inbound" -d "{\"name\":\"E2E main number\",\"did\":\"$DID\",\"trunk\":$T,\"dest\":\"ext:2101\"}" >/dev/null
pbx -X POST "$PHONE_API/api/outbound" -d "{\"name\":\"E2E Uganda\",\"priority\":1,\"patterns\":[\"0XXXXXXXXX\"],\"strip\":1,\"prepend\":\"256\",\"trunks\":[$T],\"enabled\":true}" >/dev/null

docker run -d --name e2e-sbc-ph2101 --network $NET --ip $A -v "$HERE:/t:ro" "$PY" python -u /t/phone.py --server "$HOST_IP:$PHONE_PORT" --user 2101 --password e2eSecretA12345 --ip $A >/dev/null
for _ in $(seq 30); do
  s=$(pbx "$PHONE_API/api/presence" | py 'print(d.get("2101",{}).get("state",""))'); [ "$s" = available ] && break; sleep 1
done
[ "$s" = available ] && ok "test phone 2101 registered on port $PHONE_PORT" || { bad "test phone did not register"; exit 1; }

echo "== inbound: carrier -> SBC -> Ckiiya Phone -> 2101"
r=$(sipp $CARRIER -sn uac "$HOST_IP:5060" -i $CARRIER -p 5070 -s $DID -m 1 -d 3000 -timeout 30); sleep 3
[ "$r" = 0 ] && [ "$(answered e2e-sbc-ph2101)" = 1 ] && ok "carrier call to $DID answered by 2101" || bad "inbound call failed (sipp exit $r)"
[ "$(last_call)" = "inbound answered 2101" ] && ok "Phone call history: inbound, answered by 2101" || bad "Phone call history shows: $(last_call)"

echo "== outbound: 2103 dials 0772123456 -> Ckiiya Phone -> SBC -> carrier"
docker run -d --name e2e-sbc-carrier --network $NET --ip $CARRIER --entrypoint sipp "$SIPP" -sn uas -i $CARRIER -p 5070 -nostdin -trace_msg -message_file /tmp/msgs.log >/dev/null
sleep 1
cp "$HERE/sipp/call.xml" "$SCEN/call.xml"
r=$(sipp $C "$HOST_IP:$PHONE_PORT" -sf /scen/call.xml -s 0772123456 -set caller 2103 -au 2103 -ap e2eSecretC12345 -i $C -p 5064 -m 1 -timeout 40); sleep 3
[ "$r" = 0 ] && ok "call answered by the carrier" || bad "outbound call failed (sipp exit $r)"
msgs=$(docker exec e2e-sbc-carrier cat /tmp/msgs.log 2>/dev/null || true)
grep -q "^INVITE sip:256772123456@" <<<"$msgs" && ok "carrier got 256772123456 (0 dropped, 256 added)" || bad "carrier did not get 256772123456"
grep -i "^From:" <<<"$msgs" | grep -q "$DID" && ok "carrier saw caller ID $DID" || bad "caller ID $DID not sent: $(grep -i '^From:' <<<"$msgs" | head -1)"
grep -q "$C\|172.31.97.11" <<<"$msgs" && bad "a phone's address leaked to the carrier" || ok "carrier never saw a phone's address"
[ "$(last_call)" = "outbound answered -" ] || [ "$(last_call | cut -d' ' -f1-2)" = "outbound answered" ] && ok "Phone call history: outbound, answered" || bad "Phone call history shows: $(last_call)"

echo "== SBC call records"
n=$(sbc "$SBC_API/api/cdrs?limit=10" | py 'print(sum(1 for c in d["rows"] if c["status"]=="answered"))')
[ "$n" -ge 2 ] && ok "SBC recorded $n answered calls" || bad "SBC recorded $n answered calls"

echo "== trunk health"
st=$(pbx "$PHONE_API/api/dashboard" | py "print(next(t['state'] for t in d['trunks'] if t['id']==$T))")
[ "$st" = up ] && ok "Phone sees the SBC trunk up" || echo "  NOTE  SBC trunk state is '$st' (qualify runs every 60 s)"

echo "== clean up"
for kind in inbound outbound trunks extensions; do
  for o in $(pbx "$PHONE_API/api/$kind" | py 'print(" ".join(str(o["id"]) for o in d if o["name"].startswith("E2E")))'); do pbx -X DELETE "$PHONE_API/api/$kind/$o" >/dev/null; done
done
for r in $(sbc "$SBC_API/api/routes" | py 'print(" ".join(str(r["id"]) for r in d if r["name"].startswith("E2E")))'); do sbc -X DELETE "$SBC_API/api/routes/$r" >/dev/null; done
for e in $CID $PID; do sbc -X DELETE "$SBC_API/api/endpoints/$e" >/dev/null; done

echo
echo "$pass passed, $fail failed"
[ "$fail" = 0 ]
