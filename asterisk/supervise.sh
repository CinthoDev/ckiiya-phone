#!/bin/sh
# Runs Asterisk with the configuration ckiiya-phone renders, and starts it
# again if it exits (a restart requested from the UI, or a crash).
set -u
DATA="${PHONE_DATA_DIR:-/var/lib/ckiiya-phone}"
CONF="$DATA/asterisk/asterisk.conf"

echo "waiting for $CONF from ckiiya-phone..."
while [ ! -s "$CONF" ]; do sleep 1; done
mkdir -p "$DATA/run" "$DATA/log" "$DATA/spool" "$DATA/astdb"

PID=""
trap '[ -n "$PID" ] && kill -TERM "$PID"; wait "$PID" 2>/dev/null; exit 0' TERM INT
while :; do
	asterisk -f -C "$CONF" &
	PID=$!
	wait "$PID"
	echo "asterisk exited with code $?; starting again in 2 s"
	PID=""
	sleep 2
done
