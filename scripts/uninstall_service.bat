@echo off
setlocal
title Uninstall Go File Server

set "EXE=C:\Program Files\GoFileService\file_server.exe"
set "SVC=GoFileServer"

net session >nul 2>&1
if errorlevel 1 goto elevate
goto admin

:elevate
echo Requesting administrator privileges, please click "Yes" on the UAC prompt...
powershell -NoProfile -ExecutionPolicy Bypass -Command "Start-Process -FilePath '%~f0' -Verb RunAs"
goto end

:admin
echo ============================================================
echo  Uninstalling Windows service: %SVC%
echo ============================================================
if not exist "%EXE%" goto fallback
"%EXE%" uninstall
goto status

:fallback
echo [WARN] Executable not found, fallback to sc delete.
sc stop "%SVC%" >nul 2>&1
sc delete "%SVC%"

:status
echo.
echo ----- Current service status -----
sc query "%SVC%"
echo ----------------------------------
echo.
pause
goto end

:end
endlocal
