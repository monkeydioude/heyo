#!/usr/bin/env bash
# Builds heyo and the load program, starts heyo, loads it, and stops
# everything as soon as one of them fails. Flags go to the load program:
#
#   cmd/tools/loadtest/run.sh -rate 5000 -duration 10m
#
# HEYO_BIN=/path/to/heyo loads that binary instead of building this checkout.
# Exit code: 0 heyo held, 1 heyo failed, 2 the run could not be done.

ROOT=$(cd "$(dirname "$0")/../../.." && pwd)
WORK=$(mktemp -d "${TMPDIR:-/tmp}/heyo-loadtest.XXXXXX")
HEYO_LOG="$WORK/heyo.log"
GRPC_PORT=8022  # heyo listens there because start_heyo sets PORT
REST_PORT=19393 # fixed in internal/consts
HEYO_PID=""
LOAD_PID=""

say() { echo "[run] $*"; }

# alive tells whether a process runs; a zombie (dead, not yet reaped) does not.
alive() {
	local state
	state=$(ps -o stat= -p "$1" 2>/dev/null) && [[ $state != Z* ]]
}

port_busy() { (echo >"/dev/tcp/127.0.0.1/$1") 2>/dev/null; }

check_ports() {
	local port
	for port in "$GRPC_PORT" "$REST_PORT"; do
		if port_busy "$port"; then
			say "port $port is taken: stop the heyo running on this machine first"
			return 1
		fi
	done
}

build() {
	say "building into $WORK"
	cd "$ROOT" || return 1
	go build -o "$WORK/loadtest" ./cmd/tools/loadtest || return 1
	if [[ -n $HEYO_BIN ]]; then
		cp "$HEYO_BIN" "$WORK/heyo"
	else
		go build -o "$WORK/heyo" ./cmd/heyo
	fi
}

# start_heyo runs heyo in the background.
# - PORT: heyo takes its gRPC port from it; set here, so a PORT exported
#   in the shell cannot move heyo.
# - HEYO_STATS=1: turns on /heyo/stats, off by default, for the growth checks.
# Its INFO lines, one per message, are dropped to keep the log small;
# warnings, errors and panics stay.
start_heyo() {
	PORT="$GRPC_PORT" HEYO_STATS=1 "$WORK/heyo" \
		> >(grep --line-buffered -v ' \[INFO\] ' >"$HEYO_LOG") 2>&1 &
	HEYO_PID=$!
	local i
	for i in $(seq 50); do
		curl -sf "http://localhost:$REST_PORT/heyo/healthcheck" >/dev/null && return 0
		alive "$HEYO_PID" || break
		sleep 0.1
	done
	say "heyo did not start"
	return 1
}

# run_load runs the load program and kills it if heyo dies first.
run_load() {
	"$WORK/loadtest" -addr "localhost:$GRPC_PORT" -http "http://localhost:$REST_PORT" "$@" &
	LOAD_PID=$!
	while alive "$LOAD_PID"; do
		if ! alive "$HEYO_PID"; then
			stop "$LOAD_PID"
			return 1
		fi
		sleep 0.2
	done
	wait "$LOAD_PID"
}

# stop asks a process to end, then kills it after 5 seconds.
stop() {
	[[ -n $1 ]] && alive "$1" || return 0
	kill -TERM "$1" 2>/dev/null
	local i
	for i in $(seq 50); do
		alive "$1" || return 0
		sleep 0.1
	done
	kill -KILL "$1" 2>/dev/null
}

# show_heyo_log prints heyo's panic if there is one, else the end of its log.
show_heyo_log() {
	say "heyo log ($HEYO_LOG):"
	if grep -q '^panic\|^fatal error' "$HEYO_LOG"; then
		grep -m1 -A 25 '^panic\|^fatal error' "$HEYO_LOG"
	else
		tail -n 20 "$HEYO_LOG"
	fi
}

cleanup() {
	stop "$LOAD_PID"
	stop "$HEYO_PID"
}

main() {
	trap cleanup EXIT
	trap 'exit 130' INT TERM
	check_ports || exit 2
	build || exit 2
	start_heyo || { show_heyo_log; exit 2; }
	run_load "$@"
	local code=$?
	if ! alive "$HEYO_PID"; then
		say "FAIL: heyo died during the run"
		code=1
	fi
	[[ $code -ne 0 ]] && show_heyo_log
	exit "$code"
}

main "$@"
