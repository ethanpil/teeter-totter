; Per-user installer: no administrator rights, no UAC prompt.
; Built by package.sh, which defines VERSION, VERSION4, STAGE, ICON, OUTFILE and
; WEBVIEW2. All paths are absolute, with backslashes on Windows.
Unicode true
SetCompressor /SOLID lzma
AllowSkipFiles off
!include "MUI2.nsh"
!include "LogicLib.nsh"
!include "WinVer.nsh"
!include "x64.nsh"
!include "FileFunc.nsh"

!define NAME "Teeter Totter"
!define EXE "teeter-totter.exe"
!define UNKEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\TeeterTotter"
!define WV2KEY "Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}"

Name "${NAME}"
OutFile "${OUTFILE}"
RequestExecutionLevel user
InstallDir "$LOCALAPPDATA\Programs\${NAME}"
InstallDirRegKey HKCU "${UNKEY}" "InstallLocation" ; an update goes where the old version is
ManifestDPIAware true
BrandingText "${NAME} ${VERSION}"

VIProductVersion "${VERSION4}"
VIAddVersionKey "ProductName" "${NAME}"
VIAddVersionKey "ProductVersion" "${VERSION}"
VIAddVersionKey "FileVersion" "${VERSION4}"
VIAddVersionKey "FileDescription" "${NAME} installer"
VIAddVersionKey "LegalCopyright" "Teeter Totter contributors, GPL-3.0-or-later"

!define MUI_ICON "${ICON}"
!define MUI_UNICON "${ICON}"
!define MUI_FINISHPAGE_RUN "$INSTDIR\${EXE}"
!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_LICENSE "${STAGE}\LICENSE.txt"
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_PAGE_FINISH
!define MUI_UNCONFIRMPAGE_TEXT_TOP "This removes ${NAME} from your computer. Your clips, your own voices and your settings are kept."
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_LANGUAGE "English"

; A running program's file cannot be opened for writing.
!macro WaitForExit un
Function ${un}WaitForExit
  ${If} ${FileExists} "$INSTDIR\${EXE}"
    retry:
    ClearErrors
    FileOpen $0 "$INSTDIR\${EXE}" a
    ${If} ${Errors}
      MessageBox MB_RETRYCANCEL|MB_ICONEXCLAMATION "${NAME} is still open. Close it, then choose Retry." /SD IDCANCEL IDRETRY retry
      SetErrorLevel 3
      Quit
    ${EndIf}
    FileClose $0
  ${EndIf}
FunctionEnd
!macroend
!insertmacro WaitForExit ""
!insertmacro WaitForExit "un."

; Only files this installer put there. Downloads, voices and settings are in
; %LOCALAPPDATA%\Teeter Totter, clips in the Music folder.
!macro RemoveProgramFiles
  Delete "$INSTDIR\${EXE}"
  Delete "$INSTDIR\*.dll"
  Delete "$INSTDIR\LICENSE.txt"
  RMDir /r "$INSTDIR\licences"
  RMDir /r "$INSTDIR\espeak-ng-data"
  RMDir /r "$INSTDIR\models"      ; only the one that comes with the program
  RMDir /r "$INSTDIR\samples"
!macroend

Function .onInit
  ${IfNot} ${AtLeastWin10}
  ${OrIfNot} ${RunningX64}
    MessageBox MB_OK|MB_ICONSTOP "${NAME} needs 64-bit Windows 10 or later." /SD IDOK
    SetErrorLevel 2
    Quit
  ${EndIf}
FunctionEnd

Function WebView2
  SetRegView 64
  ReadRegStr $0 HKLM "SOFTWARE\WOW6432Node\${WV2KEY}" "pv"
  ${If} $0 == ""
    ReadRegStr $0 HKCU "Software\${WV2KEY}" "pv"
  ${EndIf}
  ${If} $0 != ""
  ${AndIf} $0 != "0.0.0.0"
    Return
  ${EndIf}
  DetailPrint "Installing Microsoft Edge WebView2 (needs the internet)..."
  InitPluginsDir
  SetOutPath "$PLUGINSDIR"
  File "/oname=wv2.exe" "${WEBVIEW2}"
  ExecWait '"$PLUGINSDIR\wv2.exe" /silent /install' $1
  ${If} $1 != 0
    DetailPrint "WebView2 setup returned $1"
    MessageBox MB_OK|MB_ICONEXCLAMATION "Microsoft Edge WebView2 could not be installed (code $1). ${NAME} will offer the download again when you start it." /SD IDOK
  ${EndIf}
FunctionEnd

Section "" Program
  SetShellVarContext current
  Call WaitForExit
  ; Before the old version is removed, so that a full disk leaves it as it was.
  SectionGetSize ${Program} $0 ; KB
  IntOp $0 $0 / 1024
  IntOp $0 $0 + 50
  ${GetRoot} "$INSTDIR" $1
  ${DriveSpace} "$1\" "/D=F /S=M" $2
  ${If} $2 < $0
    MessageBox MB_OK|MB_ICONSTOP "${NAME} needs $0 MB of free space on drive $1, but only $2 MB are free. Nothing was changed." /SD IDOK
    SetErrorLevel 4
    Quit
  ${EndIf}
  Call WebView2
  !insertmacro RemoveProgramFiles
  SetOutPath "$INSTDIR"
  File /r "${STAGE}\*"
  CreateShortcut "$SMPROGRAMS\${NAME}.lnk" "$INSTDIR\${EXE}"
  WriteUninstaller "$INSTDIR\uninstall.exe"
  WriteRegStr HKCU "${UNKEY}" "DisplayName" "${NAME}"
  WriteRegStr HKCU "${UNKEY}" "DisplayVersion" "${VERSION}"
  WriteRegStr HKCU "${UNKEY}" "DisplayIcon" "$INSTDIR\${EXE}"
  WriteRegStr HKCU "${UNKEY}" "Publisher" "Teeter Totter contributors"
  WriteRegStr HKCU "${UNKEY}" "InstallLocation" "$INSTDIR"
  WriteRegStr HKCU "${UNKEY}" "UninstallString" '"$INSTDIR\uninstall.exe"'
  WriteRegStr HKCU "${UNKEY}" "QuietUninstallString" '"$INSTDIR\uninstall.exe" /S'
  WriteRegDWORD HKCU "${UNKEY}" "NoModify" 1
  WriteRegDWORD HKCU "${UNKEY}" "NoRepair" 1
  ${GetSize} "$INSTDIR" "/S=0K" $0 $1 $2
  WriteRegDWORD HKCU "${UNKEY}" "EstimatedSize" $0
SectionEnd

Section "Uninstall"
  SetRegView 64
  SetShellVarContext current
  Call un.WaitForExit
  !insertmacro RemoveProgramFiles
  Delete "$SMPROGRAMS\${NAME}.lnk"
  Delete "$INSTDIR\uninstall.exe"
  RMDir "$INSTDIR"          ; only if empty
  DeleteRegKey HKCU "${UNKEY}"
  RMDir /r "$LOCALAPPDATA\${NAME}\webview"   ; browser cache
  ${If} ${FileExists} "$LOCALAPPDATA\${NAME}\models\*"
    MessageBox MB_YESNO|MB_ICONQUESTION|MB_DEFBUTTON2 "Also delete the downloaded models? Your clips, voices and settings are kept either way." /SD IDNO IDNO keep
    RMDir /r "$LOCALAPPDATA\${NAME}\models"
    keep:
  ${EndIf}
SectionEnd
