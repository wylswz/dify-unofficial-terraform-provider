#!/usr/bin/env bash
# Syncs api/openapi.json from upstream langgenius/dify at the commit pinned in
# scripts/dify-commit using Dify's api/dev/generate_swagger_specs.py exporter,
# then regenerates the Go OpenAPI client under internal/difyapi/.
#
# Usage:
#   bash scripts/sync-openapi.sh <path/to/local/dify-repo>
#   bash scripts/sync-openapi.sh --from-file <path/to/openapi-openapi.json>
#
# When given a local Dify repo, scripts/dify-commit is exported via git archive
# into a scratch directory so the caller's checkout is never modified, while
# reusing the repo's Python virtualenv (<dify-repo>/api/.venv/bin/python or uv).
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
PIN_FILE="$REPO_ROOT/scripts/dify-commit"
DIFY_COMMIT="$(tr -d '[:space:]' < "$PIN_FILE")"
OUT_SPEC="$REPO_ROOT/api/openapi.json"

mkdir -p "$(dirname "$OUT_SPEC")"

if [ "${1:-}" = "--from-file" ]; then
	if [ $# -lt 2 ]; then
		echo "usage: $0 --from-file <path/to/openapi-openapi.json>" >&2
		exit 1
	fi
	cp "$2" "$OUT_SPEC"
	echo "==> copied OpenAPI schema from $2 to $OUT_SPEC"
elif [ $# -ge 1 ]; then
	dify_repo="$(cd "$1" && pwd)"
	scratch="$(mktemp -d)"
	trap 'rm -rf "$scratch"' EXIT

	echo "==> extracting api/ at $DIFY_COMMIT from $dify_repo"
	git -C "$dify_repo" archive "$DIFY_COMMIT" api | tar -x -C "$scratch"

	python_bin=""
	if [ -x "$dify_repo/api/.venv/bin/python" ]; then
		python_bin="$dify_repo/api/.venv/bin/python"
	fi

	echo "==> running Dify generate_swagger_specs.py (no DB/Redis required)"
	if [ -n "$python_bin" ]; then
		"$python_bin" "$scratch/api/dev/generate_swagger_specs.py" --output-dir "$scratch/out"
	elif command -v uv >/dev/null 2>&1; then
		uv run --frozen --project "$dify_repo/api" python "$scratch/api/dev/generate_swagger_specs.py" --output-dir "$scratch/out"
	else
		echo "error: neither $dify_repo/api/.venv/bin/python nor uv is available" >&2
		exit 1
	fi

	if [ ! -f "$scratch/out/openapi-openapi.json" ]; then
		echo "error: openapi-openapi.json was not produced by generate_swagger_specs.py" >&2
		exit 1
	fi

	cp "$scratch/out/openapi-openapi.json" "$OUT_SPEC"
	echo "==> synced $OUT_SPEC from Dify commit $DIFY_COMMIT"
else
	echo "usage: $0 <path/to/local/dify-repo> | --from-file <path/to/openapi-openapi.json>" >&2
	exit 1
fi

echo "==> regenerating Go OpenAPI client"
make -C "$REPO_ROOT" generate-client
