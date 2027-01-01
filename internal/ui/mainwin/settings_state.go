package mainwin

import (
	"fmt"
	"strings"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/updater"
	"github.com/11ucas/sonar/internal/version"
)

const (
	SettingsTabGeneral      = "general"
	SettingsTabAppearance   = "appearance"
	SettingsTabDevices      = "devices"
	SettingsTabConnect      = "connect"
	SettingsTabSync         = "sync"
	SettingsTabTimeline     = "timeline"
	SettingsTabShortcuts    = "shortcuts"
	SettingsTabDefaultApps  = "default_apps"
	SettingsTabAppResources = "app_resources"
	SettingsTabMCP          = "mcp"
	SettingsTabSemantic     = "semantic"
	SettingsTabMount        = "mount"
	SettingsTabAbout        = "about"
)

func normalizeSettingsTab(tab string) string {
	switch tab {
	case SettingsTabAppearance, SettingsTabDevices, SettingsTabTransfers, SettingsTabConnect, SettingsTabSync, SettingsTabTimeline, SettingsTabShortcuts, SettingsTabDefaultApps, SettingsTabAppResources, SettingsTabMCP, SettingsTabSemantic, SettingsTabMount, SettingsTabAbout, SettingsTabGeneral:
		return tab
	default:
		return SettingsTabGeneral
	}
}

func (a *App) updateState() updater.State {
	if a.eng != nil && a.eng.Updater != nil {
		return a.eng.Updater.State()
	}
	return updater.State{
		Status:         updater.StatusIdle,
		CurrentVersion: version.Version,
	}
}

// selectSettingsTab switches the active Settings category and initializes its
// lazy state. Both the inline menu and the compact category picker call it.
func (a *App) selectSettingsTab(id string) {
	id = normalizeSettingsTab(id)
	if a.settingsTab == SettingsTabShortcuts && id != SettingsTabShortcuts {
		a.stopShortcutCapture()
		a.shortcutErr = nil
		a.shortcutErrAction = ""
		a.shortcutErrSlot = -1
		a.shortcutPageErr = nil
	}
	if a.settingsTab == SettingsTabTimeline && id != SettingsTabTimeline {
		a.clearTimelineSelection()
	}
	a.settingsTab = id
	a.settingsCompactMenuOpen = false
	a.settingsLangOpen = false
	a.settingsDefaultAppOpen = [9]bool{}
	a.syncSelectOpen = map[string]*bool{}
	a.timelineSelectOpen = map[string]*bool{}
	switch id {
	case SettingsTabDevices:
		a.refreshSettingsDevices()
	case SettingsTabConnect:
		a.connectTab = connectTabLink
		a.refreshSettingsConnect()
	case SettingsTabTransfers:
		a.initTransferSettingsInput()
	case SettingsTabSync:
		a.resetSyncHistory()
	case SettingsTabTimeline:
		a.enterOperationTimeline()
	case SettingsTabDefaultApps:
		a.refreshDefaultFolderStatus()
	case SettingsTabAbout:
		a.refreshAboutAlphas()
	case SettingsTabMCP:
		a.settingsMCPSubTab = mcpSettingsTabGateway
		a.settingsMCPAuditLoaded = false
		a.refreshSettingsMCP()
	case SettingsTabSemantic:
		a.initSemanticSettingsInput()
	case SettingsTabMount:
		a.refreshMountSettings()
	}
}

// OpenSettingsModal opens the unified Settings content page on the requested category tab.
func (a *App) OpenSettingsModal(tab string) {
	a.settingsTab = normalizeSettingsTab(tab)
	a.settingsCompactMenuOpen = false
	a.settingsLangOpen = false
	a.icloudSettingsErr = ""
	a.settingsOpen = true
	a.resetSyncHistory()
	a.syncRulePicker = ""
	a.syncDeviceSelectOpen = false
	a.settingsMCPFeedback = ""
	a.settingsMCPFeedbackErr = false
	a.settingsMCPRootInput = ""
	a.settingsMCPAuditResult = ""
	a.settingsMCPAuditHost = ""
	a.settingsMCPAuditClient = ""
	a.settingsMCPAuditTime = "24h"
	a.settingsMCPSubTab = mcpSettingsTabGateway
	a.settingsMCPAuditLoaded = false
	a.settingsMCPAuditCount = 0
	a.settingsMCPAuditExpandedID = 0
	a.settingsMCPAuditClientOpen = false
	a.settingsMCPAuditTimeOpen = false
	a.settingsMCPManualPathOpen = false
	a.settingsMCPManualPathHost = ""
	a.closeMCPRootPicker()
	a.settingsMCPGuardrailOpen = false
	if a.settingsTab == SettingsTabDevices {
		a.refreshSettingsDevices()
	}
	if a.settingsTab == SettingsTabTransfers {
		if t := a.curTab(); t != nil && t.HostID != provider.LocalHostID {
			a.transferScopeAll = false
		} else {
			a.transferScopeAll = true
		}
		a.initTransferSettingsInput()
	}
	if a.settingsTab == SettingsTabConnect {
		a.connectTab = connectTabLink
		a.refreshSettingsConnect()
	}
	if a.settingsTab == SettingsTabDefaultApps {
		a.refreshDefaultFolderStatus()
	}
	if a.settingsTab == SettingsTabAppResources {
		a.settingsAppResourceTab = ""
	}
	if a.settingsTab == SettingsTabTimeline {
		a.enterOperationTimeline()
	}
	if a.settingsTab == SettingsTabAbout {
		a.refreshAboutAlphas()
	}
	if a.settingsTab == SettingsTabMCP {
		a.refreshSettingsMCP()
	}
	if a.settingsTab == SettingsTabSemantic {
		a.initSemanticSettingsInput()
	}
	if a.settingsTab == SettingsTabMount {
		a.refreshMountSettings()
	}
	if a.macPermission != nil && a.win != nil {
		go a.evaluateMacOSPermissionForWindow(a.win)
	}
}

// CloseSettingsModal closes the Settings modal.
func (a *App) CloseSettingsModal() {
	a.settingsOpen = false
	a.onSettingsModalClosed()
}

func (a *App) onSettingsModalClosed() {
	a.settingsCompactMenuOpen = false
	a.stopShortcutCapture()
	a.shortcutErr = nil
	a.shortcutErrAction = ""
	a.shortcutErrSlot = -1
	a.shortcutPageErr = nil
	a.settingsLangOpen = false
	a.closeAppPickerModal()
	a.resetSyncHistory()
	a.closeSyncFolderPicker()
	a.closeSyncEditModal()
	a.closeMCPRootPicker()
	a.timelineSelectOpen = map[string]*bool{}
	a.clearTimelineSelection()
	a.timelineDrawer = nil
	a.timelineDrawerProgress = 0
	a.timelineFeedback = ""
	a.timelineFeedbackErr = false
}

func (a *App) LocalPathIndexEnabled() bool {
	if a.eng == nil || a.eng.Config == nil {
		return true
	}
	return config.NormalizeSearchIndexMode(a.eng.Config.SearchIndexMode) != config.SearchIndexOff
}

func (a *App) SetLocalPathIndexEnabled(enabled bool) {
	if a.eng == nil || a.eng.Config == nil {
		return
	}
	if a.LocalPathIndexEnabled() == enabled {
		return
	}
	a.eng.SetLocalSearchIndexEnabled(enabled)
	a.saveConfigAsync()
	a.notifyPrefsChanged()
}

func formattedVersionShort() string {
	v := strings.TrimSpace(version.Version)
	if v == "" {
		v = "dev"
	}
	if !strings.HasPrefix(v, "v") && !strings.HasPrefix(v, "V") {
		v = "v" + v
	}
	commit := strings.TrimSpace(version.Commit)
	if commit != "" && commit != "none" && commit != "unknown" {
		if len(commit) > 7 {
			commit = commit[:7]
		}
		return fmt.Sprintf("%s (%s)", v, commit)
	}
	return v
}
