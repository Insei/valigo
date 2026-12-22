#!/usr/bin/env bash
# Build the interactive GoValidBench page and keep measurements of every version.
# Usage: scripts/bench-site.sh [--latest] [--refresh]
# --latest adds the latest release of every library before measuring missing versions.
# Without --refresh only new, missing or outdated versions are measured. VALIGO_VERSION always
# remeasures its local replacement, even when the same version already has cached results.
# GO_VERSION selects an exact Go release (default 1.27.0). GOVALIDBENCH_SOURCE and
# GOVALIDBENCH_REF select the adapter sources while the valigo adapter is reviewed upstream.
# VALIGO_VERSION additionally measures valigo from this checkout under that release version.
set -euo pipefail

root=$(cd "$(dirname "$0")/.." && pwd)
goVersion=${GO_VERSION:-1.27.0}
source=${GOVALIDBENCH_SOURCE:-https://github.com/Insei/govalidbench.git}
ref=${GOVALIDBENCH_REF:-feat/valigo-prerelease}
latest=0
refresh=0
for arg in "$@"; do
	case $arg in
		--latest) latest=1 ;;
		--refresh) refresh=1 ;;
		*) echo "usage: $0 [--latest] [--refresh]" >&2; exit 2 ;;
	esac
done

retry() {
	local attempt
	for attempt in 1 2 3 4 5; do
		if "$@"; then
			return 0
		fi
		if [ "$attempt" = 5 ]; then
			return 1
		fi
		echo "Attempt $attempt failed; retrying in $((attempt * 2))s" >&2
		sleep "$((attempt * 2))"
	done
}

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

git clone --depth 1 --branch "$ref" "$source" "$work/govalidbench"
results="$work/govalidbench/benchmarks/results"
mkdir -p "$results"
if [ -d "$root/benchmarks/results" ]; then
	cp -a "$root/benchmarks/results/." "$results/"
fi

cd "$work/govalidbench"
npm ci

if [ "$latest" = 1 ]; then
	for library in $(node -p 'require("./benchmarks/suite.json").libraries.filter(name => name !== "zod").join(" ")'); do
		module=$(node -p 'require("./benchmarks/testdata/"+process.argv[1]+"/library.json").module' "$library")
		version=$(retry timeout 30 go list -m -f '{{.Version}}' "$module@latest")
		node --input-type=module - "$library" "$version" <<'NODE'
import fs from 'node:fs'
const [library, version] = process.argv.slice(2)
const file = `benchmarks/testdata/${library}/library.json`
const data = JSON.parse(fs.readFileSync(file, 'utf8'))
if (!data.versions.includes(version)) {
  data.versions.push(version)
  fs.writeFileSync(file, JSON.stringify(data, null, 2) + '\n')
  console.log(`Added ${library} ${version}`)
}
NODE
	done
	npm update zod
fi

retry timeout 180 go run ./cmd/bench --go "$goVersion" --check

refreshArgs=()
if [ "$refresh" = 1 ]; then
	refreshArgs=(--refresh)
fi
go run ./cmd/bench --go "$goVersion" "${refreshArgs[@]}" 2>&1 | tee "$work/measure.log"
if [ -n "${VALIGO_VERSION:-}" ]; then
	node --input-type=module - "$VALIGO_VERSION" <<'NODE'
import fs from 'node:fs'
const version = process.argv[2]
const file = 'benchmarks/testdata/valigo/library.json'
const data = JSON.parse(fs.readFileSync(file, 'utf8'))
if (!data.versions.includes(version)) {
  data.versions.push(version)
  fs.writeFileSync(file, JSON.stringify(data, null, 2) + '\n')
}
NODE
	go run ./cmd/bench --go "$goVersion" --library valigo --version "$VALIGO_VERSION" \
		--replace "github.com/insei/valigo=$root" --refresh 2>&1 | tee "$work/measure-valigo.log"
fi
environment=$(awk '/^Environment / { print $2; exit }' "$work/measure.log")
if [ -z "$environment" ]; then
	echo "benchmark environment was not reported" >&2
	exit 1
fi
go run ./cmd/bench --go "$goVersion" --local --export dist/results.json
node site/build.js

mkdir -p "$root/docs/benchmarks"
cp dist/index.html "$root/docs/benchmarks/index.html"
cp dist/results.json "$root/docs/benchmarks/results.json"

mkdir -p "$root/benchmarks/results/$environment"
cp -a "$results/$environment/." "$root/benchmarks/results/$environment/"
for dir in "$results"/*; do
	if [ -d "$dir/zod" ]; then
		name=$(basename "$dir")
		mkdir -p "$root/benchmarks/results/$name/zod"
		cp -a "$dir/zod/." "$root/benchmarks/results/$name/zod/"
	fi
done

echo "Updated docs/benchmarks and the versioned measurements in benchmarks/results"
