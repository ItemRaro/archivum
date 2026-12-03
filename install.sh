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
# Sources: the latest release (default), --build (./build.sh in this
# clone, then install dist/archivum) or --local FILE (a binary you built).
# Releases come from the public update server (no token; set
# $ARCHIVUM_UPDATES_URL, empty = off) and, when it can't be reached, from
# GitLab, which needs a token with read_api while the repository is
# private: --token TOKEN or $ARCHIVUM_TOKEN (saved with mode 600).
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
# Public update server (selfupdate): no token needed. Empty = GitLab only.
readonly UPDATES_URL="${ARCHIVUM_UPDATES_URL-https://sync.archivum.occuria.com.br/updates/v1/archivum}"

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

usage() { sed -n '2,27p' "$0" | sed 's/^# \{0,1\}//'; }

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

fetch() { # fetch URL OUTFILE: GET with the token when there is one (GitLab only)
    local url=$1 out=$2 t
    t="$(token)"
    # The token goes in through a header file, never on the command line
    if [[ -n $t && $url == http* ]]; then
        curl -fsSL --retry 3 --connect-timeout 15 -H @<(printf 'PRIVATE-TOKEN: %s\n' "$t") -o "$out" "$url"
    else
        curl -fsSL --retry 3 --connect-timeout 15 -o "$out" "$url"
    fi
}

fetchPublic() { # fetchPublic URL OUTFILE: GET without any token (update server)
    curl -fsSL --retry 3 --connect-timeout 15 --proto '=https,file' -o "$2" "$1"
}

# latestFromGitLab DIR: GitLab release (token when there is one) -> DIR/release.env
latestFromGitLab() {
    local dir=$1
    fetch "$API_URL/releases/permalink/latest" "$dir/release.json" 2>/dev/null || return 1
    python3 - "$dir/release.json" "$ASSET" > "$dir/release.env" <<'PY'
import json, sys
release = json.load(open(sys.argv[1]))
links = {link["name"]: link.get("url") or link.get("direct_asset_url")
         for link in release.get("assets", {}).get("links", [])}
if sys.argv[2] not in links or "SHA256SUMS" not in links:
    sys.exit(2)
print("SOURCE=gitlab")
print("TAG=" + release["tag_name"])
print("BIN_URL=" + links[sys.argv[2]])
print("SUMS_URL=" + links["SHA256SUMS"])
PY
}

# latestFromServer DIR: the public update server (no token) -> DIR/release.env
latestFromServer() {
    local dir=$1
    [[ -n $UPDATES_URL ]] || return 1
    fetchPublic "$UPDATES_URL/latest" "$dir/latest.json" 2>/dev/null || return 1
    python3 - "$dir/latest.json" "$UPDATES_URL/latest" "$ASSET" > "$dir/release.env" <<'PY'
import json, re, sys, urllib.parse
d = json.load(open(sys.argv[1]))
version = d.get("version", "")
if not re.fullmatch(r"\d+\.\d+\.\d+(-(alpha|beta|rc)(\.\d+)?)?", version):
    sys.exit(2)
assets = {a.get("name"): a for a in d.get("assets", [])}
out = ["SOURCE=server", "TAG=v" + version]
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

# resolveRelease DIR: the update server first, then GitLab; writes DIR/release.env
resolveRelease() {
    local dir=$1
    command -v python3 >/dev/null || die "python3 is needed to read the release information."
    latestFromServer "$dir" || latestFromGitLab "$dir"
}

# loadRelease DIR: DIR/release.env -> R_* variables (read, never sourced)
loadRelease() {
    local key value
    R_SOURCE="" R_TAG="" R_BIN_URL="" R_BIN_SHA="" R_SUMS_URL=""
    R_SCRIPT_URL="" R_SCRIPT_SHA="" R_ICON_URL="" R_ICON_SHA=""
    while IFS='=' read -r key value; do
        case $key in
            SOURCE|TAG|BIN_URL|BIN_SHA|SUMS_URL|SCRIPT_URL|SCRIPT_SHA|ICON_URL|ICON_SHA) printf -v "R_$key" '%s' "$value" ;;
        esac
    done < "$1/release.env"
}

sha256Of() { sha256sum "$1" | awk '{print $1}'; }

# fetchChecked URL OUT SHA: public download, kept only when the SHA-256 matches
fetchChecked() {
    fetchPublic "$1" "$2.tmp" 2>/dev/null || { rm -f "$2.tmp"; return 1; }
    if [[ $(sha256Of "$2.tmp") != "$3" ]]; then
        rm -f "$2.tmp"; warn "Checksum mismatch for $(basename "$2"): ignored."; return 1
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
installBinary() { # installBinary FILE VERSION_LABEL
    local file=$1 temporary
    "$file" version >/dev/null 2>&1 || die "$file doesn't run (wrong architecture or missing libraries?)"
    mkdir -p "$BIN_DIR"
    temporary="$(mktemp "$BIN_DIR/.archivum.XXXXXX")"
    install -m 755 "$file" "$temporary"
    mv -f "$temporary" "$BIN"      # atomic: a running archivum keeps its old copy
    info "Installed $("$BIN" version) to $BIN"
}

installIcon() { # installIcon REF: from this clone, else the release (loadRelease), else the repository at REF
    mkdir -p "$(dirname "$ICON_FILE")"
    local local="$SOURCE_DIR/internal/wui/frontend/img/logo.svg"
    if [[ -f $local ]]; then
        install -m 644 "$local" "$ICON_FILE"
    elif [[ ${R_SOURCE:-} == server && -n ${R_ICON_URL:-} ]] && fetchChecked "$R_ICON_URL" "$ICON_FILE" "$R_ICON_SHA"; then
        chmod 644 "$ICON_FILE"
    elif [[ -n ${1:-} && ${R_SOURCE:-} != server ]] && fetch "$API_URL/repository/files/internal%2Fwui%2Ffrontend%2Fimg%2Flogo.svg/raw?ref=$1" "$ICON_FILE.tmp" 2>/dev/null; then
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

# downloadRelease DIR -> prints the tag; DIR/archivum is the checked binary,
# DIR/release.env describes the release (loadRelease)
downloadRelease() {
    local dir=$1 expected
    resolveRelease "$dir" ||
        die "Could not read the latest release (no release yet, no network, or a token is needed: --token / \$ARCHIVUM_TOKEN)."
    loadRelease "$dir"
    if [[ $R_SOURCE == server ]]; then
        fetchPublic "$R_BIN_URL" "$dir/archivum" || die "Downloading $ASSET failed."
        expected=$R_BIN_SHA
    else
        fetch "$R_BIN_URL" "$dir/archivum" || die "Downloading $ASSET failed."
        fetch "$R_SUMS_URL" "$dir/SHA256SUMS" || die "Downloading SHA256SUMS failed."
        expected="$(awk -v f="$ASSET" '$2 == f || $2 == "*" f {print $1}' "$dir/SHA256SUMS")"
        [[ -n $expected ]] || die "SHA256SUMS has no line for $ASSET."
    fi
    [[ $(sha256Of "$dir/archivum") == "$expected" ]] || die "Checksum mismatch for $ASSET: not installed."
    chmod 755 "$dir/archivum"
    printf '%s\n' "$R_TAG"
}

# refreshInstaller DIR TAG: this script from the release (checked), when it parses
refreshInstaller() {
    local dir=$1 tag=$2 got=1
    if [[ $R_SOURCE == server ]]; then
        [[ -n $R_SCRIPT_URL ]] && fetchChecked "$R_SCRIPT_URL" "$dir/install.sh" "$R_SCRIPT_SHA" && got=0
    elif fetch "$API_URL/repository/files/install.sh/raw?ref=$tag" "$dir/install.sh" 2>/dev/null; then
        got=0
    fi
    if ((got == 0)) && bash -n "$dir/install.sh"; then
        mkdir -p "$INSTALLER_DIR" && install -m 755 "$dir/install.sh" "$INSTALLER"
    fi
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
            loadRelease "$WORK"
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
    loadRelease "$WORK"
    if ! isNewer "$tag" "$current"; then
        info "archivum $current is up to date (latest release: $tag)."
        return 0
    fi
    installBinary "$WORK/archivum"
    installIcon "$tag"
    refreshInstaller "$WORK" "$tag"
    echo "${tag#v}" > "$NOTIFIED_FILE"
    if pgrep -u "$(id -u)" -x archivum >/dev/null 2>&1; then
        notify "archivum ${tag#v} installed" "Close archivum (tray > Quit) and open it again to use the new version."
    else
        notify "archivum ${tag#v} installed" "Updated from $current."
    fi
}

cmdCheck() {
    local tag current
    workDir
    current="$(installedVersion)"
    resolveRelease "$WORK" || { echo "No release information (offline?)."; return 0; }
    loadRelease "$WORK"
    tag=$R_TAG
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
