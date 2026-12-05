#!/bin/sh
# Compila o núcleo para os 6 alvos do ADR 0003 e copia para cada plugin.
# Uso: ./build.sh            (todos os alvos)
#      ./build.sh windows/amd64
# Compilação reproduzível: o mesmo código e a mesma versão do Go geram os mesmos bytes em
# qualquer máquina (o CI confere). Por isso -trimpath, -buildid= e -buildvcs=false (sem
# este, o Go grava o commit e o "dirty" da pasta, e o binário nunca bateria com o commit
# que o contém). Ao fim, regrava SHA256SUMS com o hash de cada binário do repositório.
set -eu
cd "$(dirname "$0")"
version=$(sed -n 's/^var Version = "\(.*\)"/\1/p' core/internal/run/run.go)
# A versão do Go é a da linha "go" do go.mod; se a local for outra, o Go baixa esta.
# GOTOOLCHAIN já definido na variável tem preferência (o CI usa "local").
goversion=$(sed -n 's/^go \([0-9.]*\)$/\1/p' go.mod)
GOTOOLCHAIN=${GOTOOLCHAIN:-go$goversion}
export GOTOOLCHAIN
if [ "$(go env GOVERSION)" != "go$goversion" ]; then
  echo "build.sh: Go $(go env GOVERSION), mas o go.mod pede go$goversion: os binários não vão bater com os do repositório" >&2
fi
targets=${1:-"windows/amd64 windows/arm64 darwin/arm64 darwin/amd64 linux/amd64 linux/arm64"}
for target in $targets; do
  os=${target%/*}; arch=${target#*/}
  ext=""; [ "$os" = windows ] && ext=".exe"
  out="plugins/claude/bin/$os-$arch/nextrefuel-core$ext"
  mkdir -p "$(dirname "$out")"
  CGO_ENABLED=0 GOOS=$os GOARCH=$arch go build -trimpath -buildvcs=false -ldflags "-s -w -buildid=" -o "$out" ./core/cmd/nextrefuel-core
  printf '%-16s %s bytes\n' "$os-$arch" "$(wc -c < "$out" | tr -d ' ')"
  # O mesmo binário em cada plugin (o Git guarda uma cópia só de arquivos iguais).
  for plugin in plugins/*/; do
    [ "$plugin" = plugins/claude/ ] && continue
    mkdir -p "${plugin}bin/$os-$arch" && cp "$out" "${plugin}bin/$os-$arch/"
  done
done
# SHA256SUMS: uma linha por binário, no formato do `sha256sum -c` (hash, dois espaços,
# caminho a partir da raiz do repositório), em ordem fixa.
if command -v sha256sum >/dev/null 2>&1; then
  sha() { sha256sum "$1" | cut -d ' ' -f 1; }
else
  sha() { shasum -a 256 "$1" | cut -d ' ' -f 1; }
fi
for f in plugins/*/bin/*/nextrefuel-core*; do
  printf '%s  %s\n' "$(sha "$f")" "$f"
done | LC_ALL=C sort -k 2 > SHA256SUMS
echo "núcleo $version"
