#!/usr/bin/env bash
# Copy the contract files this library is built from out of an anypay-spec
# checkout, then regenerate the event types.
#
#   scripts/sync-spec.sh /path/to/anypay-spec "<what was checked out>"
#
# The second argument is free text recorded in SPEC.lock, for example
# "main@abc1234" or "feat/test-vectors@796b923 + feat/server-events@7d50953".
# Never edit the copied files by hand: change anypay-spec and sync again.
set -euo pipefail

src="${1:?usage: sync-spec.sh <anypay-spec checkout> <ref description>}"
ref="${2:?usage: sync-spec.sh <anypay-spec checkout> <ref description>}"
root="$(cd "$(dirname "$0")/.." && pwd)"

test -f "$src/events/registry.yaml" || { echo "not an anypay-spec checkout: $src" >&2; exit 1; }

# Event schemas and the registry are embedded in the events package at runtime.
rm -rf "$root/events/schemas"
mkdir -p "$root/events/schemas"
cp "$src"/events/schemas/*.json "$root/events/schemas/"
cp "$src/events/registry.yaml" "$root/events/schemas/registry.yaml"

# OpenAPI and test vectors are test inputs only.
rm -rf "$root/testdata/spec"
mkdir -p "$root/testdata/spec/openapi" "$root/testdata/spec/events"
cp "$src/openapi/anypay.yaml" "$root/testdata/spec/openapi/"
cp "$src/events/envelope.schema.json" "$root/testdata/spec/events/"
cp -R "$src/vectors" "$root/testdata/spec/vectors"

commit="$(git -C "$src" rev-parse HEAD 2>/dev/null || echo unknown)"
cat > "$root/SPEC.lock" <<EOF
# Contract snapshot this library is built from. Written by scripts/sync-spec.sh.
repository: https://github.com/anypay/anypay-spec
ref: $ref
commit: $commit
synced: $(date -u +%Y-%m-%dT%H:%M:%SZ)
EOF

(cd "$root" && go generate ./events/)
echo "synced anypay-spec ($ref, $commit)"
