@echo off
setlocal
if not exist "%~dp0resources\keys\operator.pub" (
  echo Run Setup on the controller first, then copy the prepared usb folder.
  pause
  exit /b 1
)
"%~dp0Windows-x64\ssh-any.exe"
if errorlevel 1 (
  pause
  exit /b 1
)
