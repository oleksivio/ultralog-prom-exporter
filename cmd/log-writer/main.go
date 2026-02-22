package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"math/rand"
	"os"
	"time"
)

type LogEntry struct {
	Ts     string `json:"ts"`
	Level  string `json:"level"`
	Logger string `json:"logger"`
	Class  string `json:"class"`
	Method string `json:"method"`
	File   string `json:"file"`
	Line   int    `json:"line"`
	Thread string `json:"thread"`
	Msg    string `json:"msg"`
	App    string `json:"app"`
}

var (
	outputFile = flag.String("output", "test.log", "Output log file path")
	intervalMs = flag.Int("interval", 1000, "Interval between log writes in milliseconds")
	duration   = flag.Int("duration", 60, "Duration to run in seconds")
	scenarios  = flag.String("scenarios", "B2C_REFUND_AUTH,TERMINATION_NOTIFICATION,USER_LOGIN", "Comma-separated scenario names")
)

var (
	loggerNames = []string{
		"ru.modernsys.dr.scenario.cleaner.ScenarioCleanerTask",
		"ru.modernsys.dr.scenario.service.ApplicationContextFinderService",
		"ru.modernsys.dr.scenario.service.ScenarioService",
	}
	classes = []string{
		"ru.modernsys.dr.scenario.cleaner.ScenarioCleanerTask",
		"ru.modernsys.dr.scenario.service.ApplicationContextFinderService",
		"ru.modernsys.dr.scenario.service.ScenarioService",
	}
	methods = []string{
		"run",
		"accept",
		"getScenarioRoute",
		"deleteScenarioIfPossible",
	}
	threads = []string{
		"task-scheduler-1",
		"task-scheduler-2",
		"http-nio-1",
		"http-nio-2",
	}
	messages = map[string][]string{
		"DEBUG": {
			"Начато удаление сценариев",
			"Найдено 32 сценариев для удаления",
			"Поиск маршрута для сценария",
			"Маршрут найден",
			"Cache hit",
			"Processing request",
		},
		"INFO": {
			"Сценарий с id еще не завершен. Удаление будет отложено",
			"Сценарий успешно удален",
			"Request completed successfully",
			"User logged in",
		},
		"WARN": {
			"Slow database query",
			"Cache miss",
			"Retrying operation",
		},
		"ERROR": {
			"Failed to connect to database",
			"Timeout waiting for response",
			"Invalid token",
			"Database connection lost",
		},
	}
)

func main() {
	flag.Parse()

	file, err := os.OpenFile(*outputFile, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error opening log file: %v\n", err)
		os.Exit(1)
	}
	defer file.Close()

	scenarioList := parseScenarios(*scenarios)

	endTime := time.Now().Add(time.Duration(*duration) * time.Second)
	lineNum := 0

	fmt.Printf("Starting log writer...\n")
	fmt.Printf("Output: %s\n", *outputFile)
	fmt.Printf("Interval: %dms\n", *intervalMs)
	fmt.Printf("Duration: %ds\n", *duration)
	fmt.Printf("Press Ctrl+C to stop\n\n")

	for time.Now().Before(endTime) {
		entry := generateLogEntry(scenarioList, lineNum)
		data, err := json.Marshal(entry)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error marshaling JSON: %v\n", err)
			continue
		}

		if _, err := file.Write(append(data, '\n')); err != nil {
			fmt.Fprintf(os.Stderr, "Error writing log: %v\n", err)
			break
		}

		file.Sync()
		lineNum++
		fmt.Printf("\rWritten: %d lines", lineNum)

		time.Sleep(time.Duration(*intervalMs) * time.Millisecond)
	}

	fmt.Printf("\n\nCompleted. Total lines written: %d\n", lineNum)
}

func parseScenarios(scenariosStr string) []string {
	if scenariosStr == "" {
		return []string{"DEFAULT_SCENARIO"}
	}
	var result []string
	for _, s := range splitString(scenariosStr, ",") {
		result = append(result, trimString(s))
	}
	return result
}

func generateLogEntry(scenarios []string, lineNum int) LogEntry {
	levels := []string{"DEBUG", "DEBUG", "DEBUG", "INFO", "INFO", "WARN", "ERROR"}
	level := levels[rand.Intn(len(levels))]

	msgTemplates := messages[level]
	msg := msgTemplates[rand.Intn(len(msgTemplates))]

	switch msg {
	case "Поиск маршрута для сценария":
		scenario := scenarios[rand.Intn(len(scenarios))]
		msg = fmt.Sprintf(msg, scenario)
	case "Сценарий с id еще не завершен. Удаление будет отложено":
		scenarioID := 10000 + rand.Intn(90000)
		msg = fmt.Sprintf("Сценарий с id %d еще не завершен. Удаление будет отложено", scenarioID)
	case "User logged in":
		users := []string{"alice", "bob", "charlie", "david"}
		user := users[rand.Intn(len(users))]
		msg = fmt.Sprintf("User logged in: %s", user)
	case "Cache hit":
		key := fmt.Sprintf("user:%d", rand.Intn(10000))
		msg = fmt.Sprintf("Cache hit for key %s", key)
	case "Cache miss":
		key := fmt.Sprintf("user:%d", rand.Intn(10000))
		msg = fmt.Sprintf("Cache miss for key %s", key)
	case "Slow database query":
		duration := 100 + rand.Intn(900)
		msg = fmt.Sprintf("Slow database query: %dms", duration)
	case "Processing request":
		reqID := 100000 + rand.Intn(900000)
		msg = fmt.Sprintf("Processing request %d", reqID)
	}

	return LogEntry{
		Ts:     time.Now().Format(time.RFC3339Nano),
		Level:  level,
		Logger: loggerNames[rand.Intn(len(loggerNames))],
		Class:  classes[rand.Intn(len(classes))],
		Method: methods[rand.Intn(len(methods))],
		File:   "ScenarioService.java",
		Line:   400 + rand.Intn(100),
		Thread: threads[rand.Intn(len(threads))],
		Msg:    msg,
		App:    "dr-control",
	}
}

func splitString(s, sep string) []string {
	var result []string
	start := 0
	for i := 0; i < len(s); i++ {
		if string(s[i]) == sep {
			result = append(result, s[start:i])
			start = i + 1
		}
	}
	result = append(result, s[start:])
	return result
}

func trimString(s string) string {
	start := 0
	end := len(s)
	for start < end && (s[start] == ' ' || s[start] == '\t' || s[start] == '\n' || s[start] == '\r') {
		start++
	}
	for end > start && (s[end-1] == ' ' || s[end-1] == '\t' || s[end-1] == '\n' || s[end-1] == '\r') {
		end--
	}
	return s[start:end]
}
