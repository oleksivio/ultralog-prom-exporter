package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"ultralog-prom-exporter/pkg/collector"
)
	var (
	logFilePath = flag.String("log-file", "", "Path to log file to monitor")
	configFile  = flag.String("config", "", "Path to config file with regex patterns (JSON format)")
	listenAddr  = flag.String("listen-address", ":9876", "Address to listen on for HTTP requests")
	scrapePath  = flag.String("metrics-path", "/metrics", "Path under which to expose metrics")
)

func main() {
	flag.Parse()

	if *logFilePath == "" {
		log.Fatal("Error: -log-file flag is required")
	}

	if _, err := os.Stat(*logFilePath); os.IsNotExist(err) {
		log.Fatalf("Error: log file %s does not exist", *logFilePath)
	}

	var patterns []collector.PatternConfig
	if *configFile != "" {
		data, err := os.ReadFile(*configFile)
		if err != nil {
			log.Fatalf("Error reading config file: %v", err)
		}
		if err := json.Unmarshal(data, &patterns); err != nil {
			log.Fatalf("Error parsing config file: %v", err)
		}
		log.Printf("Loaded %d patterns from config file", len(patterns))
	}

	if len(patterns) == 0 {
		patterns = []collector.PatternConfig{
			{
				Name:       "duplicate_count",
				MatchRegex: ".*",
			},
		}
		log.Printf("Using default pattern (count all lines)")
	}

	collector := collector.NewLogCollector(*logFilePath, patterns)
	if err := prometheus.Register(collector); err != nil {
		log.Fatalf("Error registering collector: %v", err)
	}

	mux := http.NewServeMux()
	mux.Handle(*scrapePath, promhttp.Handler())

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(fmt.Sprintf(`<html>
<head><title>UltraLog Prometheus Exporter</title></head>
<body>
<h1>UltraLog Prometheus Exporter</h1>
<p><a href="%s">Metrics</a></p>
<p>Monitoring: %s</p>
<p>Patterns: %d</p>
</body>
</html>`, *scrapePath, *logFilePath, len(patterns))))
	})

	server := &http.Server{
		Addr:         *listenAddr,
		Handler:      mux,
		ReadTimeout:  5 * time.Second,
		WriteTimeout: 10 * time.Second,
		IdleTimeout:  15 * time.Second,
	}

	log.Printf("Starting UltraLog Prometheus Exporter on %s", *listenAddr)
	log.Printf("Monitoring log file: %s", *logFilePath)
	log.Printf("Metrics available at: http://%s%s", *listenAddr, *scrapePath)

	if err := server.ListenAndServe(); err != nil {
		log.Fatalf("Error starting HTTP server: %v", err)
	}
}
