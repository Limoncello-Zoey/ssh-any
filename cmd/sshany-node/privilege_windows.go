package main

import (
	"syscall"
	"unsafe"
)

func elevated() (bool, error) {
	token, err := syscall.OpenCurrentProcessToken()
	if err != nil {
		return false, err
	}
	defer token.Close()
	var value uint32 // TOKEN_ELEVATION contains one DWORD and requires its alignment.
	var size uint32
	err = syscall.GetTokenInformation(token, syscall.TokenElevation, (*byte)(unsafe.Pointer(&value)), 4, &size)
	return value != 0, err
}
