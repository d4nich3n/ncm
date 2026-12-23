@echo off
cd /d "%~dp0"
powershell.exe -NoLogo -NoProfile -ExecutionPolicy Bypass -File "%~dp0Install-NCM.ps1"
if errorlevel 1 echo Installation failed. Review the message above.
pause
