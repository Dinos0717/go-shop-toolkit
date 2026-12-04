@echo off
REM Windows 一键构建脚本
REM
REM 用法：
REM   build.bat              只构建当前平台
REM   build.bat all          构建所有平台

setlocal

cd /d "%~dp0"

set BINARY=spider
if "%VERSION%"=="" set VERSION=1.0.0
if "%COMMIT%"=="" set COMMIT=none
if "%DATE%"=="" set DATE=%DATE% %TIME%
set LDFLAGS=-s -w -X main.version=%VERSION% -X main.commit=%COMMIT% -X main.date=%DATE%
set DIST=dist

if not exist "%DIST%" mkdir "%DIST%"

if "%1"=="all" (
    call :build windows amd64 .exe
    call :build windows arm64 .exe
    call :build linux amd64 ""
    call :build linux arm64 ""
    call :build darwin amd64 ""
    call :build darwin arm64 ""
    goto :done
)

if "%1"=="" (
    for /f "tokens=3" %%a in ('go env GOOS') do set OS=%%a
    for /f "tokens=3" %%a in ('go env GOARCH') do set ARCH=%%a
    if "%OS%"=="windows" (
        call :build windows %ARCH% .exe
    ) else (
        call :build %OS% %ARCH% ""
    )
    goto :done
)

echo 未知参数: %1
exit /b 2

:build
echo 构建 %1/%2 ...
set STAGE=%DIST%\.stage\%BINARY%-%1-%2
if exist "%STAGE%" rmdir /s /q "%STAGE%"
mkdir "%STAGE%\configs"

setenv GOOS=%1
setenv GOARCH=%2
setenv CGO_ENABLED=0
go build -trimpath -ldflags "%LDFLAGS%" -o "%STAGE%\%BINARY%%3" ./cmd/spider
if errorlevel 1 goto :fail

copy configs\example.yaml "%STAGE%\configs\" >nul
copy configs\shein.yaml "%STAGE%\configs\" >nul
copy README.md "%STAGE%\" >nul

pushd "%STAGE%"
go run ..\..\cmd\packager "%CD%\%DIST%\%BINARY%-%1-%2.zip" "." "%BINARY%%3" "README.md" "configs\example.yaml" "configs\shein.yaml"
popd

rmdir /s /q "%STAGE%"
echo   -> %DIST%\%BINARY%-%1-%2.zip
exit /b 0

:fail
echo 构建失败: %1/%2
exit /b 1

:done
echo.
echo 完成。产物在 %DIST% 目录
endlocal
