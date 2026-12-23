#!/usr/bin/env bash
set -euo pipefail

PROJECT_ROOT="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$PROJECT_ROOT"

if ! command -v syft >/dev/null 2>&1; then
    echo "ERROR: Syft is required. Install the pinned version documented in docs/security/supply-chain.md." >&2
    exit 1
fi

VERSION_OUTPUT="$(syft version 2>&1)"
if ! grep -Eq 'Version:[[:space:]]*1\.58\.0([[:space:]]|$)' <<<"$VERSION_OUTPUT"; then
    echo "ERROR: Syft 1.58.0 is required for the local SBOM target." >&2
    printf '%s\n' "$VERSION_OUTPUT" >&2
    exit 1
fi

OUTPUT="${1:-dist/sbom/authcore-source.spdx.json}"
mkdir -p "$(dirname -- "$OUTPUT")"
syft scan dir:. --output spdx-json > "$OUTPUT"
echo "PASS: SPDX JSON SBOM written to $OUTPUT"
