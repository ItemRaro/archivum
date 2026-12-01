#!/usr/bin/env bash
# install.sh - install, update and remove archivum on Linux (per user, no root).
#
#   ./install.sh install [--auto-update] [--build | --local FILE] [--token TOKEN]
#   ./install.sh update             install the latest release now
#   ./install.sh check              look for a new release; notify (and install
#                                   it when automatic updates are on). The
#                                   daily timer runs this.
#   ./install.sh auto-update on|off
#   ./install.sh status
#   ./install.sh uninstall [--purge]
#
# Sources: the latest GitLab release (default), --build (./build.sh in this
# clone, then install dist/archivum) or --local FILE (a binary you built).
# While the repository is private, the release download needs a GitLab token
# with read_api: --token TOKEN, or $ARCHIVUM_TOKEN. It is saved (mode 600)
# for the update checks.
#
# What it installs (all under your home):
#   ~/.local/bin/archivum                          the program
#   ~/.local/share/applications/archivum.desktop   app menu entry
#   ~/.local/share/icons/hicolor/scalable/apps/archivum.svg
#   ~/.local/share/archivum-installer/             this script + settings
#   ~/.config/systemd/user/archivum-update.{service,timer}   daily check
# Your settings (~/.config/archivum) and backups (~/.local/share/archivum)
# are only removed by `uninstall --purge`, after asking.
set -euo pipefail

readonly GITLAB_URL="${ARCHIVUM_GITLAB_URL:-https://shiva.ddns.net}"
readonly PROJECT="${ARCHIVUM_PROJECT:-aerona-bot%2Farchivum}"
readonly API_URL="${ARCHIVUM_API_URL:-$GITLAB_URL/api/v4/projects/$PROJECT}"
readonly ASSET="archivum-linux-amd64"

readonly DATA_HOME="${XDG_DATA_HOME:-$HOME/.local/share}"
readonly CONFIG_HOME="${XDG_CONFIG_HOME:-$HOME/.config}"
readonly BIN_DIR="${ARCHIVUM_BIN_DIR:-$HOME/.local/bin}"
readonly BIN="$BIN_DIR/archivum"
readonly INSTALLER_DIR="$DATA_HOME/archivum-installer"
readonly INSTALLER="$INSTALLER_DIR/install.sh"
readonly TOKEN_FILE="$INSTALLER_DIR/token"
readonly AUTO_FILE="$INSTALLER_DIR/auto-update"
readonly NOTIFIED_FILE="$INSTALLER_DIR/last-notified"
readonly DESKTOP_FILE="$DATA_HOME/applications/archivum.desktop"
readonly ICON_FILE="$DATA_HOME/icons/hicolor/scalable/apps/archivum.svg"
readonly UNIT_DIR="$CONFIG_HOME/systemd/user"
readonly APP_AUTOSTART="$CONFIG_HOME/autostart/archivum.desktop"
readonly APP_CONFIG="$CONFIG_HOME/archivum"
readonly APP_DATA="$DATA_HOME/archivum"
SOURCE_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
readonly SOURCE_DIR

if [[ -t 1 ]]; then
    BOLD=$'\e[1m' GREEN=$'\e[32m' YELLOW=$'\e[33m' RED=$'\e[31m' RESET=$'\e[0m'
else
    BOLD="" GREEN="" YELLOW="" RED="" RESET=""
fi
info() { printf '%s==>%s %s%s%s\n' "$GREEN" "$RESET" "$BOLD" "$*" "$RESET"; }
warn() { printf '%s==> WARNING:%s %s\n' "$YELLOW" "$RESET" "$*" >&2; }
die()  { printf '%s==> ERROR:%s %s\n' "$RED" "$RESET" "$*" >&2; exit 1; }

confirm() { # confirm "question" default(y|n); no terminal = the default
    local answer prompt="[y/N]"
    [[ $2 == y ]] && prompt="[Y/n]"
    printf '%s %s ' "$1" "$prompt"
    if ! read -r answer; then echo; answer=""; fi
    answer="${answer:-$2}"
    [[ ${answer,,} == y* ]]
}

usage() { sed -n '2,25p' "$0" | sed 's/^# \{0,1\}//'; }

# ---------- token / API ----------
token() {
    if [[ -n ${ARCHIVUM_TOKEN:-} ]]; then printf '%s' "$ARCHIVUM_TOKEN"
    elif [[ -r $TOKEN_FILE ]]; then cat "$TOKEN_FILE"
    fi
}

saveToken() {
    mkdir -p "$INSTALLER_DIR"
    (umask 077 && printf '%s' "$1" > "$TOKEN_FILE")
}

fetch() { # fetch URL OUTFILE: GET with the token when there is one
    local url=$1 out=$2 t
    t="$(token)"
    # The token goes in through a header file, never on the command line
    if [[ -n $t && $url == http* ]]; then
        curl -fsSL --retry 3 --connect-timeout 15 -H @<(printf 'PRIVATE-TOKEN: %s\n' "$t") -o "$out" "$url"
    else
        curl -fsSL --retry 3 --connect-timeout 15 -o "$out" "$url"
    fi
}

# latestRelease DIR: writes DIR/release.json, prints "tag binaryUrl sumsUrl"
latestRelease() {
    local dir=$1
    command -v python3 >/dev/null || die "python3 is needed to read the release information."
    fetch "$API_URL/releases/permalink/latest" "$dir/release.json" 2>/dev/null || return 1
    python3 - "$dir/release.json" "$ASSET" <<'PY'
import json, sys
release = json.load(open(sys.argv[1]))
links = {link["name"]: link.get("url") or link.get("direct_asset_url")
         for link in release.get("assets", {}).get("links", [])}
if sys.argv[2] not in links or "SHA256SUMS" not in links:
    sys.exit(2)
print(release["tag_name"], links[sys.argv[2]], links["SHA256SUMS"])
PY
}

installedVersion() { # "0.6.0" or "0.6.0-dev+abc", empty when not installed
    [[ -x $BIN ]] || return 0
    "$BIN" version 2>/dev/null | awk '{print $2}' || true
}

isNewer() { # isNewer CANDIDATE INSTALLED: the release is newer than the base version installed
    local candidate=${1#v} installed=${2%%-*}
    [[ -z $installed ]] && return 0
    [[ $candidate != "$installed" && $(printf '%s\n%s\n' "$candidate" "$installed" | sort -V | tail -1) == "$candidate" ]]
}

# ---------- dependencies ----------
checkRuntime() {
    [[ $(uname -m) == x86_64 ]] || [[ -n ${ARCHIVUM_ALLOW_ARCH:-} ]] ||
        die "Releases are built for x86_64 only. Build from source: ./install.sh install --build"
    if ldconfig -p 2>/dev/null | grep -q 'libwebkit2gtk-4.1\.so' &&
       ldconfig -p 2>/dev/null | grep -q 'libgtk-3\.so'; then
        return 0
    fi
    [[ -n ${ARCHIVUM_SKIP_DEPS:-} ]] && return 0
    local command=""
    if command -v pacman >/dev/null; then command="sudo pacman -S --needed gtk3 webkit2gtk-4.1"
    elif command -v apt-get >/dev/null; then command="sudo apt-get install -y libgtk-3-0 libwebkit2gtk-4.1-0"
    elif command -v dnf >/dev/null; then command="sudo dnf install -y gtk3 webkit2gtk4.1"
    elif command -v zypper >/dev/null; then command="sudo zypper install -y libgtk-3-0 libwebkit2gtk-4_1-0"
    fi
    warn "archivum's window needs GTK 3 and WebKitGTK 4.1, which are not installed."
    [[ -n $command ]] || die "Install GTK 3 and WebKitGTK 4.1 with your package manager, then run this again."
    echo "    $command"
    if confirm "Install them now?" y; then
        $command || die "Installing the dependencies failed."
    else
        warn "Continuing without them: the command line works, the window won't open."
    fi
}

# ---------- install pieces ----------
installBinary() { # installBinary FILE VERSION_LABEL
    local file=$1 temporary
    "$file" version >/dev/null 2>&1 || die "$file doesn't run (wrong architecture or missing libraries?)"
    mkdir -p "$BIN_DIR"
    temporary="$(mktemp "$BIN_DIR/.archivum.XXXXXX")"
    install -m 755 "$file" "$temporary"
    mv -f "$temporary" "$BIN"      # atomic: a running archivum keeps its old copy
    info "Installed $("$BIN" version) to $BIN"
}

installIcon() { # installIcon REF: from this clone, else from the repository at REF
    mkdir -p "$(dirname "$ICON_FILE")"
    local local="$SOURCE_DIR/internal/wui/frontend/img/logo.svg"
    if [[ -f $local ]]; then
        install -m 644 "$local" "$ICON_FILE"
    elif [[ -n ${1:-} ]] && fetch "$API_URL/repository/files/internal%2Fwui%2Ffrontend%2Fimg%2Flogo.svg/raw?ref=$1" "$ICON_FILE.tmp" 2>/dev/null; then
        mv -f "$ICON_FILE.tmp" "$ICON_FILE"
    else
        rm -f "$ICON_FILE.tmp"; warn "Could not get the icon; the menu entry uses a generic one."
    fi
}

installDesktopEntry() {
    mkdir -p "$(dirname "$DESKTOP_FILE")"
    cat > "$DESKTOP_FILE" <<EOF
[Desktop Entry]
Type=Application
Name=archivum
GenericName=WoW backup and addon manager
Comment=Back up, restore and sync World of Warcraft settings and addons
Exec=$BIN
Icon=archivum
Terminal=false
Categories=Game;Utility;
Keywords=wow;warcraft;addons;backup;wtf;
StartupWMClass=archivum
EOF
    if command -v update-desktop-database >/dev/null; then
        update-desktop-database -q "$(dirname "$DESKTOP_FILE")" 2>/dev/null || true
    fi
}

installSelf() { # keep a copy of this script for the timer and later runs
    mkdir -p "$INSTALLER_DIR"
    if [[ $(realpath "$0") != "$(realpath -m "$INSTALLER")" ]]; then
        install -m 755 "$0" "$INSTALLER"
    fi
}

installTimer() {
    mkdir -p "$UNIT_DIR"
    cat > "$UNIT_DIR/archivum-update.service" <<EOF
[Unit]
Description=Check for a new archivum release
After=network-online.target

[Service]
Type=oneshot
ExecStart=$INSTALLER check
EOF
    cat > "$UNIT_DIR/archivum-update.timer" <<'EOF'
[Unit]
Description=Daily check for a new archivum release

[Timer]
OnStartupSec=10min
OnCalendar=daily
RandomizedDelaySec=1h
Persistent=true

[Install]
WantedBy=timers.target
EOF
    if systemctl --user daemon-reload 2>/dev/null && systemctl --user enable --now archivum-update.timer >/dev/null 2>&1; then
        info "Daily release check on (archivum-update.timer)"
    else
        warn "No systemd user session: the daily check starts at your next login."
    fi
}

notify() { # notify TITLE BODY: desktop notification, best effort
    if command -v notify-send >/dev/null; then
        notify-send -a archivum -i archivum "$1" "$2" 2>/dev/null && return 0
    fi
    if command -v gdbus >/dev/null; then
        gdbus call --session --dest org.freedesktop.Notifications \
            --object-path /org/freedesktop/Notifications --method org.freedesktop.Notifications.Notify \
            archivum 0 archivum "$1" "$2" '[]' '{}' 10000 >/dev/null 2>&1 || true
    fi
    printf '%s: %s\n' "$1" "$2"
}

# downloadRelease DIR -> prints the tag; DIR/archivum is the checked binary
downloadRelease() {
    local dir=$1 tag url sums expected
    read -r tag url sums < <(latestRelease "$dir") ||
        die "Could not read the latest release (no release yet, no network, or a token is needed: --token / \$ARCHIVUM_TOKEN)."
    fetch "$url" "$dir/archivum" || die "Downloading $ASSET failed."
    fetch "$sums" "$dir/SHA256SUMS" || die "Downloading SHA256SUMS failed."
    expected="$(awk -v f="$ASSET" '$2 == f || $2 == "*" f {print $1}' "$dir/SHA256SUMS")"
    [[ -n $expected ]] || die "SHA256SUMS has no line for $ASSET."
    [[ $(sha256sum "$dir/archivum" | awk '{print $1}') == "$expected" ]] || die "Checksum mismatch for $ASSET: not installed."
    chmod 755 "$dir/archivum"
    printf '%s\n' "$tag"
}

# ---------- commands ----------
WORK=""
workDir() { # one temporary dir per run, removed at exit
    if [[ -z $WORK ]]; then
        WORK="$(mktemp -d)"
        trap 'rm -rf "$WORK"' EXIT
    fi
}

cmdInstall() {
    local source=release file="" autoUpdate="" tag=""
    while (($#)); do
        case $1 in
            --auto-update) autoUpdate=on ;;
            --build) source=build ;;
            --local) source=local; file=${2:-}; shift ;;
            --token) [[ -n ${2:-} ]] || die "--token needs a value"; saveToken "$2"; shift ;;
            *) die "unknown option: $1" ;;
        esac
        shift
    done
    checkRuntime
    workDir
    case $source in
        build)
            [[ -x $SOURCE_DIR/build.sh ]] || die "--build works only from a clone of the repository."
            (cd "$SOURCE_DIR" && ./build.sh) || die "Build failed."
            installBinary "$SOURCE_DIR/dist/archivum" ;;
        local)
            [[ -f $file ]] || die "--local needs an existing file"
            installBinary "$file" ;;
        release)
            tag="$(downloadRelease "$WORK")" || exit 1
            installBinary "$WORK/archivum" ;;
    esac
    installSelf
    installIcon "$tag"
    installDesktopEntry
    [[ -n $autoUpdate ]] && echo on > "$AUTO_FILE"
    installTimer
    case ":$PATH:" in *":$BIN_DIR:"*) ;; *) warn "$BIN_DIR is not in your PATH; the app menu entry works anyway." ;; esac
    info "Done. Open archivum from the app menu or run: archivum"
    if [[ -f $AUTO_FILE ]]; then
        info "Automatic updates: on"
    else
        info "Automatic updates: off (new releases are notified; turn on with: $INSTALLER auto-update on)"
    fi
}

cmdUpdate() {
    local tag current
    workDir
    current="$(installedVersion)"
    tag="$(downloadRelease "$WORK")" || exit 1
    if ! isNewer "$tag" "$current"; then
        info "archivum $current is up to date (latest release: $tag)."
        return 0
    fi
    installBinary "$WORK/archivum"
    installIcon "$tag"
    # Refresh this script from the release too (when it parses)
    if fetch "$API_URL/repository/files/install.sh/raw?ref=$tag" "$WORK/install.sh" 2>/dev/null && bash -n "$WORK/install.sh"; then
        mkdir -p "$INSTALLER_DIR" && install -m 755 "$WORK/install.sh" "$INSTALLER"
    fi
    echo "${tag#v}" > "$NOTIFIED_FILE"
    if pgrep -u "$(id -u)" -x archivum >/dev/null 2>&1; then
        notify "archivum ${tag#v} installed" "Close archivum (tray > Quit) and open it again to use the new version."
    else
        notify "archivum ${tag#v} installed" "Updated from $current."
    fi
}

cmdCheck() {
    local tag url sums current
    workDir
    current="$(installedVersion)"
    read -r tag url sums < <(latestRelease "$WORK") || { echo "No release information (offline?)."; return 0; }
    if ! isNewer "$tag" "$current"; then
        echo "archivum $current is up to date (latest: $tag)."
        return 0
    fi
    if [[ -f $AUTO_FILE ]]; then
        cmdUpdate
        return
    fi
    if [[ $(cat "$NOTIFIED_FILE" 2>/dev/null) != "${tag#v}" ]]; then
        notify "archivum ${tag#v} is available" "You have $current. Update with: $INSTALLER update"
        mkdir -p "$INSTALLER_DIR" && echo "${tag#v}" > "$NOTIFIED_FILE"
    else
        echo "archivum ${tag#v} is available (already notified)."
    fi
}

cmdAutoUpdate() {
    mkdir -p "$INSTALLER_DIR"
    case ${1:-} in
        on)  echo on > "$AUTO_FILE"; info "Automatic updates on: the daily check installs new releases." ;;
        off) rm -f "$AUTO_FILE"; info "Automatic updates off: new releases are only notified." ;;
        *)   die "usage: install.sh auto-update on|off" ;;
    esac
}

cmdStatus() {
    local version
    version="$(installedVersion)"
    echo "archivum:          ${version:-not installed}${version:+ ($BIN)}"
    echo "automatic updates: $([[ -f $AUTO_FILE ]] && echo on || echo off)"
    echo "release check:     $(systemctl --user is-enabled archivum-update.timer 2>/dev/null || echo off)"
    echo "token saved:       $([[ -s $TOKEN_FILE ]] && echo yes || echo no)"
    echo "settings:          $APP_CONFIG"
    echo "backups/data:      $APP_DATA"
}

cmdUninstall() {
    local purge=0
    [[ ${1:-} == --purge ]] && purge=1
    info "Removing archivum"
    pkill -u "$(id -u)" -x archivum 2>/dev/null || true
    systemctl --user disable --now archivum-update.timer >/dev/null 2>&1 || true
    rm -f "$UNIT_DIR/archivum-update.service" "$UNIT_DIR/archivum-update.timer"
    systemctl --user daemon-reload >/dev/null 2>&1 || true
    rm -f "$BIN" "$DESKTOP_FILE" "$ICON_FILE" "$APP_AUTOSTART"
    if command -v update-desktop-database >/dev/null; then
        update-desktop-database -q "$(dirname "$DESKTOP_FILE")" 2>/dev/null || true
    fi
    rm -rf "$INSTALLER_DIR"
    info "Program, menu entry, icon, start-with-system entry and release check removed."
    if ((purge)); then
        warn "--purge deletes your settings ($APP_CONFIG) AND ALL BACKUPS ($APP_DATA)."
        warn "Backups in your game folder (WTF) and in a second backup folder you picked are not touched."
        if confirm "Delete them?" n; then
            rm -rf "$APP_CONFIG" "$APP_DATA"
            info "Settings and backups deleted."
        else
            info "Kept settings and backups."
        fi
    else
        info "Kept your settings ($APP_CONFIG) and backups ($APP_DATA). Remove them with: uninstall --purge"
    fi
}

main() {
    local command=${1:-}
    (($#)) && shift
    case $command in
        install)     cmdInstall "$@" ;;
        update)      cmdUpdate ;;
        check)       cmdCheck ;;
        auto-update) cmdAutoUpdate "$@" ;;
        status)      cmdStatus ;;
        uninstall)   cmdUninstall "$@" ;;
        -h|--help|help|"") usage ;;
        *) usage; exit 2 ;;
    esac
}

main "$@"
