"""API contract check: so response của app ở <port> với golden JSON lấy từ Java.

Chạy: python3 -I check.py <port>   (thường gọi qua check.sh)
Exit 0 khi mọi case khớp (in "PASS n/n"), exit 1 + diff khi lệch.

Quy tắc:
  - So HTTP status.
  - Body không được chứa '\n' (JSON compact).
  - So tập key + kiểu JSON đệ quy (int/float/bool/str/null/object/array phân biệt).
  - So giá trị mọi field, trừ: timestamp, onSale (chỉ kiểm kiểu), saleStartTime, saleEndTime.
  - timestamp/saleStartTime/saleEndTime: kiểm regex ISO-8601 local không offset.
  - detail 1-1: saleStartTime/saleEndTime so bằng giá trị với MySQL (docker exec) để bắt lệch timezone.
  - 400: chỉ so status, code, và message bắt đầu bằng "Invalid value for '".
"""
import json
import os
import re
import subprocess
import sys
import urllib.error
import urllib.request

HERE = os.path.dirname(os.path.abspath(__file__))
GOLDEN_DIR = os.path.join(HERE, "golden")

DATETIME_RE = re.compile(r"^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(\.\d+)?$")
DATETIME_FIELDS = {"timestamp", "saleStartTime", "saleEndTime"}
TYPE_ONLY_FIELDS = {"onSale"}

MYSQL_CONTAINER = os.environ.get("MYSQL_CONTAINER", "pre-event-mysql")
MYSQL_QUERY = (
    "SELECT DATE_FORMAT(sale_start_time,'%Y-%m-%dT%H:%i:%s'), "
    "DATE_FORMAT(sale_end_time,'%Y-%m-%dT%H:%i:%s') "
    "FROM vetautet.ticket_item WHERE id={id}"
)

# (golden file, path, expected HTTP status, mode)
CASES = [
    ("detail-1-1.json", "/ticket/1/detail-v2/1", 200, "full+db_times"),
    ("detail-1-3.json", "/ticket/1/detail-v2/3", 200, "full"),
    ("notfound-1-999999.json", "/ticket/1/detail-v2/999999", 404, "full"),
    ("badrequest.json", "/ticket/abc/detail-v2/1", 400, "badrequest"),
]


def type_name(v):
    if v is None:
        return "null"
    if isinstance(v, bool):
        return "bool"
    if isinstance(v, int):
        return "int"
    if isinstance(v, float):
        return "float"
    if isinstance(v, str):
        return "string"
    if isinstance(v, list):
        return "array"
    if isinstance(v, dict):
        return "object"
    return type(v).__name__


def compare(golden, actual, path, errors):
    gt, at = type_name(golden), type_name(actual)
    if gt != at:
        errors.append(f"{path}: type {at} != golden {gt} (actual={actual!r}, golden={golden!r})")
        return
    if gt == "object":
        gk, ak = set(golden), set(actual)
        for k in sorted(gk - ak):
            errors.append(f"{path}.{k}: missing key")
        for k in sorted(ak - gk):
            errors.append(f"{path}.{k}: unexpected key (value={actual[k]!r})")
        for k in sorted(gk & ak):
            sub = f"{path}.{k}"
            if k in DATETIME_FIELDS:
                if type_name(actual[k]) != "string" or not DATETIME_RE.match(actual[k]):
                    errors.append(f"{sub}: {actual[k]!r} does not match {DATETIME_RE.pattern}")
            elif k in TYPE_ONLY_FIELDS:
                if type_name(actual[k]) != type_name(golden[k]):
                    errors.append(f"{sub}: type {type_name(actual[k])} != golden {type_name(golden[k])}")
            else:
                compare(golden[k], actual[k], sub, errors)
    elif gt == "array":
        if len(golden) != len(actual):
            errors.append(f"{path}: array length {len(actual)} != golden {len(golden)}")
        for i, (g, a) in enumerate(zip(golden, actual)):
            compare(g, a, f"{path}[{i}]", errors)
    elif golden != actual:
        errors.append(f"{path}: {actual!r} != golden {golden!r}")


def fetch(port, path):
    url = f"http://127.0.0.1:{port}{path}"
    try:
        with urllib.request.urlopen(url, timeout=10) as r:
            return r.status, r.read().decode("utf-8")
    except urllib.error.HTTPError as e:
        return e.code, e.read().decode("utf-8")


def mysql_sale_times(item_id):
    cmd = [
        "docker", "exec", MYSQL_CONTAINER, "mysql", "-uroot", "-proot1234", "-N",
        "-e", MYSQL_QUERY.format(id=int(item_id)),
    ]
    out = subprocess.run(cmd, capture_output=True, text=True, timeout=20)
    if out.returncode != 0:
        raise RuntimeError(f"docker exec mysql failed: {out.stderr.strip()}")
    parts = out.stdout.strip().split("\t")
    if len(parts) != 2:
        raise RuntimeError(f"unexpected mysql output: {out.stdout!r}")
    return parts[0], parts[1]


def run_case(port, golden_file, path, want_status, mode):
    errors = []
    with open(os.path.join(GOLDEN_DIR, golden_file), encoding="utf-8") as f:
        golden = json.load(f)
    try:
        status, body = fetch(port, path)
    except Exception as e:  # connection refused, timeout...
        return [f"request failed: {e}"], None

    if status != want_status:
        errors.append(f"HTTP status {status} != {want_status}")
    if "\n" in body:
        errors.append("body contains '\\n' (JSON must be compact)")
    try:
        actual = json.loads(body)
    except ValueError as e:
        errors.append(f"body is not JSON: {e}")
        return errors, body

    if mode == "badrequest":
        if type_name(actual) != "object":
            errors.append(f"body is {type_name(actual)}, expected object")
            return errors, body
        if actual.get("code") != golden["code"] or type_name(actual.get("code")) != "int":
            errors.append(f"$.code: {actual.get('code')!r} != golden {golden['code']!r}")
        msg = actual.get("message")
        if not isinstance(msg, str) or not msg.startswith("Invalid value for '"):
            errors.append(f"$.message: {msg!r} does not start with \"Invalid value for '\"")
        return errors, body

    compare(golden, actual, "$", errors)

    if mode == "full+db_times":
        data = actual.get("data") if isinstance(actual, dict) else None
        if isinstance(data, dict):
            try:
                db_start, db_end = mysql_sale_times(golden["data"]["id"])
            except Exception as e:
                errors.append(f"cannot read sale times from MySQL: {e}")
            else:
                if data.get("saleStartTime") != db_start:
                    errors.append(f"$.data.saleStartTime: {data.get('saleStartTime')!r} != MySQL {db_start!r}")
                if data.get("saleEndTime") != db_end:
                    errors.append(f"$.data.saleEndTime: {data.get('saleEndTime')!r} != MySQL {db_end!r}")
    return errors, body


def main():
    if len(sys.argv) != 2 or not sys.argv[1].isdigit():
        print("usage: check.py <port>", file=sys.stderr)
        return 2
    port = int(sys.argv[1])
    passed = 0
    for golden_file, path, want_status, mode in CASES:
        errors, body = run_case(port, golden_file, path, want_status, mode)
        if errors:
            print(f"FAIL {path}  (golden {golden_file})")
            for e in errors:
                print(f"  - {e}")
            if body is not None:
                print(f"  actual body: {body}")
        else:
            passed += 1
            print(f"ok   {path}")
    total = len(CASES)
    if passed == total:
        print(f"PASS {passed}/{total}")
        return 0
    print(f"FAIL {passed}/{total} passed")
    return 1


if __name__ == "__main__":
    sys.exit(main())
