//go:build darwin

package mountdep

import "testing"

func TestPluginEnabledParsing(t *testing.T) {
	enabled := "+    com.11ucas.sonar.mountfs(1.0.0)\t03145644-DFEB-4ED1-A101-A4809114F6D6\t2026-12-26 11:28:44 +0000\t/Users/lucas/Applications/SonarFskit.app/Contents/PlugIns/SonarFSKit.appex\n (1 plug-in)\n"
	if !pluginEnabled(enabled, FSKitExtensionBundleID) {
		t.Fatal("enabled plug-in line not recognized")
	}
	disabled := "     com.11ucas.sonar.mountfs(1.0.0)\t03145644-DFEB-4ED1-A101-A4809114F6D6\t2026-12-26 11:28:44 +0000\t/Applications/Sonar.app/Contents/PlugIns/SonarFSKit.appex\n"
	if pluginEnabled(disabled, FSKitExtensionBundleID) {
		t.Fatal("plain plug-in line should not be considered enabled")
	}
	minus := "-    com.11ucas.sonar.mountfs(1.0.0)\n"
	if pluginEnabled(minus, FSKitExtensionBundleID) {
		t.Fatal("disabled plug-in line should not be considered enabled")
	}
	builtins := "     com.apple.fskit.exfat((null))\tUUID\n     com.apple.fskit.ftp((null))\tUUID\n"
	if pluginEnabled(builtins, FSKitExtensionBundleID) {
		t.Fatal("unrelated built-in extensions should not match")
	}
	if pluginEnabled("", FSKitExtensionBundleID) {
		t.Fatal("empty output should not be enabled")
	}
}

func TestFSProbeModuleState(t *testing.T) {
	output := "com.apple.fskit.exfat\tenabled\t/System/Library/ExtensionKit/Extensions/com.apple.fskit.exfat.appex\n" +
		"com.11ucas.sonar.mountfs\tenabled\t/Applications/Sonar.app/Contents/PlugIns/SonarFSKit.appex\n"
	found, enabled := fsProbeModuleState(output, FSKitExtensionBundleID)
	if !found || !enabled {
		t.Fatalf("enabled probe state = found:%v enabled:%v", found, enabled)
	}
	found, enabled = fsProbeModuleState("com.11ucas.sonar.mountfs\tdisabled\t/Applications/Sonar.app/Contents/PlugIns/SonarFSKit.appex\n", FSKitExtensionBundleID)
	if !found || enabled {
		t.Fatalf("disabled probe state = found:%v enabled:%v", found, enabled)
	}
	found, enabled = fsProbeModuleState("com.apple.fskit.exfat\tenabled\t/x\n", FSKitExtensionBundleID)
	if found || enabled {
		t.Fatalf("missing module state = found:%v enabled:%v", found, enabled)
	}
	found, enabled = fsProbeModuleState("", FSKitExtensionBundleID)
	if found || enabled {
		t.Fatal("empty probe output should not find module")
	}
}
