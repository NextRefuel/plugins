#!/bin/sh
# Compila o núcleo para os 6 alvos do ADR 0003 em dist/ e regrava o core.lock de cada plugin.
# Uso: ./build.sh                 (todos os alvos; regrava dist/SHA256SUMS e os core.lock)
#      ./build.sh windows/amd64   (só esse alvo, em dist/; SHA256SUMS e core.lock ficam como estão)
# Os binários não entram no repositório (dist/ é ignorada): o lançador de cada plugin
# (run.sh / run.cmd) baixa o do sistema no GitHub Release da versão e confere o SHA-256 com
# o core.lock do plugin. O Release publica exatamente estes arquivos de dist/, recompilados
# pelo CI a partir da tag e conferidos com os core.lock antes de subir.
# Compilação reproduzível: o mesmo código e a mesma versão do Go geram os mesmos bytes em
# qualquer máquina (o CI confere). Por isso -trimpath, -buildid= e -buildvcs=false (sem
# este, o Go grava o commit e o "dirty" da pasta, e o binário nunca bateria com o commit
# que o contém).
set -eu
cd "$(dirname "$0")"
version=$(sed -n 's/^var Version = "\(.*\)"/\1/p' core/internal/run/run.go)
# A versão do Go é a da linha "go" do go.mod; se a local for outra, o Go baixa esta.
# GOTOOLCHAIN já definido na variável tem preferência (o CI usa "local").
goversion=$(sed -n 's/^go \([0-9.]*\)$/\1/p' go.mod)
GOTOOLCHAIN=${GOTOOLCHAIN:-go$goversion}
export GOTOOLCHAIN
if [ "$(go env GOVERSION)" != "go$goversion" ]; then
  echo "build.sh: Go $(go env GOVERSION), mas o go.mod pede go$goversion: os binários não vão bater com os core.lock" >&2
fi
all="windows/amd64 windows/arm64 darwin/arm64 darwin/amd64 linux/amd64 linux/arm64"
targets=${1:-$all}
mkdir -p dist
for target in $targets; do
  os=${target%/*}; arch=${target#*/}
  ext=""; [ "$os" = windows ] && ext=".exe"
  # O nome é o do arquivo no Release, que o lançador monta da mesma forma.
  out="dist/nextrefuel-core-$os-$arch$ext"
  CGO_ENABLED=0 GOOS=$os GOARCH=$arch go build -trimpath -buildvcs=false -ldflags "-s -w -buildid=" -o "$out" ./core/cmd/nextrefuel-core
  printf '%-16s %s bytes\n' "$os-$arch" "$(wc -c < "$out" | tr -d ' ')"
done
if [ "$targets" != "$all" ]; then
  echo "núcleo $version (SHA256SUMS e core.lock só são regravados com todos os alvos)"
  exit 0
fi
if command -v sha256sum >/dev/null 2>&1; then
  sha() { sha256sum < "$1" | cut -d ' ' -f 1; }
else
  sha() { shasum -a 256 < "$1" | cut -d ' ' -f 1; }
fi
# dist/SHA256SUMS: o arquivo do Release, no formato do `sha256sum -c` (hash, dois espaços,
# nome), em ordem fixa.
for target in $all; do
  os=${target%/*}; arch=${target#*/}
  ext=""; [ "$os" = windows ] && ext=".exe"
  name="nextrefuel-core-$os-$arch$ext"
  printf '%s  %s\n' "$(sha "dist/$name")" "$name"
done | LC_ALL=C sort -k 2 > dist/SHA256SUMS
# core.lock: a versão do núcleo e as mesmas linhas do SHA256SUMS. Igual nos três plugins.
for plugin in plugins/*/; do
  [ -f "${plugin}run.sh" ] || continue
  {
    echo "# Núcleo do NextRefuel: versão e SHA-256 de cada binário do GitHub Release v$version."
    echo "# Gerado por build.sh. O lançador (run.sh / run.cmd) baixa o binário deste sistema e confere o hash."
    echo "version $version"
    cat dist/SHA256SUMS
  } > "${plugin}core.lock"
done
echo "núcleo $version"
