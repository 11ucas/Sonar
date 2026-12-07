//go:build !darwin || ios

package main

func registerMacOSServices(onSend func(paths []string)) {}
