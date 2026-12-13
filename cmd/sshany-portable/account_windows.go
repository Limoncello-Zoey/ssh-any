package main

import "golang.org/x/sys/windows"

func verifyAccount() error {
	if windows.GetCurrentProcessToken().IsElevated() {
		return errElevated
	}
	return nil
}
