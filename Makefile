BINARY=areyousad
GO=go
LDFLAGS=-s -w

.PHONY: all build run clean tidy fmt vet

all: build

build:
    $(GO) build -ldflags "$(LDFLAGS)" -o $(BINARY) ./...

run: build
    ./$(BINARY) -config config.toml

tidy:
    $(GO) mod tidy

fmt:
    $(GO) fmt ./...

vet:
    $(GO) vet ./...

clean:
    rm -f $(BINARY) areyousad.db