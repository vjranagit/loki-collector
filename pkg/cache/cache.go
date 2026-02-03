package cache

import (
	"container/list"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sync"
	"time"

	"github.com/vjranagit/loki-collector/pkg/pipeline"
)

// Cache provides in-memory caching for log entries and labels.
type Cache struct {
	// Deduplication cache
	dedupCache     *LRUCache
	dedupWindow    time.Duration
	dedupEnabled   bool

	// Label cache
	labelCache     *LRUCache
	labelTTL       time.Duration
	labelEnabled   bool

	mu             sync.RWMutex
	stats          CacheStats
}

// CacheStats tracks cache performance metrics.
type CacheStats struct {
	DedupHits      int64
	DedupMisses    int64
	DedupEvictions int64
	LabelHits      int64
	LabelMisses    int64
	LabelEvictions int64
}

// Config holds cache configuration.
type Config struct {
	// Deduplication settings
	DedupEnabled   bool
	DedupWindow    time.Duration
	DedupMaxEntries int

	// Label cache settings
	LabelEnabled   bool
	LabelTTL       time.Duration
	LabelMaxSize   int // in MB
}

// New creates a new cache instance.
func New(cfg Config) (*Cache, error) {
	cache := &Cache{
		dedupWindow:  cfg.DedupWindow,
		dedupEnabled: cfg.DedupEnabled,
		labelTTL:     cfg.LabelTTL,
		labelEnabled: cfg.LabelEnabled,
	}

	if cfg.DedupEnabled {
		cache.dedupCache = NewLRUCache(cfg.DedupMaxEntries)
	}

	if cfg.LabelEnabled {
		// Rough estimate: 1MB = ~1000 label entries
		maxEntries := cfg.LabelMaxSize * 1000
		cache.labelCache = NewLRUCache(maxEntries)
	}

	return cache, nil
}

// CheckDuplicate checks if a log entry is a duplicate.
// Returns true if it's a duplicate (should be dropped).
func (c *Cache) CheckDuplicate(entry *pipeline.LogEntry) bool {
	if !c.dedupEnabled {
		return false
	}

	hash := c.hashEntry(entry)

	c.mu.Lock()
	defer c.mu.Unlock()

	if cached, exists := c.dedupCache.Get(hash); exists {
		// Check if within deduplication window
		if cachedTime, ok := cached.(time.Time); ok {
			if time.Since(cachedTime) < c.dedupWindow {
				c.stats.DedupHits++
				return true // Duplicate!
			}
		}
	}

	// Not a duplicate, add to cache
	c.dedupCache.Put(hash, entry.Timestamp)
	c.stats.DedupMisses++
	return false
}

// GetLabels retrieves cached labels for a source.
func (c *Cache) GetLabels(source string) (map[string]string, bool) {
	if !c.labelEnabled {
		return nil, false
	}

	c.mu.RLock()
	defer c.mu.RUnlock()

	if cached, exists := c.labelCache.Get(source); exists {
		if entry, ok := cached.(*labelCacheEntry); ok {
			if time.Since(entry.timestamp) < c.labelTTL {
				c.stats.LabelHits++
				return entry.labels, true
			}
		}
	}

	c.stats.LabelMisses++
	return nil, false
}

// PutLabels stores labels in cache for a source.
func (c *Cache) PutLabels(source string, labels map[string]string) {
	if !c.labelEnabled {
		return
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	entry := &labelCacheEntry{
		labels:    labels,
		timestamp: time.Now(),
	}

	c.labelCache.Put(source, entry)
}

// GetStats returns cache statistics.
func (c *Cache) GetStats() CacheStats {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.stats
}

// Clear clears all caches.
func (c *Cache) Clear() {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.dedupCache != nil {
		c.dedupCache.Clear()
	}
	if c.labelCache != nil {
		c.labelCache.Clear()
	}

	c.stats = CacheStats{}
}

// hashEntry creates a hash of the log entry for deduplication.
func (c *Cache) hashEntry(entry *pipeline.LogEntry) string {
	hasher := sha256.New()
	hasher.Write([]byte(entry.Line))
	hasher.Write([]byte(entry.Source))
	return hex.EncodeToString(hasher.Sum(nil))
}

type labelCacheEntry struct {
	labels    map[string]string
	timestamp time.Time
}

// LRUCache is a simple LRU cache implementation.
type LRUCache struct {
	capacity int
	cache    map[string]*list.Element
	lruList  *list.List
	mu       sync.RWMutex
}

type cacheEntry struct {
	key   string
	value interface{}
}

// NewLRUCache creates a new LRU cache.
func NewLRUCache(capacity int) *LRUCache {
	return &LRUCache{
		capacity: capacity,
		cache:    make(map[string]*list.Element),
		lruList:  list.New(),
	}
}

// Get retrieves a value from the cache.
func (c *LRUCache) Get(key string) (interface{}, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if elem, exists := c.cache[key]; exists {
		c.lruList.MoveToFront(elem)
		return elem.Value.(*cacheEntry).value, true
	}

	return nil, false
}

// Put adds a value to the cache.
func (c *LRUCache) Put(key string, value interface{}) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if elem, exists := c.cache[key]; exists {
		c.lruList.MoveToFront(elem)
		elem.Value.(*cacheEntry).value = value
		return
	}

	if c.lruList.Len() >= c.capacity {
		// Evict least recently used
		oldest := c.lruList.Back()
		if oldest != nil {
			c.lruList.Remove(oldest)
			delete(c.cache, oldest.Value.(*cacheEntry).key)
		}
	}

	entry := &cacheEntry{key: key, value: value}
	elem := c.lruList.PushFront(entry)
	c.cache[key] = elem
}

// Clear removes all entries from the cache.
func (c *LRUCache) Clear() {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.cache = make(map[string]*list.Element)
	c.lruList.Init()
}

// Len returns the current number of entries in the cache.
func (c *LRUCache) Len() int {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.lruList.Len()
}

// CacheProcessor wraps a cache for use in the pipeline.
type CacheProcessor struct {
	name  string
	cache *Cache
}

// NewCacheProcessor creates a new cache processor.
func NewCacheProcessor(name string, cfg Config) (*CacheProcessor, error) {
	cache, err := New(cfg)
	if err != nil {
		return nil, err
	}

	return &CacheProcessor{
		name:  name,
		cache: cache,
	}, nil
}

// Name returns the processor name.
func (p *CacheProcessor) Name() string {
	return p.name
}

// Type returns the component type.
func (p *CacheProcessor) Type() pipeline.ComponentType {
	return pipeline.ComponentTypeProcessor
}

// Start initializes the processor.
func (p *CacheProcessor) Start(ctx context.Context) error {
	return nil
}

// Stop shuts down the processor.
func (p *CacheProcessor) Stop() error {
	return nil
}

// Process checks cache and drops duplicates.
func (p *CacheProcessor) Process(ctx context.Context, entry *pipeline.LogEntry) (*pipeline.LogEntry, error) {
	if p.cache.CheckDuplicate(entry) {
		return nil, nil // Drop duplicate
	}

	// Try to enrich with cached labels
	if labels, found := p.cache.GetLabels(entry.Source); found {
		for k, v := range labels {
			if _, exists := entry.Labels[k]; !exists {
				entry.Labels[k] = v
			}
		}
	}

	return entry, nil
}

// Health returns the health status.
func (p *CacheProcessor) Health() pipeline.ComponentHealth {
	stats := p.cache.GetStats()
	
	hitRate := 0.0
	totalDedup := stats.DedupHits + stats.DedupMisses
	if totalDedup > 0 {
		hitRate = float64(stats.DedupHits) / float64(totalDedup) * 100
	}

	return pipeline.ComponentHealth{
		Healthy:   true,
		Message:   fmt.Sprintf("dedup_hit_rate=%.1f%%, label_hits=%d", hitRate, stats.LabelHits),
		LastCheck: time.Now(),
	}
}
