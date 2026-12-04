"""Build one summary.md row from raw run outputs.

Usage: summary_row.py <time> <lang> <conns> <wrk.txt> <results.jtl> <samples.jsonl> <duration_s>
Prints the row on stdout. Exits 1 (and prints NO row) when there is no CPU sample in the
measured window (the first sample is dropped: it straddles the warm-up/run boundary).
WARNINGs on stderr: wrk req/s > JMeter req/s x 1.2; JMeter err% > 0; fewer CPU samples than
0.8 x duration_s (the row's CPU avg cell is then tagged "⚠ low-samples").
"""
import os
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))

from parse_jtl import parse_jtl  # noqa: E402
from parse_wrk import parse_wrk  # noqa: E402
from samples import aggregate_samples  # noqa: E402

LOW_SAMPLES_TAG = "⚠ low-samples"


def _f(v, fmt):
    return "n/a" if v is None else fmt % v


def low_samples(n, duration_s):
    return n < 0.8 * duration_s


def format_row(time, lang, conns, wrk, jtl, smp, low=False):
    cpu_avg = _f(smp["cpu_avg"], "%.1f")
    if low:
        cpu_avg += " " + LOW_SAMPLES_TAG
    cells = [
        time, lang, str(conns),
        _f(wrk["rps"], "%.2f"), _f(wrk.get("p50_ms"), "%.2f"), _f(wrk.get("p95_ms"), "%.2f"),
        _f(wrk.get("p99_ms"), "%.2f"), _f(wrk.get("err_pct"), "%.2f"),
        _f(jtl["rps"], "%.2f"), _f(jtl["p95_ms"], "%.2f"), _f(jtl["err_pct"], "%.2f"),
        cpu_avg, _f(smp["cpu_max"], "%.1f"), _f(smp["rss_max_mb"], "%.1f"),
    ]
    return "| " + " | ".join(cells) + " |"


def jmeter_bottleneck(wrk_rps, jmeter_rps):
    return wrk_rps > jmeter_rps * 1.2


def main(argv):
    time, lang, conns, wrk_path, jtl_path, smp_path, duration_s = argv
    duration_s = float(duration_s)
    with open(wrk_path) as f:
        wrk = parse_wrk(f.read())
    with open(jtl_path, newline="") as f:
        jtl = parse_jtl(f)
    with open(smp_path) as f:
        smp = aggregate_samples(f, skip_first=True)
    if smp["n"] == 0:
        print("ERROR: no CPU/RSS samples in the measured window (after dropping the first) — "
              "row NOT appended", file=sys.stderr)
        return 1
    low = low_samples(smp["n"], duration_s)
    if low:
        print("WARNING: only %d CPU samples for a %gs run (< 0.8 x duration) — row tagged '%s'"
              % (smp["n"], duration_s, LOW_SAMPLES_TAG), file=sys.stderr)
    if jtl["err_pct"] > 0:
        print("WARNING: JMeter error rate %.2f%% (> 0)" % jtl["err_pct"], file=sys.stderr)
    if jmeter_bottleneck(wrk["rps"], jtl["rps"]):
        print("WARNING: wrk req/s %.2f > JMeter req/s %.2f x 1.2 — JMeter có thể đang là nút cổ chai"
              % (wrk["rps"], jtl["rps"]), file=sys.stderr)
    print(format_row(time, lang, conns, wrk, jtl, smp, low))
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
