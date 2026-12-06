@echo off
rem Lancador do NextRefuel no Windows: roda o nucleo (nextrefuel-core) e repassa os argumentos.
rem
rem O nucleo nao vem no plugin (o diretorio de plugins recusa arquivos grandes). Na primeira
rem vez, o lancador baixa do GitHub Release da versao gravada em core.lock o binario deste
rem sistema, confere o SHA-256 com o que o core.lock traz e guarda em
rem %USERPROFILE%\.nextrefuel\core\<versao>\ (ou %NEXTREFUEL_HOME%\core\<versao>\, a mesma
rem pasta do nucleo e do run.sh). Sem rede ou com hash diferente, sai calado com codigo 0
rem (o gancho nunca atrapalha a CLI) e tenta de novo numa proxima vez.
rem
rem So cmd: curl.exe e certutil.exe vem no Windows 10 (1803 ou mais novo) e no 11.
rem
rem O hash e conferido uma vez, depois do download, e anotado em nextrefuel-core.exe.ok
rem ("<sha256> <bytes> <data>"). Cada execucao confere so a anotacao, o tamanho e a data do
rem arquivo, sem abrir subprocessos. A anotacao nao protege contra quem ja escreve na pasta
rem do usuario (essa pessoa tambem poderia trocar o proprio plugin); evita, sim, rodar um
rem download pela metade ou corrompido.
setlocal EnableExtensions DisableDelayedExpansion
set "arch=amd64"
if /i "%PROCESSOR_ARCHITECTURE%"=="ARM64" set "arch=arm64"
if /i "%PROCESSOR_ARCHITEW6432%"=="ARM64" set "arch=arm64"
set "asset=nextrefuel-core-windows-%arch%.exe"

rem core.lock: "version <versao>" e uma linha "<sha256>  <arquivo>" por sistema.
set "version="
set "want="
if not exist "%~dp0core.lock" exit /b 0
for /f "usebackq tokens=1,2" %%a in ("%~dp0core.lock") do (
  if "%%a"=="version" set "version=%%b"
  if "%%b"=="%asset%" set "want=%%a"
)
if not defined version exit /b 0
if not defined want exit /b 0

set "home=%USERPROFILE%\.nextrefuel"
if defined NEXTREFUEL_HOME set "home=%NEXTREFUEL_HOME%"
set "cache=%home%\core\%version%"
set "bin=%cache%\nextrefuel-core.exe"

call :ready && goto run
if /i "%~1"=="hook" goto hook

rem Comando pedido pela pessoa (status, version...): pode esperar o download.
call :fetch 120
if errorlevel 2 call :wait 130
call :ready && goto run
>&2 echo NextRefuel could not finish setting up on this computer. Check the internet connection and try again in a moment.
exit /b 0

:run
"%bin%" %*
exit /b

rem Gancho: o prazo e curto (5 a 10 s). Baixa por no maximo 3 s; se nao terminou, sai calado,
rem guarda o pedaco baixado e o gancho seguinte continua de onde parou (curl --continue-at).
rem Nao baixa num processo a parte: o start do cmd passa ao filho a saida do gancho, e a CLI
rem ficaria esperando o download terminar. Depois de uma falha, so tenta de novo a cada 10
rem ganchos (o cmd nao tem como medir minutos sem PowerShell).
:hook
set "n=10"
if exist "%cache%\.retry-count" set /p n=<"%cache%\.retry-count"
set /a n=n+1 >nul 2>nul
if %n% geq 10 goto hookfetch
>"%cache%\.retry-count" echo %n%
exit /b 0
:hookfetch
call :fetch 3
call :ready && goto run
exit /b 0

rem ready: o binario existe, foi conferido com este hash e tem o tamanho e a data anotados.
rem A anotacao do run.sh nao traz a data (o sh nao ve a data no formato do cmd): nesse caso
rem confere o hash uma vez e regrava a anotacao com a data.
:ready
if not exist "%bin%" exit /b 1
if not exist "%bin%.ok" exit /b 1
set "have="
set "size="
set "stamp="
for /f "usebackq tokens=1,2,*" %%a in ("%bin%.ok") do (
  set "have=%%a"
  set "size=%%b"
  set "stamp=%%c"
)
if /i not "%have%"=="%want%" exit /b 1
for %%f in ("%bin%") do (
  if not "%%~zf"=="%size%" exit /b 1
  if not "%%~tf"=="%stamp%" exit /b 1
)
exit /b 0

rem wait: espera ate %1 segundos o binario ficar pronto (download em outro processo). Para
rem antes se ninguem segura a trava (o download acabou sem deixar o binario pronto).
:wait
set /a w=%~1
:waitloop
if %w% leq 0 exit /b 1
"%SystemRoot%\System32\ping.exe" -n 2 127.0.0.1 >nul 2>nul
call :ready && exit /b 0
2>nul ((call ) 9>>"%cache%\.cmd.lock") && goto waitdone
set /a w-=1
goto waitloop
:waitdone
call :ready
exit /b

rem fetch: devolve 0 se o binario ficou pronto, 1 se falhou e 2 se outro processo ja esta
rem baixando. A trava e o arquivo .cmd.lock aberto para escrita durante o download: o
rem Windows nao deixa um segundo processo abri-lo e solta sozinho se o processo morrer.
:fetch
if not exist "%cache%\" mkdir "%cache%" >nul 2>nul
if not exist "%cache%\" goto nodir
set "got="
set "rc=1"
2>nul (call :locked %~1 9>"%cache%\.cmd.lock")
if not defined got exit /b 2
del /q "%cache%\.download-cmd.err" >nul 2>nul
exit /b %rc%
:nodir
call :log "nao foi possivel criar a pasta do nucleo"
exit /b 1

rem locked: %1 e o tempo maximo do download, em segundos.
:locked
set "got=1"
set "maxtime=%~1"
call :ready && goto lockedok
rem Binario sem anotacao valida: confere uma vez em vez de baixar de novo.
if exist "%bin%" call :checkexisting
call :ready && goto lockedok
set "curl=%SystemRoot%\System32\curl.exe"
if not exist "%curl%" set "curl=curl.exe"
set "url=https://github.com/NextRefuel/plugins/releases/download/v%version%/%asset%"
set "part=%cache%\.download-cmd.part"
rem --disable (primeiro argumento) ignora o .curlrc da pessoa. So HTTPS, inclusive nos
rem redirecionamentos (o GitHub redireciona para outro dominio). --continue-at - continua um
rem download que parou no meio; o hash, no fim, confere o arquivo inteiro.
"%curl%" --disable --fail --location --proto =https --proto-redir =https --silent --show-error --connect-timeout 15 --max-time %maxtime% --continue-at - --output "%part%" "%url%" 2>"%cache%\.download-cmd.err"
set "cerr=%errorlevel%"
if "%cerr%"=="28" goto partial
if not "%cerr%"=="0" goto curlfailed
call :hash "%part%"
if /i not "%h%"=="%want%" goto badhash
move /y "%part%" "%bin%" >nul 2>nul || goto movefailed
call :mark
del /q "%cache%\.retry-count" >nul 2>nul
call :log "nucleo %version% (windows-%arch%) baixado e conferido"
:lockedok
set "rc=0"
exit /b 0
:partial
rem Tempo esgotado: o pedaco baixado fica e a proxima vez continua. Nao conta como falha.
call :log "download de %asset% %version% incompleto; continua na proxima vez"
exit /b 1
:curlfailed
set "err="
if exist "%cache%\.download-cmd.err" set /p err=<"%cache%\.download-cmd.err"
if defined err set "err=%err:"=%"
call :fail "download de %asset% %version% falhou: %err%"
exit /b 1
:badhash
del /q "%part%" >nul 2>nul
call :fail "SHA-256 de %asset% %version% nao confere com core.lock (veio %h%)"
exit /b 1
:movefailed
call :fail "nao foi possivel instalar o nucleo"
exit /b 1

:checkexisting
call :hash "%bin%"
if /i "%h%"=="%want%" goto mark
del /q "%bin%" "%bin%.ok" >nul 2>nul
exit /b 0

rem hash: SHA-256 de %1 em h. A segunda linha da saida do certutil e o hash (as outras
rem mudam com o idioma do Windows); versoes antigas separam os bytes com espacos. Entra na
rem pasta e passa so o nome do arquivo: um caminho com espaco, parenteses ou "&" quebraria o
rem comando dentro do for /f.
:hash
set "h="
pushd "%~dp1" || exit /b 0
for /f "skip=1 delims=" %%l in ('%SystemRoot%\System32\certutil.exe -hashfile %~nx1 SHA256') do (
  if not defined h set "h=%%l"
)
popd
if defined h set "h=%h: =%"
exit /b 0

rem mark: anota que o binario foi conferido. Grava ao lado e troca de nome: a anotacao
rem nunca fica pela metade.
:mark
for %%f in ("%bin%") do (
  set "size=%%~zf"
  set "stamp=%%~tf"
)
>"%bin%.ok.tmp" echo %want% %size% %stamp%
move /y "%bin%.ok.tmp" "%bin%.ok" >nul 2>nul
exit /b 0

:fail
call :log "%~1"
>"%cache%\.retry-count" echo 0
exit /b 1

:log
if not exist "%home%\log\" mkdir "%home%\log" >nul 2>nul
set "lf=%home%\log\launcher.log"
if exist "%lf%" for %%f in ("%lf%") do if %%~zf gtr 65536 move /y "%lf%" "%lf%.1" >nul 2>nul
set "msg=%~1"
if defined msg set "msg=%msg:&=+%"
if defined msg set "msg=%msg:<=[%"
if defined msg set "msg=%msg:>=]%"
if defined msg set "msg=%msg:|=/%"
>>"%lf%" echo %date% %time% run.cmd: %msg%
exit /b 0
