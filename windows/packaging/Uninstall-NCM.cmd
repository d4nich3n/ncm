@echo off
cd /d "%~dp0"
powershell.exe -NoLogo -NoProfile -ExecutionPolicy Bypass -File "%~dp0Uninstall-NCM.ps1"
if errorlevel 1 echo Uninstall failed. Review the message above.
pause
