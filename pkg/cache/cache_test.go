package cache

import (
	"context"
	"testing"
	"time"

	"github.com/vjranagit/loki-collector/pkg/pipeline"
)

func TestCache_Deduplication(t *testing.T) {
	cache, err := New(Config{
		DedupEnabled:    true,
		DedupWindow:     1 * time.Second,
		DedupMaxEntries: 100,
	})
	if err != nil {
		t.Fatalf("failed to create cache: %v", err)
	}

	entry := pipeline.NewLogEntry(context.Background(), "test log", time.Now(), "test-source")

	// First check should not be duplicate
	if cache.CheckDuplicate(entry) {
		t.Error("first entry should not be duplicate")
	}

	// Second check should be duplicate (within window)
	if !cache.CheckDuplicate(entry) {
		t.Error("second entry should be duplicate")
	}

	// Wait for window to expire
	time.Sleep(1100 * time.Millisecond)

	// Should not be duplicate after window expires
	if cache.CheckDuplicate(entry) {
		t.Error("entry should not be duplicate after window expires")
	}
}

func TestCache_LabelCache(t *testing.T) {
	cache, err := New(Config{
		LabelEnabled: true,
		LabelTTL:     1 * time.Second,
		LabelMaxSize: 1,
	})
	if err != nil {
		t.Fatalf("failed to create cache: %v", err)
	}

	source := "test-source"
	labels := map[string]string{
		"app":  "myapp",
		"env":  "prod",
		"host": "server1",
	}

	// First get should miss
	if _, found := cache.GetLabels(source); found {
		t.Error("expected cache miss")
	}

	// Put labels
	cache.PutLabels(source, labels)

	// Second get should hit
	cachedLabels, found := cache.GetLabels(source)
	if !found {
		t.Error("expected cache hit")
	}

	if len(cachedLabels) != len(labels) {
		t.Errorf("expected %d labels, got %d", len(labels), len(cachedLabels))
	}

	// Wait for TTL to expire
	time.Sleep(1100 * time.Millisecond)

	// Should miss after TTL
	if _, found := cache.GetLabels(source); found {
		t.Error("expected cache miss after TTL")
	}
}

func TestCache_Stats(t *testing.T) {
	cache, err := New(Config{
		DedupEnabled:    true,
		DedupWindow:     1 * time.Minute,
		DedupMaxEntries: 100,
	})
	if err != nil {
		t.Fatalf("failed to create cache: %v", err)
	}

	entry1 := pipeline.NewLogEntry(context.Background(), "log1", time.Now(), "test")
	entry2 := pipeline.NewLogEntry(context.Background(), "log2", time.Now(), "test")

	// Check twice for each entry
	cache.CheckDuplicate(entry1)
	cache.CheckDuplicate(entry1) // hit

	cache.CheckDuplicate(entry2)
	cache.CheckDuplicate(entry2) // hit

	stats := cache.GetStats()

	if stats.DedupHits != 2 {
		t.Errorf("expected 2 hits, got %d", stats.DedupHits)
	}

	if stats.DedupMisses != 2 {
		t.Errorf("expected 2 misses, got %d", stats.DedupMisses)
	}
}

func TestLRUCache_Eviction(t *testing.T) {
	cache := NewLRUCache(3)

	// Add 3 entries
	cache.Put("key1", "value1")
	cache.Put("key2", "value2")
	cache.Put("key3", "value3")

	if cache.Len() != 3 {
		t.Errorf("expected 3 entries, got %d", cache.Len())
	}

	// Add 4th entry, should evict oldest (key1)
	cache.Put("key4", "value4")

	if cache.Len() != 3 {
		t.Errorf("expected 3 entries after eviction, got %d", cache.Len())
	}

	// key1 should be evicted
	if _, found := cache.Get("key1"); found {
		t.Error("key1 should have been evicted")
	}

	// key4 should exist
	if _, found := cache.Get("key4"); !found {
		t.Error("key4 should exist")
	}
}

func TestLRUCache_MoveToFront(t *testing.T) {
	cache := NewLRUCache(3)

	cache.Put("key1", "value1")
	cache.Put("key2", "value2")
	cache.Put("key3", "value3")

	// Access key1 to move it to front
	cache.Get("key1")

	// Add key4, should evict key2 (not key1)
	cache.Put("key4", "value4")

	// key1 should still exist
	if _, found := cache.Get("key1"); !found {
		t.Error("key1 should still exist")
	}

	// key2 should be evicted
	if _, found := cache.Get("key2"); found {
		t.Error("key2 should have been evicted")
	}
}

func TestCacheProcessor_Integration(t *testing.T) {
	proc, err := NewCacheProcessor("test", Config{
		DedupEnabled:    true,
		DedupWindow:     1 * time.Second,
		DedupMaxEntries: 100,
		LabelEnabled:    true,
		LabelTTL:        1 * time.Second,
		LabelMaxSize:    1,
	})
	if err != nil {
		t.Fatalf("failed to create processor: %v", err)
	}

	proc.Start(context.Background())

	entry := pipeline.NewLogEntry(context.Background(), "test log", time.Now(), "test-source")

	// First process should pass
	result, err := proc.Process(context.Background(), entry)
	if err != nil {
		t.Fatalf("process failed: %v", err)
	}
	if result == nil {
		t.Error("first entry should not be dropped")
	}

	// Second process should drop (duplicate)
	result, err = proc.Process(context.Background(), entry)
	if err != nil {
		t.Fatalf("process failed: %v", err)
	}
	if result != nil {
		t.Error("duplicate entry should be dropped")
	}
}

func BenchmarkCache_CheckDuplicate(b *testing.B) {
	cache, _ := New(Config{
		DedupEnabled:    true,
		DedupWindow:     1 * time.Minute,
		DedupMaxEntries: 10000,
	})

	entry := pipeline.NewLogEntry(context.Background(), "test log", time.Now(), "test")

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		cache.CheckDuplicate(entry)
	}
}

func BenchmarkLRUCache_GetPut(b *testing.B) {
	cache := NewLRUCache(1000)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		key := string(rune(i % 100))
		cache.Put(key, i)
		cache.Get(key)
	}
}
