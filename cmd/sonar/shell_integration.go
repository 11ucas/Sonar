package main

import (
	"log"
	"runtime"

	"github.com/11ucas/sonar/internal/i18n"
	"github.com/11ucas/sonar/internal/osmenu"
	"github.com/egoist/mygo"
)

// jumpListTasks returns the Windows taskbar Jump List Tasks category entries.
// Every task needs at least one argument for Windows to display it.
func jumpListTasks(lang string) []mygo.JumpListTask {
	tr := i18n.New(lang)
	return []mygo.JumpListTask{
		{
			Title:       tr.T("jump_list.new_window"),
			Description: tr.T("jump_list.new_window_desc"),
			Args:        []string{"--new-window"},
		},
		{
			Title:       tr.T("jump_list.open"),
			Description: tr.T("jump_list.open_desc"),
			Args:        []string{"--open"},
		},
	}
}

func applyJumpListTasks(lang string) {
	if runtime.GOOS != "windows" || !mygo.App.IsReady() {
		return
	}
	if err := mygo.App.JumpList.SetTasks(jumpListTasks(lang)); err != nil {
		log.Printf("configure taskbar Jump List: %v", err)
	}
}

func ensureWindowsShellIntegration() {
	if runtime.GOOS != "windows" {
		return
	}
	if err := osmenu.EnsureInstalled(); err != nil {
		log.Printf("sync Windows Explorer shell integration: %v", err)
	}
}
