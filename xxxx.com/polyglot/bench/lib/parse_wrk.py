"""Parse output of `wrk --latency -s jmeter/wrk/report.lua`.

p50/p75/p90/p99 come from wrk's "Latency Distribution" block; p95 and error rate
only exist in report.lua's Summary block ("P95 : x ms", "Error rate : y%").
"""
import re
import sys

_UNIT_MS = {"us": 0.001, "ms": 1.0, "s": 1000.0, "m": 60000.0}
_DIST = re.compile(r"^\s*(50|75|90|99)%\s+([\d.]+)(us|ms|s|m)\s*$", re.M)
_RPS = re.compile(r"^Requests/sec:\s+([\d.]+)", re.M)
_LUA_P = re.compile(r"^P([\d.]+)\s*:\s*([\d.]+)\s*ms", re.M)
_ERR = re.compile(r"^Error rate\s*:\s*([\d.]+)%", re.M)
_REQS = re.compile(r"^\s*(\d+) requests in ", re.M)


def parse_wrk(text):
    m = _RPS.search(text)
    if not m:
        raise ValueError("wrk output has no 'Requests/sec:' line")
    out = {"rps": float(m.group(1))}
    for pct, val, unit in _DIST.findall(text):
        out["p%s_ms" % pct] = float(val) * _UNIT_MS[unit]
    lua = {p: float(v) for p, v in _LUA_P.findall(text)}
    for pct in ("50", "95", "99"):
        out.setdefault("p%s_ms" % pct, lua.get(pct))
    out["p95_ms"] = lua.get("95")
    e = _ERR.search(text)
    out["err_pct"] = float(e.group(1)) if e else None
    r = _REQS.search(text)
    out["requests"] = int(r.group(1)) if r else None
    return out


if __name__ == "__main__":
    with open(sys.argv[1]) as f:
        print(parse_wrk(f.read()))
