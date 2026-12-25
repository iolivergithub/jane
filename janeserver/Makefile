# SPDX-FileCopyrightText: (C) 2026 Ian Oliver
# SPDX-License-Identifier: BSD-3-Clause-Clear

# Builds janeserver for one target. CGO is off, so any target builds on any host.
#
#   make                              linux/amd64, next to the source
#   make ARCH=arm64                   another architecture
#   make ARCH=arm GOARM=5             32-bit ARM: GOARM 5 (no FPU), 6 or 7
#   make OS=windows                   Windows amd64 (janeserver.exe)
#   make VERSION=1.5.6 OUT=dist/x     version string and output directory
#
# Linux binaries are statically linked (no -buildmode=pie, #174) and stripped
# by the linker; see the architecture table in docs/compiling.md. etc/debbuild/debbuild.sh runs
# "make libs" once and then "make binary" for each target.

GO      ?= go
OS      ?= linux
ARCH    ?= amd64
GOARM   ?=
VERSION ?=
OUT     ?= .

BINARY_NAME = janeserver
EXE := $(if $(filter windows,$(OS)),.exe,)
BUILD_DATE := $(shell date)

# No -buildmode=pie (#174): with cgo off, Go links a PIE as a "dynamically
# linked" executable whose interpreter is glibc's loader (e.g.
# /lib/ld-linux-aarch64.so.1), so it would not start where that is missing
# (musl, BusyBox, minimal containers). Without it every Linux binary is static.
# Windows executables are PIE by default.

# stripped by the linker (-s -w): the strip command cannot handle binaries
# for other architectures. Targets where -s -w does not work go here.
NOSTRIP_TARGETS :=
STRIP := $(if $(filter $(OS)/$(ARCH),$(NOSTRIP_TARGETS)),,-s -w)

LDFLAGS := $(STRIP) -X 'main.BUILD=$(BUILD_DATE)'$(if $(VERSION), -X 'main.VERSION=$(VERSION)',)

.PHONY: build binary libs fmt vet run clean

build: libs fmt binary

binary:
	mkdir -p $(OUT)
	CGO_ENABLED=0 GOOS=$(OS) GOARCH=$(ARCH) GOARM=$(GOARM) $(GO) build -ldflags="$(LDFLAGS)" -o $(OUT)/$(BINARY_NAME)$(EXE)
	ls -l $(OUT)/$(BINARY_NAME)$(EXE)

fmt:
	$(GO) fmt ./...

vet:
	$(GO) vet -composites=false ./...

libs:
#	go get -u   # not part of a build: upgrade dependencies deliberately, test, then commit go.mod/go.sum
	$(GO) mod tidy -v
	$(GO) mod verify

run:
	./$(BINARY_NAME)

clean:
	$(GO) clean
	rm -f $(BINARY_NAME) $(BINARY_NAME).exe
