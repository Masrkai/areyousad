BINARY=areyousad
TUI_BINARY=areyousad-tui
GO=go
LDFLAGS=-s -w

.PHONY: all build build-tui run run-tui clean tidy fmt vet test generate

all: build build-tui

build:
	$(GO) build -ldflags "$(LDFLAGS)" -o $(BINARY) ./cmd/areyousad

build-tui:
	$(GO) build -ldflags "$(LDFLAGS)" -o $(TUI_BINARY) ./cmd/areyousad-tui

run: build
	./$(BINARY) -config config.toml

run-tui: build-tui
	./$(TUI_BINARY) -db monitor.db

tidy:
	$(GO) mod tidy

fmt:
	$(GO) fmt ./...

vet:
	$(GO) vet ./...

test:
	$(GO) test ./...

generate:
	$(GO) generate ./internal/bandwidth/

clean:
	rm -f $(BINARY) $(TUI_BINARY) areyousad.db monitor.db cover.out