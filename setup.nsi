Unicode true
!include "MUI2.nsh"
!include "x64.nsh"
Name "Nivra 1.1"
OutFile "dist/Nivra-Setup.exe"
InstallDir "$PROGRAMFILES64\Nivra"
RequestExecutionLevel admin
Icon "Nivra.ico"
UninstallIcon "Nivra.ico"
SetCompressor /SOLID lzma
VIProductVersion "1.1.0.0"
VIAddVersionKey "ProductName" "Nivra"
VIAddVersionKey "FileDescription" "Nivra Setup"
VIAddVersionKey "FileVersion" "1.1.0.0"
VIAddVersionKey "LegalCopyright" "Nivra"
!define MUI_ABORTWARNING
!define MUI_ICON "Nivra.ico"
!define MUI_UNICON "Nivra.ico"
!define MUI_WELCOMEPAGE_TITLE "Установка Nivra 1.1"
!define MUI_WELCOMEPAGE_TEXT "VPN-клиент для Windows x64 со встроенным ядром Mihomo.$\r$\n$\r$\nЕсли Nivra уже запущена, выберите «Выйти и остановить ядро» в трее. Сохранённые профили и настройки останутся на компьютере."
!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_INSTFILES
!define MUI_FINISHPAGE_RUN "$INSTDIR\Nivra.exe"
!insertmacro MUI_PAGE_FINISH
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_LANGUAGE "Russian"
!define KEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\Nivra"
Function .onInit
 ${IfNot} ${RunningX64}
 MessageBox MB_OK "Требуется Windows x64"
 Abort
 ${EndIf}
FunctionEnd
!macro CheckRunning
 SetShellVarContext all
 SetRegView 64
 Sleep 500
 retry:
 FindWindow $0 "NivraDesktop"
 StrCmp $0 0 ready
 MessageBox MB_RETRYCANCEL "Закройте Nivra через меню в трее и повторите попытку." /SD IDCANCEL IDRETRY retry
 Abort
 ready:
!macroend
Section
 !insertmacro CheckRunning
 SetOutPath "$INSTDIR"
 File "dist/Nivra.exe"
 WriteUninstaller "$INSTDIR\Uninstall.exe"
 CreateShortcut "$SMPROGRAMS\Nivra.lnk" "$INSTDIR\Nivra.exe"
 CreateShortcut "$DESKTOP\Nivra.lnk" "$INSTDIR\Nivra.exe"
 WriteRegStr HKLM "${KEY}" DisplayName "Nivra"
 WriteRegStr HKLM "${KEY}" DisplayVersion "1.1"
 WriteRegStr HKLM "${KEY}" DisplayIcon "$INSTDIR\Nivra.exe"
 WriteRegStr HKLM "${KEY}" UninstallString '"$INSTDIR\Uninstall.exe"'
SectionEnd
Section "Uninstall"
 !insertmacro CheckRunning
 Delete "$SMPROGRAMS\Nivra.lnk"
 Delete "$DESKTOP\Nivra.lnk"
 Delete "$INSTDIR\Nivra.exe"
 Delete "$INSTDIR\Uninstall.exe"
 RMDir "$INSTDIR"
 DeleteRegKey HKLM "${KEY}"
SectionEnd
