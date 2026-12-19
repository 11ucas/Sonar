//go:build windows

package osmenu

import (
	"errors"
	"os"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

var (
	procGetUserDefaultUILanguage = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetUserDefaultUILanguage")
	procSHChangeNotify           = windows.NewLazySystemDLL("shell32.dll").NewProc("SHChangeNotify")
)

// SHCNE_ASSOCCHANGED notifies Explorer that file associations or shell menu
// entries changed so the next context menu and Open With dialog update.
const shcneAssocChanged = 0x08000000

type windowsRegistryStore struct{}

func (windowsRegistryStore) SetString(key, name, value string) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, key, registry.WRITE)
	if err != nil {
		return err
	}
	defer k.Close()
	return k.SetStringValue(name, value)
}

func (windowsRegistryStore) SetDWORD(key, name string, value uint32) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, key, registry.WRITE)
	if err != nil {
		return err
	}
	defer k.Close()
	return k.SetDWordValue(name, value)
}

func (windowsRegistryStore) DeleteKey(key string) error {
	return deleteRegistryKeyTree(key)
}

func deleteRegistryKeyTree(key string) error {
	k, err := registry.OpenKey(registry.CURRENT_USER, key, registry.READ)
	if err != nil {
		if errors.Is(err, registry.ErrNotExist) {
			return nil
		}
		return err
	}
	names, err := k.ReadSubKeyNames(-1)
	_ = k.Close()
	if err != nil {
		return err
	}
	for _, name := range names {
		child := key + `\` + name
		if err := deleteRegistryKeyTree(child); err != nil {
			return err
		}
	}
	if err := registry.DeleteKey(registry.CURRENT_USER, key); err != nil && !errors.Is(err, registry.ErrNotExist) {
		return err
	}
	return nil
}

func (windowsRegistryStore) DeleteValue(key, name string) error {
	k, err := registry.OpenKey(registry.CURRENT_USER, key, registry.WRITE)
	if err != nil {
		if errors.Is(err, registry.ErrNotExist) {
			return nil
		}
		return err
	}
	defer k.Close()
	if err := k.DeleteValue(name); err != nil && !errors.Is(err, registry.ErrNotExist) {
		return err
	}
	return nil
}

func (windowsRegistryStore) GetString(key, name string) (string, bool) {
	k, err := registry.OpenKey(registry.CURRENT_USER, key, registry.QUERY_VALUE)
	if err != nil {
		return "", false
	}
	defer k.Close()
	value, _, err := k.GetStringValue(name)
	if err != nil {
		return "", false
	}
	return value, true
}

func (windowsRegistryStore) GetDWORD(key, name string) (uint32, bool) {
	k, err := registry.OpenKey(registry.CURRENT_USER, key, registry.QUERY_VALUE)
	if err != nil {
		return 0, false
	}
	defer k.Close()
	value, _, err := k.GetIntegerValue(name)
	if err != nil {
		return 0, false
	}
	return uint32(value), true
}

func windowsExecutablePath() string {
	if exe, err := os.Executable(); err == nil && exe != "" {
		return exe
	}
	return windowsAppExeName
}

// systemUsesChineseLanguage detects Chinese Windows UI languages (zh-CN,
// zh-TW, zh-HK, zh-SG ...): the primary language identifier for Chinese is 0x04.
func systemUsesChineseLanguage() bool {
	if procGetUserDefaultUILanguage.Find() != nil {
		return false
	}
	r, _, _ := procGetUserDefaultUILanguage.Call()
	lang := uint16(r)
	return lang&0x3ff == 0x04
}

func notifyWindowsShellAssociationsChanged() {
	if procSHChangeNotify.Find() != nil {
		return
	}
	procSHChangeNotify.Call(shcneAssocChanged, 0, 0, 0)
}

func windowsCurrentStatus() Status {
	store := windowsRegistryStore{}
	return windowsShellStatus(store, windowsExecutablePath(), systemUsesChineseLanguage())
}

func windowsInstall() error {
	if err := installWindowsShell(windowsRegistryStore{}, windowsExecutablePath(), systemUsesChineseLanguage()); err != nil {
		return err
	}
	notifyWindowsShellAssociationsChanged()
	return nil
}

func windowsUninstall() error {
	if err := uninstallWindowsShell(windowsRegistryStore{}, windowsExecutablePath(), systemUsesChineseLanguage()); err != nil {
		return err
	}
	notifyWindowsShellAssociationsChanged()
	return nil
}

func windowsEnsureInstalled() error {
	store := windowsRegistryStore{}
	exe := windowsExecutablePath()
	chinese := systemUsesChineseLanguage()
	before := windowsShellStatus(store, exe, chinese).Installed
	if err := ensureWindowsShell(store, exe, chinese); err != nil {
		return err
	}
	if after := windowsShellStatus(store, exe, chinese).Installed; after != before {
		notifyWindowsShellAssociationsChanged()
	}
	return nil
}
