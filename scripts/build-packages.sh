#!/bin/sh
# Build the Debian packages and their checksums into dist/.
# Usage: VERSION=1.2.3 sh scripts/build-packages.sh
set -eu

: "${VERSION:?set VERSION, for example 0.1.0}"

for arch in amd64 arm64; do
    CGO_ENABLED=0 GOOS=linux GOARCH="$arch" go build -trimpath \
        -ldflags "-s -w -X main.version=$VERSION" \
        -o "dist/hostvigil-agent-linux-$arch" ./cmd/hostvigil-agent
    ARCH="$arch" go run github.com/goreleaser/nfpm/v2/cmd/nfpm@v2.41.0 \
        package --packager deb --target dist/
done

(cd dist && sha256sum -- *.deb > SHA256SUMS)
