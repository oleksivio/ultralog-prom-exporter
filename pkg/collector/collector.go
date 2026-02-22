package collector

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"sync"

	"github.com/prometheus/client_golang/prometheus"
)

type PatternConfig struct {
	Name       string `json:"name"`
	MatchRegex string `json:"match_regex"`
	GroupRegex string `json:"group_regex"`
}

type LogCollector struct {
	logFilePath string
	patterns    []PatternConfig

	mutex sync.Mutex
	descs []*prometheus.Desc
}

func NewLogCollector(logFilePath string, patterns []PatternConfig) *LogCollector {
	c := &LogCollector{
		logFilePath: logFilePath,
		patterns:    patterns,
		descs:       make([]*prometheus.Desc, 0, len(patterns)),
	}

	for _, pattern := range patterns {
		labelNames := []string{}
		if pattern.GroupRegex != "" {
			labelNames = append(labelNames, "group")
		}

		desc := prometheus.NewDesc(
			fmt.Sprintf("log_pattern_%s", pattern.Name),
			fmt.Sprintf("Count of log entries matching pattern '%s'", pattern.Name),
			labelNames,
			nil,
		)
		c.descs = append(c.descs, desc)
	}

	return c
}

func (c *LogCollector) Describe(ch chan<- *prometheus.Desc) {
	for _, desc := range c.descs {
		ch <- desc
	}
}

func (c *LogCollector) Collect(ch chan<- prometheus.Metric) {
	c.mutex.Lock()
	defer c.mutex.Unlock()

	for i, pattern := range c.patterns {
		counts, err := c.countPatternMatches(pattern)
		if err != nil {
			ch <- prometheus.NewInvalidMetric(c.descs[i], fmt.Errorf("failed to count pattern '%s': %w", pattern.Name, err))
			continue
		}

		for label, count := range counts {
			labelValues := []string{}
			if pattern.GroupRegex != "" {
				labelValues = append(labelValues, label)
			}
			ch <- prometheus.MustNewConstMetric(
				c.descs[i],
				prometheus.GaugeValue,
				float64(count),
				labelValues...,
			)
		}
	}
}

func (c *LogCollector) countPatternMatches(pattern PatternConfig) (map[string]int, error) {
	file, err := os.Open(c.logFilePath)
	if err != nil {
		return nil, fmt.Errorf("failed to open log file: %w", err)
	}
	defer file.Close()

	matchRegex, err := regexp.Compile(pattern.MatchRegex)
	if err != nil {
		return nil, fmt.Errorf("invalid match regex: %w", err)
	}

	var groupRegex *regexp.Regexp
	if pattern.GroupRegex != "" {
		groupRegex, err = regexp.Compile(pattern.GroupRegex)
		if err != nil {
			return nil, fmt.Errorf("invalid group regex: %w", err)
		}
	}

	counts := make(map[string]int)
	scanner := bufio.NewScanner(file)

	for scanner.Scan() {
		line := scanner.Bytes()

		var logEntry map[string]interface{}
		if err := json.Unmarshal(line, &logEntry); err != nil {
			continue
		}

		for _, value := range logEntry {
			if str, ok := value.(string); ok {
				if matchRegex.MatchString(str) {
					groupKey := "matched"
					if groupRegex != nil {
						if matches := groupRegex.FindStringSubmatch(str); len(matches) > 1 {
							groupKey = matches[1]
						}
					}
					counts[groupKey]++
				}
			}
		}
	}

	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("error reading log file: %w", err)
	}

	return counts, nil
}
