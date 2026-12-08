#!/usr/bin/env bash
# Installs or upgrades dockarr on Linux (Debian/Ubuntu) or macOS.
#
#   curl -fsSL https://raw.githubusercontent.com/empus/dockarr/main/install.sh | bash
#
# Run it again to upgrade. See docs/installation.md for what it does and the
# manual steps. It only changes what it says it will, and never touches your
# media, the media stack's containers or dockarr's data.
set -euo pipefail

REPO_URL="${DOCKARR_REPO:-https://github.com/empus/dockarr.git}"
REF="${DOCKARR_REF:-}"
SRC="${DOCKARR_SRC:-$HOME/dockarr}"
DATA="${DOCKARR_HOME:-}"
YES=0
ACTION=install
PORT=8484
LABEL=io.dockarr.dockarr

usage() {
	cat <<EOF
Usage: install.sh [options]

  --ref REF      Tag or branch to install (default: the newest release, else main)
  --dir DIR      Where the source goes (default: ~/dockarr)
  --data DIR     Where dockarr keeps its data (default: /opt/dockarr on Linux,
                 ~/dockarr-data on macOS)
  --yes          Don't ask before installing prerequisites
  --uninstall    Stop dockarr and remove its service (keeps data and the stack)
  -h, --help     Show this help
EOF
}

say() { printf '\033[1m==>\033[0m %s\n' "$*"; }
warn() { printf '\033[33mWarning:\033[0m %s\n' "$*" >&2; }
die() { printf '\033[31mError:\033[0m %s\n' "$*" >&2; exit 1; }
have() { command -v "$1" >/dev/null 2>&1; }

confirm() {
	[ "$YES" = 1 ] && return 0
	[ -r /dev/tty ] || die "$1 Re-run with --yes to allow it."
	printf '%s [Y/n] ' "$1" >/dev/tty
	read -r reply </dev/tty || true
	case "$reply" in [nN]*) die "Cancelled." ;; esac
}

# sudo only when not already root.
as_root() { if [ "$(id -u)" = 0 ]; then "$@"; else sudo "$@"; fi; }

# --- source ------------------------------------------------------------------

fetch_source() {
	if [ -d "$SRC/.git" ]; then
		say "Updating the source in $SRC"
		git -C "$SRC" fetch --quiet --tags --force origin
	else
		say "Cloning dockarr into $SRC"
		git clone --quiet "$REPO_URL" "$SRC"
	fi
	if [ -z "$REF" ]; then
		REF=$(git -C "$SRC" tag --list 'v*' --sort=-v:refname | head -n1)
		REF=${REF:-main}
	fi
	if git -C "$SRC" rev-parse --verify --quiet "origin/$REF" >/dev/null; then
		git -C "$SRC" checkout --quiet -B "$REF" "origin/$REF"
	else
		git -C "$SRC" checkout --quiet --detach "$REF"
	fi
	VERSION=$(git -C "$SRC" describe --tags --always)
	say "Using dockarr $VERSION"
}

# The one-time code for creating the admin account, while there's none yet.
show_setup_code() {
	local code
	code=$("$@" 2>/dev/null || true)
	[ -z "$code" ] || echo "    Setup code: $code  (asked for when you create the admin account)"
}

wait_for_dockarr() {
	say "Waiting for dockarr to answer on port $PORT"
	for _ in $(seq 60); do
		curl -fsS -o /dev/null "http://localhost:$PORT/" 2>/dev/null && return 0
		sleep 2
	done
	warn "dockarr didn't answer within 2 minutes. $1"
}

# --- Linux -------------------------------------------------------------------

linux_install_docker() {
	[ -r /etc/os-release ] || die "Can't tell which Linux this is. Install Docker (https://docs.docker.com/engine/install/) and git, then run this again."
	# shellcheck disable=SC1091
	. /etc/os-release
	local repo codename
	case "${ID:-} ${ID_LIKE:-}" in
		ubuntu* | *ubuntu*) repo=ubuntu codename=${UBUNTU_CODENAME:-${VERSION_CODENAME:-}} ;;
		debian* | raspbian* | *debian*) repo=debian codename=${VERSION_CODENAME:-} ;;
		*) die "Installing Docker automatically is supported on Debian and Ubuntu. Install Docker Engine with the Compose plugin (https://docs.docker.com/engine/install/) and git, then run this again." ;;
	esac
	[ -n "$codename" ] || die "Can't find this release's codename in /etc/os-release."
	confirm "Install Docker Engine and the Compose plugin from Docker's apt repository?"
	say "Installing Docker from download.docker.com ($repo $codename)"
	as_root install -m 0755 -d /etc/apt/keyrings
	as_root curl -fsSL "https://download.docker.com/linux/$repo/gpg" -o /etc/apt/keyrings/docker.asc
	as_root chmod a+r /etc/apt/keyrings/docker.asc
	echo "deb [arch=$(dpkg --print-architecture) signed-by=/etc/apt/keyrings/docker.asc] https://download.docker.com/linux/$repo $codename stable" |
		as_root tee /etc/apt/sources.list.d/docker.list >/dev/null
	as_root apt-get update -qq
	as_root env DEBIAN_FRONTEND=noninteractive apt-get install -y -qq \
		docker-ce docker-ce-cli containerd.io docker-buildx-plugin docker-compose-plugin
}

linux_install() {
	[ "$(id -u)" = 0 ] || have sudo || die "Run this as root or install sudo first."

	local missing=()
	for c in git curl; do have "$c" || missing+=("$c"); done
	if [ ${#missing[@]} -gt 0 ]; then
		have apt-get || die "Please install: ${missing[*]}"
		confirm "Install ${missing[*]} with apt?"
		as_root apt-get update -qq
		as_root env DEBIAN_FRONTEND=noninteractive apt-get install -y -qq ca-certificates "${missing[@]}"
	fi

	if ! have docker || ! as_root docker compose version >/dev/null 2>&1; then
		linux_install_docker
	fi
	as_root docker buildx version >/dev/null 2>&1 ||
		warn "docker buildx is missing, so building the image may fail. Install the docker-buildx-plugin package."

	# Docker starts at boot, and with it dockarr and the stack (restart: unless-stopped).
	if [ -d /run/systemd/system ]; then
		say "Starting Docker now and at every boot"
		as_root systemctl enable --now docker.service containerd.service >/dev/null
	else
		warn "systemd isn't running, so make sure Docker starts at boot yourself."
	fi

	fetch_source
	linux_data_dir
	as_root mkdir -p "$DATA"
	say "Building and starting dockarr (the first build takes a few minutes)"
	as_root env DOCKARR_VERSION="$VERSION" docker compose -f "$SRC/deploy/compose.yaml" up -d --build
	wait_for_dockarr "Check its logs with: sudo docker logs dockarr"

	local ip
	ip=$(hostname -I 2>/dev/null | awk '{print $1}')
	say "dockarr $VERSION is running: http://${ip:-<this machine>}:$PORT"
	show_setup_code as_root cat "$DATA/setup-code"
	echo "    Data:     $DATA"
	echo "    Upgrade:  run this installer again"
	echo "    Logs:     sudo docker logs -f dockarr"
}

# The data folder lives in deploy/.env (read by compose), so upgrades and
# manual compose commands keep using it. --data changes it.
linux_data_dir() {
	local env_file="$SRC/deploy/.env"
	if [ -n "$DATA" ]; then
		{ grep -v '^DOCKARR_HOME=' "$env_file" 2>/dev/null || true; echo "DOCKARR_HOME=$DATA"; } >"$env_file.tmp"
		mv "$env_file.tmp" "$env_file"
	else
		DATA=$(sed -n 's/^DOCKARR_HOME=//p' "$env_file" 2>/dev/null | tail -n1)
		DATA=${DATA:-/opt/dockarr}
	fi
}

linux_uninstall() {
	[ -f "$SRC/deploy/compose.yaml" ] || die "No dockarr source in $SRC (use --dir)."
	linux_data_dir
	say "Stopping and removing the dockarr container"
	as_root docker compose -f "$SRC/deploy/compose.yaml" down
	cat <<EOF
dockarr is stopped. Left in place, for you to remove by hand if you want:
  - the media stack:  cd $DATA/stack && sudo docker compose down
  - dockarr's data:   $DATA (database, settings, app data)
  - the source:       $SRC
  - the NAS mount:    its /etc/fstab entry and /etc/systemd/system/docker.service.d/dockarr-*.conf
EOF
}

# --- macOS -------------------------------------------------------------------

mac_plist() { echo "$HOME/Library/LaunchAgents/$LABEL.plist"; }

# The data folder is kept in the login item, so upgrades keep using it.
mac_data_dir() {
	[ -n "$DATA" ] && return
	DATA=$(/usr/libexec/PlistBuddy -c 'Print :EnvironmentVariables:DOCKARR_CONFIG_DIR' "$(mac_plist)" 2>/dev/null || true)
	DATA=${DATA:-$HOME/dockarr-data}
}

mac_install() {
	mac_data_dir
	[ "$(id -u)" != 0 ] || die "On macOS, run this as your own user, not with sudo."

	if ! have brew; then
		for b in /opt/homebrew/bin/brew /usr/local/bin/brew; do
			[ -x "$b" ] && eval "$("$b" shellenv)" && break
		done
	fi
	if ! have brew; then
		confirm "Install Homebrew (https://brew.sh) to get git, Go, Node and Docker Desktop?"
		[ "$YES" = 1 ] && export NONINTERACTIVE=1
		/bin/bash -c "$(curl -fsSL https://raw.githubusercontent.com/Homebrew/install/HEAD/install.sh)"
		for b in /opt/homebrew/bin/brew /usr/local/bin/brew; do
			[ -x "$b" ] && eval "$("$b" shellenv)" && break
		done
		have brew || die "Homebrew didn't install."
	fi

	local formulae=()
	have git || formulae+=(git)
	# Any Go 1.21+ downloads the exact toolchain go.mod asks for.
	have go || formulae+=(go)
	if ! have node || [ "$(node -p 'process.versions.node.split(".")[0]')" -lt 24 ]; then
		formulae+=(node)
	fi
	if [ ${#formulae[@]} -gt 0 ]; then
		confirm "Install ${formulae[*]} with Homebrew?"
		brew install "${formulae[@]}"
	fi

	if [ ! -d /Applications/Docker.app ]; then
		confirm "Install Docker Desktop with Homebrew?"
		brew install --cask docker-desktop || brew install --cask docker
	fi
	# Docker Desktop's CLI may not be linked into /usr/local/bin yet.
	export PATH="$PATH:$HOME/.docker/bin:/Applications/Docker.app/Contents/Resources/bin"
	if ! docker info >/dev/null 2>&1; then
		say "Starting Docker Desktop (accept its terms if it asks)"
		open -ga Docker
		for _ in $(seq 90); do docker info >/dev/null 2>&1 && break; sleep 2; done
		docker info >/dev/null 2>&1 || warn "Docker Desktop isn't up yet. dockarr will connect once it is."
	fi

	fetch_source
	say "Building dockarr"
	make -C "$SRC" build VERSION="$VERSION"
	mkdir -p "$DATA" "$HOME/Library/LaunchAgents"

	# Starts at login and restarts if it stops. It opens Docker Desktop first and
	# waits for its socket, since dockarr picks the socket when it starts.
	say "Starting dockarr at login ($(mac_plist))"
	cat >"$(mac_plist)" <<EOF
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key><string>$LABEL</string>
  <key>ProgramArguments</key>
  <array>
    <string>/bin/sh</string><string>-c</string>
    <string>open -ga Docker; for i in \$(seq 120); do [ -S "\$HOME/.docker/run/docker.sock" ] || [ -S /var/run/docker.sock ] &amp;&amp; break; sleep 1; done; exec "\$0"</string>
    <string>$SRC/bin/dockarr</string>
  </array>
  <key>EnvironmentVariables</key>
  <dict>
    <key>DOCKARR_CONFIG_DIR</key><string>$DATA</string>
    <key>PATH</key><string>/opt/homebrew/bin:/usr/local/bin:/usr/bin:/bin:/usr/sbin:/sbin</string>
  </dict>
  <key>RunAtLoad</key><true/>
  <key>KeepAlive</key><true/>
  <key>ThrottleInterval</key><integer>10</integer>
  <key>StandardOutPath</key><string>$DATA/dockarr.log</string>
  <key>StandardErrorPath</key><string>$DATA/dockarr.log</string>
</dict>
</plist>
EOF
	launchctl bootout "gui/$(id -u)/$LABEL" 2>/dev/null || true
	launchctl bootstrap "gui/$(id -u)" "$(mac_plist)"
	wait_for_dockarr "See $DATA/dockarr.log"

	say "dockarr $VERSION is running: http://localhost:$PORT"
	show_setup_code cat "$DATA/setup-code"
	echo "    Data:     $DATA"
	echo "    Upgrade:  run this installer again"
	echo "    Logs:     tail -f $DATA/dockarr.log"
}

mac_uninstall() {
	mac_data_dir
	say "Stopping dockarr and removing its login item"
	launchctl bootout "gui/$(id -u)/$LABEL" 2>/dev/null || true
	rm -f "$(mac_plist)"
	cat <<EOF
dockarr is stopped and won't start at login. Left in place, for you to remove by hand if you want:
  - the media stack:  cd $DATA/stack && docker compose down
  - dockarr's data:   $DATA
  - the source:       $SRC
  - the share mount:  sudo launchctl bootout system/io.dockarr.media-share &&
                      sudo rm /Library/LaunchDaemons/io.dockarr.media-share.plist
EOF
}

# --- main --------------------------------------------------------------------

main() {
	while [ $# -gt 0 ]; do
		case "$1" in
			--ref) REF=${2:?--ref needs a value}; shift ;;
			--dir) SRC=${2:?--dir needs a value}; shift ;;
			--data) DATA=${2:?--data needs a value}; shift ;;
			--yes | -y) YES=1 ;;
			--uninstall) ACTION=uninstall ;;
			-h | --help) usage; exit 0 ;;
			*) usage >&2; die "Unknown option: $1" ;;
		esac
		shift
	done
	case "$(uname -s)-$ACTION" in
		Linux-install) linux_install ;;
		Linux-uninstall) linux_uninstall ;;
		Darwin-install) mac_install ;;
		Darwin-uninstall) mac_uninstall ;;
		*) die "dockarr supports Linux and macOS." ;;
	esac
}

# Everything runs from here, so a partly downloaded script does nothing.
main "$@"
