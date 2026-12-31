#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")"

PI_USER="${PI_USER:-tony}"
REMOTE_DIR="${REMOTE_DIR:-/home/${PI_USER}/primordial}"
PORT="${PORT:-8080}"
SERVICE_NAME="primordial.service"
SSH_OPTS=(-o BatchMode=yes -o ConnectTimeout=5 -o StrictHostKeyChecking=accept-new)

# Fleet configuration: "host|arch|config|tps"
# arch: armv7 (Pi 2/3 32-bit) or arm64 (Pi 4/5 64-bit)
FLEET=(
    "pi0.local|armv7|configs/twilight.json|10"
    "pi1.local|armv7|configs/canyon.json|10"
    "pi2.local|armv7|configs/tundra_gradient.json|15"
    "pi3.local|arm64|configs/desert.json|30"
)

usage() {
    cat <<EOF
Usage: $0 [--status | --build-only | --skip-build | <host> ...]

Deploy and run the Primordial observer across the Raspberry Pi fleet.

Options:
  --status      Query live status (tick, TPS, population, experiment) from each Pi
  --build-only  Cross-compile armv7 and arm64 observer binaries without deploying
  --skip-build  Deploy existing binaries in bin/ without recompiling
  -h, --help    Show this help message

Examples:
  $0                 # Build and deploy to all 4 Pis
  $0 pi0 pi3         # Build and deploy only to pi0.local and pi3.local
  $0 --status        # Check running status of all 4 Pis
EOF
}

matches_filter() {
    local host="$1"
    shift
    if [ "$#" -eq 0 ]; then
        return 0
    fi
    local short="${host%.local}"
    for f in "$@"; do
        if [ "$f" = "$host" ] || [ "$f" = "$short" ]; then
            return 0
        fi
    done
    return 1
}

build_binaries() {
    mkdir -p bin
    echo "==> Building observer for linux/armv7 (GOARM=7)..."
    CGO_ENABLED=0 GOOS=linux GOARCH=arm GOARM=7 go build -o bin/observer-linux-armv7 ./cmd/observer
    echo "==> Building observer for linux/arm64..."
    CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o bin/observer-linux-arm64 ./cmd/observer
}

deploy_one() {
    local host="$1" arch="$2" config="$3" tps="$4"
    local bin="bin/observer-linux-${arch}"
    local target="${PI_USER}@${host}"

    if [ ! -f "$config" ]; then
        echo "Error: config not found: $config" >&2
        return 1
    fi

    echo "==> Deploying ${config} to ${host} (${arch}, tps=${tps})..."

    # Ensure directories exist
    ssh "${SSH_OPTS[@]}" "$target" "mkdir -p '${REMOTE_DIR}/bin' '${REMOTE_DIR}/configs' '${REMOTE_DIR}/web' '${REMOTE_DIR}/data/runs'"

    # Sync configs and web assets (without touching data/runs)
    tar -czf - configs web | ssh "${SSH_OPTS[@]}" "$target" "rm -rf '${REMOTE_DIR}/configs' '${REMOTE_DIR}/web' && tar -xzf - -C '${REMOTE_DIR}'"

    # Upload binary to temporary path so running service doesn't block overwrite
    scp -q "${SSH_OPTS[@]}" "$bin" "${target}:${REMOTE_DIR}/bin/observer.new"

    # Install systemd unit and restart service cleanly
    local node_id="${host%.local}"
    ssh "${SSH_OPTS[@]}" "$target" "sudo tee /etc/systemd/system/${SERVICE_NAME} >/dev/null" <<EOF
[Unit]
Description=Primordial Artificial-Life Observer (${config})
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
User=${PI_USER}
WorkingDirectory=${REMOTE_DIR}
ExecStart=${REMOTE_DIR}/bin/observer -addr :${PORT} -node-name ${node_id} -config ${REMOTE_DIR}/${config} -web ${REMOTE_DIR}/web -runs-dir ${REMOTE_DIR}/data/runs -tps ${tps}
Restart=on-failure
RestartSec=5
KillSignal=SIGTERM
TimeoutStopSec=10

[Install]
WantedBy=multi-user.target
EOF

    ssh "${SSH_OPTS[@]}" "$target" "
        sudo systemctl stop '${SERVICE_NAME}' 2>/dev/null || true
        mv '${REMOTE_DIR}/bin/observer.new' '${REMOTE_DIR}/bin/observer'
        chmod +x '${REMOTE_DIR}/bin/observer'
        sudo systemctl daemon-reload
        sudo systemctl enable '${SERVICE_NAME}' >/dev/null 2>&1
        sudo systemctl restart '${SERVICE_NAME}'
    "

    echo "    Started http://${host}:${PORT} (${config})"
}

check_status() {
    printf "%-12s %-8s %-17s %-7s %-10s %-5s %-12s %-11s %s\n" "HOST" "SERVICE" "EXPERIMENT" "TICK" "TPS(a/t)" "POP" "CPU/TEMP" "CLUSTER" "URL"
    printf "%-12s %-8s %-17s %-7s %-10s %-5s %-12s %-11s %s\n" "----" "-------" "----------" "----" "--------" "---" "--------" "-------" "---"
    for entry in "${FLEET[@]}"; do
        IFS='|' read -r host arch config tps <<< "$entry"
        if ! matches_filter "$host" "$@"; then
            continue
        fi
        local svc
        svc="$(ssh "${SSH_OPTS[@]}" "${PI_USER}@${host}" "systemctl is-active '${SERVICE_NAME}' 2>/dev/null || echo inactive" 2>/dev/null || echo unreachable)"
        local snap_info
        snap_info="$(curl -sf --max-time 10 "http://${host}:${PORT}/api/snapshot" | python3 -c '
import json, sys
d = json.load(sys.stdin)
st = d.get("stats", {})
exp = d.get("experiment_id") or d.get("config", {}).get("experiment_id") or "?"
tick = d.get("tick", "?")
atps = d.get("actual_tps", 0)
ttps = d.get("target_tps", 0)
pop = st.get("population", "?")
cpu = d.get("cpu_pct", 0)
tmp = d.get("cpu_temp_c", 0)
ct = f"{cpu:.0f}%/{tmp:.0f}C" if tmp else f"{cpu:.0f}%"
print(f"{exp}|{tick}|{atps:.1f}/{ttps}|{pop}|{ct}")
' 2>/dev/null || echo "-|-|-|-|-")"
        local cl_info
        cl_info="$(curl -sf --max-time 4 "http://${host}:${PORT}/api/cluster" | python3 -c '
import json, sys
d = json.load(sys.stdin)
peers = len(d.get("peers") or [])
sent = d.get("total_sent", 0)
recv = d.get("total_received", 0)
print(f"{peers}p +{recv}/-{sent}")
' 2>/dev/null || echo "-")"
        IFS='|' read -r exp tick tps_pair pop cpu_temp <<< "$snap_info"
        printf "%-12s %-8s %-17s %-7s %-10s %-5s %-12s %-11s http://%s:%s\n" "$host" "$svc" "$exp" "$tick" "$tps_pair" "$pop" "$cpu_temp" "$cl_info" "$host" "$PORT"
    done
}

MODE="deploy"
SKIP_BUILD=0
FILTERS=()
for arg in "$@"; do
    case "$arg" in
        -h|--help)
            usage
            exit 0
            ;;
        --status)
            MODE="status"
            ;;
        --build-only)
            MODE="build"
            ;;
        --skip-build)
            SKIP_BUILD=1
            ;;
        *)
            FILTERS+=("$arg")
            ;;
    esac
done

case "$MODE" in
    status)
        check_status "${FILTERS[@]}"
        ;;
    build)
        build_binaries
        ;;
    deploy)
        if [ "$SKIP_BUILD" -eq 0 ]; then
            build_binaries
        fi
        for entry in "${FLEET[@]}"; do
            IFS='|' read -r host arch config tps <<< "$entry"
            if matches_filter "$host" "${FILTERS[@]}"; then
                deploy_one "$host" "$arch" "$config" "$tps"
            fi
        done
        echo
        sleep 2
        check_status "${FILTERS[@]}"
        ;;
esac
