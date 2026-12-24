#!/usr/bin/env sh
# Cross-compile KML Viewer for all supported OS/arch pairs into dist/.
set -eu
cd "$(dirname "$0")/.."
mkdir -p dist

TARGETS="linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64 windows/arm64"
for target in $TARGETS; do
  os=${target%/*}
  arch=${target#*/}
  ext=""
  [ "$os" = "windows" ] && ext=".exe"
  echo "Building $os/$arch..."
  CGO_ENABLED=0 GOOS="$os" GOARCH="$arch" go build -trimpath -ldflags="-s -w" \
    -o "dist/kmlviewer_${os}_${arch}${ext}" .
done

echo "Done. Binaries are in dist/."
