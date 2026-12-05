#!/usr/bin/env bash
# install_test.sh - black-box test of ./install.sh against a fake update
# server (file:// copy of selfupdate's /updates/v1/archivum), fake archivum
# binaries, systemctl and notify-send, in a temporary HOME.
# Usage: bash scripts/install_test.sh
set -uo pipefail
cd "$(dirname "$0")/.." || exit 1
T="$(mktemp -d)"
trap 'rm -rf "$T"' EXIT
failures=0
check() { if eval "$2"; then echo "ok    $1"; else echo "FAIL  $1"; failures=$((failures + 1)); fi; }

export HOME="$T/home" XDG_DATA_HOME="$T/home/.local/share" XDG_CONFIG_HOME="$T/home/.config"
export ARCHIVUM_SKIP_DEPS=1 ARCHIVUM_ALLOW_ARCH=1 ARCHIVUM_UPDATES_URL="file://$T/upd"
mkdir -p "$HOME" "$T/bin" "$T/upd"
export PATH="$T/bin:$PATH"
printf '#!/bin/sh\necho "systemctl $*" >> "%s/calls"\n' "$T" > "$T/bin/systemctl"
printf '#!/bin/sh\necho "notify $*" >> "%s/notes"\n' "$T" > "$T/bin/notify-send"
chmod +x "$T/bin/"*

fakeBinary() { # fakeBinary FILE VERSION: prints the version, logs other calls
    cat > "$1" <<EOF
#!/bin/sh
[ "\$1" = version ] && echo "archivum $2" && exit 0
echo "\$*" >> "$T/bincalls"
exit 0
EOF
    chmod +x "$1"
}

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

BIN="$HOME/.local/bin/archivum"
INST="$XDG_DATA_HOME/archivum-installer/install.sh"
UNITS="$XDG_CONFIG_HOME/systemd/user"
notes() { if [[ -f $T/notes ]]; then wc -l < "$T/notes"; else echo 0; fi; }
version() { "$BIN" version; }

# ---------- install ----------
mkdir -p "$XDG_DATA_HOME/archivum-installer"
echo old-secret > "$XDG_DATA_HOME/archivum-installer/token"
echo 0.5.0 > "$XDG_DATA_HOME/archivum-installer/last-notified"
serve 0.6.0
./install.sh install --token old-secret > "$T/out" 2>&1
check "install from the update server" "[[ \$(version) == 'archivum 0.6.0' ]]"
check "menu entry points to the binary" "grep -qx 'Exec=$BIN' '$XDG_DATA_HOME/applications/archivum.desktop'"
check "icon installed" "[[ -s '$XDG_DATA_HOME/icons/hicolor/scalable/apps/archivum.svg' ]]"
check "installer copied for later runs" "[[ -x '$INST' ]]"
check "--token is ignored with a note" "grep -q 'token is not needed' '$T/out'"
check "old GitLab token and notify state removed" \
    "[[ ! -e '$XDG_DATA_HOME/archivum-installer/token' && ! -e '$XDG_DATA_HOME/archivum-installer/last-notified' ]] && grep -q 'Removed the saved GitLab token' '$T/out'"
check "automatic updates off by default, no timer" \
    "grep -q 'Automatic updates: off' '$T/out' && [[ ! -e '$UNITS/archivum-update.timer' ]]"

"$INST" check > "$T/out" 2>&1
check "check: up to date" "grep -q 'up to date (latest: v0.6.0)' '$T/out'"

serve 0.7.0
"$INST" check > "$T/out" 2>&1
check "check: new release reported, not installed, no notification (the tray app notifies)" \
    "grep -q '0.7.0 is available' '$T/out' && [[ \$(version) == 'archivum 0.6.0' && \$(notes) == 0 ]]"

mkdir -p "$UNITS" && touch "$UNITS/archivum-update.timer" "$UNITS/archivum-update.service"
"$INST" check > /dev/null 2>&1
check "check: an old notify-only timer is removed when auto-update is off" "[[ ! -e '$UNITS/archivum-update.timer' ]]"

"$INST" auto-update on > /dev/null
check "auto-update on: timer runs the installer's check" \
    "grep -qx 'ExecStart=$INST check' '$UNITS/archivum-update.service' && grep -q 'enable --now archivum-update.timer' '$T/calls'"
"$INST" check > /dev/null 2>&1
check "auto-update: check installs the new release" "[[ \$(version) == 'archivum 0.7.0' ]]"
check "auto-update: installation notified" "grep -q '0.7.0 installed' '$T/notes'"
"$INST" auto-update off > /dev/null
check "auto-update off: timer removed" "[[ ! -e '$UNITS/archivum-update.timer' ]]"

# ---------- update ----------
serve 0.8.0 badbin
"$INST" update > "$T/out" 2>&1
check "update: checksum mismatch refused, old version kept" \
    "grep -q 'Checksum mismatch' '$T/out' && [[ \$(version) == 'archivum 0.7.0' ]]"

serve 0.7.0
"$INST" update > "$T/out" 2>&1
check "update: same version says up to date" "grep -q 'up to date' '$T/out'"

serve 0.8.0-beta
"$INST" update > /dev/null 2>&1
check "update: a beta of the next version is installed" "[[ \$(version) == 'archivum 0.8.0-beta' ]]"
serve 0.8.0-beta.1
"$INST" update > /dev/null 2>&1
check "update: beta -> beta.1" "[[ \$(version) == 'archivum 0.8.0-beta.1' ]]"
serve 0.8.0-beta
"$INST" update > "$T/out" 2>&1
check "update: an older beta is not installed" "grep -q 'up to date' '$T/out' && [[ \$(version) == 'archivum 0.8.0-beta.1' ]]"
serve 0.8.0
"$INST" update > /dev/null 2>&1
check "update: beta -> final release" "[[ \$(version) == 'archivum 0.8.0' ]]"

serve 0.9.0
rm -f "$XDG_DATA_HOME/icons/hicolor/scalable/apps/archivum.svg"
"$INST" update > /dev/null 2>&1
check "update: installer refreshed from the release" "grep -q 'from the update server 0.9.0' '$INST'"
check "update: icon from the release" "grep -q '0.9.0' '$XDG_DATA_HOME/icons/hicolor/scalable/apps/archivum.svg'"
serve 0.10.0 badscript
"$INST" update > /dev/null 2>&1
check "update: tampered installer not taken, binary still updated" \
    "[[ \$(version) == 'archivum 0.10.0' ]] && grep -q 'from the update server 0.9.0' '$INST'"

printf '{"version": "0.11.0", "assets": [{"name": "archivum-linux-amd64", "sha256": "%s", "url": "https://evil.example/a"}]}\n' \
    "$(printf 'a%.0s' {1..64})" > "$T/upd/latest"
"$INST" update > "$T/out" 2>&1
check "update: a file on another host is refused" "grep -q 'Could not read the latest release' '$T/out' && [[ \$(version) == 'archivum 0.10.0' ]]"

# ---------- source builds ----------
fakeBinary "$T/dev-archivum" "0.11.0-beta-dev+abc"
./install.sh install --local "$T/dev-archivum" > /dev/null 2>&1
serve 0.11.0-beta
"$INST" update > /dev/null 2>&1
check "dev build of a beta is not replaced by the same beta" "[[ \$(version) == 'archivum 0.11.0-beta-dev+abc' ]]"
serve 0.11.0
"$INST" update > /dev/null 2>&1
check "dev build of a beta is updated to the final release" "[[ \$(version) == 'archivum 0.11.0' ]]"
fakeBinary "$T/dev-archivum" "0.12.0-dev+abc"
./install.sh install --local "$T/dev-archivum" > /dev/null 2>&1
check "install --local" "[[ \$(version) == 'archivum 0.12.0-dev+abc' ]]"
"$INST" check > /dev/null 2>&1
check "dev build of a newer base is not 'updated' to an older release" "[[ \$(version) == 'archivum 0.12.0-dev+abc' ]]"

# ---------- uninstall ----------
mkdir -p "$XDG_CONFIG_HOME/archivum" "$XDG_DATA_HOME/archivum/backups" "$XDG_CONFIG_HOME/autostart"
touch "$XDG_DATA_HOME/archivum/backups/b.tar.gz" "$XDG_CONFIG_HOME/autostart/archivum.desktop"
"$INST" auto-update on > /dev/null
"$INST" uninstall > /dev/null 2>&1
check "uninstall gives curseforge:// links back first" "grep -qx 'curseforge-links off' '$T/bincalls'"
check "uninstall removes the program and its entries" \
    "[[ ! -e '$BIN' && ! -e '$XDG_DATA_HOME/applications/archivum.desktop' && ! -e '$XDG_CONFIG_HOME/autostart/archivum.desktop' && ! -e '$UNITS/archivum-update.timer' && ! -e '$XDG_DATA_HOME/archivum-installer' ]]"
check "uninstall keeps settings and backups" "[[ -e '$XDG_DATA_HOME/archivum/backups/b.tar.gz' ]]"

./install.sh install --local "$T/dev-archivum" > /dev/null 2>&1
printf 'n\n' | ./install.sh uninstall --purge > /dev/null 2>&1
check "uninstall --purge answered no keeps the backups" "[[ -e '$XDG_DATA_HOME/archivum/backups/b.tar.gz' ]]"
printf 'y\n' | ./install.sh uninstall --purge > /dev/null 2>&1
check "uninstall --purge answered yes deletes settings and backups" \
    "[[ ! -e '$XDG_DATA_HOME/archivum' && ! -e '$XDG_CONFIG_HOME/archivum' ]]"

# ---------- one-line install (curl ... | bash) ----------
serve 1.0.0
(cd "$T" && bash -s install < "$OLDPWD/install.sh") > "$T/out" 2>&1
check "piped install: binary from the server" "[[ \$(version) == 'archivum 1.0.0' ]]"
check "piped install: installer copy comes from the release" "grep -q 'from the update server 1.0.0' '$INST'"
check "piped install: icon from the release" "grep -q '1.0.0' '$XDG_DATA_HOME/icons/hicolor/scalable/apps/archivum.svg'"
"$INST" uninstall > /dev/null 2>&1
(cd "$T" && bash < "$OLDPWD/install.sh") > /dev/null 2>&1
check "piped with no command = install" "[[ \$(version) == 'archivum 1.0.0' ]]"

# ---------- errors ----------
rm -f "$T/upd/latest"
./install.sh install > "$T/out" 2>&1
check "no release: clear error" "grep -q 'Could not read the latest release' '$T/out'"
ARCHIVUM_UPDATES_URL="" ./install.sh install > "$T/out" 2>&1
check "no update server: points at --build / --local" "grep -q 'Use --build or --local' '$T/out'"
"$INST" check > "$T/out" 2>&1
check "check offline: no error" "grep -q 'No release information' '$T/out'"

echo
if ((failures)); then echo "$failures test(s) failed"; exit 1; fi
echo "all tests passed"
