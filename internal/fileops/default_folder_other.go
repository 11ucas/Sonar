//go:build (!darwin && !linux && !windows) || ios || android

package fileops

func platformCurrentDefaultFolderStatus() DefaultFolderStatus { return DefaultFolderStatus{} }
func platformSetSonarAsDefaultFolderHandler() error           { return ErrDefaultFolderUnsupported }
func platformOpenDefaultFolderSettings() error                { return ErrDefaultFolderUnsupported }
func platformEnsureOpenWithRegistered() error                 { return nil }
