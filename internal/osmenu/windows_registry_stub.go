//go:build !windows

package osmenu

func windowsCurrentStatus() Status { return Status{} }

func windowsInstall() error { return nil }

func windowsUninstall() error { return nil }

func windowsEnsureInstalled() error { return nil }
