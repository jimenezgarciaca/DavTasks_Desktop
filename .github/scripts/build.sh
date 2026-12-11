#!/usr/bin/env bash
# Compila el binario de una plataforma en dist/. Uso: build.sh linux-amd64|windows-amd64
set -euo pipefail

target="${1:?falta la plataforma}"
version="$(tr -d '[:space:]' < VERSION)"
commit="$(git rev-parse HEAD)"
pkg="github.com/jimenezgarciaca/DavTasks_Desktop/internal/appinfo"
ldflags="-w -s -X ${pkg}.Version=${version} -X ${pkg}.Commit=${commit}"

mkdir -p dist
case "$target" in
  linux-amd64)
    go build -trimpath -buildvcs=false -tags desktop,production,webkit2_41 \
      -ldflags "$ldflags" -o dist/davtasks-desktop-linux-amd64 .
    ;;
  windows-amd64)
    # Icono, datos de versión y manifiesto (DPI y controles comunes) del .exe.
    go run github.com/tc-hib/go-winres@v0.3.3 simply --arch amd64 --manifest gui \
      --icon build/appicon.png --product-name "DavTasks Desktop" \
      --file-description "DavTasks Desktop" \
      --product-version "$version" --file-version "$version"
    go build -trimpath -buildvcs=false -tags desktop,production \
      -ldflags "$ldflags -H windowsgui" -o dist/davtasks-desktop-windows-amd64.exe .
    ;;
  *)
    echo "Plataforma desconocida: $target" >&2
    exit 1
    ;;
esac
