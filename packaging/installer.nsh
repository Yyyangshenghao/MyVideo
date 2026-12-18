; MyVideo's own steps in the Windows installer (mygo.json windows.installerInclude).

; Uninstalling deletes what 直播回看 left recorded: the app deletes it as
; its windows close, as it quits and as it starts, which a crash or a kill
; skips. It is in os.UserCacheDir(), %LOCALAPPDATA% on Windows
; (internal/app/timeshift.go). As the app does (media.ClearTimeshifts), it
; deletes only what a recording writes: the *.seg files in the folders
; room-* there, then each folder, and the timeshift folder, only if empty.
; No RMDir /r: whatever else is there stays.
!macro customUnInstall
  Push $0
  Push $1
  Push $2
  StrCpy $2 "$LOCALAPPDATA\MyVideo\timeshift"
  StrCmp $LOCALAPPDATA "" mv_ts_end
  IfFileExists "$2\*.*" 0 mv_ts_end
  FindFirst $0 $1 "$2\room-*"
  mv_ts_loop:
    StrCmp $1 "" mv_ts_done
    IfFileExists "$2\$1\*.*" 0 mv_ts_next ; a folder, not a file so named
    Delete "$2\$1\*.seg"
    RMDir "$2\$1" ; only if empty
    mv_ts_next:
    FindNext $0 $1
    Goto mv_ts_loop
  mv_ts_done:
  FindClose $0
  RMDir "$2" ; only if empty
  mv_ts_end:
  Pop $2
  Pop $1
  Pop $0
!macroend
