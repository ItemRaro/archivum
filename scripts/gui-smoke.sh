#!/bin/bash
# GUI smoke test inside the archivum-dev image: fake WoW install, real
# window under Xvfb, screenshots (xwd) after scripted clicks (xdotool).
#   scripts/dev.sh scripts/gui-smoke.sh .build/smoke [x,y ...]
# Each x,y is a left click followed by a screenshot NN.xwd in the dir;
# type:TEXT, key:KEY and move:x,y (pointer only, e.g. to drop a tooltip)
# are steps with a screenshot too.
set -euo pipefail
S=$(realpath -m "$1"); shift
OUT=$(realpath -m "${OUT:-$S}")
mkdir -p "$S" "$OUT"
export HOME="${GAMEHOME:-$S/home}" ARCHIVUM_CONFIG="$S/archivum.json" LANG="${LANG:-en_US.UTF-8}"
mkdir -p "$HOME/.cache"
G="$HOME/Games/battlenet/drive_c/Program Files (x86)/World of Warcraft"
F="$G/_forever_"
if [ ! -e "$F/Wow.exe" ]; then
  mkdir -p "$F/WTF/Account/123456789#1/91/Lylleen-Cappin/SavedVariables" \
    "$F/WTF/Account/123456789#1/SavedVariables" "$F/Interface/AddOns/Auctionator"
  printf 'Branch!STRING:0|Active!DEC:1|Build Key!HEX:16|Version!STRING:0|Product!STRING:0\nus|1|7a16decda3672d84db0d34d0784fda98|1.60.1.71139|wowf\n' > "$G/.build.info"
  printf 'MZ' > "$F/Wow.exe"
  printf 'SET gxWindow "1"\r\n' > "$F/WTF/Config.wtf"
  echo 'AUCT=1' > "$F/WTF/Account/123456789#1/SavedVariables/Auctionator.lua"
  echo 'CHAR=1' > "$F/WTF/Account/123456789#1/91/Lylleen-Cappin/SavedVariables/Auctionator.lua"
  printf '## Title: Auctionator\n## Version: 354\n## X-Curse-Project-ID: 21500\n' > "$F/Interface/AddOns/Auctionator/Auctionator.toc"
  BIN=${BIN:-.build/archivum}
  "$BIN" add "$F/Wow.exe"
  "$BIN" backup --note "first backup"
  echo 'CHAR=2' > "$F/WTF/Account/123456789#1/91/Lylleen-Cappin/SavedVariables/Auctionator.lua"
  "$BIN" backup --note "second"
fi
Xvfb :99 -screen 0 1100x780x24 -nolisten tcp >"$S/xvfb.log" 2>&1 &
XPID=$!
export DISPLAY=:99
sleep 1
"${BIN:-.build/archivum}" >"$S/gui.log" 2>&1 &
APID=$!
sleep "${WAIT:-4}"
n=0
shot() { xwd -root -silent > "$OUT/$(printf '%02d' "$n").xwd"; n=$((n+1)); }
shot
for xy in "$@"; do
  case "$xy" in
    type:*) xdotool type --delay 20 "${xy#type:}" ;;
    key:*) xdotool key "${xy#key:}" ;;
    move:*) m=${xy#move:}; xdotool mousemove "${m%,*}" "${m#*,}" ;;
    *) xdotool mousemove "${xy%,*}" "${xy#*,}" click 1 ;;
  esac
  sleep "${STEP:-2}"
  shot
done
kill "$APID" "$XPID" 2>/dev/null || true
wait 2>/dev/null || true
echo "screenshots: $n in $OUT"
