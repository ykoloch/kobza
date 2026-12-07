# make install: build Kobza and put it on the PATH as kobza and kz.
PREFIX ?= $(HOME)/.local
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)

.PHONY: build install uninstall

build:
	go build -trimpath -ldflags "-s -w -X main.version=$(VERSION)" -o kobza .

install: build
	install -d $(PREFIX)/bin
	install -m 755 kobza $(PREFIX)/bin/kobza
	ln -sf kobza $(PREFIX)/bin/kz

uninstall:
	rm -f $(PREFIX)/bin/kobza $(PREFIX)/bin/kz
