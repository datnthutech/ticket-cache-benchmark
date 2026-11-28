"""Parse a JMeter CSV .jtl (default save config, header row present).

rps     = samples / (last(timeStamp+elapsed) - first(timeStamp)) — includes ramp-up.
p95_ms  = nearest-rank 95th percentile of `elapsed`.
err_pct = % of rows with success != true.

Streams rows with csv.reader so a max-load run (millions of rows) stays at ~4 bytes/sample:
only `elapsed` is kept (array('i')); min/max timestamps and the error count are running values.
Columns are located by name from the header, so their order does not matter.
"""
import csv
import io
import math
import sys
from array import array
from collections import Counter


def _nearest_rank(values, pct):
    """Nearest-rank percentile without materialising a sorted list (counts per distinct ms)."""
    rank = max(math.ceil(pct * len(values)), 1)
    seen = 0
    for v, c in sorted(Counter(values).items()):
        seen += c
        if seen >= rank:
            return v
    raise ValueError("empty values")


def parse_jtl(source):
    """`source` is the .jtl text (str) or any iterable of lines (e.g. an open file)."""
    lines = io.StringIO(source) if isinstance(source, str) else source
    reader = csv.reader(lines)
    header = next(reader, None)
    if header is None:
        raise ValueError("jtl has no header")
    try:
        i_ts, i_el, i_ok = (header.index(c) for c in ("timeStamp", "elapsed", "success"))
    except ValueError as e:
        raise ValueError("jtl header missing column: %s" % e) from None
    elapsed = array("i")
    start = end = None
    errors = 0
    for row in reader:
        if not row:
            continue
        ts, el = int(row[i_ts]), int(row[i_el])
        elapsed.append(el)
        if start is None or ts < start:
            start = ts
        if end is None or ts + el > end:
            end = ts + el
        if row[i_ok].strip().lower() != "true":
            errors += 1
    n = len(elapsed)
    if n == 0:
        raise ValueError("jtl has no samples")
    span_s = max(end - start, 1) / 1000.0
    return {
        "rps": n / span_s,
        "p95_ms": float(_nearest_rank(elapsed, 0.95)),
        "err_pct": 100.0 * errors / n,
        "samples": n,
    }


if __name__ == "__main__":
    with open(sys.argv[1], newline="") as f:
        print(parse_jtl(f))
