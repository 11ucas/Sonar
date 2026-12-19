; Sonar traditional Windows installer (NSIS / MUI2).
; Cross-built from macOS or Linux by packaging/windows/build-installer.sh.
;
; Defines passed by the build script:
;   VERSION         release version (may include -alpha/-rc suffixes)
;   ARCH            amd64 | arm64
;   NUMERIC_VERSION x.x.x.x for the PE version resource
;   STAGE_DIR       directory containing sonar.exe, sonar-cli.exe, sonar.ico, README.md, LICENSE
;   ICON_FILE       path to packaging/icon.ico
;   OUTFILE         output installer .exe path

Unicode true
RequestExecutionLevel user
ShowInstDetails nevershow
ShowUninstDetails nevershow
AutoCloseWindow true
BrandingText "Sonar ${VERSION}"

!ifndef VERSION
  !define VERSION "0.0.0"
!endif
!ifndef ARCH
  !define ARCH "amd64"
!endif
!ifndef NUMERIC_VERSION
  !define NUMERIC_VERSION "0.0.0.0"
!endif
!ifndef STAGE_DIR
  !error "STAGE_DIR must be defined"
!endif
!ifndef ICON_FILE
  !error "ICON_FILE must be defined"
!endif
!ifndef OUTFILE
  !define OUTFILE "Sonar-${VERSION}-windows-${ARCH}-setup.exe"
!endif

Name "Sonar"
OutFile "${OUTFILE}"
InstallDir "$LOCALAPPDATA\Programs\Sonar"
InstallDirRegKey HKCU "Software\Sonar" "InstallDir"

VIProductVersion "${NUMERIC_VERSION}"
VIAddVersionKey "ProductName" "Sonar"
VIAddVersionKey "CompanyName" "Sonar"
VIAddVersionKey "FileDescription" "Sonar Setup"
VIAddVersionKey "FileVersion" "${VERSION}"
VIAddVersionKey "ProductVersion" "${VERSION}"
VIAddVersionKey "OriginalFilename" "Sonar-${VERSION}-windows-${ARCH}-setup.exe"
VIAddVersionKey "LegalCopyright" "MIT License"

!include "MUI2.nsh"

!define MUI_ABORTWARNING
!define MUI_ICON "${ICON_FILE}"
!define MUI_UNICON "${ICON_FILE}"

; Language IDs: 1033 = English, 2052 = Simplified Chinese, 1028 = Traditional Chinese.
LangString SEC_MAIN 1033 "Sonar application"
LangString SEC_MAIN 2052 "Sonar 主程序"
LangString SEC_MAIN 1028 "Sonar 主程式"
LangString SEC_MAIN_DESC 1033 "Install Sonar, the command-line tool, documentation, Start Menu shortcuts, and the uninstaller."
LangString SEC_MAIN_DESC 2052 "安装 Sonar 主程序、命令行工具、文档、开始菜单快捷方式和卸载程序。"
LangString SEC_MAIN_DESC 1028 "安裝 Sonar 主程式、命令列工具、文件、開始功能表捷徑和解除安裝程式。"
LangString SEC_DESKTOP 1033 "Desktop shortcut"
LangString SEC_DESKTOP 2052 "创建桌面快捷方式"
LangString SEC_DESKTOP 1028 "建立桌面捷徑"
LangString SEC_DESKTOP_DESC 1033 "Place a Sonar shortcut on the desktop."
LangString SEC_DESKTOP_DESC 2052 "在桌面放置 Sonar 快捷方式。"
LangString SEC_DESKTOP_DESC 1028 "在桌面放置 Sonar 捷徑。"
LangString FINISH_RUN 1033 "Launch Sonar"
LangString FINISH_RUN 2052 "启动 Sonar"
LangString FINISH_RUN 1028 "啟動 Sonar"
LangString WEBVIEW2_MISSING 1033 "Sonar needs the Microsoft Edge WebView2 Runtime, which was not found on this computer.$\r$\n$\r$\nClick Yes to open the official download page in your browser, install the runtime, then continue. You can also finish installing Sonar now and install WebView2 later."
LangString WEBVIEW2_MISSING 2052 "Sonar 需要 Microsoft Edge WebView2 Runtime，但当前电脑尚未安装。$\r$\n$\r$\n点击「是」在浏览器中打开官方下载页，安装运行时后再继续；也可以先完成 Sonar 安装，稍后自行安装 WebView2。"
LangString WEBVIEW2_MISSING 1028 "Sonar 需要 Microsoft Edge WebView2 Runtime，但這部電腦尚未安裝。$\r$\n$\r$\n按一下「是」在瀏覽器中開啟官方下載頁面，安裝執行階段後再繼續；也可以先完成 Sonar 安裝，稍後自行安裝 WebView2。"
LangString SEC_SHELL 1033 "Explorer context menu and Open with"
LangString SEC_SHELL 2052 "资源管理器右键菜单与“打开方式”"
LangString SEC_SHELL 1028 "檔案總管右鍵功能表與「開啟方式」"
LangString SEC_SHELL_DESC 1033 "Add Sonar to Explorer context menus and register Open with entries for the current user."
LangString SEC_SHELL_DESC 2052 "为当前用户添加资源管理器右键菜单，并注册“打开方式”条目。"
LangString SEC_SHELL_DESC 1028 "為目前使用者新增檔案總管右鍵功能表，並登錄「開啟方式」項目。"
LangString SHELL_OPEN_IN 1033 "Open in Sonar"
LangString SHELL_OPEN_IN 2052 "在 Sonar 中打开"
LangString SHELL_OPEN_IN 1028 "在 Sonar 中開啟"
LangString SHELL_OPEN_WITH 1033 "Open with Sonar"
LangString SHELL_OPEN_WITH 2052 "用 Sonar 打开"
LangString SHELL_OPEN_WITH 1028 "用 Sonar 開啟"
LangString SHELL_SEND 1033 "Send to Sonar"
LangString SHELL_SEND 2052 "发送到 Sonar"
LangString SHELL_SEND 1028 "傳送到 Sonar"
LangString SHELL_PROGID 1033 "Sonar File"
LangString SHELL_PROGID 2052 "Sonar 文件"
LangString SHELL_PROGID 1028 "Sonar 檔案"
LangString SHELL_APP_DESC 1033 "Browse and preview files with Sonar"
LangString SHELL_APP_DESC 2052 "使用 Sonar 浏览和预览文件"
LangString SHELL_APP_DESC 1028 "使用 Sonar 瀏覽和預覽檔案"

!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_COMPONENTS
!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_INSTFILES
!define MUI_FINISHPAGE_RUN "$INSTDIR\sonar.exe"
!define MUI_FINISHPAGE_RUN_TEXT "$(FINISH_RUN)"
!insertmacro MUI_PAGE_FINISH

!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES

!insertmacro MUI_LANGUAGE "English"
!insertmacro MUI_LANGUAGE "SimpChinese"
!insertmacro MUI_LANGUAGE "TradChinese"

Section "$(SEC_MAIN)" SecMain
  SectionIn RO
  ; Close a running Sonar before replacing its binaries.
  nsExec::Exec '"$SYSDIR\taskkill.exe" /IM sonar.exe /F /T'
  Pop $0
  nsExec::Exec '"$SYSDIR\taskkill.exe" /IM sonar-cli.exe /F /T'
  Pop $0

  SetOutPath "$INSTDIR"
  File "${STAGE_DIR}/sonar.exe"
  File "${STAGE_DIR}/sonar-cli.exe"
  File "${STAGE_DIR}/sonar.ico"
  File "${STAGE_DIR}/README.md"
  File "${STAGE_DIR}/LICENSE"
  WriteUninstaller "$INSTDIR\Uninstall.exe"

  CreateDirectory "$SMPROGRAMS\Sonar"
  CreateShortCut "$SMPROGRAMS\Sonar\Sonar.lnk" "$INSTDIR\sonar.exe" "" "$INSTDIR\sonar.ico" 0
  CreateShortCut "$SMPROGRAMS\Sonar\Uninstall Sonar.lnk" "$INSTDIR\Uninstall.exe" "" "$INSTDIR\sonar.ico" 0

  WriteRegStr HKCU "Software\Sonar" "InstallDir" "$INSTDIR"
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\Sonar" "DisplayName" "Sonar"
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\Sonar" "DisplayVersion" "${VERSION}"
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\Sonar" "Publisher" "Sonar"
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\Sonar" "DisplayIcon" "$INSTDIR\sonar.ico"
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\Sonar" "InstallLocation" "$INSTDIR"
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\Sonar" "UninstallString" '"$INSTDIR\Uninstall.exe"'
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\Sonar" "QuietUninstallString" '"$INSTDIR\Uninstall.exe" /S'
  WriteRegDWORD HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\Sonar" "NoModify" 1
  WriteRegDWORD HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\Sonar" "NoRepair" 1
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\Sonar" "URLInfoAbout" "https://mysonar.app/"
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\Sonar" "URLUpdateInfo" "https://github.com/11ucas/Sonar/releases"
SectionEnd

Section "$(SEC_SHELL)" SecShell
  ; Respect an explicit opt-out saved by Sonar Settings
  ; (HKCU\Software\Sonar\ShellIntegration\Enabled = 0).
  ReadRegDWORD $0 HKCU "Software\Sonar\ShellIntegration" "Enabled"
  StrCmp $0 "0" shellDone

  WriteRegStr HKCU "Software\Classes\Directory\shell\SonarOpen" "" "$(SHELL_OPEN_IN)"
  WriteRegStr HKCU "Software\Classes\Directory\shell\SonarOpen" "Icon" "$INSTDIR\sonar.exe,0"
  WriteRegStr HKCU "Software\Classes\Directory\shell\SonarOpen\command" "" '"$INSTDIR\sonar.exe" "%1"'
  WriteRegStr HKCU "Software\Classes\*\shell\SonarOpen" "" "$(SHELL_OPEN_WITH)"
  WriteRegStr HKCU "Software\Classes\*\shell\SonarOpen" "Icon" "$INSTDIR\sonar.exe,0"
  WriteRegStr HKCU "Software\Classes\*\shell\SonarOpen\command" "" '"$INSTDIR\sonar.exe" "%1"'
  WriteRegStr HKCU "Software\Classes\*\shell\SonarSend" "" "$(SHELL_SEND)"
  WriteRegStr HKCU "Software\Classes\*\shell\SonarSend" "Icon" "$INSTDIR\sonar.exe,0"
  WriteRegStr HKCU "Software\Classes\*\shell\SonarSend\command" "" '"$INSTDIR\sonar.exe" send "%1"'
  WriteRegStr HKCU "Software\Classes\Directory\Background\shell\SonarOpen" "" "$(SHELL_OPEN_IN)"
  WriteRegStr HKCU "Software\Classes\Directory\Background\shell\SonarOpen" "Icon" "$INSTDIR\sonar.exe,0"
  WriteRegStr HKCU "Software\Classes\Directory\Background\shell\SonarOpen\command" "" '"$INSTDIR\sonar.exe" "%V"'

  WriteRegStr HKCU "Software\Classes\Sonar.File" "" "$(SHELL_PROGID)"
  WriteRegStr HKCU "Software\Classes\Sonar.File" "FriendlyAppName" "Sonar"
  WriteRegStr HKCU "Software\Classes\Sonar.File" "ApplicationName" "Sonar"
  WriteRegStr HKCU "Software\Classes\Sonar.File\DefaultIcon" "" "$INSTDIR\sonar.exe,0"
  WriteRegStr HKCU "Software\Classes\Sonar.File\shell\open\command" "" '"$INSTDIR\sonar.exe" "%1"'

  WriteRegStr HKCU "Software\Classes\Applications\sonar.exe" "" "Sonar"
  WriteRegStr HKCU "Software\Classes\Applications\sonar.exe" "FriendlyAppName" "Sonar"
  WriteRegStr HKCU "Software\Classes\Applications\sonar.exe" "ApplicationName" "Sonar"
  WriteRegStr HKCU "Software\Classes\Applications\sonar.exe" "ApplicationDescription" "$(SHELL_APP_DESC)"
  WriteRegStr HKCU "Software\Classes\Applications\sonar.exe\DefaultIcon" "" "$INSTDIR\sonar.exe,0"
  WriteRegStr HKCU "Software\Classes\Applications\sonar.exe\shell\open\command" "" '"$INSTDIR\sonar.exe" "%1"'
  WriteRegStr HKCU "Software\Classes\Applications\sonar.exe\SupportedTypes" ".txt" ""
  WriteRegStr HKCU "Software\Classes\Applications\sonar.exe\SupportedTypes" ".md" ""
  WriteRegStr HKCU "Software\Classes\Applications\sonar.exe\SupportedTypes" ".json" ""
  WriteRegStr HKCU "Software\Classes\Applications\sonar.exe\SupportedTypes" ".xml" ""
  WriteRegStr HKCU "Software\Classes\Applications\sonar.exe\SupportedTypes" ".yaml" ""
  WriteRegStr HKCU "Software\Classes\Applications\sonar.exe\SupportedTypes" ".csv" ""
  WriteRegStr HKCU "Software\Classes\Applications\sonar.exe\SupportedTypes" ".log" ""
  WriteRegStr HKCU "Software\Classes\Applications\sonar.exe\SupportedTypes" ".pdf" ""
  WriteRegStr HKCU "Software\Classes\Applications\sonar.exe\SupportedTypes" ".png" ""
  WriteRegStr HKCU "Software\Classes\Applications\sonar.exe\SupportedTypes" ".jpg" ""
  WriteRegStr HKCU "Software\Classes\Applications\sonar.exe\SupportedTypes" ".mp4" ""
  WriteRegStr HKCU "Software\Classes\Applications\sonar.exe\SupportedTypes" ".zip" ""

  WriteRegStr HKCU "Software\Classes\*\OpenWithProgids" "Sonar.File" ""
  WriteRegStr HKCU "Software\Classes\.txt\OpenWithProgids" "Sonar.File" ""
  WriteRegStr HKCU "Software\Classes\.md\OpenWithProgids" "Sonar.File" ""
  WriteRegStr HKCU "Software\Classes\.json\OpenWithProgids" "Sonar.File" ""
  WriteRegStr HKCU "Software\Classes\.xml\OpenWithProgids" "Sonar.File" ""
  WriteRegStr HKCU "Software\Classes\.yaml\OpenWithProgids" "Sonar.File" ""
  WriteRegStr HKCU "Software\Classes\.csv\OpenWithProgids" "Sonar.File" ""
  WriteRegStr HKCU "Software\Classes\.log\OpenWithProgids" "Sonar.File" ""
  WriteRegStr HKCU "Software\Classes\.pdf\OpenWithProgids" "Sonar.File" ""
  WriteRegStr HKCU "Software\Classes\.png\OpenWithProgids" "Sonar.File" ""
  WriteRegStr HKCU "Software\Classes\.jpg\OpenWithProgids" "Sonar.File" ""
  WriteRegStr HKCU "Software\Classes\.mp4\OpenWithProgids" "Sonar.File" ""
  WriteRegStr HKCU "Software\Classes\.zip\OpenWithProgids" "Sonar.File" ""
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\App Paths\sonar.exe" "" "$INSTDIR\sonar.exe"
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\App Paths\sonar.exe" "Path" "$INSTDIR"
  WriteRegDWORD HKCU "Software\Sonar\ShellIntegration" "Enabled" 1
shellDone:
SectionEnd

Section "$(SEC_DESKTOP)" SecDesktop
  CreateShortCut "$DESKTOP\Sonar.lnk" "$INSTDIR\sonar.exe" "" "$INSTDIR\sonar.ico" 0
SectionEnd

!insertmacro MUI_FUNCTION_DESCRIPTION_BEGIN
  !insertmacro MUI_DESCRIPTION_TEXT ${SecMain} "$(SEC_MAIN_DESC)"
  !insertmacro MUI_DESCRIPTION_TEXT ${SecShell} "$(SEC_SHELL_DESC)"
  !insertmacro MUI_DESCRIPTION_TEXT ${SecDesktop} "$(SEC_DESKTOP_DESC)"
!insertmacro MUI_FUNCTION_DESCRIPTION_END

Section "Uninstall"
  nsExec::Exec '"$SYSDIR\taskkill.exe" /IM sonar.exe /F /T'
  Pop $0
  nsExec::Exec '"$SYSDIR\taskkill.exe" /IM sonar-cli.exe /F /T'
  Pop $0

  Delete "$DESKTOP\Sonar.lnk"
  Delete "$SMPROGRAMS\Sonar\Sonar.lnk"
  Delete "$SMPROGRAMS\Sonar\Uninstall Sonar.lnk"
  RMDir "$SMPROGRAMS\Sonar"

  Delete "$INSTDIR\sonar.exe"
  Delete "$INSTDIR\sonar-cli.exe"
  Delete "$INSTDIR\sonar.ico"
  Delete "$INSTDIR\README.md"
  Delete "$INSTDIR\LICENSE"
  Delete "$INSTDIR\Uninstall.exe"
  RMDir "$INSTDIR"

  ; Remove per-user Explorer context menus, Open with registrations and
  ; App Paths entries created by the app or the installer.
  DeleteRegKey HKCU "Software\Classes\Directory\shell\SonarOpen"
  DeleteRegKey HKCU "Software\Classes\*\shell\SonarOpen"
  DeleteRegKey HKCU "Software\Classes\*\shell\SonarSend"
  DeleteRegKey HKCU "Software\Classes\Directory\Background\shell\SonarOpen"
  DeleteRegKey HKCU "Software\Classes\Sonar.File"
  DeleteRegKey HKCU "Software\Classes\Applications\sonar.exe"
  DeleteRegValue HKCU "Software\Classes\*\OpenWithProgids" "Sonar.File"
  DeleteRegValue HKCU "Software\Classes\.txt\OpenWithProgids" "Sonar.File"
  DeleteRegValue HKCU "Software\Classes\.md\OpenWithProgids" "Sonar.File"
  DeleteRegValue HKCU "Software\Classes\.json\OpenWithProgids" "Sonar.File"
  DeleteRegValue HKCU "Software\Classes\.xml\OpenWithProgids" "Sonar.File"
  DeleteRegValue HKCU "Software\Classes\.yaml\OpenWithProgids" "Sonar.File"
  DeleteRegValue HKCU "Software\Classes\.csv\OpenWithProgids" "Sonar.File"
  DeleteRegValue HKCU "Software\Classes\.log\OpenWithProgids" "Sonar.File"
  DeleteRegValue HKCU "Software\Classes\.pdf\OpenWithProgids" "Sonar.File"
  DeleteRegValue HKCU "Software\Classes\.png\OpenWithProgids" "Sonar.File"
  DeleteRegValue HKCU "Software\Classes\.jpg\OpenWithProgids" "Sonar.File"
  DeleteRegValue HKCU "Software\Classes\.mp4\OpenWithProgids" "Sonar.File"
  DeleteRegValue HKCU "Software\Classes\.zip\OpenWithProgids" "Sonar.File"
  DeleteRegKey HKCU "Software\Microsoft\Windows\CurrentVersion\App Paths\sonar.exe"

  ; User configuration (config.toml, plugins) and index data live outside
  ; the install directory and are intentionally preserved.
  DeleteRegKey HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\Sonar"
  DeleteRegKey HKCU "Software\Sonar"
SectionEnd

Function .onInit
  ; Use the 64-bit registry view for WebView2 detection, uninstall metadata
  ; and shell registration.
  SetRegView 64
  ; If the user disabled Explorer integration in Sonar Settings, leave the
  ; installer's shell-integration component unchecked unless they re-enable it.
  ReadRegDWORD $R0 HKCU "Software\Sonar\ShellIntegration" "Enabled"
  StrCmp $R0 "0" uncheckShell
  Goto shellPrefDone
uncheckShell:
  SectionSetFlags ${SecShell} 0
shellPrefDone:
  ; Pick Simplified Chinese on Chinese Windows, English otherwise.
  System::Call 'kernel32::GetUserDefaultUILanguage() i .r0'
  StrCmp $0 2052 setZhHans
  StrCmp $0 4100 setZhHans
  StrCmp $0 1028 setZhHant
  StrCmp $0 3076 setZhHant
  StrCpy $LANGUAGE 1033
  Goto langDone
setZhHans:
  StrCpy $LANGUAGE 2052
  Goto langDone
setZhHant:
  StrCpy $LANGUAGE 1028
langDone:
  IfSilent initDone
  Call CheckWebView2
  StrCmp $0 "1" initDone
  MessageBox MB_YESNO|MB_ICONINFORMATION "$(WEBVIEW2_MISSING)" IDNO initDone
  ExecShell "open" "https://go.microsoft.com/fwlink/p/?LinkId=2124703"
initDone:
FunctionEnd

Function .onInstSuccess
  ; If the shell-integration component was unchecked, remember the opt-out
  ; so the app does not silently reinstall it on first launch or next update.
  SectionGetFlags ${SecShell} $0
  IntOp $0 $0 & 1
  StrCmp $0 0 shellNotSelected
  Goto shellDone
shellNotSelected:
  WriteRegDWORD HKCU "Software\Sonar\ShellIntegration" "Enabled" 0
shellDone:
FunctionEnd

Function un.onInit
  SetRegView 64
FunctionEnd

; Sets $0 to "1" when the WebView2 Evergreen Runtime is installed.
Function CheckWebView2
  StrCpy $0 "0"
  ReadRegStr $1 HKLM "SOFTWARE\WOW6432Node\Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}" "pv"
  StrCmp $1 "" check64
  StrCmp $1 "0.0.0.0" check64
  StrCpy $0 "1"
  Return
check64:
  ReadRegStr $1 HKLM "SOFTWARE\Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}" "pv"
  StrCmp $1 "" checkUser
  StrCmp $1 "0.0.0.0" checkUser
  StrCpy $0 "1"
  Return
checkUser:
  ReadRegStr $1 HKCU "Software\Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}" "pv"
  StrCmp $1 "" done
  StrCmp $1 "0.0.0.0" done
  StrCpy $0 "1"
done:
FunctionEnd
