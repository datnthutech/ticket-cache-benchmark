"""Tests for run-bench.sh helpers. Run: python3 -I polyglot/bench/lib/test_parsers.py"""
import contextlib
import io
import os
import sys
import tempfile
import unittest

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))

from parse_wrk import parse_wrk  # noqa: E402
from parse_jtl import parse_jtl  # noqa: E402
from samples import aggregate_samples  # noqa: E402
from summary_row import format_row, jmeter_bottleneck, low_samples  # noqa: E402
from summary_row import main as summary_main  # noqa: E402

# Real format: wrk --latency + jmeter/wrk/report.lua done() block.
WRK_SAMPLE = """Running 1m test @ http://localhost:1122/ticket/1/detail-v2/1
  4 threads and 200 connections
  Thread Stats   Avg      Stdev     Max   +/- Stdev
    Latency     0.85ms    1.20ms  45.00ms   92.00%
    Req/Sec     7.72k     1.10k    9.80k    70.00%
  Latency Distribution
     50%  300.00us
     75%  620.00us
     90%    1.50ms
     99%    6.04ms
  1843087 requests in 1.00m, 1.10GB read
Requests/sec:  30718.12
Transfer/sec:     18.77MB

------------- Summary -------------
Requests      : 1843087
Duration      : 60.00s
RPS           : 30718.12
P50           : 0.30 ms
P75           : 0.62 ms
P90           : 1.50 ms
P95           : 2.75 ms
P99           : 6.04 ms
P99.9         : 20.10 ms
Max latency   : 45.00 ms
Errors        : connect=0 read=0 write=0 timeout=0 non2xx=12
Error rate    : 0.25%
"""

JTL_SAMPLE = """timeStamp,elapsed,label,responseCode,responseMessage,threadName,dataType,success,failureMessage,bytes,sentBytes,grpThreads,allThreads,URL,Latency,IdleTime,Connect
1000,10,GET detail,200,OK,TG 1-1,text,true,,500,120,4,4,http://localhost:1122/ticket/1/detail-v2/1,9,0,1
1500,20,GET detail,200,OK,TG 1-2,text,true,,500,120,4,4,http://localhost:1122/ticket/1/detail-v2/1,19,0,1
2000,30,GET detail,500,Server Error,TG 1-3,text,false,,100,120,4,4,http://localhost:1122/ticket/1/detail-v2/1,29,0,1
2960,40,GET detail,200,OK,TG 1-4,text,true,,500,120,4,4,http://localhost:1122/ticket/1/detail-v2/1,39,0,1
"""


class ParseWrkTest(unittest.TestCase):
    def test_parses_rps_and_percentiles(self):
        r = parse_wrk(WRK_SAMPLE)
        self.assertAlmostEqual(r["rps"], 30718.12)
        self.assertAlmostEqual(r["p50_ms"], 0.30)
        self.assertAlmostEqual(r["p99_ms"], 6.04)
        self.assertAlmostEqual(r["p95_ms"], 2.75)
        self.assertAlmostEqual(r["err_pct"], 0.25)
        self.assertEqual(r["requests"], 1843087)

    def test_unit_conversion_seconds(self):
        txt = WRK_SAMPLE.replace("99%    6.04ms", "99%    1.20s")
        self.assertAlmostEqual(parse_wrk(txt)["p99_ms"], 1200.0)

    def test_missing_rps_raises(self):
        with self.assertRaises(ValueError):
            parse_wrk("garbage\n")


class ParseJtlTest(unittest.TestCase):
    def test_rps_p95_errors(self):
        r = parse_jtl(JTL_SAMPLE)
        # 4 samples over [1000 .. 2960+40=3000] ms = 2.0 s
        self.assertAlmostEqual(r["rps"], 2.0)
        self.assertAlmostEqual(r["p95_ms"], 40.0)  # nearest-rank
        self.assertAlmostEqual(r["err_pct"], 25.0)
        self.assertEqual(r["samples"], 4)

    def test_empty_raises(self):
        with self.assertRaises(ValueError):
            parse_jtl(JTL_SAMPLE.splitlines()[0] + "\n")

    def test_columns_in_different_order(self):
        # Same 4 samples, columns reordered (success first, elapsed last).
        lines = JTL_SAMPLE.splitlines()
        hdr = lines[0].split(",")
        order = [hdr.index("success"), hdr.index("label"), hdr.index("timeStamp"),
                 hdr.index("responseCode"), hdr.index("elapsed")]
        text = "\n".join(",".join(ln.split(",")[i] for i in order) for ln in lines) + "\n"
        self.assertTrue(text.startswith("success,label,timeStamp,responseCode,elapsed\n"))
        r = parse_jtl(text)
        self.assertAlmostEqual(r["rps"], 2.0)
        self.assertAlmostEqual(r["p95_ms"], 40.0)
        self.assertAlmostEqual(r["err_pct"], 25.0)
        self.assertEqual(r["samples"], 4)

    def test_streams_from_file_object(self):
        r = parse_jtl(io.StringIO(JTL_SAMPLE))
        self.assertEqual(r["samples"], 4)
        self.assertAlmostEqual(r["p95_ms"], 40.0)

    def test_missing_column_raises(self):
        with self.assertRaises(ValueError):
            parse_jtl("timeStamp,label\n1000,x\n")


class SamplesTest(unittest.TestCase):
    def test_aggregate(self):
        lines = ['{"cpu":100.0,"rss":104857600}', '', '{"cpu":300.0,"rss":209715200}']
        r = aggregate_samples(lines)
        self.assertAlmostEqual(r["cpu_avg"], 200.0)
        self.assertAlmostEqual(r["cpu_max"], 300.0)
        self.assertAlmostEqual(r["rss_max_mb"], 200.0)
        self.assertEqual(r["n"], 2)

    def test_skip_first_drops_boundary_sample(self):
        lines = ['{"cpu":900.0,"rss":999999999}', '{"cpu":100.0,"rss":104857600}',
                 '{"cpu":300.0,"rss":209715200}']
        r = aggregate_samples(lines, skip_first=True)
        self.assertAlmostEqual(r["cpu_avg"], 200.0)
        self.assertAlmostEqual(r["cpu_max"], 300.0)
        self.assertAlmostEqual(r["rss_max_mb"], 200.0)
        self.assertEqual(r["n"], 2)
        self.assertEqual(aggregate_samples(lines[:1], skip_first=True)["n"], 0)

    def test_no_samples(self):
        r = aggregate_samples([])
        self.assertIsNone(r["cpu_avg"])
        self.assertEqual(r["n"], 0)


class SummaryRowTest(unittest.TestCase):
    def test_row_has_14_columns(self):
        row = format_row("2026-11-28T14:00:00+07:00", "java", 200,
                         parse_wrk(WRK_SAMPLE), parse_jtl(JTL_SAMPLE),
                         aggregate_samples(['{"cpu":150.5,"rss":104857600}']))
        cells = [c.strip() for c in row.strip().strip("|").split("|")]
        self.assertEqual(cells, ["2026-11-28T14:00:00+07:00", "java", "200",
                                 "30718.12", "0.30", "2.75", "6.04", "0.25",
                                 "2.00", "40.00", "25.00", "150.5", "150.5", "100.0"])

    def test_row_matches_summary_header(self):
        here = os.path.dirname(os.path.abspath(__file__))
        with open(os.path.join(here, "..", "summary.md")) as f:
            lines = f.read().splitlines()
        # The run table is the first contiguous block of "|" lines; later sections may add other tables.
        start = next(i for i, ln in enumerate(lines) if ln.startswith("|"))
        table = []
        for ln in lines[start:]:
            if not ln.startswith("|"):
                break
            table.append(ln)
        hdr = [c.strip() for c in table[0].strip().strip("|").split("|")]
        self.assertEqual(hdr[hdr.index("JMeter p95 ms") + 1], "JMeter err%")
        for ln in table[1:]:  # separator + every appended run row
            self.assertEqual(len(ln.strip().strip("|").split("|")), len(hdr), ln)
        row = format_row("t", "go", 200, parse_wrk(WRK_SAMPLE), parse_jtl(JTL_SAMPLE),
                         aggregate_samples(['{"cpu":1,"rss":1}']))
        self.assertEqual(len(row.strip().strip("|").split("|")), len(hdr))

    def test_low_samples_tag(self):
        row = format_row("t", "go", 200, parse_wrk(WRK_SAMPLE), parse_jtl(JTL_SAMPLE),
                         aggregate_samples(['{"cpu":150.5,"rss":104857600}']), low=True)
        cells = [c.strip() for c in row.strip().strip("|").split("|")]
        self.assertEqual(cells[11], "150.5 ⚠ low-samples")
        self.assertTrue(low_samples(47, 60))
        self.assertFalse(low_samples(48, 60))

    def _run_main(self, sample_lines, duration_s="60"):
        d = tempfile.mkdtemp()
        paths = []
        for name, body in (("wrk.txt", WRK_SAMPLE), ("r.jtl", JTL_SAMPLE),
                           ("s.jsonl", "\n".join(sample_lines) + "\n")):
            p = os.path.join(d, name)
            with open(p, "w") as f:
                f.write(body)
            paths.append(p)
        out, err = io.StringIO(), io.StringIO()
        with contextlib.redirect_stdout(out), contextlib.redirect_stderr(err):
            rc = summary_main(["t", "go", "200", *paths, duration_s])
        return rc, out.getvalue(), err.getvalue()

    def test_main_zero_samples_fails_without_row(self):
        for lines in ([], ['{"cpu":100.0,"rss":1048576}']):  # only the dropped boundary sample
            rc, out, err = self._run_main(lines)
            self.assertNotEqual(rc, 0)
            self.assertEqual(out, "")
            self.assertIn("ERROR", err)

    def test_main_low_samples_warns_and_tags(self):
        rc, out, err = self._run_main(['{"cpu":900,"rss":1}'] + ['{"cpu":100,"rss":1048576}'] * 10)
        self.assertEqual(rc, 0)
        self.assertIn("100.0 ⚠ low-samples", out)
        self.assertIn("only 10 CPU samples", err)
        self.assertIn("JMeter error rate 25.00%", err)

    def test_main_enough_samples_no_tag(self):
        rc, out, err = self._run_main(['{"cpu":900,"rss":1}'] + ['{"cpu":100,"rss":1048576}'] * 10,
                                      duration_s="10")
        self.assertEqual(rc, 0)
        self.assertNotIn("low-samples", out + err)
        cells = [c.strip() for c in out.strip().strip("|").split("|")]
        self.assertEqual(cells[11:], ["100.0", "100.0", "1.0"])  # 900 boundary sample dropped

    def test_row_na_without_samples(self):
        row = format_row("t", "go", 200, parse_wrk(WRK_SAMPLE), parse_jtl(JTL_SAMPLE),
                         aggregate_samples([]))
        self.assertTrue(row.rstrip().endswith("| n/a | n/a | n/a |"))

    def test_bottleneck_threshold(self):
        self.assertTrue(jmeter_bottleneck(121.0, 100.0))
        self.assertFalse(jmeter_bottleneck(120.0, 100.0))
        self.assertTrue(jmeter_bottleneck(1.0, 0.0))


if __name__ == "__main__":
    unittest.main(verbosity=2)
