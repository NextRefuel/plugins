@echo off
rem Lançador do NextRefuel no Windows: escolhe o binário do núcleo e repassa os argumentos.
setlocal
set "arch=amd64"
if /i "%PROCESSOR_ARCHITECTURE%"=="ARM64" set "arch=arm64"
set "bin=%~dp0bin\windows-%arch%\nextrefuel-core.exe"
if not exist "%bin%" exit /b 0
"%bin%" %*
