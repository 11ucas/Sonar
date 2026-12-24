package sshprov

import (
	"path/filepath"
	"strings"
)

func RemoteIsWindowsPath(p string) bool {
	return hasWindowsVolume(p) || strings.ContainsRune(p, '\\')
}

func RemoteHasWindowsVolume(p string) bool {
	return hasWindowsVolume(p)
}

func RemoteToSlash(p string) string {
	return strings.ReplaceAll(p, `\`, "/")
}

func RemoteTransportPath(p string) string {
	return sftpTransportPath(cleanRemotePath(p))
}

func RemoteToBackslash(p string) string {
	return filepath.FromSlash(p)
}

func RemoteClean(p string) string {
	return cleanRemotePath(p)
}

func RemoteIsWindowsTransport(p string) bool {
	return isSlashWindowsVolume(p)
}
