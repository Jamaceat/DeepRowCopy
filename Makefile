# Makefile para CopyRowDeep

.PHONY: build run clean test install deps

# Variables
BINARY_NAME=copyrowdeep
VERSION=1.0.0

# Build
build:
	@echo "🔨 Building $(BINARY_NAME)..."
	go build -o $(BINARY_NAME) -ldflags="-X 'main.Version=$(VERSION)'" main.go
	@echo "✅ Build complete: ./$(BINARY_NAME)"

# Run (without plan)
run:
	@echo "🚀 Running $(BINARY_NAME) (direct extraction)..."
	go run main.go copy --skip-plan

# Run with verbose mode (with plan)
run-verbose:
	@echo "🚀 Running $(BINARY_NAME) (verbose mode with plan)..."
	go run main.go copy -v

# Alias for verbose
v: run-verbose

# Run with minimal mode (no incoming FKs)
run-minimal:
	@echo "🎯 Running $(BINARY_NAME) (minimal context - no incoming FKs)..."
	go run main.go copy --minimal --skip-plan

# Alias for minimal
min: run-minimal

# Show only the extraction plan
plan:
	@echo "📊 Showing extraction plan..."
	go run main.go plan

# Clean
clean:
	@echo "🧹 Cleaning..."
	rm -f $(BINARY_NAME)
	rm -f output.sql
	@echo "✅ Clean complete"

# Install dependencies
deps:
	@echo "📦 Installing dependencies..."
	go mod download
	go mod tidy
	@echo "✅ Dependencies installed"

# Test
test:
	@echo "🧪 Running tests..."
	go test -v ./...

# Install
install: build
	@echo "📥 Installing $(BINARY_NAME)..."
	mv $(BINARY_NAME) $(GOPATH)/bin/
	@echo "✅ Installed to $(GOPATH)/bin/$(BINARY_NAME)"

# Format code
fmt:
	@echo "🎨 Formatting code..."
	go fmt ./...
	@echo "✅ Format complete"

# Lint
lint:
	@echo "🔍 Linting code..."
	golangci-lint run
	@echo "✅ Lint complete"

# Help
help:
	@echo "Available targets:"
	@echo "  build        - Build the binary"
	@echo "  run          - Run the application"
	@echo "  run-verbose  - Run with verbose mode (-v)"
	@echo "  v            - Alias for run-verbose"
	@echo "  clean        - Remove built binaries"
	@echo "  deps         - Install dependencies"
	@echo "  test         - Run tests"
	@echo "  install      - Install to GOPATH/bin"
	@echo "  fmt          - Format code"
	@echo "  lint         - Lint code"
