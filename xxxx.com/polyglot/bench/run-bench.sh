#!/usr/bin/env bash
# Đo tải tối đa một app polyglot: hot key GET /ticket/1/detail-v2/1.
# Dùng: polyglot/bench/run-bench.sh <java|go|rust|dotnet>
#
# Env (mặc định):
#   CONNS=200            số connection wrk (và số thread JMeter)
#   THREADS=4            số thread wrk
#   DURATION=60s         thời lượng đo (wrk và JMeter; nhận Ns | Nm | N giây)
#   WARMUP=30s           warm-up bằng wrk trước khi đo (không tính vào kết quả)
#   JMETER_THREADS=$CONNS
#   JMETER_RAMPUP=5      ramp-up JMeter (giây); req/s JMeter = mẫu / toàn bộ khoảng thời gian (gồm ramp-up)
#
# Điều kiện trước: app <lang> đang chạy (Java qua start-java.sh), proc-sampler đang chạy ở :9300
#   (cd polyglot/bench/proc-sampler && go build -o proc-sampler . && ./proc-sampler &)
# Script KHÔNG tự bật sampler: nếu :9300 không trả lời -> exit 1 với hướng dẫn.
#
# Trình tự: kiểm cổng (chỉ cổng của lang LISTEN trong 1122..1125, sai -> exit 2) -> check.sh
#   (sai contract / body có '\n' -> exit 1) -> ulimit -> warm-up wrk -> wrk --latency đo chính
#   (CPU/RSS lấy mẫu mỗi 1s trong lúc này) -> JMeter non-GUI + HTML report -> append summary.md.
# Output thô: polyglot/bench/results/<lang>-<YYYYmmdd-HHMMSS>/
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$SCRIPT_DIR/../.." && pwd)"          # xxxx.com/
SUMMARY="$SCRIPT_DIR/summary.md"
LIB="$SCRIPT_DIR/lib"
SAMPLER="http://127.0.0.1:9300"

usage() { echo "usage: $0 <java|go|rust|dotnet>" >&2; exit 2; }
[[ $# -eq 1 ]] || usage
LANG_NAME="$1"
case "$LANG_NAME" in
  java) PORT=1122 ;;
  go) PORT=1123 ;;
  rust) PORT=1124 ;;
  dotnet) PORT=1125 ;;
  *) usage ;;
esac

CONNS="${CONNS:-200}"
THREADS="${THREADS:-4}"
DURATION="${DURATION:-60s}"
WARMUP="${WARMUP:-30s}"
JMETER_THREADS="${JMETER_THREADS:-$CONNS}"
JMETER_RAMPUP="${JMETER_RAMPUP:-5}"
URL="http://localhost:$PORT/ticket/1/detail-v2/1"

to_seconds() {
  case "$1" in
    *s) echo "${1%s}" ;;
    *m) echo $(( ${1%m} * 60 )) ;;
    *[!0-9]*|"") echo "ERROR: DURATION không hợp lệ: '$1' (dùng Ns, Nm hoặc N)" >&2; exit 1 ;;
    *) echo "$1" ;;
  esac
}
DURATION_S="$(to_seconds "$DURATION")"

for tool in wrk jmeter curl lsof python3; do
  command -v "$tool" >/dev/null || { echo "ERROR: thiếu '$tool'" >&2; exit 1; }
done

# 1. Chỉ đúng cổng của lang được LISTEN trong 1122..1125.
listening=()
for p in 1122 1123 1124 1125; do
  if lsof -nP -iTCP:"$p" -sTCP:LISTEN >/dev/null 2>&1; then listening+=("$p"); fi
done
if [[ "${listening[*]:-}" != "$PORT" ]]; then
  echo "ERROR: cần đúng 1 cổng LISTEN là $PORT ($LANG_NAME); đang LISTEN: ${listening[*]:-<không có>}" >&2
  exit 2
fi

# 2. proc-sampler phải trả lời (mọi mã HTTP đều được; 000 = không kết nối được).
code="$(curl -s -o /dev/null -m 2 -w '%{http_code}' "$SAMPLER/sample?lang=$LANG_NAME" || true)"
if [[ "$code" == "000" ]]; then
  echo "ERROR: proc-sampler không chạy ở $SAMPLER. Bật nó:" >&2
  echo "  (cd $SCRIPT_DIR/proc-sampler && go build -o proc-sampler . && ./proc-sampler &)" >&2
  exit 1
fi

# 3. Contract (gồm kiểm body không có '\n' — Java phải chạy qua start-java.sh).
if ! "$ROOT/polyglot/contract/check.sh" "$PORT"; then
  echo "ERROR: contract check thất bại cho $LANG_NAME (cổng $PORT) — không đo." >&2
  [[ "$LANG_NAME" == "java" ]] && echo "  Java phải chạy qua polyglot/bench/start-java.sh (JSON compact)." >&2
  exit 1
fi

ulimit -n 65536 2>/dev/null || ulimit -n "$(ulimit -Hn)" 2>/dev/null || true

TS="$(date +%Y%m%d-%H%M%S)"
OUT="$SCRIPT_DIR/results/$LANG_NAME-$TS"
mkdir -p "$OUT"
echo "Output: $OUT  (ulimit -n = $(ulimit -n))"

SAMPLER_PID=""
cleanup() { [[ -n "$SAMPLER_PID" ]] && kill "$SAMPLER_PID" 2>/dev/null || true; }
trap cleanup EXIT

# 4. Warm-up (không tính).
echo "▶ warm-up: wrk -t$THREADS -c$CONNS -d$WARMUP $URL"
wrk -t"$THREADS" -c"$CONNS" -d"$WARMUP" "$URL" >"$OUT/wrk-warmup.txt"

# 5. Đo chính bằng wrk; vòng nền lấy mẫu CPU/RSS mỗi 1s, chỉ ghi khi HTTP 200.
: >"$OUT/samples.jsonl"
(
  while true; do
    body="$(curl -s -m 1 -w $'\n%{http_code}' "$SAMPLER/sample?lang=$LANG_NAME" 2>/dev/null || true)"
    if [[ "${body##*$'\n'}" == "200" ]]; then
      json="${body%$'\n'*}"
      printf '%s\n' "${json%$'\n'}" >>"$OUT/samples.jsonl"   # sampler body ends with '\n'
    fi
    sleep 1
  done
) &
SAMPLER_PID=$!

echo "▶ wrk -t$THREADS -c$CONNS -d$DURATION --latency $URL"
wrk -t"$THREADS" -c"$CONNS" -d"$DURATION" --latency -s "$ROOT/jmeter/wrk/report.lua" "$URL" \
  | tee "$OUT/wrk.txt"

kill "$SAMPLER_PID" 2>/dev/null || true
wait "$SAMPLER_PID" 2>/dev/null || true
SAMPLER_PID=""

# 6. JMeter non-GUI, cùng URL.
export HEAP="${HEAP:--Xms1g -Xmx2g}"
echo "▶ JMeter: $JMETER_THREADS threads, ramp-up ${JMETER_RAMPUP}s, ${DURATION_S}s -> $URL"
jmeter -n -t "$ROOT/jmeter/test-plans/ticket-detail.jmx" \
  -Jhost=localhost -Jport="$PORT" -Jendpoint=detail-v2 -JticketId=1 -JdetailId=1 \
  -Jthreads="$JMETER_THREADS" -Jrampup="$JMETER_RAMPUP" -Jduration="$DURATION_S" \
  -l "$OUT/results.jtl" -j "$OUT/jmeter.log" -e -o "$OUT/jmeter-report" >"$OUT/jmeter-stdout.txt"
# File này được commit: thay đường dẫn tuyệt đối của repo bằng <repo> để không lộ thư mục home.
REPO="$(dirname "$ROOT")"
sed -i '' "s|$REPO|<repo>|g" "$OUT/jmeter-stdout.txt"

# 7. Tổng hợp + append summary.md.
NOW="$(python3 -I -c 'import datetime; print(datetime.datetime.now().astimezone().isoformat(timespec="seconds"))')"
# summary_row.py thoát != 0 khi không có mẫu CPU nào (sau khi bỏ mẫu đầu) -> KHÔNG append.
if ! ROW="$(python3 -I "$LIB/summary_row.py" "$NOW" "$LANG_NAME" "$CONNS" \
  "$OUT/wrk.txt" "$OUT/results.jtl" "$OUT/samples.jsonl" "$DURATION_S" \
  2> >(tee "$OUT/warnings.txt" >&2))" || [[ -z "$ROW" ]]; then
  echo "ERROR: không tổng hợp được dòng kết quả (xem $OUT/warnings.txt) — KHÔNG append vào $SUMMARY." >&2
  exit 1
fi
echo "$ROW" >>"$SUMMARY"
echo "$ROW" >"$OUT/row.txt"
echo "✅ Đã append vào $SUMMARY:"
echo "$ROW"
echo "JMeter HTML report: $OUT/jmeter-report/index.html"
