BINARY := kmlviewer
PKG := .

.PHONY: build test vet clean cross

build:
	go build -o $(BINARY) $(PKG)

test:
	go vet ./...
	go test ./...

clean:
	rm -rf $(BINARY) dist

# Cross-compile a single static binary (CGO_ENABLED=0, no external dependencies).
# Usage: make cross GOOS=windows GOARCH=amd64
cross:
	CGO_ENABLED=0 GOOS=$(or $(GOOS),$(shell go env GOOS)) GOARCH=$(or $(GOARCH),$(shell go env GOARCH)) \
		go build -trimpath -ldflags="-s -w" -o dist/$(BINARY)_$(or $(GOOS),$(shell go env GOOS))_$(or $(GOARCH),$(shell go env GOARCH))$(if $(filter windows,$(GOOS)),.exe,) $(PKG)
