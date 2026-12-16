; The installer of Veritmo for Windows (openspec add-desktop-app, D5): per user (no administrator), the app, the veritmo program, the dashboard and
; components.lock, and the entry of Settings > Apps whose Uninstall first takes away what the setup installed (`veritmo-desktop.exe --remove-install`, the
; person's data stays unless they say so) and then the app. Built by desktop/build.sh with makensis:
;   makensis /DVERSION=... /DSRC=<staged folder> /DOUTFILE=<installer.exe> installer.nsi
Unicode true
SetCompressor /SOLID lzma
RequestExecutionLevel user

!include "MUI2.nsh"
!include "LogicLib.nsh"

Name "Veritmo"
OutFile "${OUTFILE}"
InstallDir "$LOCALAPPDATA\Programs\Veritmo"
InstallDirRegKey HKCU "Software\Veritmo Desktop" "InstallDir"

; the entry of Settings > Apps. Its name is not the one the archive's setup writes (launcher.UninstallKey, `Veritmo`): one is the app, the other an install
; made by hand, and the app removes the second when it finds it.
!define UNINST_KEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\VeritmoDesktop"
!define WEBVIEW2_KEY "SOFTWARE\WOW6432Node\Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}"

!define MUI_ICON "${SRC}\veritmo.ico"
!define MUI_UNICON "${SRC}\veritmo.ico"
!define MUI_FINISHPAGE_RUN "$INSTDIR\veritmo-desktop.exe"
!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_PAGE_FINISH
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_LANGUAGE "English"
!insertmacro MUI_LANGUAGE "Spanish"

LangString KeepData ${LANG_ENGLISH} "Veritmo will take away what it installed (engines and models). Your own data (projects, database, keys) stays.$\r$\n$\r$\nAlso delete my data? This cannot be undone."
LangString KeepData ${LANG_SPANISH} "Veritmo quitará lo que instaló (motores y modelos). Tus datos (proyectos, base de datos, claves) se quedan.$\r$\n$\r$\n¿Borrar también mis datos? Esto no se puede deshacer."

LangString AppRunning ${LANG_ENGLISH} "Veritmo is open. It has to be closed before it is uninstalled.$\r$\n$\r$\nClose it now? It stops what it started in an orderly way, and asks you first if something is running."
LangString AppRunning ${LANG_SPANISH} "Veritmo está abierto y hay que cerrarlo antes de desinstalarlo.$\r$\n$\r$\n¿Cerrarlo ahora? Para en orden lo que arrancó, y te pregunta antes si hay algo en marcha."
LangString AppStillRunning ${LANG_ENGLISH} "Veritmo is still open (it may be asking you whether to stop something that is running).$\r$\n$\r$\nClose it, then press Retry."
LangString AppStillRunning ${LANG_SPANISH} "Veritmo sigue abierto (puede estar preguntándote si parar algo que está en marcha).$\r$\n$\r$\nCiérralo y pulsa Reintentar."
LangString ProgramRunning ${LANG_ENGLISH} "A Veritmo program is running from this folder and keeps its files open:$\r$\n$INSTDIR$\r$\n$\r$\nClose it and press Retry. Ignore goes on anyway and some files may stay; Abort leaves everything as it is."
LangString ProgramRunning ${LANG_SPANISH} "Hay un programa de Veritmo en marcha desde esta carpeta y tiene sus archivos abiertos:$\r$\n$INSTDIR$\r$\n$\r$\nCiérralo y pulsa Reintentar. Omitir sigue igualmente y pueden quedar archivos; Anular lo deja todo como está."

Section "Veritmo"
  SetOutPath "$INSTDIR"
  ; the app may be open from an earlier install: it holds its files
  File "${SRC}\veritmo-desktop.exe"
  File "${SRC}\veritmo.exe"
  File "${SRC}\components.lock"
  File "${SRC}\veritmo.ico"
  File /r "${SRC}\web"

  ; the window of the app is the system's WebView2: Windows 10 (up to date) and 11 have it; if it is missing, its own installer brings it
  ReadRegStr $0 HKLM "${WEBVIEW2_KEY}" "pv"
  ${If} $0 == ""
    ReadRegStr $0 HKCU "Software\Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}" "pv"
  ${EndIf}
  ${If} $0 == ""
    InitPluginsDir
    File "/oname=$PLUGINSDIR\webview2-setup.exe" "${SRC}\MicrosoftEdgeWebview2Setup.exe"
    ExecWait '"$PLUGINSDIR\webview2-setup.exe" /silent /install'
  ${EndIf}

  CreateShortcut "$SMPROGRAMS\Veritmo.lnk" "$INSTDIR\veritmo-desktop.exe" "" "$INSTDIR\veritmo.ico"
  WriteUninstaller "$INSTDIR\uninstall.exe"
  WriteRegStr HKCU "Software\Veritmo Desktop" "InstallDir" "$INSTDIR"
  WriteRegStr HKCU "${UNINST_KEY}" "DisplayName" "Veritmo"
  WriteRegStr HKCU "${UNINST_KEY}" "DisplayVersion" "${VERSION}"
  WriteRegStr HKCU "${UNINST_KEY}" "Publisher" "Veritmo"
  WriteRegStr HKCU "${UNINST_KEY}" "InstallLocation" "$INSTDIR"
  WriteRegStr HKCU "${UNINST_KEY}" "DisplayIcon" "$INSTDIR\veritmo.ico"
  WriteRegStr HKCU "${UNINST_KEY}" "UninstallString" '"$INSTDIR\uninstall.exe"'
  WriteRegStr HKCU "${UNINST_KEY}" "QuietUninstallString" '"$INSTDIR\uninstall.exe" /S'
  WriteRegDWORD HKCU "${UNINST_KEY}" "NoModify" 1
  WriteRegDWORD HKCU "${UNINST_KEY}" "NoRepair" 1
SectionEnd

; Before anything is removed: the app, and any program of Veritmo that runs from the folder, would keep its files open (Windows will not delete them) and the
; install of the app would be removed under a server that is still using it. The app is asked to close the way a window is (taskkill without /F sends WM_CLOSE): it
; stops its program in an orderly way and, if a render or an install is running, asks the person first, so a "keep it running" is answered by waiting. A silent
; uninstall (/S) closes the app and goes on if nothing else is left.
Function un.CloseVeritmo
  StrCpy $R9 0   ; the person has been asked
check_app:
  nsExec::Exec 'cmd /c tasklist /FI "IMAGENAME eq veritmo-desktop.exe" /NH | find /I "veritmo-desktop.exe" >nul'
  Pop $0
  ${If} $0 == "0"   ; found: it is running
    ${If} $R9 == 0
      MessageBox MB_OKCANCEL|MB_ICONQUESTION "$(AppRunning)" /SD IDOK IDCANCEL cancelled
      nsExec::Exec 'taskkill /IM veritmo-desktop.exe'
      StrCpy $R9 1
    ${EndIf}
    StrCpy $R8 0
  wait_app:
    Sleep 1000
    IntOp $R8 $R8 + 1
    nsExec::Exec 'cmd /c tasklist /FI "IMAGENAME eq veritmo-desktop.exe" /NH | find /I "veritmo-desktop.exe" >nul'
    Pop $0
    ${If} $0 != "0"
      Goto check_program   ; it closed
    ${EndIf}
    ${If} $R8 < 30
      Goto wait_app
    ${EndIf}
    MessageBox MB_RETRYCANCEL|MB_ICONEXCLAMATION "$(AppStillRunning)" /SD IDCANCEL IDRETRY check_app IDCANCEL cancelled
  ${EndIf}
check_program:
  ; any veritmo.exe whose file is in the install folder (the app's own program, or a server started from here): it is looked for by path, not by name
  nsExec::ExecToStack `powershell -NoProfile -NonInteractive -Command "@(Get-CimInstance Win32_Process | Where-Object { $$_.ExecutablePath -and $$_.ExecutablePath.StartsWith('$INSTDIR\', 'OrdinalIgnoreCase') }).Count"`
  Pop $0
  Pop $1
  StrCpy $1 $1 1
  ${If} $0 == "0"
  ${AndIf} $1 != "0"
  ${AndIf} $1 != ""
    MessageBox MB_ABORTRETRYIGNORE|MB_ICONEXCLAMATION "$(ProgramRunning)" /SD IDIGNORE IDRETRY check_program IDIGNORE done
    Goto cancelled
  ${EndIf}
  Goto done
cancelled:
  Abort   ; the uninstall does not start
done:
FunctionEnd

Function un.onInit
  Call un.CloseVeritmo
FunctionEnd

Section "Uninstall"
  ; first what the setup installed for the app (a silent uninstall keeps the data)
  MessageBox MB_YESNO|MB_ICONQUESTION|MB_DEFBUTTON2 "$(KeepData)" /SD IDNO IDYES withdata
  ExecWait '"$INSTDIR\veritmo-desktop.exe" --remove-install'
  Goto afterinstall
withdata:
  ExecWait '"$INSTDIR\veritmo-desktop.exe" --remove-install --with-data'
afterinstall:
  Delete "$SMPROGRAMS\Veritmo.lnk"
  RMDir /r "$INSTDIR"
  DeleteRegKey HKCU "${UNINST_KEY}"
  DeleteRegKey HKCU "Software\Veritmo Desktop"
SectionEnd
