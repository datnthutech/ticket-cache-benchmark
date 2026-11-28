#!/usr/bin/env bash
# Kiểm API contract của app đang chạy ở <port> so với golden JSON (lấy từ Java).
# Dùng: polyglot/contract/check.sh <port>    -> exit 0 "PASS 4/4", exit 1 + diff khi lệch.
set -euo pipefail
if [[ $# -ne 1 ]]; then
  echo "usage: $0 <port>" >&2
  exit 2
fi
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
exec python3 -I "$SCRIPT_DIR/check.py" "$1"
