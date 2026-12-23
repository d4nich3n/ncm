@echo off
cd /d "%~dp0"
if not exist config.json (
  echo Run Setup-NCM.cmd first.
  pause
  exit /b 1
)
ncm.exe -config "%~dp0config.json"
if errorlevel 1 echo NCM stopped with an error. Review the message above.
pause
