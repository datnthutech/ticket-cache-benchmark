"""Build one summary.md row from raw run outputs.

Usage: summary_row.py <time> <lang> <conns> <wrk.txt> <results.jtl> <samples.jsonl>
Prints the row on stdout; prints a WARNING on stderr when wrk req/s > JMeter req/s x 1.2.
"""
import os
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))

from parse_jtl import parse_jtl  # noqa: E402
from parse_wrk import parse_wrk  # noqa: E402
from samples import aggregate_samples  # noqa: E402


def _f(v, fmt):
    return "n/a" if v is None else fmt % v


def format_row(time, lang, conns, wrk, jtl, smp):
    cells = [
        time, lang, str(conns),
        _f(wrk["rps"], "%.2f"), _f(wrk.get("p50_ms"), "%.2f"), _f(wrk.get("p95_ms"), "%.2f"),
        _f(wrk.get("p99_ms"), "%.2f"), _f(wrk.get("err_pct"), "%.2f"),
        _f(jtl["rps"], "%.2f"), _f(jtl["p95_ms"], "%.2f"),
        _f(smp["cpu_avg"], "%.1f"), _f(smp["cpu_max"], "%.1f"), _f(smp["rss_max_mb"], "%.1f"),
    ]
    return "| " + " | ".join(cells) + " |"


def jmeter_bottleneck(wrk_rps, jmeter_rps):
    return wrk_rps > jmeter_rps * 1.2


def main(argv):
    time, lang, conns, wrk_path, jtl_path, smp_path = argv
    with open(wrk_path) as f:
        wrk = parse_wrk(f.read())
    with open(jtl_path) as f:
        jtl = parse_jtl(f.read())
    with open(smp_path) as f:
        smp = aggregate_samples(f.readlines())
    print(format_row(time, lang, conns, wrk, jtl, smp))
    if smp["n"] == 0:
        print("WARNING: no CPU/RSS samples collected during the wrk run", file=sys.stderr)
    if jmeter_bottleneck(wrk["rps"], jtl["rps"]):
        print("WARNING: wrk req/s %.2f > JMeter req/s %.2f x 1.2 — JMeter có thể đang là nút cổ chai"
              % (wrk["rps"], jtl["rps"]), file=sys.stderr)


if __name__ == "__main__":
    main(sys.argv[1:])
