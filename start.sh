#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")"

CONFIG="${1:-configs/baseline.json}"
ADDR="${2:-:8080}"
BIN="$PWD/bin/observer"
LOG="$PWD/data/observer.log"

mkdir -p bin data

if pkill -f "^$BIN" 2>/dev/null; then
    echo "Stopped existing observer"
    sleep 0.5
fi

go build -o "$BIN" ./cmd/observer
nohup setsid "$BIN" -addr "$ADDR" -config "$CONFIG" </dev/null >"$LOG" 2>&1 &
disown

echo "Observer started (PID $!) on $ADDR with $CONFIG (log: $LOG)"
