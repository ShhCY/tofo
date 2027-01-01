#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/.."
mkdir -p release
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"; rm -f tofo_windows_amd64.syso' EXIT
magick -size 256x256 xc:none -fill "#101011" -draw "roundrectangle 0,0 255,255 76,76" -fill none -stroke "#ce9665" -strokewidth 22 -draw "stroke-linejoin round stroke-linecap round bezier 105,92 67,50 21,82 24,132 bezier 24,132 28,196 96,207 128,128 bezier 128,128 160,49 228,64 232,124 bezier 232,124 235,174 189,206 151,164" -define icon:auto-resize=256,64,48,32,24,16 "$tmp/tofo.ico"
go run github.com/akavel/rsrc@v0.10.2 -arch amd64 -ico "$tmp/tofo.ico" -o tofo_windows_amd64.syso
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags="-H windowsgui -s -w" -o release/Tofo.exe .
