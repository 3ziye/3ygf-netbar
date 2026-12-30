; 三叶芽服务端原生安装器（NSIS，Windows）。
; 单安装包按端勾选安装：portal-ui / cashierd / clientmgrd / resource-layer3d / disklessd。
; 由 scripts/package.sh 将 __NETBAR_*__ 占位符替换后调用 makensis 编译；不可直接双击本模板。

Unicode true
!include "MUI2.nsh"
!include "LogicLib.nsh"

!define APP_NAME "三叶芽服务端"
!define APP_VERSION "__NETBAR_VERSION__"
!define STAGE "__NETBAR_STAGE__"

Name "${APP_NAME} ${APP_VERSION}"
OutFile "__NETBAR_OUTFILE__"
InstallDir "$PROGRAMFILES64\三叶芽\server"
InstallDirRegKey HKLM "Software\三叶芽\Server" "InstallDir"
RequestExecutionLevel admin
ShowInstDetails show
ShowUninstDetails show
VIProductVersion "${APP_VERSION}.0"
VIAddVersionKey "ProductName" "${APP_NAME}"
VIAddVersionKey "FileDescription" "${APP_NAME} 多端选择安装器"
VIAddVersionKey "ProductVersion" "${APP_VERSION}"
VIAddVersionKey "FileVersion" "${APP_VERSION}"
VIAddVersionKey "CompanyName" "三叶芽"

!define MUI_ABORTWARNING
!define MUI_FINISHPAGE_NOAUTOCLOSE
!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_COMPONENTS
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_PAGE_FINISH
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_LANGUAGE "SimpChinese"

LangString DESC_PORTAL ${LANG_SIMPCHINESE} "门户中心与服务端看板（HTTP :22000）"
LangString DESC_CASHIERD ${LANG_SIMPCHINESE} "计费收银服务端（HTTP :22001）"
LangString DESC_CLIENTMGR ${LANG_SIMPCHINESE} "客户机管理服务（HTTP :22002）"
LangString DESC_LAYER3 ${LANG_SIMPCHINESE} "游戏同步服务器（HTTP :22004）"
LangString DESC_DISKLESS ${LANG_SIMPCHINESE} "无盘服务器（HTTP :22005，需 iSCSI/PXE 特权端口）"

; 安装单个服务端模块并注册为自动启动的 Windows 服务（失败仅提示，不阻断其余组件）。
!macro INSTALL_MODULE NAME DESC PORT
  SetOutPath "$INSTDIR\${NAME}"
  File "${STAGE}\${NAME}\${NAME}.exe"
  File "${STAGE}\${NAME}\${NAME}.json"
  CreateDirectory "$INSTDIR\data"
  CreateShortcut "$SMPROGRAMS\三叶芽\服务端\${NAME}.lnk" "$INSTDIR\${NAME}\${NAME}.exe"
  nsExec::ExecToLog '"$INSTDIR\winsvc.exe" install NetBar-${NAME} "$INSTDIR\${NAME}\${NAME}.exe" -config "$INSTDIR\${NAME}\${NAME}.json"'
  Pop $0
  ${If} $0 != 0
    MessageBox MB_ICONEXCLAMATION|MB_OK "服务 NetBar-${NAME} 注册失败（退出码 $0），可稍后以管理员身份执行 deploy/windows/install.ps1 手动注册。"
  ${EndIf}
  nsExec::ExecToLog 'netsh advfirewall firewall add rule name="NetBar ${NAME} (TCP ${PORT})" dir=in action=allow protocol=TCP localport=${PORT}'
  Pop $0
!macroend

!macro UNINSTALL_MODULE NAME PORT
  IfFileExists "$INSTDIR\${NAME}\${NAME}.exe" 0 +3
    nsExec::ExecToLog '"$INSTDIR\winsvc.exe" uninstall NetBar-${NAME}'
    Pop $0
  Delete "$SMPROGRAMS\三叶芽\服务端\${NAME}.lnk"
  nsExec::ExecToLog 'netsh advfirewall firewall delete rule name="NetBar ${NAME} (TCP ${PORT})"'
  Pop $0
!macroend

Section "公共组件（winsvc 服务宿主与卸载器）" SEC_CORE
  SectionIn RO
  SetOutPath "$INSTDIR"
  File "${STAGE}\winsvc.exe"
  WriteRegStr HKLM "Software\三叶芽\Server" "InstallDir" "$INSTDIR"
  WriteRegStr HKLM "Software\Microsoft\Windows\CurrentVersion\Uninstall\NetBarServer" "DisplayName" "${APP_NAME} ${APP_VERSION}"
  WriteRegStr HKLM "Software\Microsoft\Windows\CurrentVersion\Uninstall\NetBarServer" "DisplayVersion" "${APP_VERSION}"
  WriteRegStr HKLM "Software\Microsoft\Windows\CurrentVersion\Uninstall\NetBarServer" "UninstallString" '"$INSTDIR\uninstall.exe"'
  WriteUninstaller "$INSTDIR\uninstall.exe"
SectionEnd

Section "portal-ui 门户中心与看板" SEC_PORTAL
  !insertmacro INSTALL_MODULE "portal-ui" "$(DESC_PORTAL)" "22000"
SectionEnd

Section "cashierd 计费收银服务端" SEC_CASHIERD
  !insertmacro INSTALL_MODULE "cashierd" "$(DESC_CASHIERD)" "22001"
SectionEnd

Section "clientmgrd 客户机管理" SEC_CLIENTMGR
  !insertmacro INSTALL_MODULE "clientmgrd" "$(DESC_CLIENTMGR)" "22002"
SectionEnd

Section "resource-layer3d 游戏同步" SEC_LAYER3
  !insertmacro INSTALL_MODULE "resource-layer3d" "$(DESC_LAYER3)" "22004"
SectionEnd

Section "disklessd 无盘服务" SEC_DISKLESS
  !insertmacro INSTALL_MODULE "disklessd" "$(DESC_DISKLESS)" "22005"
SectionEnd

Section "uninstall"
  !insertmacro UNINSTALL_MODULE "portal-ui" "22000"
  !insertmacro UNINSTALL_MODULE "cashierd" "22001"
  !insertmacro UNINSTALL_MODULE "clientmgrd" "22002"
  !insertmacro UNINSTALL_MODULE "resource-layer3d" "22004"
  !insertmacro UNINSTALL_MODULE "disklessd" "22005"
  Delete "$INSTDIR\uninstall.exe"
  Delete "$INSTDIR\winsvc.exe"
  RMDir /r "$SMPROGRAMS\三叶芽\服务端"
  RMDir /r "$INSTDIR"
  DeleteRegKey HKLM "Software\Microsoft\Windows\CurrentVersion\Uninstall\NetBarServer"
  DeleteRegKey HKLM "Software\三叶芽\Server"
SectionEnd

!insertmacro MUI_FUNCTION_DESCRIPTION_BEGIN
  !insertmacro MUI_DESCRIPTION_TEXT ${SEC_PORTAL} "$(DESC_PORTAL)"
  !insertmacro MUI_DESCRIPTION_TEXT ${SEC_CASHIERD} "$(DESC_CASHIERD)"
  !insertmacro MUI_DESCRIPTION_TEXT ${SEC_CLIENTMGR} "$(DESC_CLIENTMGR)"
  !insertmacro MUI_DESCRIPTION_TEXT ${SEC_LAYER3} "$(DESC_LAYER3)"
  !insertmacro MUI_DESCRIPTION_TEXT ${SEC_DISKLESS} "$(DESC_DISKLESS)"
!insertmacro MUI_FUNCTION_DESCRIPTION_END
