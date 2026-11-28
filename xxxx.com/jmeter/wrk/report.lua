-- In thêm thống kê: các percentile + đếm lỗi theo loại + tỉ lệ non-2xx
done = function(summary, latency, requests)
  local e = summary.errors
  local total_err = e.connect + e.read + e.write + e.timeout + e.status
  io.write("\n------------- Summary -------------\n")
  io.write(string.format("Requests      : %d\n", summary.requests))
  io.write(string.format("Duration      : %.2fs\n", summary.duration / 1e6))
  io.write(string.format("RPS           : %.2f\n", summary.requests / (summary.duration / 1e6)))
  for _, p in ipairs({ 50, 75, 90, 95, 99, 99.9 }) do
    io.write(string.format("P%-5s        : %.2f ms\n", p, latency:percentile(p) / 1000))
  end
  io.write(string.format("Max latency   : %.2f ms\n", latency.max / 1000))
  io.write(string.format("Errors        : connect=%d read=%d write=%d timeout=%d non2xx=%d\n",
    e.connect, e.read, e.write, e.timeout, e.status))
  io.write(string.format("Error rate    : %.2f%%\n", 100 * total_err / math.max(summary.requests, 1)))
end
