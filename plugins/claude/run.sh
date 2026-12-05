#!/bin/sh
# Lançador do NextRefuel: escolhe o binário do núcleo deste sistema e repassa os argumentos.
# Sem binário para o sistema, sai calado (o gancho nunca atrapalha a CLI).
# No Windows decide só com variáveis, sem abrir subprocessos: cada um custa ~60 ms no
# Git Bash, e o gancho roda a cada resposta.
case "$0" in */*) dir=${0%/*} ;; *) dir=. ;; esac
if [ "${OS:-}" = Windows_NT ]; then
  case "${PROCESSOR_ARCHITEW6432:-$PROCESSOR_ARCHITECTURE}" in
    ARM64) bin="$dir/bin/windows-arm64/nextrefuel-core.exe" ;;
    *) bin="$dir/bin/windows-amd64/nextrefuel-core.exe" ;;
  esac
else
  case "$(uname -s)" in
    Darwin) os=darwin ;;
    Linux) os=linux ;;
    *) exit 0 ;;
  esac
  case "$(uname -m)" in
    x86_64|amd64) arch=amd64 ;;
    arm64|aarch64) arch=arm64 ;;
    *) exit 0 ;;
  esac
  bin="$dir/bin/$os-$arch/nextrefuel-core"
fi
[ -f "$bin" ] || exit 0
exec "$bin" "$@"
