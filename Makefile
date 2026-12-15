# Day-to-day tasks; see ARCHITECTURE.md. The web UI's own targets are in app/web/Makefile.

.PHONY: all
all: vet test build

.PHONY: build
build:
	go build ./...

.PHONY: test
test:
	go test ./... -race -count=1

.PHONY: vet
vet:
	go vet -tags e2e ./...

# Regenerate the routes and the OpenAPI spec of the web API from app/web/services.
.PHONY: generate
generate:
	$(MAKE) -C app/web generate

# Build the web UI into app/web/statics, which is committed.
.PHONY: ui
ui:
	$(MAKE) -C app/web ui

# Type-check and unit-test the web UI.
.PHONY: ui-check
ui-check:
	$(MAKE) -C app/web ui-check

# Build the release of this OS into release/.
.PHONY: release
release:
ifeq ($(OS),Windows_NT)
	tools\build_windows.bat
else ifeq ($(shell uname -s),Darwin)
	./tools/build_darwin.sh
else
	./tools/build_linux.sh
endif
