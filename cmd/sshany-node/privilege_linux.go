package main

import "os"

func elevated() (bool, error) { return os.Geteuid() == 0, nil }
