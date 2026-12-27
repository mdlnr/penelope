#!/bin/sh
# Build from the repository root. Never include a populated OAuth file.
set -eu

version=${1:?supply a version}
out=${2:?supply a new output directory}
case "$version" in
  *[!a-zA-Z0-9._-]*) echo "Invalid version" >&2; exit 1 ;;
esac
mkdir "$out"
out=$(cd "$out" && pwd)
templates=docs/mcp-clients
for os in darwin windows linux; do
  for arch in arm64 amd64; do
    name="penelope-iap-$version-$os-$arch"
    binary=penelope-iap
    if [ "$os" = windows ]; then binary=penelope-iap.exe; fi
    mkdir "$out/$name"
    CGO_ENABLED=0 GOOS="$os" GOARCH="$arch" go build -mod=readonly -trimpath -buildvcs=false \
      -ldflags "-s -w -X main.version=$version" -o "$out/$name/$binary" ./cmd/penelope-iap
    cp LICENSE "$templates/README.md" "$templates/penelope-iap.example.json" \
      "$templates/codex.toml" "$templates/copilot.json" "$templates/opencode.json" "$out/$name/"
    (cd "$out" && zip -q -r "$name.zip" "$name")
  done
done
(cd "$out" && shasum -a 256 ./*.zip > SHA256SUMS && shasum -a 256 -c SHA256SUMS)
