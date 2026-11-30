#!/bin/sh
# SPDX-License-Identifier: EPL-2.0
#
# Build the language server into server/<platform>-<arch>/, where the extension
# looks for it. The folder is named as Node names platforms (process.platform
# and process.arch). Anything already in server/ is removed first, so a package
# holds the server for one platform only.
#
#   scripts/build-server.sh                  this machine
#   scripts/build-server.sh linux arm64      a Go GOOS and GOARCH
set -eu

root=$(cd "$(dirname "$0")/../../.." && pwd)
goos=${1:-$(go env GOOS)}
goarch=${2:-$(go env GOARCH)}

case $goos in
  windows) platform=win32; exe=sysml-lsp.exe ;;
  *) platform=$goos; exe=sysml-lsp ;;
esac
case $goarch in
  amd64) arch=x64 ;;
  *) arch=$goarch ;;
esac

server="$(cd "$(dirname "$0")/.." && pwd)/server"
out="$server/$platform-$arch"
rm -rf "$server"
mkdir -p "$out"
(cd "$root" && CGO_ENABLED=0 GOOS=$goos GOARCH=$goarch go build -trimpath -ldflags "-s -w" -o "$out/$exe" ./cmd/sysml-lsp)
echo "$out/$exe"
