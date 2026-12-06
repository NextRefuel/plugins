#!/bin/sh
# Lançador do NextRefuel: roda o núcleo (nextrefuel-core) deste sistema e repassa os argumentos.
#
# O núcleo não vem no plugin (o diretório de plugins recusa arquivos grandes). Na primeira
# vez, o lançador baixa do GitHub Release da versão gravada em core.lock o binário deste
# sistema, confere o SHA-256 com o que o core.lock traz e guarda em
# ~/.nextrefuel/core/<versão>/ (a mesma pasta do núcleo: NEXTREFUEL_HOME, ou %USERPROFILE%
# no Windows). Sem rede, sem binário para o sistema ou com hash diferente, sai calado com
# código 0 (o gancho nunca atrapalha a CLI) e tenta de novo numa próxima vez.
#
# Conferir 7 MB a cada gancho seria lento demais no Git Bash; por isso o hash é conferido
# uma vez, depois do download, e anotado em nextrefuel-core.ok ("<sha256> <bytes>"; o
# run.cmd, que divide a pasta com este lançador, acrescenta a data). Se a anotação falta,
# traz outro hash ou é mais antiga que o binário (binário mexido depois), o lançador
# confere de novo. A anotação não protege contra quem já escreve na pasta do
# usuário: essa pessoa também poderia trocar o próprio plugin. Ela evita, sim, rodar um
# download pela metade ou corrompido.
#
# No Windows o caminho comum (núcleo já baixado e conferido) não abre subprocessos: cada um
# custa ~60 ms no Git Bash, e o gancho roda a cada resposta.
case "$0" in */*) dir=${0%/*} ;; *) dir=. ;; esac
if [ "${OS:-}" = Windows_NT ]; then
  case "${PROCESSOR_ARCHITEW6432:-$PROCESSOR_ARCHITECTURE}" in
    ARM64) target=windows-arm64 ;;
    *) target=windows-amd64 ;;
  esac
  exe=.exe
  # O núcleo usa %USERPROFILE% (os.UserHomeDir); o $HOME do Git Bash pode ser outro.
  home=${NEXTREFUEL_HOME:-${USERPROFILE:-$HOME}/.nextrefuel}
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
  target=$os-$arch
  exe=
  [ -n "${NEXTREFUEL_HOME:-}${HOME:-}" ] || exit 0
  home=${NEXTREFUEL_HOME:-$HOME/.nextrefuel}
fi

# core.lock: "version <versão>" e uma linha "<sha256>  <arquivo>" por sistema.
asset=nextrefuel-core-$target$exe
version=
want=
[ -f "$dir/core.lock" ] || exit 0
while read -r a b _; do
  case $a in
    version) version=$b ;;
    *) [ "$b" = "$asset" ] && want=$a ;;
  esac
done < "$dir/core.lock"
case $version in ''|*[!0-9A-Za-z.+-]*) exit 0 ;; esac
case $want in *[!0-9a-f]*) exit 0 ;; esac
[ ${#want} -eq 64 ] || exit 0

cache=$home/core/$version
bin=$cache/nextrefuel-core$exe
ok=$bin.ok

# ready: o binário existe, foi conferido com este hash e não mudou desde então.
ready() {
  [ -f "$ok" ] && [ -f "$bin" ] && [ ! "$bin" -nt "$ok" ] || return 1
  have=
  read -r have _ < "$ok" || :
  [ "$have" = "$want" ]
}

if ready; then
  [ "${1:-}" = __fetch ] && exit 0
  exec "$bin" "$@"
fi

# ---------- daqui para baixo, só na primeira vez (ou depois de uma falha) ----------

now() { date +%s; }

log() {
  mkdir -p "$home/log" 2>/dev/null || return 0
  f=$home/log/launcher.log
  if [ -f "$f" ] && [ "$(wc -c < "$f")" -gt 65536 ]; then mv -f "$f" "$f.1"; fi
  printf '%s run.sh: %s\n' "$(date +%Y-%m-%dT%H:%M:%S%z)" "$*" >> "$f" 2>/dev/null || :
}

# sha: SHA-256 de um arquivo em $h (vazio se não houver sha256sum nem shasum). Lê pela
# entrada padrão: com caminho do Windows, o sha256sum escapa as barras na saída.
sha() {
  h=
  if command -v sha256sum >/dev/null 2>&1; then
    h=$(sha256sum < "$1")
  elif command -v shasum >/dev/null 2>&1; then
    h=$(shasum -a 256 < "$1")
  fi
  h=${h%% *}
}

# mark: anota que o binário foi conferido. Grava ao lado e troca de nome: a anotação
# nunca fica pela metade.
mark() {
  size=$(wc -c < "$bin") || return 1
  printf '%s %s\n' "$want" $((size)) > "$ok.$$" && mv -f "$ok.$$" "$ok"
}

fail() {
  log "$*"
  now > "$cache/.retry" 2>/dev/null || :
  return 1
}

# throttled: um gancho não tenta baixar de novo menos de 5 minutos depois de uma falha.
throttled() {
  [ -f "$cache/.retry" ] || return 1
  last=
  read -r last _ < "$cache/.retry" || :
  case $last in ''|*[!0-9]*) return 1 ;; esac
  [ $(($(now) - last)) -lt 300 ]
}

# fetch: baixa, confere e instala o binário. Devolve 0 se ficou pronto, 1 se falhou e 2 se
# outro lançador já está baixando. A trava é um arquivo criado com noclobber (O_EXCL), com
# a hora de criação e o processo dono; é de um download que morreu se o processo não existe
# mais ou se tem mais de 3 minutos (o curl desiste em 2).
lock=$cache/.sh.lock
fetch() {
  mkdir -p "$cache" 2>/dev/null || { log "não foi possível criar $cache"; return 1; }
  t=$(now)
  if ! (set -C; printf '%s %s\n' "$t" "$$" > "$lock") 2>/dev/null; then
    l= p=
    read -r l p _ < "$lock" 2>/dev/null || :
    case $l in ''|*[!0-9]*) l=0 ;; esac
    case $p in *[!0-9]*) p= ;; esac
    if [ $((t - l)) -le 180 ] && [ -n "$p" ] && kill -0 "$p" 2>/dev/null; then
      return 2
    fi
    rm -f "$lock"
    (set -C; printf '%s %s\n' "$t" "$$" > "$lock") 2>/dev/null || return 2
  fi
  rc=0
  fetch_locked || rc=$?
  rm -f "$lock"
  return $rc
}

fetch_locked() {
  ready && return 0
  # Binário sem anotação válida (por exemplo, o download terminou mas a anotação não foi
  # gravada): confere uma vez em vez de baixar de novo.
  if [ -f "$bin" ]; then
    sha "$bin"
    if [ "$h" = "$want" ]; then
      mark && return 0
    fi
    rm -f "$bin" "$ok"
  fi
  command -v curl >/dev/null 2>&1 || { fail "curl não encontrado"; return 1; }
  url=https://github.com/NextRefuel/plugins/releases/download/v$version/$asset
  part=$cache/.download-sh.part
  # --disable (primeiro argumento) ignora o .curlrc da pessoa. Só HTTPS, inclusive nos
  # redirecionamentos (o GitHub redireciona para outro domínio). --continue-at - continua um
  # download que parou no meio (processo morto, tempo esgotado); o hash, no fim, confere o
  # arquivo inteiro.
  err=$(curl --disable --fail --location --proto =https --proto-redir =https --silent --show-error \
    --connect-timeout 15 --max-time 120 --continue-at - --output "$part" "$url" 2>&1)
  code=$?
  if [ $code -eq 28 ]; then
    # Tempo esgotado: o pedaço baixado fica e a próxima vez continua. Não conta como falha.
    log "download de $asset $version incompleto; continua na próxima vez"
    return 1
  fi
  if [ $code -ne 0 ]; then
    fail "download de $asset $version falhou: $err"
    return 1
  fi
  sha "$part"
  if [ "$h" != "$want" ]; then
    rm -f "$part"
    fail "SHA-256 de $asset $version não confere com core.lock (veio ${h:-nada})"
    return 1
  fi
  chmod +x "$part" && mv -f "$part" "$bin" && mark || { fail "não foi possível instalar $bin"; return 1; }
  rm -f "$cache/.retry"
  log "núcleo $version ($target) baixado e conferido"
}

# wait_ready: espera até $1 segundos o binário ficar pronto (download em outro processo).
# Para antes se o download acabou (a trava sumiu) sem deixar o binário pronto.
wait_ready() {
  i=0
  while [ $i -lt "$1" ]; do
    sleep 1
    ready && return 0
    [ -f "$lock" ] || { ready; return; }
    i=$((i + 1))
  done
  return 1
}

case ${1:-} in
  __fetch)
    # O download à parte que um gancho abriu (abaixo).
    trap '' HUP
    fetch
    exit 0 ;;
  hook)
    # Gancho: o prazo é curto (5 a 10 s) e um download lento estouraria. Baixa num
    # processo à parte, desligado da saída do gancho, e espera até 3 s; se não ficou
    # pronto, sai calado e um gancho seguinte já encontra o binário.
    throttled && exit 0
    sh "$0" __fetch < /dev/null > /dev/null 2>&1 &
    wait_ready 3 && exec "$bin" "$@"
    exit 0 ;;
esac

# Comando pedido pela pessoa (init, phones, version...): pode esperar o download.
fetch
[ $? -eq 2 ] && wait_ready 130
ready && exec "$bin" "$@"
echo "NextRefuel could not finish setting up on this computer. Check the internet connection and try again in a moment." >&2
exit 0
