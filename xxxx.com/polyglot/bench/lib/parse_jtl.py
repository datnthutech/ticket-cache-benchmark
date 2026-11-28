"""Parse a JMeter CSV .jtl (default save config, header row present).

rps     = samples / (last(timeStamp+elapsed) - first(timeStamp)) — includes ramp-up.
p95_ms  = nearest-rank 95th percentile of `elapsed`.
err_pct = % of rows with success != true.
"""
import csv
import io
import math
import sys


def parse_jtl(text):
    rows = list(csv.DictReader(io.StringIO(text)))
    if not rows:
        raise ValueError("jtl has no samples")
    elapsed = sorted(int(r["elapsed"]) for r in rows)
    start = min(int(r["timeStamp"]) for r in rows)
    end = max(int(r["timeStamp"]) + int(r["elapsed"]) for r in rows)
    span_s = max(end - start, 1) / 1000.0
    n = len(rows)
    errors = sum(1 for r in rows if r["success"].strip().lower() != "true")
    rank = max(math.ceil(0.95 * n), 1)
    return {
        "rps": n / span_s,
        "p95_ms": float(elapsed[rank - 1]),
        "err_pct": 100.0 * errors / n,
        "samples": n,
    }


if __name__ == "__main__":
    with open(sys.argv[1]) as f:
        print(parse_jtl(f.read()))
