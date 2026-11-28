#!/usr/bin/env bash
# Chạy JMeter ở chế độ non-GUI + sinh HTML report.
# Dùng:
#   ./jmeter/scripts/run-jmeter.sh                       # mặc định 200 users, 120s
#   THREADS=2000 RAMPUP=30 DURATION=120 ./jmeter/scripts/run-jmeter.sh
#   TICKET_ID=1 DETAIL_ID=2 ./jmeter/scripts/run-jmeter.sh
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
HOST="${HOST:-localhost}"
PORT="${PORT:-1122}"
TICKET_ID="${TICKET_ID:-1}"
DETAIL_ID="${DETAIL_ID:-1}"
THREADS="${THREADS:-200}"
RAMPUP="${RAMPUP:-10}"
DURATION="${DURATION:-120}"
PLAN="${PLAN:-$ROOT/test-plans/ticket-detail.jmx}"

command -v jmeter >/dev/null || { echo "❌ Chưa cài JMeter: brew install jmeter"; exit 1; }

URL="http://$HOST:$PORT/ticket/$TICKET_ID/detail/$DETAIL_ID"
code=$(curl -s -o /dev/null -m 3 -w "%{http_code}" "$URL" || true)
[ "$code" = "200" ] || { echo "❌ $URL trả về '$code' - app đã chạy chưa? (StartApplication, port $PORT)"; exit 1; }

ulimit -n 65536 2>/dev/null || true
OUT="$ROOT/results/jmeter-$(date +%Y%m%d-%H%M%S)-t$THREADS"
mkdir -p "$OUT"

# Heap đủ lớn cho nhiều thread
export HEAP="${HEAP:--Xms1g -Xmx2g}"

echo "▶ JMeter: $THREADS users, ramp-up ${RAMPUP}s, ${DURATION}s → $URL"
jmeter -n -t "$PLAN" \
  -Jhost="$HOST" -Jport="$PORT" -JticketId="$TICKET_ID" -JdetailId="$DETAIL_ID" \
  -Jthreads="$THREADS" -Jrampup="$RAMPUP" -Jduration="$DURATION" \
  -l "$OUT/results.jtl" -j "$OUT/jmeter.log" \
  -e -o "$OUT/report"

echo "✅ Xong. HTML report: $OUT/report/index.html"
[ "$(uname)" = "Darwin" ] && [ -z "${NO_OPEN:-}" ] && open "$OUT/report/index.html" || true
