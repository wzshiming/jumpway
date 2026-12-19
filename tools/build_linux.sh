#!/bin/sh

set -e

mkdir -p release
for ARCH in amd64 arm64; do
	# -s -w strip the symbol table and the DWARF, and -trimpath the paths of this machine: the binary is
	# a quarter smaller, and a panic still prints its file:line, relative to the module.
	CGO_ENABLED=0 GOOS=linux GOARCH=$ARCH go build -trimpath -ldflags="-s -w" -o "release/JumpWay_linux_$ARCH" ./cmd/jumpway
done
