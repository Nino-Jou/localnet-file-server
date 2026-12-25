@echo off
setlocal
title Uninstall Go File Server (Scheduled Task)

set "TASK=GoFileServer"

net session >nul 2>&1
if errorlevel 1 goto elevate
goto admin

:elevate
echo Requesting administrator privileges, please click "Yes" on the UAC prompt...
powershell -NoProfile -ExecutionPolicy Bypass -Command "Start-Process -FilePath '%~f0' -Verb RunAs"
goto end

:admin
echo Stopping and removing scheduled task "%TASK%" ...
schtasks /End /TN "%TASK%" >nul 2>&1
schtasks /Delete /TN "%TASK%" /F
if errorlevel 1 goto notfound
echo [OK] Scheduled task removed.
pause
goto end

:notfound
echo [INFO] Task not found or already removed.
pause
goto end

:end
endlocal
