package parse

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/vjranagit/loki-collector/pkg/pipeline"
)

// JSONAdvancedProcessor parses JSON with nested field access and array support.
type JSONAdvancedProcessor struct {
	name            string
	extractRules    map[string]string // label -> JSONPath
	timestampField  string
	timestampFormat string
	dropOnError     bool
}

// JSONAdvancedConfig holds configuration for the advanced JSON processor.
type JSONAdvancedConfig struct {
	Name            string
	ExtractRules    map[string]string // e.g., {"user_id": "metadata.user.id"}
	TimestampField  string            // e.g., "event.timestamp"
	TimestampFormat string            // Go time format
	DropOnError     bool              // Drop entries that fail to parse
}

// NewJSONAdvanced creates a new advanced JSON processor.
func NewJSONAdvanced(cfg JSONAdvancedConfig) (*JSONAdvancedProcessor, error) {
	if cfg.Name == "" {
		return nil, fmt.Errorf("name is required")
	}

	// Default timestamp format
	if cfg.TimestampFormat == "" {
		cfg.TimestampFormat = time.RFC3339
	}

	return &JSONAdvancedProcessor{
		name:            cfg.Name,
		extractRules:    cfg.ExtractRules,
		timestampField:  cfg.TimestampField,
		timestampFormat: cfg.TimestampFormat,
		dropOnError:     cfg.DropOnError,
	}, nil
}

// Name returns the processor name.
func (p *JSONAdvancedProcessor) Name() string {
	return p.name
}

// Type returns the component type.
func (p *JSONAdvancedProcessor) Type() pipeline.ComponentType {
	return pipeline.ComponentTypeProcessor
}

// Start initializes the processor.
func (p *JSONAdvancedProcessor) Start(ctx context.Context) error {
	return nil
}

// Stop shuts down the processor.
func (p *JSONAdvancedProcessor) Stop() error {
	return nil
}

// Process parses a JSON log entry with advanced field extraction.
func (p *JSONAdvancedProcessor) Process(ctx context.Context, entry *pipeline.LogEntry) (*pipeline.LogEntry, error) {
	var data interface{}

	if err := json.Unmarshal([]byte(entry.Line), &data); err != nil {
		slog.Debug("failed to parse JSON", "error", err, "line", entry.Line)
		if p.dropOnError {
			return nil, nil // Drop this entry
		}
		return entry, nil // Return original
	}

	// Extract fields using JSONPath-lite
	for labelKey, path := range p.extractRules {
		value := p.extractField(data, path)
		if value != nil {
			// Try to convert to string for label
			if strVal := p.toString(value); strVal != "" {
				entry.Labels[labelKey] = strVal
			} else {
				entry.Metadata[labelKey] = value
			}
		}
	}

	// Extract timestamp if configured
	if p.timestampField != "" {
		if tsValue := p.extractField(data, p.timestampField); tsValue != nil {
			if ts, err := p.parseTimestamp(tsValue); err == nil {
				entry.Timestamp = ts
			} else {
				slog.Debug("failed to parse timestamp", "error", err, "value", tsValue)
			}
		}
	}

	return entry, nil
}

// extractField extracts a field from JSON using a path like "metadata.user.id" or "tags[0]".
func (p *JSONAdvancedProcessor) extractField(data interface{}, path string) interface{} {
	parts := p.parsePath(path)
	current := data

	for _, part := range parts {
		if part.isArray {
			// Handle array access
			arr, ok := current.([]interface{})
			if !ok {
				return nil
			}

			if part.arrayIndex == -1 {
				// Wildcard: collect all elements
				return arr
			} else {
				// Specific index
				if part.arrayIndex >= len(arr) {
					return nil
				}
				current = arr[part.arrayIndex]
			}
		} else {
			// Handle object field access
			obj, ok := current.(map[string]interface{})
			if !ok {
				return nil
			}

			val, exists := obj[part.field]
			if !exists {
				return nil
			}
			current = val
		}
	}

	return current
}

type pathPart struct {
	field      string
	isArray    bool
	arrayIndex int // -1 for wildcard [*]
}

// parsePath parses a JSONPath-lite string into parts.
// Examples:
//   - "user.name" -> [{field: "user"}, {field: "name"}]
//   - "tags[0]" -> [{field: "tags"}, {isArray: true, arrayIndex: 0}]
//   - "errors[*]" -> [{field: "errors"}, {isArray: true, arrayIndex: -1}]
func (p *JSONAdvancedProcessor) parsePath(path string) []pathPart {
	var parts []pathPart
	
	// Split by dots first
	segments := strings.Split(path, ".")
	
	for _, segment := range segments {
		// Check if segment has array access
		re := regexp.MustCompile(`^([a-zA-Z_][a-zA-Z0-9_]*)(\[(\d+|\*)\])?$`)
		matches := re.FindStringSubmatch(segment)
		
		if len(matches) > 0 {
			// Add field part
			if matches[1] != "" {
				parts = append(parts, pathPart{
					field:   matches[1],
					isArray: false,
				})
			}
			
			// Add array access part if present
			if matches[2] != "" {
				arrayPart := pathPart{
					isArray: true,
				}
				if matches[3] == "*" {
					arrayPart.arrayIndex = -1 // wildcard
				} else {
					idx, _ := strconv.Atoi(matches[3])
					arrayPart.arrayIndex = idx
				}
				parts = append(parts, arrayPart)
			}
		}
	}
	
	return parts
}

// toString converts a value to string if possible.
func (p *JSONAdvancedProcessor) toString(value interface{}) string {
	switch v := value.(type) {
	case string:
		return v
	case int, int8, int16, int32, int64:
		return fmt.Sprintf("%d", v)
	case float32, float64:
		return fmt.Sprintf("%f", v)
	case bool:
		return fmt.Sprintf("%t", v)
	case []interface{}:
		// Join array elements
		var strs []string
		for _, item := range v {
			if s := p.toString(item); s != "" {
				strs = append(strs, s)
			}
		}
		return strings.Join(strs, ",")
	default:
		return ""
	}
}

// parseTimestamp parses a timestamp value.
func (p *JSONAdvancedProcessor) parseTimestamp(value interface{}) (time.Time, error) {
	switch v := value.(type) {
	case string:
		return time.Parse(p.timestampFormat, v)
	case float64:
		// Unix timestamp (seconds)
		return time.Unix(int64(v), 0), nil
	case int64:
		return time.Unix(v, 0), nil
	default:
		return time.Time{}, fmt.Errorf("unsupported timestamp type: %T", value)
	}
}

// Health returns the health status.
func (p *JSONAdvancedProcessor) Health() pipeline.ComponentHealth {
	return pipeline.ComponentHealth{
		Healthy:   true,
		Message:   "operational",
		LastCheck: time.Now(),
	}
}
