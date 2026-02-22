package main

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type PatternConfig struct {
	Name       string `json:"name"`
	MatchRegex string `json:"match_regex"`
	GroupRegex string `json:"group_regex"`
}

func TestIntegration_LogWriterGeneration(t *testing.T) {
	tmpFile, err := os.CreateTemp("", "integration-test-*.log")
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(tmpFile.Name())
	defer tmpFile.Close()

	// Build log-writer
	buildCmd := exec.Command("go", "build", "-o", "test-log-writer", "../cm../log-writer")
	if output, err := buildCmd.CombinedOutput(); err != nil {
		t.Fatalf("Failed to build log-writer: %v\nOutput: %s", err, string(output))
	}
	defer os.Remove("test-log-writer")

	// Run log-writer
	writeCmd := exec.Command("./test-log-writer", "-output", tmpFile.Name(), "-interval", "50", "-duration", "2")
	if err := writeCmd.Run(); err != nil {
		t.Fatalf("Log-writer failed: %v", err)
	}

	// Verify file has content
	content, err := os.ReadFile(tmpFile.Name())
	if err != nil {
		t.Fatal(err)
	}

	lines := strings.Split(string(content), "\n")
	lineCount := 0
	for _, line := range lines {
		if strings.TrimSpace(line) != "" {
			lineCount++
		}
	}

	if lineCount < 20 {
		t.Errorf("Expected at least 20 log lines, got %d", lineCount)
	}
}

func TestIntegration_ExporterRealLogs(t *testing.T) {
	tmpFile, err := os.CreateTemp("", "integration-export-*.log")
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(tmpFile.Name())

	// Write test logs
	testLogs := []string{
		`{"level":"INFO","msg":"User alice logged in"}`,
		`{"level":"INFO","msg":"User bob logged in"}`,
		`{"level":"INFO","msg":"User alice logged out"}`,
		`{"level":"INFO","msg":"User charlie logged in"}`,
		`{"level":"INFO","msg":"error: timeout occurred"}`,
		`{"level":"ERROR","msg":"error: connection failed"}`,
		`{"level":"INFO","msg":"Request 123 completed"}`,
		`{"level":"INFO","msg":"Request 456 completed"}`,
		`{"level":"INFO","msg":"Request 123 completed"}`,
		`{"level":"INFO","msg":"Request 789 completed"}`,
	}
	
	for _, log := range testLogs {
		tmpFile.WriteString(log + "\n")
	}
	tmpFile.Close()

	// Create config
	config := []PatternConfig{
		{
			Name:       "user_activity",
			MatchRegex: "User",
			GroupRegex: "User (\\w+)",
		},
		{
			Name:       "error_count",
			MatchRegex: "error",
		},
		{
			Name:       "request_ids",
			MatchRegex: "Request",
			GroupRegex: "Request (\\d+)",
		},
	}
	
	configFile, err := os.CreateTemp("", "integration-config-*.json")
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(configFile.Name())
	
	configData, _ := json.MarshalIndent(config, "", "  ")
	configFile.Write(configData)
	configFile.Close()

	// Build exporter
	buildCmd := exec.Command("go", "build", "-o", "test-exporter", "../cmd/exporter")
	if output, err := buildCmd.CombinedOutput(); err != nil {
		t.Fatalf("Failed to build exporter: %v\nOutput: %s", err, string(output))
	}
	defer os.Remove("test-exporter")

	// Start exporter
	exporterCmd := exec.Command("./test-exporter", 
		"-log-file", tmpFile.Name(),
		"-config", configFile.Name(),
		"-listen-address", ":19999")
	
	if err := exporterCmd.Start(); err != nil {
		t.Fatalf("Failed to start exporter: %v", err)
	}
	defer exporterCmd.Process.Kill()

	// Wait for exporter to start
	time.Sleep(500 * time.Millisecond)

	// Fetch metrics
	resp, err := http.Get("http://localhost:19999/metrics")
	if err != nil {
		t.Fatalf("Failed to fetch metrics: %v", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	metricsContent := string(body)

	// Verify metrics exist
	requiredMetrics := []string{
		`log_pattern_user_activity{group="alice"}`,
		`log_pattern_user_activity{group="bob"}`,
		`log_pattern_user_activity{group="charlie"}`,
		`log_pattern_error_count`,
		`log_pattern_request_ids{group="123"}`,
		`log_pattern_request_ids{group="456"}`,
		`log_pattern_request_ids{group="789"}`,
	}

	for _, metric := range requiredMetrics {
		if !strings.Contains(metricsContent, metric) {
			t.Errorf("Missing metric: %s", metric)
		}
	}

	// Verify counts
	if !strings.Contains(metricsContent, `log_pattern_user_activity{group="alice"} 2`) {
		t.Error("Alice count should be 2")
	}
	if !strings.Contains(metricsContent, `log_pattern_user_activity{group="bob"} 1`) {
		t.Error("Bob count should be 1")
	}
	if !strings.Contains(metricsContent, `log_pattern_error_count 2`) {
		t.Error("Error count should be 2")
	}
}

func TestIntegration_FullWorkflow(t *testing.T) {
	tmpDir := t.TempDir()
	logFile := filepath.Join(tmpDir, "workflow.log")
	configFile := filepath.Join(tmpDir, "config.json")

	// Start log writer
	writeCmd := exec.Command("../log-writer",
		"-output", logFile,
		"-interval", "100",
		"-duration", "3")
	
	if err := writeCmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer writeCmd.Process.Kill()

	// Wait for some logs
	time.Sleep(200 * time.Millisecond)

	// Create config for patterns in log-writer output
	config := []PatternConfig{
		{
			Name:       "log_level",
			MatchRegex: `"level":"(DEBUG|INFO|WARN|ERROR)"`,
			GroupRegex: `"level":"(DEBUG|INFO|WARN|ERROR)"`,
		},
		{
			Name:       "app_name",
			MatchRegex: `"app":"([^"]+)"`,
			GroupRegex: `"app":"([^"]+)"`,
		},
	}
	
	configData, _ := json.MarshalIndent(config, "", "  ")
	os.WriteFile(configFile, configData, 0644)

	// Start exporter
	exporterCmd := exec.Command("../ultralog-exporter",
		"-log-file", logFile,
		"-config", configFile,
		"-listen-address", ":19998")
	
	if err := exporterCmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer exporterCmd.Process.Kill()

	// Wait for exporter and more logs
	time.Sleep(500 * time.Millisecond)

	// Get metrics multiple times to verify updates
	var firstMetrics, secondMetrics string
	
	resp1, err := http.Get("http://localhost:19998/metrics")
	if err != nil {
		t.Fatal(err)
	}
	body1, _ := io.ReadAll(resp1.Body)
	firstMetrics = string(body1)
	resp1.Body.Close()

	time.Sleep(500 * time.Millisecond)

	resp2, err := http.Get("http://localhost:19998/metrics")
	if err != nil {
		t.Fatal(err)
	}
	body2, _ := io.ReadAll(resp2.Body)
	secondMetrics = string(body2)
	resp2.Body.Close()

	// Verify we have log_level metrics
	if !strings.Contains(firstMetrics, "log_pattern_log_level") {
		t.Error("Missing log_level metric in first scrape")
	}
	if !strings.Contains(secondMetrics, "log_pattern_log_level") {
		t.Error("Missing log_level metric in second scrape")
	}

	// Verify app_name metrics exist
	if !strings.Contains(secondMetrics, `log_pattern_app_name{group="dr-control"}`) {
		t.Error("Missing app_name metric")
	}
}

func TestIntegration_DifferentMatchGroupRegex(t *testing.T) {
	tmpFile, err := os.CreateTemp("", "diff-regex-*.log")
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(tmpFile.Name())

	// Log format: different structure for match vs group
	logs := []string{
		`{"level":"INFO","msg":"Request completed successfully for alice"}`,
		`{"level":"INFO","msg":"Request failed with timeout for bob"}`,
		`{"level":"INFO","msg":"Request completed successfully for alice"}`,
		`{"level":"ERROR","msg":"Request failed with error for charlie"}`,
		`{"level":"INFO","msg":"Processing started for alice"}`,
	}
	
	for _, log := range logs {
		tmpFile.WriteString(log + "\n")
	}
	tmpFile.Close()

	// match on "Request", group on username in "for" clause
	config := []PatternConfig{
		{
			Name:       "request_by_user",
			MatchRegex: "Request",
			GroupRegex: "for (\\w+)",
		},
	}
	
	configFile, _ := os.CreateTemp("", "diff-config-*.json")
	defer os.Remove(configFile.Name())
	configData, _ := json.MarshalIndent(config, "", "  ")
	configFile.Write(configData)
	configFile.Close()

	// Start exporter
	exporterCmd := exec.Command("../ultralog-exporter",
		"-log-file", tmpFile.Name(),
		"-config", configFile.Name(),
		"-listen-address", ":19997")
	
	if err := exporterCmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer exporterCmd.Process.Kill()

	time.Sleep(500 * time.Millisecond)

	// Fetch metrics
	resp, _ := http.Get("http://localhost:19997/metrics")
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()

	metricsContent := string(body)

	// Verify: match "Request", group by username in "for"
	// Should have: alice (from "completed"), bob (from "failed")
	if !strings.Contains(metricsContent, `log_pattern_request_by_user{group="alice"}`) {
		t.Error("Missing alice metric")
	}
	if !strings.Contains(metricsContent, `log_pattern_request_by_user{group="bob"}`) {
		t.Error("Missing bob metric")
	}
	
	// Should NOT have charlie (matched "failed with error", no "for" clause)
	if strings.Contains(metricsContent, `log_pattern_request_by_user{group="charlie"}`) {
		t.Error("Should not have charlie metric (no 'for' clause)")
	}
}

func TestMain_LandingPage(t *testing.T) {
	exporterCmd := exec.Command("../ultralog-exporter",
		"-log-file", "log-sources/dr-control.log",
		"-listen-address", ":19996")
	
	if err := exporterCmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer exporterCmd.Process.Kill()

	time.Sleep(500 * time.Millisecond)

	resp, err := http.Get("http://localhost:19996/")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	pageContent := string(body)

	expected := []string{
		"<h1>UltraLog Prometheus Exporter</h1>",
		"href=\"/metrics\"",
		"Monitoring:",
		"Patterns:",
	}

	for _, exp := range expected {
		if !strings.Contains(pageContent, exp) {
			t.Errorf("Landing page missing: %s", exp)
		}
	}

	if resp.StatusCode != 200 {
		t.Errorf("Expected status 200, got %d", resp.StatusCode)
	}
}
