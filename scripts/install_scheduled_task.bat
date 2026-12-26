@echo off
setlocal
title Install Go File Server (Scheduled Task)

set "DEPLOY_DIR=C:\Program Files\GoFileService"
set "EXE=%DEPLOY_DIR%\file_server.exe"
set "TASK=GoFileServer"
set "ROOT=%~dp0.."
set "SRC_DIR=%ROOT%\dist\windows-amd64"
if exist "%ROOT%\file_server.exe" set "SRC_DIR=%ROOT%"

net session >nul 2>&1
if errorlevel 1 goto elevate
goto admin

:elevate
echo Requesting administrator privileges, please click "Yes" on the UAC prompt...
powershell -NoProfile -ExecutionPolicy Bypass -Command "Start-Process -FilePath '%~f0' -Verb RunAs"
goto end

:admin
if exist "%SRC_DIR%\file_server.exe" call :deploy
if not exist "%EXE%" goto noexe

echo ============================================================
echo  Creating scheduled task: %TASK%
echo  Executable: %EXE%
echo ============================================================
schtasks /Create /TN "%TASK%" /TR "\"%EXE%\"" /SC ONLOGON /RL HIGHEST /F
if errorlevel 1 goto failed

echo.
echo [OK] Scheduled task created, it will run automatically at logon.
echo Starting it once now...
schtasks /Run /TN "%TASK%"
echo Tip: open http://127.0.0.1:54000/ to use the web UI.
pause
goto end

:deploy
echo Deploying program files to %DEPLOY_DIR% ...
if not exist "%DEPLOY_DIR%" mkdir "%DEPLOY_DIR%"
copy /Y "%SRC_DIR%\file_server.exe" "%EXE%" >nul
if not exist "%DEPLOY_DIR%\config.json" if exist "%SRC_DIR%\config.json" copy /Y "%SRC_DIR%\config.json" "%DEPLOY_DIR%\config.json" >nul
if not exist "%DEPLOY_DIR%\files" mkdir "%DEPLOY_DIR%\files" >nul
if not exist "%DEPLOY_DIR%\data" mkdir "%DEPLOY_DIR%\data" >nul
goto :eof

:noexe
echo [ERROR] Executable not found:
echo         %EXE%
echo Please build first with build.ps1 so dist\windows-amd64\file_server.exe exists.
pause
goto end

:failed
echo [FAIL] Failed to create scheduled task, see message above.
pause
goto end

:end
endlocal
