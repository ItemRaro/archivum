#!/usr/bin/env bash
# install.sh - install, update and remove archivum on Linux (per user, no root).
#
#   install.sh install [--auto-update] [--build | --local FILE]
#   install.sh update               install the latest release now
#   install.sh check                is there a newer release? (with automatic
#                                   updates on, the daily timer runs this and
#                                   installs it)
#   install.sh auto-update on|off
#   install.sh status
#   install.sh uninstall [--purge]
#
# One-line install:
#   curl -fsSL https://releases.archivum.occuria.com.br/updates/v1/archivum/latest/archivum-install.sh | bash -s install
#
# Releases come from archivum's public update server (no account, no token;
# $ARCHIVUM_UPDATES_URL overrides it). Every file is checked against the
# server's SHA-256 before it is used. --build builds this clone with
# ./build.sh; --local FILE installs a binary you built.
#
# New versions: the archivum tray app checks once a day and notifies you.
# With --auto-update (or `auto-update on`) a daily systemd user timer also
# installs them by itself.
#
# What it installs (all under your home):
#   ~/.local/bin/archivum                          the program
#   ~/.local/share/applications/archivum.desktop   app menu entry
#   ~/.local/share/icons/hicolor/scalable/apps/archivum.svg
#   ~/.local/share/archivum-installer/             this script + settings
#   ~/.config/systemd/user/archivum-update.{service,timer}   (auto-update only)
# Your settings (~/.config/archivum) and backups (~/.local/share/archivum)
# are only removed by `uninstall --purge`, after asking.
set -euo pipefail

readonly ASSET="archivum-linux-amd64"
readonly UPDATES_URL="${ARCHIVUM_UPDATES_URL-https://releases.archivum.occuria.com.br/updates/v1/archivum}"

readonly DATA_HOME="${XDG_DATA_HOME:-$HOME/.local/share}"
readonly CONFIG_HOME="${XDG_CONFIG_HOME:-$HOME/.config}"
readonly BIN_DIR="${ARCHIVUM_BIN_DIR:-$HOME/.local/bin}"
readonly BIN="$BIN_DIR/archivum"
readonly INSTALLER_DIR="$DATA_HOME/archivum-installer"
readonly INSTALLER="$INSTALLER_DIR/install.sh"
readonly AUTO_FILE="$INSTALLER_DIR/auto-update"
readonly DESKTOP_FILE="$DATA_HOME/applications/archivum.desktop"
readonly ICON_FILE="$DATA_HOME/icons/hicolor/scalable/apps/archivum.svg"
readonly UNIT_DIR="$CONFIG_HOME/systemd/user"
readonly APP_AUTOSTART="$CONFIG_HOME/autostart/archivum.desktop"
readonly APP_CONFIG="$CONFIG_HOME/archivum"
readonly APP_DATA="$DATA_HOME/archivum"
# Left behind by installers up to 0.6.0-beta (GitLab token, notification state).
readonly OLD_FILES=("$INSTALLER_DIR/token" "$INSTALLER_DIR/last-notified")
# Piped into bash (curl ... | bash) there is no script file and no clone.
if [[ -f ${BASH_SOURCE[0]:-} ]]; then
    SOURCE_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
else
    SOURCE_DIR=""
fi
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
    if [[ -z $SOURCE_DIR && -r /dev/tty ]]; then
        # curl ... | bash: stdin is the script itself, ask the terminal
        read -r answer < /dev/tty || { echo; answer=""; }
    elif ! read -r answer; then
        echo; answer=""
    fi
    answer="${answer:-$2}"
    [[ ${answer,,} == y* ]]
}

usage() {
    if [[ -n $SOURCE_DIR ]]; then
        sed -n '2,32p' "${BASH_SOURCE[0]}" | sed 's/^# \{0,1\}//'
    else
        echo "usage: install.sh install [--auto-update] | update | check | auto-update on|off | status | uninstall [--purge]"
    fi
}

# ---------- release information ----------
fetchPublic() { # fetchPublic URL OUTFILE (https only; file:// for tests)
    curl -fsSL --retry 3 --connect-timeout 15 --proto '=https,file' -o "$2" "$1"
}

# latestRelease DIR: the update server's /latest -> DIR/release.env
latestRelease() {
    local dir=$1
    [[ -n $UPDATES_URL ]] || return 1
    command -v python3 >/dev/null || die "python3 is needed to read the release information."
    fetchPublic "$UPDATES_URL/latest" "$dir/latest.json" 2>/dev/null || return 1
    python3 - "$dir/latest.json" "$UPDATES_URL/latest" "$ASSET" > "$dir/release.env" <<'PY'
import json, re, sys, urllib.parse
d = json.load(open(sys.argv[1]))
version = d.get("version", "")
if not re.fullmatch(r"\d+\.\d+\.\d+(-(alpha|beta|rc)(\.\d+)?)?", version):
    sys.exit(2)
assets = {a.get("name"): a for a in d.get("assets", [])}
out = ["TAG=v" + version]
for key, name, required in (("BIN", sys.argv[3], True),
                            ("SCRIPT", "archivum-install.sh", False),
                            ("ICON", "archivum-logo.svg", False)):
    a = assets.get(name)
    if not a:
        if required:
            sys.exit(2)
        continue
    sha = str(a.get("sha256", ""))
    url = urllib.parse.urljoin(sys.argv[2], str(a.get("url", "")))
    base, got = urllib.parse.urlsplit(sys.argv[2]), urllib.parse.urlsplit(url)
    if (got.scheme, got.netloc) != (base.scheme, base.netloc):
        sys.exit(2)  # files only from the update server itself
    if not re.fullmatch(r"[0-9a-f]{64}", sha) or not re.fullmatch(r"(https?|file)://[A-Za-z0-9._~:/%+@-]+", url):
        sys.exit(2)
    out += [key + "_URL=" + url, key + "_SHA=" + sha]
print("\n".join(out))
PY
}

# loadRelease DIR: DIR/release.env -> R_* variables (read, never sourced)
loadRelease() {
    local key value
    R_TAG="" R_BIN_URL="" R_BIN_SHA="" R_SCRIPT_URL="" R_SCRIPT_SHA="" R_ICON_URL="" R_ICON_SHA=""
    while IFS='=' read -r key value; do
        case $key in
            TAG|BIN_URL|BIN_SHA|SCRIPT_URL|SCRIPT_SHA|ICON_URL|ICON_SHA) printf -v "R_$key" '%s' "$value" ;;
        esac
    done < "$1/release.env"
}

sha256Of() { sha256sum "$1" | awk '{print $1}'; }

# fetchChecked URL OUT SHA: download, kept only when the SHA-256 matches
fetchChecked() {
    fetchPublic "$1" "$2.tmp" 2>/dev/null || { rm -f "$2.tmp"; return 1; }
    if [[ $(sha256Of "$2.tmp") != "$3" ]]; then
        rm -f "$2.tmp"; warn "Checksum mismatch for $(basename "$2"): not used."; return 1
    fi
    mv -f "$2.tmp" "$2"
}

installedVersion() { # "0.6.0", "0.6.0-beta" or "0.6.0-dev+abc", empty when not installed
    [[ -x $BIN ]] || return 0
    "$BIN" version 2>/dev/null | awk '{print $2}' || true
}

verKey() { # verKey 0.6.0-beta.2 -> 0.6.0.2.2 (sortable with sort -V; final = rank 4, after rc)
    local v=$1 rank=4 n=0
    [[ $v =~ ^([0-9]+\.[0-9]+\.[0-9]+)(-(alpha|beta|rc)(\.([0-9]+))?)?$ ]] || return 1
    case ${BASH_REMATCH[3]} in alpha) rank=1 ;; beta) rank=2 ;; rc) rank=3 ;; esac
    [[ -n ${BASH_REMATCH[5]} ]] && n=${BASH_REMATCH[5]}
    printf '%s.%s.%s\n' "${BASH_REMATCH[1]}" "$rank" "$n"
}

isNewer() { # isNewer CANDIDATE INSTALLED: the release is newer than the version installed
    # A source build ("0.6.0-beta-dev+abc") counts as the version it was built from.
    local candidate=${1#v} installed=${2%%-dev*} ck ik
    [[ -z $installed ]] && return 0
    ck=$(verKey "$candidate") || return 1
    ik=$(verKey "$installed") || return 1
    [[ $ck != "$ik" && $(printf '%s\n%s\n' "$ck" "$ik" | sort -V | tail -1) == "$ck" ]]
}

# ---------- dependencies ----------
checkRuntime() {
    [[ $(uname -m) == x86_64 ]] || [[ -n ${ARCHIVUM_ALLOW_ARCH:-} ]] ||
        die "Releases are built for x86_64 only. Build from source: ./install.sh install --build"
    local libs
    libs=$(ldconfig -p 2>/dev/null || true)
    if grep -q 'libwebkit2gtk-4.1\.so' <<< "$libs" && grep -q 'libgtk-3\.so' <<< "$libs"; then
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
installBinary() { # installBinary FILE
    local file=$1 temporary
    "$file" version >/dev/null 2>&1 || die "$file doesn't run (wrong architecture or missing libraries?)"
    mkdir -p "$BIN_DIR"
    temporary="$(mktemp "$BIN_DIR/.archivum.XXXXXX")"
    install -m 755 "$file" "$temporary"
    mv -f "$temporary" "$BIN"      # atomic: a running archivum keeps its old copy
    info "Installed $("$BIN" version) to $BIN"
}

installIcon() { # from this clone, else from the release (loadRelease)
    mkdir -p "$(dirname "$ICON_FILE")"
    local local="${SOURCE_DIR:+$SOURCE_DIR/internal/wui/frontend/img/logo.svg}"
    if [[ -n $local && -f $local ]]; then
        install -m 644 "$local" "$ICON_FILE"
    elif [[ -n ${R_ICON_URL:-} ]] && fetchChecked "$R_ICON_URL" "$ICON_FILE" "$R_ICON_SHA"; then
        chmod 644 "$ICON_FILE"
    elif [[ ! -f $ICON_FILE ]]; then
        warn "Could not get the icon; the menu entry uses a generic one."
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

# installSelf DIR: keep a copy of this script for the timer and later runs:
# this file, else the release's installer (checked), downloaded into DIR
installSelf() {
    mkdir -p "$INSTALLER_DIR"
    local f
    for f in "${OLD_FILES[@]}"; do
        if [[ -e $f ]]; then
            rm -f "$f"
            [[ $f == */token ]] && info "Removed the saved GitLab token (not needed any more)."
        fi
    done
    if [[ -n $SOURCE_DIR ]]; then
        if [[ $(realpath "${BASH_SOURCE[0]}") != "$(realpath -m "$INSTALLER")" ]]; then
            install -m 755 "${BASH_SOURCE[0]}" "$INSTALLER"
        fi
    elif [[ -n ${R_SCRIPT_URL:-} ]]; then
        refreshInstaller "$1"
    fi
    [[ -x $INSTALLER ]] || warn "Could not keep a copy of the installer; update with the one-line install command."
}

# refreshInstaller DIR: the release's installer (checked), when it parses
refreshInstaller() {
    local dir=$1
    [[ -n ${R_SCRIPT_URL:-} ]] || return 0
    if fetchChecked "$R_SCRIPT_URL" "$dir/install.sh" "$R_SCRIPT_SHA" && bash -n "$dir/install.sh"; then
        mkdir -p "$INSTALLER_DIR" && install -m 755 "$dir/install.sh" "$INSTALLER"
    fi
}

timerOn() {
    mkdir -p "$UNIT_DIR"
    cat > "$UNIT_DIR/archivum-update.service" <<EOF
[Unit]
Description=Install a new archivum release (automatic updates)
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
        info "Daily update timer on (archivum-update.timer)"
    else
        warn "No systemd user session: the daily update starts at your next login."
    fi
}

timerOff() {
    [[ -e $UNIT_DIR/archivum-update.timer || -e $UNIT_DIR/archivum-update.service ]] || return 0
    systemctl --user disable --now archivum-update.timer >/dev/null 2>&1 || true
    rm -f "$UNIT_DIR/archivum-update.service" "$UNIT_DIR/archivum-update.timer"
    systemctl --user daemon-reload >/dev/null 2>&1 || true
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

noRelease() {
    if [[ -z $UPDATES_URL ]]; then
        die "No update server set (\$ARCHIVUM_UPDATES_URL is empty). Use --build or --local FILE."
    fi
    die "Could not read the latest release from $UPDATES_URL (offline, or no release yet)."
}

# downloadRelease DIR: DIR/archivum = the checked binary, R_* = the release
downloadRelease() {
    local dir=$1
    latestRelease "$dir" || noRelease
    loadRelease "$dir"
    fetchPublic "$R_BIN_URL" "$dir/archivum" || die "Downloading $ASSET failed."
    [[ $(sha256Of "$dir/archivum") == "$R_BIN_SHA" ]] || die "Checksum mismatch for $ASSET: not installed."
    chmod 755 "$dir/archivum"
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
    local source=release file="" autoUpdate=""
    while (($#)); do
        case $1 in
            --auto-update) autoUpdate=on ;;
            --build) source=build ;;
            --local) source=local; file=${2:-}; shift ;;
            --token) warn "--token is not needed any more (releases come from the public update server): ignored."
                     [[ -n ${2:-} ]] && shift ;;
            *) die "unknown option: $1" ;;
        esac
        shift
    done
    checkRuntime
    workDir
    case $source in
        build)
            [[ -n $SOURCE_DIR && -x $SOURCE_DIR/build.sh ]] || die "--build works only from a clone of the repository."
            (cd "$SOURCE_DIR" && ./build.sh) || die "Build failed."
            installBinary "$SOURCE_DIR/dist/archivum" ;;
        local)
            [[ -f $file ]] || die "--local needs an existing file"
            installBinary "$file" ;;
        release)
            downloadRelease "$WORK"
            installBinary "$WORK/archivum" ;;
    esac
    installSelf "$WORK"
    installIcon
    installDesktopEntry
    if [[ -n $autoUpdate ]]; then
        echo on > "$AUTO_FILE"
    fi
    if [[ -f $AUTO_FILE ]]; then timerOn; else timerOff; fi
    case ":$PATH:" in *":$BIN_DIR:"*) ;; *) warn "$BIN_DIR is not in your PATH; the app menu entry works anyway." ;; esac
    info "Done. Open archivum from the app menu or run: archivum"
    if [[ -f $AUTO_FILE ]]; then
        info "Automatic updates: on"
    else
        info "Automatic updates: off (the tray app tells you about new versions; turn on with: $INSTALLER auto-update on)"
    fi
}

cmdUpdate() {
    local current
    workDir
    current="$(installedVersion)"
    downloadRelease "$WORK"
    if ! isNewer "$R_TAG" "$current"; then
        info "archivum $current is up to date (latest release: $R_TAG)."
        return 0
    fi
    installBinary "$WORK/archivum"
    installIcon
    refreshInstaller "$WORK"
    if pgrep -u "$(id -u)" -x archivum >/dev/null 2>&1; then
        notify "archivum ${R_TAG#v} installed" "Close archivum (tray > Quit) and open it again to use the new version."
    else
        notify "archivum ${R_TAG#v} installed" "Updated from ${current:-nothing}."
    fi
}

cmdCheck() {
    local current
    workDir
    if [[ ! -f $AUTO_FILE ]]; then
        # Timer of an older installer (it only notified): the tray app does that now.
        timerOff
    fi
    current="$(installedVersion)"
    latestRelease "$WORK" || { echo "No release information (offline?)."; return 0; }
    loadRelease "$WORK"
    if ! isNewer "$R_TAG" "$current"; then
        echo "archivum $current is up to date (latest: $R_TAG)."
        return 0
    fi
    if [[ -f $AUTO_FILE ]]; then
        cmdUpdate
    else
        echo "archivum ${R_TAG#v} is available (you have $current). Update with: $INSTALLER update"
    fi
}

cmdAutoUpdate() {
    mkdir -p "$INSTALLER_DIR"
    case ${1:-} in
        on)  echo on > "$AUTO_FILE"; timerOn; info "Automatic updates on: the daily timer installs new releases." ;;
        off) rm -f "$AUTO_FILE"; timerOff; info "Automatic updates off: the tray app only tells you about new releases." ;;
        *)   die "usage: install.sh auto-update on|off" ;;
    esac
}

cmdStatus() {
    local version
    version="$(installedVersion)"
    echo "archivum:          ${version:-not installed}${version:+ ($BIN)}"
    echo "automatic updates: $([[ -f $AUTO_FILE ]] && echo on || echo off)"
    echo "update timer:      $(systemctl --user is-enabled archivum-update.timer 2>/dev/null || echo off)"
    echo "update server:     ${UPDATES_URL:-off}"
    echo "settings:          $APP_CONFIG"
    echo "backups/data:      $APP_DATA"
}

cmdUninstall() {
    local purge=0
    [[ ${1:-} == --purge ]] && purge=1
    info "Removing archivum"
    if [[ -x $BIN ]]; then
        # Give curseforge:// links back to the previous handler first.
        "$BIN" curseforge-links off >/dev/null 2>&1 || true
    fi
    pkill -u "$(id -u)" -x archivum 2>/dev/null || true
    timerOff
    rm -f "$BIN" "$DESKTOP_FILE" "$ICON_FILE" "$APP_AUTOSTART"
    if command -v update-desktop-database >/dev/null; then
        update-desktop-database -q "$(dirname "$DESKTOP_FILE")" 2>/dev/null || true
    fi
    rm -rf "$INSTALLER_DIR"
    info "Program, menu entry, icon, start-with-system entry and update timer removed."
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
        -h|--help|help) usage ;;
        "") if [[ -n $SOURCE_DIR ]]; then usage; else cmdInstall; fi ;;
        *) usage; exit 2 ;;
    esac
}

main "$@"
