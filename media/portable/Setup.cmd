@echo off
setlocal
"%~dp0init-keys\init-Windows-x64.exe"
set "result=%errorlevel%"
if "%result%"=="0" echo Ready. Copy the usb folder to your USB drive.
pause
exit /b %result%
