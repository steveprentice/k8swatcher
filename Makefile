BINARY := k8swatcher
CMD := ./cmd/k8swatcher
OUT := bin/$(BINARY)

.PHONY: build test install fmt

build:
	@mkdir -p bin
	go build -o $(OUT) $(CMD)

test:
	go test ./...

install:
	go install $(CMD)

fmt:
	gofmt -w cmd internal
