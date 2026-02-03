package filter

import (
	"context"
	"crypto/md5"
	"encoding/binary"
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/vjranagit/loki-collector/pkg/pipeline"
)

// SamplingProcessor intelligently samples log entries to reduce volume.
type SamplingProcessor struct {
	name              string
	sampleRate        float64
	alwaysKeep        []map[string]string
	groupByFields     []string
	maxLogsPerSecond  int64
	adjustToLatency   bool
	
	// State
	counter           atomic.Int64
	lastSecond        atomic.Int64
	currentRate       atomic.Int64
	groupCache        sync.Map
	mu                sync.RWMutex
}

// SamplingConfig holds configuration for sampling processor.
type SamplingConfig struct {
	Name             string
	SampleRate       float64               // Base sampling rate (0.0-1.0)
	AlwaysKeep       []map[string]string   // Rules to always keep logs
	GroupBy          []string              // Fields to group by for consistent sampling
	MaxLogsPerSecond int64                 // Maximum logs per second
	AdjustToLatency  bool                  // Adjust rate based on backend latency
}

// NewSampling creates a new sampling processor.
func NewSampling(cfg SamplingConfig) (*SamplingProcessor, error) {
	if cfg.Name == "" {
		return nil, fmt.Errorf("name is required")
	}

	if cfg.SampleRate < 0 || cfg.SampleRate > 1 {
		return nil, fmt.Errorf("sample_rate must be between 0 and 1")
	}

	return &SamplingProcessor{
		name:             cfg.Name,
		sampleRate:       cfg.SampleRate,
		alwaysKeep:       cfg.AlwaysKeep,
		groupByFields:    cfg.GroupBy,
		maxLogsPerSecond: cfg.MaxLogsPerSecond,
		adjustToLatency:  cfg.AdjustToLatency,
	}, nil
}

// Name returns the processor name.
func (p *SamplingProcessor) Name() string {
	return p.name
}

// Type returns the component type.
func (p *SamplingProcessor) Type() pipeline.ComponentType {
	return pipeline.ComponentTypeProcessor
}

// Start initializes the processor.
func (p *SamplingProcessor) Start(ctx context.Context) error {
	p.lastSecond.Store(time.Now().Unix())
	return nil
}

// Stop shuts down the processor.
func (p *SamplingProcessor) Stop() error {
	return nil
}

// Process samples log entries based on configured rules.
func (p *SamplingProcessor) Process(ctx context.Context, entry *pipeline.LogEntry) (*pipeline.LogEntry, error) {
	// Check if should always keep
	if p.shouldAlwaysKeep(entry) {
		return entry, nil
	}

	// Check rate limiting
	if p.maxLogsPerSecond > 0 && !p.checkRateLimit() {
		return nil, nil // Drop due to rate limit
	}

	// Apply sampling
	if !p.shouldSample(entry) {
		return nil, nil // Drop entry
	}

	return entry, nil
}

// shouldAlwaysKeep checks if entry matches any "always keep" rules.
func (p *SamplingProcessor) shouldAlwaysKeep(entry *pipeline.LogEntry) bool {
	for _, rule := range p.alwaysKeep {
		matches := true
		for key, value := range rule {
			if entry.Labels[key] != value {
				matches = false
				break
			}
		}
		if matches {
			return true
		}
	}
	return false
}

// checkRateLimit enforces max logs per second limit.
func (p *SamplingProcessor) checkRateLimit() bool {
	now := time.Now().Unix()
	lastSec := p.lastSecond.Load()

	if now != lastSec {
		// New second, reset counter
		p.lastSecond.Store(now)
		p.currentRate.Store(0)
	}

	current := p.currentRate.Add(1)
	return current <= p.maxLogsPerSecond
}

// shouldSample determines if entry should be sampled.
func (p *SamplingProcessor) shouldSample(entry *pipeline.LogEntry) bool {
	if p.sampleRate >= 1.0 {
		return true
	}

	if p.sampleRate <= 0.0 {
		return false
	}

	// Hash-based consistent sampling for grouped fields
	if len(p.groupByFields) > 0 {
		hash := p.hashEntry(entry)
		threshold := uint64(float64(^uint64(0)) * p.sampleRate)
		return hash < threshold
	}

	// Random sampling
	p.counter.Add(1)
	count := p.counter.Load()
	
	// Use counter-based sampling for reproducibility
	return (float64(count%100) / 100.0) < p.sampleRate
}

// hashEntry creates a consistent hash for grouped fields.
func (p *SamplingProcessor) hashEntry(entry *pipeline.LogEntry) uint64 {
	hasher := md5.New()
	
	for _, field := range p.groupByFields {
		if value, exists := entry.Labels[field]; exists {
			hasher.Write([]byte(field))
			hasher.Write([]byte(value))
		}
	}
	
	hashBytes := hasher.Sum(nil)
	return binary.LittleEndian.Uint64(hashBytes)
}

// Health returns the health status.
func (p *SamplingProcessor) Health() pipeline.ComponentHealth {
	return pipeline.ComponentHealth{
		Healthy:   true,
		Message:   fmt.Sprintf("sample_rate=%.2f, current_rate=%d/s", p.sampleRate, p.currentRate.Load()),
		LastCheck: time.Now(),
	}
}

// UpdateSampleRate dynamically updates the sampling rate.
func (p *SamplingProcessor) UpdateSampleRate(newRate float64) error {
	if newRate < 0 || newRate > 1 {
		return fmt.Errorf("sample rate must be between 0 and 1")
	}
	
	p.mu.Lock()
	defer p.mu.Unlock()
	
	oldRate := p.sampleRate
	p.sampleRate = newRate
	
	slog.Info("updated sampling rate", "from", oldRate, "to", newRate)
	return nil
}

// GetStats returns current sampling statistics.
func (p *SamplingProcessor) GetStats() map[string]interface{} {
	return map[string]interface{}{
		"sample_rate":   p.sampleRate,
		"current_rate":  p.currentRate.Load(),
		"total_sampled": p.counter.Load(),
	}
}
