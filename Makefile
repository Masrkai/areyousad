BINARY=areyousad
GO=go
LDFLAGS=-s -w

.PHONY: all build run clean tidy fmt vet test

all: build

build:
	$(GO) build -ldflags "$(LDFLAGS)" -o $(BINARY) ./cmd/areyousad

run: build
	./$(BINARY) -config config.toml

tidy:
	$(GO) mod tidy

fmt:
	$(GO) fmt ./...

vet:
	$(GO) vet ./...

test:
	$(GO) test ./...

clean:
	rm -f $(BINARY) areyousad.db cover.out