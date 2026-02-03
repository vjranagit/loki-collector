package filter

import (
	"context"
	"testing"
	"time"

	"github.com/vjranagit/loki-collector/pkg/pipeline"
)

func TestSampling_AlwaysKeep(t *testing.T) {
	proc, err := NewSampling(SamplingConfig{
		Name:       "test",
		SampleRate: 0.0, // Drop everything
		AlwaysKeep: []map[string]string{
			{"level": "error"},
			{"level": "fatal"},
		},
	})
	if err != nil {
		t.Fatalf("failed to create processor: %v", err)
	}

	proc.Start(context.Background())

	// Error log should be kept
	errorEntry := pipeline.NewLogEntry(context.Background(), "error log", time.Now(), "test")
	errorEntry.Labels["level"] = "error"
	result, _ := proc.Process(context.Background(), errorEntry)
	if result == nil {
		t.Error("error log should be kept")
	}

	// Info log should be dropped
	infoEntry := pipeline.NewLogEntry(context.Background(), "info log", time.Now(), "test")
	infoEntry.Labels["level"] = "info"
	result, _ = proc.Process(context.Background(), infoEntry)
	if result != nil {
		t.Error("info log should be dropped")
	}
}

func TestSampling_SampleRate(t *testing.T) {
	proc, err := NewSampling(SamplingConfig{
		Name:       "test",
		SampleRate: 0.5, // Keep 50%
	})
	if err != nil {
		t.Fatalf("failed to create processor: %v", err)
	}

	proc.Start(context.Background())

	kept := 0
	total := 1000

	for i := 0; i < total; i++ {
		entry := pipeline.NewLogEntry(context.Background(), "test log", time.Now(), "test")
		result, _ := proc.Process(context.Background(), entry)
		if result != nil {
			kept++
		}
	}

	// Should be roughly 50% (allow 10% variance)
	expectedMin := int(float64(total) * 0.4)
	expectedMax := int(float64(total) * 0.6)

	if kept < expectedMin || kept > expectedMax {
		t.Errorf("expected ~500 entries kept, got %d (%.1f%%)", kept, float64(kept)/float64(total)*100)
	}
}

func TestSampling_RateLimit(t *testing.T) {
	maxRate := int64(100)
	proc, err := NewSampling(SamplingConfig{
		Name:             "test",
		SampleRate:       1.0, // Keep all
		MaxLogsPerSecond: maxRate,
	})
	if err != nil {
		t.Fatalf("failed to create processor: %v", err)
	}

	proc.Start(context.Background())

	kept := 0
	total := 200

	for i := 0; i < total; i++ {
		entry := pipeline.NewLogEntry(context.Background(), "test log", time.Now(), "test")
		result, _ := proc.Process(context.Background(), entry)
		if result != nil {
			kept++
		}
	}

	// Should keep at most maxRate entries
	if kept > int(maxRate) {
		t.Errorf("rate limit exceeded: kept %d, max %d", kept, maxRate)
	}
}

func TestSampling_GroupByConsistency(t *testing.T) {
	proc, err := NewSampling(SamplingConfig{
		Name:       "test",
		SampleRate: 0.5,
		GroupBy:    []string{"trace_id"},
	})
	if err != nil {
		t.Fatalf("failed to create processor: %v", err)
	}

	proc.Start(context.Background())

	// Same trace_id should always be sampled or dropped consistently
	traceID := "trace-123"
	
	var firstResult *pipeline.LogEntry
	for i := 0; i < 10; i++ {
		entry := pipeline.NewLogEntry(context.Background(), "test log", time.Now(), "test")
		entry.Labels["trace_id"] = traceID
		
		result, _ := proc.Process(context.Background(), entry)
		
		if i == 0 {
			firstResult = result
		} else {
			// All subsequent results should match first
			if (result == nil) != (firstResult == nil) {
				t.Error("inconsistent sampling for same trace_id")
			}
		}
	}
}

func TestSampling_UpdateRate(t *testing.T) {
	proc, err := NewSampling(SamplingConfig{
		Name:       "test",
		SampleRate: 0.5,
	})
	if err != nil {
		t.Fatalf("failed to create processor: %v", err)
	}

	// Update rate
	err = proc.UpdateSampleRate(0.8)
	if err != nil {
		t.Errorf("failed to update rate: %v", err)
	}

	if proc.sampleRate != 0.8 {
		t.Errorf("expected rate 0.8, got %.2f", proc.sampleRate)
	}

	// Invalid rate should error
	err = proc.UpdateSampleRate(1.5)
	if err == nil {
		t.Error("expected error for invalid rate")
	}
}

func BenchmarkSampling_Process(b *testing.B) {
	proc, _ := NewSampling(SamplingConfig{
		Name:       "bench",
		SampleRate: 0.5,
		AlwaysKeep: []map[string]string{
			{"level": "error"},
		},
	})

	proc.Start(context.Background())

	entry := pipeline.NewLogEntry(context.Background(), "test log", time.Now(), "test")
	entry.Labels["level"] = "info"

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		proc.Process(context.Background(), entry)
	}
}
