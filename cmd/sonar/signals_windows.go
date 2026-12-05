//go:build windows

package main

import (
	"os"
	"os/signal"
	"syscall"
)

func notifyDaemonSignals(ch chan<- os.Signal) {
	signal.Notify(ch, os.Interrupt, syscall.SIGTERM)
}

func isReloadSignal(os.Signal) bool {
	return false
}
