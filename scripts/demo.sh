
#!/bin/sh
set -eu

trial=$(mktemp -d)
pid=
cleanup() {
	if [ -n "$pid" ]; then
		kill "$pid" 2>/dev/null || true
		wait "$pid" 2>/dev/null || true
	fi
	rm -rf -- "$trial"
}
trap cleanup EXIT
trap 'exit 1' INT TERM

port=${LANGUAGERELAY_DEMO_PORT:-18090}
base="http://127.0.0.1:$port"
go build -o "$trial/languagerelay" ./cmd/languagerelay
"$trial/languagerelay" -addr "127.0.0.1:$port" -data "$trial/shows" >"$trial/log" 2>&1 &
pid=$!
tries=0
until curl -fsS "$base/healthz" >/dev/null 2>&1; do
	tries=$((tries+1))
	if ! kill -0 "$pid" 2>/dev/null || [ "$tries" -ge 30 ]; then
		cat "$trial/log" >&2
		exit 1
	fi
	sleep 1
done

curl -fsS -H 'Content-Type: application/json' --data-binary @fixtures/forum.json "$base/shows"
curl -fsS "$base/shows/harbor-forum/replay?segment=intro&at_ms=1799" >"$trial/prior.json"
curl -fsS "$base/shows/harbor-forum/replay?segment=intro&at_ms=1800" >"$trial/ready.json"
curl -fsS "$base/shows/harbor-forum/evidence?segment=intro&at_ms=1800" >"$trial/evidence.csv"

grep -q '"status":"broken"' "$trial/prior.json"
grep -q '"selected_id":"intro-relay-de","elapsed_ms":800' "$trial/ready.json"
grep -q ',intro-de,de,1000,covered,800,intro-relay-de,intro-pivot,' "$trial/evidence.csv"

curl -fsS "$base/workbench/shows/harbor-forum/view?segment=remarks" >"$trial/tentative.json"
grep -q '"status":"unconfirmed"' "$trial/tentative.json"
grep -q '"parent_id":"remarks-pivot-fr","elapsed_ms":900' "$trial/tentative.json"
grep -q '"parent_id":"remarks-late-fr","fault":{"code":"heard_before_ready"' "$trial/tentative.json"
curl -fsS -X POST -H 'Content-Type: application/json' \
	--data '{"version":0,"handoff_id":"remarks-relay-es","parent_id":"remarks-pivot-fr"}' \
	"$base/workbench/shows/harbor-forum/confirmations" >"$trial/confirmation.json"
grep -q '"version":1' "$trial/confirmation.json"
curl -fsS "$base/workbench/shows/harbor-forum/view?segment=remarks" >"$trial/delivered.json"
grep -q '"status":"covered"' "$trial/delivered.json"
curl -fsS "$base/shows/harbor-forum/replay?segment=remarks" >"$trial/raw.json"
grep -q '"status":"unconfirmed"' "$trial/raw.json"
grep -q 'remarks-late-fr' "$trial/raw.json"
cat "$trial/prior.json" "$trial/ready.json" "$trial/evidence.csv" "$trial/tentative.json" "$trial/delivered.json"
