#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/.."
mkdir -p release
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"; rm -f tofo_windows_amd64.syso' EXIT
magick -size 256x256 xc:none -fill "#f97316" -draw "roundrectangle 0,0 255,255 76,76" -fill none -stroke white -strokewidth 22 -draw "stroke-linejoin round stroke-linecap round polyline 51,96 198,96 160,58 polyline 205,160 58,160 96,198" -define icon:auto-resize=256,64,48,32,24,16 "$tmp/tofo.ico"
go run github.com/akavel/rsrc@v0.10.2 -arch amd64 -ico "$tmp/tofo.ico" -o tofo_windows_amd64.syso
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags="-H windowsgui -s -w" -o release/Tofo.exe .
