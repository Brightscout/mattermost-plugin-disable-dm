GO ?= go
NPM ?= npm

PLUGIN_ID := com.bitit.member-permissions
PLUGIN_VERSION := $(shell sed -n 's/^    "version": "\(.*\)",/\1/p' plugin.json)
PACKAGE := dist/$(PLUGIN_ID)-$(PLUGIN_VERSION).tar.gz

.PHONY: default all check test server webapp dist integration-test

default: dist

all: check test dist

webapp/node_modules: webapp/package-lock.json
	cd webapp && $(NPM) ci --no-audit --no-fund
	touch $@

# Static checks
check: webapp/node_modules
	gofmt -l server test | (! grep .)
	$(GO) vet ./server/...
	$(GO) vet -tags integration ./test/...
	cd webapp && $(NPM) run check-types

# Unit tests
test: webapp/node_modules
	$(GO) test -count=1 -coverpkg=./server/... ./server/...
	cd webapp && $(NPM) test

server:
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 $(GO) build -trimpath -ldflags '-s -w' -o server/dist/plugin-linux-amd64 ./server

webapp: webapp/node_modules
	cd webapp && $(NPM) run build

# Installable package
dist: server webapp
	mkdir -p dist
	tar --owner=0 --group=0 --numeric-owner --transform 's,^,$(PLUGIN_ID)/,' -czf $(PACKAGE) \
		plugin.json LICENSE assets server/dist/plugin-linux-amd64 webapp/dist/main.js
	@echo Built $(PACKAGE)

# Tests against a throwaway Mattermost server. See test/README.md.
integration-test: dist
	PLUGIN_PACKAGE=$(CURDIR)/$(PACKAGE) $(GO) test -count=1 -tags integration ./test/integration/...
