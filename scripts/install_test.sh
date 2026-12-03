#!/usr/bin/env bash
# install_test.sh - black-box test of ./install.sh with a fake release
# (file:// "API"), fake archivum binaries, systemctl and notify-send, in a
# temporary HOME. Usage: bash scripts/install_test.sh
set -uo pipefail
cd "$(dirname "$0")/.." || exit 1
T="$(mktemp -d)"
trap 'rm -rf "$T"' EXIT
failures=0
check() { if eval "$2"; then echo "ok    $1"; else echo "FAIL  $1"; failures=$((failures + 1)); fi; }

export HOME="$T/home" XDG_DATA_HOME="$T/home/.local/share" XDG_CONFIG_HOME="$T/home/.config"
export ARCHIVUM_API_URL="file://$T/api" ARCHIVUM_SKIP_DEPS=1 ARCHIVUM_ALLOW_ARCH=1
# GitLab part first: no update server.
export ARCHIVUM_UPDATES_URL=""
mkdir -p "$HOME" "$T/bin" "$T/api/releases/permalink" "$T/assets" "$T/upd"
export PATH="$T/bin:$PATH"
printf '#!/bin/sh\necho "systemctl $*" >> "%s/calls"\n' "$T" > "$T/bin/systemctl"
printf '#!/bin/sh\necho "notify $*" >> "%s/notes"\n' "$T" > "$T/bin/notify-send"
chmod +x "$T/bin/"*

fakeBinary() { # fakeBinary FILE VERSION
    printf '#!/bin/sh\n[ "$%s" = version ] && echo "archivum %s" && exit 0\nexit 0\n' 1 "$2" > "$1"
    chmod +x "$1"
}

publish() { # publish VERSION [bad]: a release whose binary prints VERSION
    fakeBinary "$T/assets/archivum-linux-amd64" "$1"
    (cd "$T/assets" && sha256sum archivum-linux-amd64 > SHA256SUMS)
    [[ ${2:-} == bad ]] && echo "x" >> "$T/assets/archivum-linux-amd64"
    cat > "$T/api/releases/permalink/latest" <<EOF
{"tag_name": "v$1", "assets": {"links": [
  {"name": "archivum-linux-amd64", "url": "file://$T/assets/archivum-linux-amd64"},
  {"name": "SHA256SUMS", "url": "file://$T/assets/SHA256SUMS"}]}}
EOF
}

BIN="$HOME/.local/bin/archivum"
INST="$XDG_DATA_HOME/archivum-installer/install.sh"
notes() { if [[ -f $T/notes ]]; then wc -l < "$T/notes"; else echo 0; fi; }
version() { "$BIN" version; }

publish 0.6.0
./install.sh install --token secret-token > "$T/out" 2>&1
check "install from the latest release" "[[ \$(version) == 'archivum 0.6.0' ]]"
check "menu entry points to the binary" "grep -qx 'Exec=$BIN' '$XDG_DATA_HOME/applications/archivum.desktop'"
check "icon installed" "[[ -s '$XDG_DATA_HOME/icons/hicolor/scalable/apps/archivum.svg' ]]"
check "installer copied for the timer" "[[ -x '$INST' ]]"
check "timer unit runs the installer's check" "grep -qx 'ExecStart=$INST check' '$XDG_CONFIG_HOME/systemd/user/archivum-update.service'"
check "timer enabled" "grep -q 'enable --now archivum-update.timer' '$T/calls'"
check "token saved with mode 600" "[[ \$(stat -c %a '$XDG_DATA_HOME/archivum-installer/token') == 600 ]]"
check "automatic updates off by default" "grep -q 'Automatic updates: off' '$T/out'"

"$INST" check > "$T/out" 2>&1
check "check: up to date, no notification" "grep -q 'up to date' '$T/out' && [[ \$(notes) == 0 ]]"

publish 0.7.0
"$INST" check > /dev/null 2>&1
check "check: new release notified" "[[ \$(notes) == 1 ]] && grep -q '0.7.0 is available' '$T/notes'"
check "check: not installed while auto-update is off" "[[ \$(version) == 'archivum 0.6.0' ]]"
"$INST" check > "$T/out" 2>&1
check "check: the same release is notified only once" "[[ \$(notes) == 1 ]] && grep -q 'already notified' '$T/out'"

"$INST" auto-update on > /dev/null
"$INST" check > /dev/null 2>&1
check "auto-update: check installs the new release" "[[ \$(version) == 'archivum 0.7.0' ]]"
check "auto-update: installation notified" "grep -q '0.7.0 installed' '$T/notes'"

publish 0.8.0 bad
"$INST" update > "$T/out" 2>&1
check "update: checksum mismatch refused, old version kept" \
    "grep -q 'Checksum mismatch' '$T/out' && [[ \$(\"\$BIN\" version) == 'archivum 0.7.0' ]]"

publish 0.7.0
"$INST" update > "$T/out" 2>&1
check "update: same version says up to date" "grep -q 'up to date' '$T/out'"

publish 0.8.0-beta
"$INST" update > "$T/out" 2>&1
check "update: a beta of the next version is installed" "[[ \$(version) == 'archivum 0.8.0-beta' ]]"
publish 0.8.0-beta.1
"$INST" update > "$T/out" 2>&1
check "update: beta -> beta.1" "[[ \$(version) == 'archivum 0.8.0-beta.1' ]]"
publish 0.8.0-beta
"$INST" update > "$T/out" 2>&1
check "update: an older beta is not installed" "grep -q 'up to date' '$T/out' && [[ \$(version) == 'archivum 0.8.0-beta.1' ]]"
publish 0.8.0
"$INST" update > "$T/out" 2>&1
check "update: beta -> final release" "[[ \$(version) == 'archivum 0.8.0' ]]"

fakeBinary "$T/dev-archivum" "0.9.0-beta-dev+abc"
./install.sh install --local "$T/dev-archivum" > /dev/null 2>&1
publish 0.9.0-beta
"$INST" update > "$T/out" 2>&1
check "dev build of a beta is not replaced by the same beta" "[[ \$(version) == 'archivum 0.9.0-beta-dev+abc' ]]"
publish 0.9.0
"$INST" update > "$T/out" 2>&1
check "dev build of a beta is updated to the final release" "[[ \$(version) == 'archivum 0.9.0' ]]"
publish 0.7.0
fakeBinary "$T/dev-archivum" "0.8.0-dev+abc"
./install.sh install --local "$T/dev-archivum" > /dev/null 2>&1
check "install --local" "[[ \$(version) == 'archivum 0.8.0-dev+abc' ]]"
"$INST" check > "$T/out" 2>&1
check "dev build of a newer base is not 'updated' to an older release" "[[ \$(version) == 'archivum 0.8.0-dev+abc' ]]"

mkdir -p "$XDG_CONFIG_HOME/archivum" "$XDG_DATA_HOME/archivum/backups" "$XDG_CONFIG_HOME/autostart"
touch "$XDG_DATA_HOME/archivum/backups/b.tar.gz" "$XDG_CONFIG_HOME/autostart/archivum.desktop"
"$INST" uninstall > /dev/null 2>&1
check "uninstall removes the program and its entries" \
    "[[ ! -e '$BIN' && ! -e '$XDG_DATA_HOME/applications/archivum.desktop' && ! -e '$XDG_CONFIG_HOME/autostart/archivum.desktop' && ! -e '$XDG_CONFIG_HOME/systemd/user/archivum-update.timer' && ! -e '$XDG_DATA_HOME/archivum-installer' ]]"
check "uninstall keeps settings and backups" "[[ -e '$XDG_DATA_HOME/archivum/backups/b.tar.gz' ]]"

./install.sh install --local "$T/dev-archivum" > /dev/null 2>&1
printf 'n\n' | ./install.sh uninstall --purge > /dev/null 2>&1
check "uninstall --purge answered no keeps the backups" "[[ -e '$XDG_DATA_HOME/archivum/backups/b.tar.gz' ]]"
printf 'y\n' | ./install.sh uninstall --purge > /dev/null 2>&1
check "uninstall --purge answered yes deletes settings and backups" \
    "[[ ! -e '$XDG_DATA_HOME/archivum' && ! -e '$XDG_CONFIG_HOME/archivum' ]]"

rm -f "$T/api/releases/permalink/latest"
./install.sh install > "$T/out" 2>&1
check "no release: clear error" "grep -q 'Could not read the latest release' '$T/out'"

# ---------- public update server (selfupdate /updates/v1/archivum) ----------
sha() { sha256sum "$1" | awk '{print $1}'; }
serve() { # serve VERSION [badbin|badscript]: the update server's latest answer
    local d="$T/upd/$1"
    mkdir -p "$d"
    fakeBinary "$d/archivum-linux-amd64" "$1"
    { cat install.sh; echo "# from the update server $1"; } > "$d/archivum-install.sh"
    printf '<svg xmlns="http://www.w3.org/2000/svg"><!-- %s --></svg>\n' "$1" > "$d/archivum-logo.svg"
    local bsha ssha
    bsha="$(sha "$d/archivum-linux-amd64")" ssha="$(sha "$d/archivum-install.sh")"
    [[ ${2:-} == badbin ]] && echo x >> "$d/archivum-linux-amd64"
    [[ ${2:-} == badscript ]] && echo "# tampered" >> "$d/archivum-install.sh"
    cat > "$T/upd/latest" <<EOF
{"app": "archivum", "version": "$1", "tag": "v$1", "assets": [
  {"name": "archivum-linux-amd64", "size": 1, "sha256": "$bsha", "url": "$1/archivum-linux-amd64"},
  {"name": "archivum-install.sh", "size": 1, "sha256": "$ssha", "url": "$1/archivum-install.sh"},
  {"name": "archivum-logo.svg", "size": 1, "sha256": "$(sha "$d/archivum-logo.svg")", "url": "$1/archivum-logo.svg"}]}
EOF
}
export ARCHIVUM_UPDATES_URL="file://$T/upd"
rm -rf "$XDG_DATA_HOME/archivum-installer"
serve 1.0.0
./install.sh install > "$T/out" 2>&1
check "update server: install without a token" "[[ \$(version) == 'archivum 1.0.0' ]] && [[ ! -e '$XDG_DATA_HOME/archivum-installer/token' ]]"

serve 1.1.0
rm -f "$XDG_DATA_HOME/icons/hicolor/scalable/apps/archivum.svg"
"$INST" update > "$T/out" 2>&1
check "update server: update installs the new binary" "[[ \$(version) == 'archivum 1.1.0' ]]"
check "update server: installer refreshed from the release" "grep -q 'from the update server 1.1.0' '$INST'"
check "update server: icon from the release" "grep -q '1.1.0' '$XDG_DATA_HOME/icons/hicolor/scalable/apps/archivum.svg'"

serve 1.2.0 badbin
"$INST" update > "$T/out" 2>&1
check "update server: binary checksum mismatch refused" "grep -q 'Checksum mismatch' '$T/out' && [[ \$(version) == 'archivum 1.1.0' ]]"

serve 1.3.0 badscript
"$INST" update > "$T/out" 2>&1
check "update server: tampered installer not taken, binary still updated" \
    "[[ \$(version) == 'archivum 1.3.0' ]] && grep -q 'from the update server 1.1.0' '$INST'"

serve 1.4.0-beta.2
"$INST" update > "$T/out" 2>&1
check "update server: beta release installed" "[[ \$(version) == 'archivum 1.4.0-beta.2' ]]"

printf '{"version": "1.4.0", "assets": [{"name": "archivum-linux-amd64", "sha256": "%s", "url": "https://evil.example/a"}]}\n' \
    "$(printf 'a%.0s' {1..64})" > "$T/upd/latest"
publish 1.4.0
"$INST" update > "$T/out" 2>&1
check "update server: file on another host refused -> GitLab release used" "[[ \$(version) == 'archivum 1.4.0' ]]"

rm -f "$T/upd/latest"
"$INST" check > "$T/out" 2>&1
check "update server down: falls back to GitLab" "grep -q 'up to date (latest: v1.4.0)' '$T/out'"

echo
if ((failures)); then echo "$failures test(s) failed"; exit 1; fi
echo "all tests passed"
