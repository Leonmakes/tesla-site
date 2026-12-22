#!/bin/sh
# Local Linux drill. Launch with: sudo sh deploy/drill.sh BIN_DIR DEMO_DIR
set -eu
umask 077
fail() { echo "drill: $*" >&2; exit 1; }

if [ "${1:-}" != --isolated ]; then
    [ "$#" -eq 2 ] || fail "expected BIN_DIR and built DEMO_DIR"
    here=$(CDPATH= cd -P "$(dirname "$0")" && pwd)
    bin=$(realpath "$1")
    demo=$(realpath "$2")
    parent=$(realpath "${DRILL_CGROUP_PARENT:-/sys/fs/cgroup}")
    # Clean environment, fresh PID/mount/network namespaces. Only lo is
    # brought up. No production database, proxy, account or network is used.
    exec env -i PATH=/usr/sbin:/usr/bin:/sbin:/bin LC_ALL=C \
        unshare --net --pid --fork --kill-child --mount-proc \
        sh "$here/drill.sh" --isolated "$bin" "$demo" "$here/../fixtures/telemetry" "$parent"
fi
shift
bin=$1 demo=$2 fixtures=$3 parent=$4
[ "$$" -eq 1 ] || fail "expected a fresh PID namespace"
ip link set dev lo up
[ "$(ip -o link show | wc -l)" -eq 1 ] || fail "expected a loopback-only network"
for tool in site ingest db-backup drill-helper; do
    [ -x "$bin/$tool" ] || fail "missing local executable: $tool"
done
[ -f "$demo/index.html" ] && [ -f "$fixtures/03-backfill.json" ] || fail "missing demo or event files"
grep -qw memory "$parent/cgroup.controllers" || fail "memory controller unavailable"

work=$(mktemp -d /tmp/tesla-drill.XXXXXX)
sitecg='' ingestcg='' enabled=0 sitepid='' ingestpid='' probepid='' backuppid=''
cleanup() {
    rc=$?
    trap - EXIT HUP INT TERM
    set +e
    # These handles belong exclusively to this invocation.
    for p in "$probepid" "$backuppid" "$ingestpid" "$sitepid"; do
        [ -z "$p" ] || kill "$p" 2>/dev/null
    done
    wait 2>/dev/null
    for group in "$sitecg" "$ingestcg"; do
        [ -z "$group" ] || rmdir "$group" || rc=1
    done
    if [ "$enabled" = 1 ]; then
        # Another workload could have appeared since we enabled the controller.
        set -- "$parent"/*/
        if [ ! -d "$1" ]; then echo '-memory' > "$parent/cgroup.subtree_control" || rc=1; fi
    fi
    rm -rf -- "$work" || rc=1
    exit "$rc"
}
trap cleanup EXIT
trap 'exit 130' INT TERM HUP

if ! grep -qw memory "$parent/cgroup.subtree_control"; then
    set -- "$parent"/*/
    [ ! -d "$1" ] || fail "use a delegated parent with memory enabled (DRILL_CGROUP_PARENT)"
    echo '+memory' > "$parent/cgroup.subtree_control"
    enabled=1
fi
sitecg=$(mktemp -d "$parent/tesla-site.XXXXXX")
ingestcg=$(mktemp -d "$parent/tesla-ingest.XXXXXX")
for group in "$sitecg" "$ingestcg"; do
    [ -r "$group/memory.peak" ] || fail "kernel lacks cgroup v2 memory.peak"
    echo 0 > "$group/memory.swap.max"
    [ "$(cat "$group/memory.swap.max")" = 0 ] || fail "swap cap was not applied"
done
echo 100663296 > "$sitecg/memory.max"
echo 134217728 > "$ingestcg/memory.max"
[ "$(cat "$sitecg/memory.max")" = 100663296 ] && [ "$(cat "$ingestcg/memory.max")" = 134217728 ] || fail "hard memory cap was not applied"

"$bin/drill-helper" prepare "$work" "$fixtures"
set -a
. "$work/.env"
set +a
export DEMO_DIR="$demo" PRIVATE_DB_PATH="$work/db/records.sqlite"
helper="$bin/drill-helper"
mkdir "$work/snapshots" "$work/restored"

# Move the child into its cgroup before exec; allocations from both startup
# and shutdown are counted. Use the same cgroups across process restarts.
start_limited() {
    group=$1 soft=$2
    shift 2
    GOMEMLIMIT="$soft" sh -ec 'echo "$$" > "$1/cgroup.procs"; shift; exec "$@"' sh "$group" "$@" &
    child=$!
}
start_site() {
    start_limited "$sitecg" 72MiB "$bin/site"
    sitepid=$child
    for delay in $(seq 1 100); do
        kill -0 "$sitepid" 2>/dev/null || fail "site exited during startup"
        if "$helper" probe "$work" >/dev/null 2>&1; then return; fi
        sleep 0.1
    done
    fail "site did not become ready"
}
stop_site() {
    kill -TERM "$sitepid"
    wait "$sitepid" || fail "site did not shut down cleanly"
    sitepid=''
}
start_ingest() {
    start_limited "$ingestcg" 96MiB "$bin/ingest" "$@" > "$work/ingest.log"
    ingestpid=$child
}
wait_ingest() {
    wait "$ingestpid" || fail "ingest failed under its cap"
    ingestpid=''
}
db_bytes() {
    total=0
    for file in "$PRIVATE_DB_PATH" "$PRIVATE_DB_PATH-wal" "$PRIVATE_DB_PATH-shm"; do
        [ ! -f "$file" ] || total=$((total+$(stat -c %s "$file")))
    done
    echo "$total"
}
uptime_s() { cut -d' ' -f1 /proc/uptime; }
oom_count() { awk '$1=="oom" || $1=="oom_kill" {n+=$2} END {print n+0}' "$1/memory.events"; }

start_site
start_ingest "$fixtures/01-day.json" "$fixtures/02-midnight.json" "$fixtures/03-backfill.json"
wait_ingest
"$helper" probe "$work"
before=$(db_bytes)

# Continuous authenticated reads and unauthenticated denials span the burst.
: > "$work/probes"
(
    while [ ! -f "$work/stop-probes" ]; do
        "$helper" probe "$work" || exit 1
        echo ok >> "$work/probes"
    done
) &
probepid=$!
for attempt in $(seq 1 100); do
    [ ! -s "$work/probes" ] || break
    kill -0 "$probepid" 2>/dev/null || fail "HTTP probe failed before replay"
    sleep 0.05
done
[ -s "$work/probes" ] || fail "HTTP probes did not start"
first_rounds=$(wc -l < "$work/probes")
begin=$(uptime_s)
start_ingest "$work"/burst/*.json
# Take an additional online snapshot under load. It may include a prefix of
# committed batches. The authoritative recovery snapshot is taken after drain.
for attempt in $(seq 1 1000); do
    [ ! -s "$work/ingest.log" ] || break
    kill -0 "$ingestpid" 2>/dev/null || fail "burst ended before the first commit"
    sleep 0.01
done
[ -s "$work/ingest.log" ] || fail "burst did not commit a batch"
kill -0 "$ingestpid" 2>/dev/null || fail "burst finished before the concurrent backup"
"$bin/db-backup" backup "$PRIVATE_DB_PATH" "$work/snapshots/during.sqlite" &
backuppid=$!
wait_ingest
finish=$(uptime_s)
during=$(( $(wc -l < "$work/probes") - first_rounds ))
wait "$backuppid" || fail "online backup during replay failed"
backuppid=''
: > "$work/stop-probes"
wait "$probepid" || fail "public or private HTTP request failed"
probepid=''
[ "$during" -gt 0 ] || fail "no HTTP round completed during replay"
rounds=$(wc -l < "$work/probes")
after=$(db_bytes)
"$helper" snapshot "$work" > "$work/before.json"
"$bin/db-backup" backup "$PRIVATE_DB_PATH" "$work/snapshots/complete.sqlite"

stop_site
start_site
"$helper" snapshot "$work" > "$work/restarted.json"
cmp "$work/before.json" "$work/restarted.json" || fail "restart changed business results"
# A new receiver process replays the original input idempotently.
start_ingest "$fixtures/01-day.json" "$fixtures/02-midnight.json" "$fixtures/03-backfill.json"
wait_ingest
"$helper" snapshot "$work" > "$work/replayed.json"
cmp "$work/before.json" "$work/replayed.json" || fail "receiver restart or replay changed results"

stop_site
export PRIVATE_DB_PATH="$work/restored/records.sqlite"
"$bin/db-backup" restore "$work/snapshots/complete.sqlite" "$PRIVATE_DB_PATH"
start_site
"$helper" snapshot "$work" > "$work/restored.json"
cmp "$work/before.json" "$work/restored.json" || fail "restored database changed results"
stop_site

site_peak=$(cat "$sitecg/memory.peak")
ingest_peak=$(cat "$ingestcg/memory.peak")
[ "$site_peak" -gt 0 ] && [ "$site_peak" -le 100663296 ] || fail "site exceeded cap"
[ "$ingest_peak" -gt 0 ] && [ "$ingest_peak" -le 134217728 ] || fail "ingest exceeded cap"
[ "$(oom_count "$sitecg")" = 0 ] && [ "$(oom_count "$ingestcg")" = 0 ] || fail "kernel reported an OOM"
cat "$work/restored.json"
printf 'site_peak_bytes=%s ingest_peak_bytes=%s site_oom=0 ingest_oom=0\n' "$site_peak" "$ingest_peak"
awk -v a="$begin" -v b="$finish" 'BEGIN {printf "burst_events=5000 drain_seconds=%.2f\n", b-a}'
printf 'probe_rounds=%s concurrent_rounds=%s db_bytes_before=%s db_bytes_after=%s growth_bytes=%s\n' \
    "$rounds" "$during" "$before" "$after" "$((after-before))"
echo 'restart=matched receiver_replay=matched restore=matched'
