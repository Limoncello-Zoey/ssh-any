package main

import "os"

func verifyAccount() error {
	if os.Geteuid() == 0 {
		return errElevated
	}
	return nil
}
