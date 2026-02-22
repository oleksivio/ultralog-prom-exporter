# UltraLog Prometheus Exporter

A Prometheus exporter that monitors log files and counts patterns using regular expressions. Supports both simple pattern counting and grouping by captured groups.

## Features

- Regex-based log pattern matching
- Two counting modes:
  - **Simple mode**: Count all matches of a pattern
  - **Group mode**: Count matches grouped by captured regex group
- Real-time scraping (metrics updated on each Prometheus scrape)
- Thread-safe with proper locking
- Configurable via JSON config file

## Installation

\`\`\`bash
go build -o ultralog-exporter ./cmd/exporter
go build -o log-writer ./cmd/log-writer
\`\`\`

## Usage

### Exporter

\`\`\`bash
./ultralog-exporter -log-file <path-to-log-file> -config <config-file> [options]
\`\`\`

#### Options

- \`-log-file\`: (required) Path to log file to monitor
- \`-config\`: (optional) Path to JSON config file with regex patterns
- \`-listen-address\`: Address to listen on for HTTP requests (default: \` :9876\`)
- \`-metrics-path\`: Path under which to expose metrics (default: \`/metrics\`)

#### Example

\`\`\`bash
./ultralog-exporter -log-file log-sources/dr-control.log -config config.json -listen-address :9876
\`\`\`

### Log Writer (for testing)

A utility to generate realistic log data for testing.

\`\`\`bash
./log-writer -output <log-file> [options]
\`\`\`

#### Options

- \`-output\`: Output log file path (default: \`test.log\`)
- \`-interval\`: Interval between log writes in milliseconds (default: \`1000\`)
- \`-duration\`: Duration to run in seconds (default: \`60\`)
- \`-scenarios\`: Comma-separated scenario names for log generation

#### Example

\`\`\`bash
# Generate 60 seconds of log data with 500ms intervals
./log-writer -output test.log -interval 500 -duration 60
\`\`\`

## Configuration File

The config file defines regex patterns for counting log entries. Use JSON format:

\`\`\`json
[
  {
    "name": "pattern_name",
    "match_regex": "pattern_to_match",
    "group_regex": "optional_group_capture"
  }
]
\`\`\`

### Pattern Options

- \`name\`: Metric name suffix (will be \`log_pattern_{name}\`)
- \`match_regex\`: Regex pattern to match log lines
- \`group_regex\`: (optional) Regex with capture group for labeling

### Examples

#### Case 1: Simple Counting (no group_regex)

Count all lines containing specific text:

\`\`\`json
[
  {
    "name": "scenario_cleanup",
    "match_regex": "Удаление будет отложено"
  },
  {
    "name": "route_found",
    "match_regex": "Маршрут найден"
  }
]
\`\`\`

Resulting metrics:
\`\`\`
log_pattern_scenario_cleanup{group="matched"} 42
log_pattern_route_found{group="matched"} 15
\`\`\`

#### Case 2: Grouped Counting (with group_regex)

Count and group by captured value:

\`\`\`json
[
  {
    "name": "log_level",
    "match_regex": "\"level\":\"(DEBUG|INFO|WARN|ERROR)\"",
    "group_regex": "\"level\":\"(DEBUG|INFO|WARN|ERROR)\""
  },
  {
    "name": "scenario_id",
    "match_regex": "с id \\\\d+",
    "group_regex": "с id (\\\\d+)"
  }
]
\`\`\`

Resulting metrics:
\`\`\`
log_pattern_log_level{group="DEBUG"} 2453
log_pattern_log_level{group="INFO"} 856
log_pattern_log_level{group="WARN"} 42
log_pattern_log_level{group="ERROR"} 12
log_pattern_scenario_id{group="46815"} 1
log_pattern_scenario_id{group="69693"} 3
...
\`\`\`

### Default Behavior

If no config file is provided, the exporter uses a default pattern that counts all lines:
\`\`\`json
[
  {
    "name": "duplicate_count",
    "match_regex": ".*"
  }
]
\`\`\`

## Log File Format

The exporter expects JSON log files with one entry per line:

\`\`\`json
{"ts":"2026-02-20T00:00:00.013+03:00","level":"DEBUG","msg":"Some message","app":"dr-control"}
{"ts":"2026-02-20T00:00:00.025+03:00","level":"INFO","msg":"Another message","app":"dr-control"}
\`\`\`

## Prometheus Configuration

Add the following to your \`prometheus.yml\`:

\`\`\`yaml
scrape_configs:
  - job_name: 'ultralog-exporter'
    static_configs:
      - targets: ['localhost:9876']
\`\`\`

## Testing

### 1. Start the log writer

\`\`\`bash
./log-writer -output test.log -interval 500 -duration 120
\`\`\`

### 2. In another terminal, start the exporter

\`\`\`bash
./ultralog-exporter -log-file test.log -config config.json -listen-address :9876
\`\`\`

### 3. Query metrics

\`\`\`bash
curl http://localhost:9876/metrics | grep log_pattern
\`\`\`

## License

MIT License
