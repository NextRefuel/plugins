#!/bin/sh
# Compila o núcleo para os 6 alvos do ADR 0003 e copia para cada plugin.
# Uso: ./build.sh            (todos os alvos)
#      ./build.sh windows/amd64
set -eu
cd "$(dirname "$0")"
version=$(sed -n 's/^var Version = "\(.*\)"/\1/p' core/internal/run/run.go)
targets=${1:-"windows/amd64 windows/arm64 darwin/arm64 darwin/amd64 linux/amd64 linux/arm64"}
for target in $targets; do
  os=${target%/*}; arch=${target#*/}
  ext=""; [ "$os" = windows ] && ext=".exe"
  out="plugins/claude/bin/$os-$arch/nextrefuel-core$ext"
  mkdir -p "$(dirname "$out")"
  CGO_ENABLED=0 GOOS=$os GOARCH=$arch go build -trimpath -ldflags "-s -w -buildid=" -o "$out" ./core/cmd/nextrefuel-core
  printf '%-16s %s bytes\n' "$os-$arch" "$(wc -c < "$out" | tr -d ' ')"
  # O mesmo binário em cada plugin (o Git guarda uma cópia só de arquivos iguais).
  for plugin in plugins/*/; do
    [ "$plugin" = plugins/claude/ ] && continue
    mkdir -p "${plugin}bin/$os-$arch" && cp "$out" "${plugin}bin/$os-$arch/"
  done
done
echo "núcleo $version"
