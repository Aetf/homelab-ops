#!/system/bin/sh
# Magisk late_start service script (/data/adb/service.d/touchlock.sh): keeps
# touchlock running from boot on, so the touchscreen is locked by default.
dir=/data/adb/touchlock
(
  while :; do
    "$dir/touchlock" -state "$dir/state"
    echo "touchlock exited with $?, starting it again in 5 s"
    sleep 5
  done
) >"$dir/log" 2>&1 </dev/null &
