; Eingebunden über nsis.include in electron-builder.json.
;
; Die Standardprüfung von electron-builder beendet ohne PowerShell jeden Prozess
; mit dem Namen der App, also auch eine TALVIX-Instanz aus einem anderen Ordner.
; Hier gilt immer die Prüfung nach Pfad: Nur die App im Zielordner wird beendet.
!include "getProcessInfo.nsh"
Var pid

!macro customCheckAppRunning
  Var /GLOBAL IsPowerShellAvailable ; 0 = Suche nach Pfad statt nach Prozessname
  StrCpy $IsPowerShellAvailable 0
  !insertmacro _CHECK_APP_RUNNING
!macroend

!macro customUnInstall
  ${IfNot} ${isUpdated}
    ; Eine gerade beendete App hält ihre EXE noch kurz fest: höchstens 15 s nachfassen
    StrCpy $R1 0
    ${DoWhile} ${FileExists} "$INSTDIR\${APP_EXECUTABLE_FILENAME}"
      IntOp $R1 $R1 + 1
      ${If} $R1 > 30
        ${ExitDo}
      ${EndIf}
      Sleep 500
      RMDir /r "$INSTDIR"
    ${Loop}

    ; Kopie der Setup-Datei, die electron-builder je Benutzer für Updates ablegt
    ${If} $installMode == "all"
      SetShellVarContext current
    ${EndIf}
    RMDir /r "$LOCALAPPDATA\talvix-client-updater"
    ${If} $installMode == "all"
      SetShellVarContext all
    ${EndIf}
  ${EndIf}
!macroend
