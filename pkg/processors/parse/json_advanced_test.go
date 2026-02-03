package parse

import (
	"context"
	"testing"
	"time"

	"github.com/vjranagit/loki-collector/pkg/pipeline"
)

func TestJSONAdvanced_NestedFields(t *testing.T) {
	proc, err := NewJSONAdvanced(JSONAdvancedConfig{
		Name: "test",
		ExtractRules: map[string]string{
			"user_id":   "metadata.user.id",
			"user_name": "metadata.user.name",
		},
	})
	if err != nil {
		t.Fatalf("failed to create processor: %v", err)
	}

	jsonLine := `{"metadata": {"user": {"id": "12345", "name": "John Doe"}}, "message": "test"}`
	entry := pipeline.NewLogEntry(context.Background(), jsonLine, time.Now(), "test")

	result, err := proc.Process(context.Background(), entry)
	if err != nil {
		t.Fatalf("process failed: %v", err)
	}

	if result.Labels["user_id"] != "12345" {
		t.Errorf("expected user_id=12345, got %s", result.Labels["user_id"])
	}

	if result.Labels["user_name"] != "John Doe" {
		t.Errorf("expected user_name='John Doe', got %s", result.Labels["user_name"])
	}
}

func TestJSONAdvanced_ArrayIndex(t *testing.T) {
	proc, err := NewJSONAdvanced(JSONAdvancedConfig{
		Name: "test",
		ExtractRules: map[string]string{
			"first_tag":  "tags[0]",
			"second_tag": "tags[1]",
		},
	})
	if err != nil {
		t.Fatalf("failed to create processor: %v", err)
	}

	jsonLine := `{"tags": ["production", "backend", "api"], "message": "test"}`
	entry := pipeline.NewLogEntry(context.Background(), jsonLine, time.Now(), "test")

	result, err := proc.Process(context.Background(), entry)
	if err != nil {
		t.Fatalf("process failed: %v", err)
	}

	if result.Labels["first_tag"] != "production" {
		t.Errorf("expected first_tag=production, got %s", result.Labels["first_tag"])
	}

	if result.Labels["second_tag"] != "backend" {
		t.Errorf("expected second_tag=backend, got %s", result.Labels["second_tag"])
	}
}

func TestJSONAdvanced_ArrayWildcard(t *testing.T) {
	proc, err := NewJSONAdvanced(JSONAdvancedConfig{
		Name: "test",
		ExtractRules: map[string]string{
			"all_tags": "tags[*]",
		},
	})
	if err != nil {
		t.Fatalf("failed to create processor: %v", err)
	}

	jsonLine := `{"tags": ["tag1", "tag2", "tag3"], "message": "test"}`
	entry := pipeline.NewLogEntry(context.Background(), jsonLine, time.Now(), "test")

	result, err := proc.Process(context.Background(), entry)
	if err != nil {
		t.Fatalf("process failed: %v", err)
	}

	expected := "tag1,tag2,tag3"
	if result.Labels["all_tags"] != expected {
		t.Errorf("expected all_tags=%s, got %s", expected, result.Labels["all_tags"])
	}
}

func TestJSONAdvanced_TimestampExtraction(t *testing.T) {
	proc, err := NewJSONAdvanced(JSONAdvancedConfig{
		Name:            "test",
		TimestampField:  "event.timestamp",
		TimestampFormat: time.RFC3339,
	})
	if err != nil {
		t.Fatalf("failed to create processor: %v", err)
	}

	timestamp := "2024-01-15T10:30:00Z"
	jsonLine := `{"event": {"timestamp": "` + timestamp + `"}, "message": "test"}`
	entry := pipeline.NewLogEntry(context.Background(), jsonLine, time.Now(), "test")

	result, err := proc.Process(context.Background(), entry)
	if err != nil {
		t.Fatalf("process failed: %v", err)
	}

	expectedTime, _ := time.Parse(time.RFC3339, timestamp)
	if !result.Timestamp.Equal(expectedTime) {
		t.Errorf("expected timestamp=%v, got %v", expectedTime, result.Timestamp)
	}
}

func TestJSONAdvanced_InvalidJSON(t *testing.T) {
	proc, err := NewJSONAdvanced(JSONAdvancedConfig{
		Name:        "test",
		DropOnError: false,
	})
	if err != nil {
		t.Fatalf("failed to create processor: %v", err)
	}

	jsonLine := `{invalid json}`
	entry := pipeline.NewLogEntry(context.Background(), jsonLine, time.Now(), "test")

	result, err := proc.Process(context.Background(), entry)
	if err != nil {
		t.Fatalf("process failed: %v", err)
	}

	// Should return original entry
	if result.Line != jsonLine {
		t.Errorf("expected original line to be returned")
	}
}

func TestJSONAdvanced_DropOnError(t *testing.T) {
	proc, err := NewJSONAdvanced(JSONAdvancedConfig{
		Name:        "test",
		DropOnError: true,
	})
	if err != nil {
		t.Fatalf("failed to create processor: %v", err)
	}

	jsonLine := `{invalid json}`
	entry := pipeline.NewLogEntry(context.Background(), jsonLine, time.Now(), "test")

	result, err := proc.Process(context.Background(), entry)
	if err != nil {
		t.Fatalf("process failed: %v", err)
	}

	// Should drop entry (return nil)
	if result != nil {
		t.Errorf("expected entry to be dropped, got %v", result)
	}
}

func BenchmarkJSONAdvanced_NestedFields(b *testing.B) {
	proc, _ := NewJSONAdvanced(JSONAdvancedConfig{
		Name: "bench",
		ExtractRules: map[string]string{
			"user_id":   "metadata.user.id",
			"user_name": "metadata.user.name",
			"status":    "response.status",
		},
	})

	jsonLine := `{"metadata": {"user": {"id": "12345", "name": "John"}}, "response": {"status": "success"}}`
	entry := pipeline.NewLogEntry(context.Background(), jsonLine, time.Now(), "test")

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		proc.Process(context.Background(), entry)
	}
}
