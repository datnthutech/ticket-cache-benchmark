#!/usr/bin/env bash
# Wrapper cho wrk: kiểm tra app, nâng ulimit, in latency percentile, lưu kết quả.
# Mặc định tương đương: wrk -t12 -c2000 -d2m http://localhost:1122/ticket/1/detail/1
# Dùng:
#   ./jmeter/scripts/run-wrk.sh
#   THREADS=8 CONNS=500 DURATION=30s ./jmeter/scripts/run-wrk.sh
#   URL=http://localhost:1122/ticket/1 ./jmeter/scripts/run-wrk.sh
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
THREADS="${THREADS:-12}"
CONNS="${CONNS:-2000}"
DURATION="${DURATION:-2m}"
URL="${URL:-http://localhost:1122/ticket/1/detail/1}"

command -v wrk >/dev/null || { echo "❌ Chưa cài wrk: brew install wrk"; exit 1; }

code=$(curl -s -o /dev/null -m 3 -w "%{http_code}" "$URL" || true)
[ "$code" = "200" ] || { echo "❌ $URL trả về '$code' - app đã chạy chưa?"; exit 1; }

# 2000 connections cần > 2000 file descriptors
ulimit -n 65536 2>/dev/null || ulimit -n "$(ulimit -Hn)" 2>/dev/null || true
echo "ulimit -n = $(ulimit -n)"

mkdir -p "$ROOT/results"
OUT="$ROOT/results/wrk-$(date +%Y%m%d-%H%M%S)-c$CONNS.txt"

echo "▶ wrk -t$THREADS -c$CONNS -d$DURATION --latency $URL"
wrk -t"$THREADS" -c"$CONNS" -d"$DURATION" --latency -s "$ROOT/wrk/report.lua" "$URL" | tee "$OUT"
echo "✅ Đã lưu: $OUT"
