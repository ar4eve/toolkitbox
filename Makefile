# Toolkitbox Makefile

.PHONY: build test lint fmt run clean install dev

# Build
build:
	go build -o toolkitbox .

# Test
test:
	go test -v ./...

# Lint
lint:
	golangci-lint run ./...

# Format
fmt:
	go fmt ./...

# Run in development
run:
	go run main.go

# Clean build artifacts
clean:
	rm -f toolkitbox
	go clean

# Install binary to PATH
install: build
	cp toolkitbox ~/go/bin/toolkitbox

# Dev with auto-reload (requires air)
dev:
	air

# Build for all platforms
build-all:
	GOOS=darwin GOARCH=arm64 go build -o toolkitbox-darwin-arm64 .
	GOOS=darwin GOARCH=amd64 go build -o toolkitbox-darwin-amd64 .
	GOOS=linux GOARCH=arm64 go build -o toolkitbox-linux-arm64 .
	GOOS=linux GOARCH=amd64 go build -o toolkitbox-linux-amd64 .
	GOOS=windows GOARCH=amd64 go build -o toolkitbox-windows-amd64.exe .
	GOOS=windows GOARCH=arm64 go build -o toolkitbox-windows-arm64.exe .
	@echo "Built binaries:"
	@ls -lh toolkitbox-*

# Count lines of code
loc:
	@find . -name '*.go' -not -path './.git/*' | xargs wc -l | tail -1