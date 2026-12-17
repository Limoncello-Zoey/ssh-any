@echo off
setlocal
"%~dp0init-keys\init-Windows-x64.exe" -install-skill
set "result=%errorlevel%"
pause
exit /b %result%
