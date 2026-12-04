"""Aggregate proc-sampler /sample responses (one JSON object per line).

run-bench.sh only writes lines for HTTP 200 responses (404/503 = no value yet).
skip_first=True drops the first sample of the measured window: its CPU delta covers the
warm-up/run boundary (the previous ps reading was taken before the measured wrk started).
"""
import json


def aggregate_samples(lines, skip_first=False):
    cpus, rss = [], []
    for line in lines:
        line = line.strip()
        if not line:
            continue
        s = json.loads(line)
        cpus.append(float(s["cpu"]))
        rss.append(int(s["rss"]))
    if skip_first:
        cpus, rss = cpus[1:], rss[1:]
    if not cpus:
        return {"cpu_avg": None, "cpu_max": None, "rss_max_mb": None, "n": 0}
    return {
        "cpu_avg": sum(cpus) / len(cpus),
        "cpu_max": max(cpus),
        "rss_max_mb": max(rss) / (1024 * 1024),
        "n": len(cpus),
    }
