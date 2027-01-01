#!/bin/bash
# Installs the app on a running emulator and checks that its first screens work.
set -euo pipefail
APK="$1"
OUT="${2:-smoke}"
mkdir -p "$OUT"

shows() { # waits up to a minute for text on the screen
  for _ in $(seq 1 20); do
    adb shell uiautomator dump /sdcard/ui.xml >/dev/null 2>&1 || true
    adb pull /sdcard/ui.xml "$OUT/ui.xml" >/dev/null 2>&1 || true
    grep -q "$1" "$OUT/ui.xml" 2>/dev/null && return 0
    # On a slow emulator Android's own home screen can freeze, and the message about it covers the app.
    local focus
    focus=$(adb shell dumpsys window 2>/dev/null | grep mCurrentFocus || true)
    if [[ "$focus" == *"Not Responding"* && "$focus" != *com.voidwright.app* ]] && grep -q 'text="Close app"' "$OUT/ui.xml"; then
      echo "Closing a message that covers the app: $focus"
      tap "Close app"
    fi
    sleep 3
  done
  report "Never showed: $1"
}

report() { # ends the test, saying what was on the screen and in the log
  echo "$1. On the screen instead:"
  adb shell dumpsys window | grep mCurrentFocus || true
  grep -o 'text="[^"]\+"' "$OUT/ui.xml" | head -20 || true
  adb logcat -d > "$OUT/logcat.txt" || true
  grep -E "ANR in|FATAL EXCEPTION|Process: com.voidwright.app|Capacitor/Console" "$OUT/logcat.txt" | tail -20 || true
  adb exec-out screencap -p > "$OUT/failed.png" || true
  return 1
}

tap() { # taps the middle of the element with this text
  local box
  box=$(grep -o "text=\"$1\"[^>]*bounds=\"[^\"]*\"" "$OUT/ui.xml" | head -1 | grep -o '\[[0-9]*,[0-9]*\]\[[0-9]*,[0-9]*\]' | tr -c '0-9\n' ' ')
  # shellcheck disable=SC2086
  set -- $box
  adb shell input tap $((($1 + $3) / 2)) $((($2 + $4) / 2))
}

save_log() { # reading the log fails when Android drops old lines at that moment, so try again
  for _ in $(seq 1 5); do
    adb logcat -d > "$OUT/logcat.txt" && return 0
    sleep 2
  done
  echo "Could not read the log, so crashes cannot be ruled out. It ends with:"
  tail -5 "$OUT/logcat.txt"
  return 1
}

# Room for the whole test, so that no crash is dropped.
adb logcat -G 16M || true
adb logcat -c
adb install -r "$APK"
adb shell am start -W -n com.voidwright.app/.MainActivity
shows "Play offline"
sleep 3 # the menu can still move while it loads, and a tap on where the button was does nothing
shows "Play offline"
adb exec-out screencap -p > "$OUT/start.png"
tap "Play offline"
STARTED=$SECONDS
# The screen behind the menu looks like a game, so only the log tells when the game itself has started.
until adb logcat -d 2>/dev/null | grep "Offline game started on the server's rules" >/dev/null; do
  if [ $((SECONDS - STARTED)) -ge 120 ]; then
    adb shell uiautomator dump /sdcard/ui.xml >/dev/null 2>&1 || true
    adb pull /sdcard/ui.xml "$OUT/ui.xml" >/dev/null 2>&1 || true
    report "The offline game did not start on the server's rules"
  fi
  sleep 2
done
echo "The offline game started after $((SECONDS - STARTED)) seconds"
shows "Nearby"
sleep 3
adb exec-out screencap -p > "$OUT/game.png"
adb shell input keyevent KEYCODE_BACK
sleep 2
adb shell pm grant com.voidwright.app android.permission.POST_NOTIFICATIONS
node "$(dirname "$0")/alerts-test.mjs" "$OUT" || report "Notifications did not work"
PID=$(adb shell pidof -s com.voidwright.app | tr -d '\r')
save_log
# Android's own processes log errors too, so look only for crashes of the app and errors from its process.
if grep -E "Process: com.voidwright.app|ANR in com.voidwright.app" "$OUT/logcat.txt" ||
  awk -v pid="$PID" '$3 == pid && /Uncaught/ { print; found = 1 } END { exit !found }' "$OUT/logcat.txt"; then
  echo "The app logged an error"
  exit 1
fi
echo "The app starts and plays offline"
