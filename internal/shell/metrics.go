package shell

import (
	"runtime"
	"sort"
	"sync"
	"sync/atomic"
	"time"
)

const latencyRingCap = 256

// Metrics collects low-overhead runtime telemetry for shell execution.
type Metrics struct {
	startedAt time.Time

	commandsTotal    atomic.Int64
	builtinsRun      atomic.Int64
	externalsRun     atomic.Int64
	pipelinesRun     atomic.Int64
	failedCommands   atomic.Int64
	substitutionsRun atomic.Int64
	parseTimeNs      atomic.Int64
	execTimeNs       atomic.Int64

	latMu   sync.Mutex
	latRing []int64
	latIdx  int
}

// MetricsSnapshot is a point-in-time view of shell performance and memory metrics.
type MetricsSnapshot struct {
	SessionUptimeSec float64 `json:"session_uptime_sec"`
	CommandsTotal    int64   `json:"commands_total"`
	BuiltinsRun      int64   `json:"builtins_run"`
	ExternalsRun     int64   `json:"externals_run"`
	PipelinesRun     int64   `json:"pipelines_run"`
	FailedCommands   int64   `json:"failed_commands"`
	SubstitutionsRun int64   `json:"substitutions_run"`
	ParseTotalMs     float64 `json:"parse_total_ms"`
	ExecTotalMs      float64 `json:"exec_total_ms"`
	AvgLatencyMs     float64 `json:"avg_latency_ms"`
	P95LatencyMs     float64 `json:"p95_latency_ms"`
	MaxLatencyMs     float64 `json:"max_latency_ms"`
	HeapAllocBytes   uint64  `json:"heap_alloc_bytes"`
	TotalAllocBytes  uint64  `json:"total_alloc_bytes"`
	NumGoroutine     int     `json:"num_goroutine"`
	NumGC            uint32  `json:"num_gc"`
}

func newMetrics() *Metrics {
	return &Metrics{
		startedAt: time.Now(),
		latRing:   make([]int64, 0, latencyRingCap),
	}
}

func (m *Metrics) recordParse(d time.Duration) {
	m.parseTimeNs.Add(d.Nanoseconds())
}

func (m *Metrics) recordExec(d time.Duration, exitCode int) {
	ns := d.Nanoseconds()
	m.execTimeNs.Add(ns)
	m.commandsTotal.Add(1)
	if exitCode != 0 {
		m.failedCommands.Add(1)
	}
	m.latMu.Lock()
	if len(m.latRing) < latencyRingCap {
		m.latRing = append(m.latRing, ns)
	} else {
		m.latRing[m.latIdx] = ns
		m.latIdx = (m.latIdx + 1) % latencyRingCap
	}
	m.latMu.Unlock()
}

// Reset zeroes all counters and clears recorded latency samples.
func (m *Metrics) Reset() {
	m.commandsTotal.Store(0)
	m.builtinsRun.Store(0)
	m.externalsRun.Store(0)
	m.pipelinesRun.Store(0)
	m.failedCommands.Store(0)
	m.substitutionsRun.Store(0)
	m.parseTimeNs.Store(0)
	m.execTimeNs.Store(0)

	m.latMu.Lock()
	m.latRing = m.latRing[:0]
	m.latIdx = 0
	m.startedAt = time.Now()
	m.latMu.Unlock()
}

// Snapshot returns a consistent metrics summary including Go runtime memory stats.
func (m *Metrics) Snapshot() MetricsSnapshot {
	m.latMu.Lock()
	samples := make([]int64, len(m.latRing))
	copy(samples, m.latRing)
	started := m.startedAt
	m.latMu.Unlock()

	var avgMs, p95Ms, maxMs float64
	if len(samples) > 0 {
		sort.Slice(samples, func(i, j int) bool { return samples[i] < samples[j] })
		var sum int64
		for _, v := range samples {
			sum += v
		}
		avgMs = float64(sum) / float64(len(samples)) / 1e6
		p95Idx := int(float64(len(samples)-1) * 0.95)
		p95Ms = float64(samples[p95Idx]) / 1e6
		maxMs = float64(samples[len(samples)-1]) / 1e6
	}

	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)

	return MetricsSnapshot{
		SessionUptimeSec: time.Since(started).Seconds(),
		CommandsTotal:    m.commandsTotal.Load(),
		BuiltinsRun:      m.builtinsRun.Load(),
		ExternalsRun:     m.externalsRun.Load(),
		PipelinesRun:     m.pipelinesRun.Load(),
		FailedCommands:   m.failedCommands.Load(),
		SubstitutionsRun: m.substitutionsRun.Load(),
		ParseTotalMs:     float64(m.parseTimeNs.Load()) / 1e6,
		ExecTotalMs:      float64(m.execTimeNs.Load()) / 1e6,
		AvgLatencyMs:     avgMs,
		P95LatencyMs:     p95Ms,
		MaxLatencyMs:     maxMs,
		HeapAllocBytes:   mem.HeapAlloc,
		TotalAllocBytes:  mem.TotalAlloc,
		NumGoroutine:     runtime.NumGoroutine(),
		NumGC:            mem.NumGC,
	}
}
