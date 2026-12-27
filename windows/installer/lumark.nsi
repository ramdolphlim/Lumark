; Lumark Windows installer (NSIS 3, Unicode). Built by windows/build.sh:
;   makensis -DVERSION=x.y.z -DSRCDIR=<folder with Lumark.exe> -DOUTFILE=<setup.exe> lumark.nsi
; Per-user install (no administrator rights): %LOCALAPPDATA%\Programs\Lumark

Unicode True
ManifestDPIAware true
SetCompressor /SOLID lzma
RequestExecutionLevel user

!ifndef VERSION
  !define VERSION "0.0.0"
!endif
!define APPNAME "Lumark"
!define PUBLISHER "ramdolphlim"
!define URL "https://github.com/ramdolphlim/Lumark"
!define UNINSTKEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\Lumark"
!define WEBVIEW2_GUID "{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}"
!define WEBVIEW2_URL "https://go.microsoft.com/fwlink/p/?LinkId=2124703"

Name "${APPNAME}"
Caption "${APPNAME} ${VERSION} 安装"
OutFile "${OUTFILE}"
InstallDir "$LOCALAPPDATA\Programs\Lumark"
InstallDirRegKey HKCU "${UNINSTKEY}" "InstallLocation"
BrandingText "${APPNAME} ${VERSION}"

VIProductVersion "${VERSION}.0"
VIAddVersionKey "ProductName" "${APPNAME}"
VIAddVersionKey "ProductVersion" "${VERSION}"
VIAddVersionKey "FileVersion" "${VERSION}"
VIAddVersionKey "FileDescription" "${APPNAME} 安装程序"
VIAddVersionKey "CompanyName" "${PUBLISHER}"
VIAddVersionKey "LegalCopyright" "© 2026 ${PUBLISHER} · MIT License"

!include "MUI2.nsh"
!include "LogicLib.nsh"
!include "FileFunc.nsh"

!define MUI_ICON "${SRCDIR}\Lumark.ico"
!define MUI_UNICON "${SRCDIR}\Lumark.ico"
!define MUI_ABORTWARNING
!define MUI_COMPONENTSPAGE_SMALLDESC
!define MUI_FINISHPAGE_RUN "$INSTDIR\Lumark.exe"
!define MUI_FINISHPAGE_RUN_TEXT "运行 Lumark"

!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_LICENSE "${SRCDIR}\LICENSE.txt"
!insertmacro MUI_PAGE_COMPONENTS
!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_PAGE_FINISH
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_LANGUAGE "SimpChinese"

; Close a running Lumark so its files can be replaced.
!macro CloseRunning
  FindWindow $0 "LumarkMainWindow"
  ${If} $0 <> 0
    SendMessage $0 ${WM_CLOSE} 0 0
    Sleep 1200
  ${EndIf}
!macroend

Function .onInit
  !insertmacro CloseRunning
FunctionEnd

Section "Lumark（必需）" SecMain
  SectionIn RO
  SetOutPath "$INSTDIR"
  File "${SRCDIR}\Lumark.exe"
  File "${SRCDIR}\LICENSE.txt"
  WriteUninstaller "$INSTDIR\Uninstall.exe"

  CreateShortCut "$SMPROGRAMS\Lumark.lnk" "$INSTDIR\Lumark.exe" "" "$INSTDIR\Lumark.exe" 0

  WriteRegStr HKCU "${UNINSTKEY}" "DisplayName" "${APPNAME}"
  WriteRegStr HKCU "${UNINSTKEY}" "DisplayVersion" "${VERSION}"
  WriteRegStr HKCU "${UNINSTKEY}" "Publisher" "${PUBLISHER}"
  WriteRegStr HKCU "${UNINSTKEY}" "URLInfoAbout" "${URL}"
  WriteRegStr HKCU "${UNINSTKEY}" "DisplayIcon" "$INSTDIR\Lumark.exe,0"
  WriteRegStr HKCU "${UNINSTKEY}" "InstallLocation" "$INSTDIR"
  WriteRegStr HKCU "${UNINSTKEY}" "UninstallString" '"$INSTDIR\Uninstall.exe"'
  WriteRegStr HKCU "${UNINSTKEY}" "QuietUninstallString" '"$INSTDIR\Uninstall.exe" /S'
  WriteRegDWORD HKCU "${UNINSTKEY}" "NoModify" 1
  WriteRegDWORD HKCU "${UNINSTKEY}" "NoRepair" 1
  ${GetSize} "$INSTDIR" "/S=0K" $0 $1 $2
  IntFmt $0 "0x%08X" $0
  WriteRegDWORD HKCU "${UNINSTKEY}" "EstimatedSize" "$0"

  ; WebView2 runtime (ships with Windows 11 and current Windows 10)
  ReadRegStr $0 HKLM "SOFTWARE\Microsoft\EdgeUpdate\Clients\${WEBVIEW2_GUID}" "pv"
  ${If} $0 == ""
  ${OrIf} $0 == "0.0.0.0"
    ReadRegStr $0 HKCU "Software\Microsoft\EdgeUpdate\Clients\${WEBVIEW2_GUID}" "pv"
  ${EndIf}
  ${If} $0 == ""
  ${OrIf} $0 == "0.0.0.0"
    MessageBox MB_YESNO|MB_ICONINFORMATION "Lumark 需要 Microsoft Edge WebView2 运行时，这台电脑上似乎没有安装。$\n$\n是否打开微软官网下载？" /SD IDNO IDNO +2
      ExecShell "open" "${WEBVIEW2_URL}"
  ${EndIf}
SectionEnd

Section "桌面快捷方式" SecDesktop
  CreateShortCut "$DESKTOP\Lumark.lnk" "$INSTDIR\Lumark.exe" "" "$INSTDIR\Lumark.exe" 0
SectionEnd

Section "加入“打开方式”菜单（Markdown / HTML / 文件夹）" SecAssoc
  ; Adds Lumark to "Open with" without taking over the current default app.
  WriteRegStr HKCU "Software\Classes\Lumark.Markdown" "" "Markdown 文档"
  WriteRegStr HKCU "Software\Classes\Lumark.Markdown\DefaultIcon" "" "$INSTDIR\Lumark.exe,0"
  WriteRegStr HKCU "Software\Classes\Lumark.Markdown\shell\open\command" "" '"$INSTDIR\Lumark.exe" "%1"'
  WriteRegStr HKCU "Software\Classes\Lumark.HTML" "" "HTML 文档"
  WriteRegStr HKCU "Software\Classes\Lumark.HTML\DefaultIcon" "" "$INSTDIR\Lumark.exe,0"
  WriteRegStr HKCU "Software\Classes\Lumark.HTML\shell\open\command" "" '"$INSTDIR\Lumark.exe" "%1"'
  !macro OpenWith ext progid
    WriteRegStr HKCU "Software\Classes\${ext}\OpenWithProgids" "${progid}" ""
    WriteRegStr HKCU "Software\Classes\Applications\Lumark.exe\SupportedTypes" "${ext}" ""
  !macroend
  !insertmacro OpenWith ".md" "Lumark.Markdown"
  !insertmacro OpenWith ".markdown" "Lumark.Markdown"
  !insertmacro OpenWith ".mdown" "Lumark.Markdown"
  !insertmacro OpenWith ".mkd" "Lumark.Markdown"
  !insertmacro OpenWith ".mkdn" "Lumark.Markdown"
  !insertmacro OpenWith ".mdx" "Lumark.Markdown"
  !insertmacro OpenWith ".html" "Lumark.HTML"
  !insertmacro OpenWith ".htm" "Lumark.HTML"
  WriteRegStr HKCU "Software\Classes\Applications\Lumark.exe" "FriendlyAppName" "Lumark"
  WriteRegStr HKCU "Software\Classes\Applications\Lumark.exe\shell\open\command" "" '"$INSTDIR\Lumark.exe" "%1"'
  ; Right-click a folder → 用 Lumark 打开
  WriteRegStr HKCU "Software\Classes\Directory\shell\Lumark" "" "用 Lumark 打开"
  WriteRegStr HKCU "Software\Classes\Directory\shell\Lumark" "Icon" "$INSTDIR\Lumark.exe,0"
  WriteRegStr HKCU "Software\Classes\Directory\shell\Lumark\command" "" '"$INSTDIR\Lumark.exe" "%V"'
  WriteRegStr HKCU "Software\Classes\Directory\Background\shell\Lumark" "" "用 Lumark 打开"
  WriteRegStr HKCU "Software\Classes\Directory\Background\shell\Lumark" "Icon" "$INSTDIR\Lumark.exe,0"
  WriteRegStr HKCU "Software\Classes\Directory\Background\shell\Lumark\command" "" '"$INSTDIR\Lumark.exe" "%V"'
  System::Call 'shell32::SHChangeNotify(i 0x08000000, i 0, p 0, p 0)'
SectionEnd

!insertmacro MUI_FUNCTION_DESCRIPTION_BEGIN
  !insertmacro MUI_DESCRIPTION_TEXT ${SecMain} "Lumark 程序本体。"
  !insertmacro MUI_DESCRIPTION_TEXT ${SecDesktop} "在桌面放一个 Lumark 快捷方式。"
  !insertmacro MUI_DESCRIPTION_TEXT ${SecAssoc} "右键 .md / .html 文件时可选“打开方式 → Lumark”，右键文件夹可“用 Lumark 打开”。不会修改默认打开程序。"
!insertmacro MUI_FUNCTION_DESCRIPTION_END

Function un.onInit
  !insertmacro CloseRunning
FunctionEnd

Section "Uninstall"
  Delete "$INSTDIR\Lumark.exe"
  Delete "$INSTDIR\LICENSE.txt"
  Delete "$INSTDIR\Uninstall.exe"
  RMDir "$INSTDIR"
  Delete "$SMPROGRAMS\Lumark.lnk"
  Delete "$DESKTOP\Lumark.lnk"

  DeleteRegKey HKCU "${UNINSTKEY}"
  ; "设为默认打开方式" in Lumark's settings: give the file types back.
  !macro UnDefault ext progid
    ReadRegStr $0 HKCU "Software\Classes\${ext}" ""
    ${If} $0 == "${progid}"
      ReadRegStr $1 HKCU "Software\Classes\${ext}" "Lumark.Previous"
      ${If} $1 == ""
        DeleteRegValue HKCU "Software\Classes\${ext}" ""
      ${Else}
        WriteRegStr HKCU "Software\Classes\${ext}" "" "$1"
      ${EndIf}
    ${EndIf}
    DeleteRegValue HKCU "Software\Classes\${ext}" "Lumark.Previous"
  !macroend
  !insertmacro UnDefault ".md" "Lumark.Markdown"
  !insertmacro UnDefault ".markdown" "Lumark.Markdown"
  !insertmacro UnDefault ".html" "Lumark.HTML"
  !insertmacro UnDefault ".htm" "Lumark.HTML"
  DeleteRegValue HKCU "Software\RegisteredApplications" "Lumark"
  DeleteRegKey HKCU "Software\Lumark"

  DeleteRegKey HKCU "Software\Classes\Lumark.Markdown"
  DeleteRegKey HKCU "Software\Classes\Lumark.HTML"
  DeleteRegKey HKCU "Software\Classes\Applications\Lumark.exe"
  DeleteRegKey HKCU "Software\Classes\Directory\shell\Lumark"
  DeleteRegKey HKCU "Software\Classes\Directory\Background\shell\Lumark"
  !macro UnOpenWith ext progid
    DeleteRegValue HKCU "Software\Classes\${ext}\OpenWithProgids" "${progid}"
  !macroend
  !insertmacro UnOpenWith ".md" "Lumark.Markdown"
  !insertmacro UnOpenWith ".markdown" "Lumark.Markdown"
  !insertmacro UnOpenWith ".mdown" "Lumark.Markdown"
  !insertmacro UnOpenWith ".mkd" "Lumark.Markdown"
  !insertmacro UnOpenWith ".mkdn" "Lumark.Markdown"
  !insertmacro UnOpenWith ".mdx" "Lumark.Markdown"
  !insertmacro UnOpenWith ".html" "Lumark.HTML"
  !insertmacro UnOpenWith ".htm" "Lumark.HTML"
  System::Call 'shell32::SHChangeNotify(i 0x08000000, i 0, p 0, p 0)'

  ; Settings and the WebView2 cache are kept unless the user asks to remove them.
  MessageBox MB_YESNO|MB_ICONQUESTION "是否同时删除 Lumark 的设置和缓存？" /SD IDNO IDNO +3
    RMDir /r "$APPDATA\Lumark"
    RMDir /r "$LOCALAPPDATA\Lumark"
SectionEnd
