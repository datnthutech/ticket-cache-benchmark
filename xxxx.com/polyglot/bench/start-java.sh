#!/usr/bin/env bash
# Build xxxx-start bằng JDK 21 và chạy Java app (cổng 1122) với cờ benchmark.
# Không sửa file nguồn Java: mọi khác biệt đi qua tham số dòng lệnh.
#   - JSON compact (indent-output=false) để công bằng với Go/Rust/.NET
#   - bucket histogram latency 100us..1s khớp các app khác
# In PID ra stdout, log ở polyglot/bench/results/java.log, PID ở results/java.pid.
# Dừng: kill "$(cat polyglot/bench/results/java.pid)"
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$SCRIPT_DIR/../.." && pwd)"          # xxxx.com/
RESULTS="$SCRIPT_DIR/results"
LOG="$RESULTS/java.log"
PIDFILE="$RESULTS/java.pid"
CPFILE="$RESULTS/java.classpath"
PORT=1122

JAVA_HOME="$(/usr/libexec/java_home -v 21 2>/dev/null || true)"
if [[ -z "$JAVA_HOME" ]]; then
  echo "ERROR: không tìm thấy JDK 21 (/usr/libexec/java_home -v 21 rỗng)" >&2
  exit 1
fi
export JAVA_HOME
export PATH="$JAVA_HOME/bin:$PATH"

if lsof -nP -iTCP:"$PORT" -sTCP:LISTEN >/dev/null 2>&1; then
  echo "ERROR: cổng $PORT đang có process LISTEN — dừng nó trước" >&2
  exit 1
fi

mkdir -p "$RESULTS"
cd "$ROOT"

# xxxx-start không khai báo spring-boot-maven-plugin (không có fat jar) -> build jar các
# module, xuất runtime classpath của xxxx-start trong cùng reactor, chạy bằng java -cp.
echo "Building xxxx-start (JDK 21: $JAVA_HOME)..." >&2
mvn -q -pl xxxx-start -am -DskipTests \
  package dependency:build-classpath \
  -Dmdep.outputFile="$CPFILE" -Dmdep.includeScope=runtime

JAR="$(ls "$ROOT"/xxxx-start/target/xxxx-start-*.jar | head -1)"
CP="$JAR:$(cat "$CPFILE")"

nohup java -cp "$CP" com.xxxx.StartApplication \
  --spring.jackson.serialization.indent-output=false \
  --management.metrics.distribution.minimum-expected-value.http.server.requests=100us \
  --management.metrics.distribution.maximum-expected-value.http.server.requests=1s \
  >"$LOG" 2>&1 &
PID=$!
echo "$PID" >"$PIDFILE"
echo "$PID"
