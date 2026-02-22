.PHONY: all build test clean run-tests integration-test

all: build

build:
	go build -o ultralog-exporter ./cmd/exporter
	go build -o log-writer ./cmd/log-writer

test:
	go test ./...

test-unit:
	go test ./pkg/collector/...

test-integration:
	go test ./tests/...

test-verbose:
	go test ./... -v

run-tests:
	@echo "Running unit tests..."
	go test ./pkg/collector/... -v
	@echo ""
	@echo "Building binaries..."
	go build -o test-exporter ./cmd/exporter
	go build -o test-log-writer ./cmd/log-writer
	@echo ""
	@echo "Running integration tests..."
	go test ./tests/... -v
	@echo ""
	@echo "Cleaning up..."
	rm -f test-exporter test-log-writer
	@echo "All tests completed!"

clean:
	rm -f ultralog-exporter log-writer
	rm -f test-exporter test-log-writer
	rm -f integration-test-*.log integration-config-*.json

deps:
	go mod tidy
	go mod download

lint:
	go fmt ./...
	go vet ./...

integration-test: build
	@echo "Starting log writer (10s)..."
	./log-writer -output test-integration.log -interval 200 -duration 10 &
	WRITER_PID=$$!
	@sleep 1
	@echo "Starting exporter..."
	./ultralog-exporter -log-file test-integration.log -config config.json &
	EXPORTER_PID=$$!
	@sleep 2
	@echo ""
	@echo "=== Sample metrics ==="
	@curl -s http://localhost:9876/metrics | grep "log_pattern_" | head -15
	@echo ""
	@echo "Stopping processes..."
	@kill $$WRITER_PID 2>/dev/null || true
	@kill $$EXPORTER_PID 2>/dev/null || true
	@rm test-integration.log

benchmark:
	go test -bench=. -benchmem ./pkg/collector/

help:
	@echo "Available targets:"
	@echo "  all              - Build all binaries"
	@echo "  build            - Build binaries"
	@echo "  test             - Run all tests"
	@echo "  test-unit        - Run unit tests only"
	@echo "  test-integration - Run integration tests only"
	@echo "  test-verbose     - Run all tests with verbose output"
	@echo "  run-tests        - Run complete test suite"
	@echo "  clean            - Remove build artifacts"
	@echo "  deps             - Download dependencies"
	@echo "  lint             - Format and vet code"
	@echo "  integration-test - Run manual integration test"
	@echo "  benchmark        - Run benchmarks"
	@echo "  help             - Show this help message"
