package collector

import (
	"os"
	"testing"

	"github.com/prometheus/client_golang/prometheus"
)

func TestLogCollector_Describe(t *testing.T) {
	collector := NewLogCollector("", []PatternConfig{})
	descriptions := make(chan *prometheus.Desc, 10)

	collector.Describe(descriptions)
	close(descriptions)

	count := 0
	for range descriptions {
		count++
	}

	if count != 0 {
		t.Errorf("Expected 0 descriptions for empty patterns, got %d", count)
	}
}

func TestLogCollector_Collect_EmptyFile(t *testing.T) {
	tmpFile, err := os.CreateTemp("", "test-log-*.log")
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(tmpFile.Name())

	collector := NewLogCollector(tmpFile.Name(), []PatternConfig{
		{
			Name:       "test_pattern",
			MatchRegex: "test",
		},
	})

	metrics := make(chan prometheus.Metric, 10)
	collector.Collect(metrics)
	close(metrics)

	count := 0
	for range metrics {
		count++
	}

	if count != 0 {
		t.Errorf("Expected 0 metrics for empty file, got %d", count)
	}
}

func TestLogCollector_Collect_SimpleMatch(t *testing.T) {
	tmpFile, err := os.CreateTemp("", "test-log-*.log")
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(tmpFile.Name())

	logContent := `{"level":"INFO","msg":"test message 1"}
{"level":"INFO","msg":"test message 2"}
{"level":"ERROR","msg":"error message"}
{"level":"INFO","msg":"test message 3"}`
	
	if _, err := tmpFile.WriteString(logContent); err != nil {
		t.Fatal(err)
	}
	tmpFile.Close()

	collector := NewLogCollector(tmpFile.Name(), []PatternConfig{
		{
			Name:       "test_count",
			MatchRegex: "test message",
		},
	})

	metrics := make(chan prometheus.Metric, 10)
	collector.Collect(metrics)
	close(metrics)

	count := 0
	for range metrics {
		count++
	}

	if count != 1 {
		t.Errorf("Expected 1 metric, got %d", count)
	}
}

func TestLogCollector_Collect_GroupedMatch(t *testing.T) {
	tmpFile, err := os.CreateTemp("", "test-log-*.log")
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(tmpFile.Name())

	logContent := `{"level":"INFO","msg":"User alice logged in"}
{"level":"INFO","msg":"User bob logged in"}
{"level":"INFO","msg":"User alice logged out"}
{"level":"INFO","msg":"User charlie logged in"}`
	
	if _, err := tmpFile.WriteString(logContent); err != nil {
		t.Fatal(err)
	}
	tmpFile.Close()

	collector := NewLogCollector(tmpFile.Name(), []PatternConfig{
		{
			Name:       "user_count",
			MatchRegex: "User",
			GroupRegex: "User (\\w+)",
		},
	})

	metrics := make(chan prometheus.Metric, 10)
	collector.Collect(metrics)
	close(metrics)

	count := 0
	for range metrics {
		count++
	}

	if count != 3 {
		t.Errorf("Expected 3 metrics (alice, bob, charlie), got %d", count)
	}
}

func TestLogCollector_Collect_DifferentMatchAndGroup(t *testing.T) {
	tmpFile, err := os.CreateTemp("", "test-log-*.log")
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(tmpFile.Name())

	logContent := `{"level":"INFO","msg":"Request completed for user alice"}
{"level":"INFO","msg":"Request completed for user bob"}
{"level":"ERROR","msg":"Request failed with timeout"}
{"level":"INFO","msg":"Request completed for user alice"}`
	
	if _, err := tmpFile.WriteString(logContent); err != nil {
		t.Fatal(err)
	}
	tmpFile.Close()

	collector := NewLogCollector(tmpFile.Name(), []PatternConfig{
		{
			Name:       "request_count",
			MatchRegex: "Request",
			GroupRegex: "for (\\w+)",
		},
	})

	metrics := make(chan prometheus.Metric, 10)
	collector.Collect(metrics)
	close(metrics)

	count := 0
	for range metrics {
		count++
	}

	if count != 2 {
		t.Errorf("Expected 2 metrics (alice, bob), got %d", count)
	}
}

func TestLogCollector_Collect_InvalidJSON(t *testing.T) {
	tmpFile, err := os.CreateTemp("", "test-log-*.log")
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(tmpFile.Name())

	logContent := `{"level":"INFO","msg":"valid log"}
invalid json line
{"level":"INFO","msg":"another valid log"}`
	
	if _, err := tmpFile.WriteString(logContent); err != nil {
		t.Fatal(err)
	}
	tmpFile.Close()

	collector := NewLogCollector(tmpFile.Name(), []PatternConfig{
		{
			Name:       "valid_count",
			MatchRegex: "valid",
		},
	})

	metrics := make(chan prometheus.Metric, 10)
	collector.Collect(metrics)
	close(metrics)

	count := 0
	for range metrics {
		count++
	}

	if count != 1 {
		t.Errorf("Expected 1 metric (should skip invalid JSON), got %d", count)
	}
}

func TestLogCollector_Collect_MissingFile(t *testing.T) {
	collector := NewLogCollector("/nonexistent/file.log", []PatternConfig{
		{
			Name:       "test",
			MatchRegex: "test",
		},
	})

	metrics := make(chan prometheus.Metric, 10)
	collector.Collect(metrics)
	close(metrics)

	count := 0
	for range metrics {
		count++
	}

	if count != 1 {
		t.Errorf("Expected 1 invalid metric error, got %d", count)
	}
}

func TestLogCollector_Collect_InvalidRegex(t *testing.T) {
	tmpFile, err := os.CreateTemp("", "test-log-*.log")
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(tmpFile.Name())

	if _, err := tmpFile.WriteString(`{"level":"INFO","msg":"test"}`); err != nil {
		t.Fatal(err)
	}
	tmpFile.Close()

	collector := NewLogCollector(tmpFile.Name(), []PatternConfig{
		{
			Name:       "test",
			MatchRegex: "[invalid(regex",
		},
	})

	metrics := make(chan prometheus.Metric, 10)
	collector.Collect(metrics)
	close(metrics)

	count := 0
	for range metrics {
		count++
	}

	if count != 1 {
		t.Errorf("Expected 1 invalid metric error for bad regex, got %d", count)
	}
}

func TestLogCollector_MultiplePatterns(t *testing.T) {
	tmpFile, err := os.CreateTemp("", "test-log-*.log")
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(tmpFile.Name())

	logContent := `{"level":"DEBUG","msg":"debug message"}
{"level":"INFO","msg":"info message"}
{"level":"WARN","msg":"warning message"}
{"level":"ERROR","msg":"error message"}
{"level":"INFO","msg":"another info message"}`
	
	if _, err := tmpFile.WriteString(logContent); err != nil {
		t.Fatal(err)
	}
	tmpFile.Close()

	collector := NewLogCollector(tmpFile.Name(), []PatternConfig{
		{
			Name:       "debug_count",
			MatchRegex: "DEBUG",
		},
		{
			Name:       "info_count",
			MatchRegex: "INFO",
		},
		{
			Name:       "error_count",
			MatchRegex: "ERROR",
		},
	})

	metrics := make(chan prometheus.Metric, 10)
	collector.Collect(metrics)
	close(metrics)

	count := 0
	for range metrics {
		count++
	}

	if count != 3 {
		t.Errorf("Expected 3 metrics (one per pattern), got %d", count)
	}
}

func TestLogCollector_NumericExtraction(t *testing.T) {
	tmpFile, err := os.CreateTemp("", "test-log-*.log")
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(tmpFile.Name())

	logContent := `{"level":"INFO","msg":"Request 123 completed"}
{"level":"INFO","msg":"Request 456 completed"}
{"level":"INFO","msg":"Request 123 completed"}
{"level":"INFO","msg":"Request 789 completed"}`
	
	if _, err := tmpFile.WriteString(logContent); err != nil {
		t.Fatal(err)
	}
	tmpFile.Close()

	collector := NewLogCollector(tmpFile.Name(), []PatternConfig{
		{
			Name:       "request_ids",
			MatchRegex: "Request",
			GroupRegex: "Request (\\d+)",
		},
	})

	metrics := make(chan prometheus.Metric, 10)
	collector.Collect(metrics)
	close(metrics)

	count := 0
	for range metrics {
		count++
	}

	if count != 3 {
		t.Errorf("Expected 3 metrics (123, 456, 789), got %d", count)
	}
}

func TestLogCollector_RussianText(t *testing.T) {
	tmpFile, err := os.CreateTemp("", "test-log-*.log")
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(tmpFile.Name())

	logContent := `{"level":"INFO","msg":"Начато удаление сценариев"}
{"level":"INFO","msg":"Маршрут найден"}
{"level":"INFO","msg":"Начато удаление сценариев"}
{"level":"INFO","msg":"Сценарий с id 12345"}`
	
	if _, err := tmpFile.WriteString(logContent); err != nil {
		t.Fatal(err)
	}
	tmpFile.Close()

	collector := NewLogCollector(tmpFile.Name(), []PatternConfig{
		{
			Name:       "scenario_ops",
			MatchRegex: "сценари",
			GroupRegex: "с (\\w+)",
		},
	})

	metrics := make(chan prometheus.Metric, 10)
	collector.Collect(metrics)
	close(metrics)

	count := 0
	for range metrics {
		count++
	}

	if count != 1 {
		t.Errorf("Expected 1 metric (сценари), got %d", count)
	}
}
