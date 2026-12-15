; Windows installer for NovaDesk.
;
; Built by `make release-windows` for each architecture:
;   makensis /DAPP_ARCH=amd64 /DVERSION=0.1.0 /DVER4=0.1.0.0 installer.nsi
; It installs novadesk.exe per user under %LOCALAPPDATA%\Programs\novadesk
; (no administrator), with an optional desktop shortcut, and leaves a
; standard per-user uninstaller.

Unicode True
SetCompressor /SOLID lzma

!include "MUI2.nsh"

!ifndef APP_ARCH
  !define APP_ARCH "amd64"
!endif
!ifndef VERSION
  !define VERSION "0.0.0"
!endif
!ifndef VER4
  !define VER4 "0.0.0.0"
!endif

!define APP_NAME "NovaDesk"
!define APP_EXE "novadesk.exe"
!ifndef APP_SRC
  !define APP_SRC "..\..\dist\novadesk-windows-${APP_ARCH}.exe"
!endif
!ifndef OUT_FILE
  !define OUT_FILE "..\..\dist\novadesk-windows-${APP_ARCH}-setup.exe"
!endif
!ifndef APP_ICON
  !define APP_ICON "..\..\internal\gui\icon-windows.ico"
!endif
!define UNINSTALL_KEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\cn.careke.novadesk.novadesk"
!define APP_PATH_KEY "Software\Microsoft\Windows\CurrentVersion\App Paths\novadesk.exe"

Name "${APP_NAME}"
OutFile "${OUT_FILE}"
InstallDir "$LOCALAPPDATA\Programs\novadesk"
RequestExecutionLevel user

VIProductVersion "${VER4}"
VIAddVersionKey /LANG=1033 "ProductName" "${APP_NAME}"
VIAddVersionKey /LANG=1033 "FileDescription" "${APP_NAME} installer"
VIAddVersionKey /LANG=1033 "FileVersion" "${VERSION}"
VIAddVersionKey /LANG=1033 "ProductVersion" "${VERSION}"
VIAddVersionKey /LANG=1033 "CompanyName" "novadesk"
VIAddVersionKey /LANG=1033 "LegalCopyright" "(c) 2026 root462 - MIT"

!define MUI_ICON "${APP_ICON}"
!define MUI_UNICON "${APP_ICON}"
!define MUI_ABORTWARNING

!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_COMPONENTS
!insertmacro MUI_PAGE_INSTFILES
!define MUI_FINISHPAGE_RUN "$INSTDIR\${APP_EXE}"
!define MUI_FINISHPAGE_RUN_TEXT "Run ${APP_NAME}"
!insertmacro MUI_PAGE_FINISH

!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES

!insertmacro MUI_LANGUAGE "English"
!insertmacro MUI_LANGUAGE "SimpChinese"
!insertmacro MUI_RESERVEFILE_LANGDLL

LangString DESC_SecApp ${LANG_ENGLISH} "NovaDesk desktop app."
LangString DESC_SecApp ${LANG_SIMPCHINESE} "NovaDesk 桌面应用。"
LangString DESC_SecDesktop ${LANG_ENGLISH} "Add a NovaDesk shortcut to the desktop."
LangString DESC_SecDesktop ${LANG_SIMPCHINESE} "在桌面创建 NovaDesk 快捷方式。"

Function .onInit
  SetRegView 64
  SetShellVarContext current
  !insertmacro MUI_LANGDLL_DISPLAY
  ReadRegStr $0 HKCU "${UNINSTALL_KEY}" "InstallLocation"
  StrCmp $0 "" done
  StrCpy $INSTDIR $0
done:
FunctionEnd

Section "${APP_NAME}" SecApp
  SectionIn RO
  SetOutPath "$INSTDIR"
  File /oname=${APP_EXE} "${APP_SRC}"
  WriteUninstaller "$INSTDIR\uninstall.exe"

  CreateDirectory "$SMPROGRAMS"
  CreateShortCut "$SMPROGRAMS\${APP_NAME}.lnk" "$INSTDIR\${APP_EXE}" "" "$INSTDIR\${APP_EXE}" 0

  WriteRegStr HKCU "${UNINSTALL_KEY}" "DisplayName" "${APP_NAME}"
  WriteRegStr HKCU "${UNINSTALL_KEY}" "DisplayVersion" "${VERSION}"
  WriteRegStr HKCU "${UNINSTALL_KEY}" "DisplayIcon" "$INSTDIR\${APP_EXE},0"
  WriteRegStr HKCU "${UNINSTALL_KEY}" "Publisher" "root462"
  WriteRegStr HKCU "${UNINSTALL_KEY}" "InstallLocation" "$INSTDIR"
  WriteRegStr HKCU "${UNINSTALL_KEY}" "UninstallString" '"$INSTDIR\uninstall.exe"'
  WriteRegStr HKCU "${UNINSTALL_KEY}" "URLInfoAbout" "https://novadesk.careke.cn"
  WriteRegDWORD HKCU "${UNINSTALL_KEY}" "NoModify" 1
  WriteRegDWORD HKCU "${UNINSTALL_KEY}" "NoRepair" 1
SectionEnd

Section "Desktop shortcut" SecDesktop
  CreateShortCut "$DESKTOP\${APP_NAME}.lnk" "$INSTDIR\${APP_EXE}" "" "$INSTDIR\${APP_EXE}" 0
SectionEnd

!insertmacro MUI_FUNCTION_DESCRIPTION_BEGIN
  !insertmacro MUI_DESCRIPTION_TEXT ${SecApp} $(DESC_SecApp)
  !insertmacro MUI_DESCRIPTION_TEXT ${SecDesktop} $(DESC_SecDesktop)
!insertmacro MUI_FUNCTION_DESCRIPTION_END

Function un.onInit
  SetRegView 64
  SetShellVarContext current
FunctionEnd

Section "Uninstall"
  Delete "$DESKTOP\${APP_NAME}.lnk"
  Delete "$SMPROGRAMS\${APP_NAME}.lnk"
  Delete "$INSTDIR\${APP_EXE}"
  Delete "$INSTDIR\novadesk.com"
  Delete "$INSTDIR\novadesk.exe.old"
  Delete "$INSTDIR\uninstall.exe"
  RMDir "$INSTDIR"

  DeleteRegKey HKCU "${UNINSTALL_KEY}"
  DeleteRegKey HKCU "${APP_PATH_KEY}"
  DeleteRegKey HKCU "Software\novadesk"
SectionEnd
