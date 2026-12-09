@echo off
rem Double-click wrapper: bypasses the execution policy for this one script only.
powershell.exe -NoProfile -ExecutionPolicy Bypass -File "%~dp0install.ps1" %*
echo.
pause
