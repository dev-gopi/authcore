#!/usr/bin/env bash
set -euo pipefail

PROJECT_ROOT="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$PROJECT_ROOT"

EXPECTED_GO="$(tr -d '[:space:]' < .go-version)"
if [[ ! "$EXPECTED_GO" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
    echo "ERROR: Invalid Go version in .go-version." >&2
    exit 1
fi
ACTUAL_GO="$(go env GOVERSION)"
if [[ "$ACTUAL_GO" != "go${EXPECTED_GO}" ]]; then
    echo "ERROR: AuthCore requires Go ${EXPECTED_GO}; found ${ACTUAL_GO}." >&2
    exit 1
fi

TARGET_OS="${GOOS:-linux}"
TARGET_ARCH="${GOARCH:-amd64}"
OUTPUT="${OUTPUT:-dist/authcore-api-${TARGET_OS}-${TARGET_ARCH}}"

mkdir -p "$(dirname -- "$OUTPUT")"
CGO_ENABLED=0 GOOS="$TARGET_OS" GOARCH="$TARGET_ARCH" \
    go build \
      -trimpath \
      -buildvcs=true \
      -ldflags='-buildid=' \
      -o "$OUTPUT" \
      ./cmd/authcore-api

sha256sum "$OUTPUT"
echo "PASS: reproducible-build flags applied for ${TARGET_OS}/${TARGET_ARCH}."
echo "Note: compare hashes from two clean checkouts of the same commit and toolchain to establish reproducibility."
