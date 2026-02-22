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

// getExecPath returns absolute path to test binary
func getExecPath(name string) string {
	dir, _ := os.Getwd()
	p := filepath.Join(dir, name)
	absPath, _ := filepath.Abs(p)
	return absPath
}

func TestIntegration_LogWriterGeneration(t *testing.T) {
	tmpFile, err := os.CreateTemp("", "integration-test-*.log")
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(tmpFile.Name())
	defer tmpFile.Close()

	// Run log-writer
	writeCmd := exec.Command(getExecPath("test-log-writer"), "-output", tmpFile.Name(), "-interval", "50", "-duration", "2")
	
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

	// Start exporter
	exporterCmd := exec.Command(getExecPath("test-exporter"),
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
}

func TestIntegration_DifferentMatchGroupRegex(t *testing.T) {
	tmpFile, err := os.CreateTemp("", "diff-regex-*.log")
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(tmpFile.Name())

	// Log format: different match vs group regex
	// "Request" matches, "for (\\w+)" groups by username
	logs := []string{
		`{"level":"INFO","msg":"Request completed successfully for alice"}`,
		`{"level":"INFO","msg":"Request failed with timeout for bob"}`,
		`{"level":"INFO","msg":"Request completed successfully for alice"}`,
		`{"level":"ERROR","msg":"Request completed with error"}`,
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
	exporterCmd := exec.Command(getExecPath("test-exporter"),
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

	// Verify: match "Request", group by username in "for" clause
	// Should have: alice (from "completed"), bob (from "failed")
	if !strings.Contains(metricsContent, `log_pattern_request_by_user{group="alice"}`) {
		t.Error("Missing alice metric")
	}
	if !strings.Contains(metricsContent, `log_pattern_request_by_user{group="bob"}`) {
		t.Error("Missing bob metric")
	}

	// Verify alice count (2 matches)
	if !strings.Contains(metricsContent, `log_pattern_request_by_user{group="alice"} 2`) {
		t.Error("Alice count should be 2")
	}
}

func TestMain_LandingPage(t *testing.T) {
	logFile, _ := filepath.Abs("../log-sources/dr-control.log")
	exporterCmd := exec.Command(getExecPath("test-exporter"),
		"-log-file", logFile,
		"-listen-address", ":19996")

	if err := exporterCmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer exporterCmd.Process.Kill()

	time.Sleep(500 * time.Millisecond)

	resp, err := http.Get("http://localhost:19996/")
	if err != nil {
		t.Fatalf("Failed to fetch landing page: %v", err)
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
