package metrics

import (
	"sync"
	"sync/atomic"
	"time"

	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/disk"
	"github.com/shirou/gopsutil/v4/mem"
)

// SystemCollector samples host CPU, memory, and data-volume usage.
type SystemCollector struct {
	metrics  *Metrics
	dataDir  string
	interval time.Duration
	stop     chan struct{}
	done     chan struct{}
	started  atomic.Bool
	start    sync.Once
	stopOnce sync.Once
}

// NewSystemCollector creates a periodic host-resource collector.
func NewSystemCollector(metrics *Metrics, dataDir string, interval time.Duration) *SystemCollector {
	if interval <= 0 {
		interval = 30 * time.Second
	}
	return &SystemCollector{
		metrics: metrics, dataDir: dataDir, interval: interval,
		stop: make(chan struct{}), done: make(chan struct{}),
	}
}

// Start takes an initial sample and then collects on the configured interval.
func (c *SystemCollector) Start() {
	c.start.Do(func() {
		c.started.Store(true)
		c.collect()
		go c.run()
	})
}

// Stop stops the collector and waits for its goroutine to exit.
func (c *SystemCollector) Stop() {
	c.stopOnce.Do(func() {
		if c.started.Load() {
			close(c.stop)
			<-c.done
		}
	})
}

func (c *SystemCollector) run() {
	defer close(c.done)
	ticker := time.NewTicker(c.interval)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			c.collect()
		case <-c.stop:
			return
		}
	}
}

func (c *SystemCollector) collect() {
	if c.metrics == nil {
		return
	}
	if c.metrics.SystemMetricsEnabled() {
		if usage, err := cpu.Percent(0, false); err == nil && len(usage) > 0 {
			c.metrics.systemCPUUsage.Set(usage[0])
		}
		if memory, err := mem.VirtualMemory(); err == nil {
			c.metrics.systemMemoryUsage.Set(memory.UsedPercent)
			c.metrics.systemMemoryUsed.Set(float64(memory.Used))
			c.metrics.systemMemoryTotal.Set(float64(memory.Total))
		}
		if c.dataDir != "" {
			if usage, err := disk.Usage(c.dataDir); err == nil {
				c.metrics.SetDiskMetrics(c.dataDir, usage.UsedPercent, usage.Used, usage.Total)
			}
		}
	}
	c.metrics.updateRuntimeMetrics()
}
