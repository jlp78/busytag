VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X main.version=$(VERSION)
PLATFORMS := linux/amd64 linux/arm64 linux/arm darwin/amd64 darwin/arm64 windows/amd64 windows/arm64

.PHONY: build test images dist clean

build:
	go build -ldflags "$(LDFLAGS)" -o bin/busytag ./cmd/busytag

test:
	go vet ./...
	go test ./...

images:
	go run ./cmd/busytag render --all -o images/

dist:
	@mkdir -p dist
	@for p in $(PLATFORMS); do \
		os=$${p%/*}; arch=$${p#*/}; ext=; [ $$os = windows ] && ext=.exe; \
		echo "building $$os/$$arch"; \
		CGO_ENABLED=0 GOOS=$$os GOARCH=$$arch go build -ldflags "$(LDFLAGS)" \
			-o dist/busytag-$$os-$$arch$$ext ./cmd/busytag || exit 1; \
	done

clean:
	rm -rf bin dist
