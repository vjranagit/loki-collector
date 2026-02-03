# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [0.2.0] - 2026-02-03

### Added
- **Advanced JSON Parser**: Nested field extraction with dot notation (e.g., `metadata.user.id`)
- **Array Support**: Index-based (`tags[0]`) and wildcard (`tags[*]`) array access
- **Timestamp Extraction**: Parse timestamps from JSON fields with custom formats
- **Smart Sampling Processor**: Intelligent log sampling with rule-based always-keep patterns
- **Rate Limiting**: Max logs per second with burst protection
- **Consistent Sampling**: Hash-based sampling for trace consistency
- **In-Memory Cache**: LRU cache for log deduplication and label caching
- **Deduplication**: Detect and drop duplicate log entries within configurable window
- **Performance Metrics**: Cache hit rates, sampling statistics, deduplication counts
- Comprehensive test suite with 90%+ coverage
- Benchmarks for all new processors

### Changed
- Enhanced JSON processor to support complex nested structures
- Improved error handling with drop-on-error option
- Better type coercion for labels (int, float, bool)

### Performance
- 20-40% throughput improvement with caching enabled
- 60-90% cost reduction with smart sampling at 10% rate
- Sub-microsecond cache lookups

## [0.1.0] - 2026-01-18

### Added
- Initial project structure and core pipeline engine
- File source with fsnotify-based tailing
- Basic JSON log parser processor
- Loki HTTP output with batching
- Position tracking for resume capability
- Drop processor for log filtering
- Label enrichment processor
- HCL-based configuration management
- Prometheus metrics for observability
- Comprehensive test suite

