#!/usr/bin/env bash
# Installs or upgrades dockarr on Linux (Debian/Ubuntu) or macOS.
#
#   curl -fsSL https://raw.githubusercontent.com/empus/dockarr/main/install.sh | bash
#
# Run it again to upgrade. On Linux it runs the released image
# (ghcr.io/empus/dockarr:<version>), or builds from source with --build. On
# macOS it builds dockarr and runs it natively. See docs/installation.md. It
# shows its plan before changing anything, and never touches your media, the
# media stack's containers or dockarr's data.
set -euo pipefail

REPO_URL="${DOCKARR_REPO:-https://github.com/empus/dockarr.git}"
IMAGE_REPO="${DOCKARR_IMAGE_REPO:-ghcr.io/empus/dockarr}"
REF="${DOCKARR_REF:-}"
SRC="${DOCKARR_SRC:-}" SRC_GIVEN=0
[ -z "$SRC" ] || SRC_GIVEN=1
SRC=${SRC:-$HOME/dockarr}
DATA="${DOCKARR_HOME:-}"
YES=0 VERBOSE=0 BUILD=0 BUILD_WHY="" STICKY=0 ACTION=install
PORT=8484
LABEL=io.dockarr.dockarr
OS=$(uname -s)
ARCH="" VERSION="" OLD_VERSION="" UPGRADE=0 NO_RELEASE=0 REF_GIVEN=0

usage() {
	cat <<EOF
Usage: install.sh [options]

  --ref REF      Version (vX.Y.Z) or branch to install (default: the newest release)
  --build        Build from source instead of downloading the image (Linux)
  --dir DIR      Where the source goes (default: where the installed dockarr
                 came from, or ~/dockarr)
  --data DIR     Where dockarr keeps its data (default: /opt/dockarr on Linux,
                 ~/dockarr-data on macOS)
  --yes          Don't ask before going ahead
  --verbose      Show every command's output as it runs
  --uninstall    Stop dockarr and remove its service (keeps data and the stack)
  -h, --help     Show this help
EOF
}

# =============================================================================
# Terminal UI: steps with a spinner and live output on a terminal, plain lines
# when piped or NO_COLOR is set, ASCII symbols when the locale isn't UTF-8.
# =============================================================================

ESC=$'\033'
FANCY=0 LINKS=0 B="" D="" RED="" GRN="" YEL="" CYN="" RST="" HIDE="" SHOW=""
OK="+" FAIL="x" WARN="!" ARROW="->" DOT="-" BAR="|"
BOX_H="-" BOX_V="|" BOX_TL="+" BOX_TR="+" BOX_BL="+" BOX_BR="+"
FRAMES=('|' '/' '-' "\\")
LOG="" STEP_I=0 STEP_N=0 STEP_TITLE="" STEP_RC=0 SPIN_PID="" KEEP_PID=""
PLAN=()

ui_init() {
	case "${LC_ALL:-${LC_CTYPE:-${LANG:-}}}" in
		*[Uu][Tt][Ff]-8* | *[Uu][Tt][Ff]8*)
			OK="✓" FAIL="✗" ARROW="→" DOT="•" BAR="│"
			BOX_H="─" BOX_V="│" BOX_TL="╭" BOX_TR="╮" BOX_BL="╰" BOX_BR="╯"
			FRAMES=(⠋ ⠙ ⠹ ⠸ ⠼ ⠴ ⠦ ⠧ ⠇ ⠏) ;;
	esac
	if [ -t 1 ] && [ -z "${NO_COLOR:-}" ] && [ "${TERM:-dumb}" != dumb ]; then
		FANCY=1
		B="${ESC}[1m" D="${ESC}[2m" RED="${ESC}[31m" GRN="${ESC}[32m" YEL="${ESC}[33m" CYN="${ESC}[36m"
		RST="${ESC}[0m" HIDE="${ESC}[?25l" SHOW="${ESC}[?25h"
		# Clickable links (OSC 8). The Linux console and screen don't support them.
		case "${TERM:-}" in linux | screen*) ;; *) LINKS=1 ;; esac
	fi
}

# The log gets every command's output, so the screen can stay short.
log_init() {
	local dir="${XDG_STATE_HOME:-$HOME/.local/state}/dockarr"
	[ "$OS" != Darwin ] || dir="$HOME/Library/Logs/dockarr"
	if mkdir -p "$dir" 2>/dev/null && : >"$dir/install.log" 2>/dev/null; then
		LOG="$dir/install.log"
	else
		LOG=$(mktemp "${TMPDIR:-/tmp}/dockarr-install.XXXXXX")
	fi
	printf 'dockarr installer, %s, %s\n' "$(date)" "$*" >>"$LOG"
}

say() { printf '%s\n' "$*"; }
note() { printf '   %s%s%s %s\n' "$YEL" "$WARN" "$RST" "$*"; }
warn() { printf ' %s%s%s %s\n' "$YEL" "$WARN" "$RST" "$*" >&2; }
die() {
	spin_stop
	printf ' %s%s%s %s\n' "$RED" "$FAIL" "$RST" "$*" >&2
	exit 1
}
have() { command -v "$1" >/dev/null 2>&1; }
tilde() { local t="~"; printf '%s' "${1/#"$HOME"/$t}"; }
plan() { PLAN+=("$*"); }

# sudo only when not already root, and never prompting: sudo_init asked once.
as_root() { if [ "$(id -u)" = 0 ]; then "$@"; else sudo -n "$@"; fi; }

dur() {
	if [ "$1" -lt 60 ]; then printf '%ds' "$1"; else printf '%dm %02ds' $(($1 / 60)) $(($1 % 60)); fi
}

strip_ansi() { sed -e "s/$ESC][0-9]*;;[^$ESC]*$ESC\\\\//g" -e "s/$ESC\[[0-9;?]*[[:alpha:]]//g"; }

# The newest line of output, without colours or carriage-return progress.
last_line() {
	local line
	line=$(tail -n 1 "$LOG" 2>/dev/null | strip_ansi | tr -d '\000-\010\013\014\016-\037\177') || true
	line=${line%$'\r'}
	line=${line##*$'\r'}
	printf '%s' "${line//$'\t'/ }"
}

# Redraws the step's line and, under it, its latest output, until killed.
spin() {
	local i=0 n=${#FRAMES[@]} start=$SECONDS width line
	width=$(stty size </dev/tty 2>/dev/null | cut -d' ' -f2) || true
	[ "${width:-0}" -ge 30 ] 2>/dev/null || width=80
	width=$((width - 6))
	while :; do
		line=$(last_line)
		printf '\r %s%s%s %s[%d/%d]%s %s %s%s%s%s[K\n%s[K     %s%s%s%s[1A\r' \
			"$CYN" "${FRAMES[i % n]}" "$RST" "$D" "$STEP_I" "$STEP_N" "$RST" "$STEP_TITLE" \
			"$D" "$(dur $((SECONDS - start)))" "$RST" "$ESC" "$ESC" "$D" "${line:0:width}" "$RST" "$ESC"
		i=$((i + 1))
		sleep 0.1
	done
}

spin_stop() {
	[ -n "$SPIN_PID" ] || return 0
	kill "$SPIN_PID" 2>/dev/null || true
	wait "$SPIN_PID" 2>/dev/null || true
	SPIN_PID=""
	printf '\r%s[K\n%s[K%s[1A%s' "$ESC" "$ESC" "$ESC" "$SHOW"
}

step_line() { # SYMBOL COLOUR SECONDS
	printf ' %s%s%s %s[%d/%d]%s %s %s%s%s\n' "$2" "$1" "$RST" "$D" "$STEP_I" "$STEP_N" "$RST" \
		"$STEP_TITLE" "$D" "$(dur "$3")" "$RST"
}

# run_step [--soft] [--again] TITLE COMMAND [ARGS...]
# Runs COMMAND in a subshell with errexit, its output going to the log. A
# failed step ends the installer, unless --soft: then it's marked with a
# warning and STEP_RC holds its status. --again keeps the previous number.
# Don't call it as a condition (if, ||): errexit would be off inside it.
run_step() {
	local soft=0 rc start=$SECONDS
	while :; do
		case "$1" in
			--soft) soft=1 ;;
			--again) STEP_I=$((STEP_I - 1)) ;;
			*) break ;;
		esac
		shift
	done
	STEP_TITLE=$1 STEP_I=$((STEP_I + 1))
	shift
	printf '\n== [%d/%d] %s\n' "$STEP_I" "$STEP_N" "$STEP_TITLE" >>"$LOG"
	if [ "$FANCY" = 1 ] && [ "$VERBOSE" = 0 ]; then
		printf '%s' "$HIDE"
		spin &
		SPIN_PID=$!
	else
		printf ' %s%s%s [%d/%d] %s\n' "$CYN" "$ARROW" "$RST" "$STEP_I" "$STEP_N" "$STEP_TITLE"
	fi
	set +e
	if [ "$VERBOSE" = 1 ]; then
		(set -e; "$@") </dev/null 2>&1 | tee -a "$LOG"
		rc=${PIPESTATUS[0]}
	else
		(set -e; "$@") </dev/null >>"$LOG" 2>&1
		rc=$?
	fi
	set -e
	spin_stop
	STEP_RC=$rc
	if [ "$rc" = 0 ]; then
		step_line "$OK" "$GRN" $((SECONDS - start))
	elif [ "$soft" = 1 ]; then
		step_line "$WARN" "$YEL" $((SECONDS - start))
	else
		step_line "$FAIL" "$RED" $((SECONDS - start))
		fail_report
		exit 1
	fi
	STEP_TITLE=""
}

fail_report() {
	local l
	printf '\n   %sThe last lines of the log:%s\n' "$B" "$RST"
	grep -v '^[[:space:]]*$' "$LOG" | tail -n 15 | strip_ansi | while IFS= read -r l; do
		l=${l%$'\r'}
		printf '   %s%s %s%s\n' "$D" "$BAR" "${l##*$'\r'}" "$RST"
	done
	printf '\n   Full log: %s\n   %s\n\n' "$LOG" "$(failure_hint)"
}

# The likeliest cause of a failure, from a few quick checks.
failure_hint() {
	local free
	free=$(df -Pk /var/lib/docker 2>/dev/null || df -Pk "$HOME") || true
	free=$(printf '%s' "$free" | awk 'NR == 2 { print $4 }')
	if have curl && ! curl -fsS -m 5 -o /dev/null https://github.com 2>/dev/null; then
		echo "Hint: this machine can't reach github.com. Check its internet connection and DNS."
	elif [ -n "$free" ] && [ "$free" -lt 2097152 ]; then
		echo "Hint: less than 2 GB of disk space is free. Free some up and run this again."
	elif have docker && ! { [ "$OS" = Darwin ] && docker info || as_root docker info; } >/dev/null 2>&1; then
		echo "Hint: Docker isn't running. Start it (sudo systemctl start docker, or open Docker Desktop) and run this again."
	else
		echo "Hint: run this again with --verbose to watch every command's output."
	fi
}

on_interrupt() {
	trap - INT TERM
	spin_stop
	if [ -n "$STEP_TITLE" ]; then
		printf '\n %s%s%s Interrupted during [%d/%d] %s\n' "$RED" "$FAIL" "$RST" "$STEP_I" "$STEP_N" "$STEP_TITLE" >&2
	else
		printf '\n %s%s%s Interrupted.\n' "$RED" "$FAIL" "$RST" >&2
	fi
	printf '   Log: %s\n' "$LOG" >&2
	exit 130
}

on_exit() {
	spin_stop
	[ -z "$KEEP_PID" ] || kill "$KEEP_PID" 2>/dev/null || true
	printf '%s' "$SHOW"
}

header() { # WHAT [VERSION]
	local os chip
	if [ "$OS" = Darwin ]; then
		os="macOS $(sw_vers -productVersion 2>/dev/null)"
		chip=$(sysctl -n machdep.cpu.brand_string 2>/dev/null) || true
		case "$chip" in Apple*) ;; *) chip="Intel ($ARCH)" ;; esac
	else
		# shellcheck disable=SC1091
		os=$(. /etc/os-release 2>/dev/null && printf '%s' "${PRETTY_NAME:-Linux}") || os=Linux
		chip=$ARCH
	fi
	printf '\n %sdockarr%s %s\n %s%s%s %s %s%s\n\n' "$B" "$RST" "$1" "$D" "${2:+$2 $DOT }" "$os" "$DOT" "$chip" "$RST"
}

# The plan, then one question. --yes skips it.
confirm_plan() {
	local p reply=""
	printf ' %sThis will:%s\n' "$B" "$RST"
	for p in "${PLAN[@]}"; do printf '   %s %s\n' "$DOT" "$p"; done
	printf '\n   Data  %s\n   Log   %s\n\n' "$(tilde "$DATA")" "$(tilde "$LOG")"
	[ "$YES" = 0 ] || return 0
	(: </dev/tty) 2>/dev/null || die "There's no terminal to ask on. Run this again with --yes to go ahead."
	printf ' %sContinue?%s [Y/n] ' "$B" "$RST" >/dev/tty
	read -r reply </dev/tty || true
	case "$reply" in [nN]*) say " Cancelled. Nothing was changed."; exit 1 ;; esac
	echo
}

# Asks for the sudo password once, then keeps it fresh until the end, so no
# prompt ever lands in the middle of a step.
sudo_init() {
	[ "$(id -u)" != 0 ] && [ -z "$KEEP_PID" ] || return 0
	have sudo || die "Run this as root, or install sudo first."
	if ! sudo -n true 2>/dev/null; then
		(: </dev/tty) 2>/dev/null || die "sudo needs a password, and there's no terminal to ask on."
		sudo -v -p " Password for %u (for sudo): " || die "sudo didn't accept the password."
	fi
	(while kill -0 $$ 2>/dev/null; do sudo -n true; sleep 30; done) >/dev/null 2>&1 &
	KEEP_PID=$!
}

link() {
	local st="$ESC\\"
	if [ "$LINKS" = 1 ]; then printf '%s]8;;%s%s%s%s]8;;%s' "$ESC" "$1" "$st" "$1" "$ESC" "$st"; else printf '%s' "$1"; fi
}

# box TITLE [LABEL VALUE]...: the summary, boxed on a terminal.
box() {
	local rows=("$1") r w=0 v hr=""
	shift
	while [ $# -gt 1 ]; do rows+=("$(printf '%-11s %s' "$1" "$2")"); shift 2; done
	if [ "$FANCY" = 0 ]; then
		printf '\n'
		for r in "${rows[@]}"; do printf ' %s\n' "$r"; done
		printf '\n'
		return
	fi
	for r in "${rows[@]}"; do v=$(printf '%s' "$r" | strip_ansi); [ "${#v}" -le "$w" ] || w=${#v}; done
	while [ ${#hr} -lt $((w + 2)) ]; do hr="$hr$BOX_H"; done
	printf '\n %s%s%s\n' "$BOX_TL" "$hr" "$BOX_TR"
	for r in "${rows[@]}"; do
		v=$(printf '%s' "$r" | strip_ansi)
		printf ' %s %s%*s %s\n' "$BOX_V" "$r" $((w - ${#v})) "" "$BOX_V"
	done
	printf ' %s%s%s\n\n' "$BOX_BL" "$hr" "$BOX_BR"
}

# The closing summary: URL CODE LOGS CODE_CMD. CODE is empty once there's an
# admin account; CODE_CMD shows it later, if dockarr wasn't answering yet.
summary() {
	local title="dockarr $VERSION is running" rows=() uninstall
	uninstall="bash $(tilde "$SRC")/install.sh --uninstall"
	[ "$SRC" = "$HOME/dockarr" ] || uninstall="$uninstall --dir $(tilde "$SRC")"
	[ "$STEP_RC" = 0 ] || title="dockarr $VERSION started, but isn't answering yet"
	rows+=(Open "$(link "$1")")
	if [ "$UPGRADE" = 1 ]; then
		if [ "$OLD_VERSION" = "$VERSION" ]; then
			rows+=(Version "$VERSION (no change)")
		else
			rows+=(Version "${OLD_VERSION:-?} $ARROW $VERSION")
		fi
	fi
	if [ -n "$2" ]; then
		rows+=("Setup code" "$B$2$RST  (to create the admin account)")
	elif [ "$UPGRADE" = 0 ]; then
		rows+=("Setup code" "not ready yet: $4")
	fi
	rows+=(Data "$(tilde "$DATA")" Logs "$3" Upgrade "run the install command again" Uninstall "$uninstall")
	box "$B$title$RST" "${rows[@]}"
}

# =============================================================================
# Shared steps
# =============================================================================

arch_init() {
	ARCH=$(uname -m)
	case "$ARCH" in x86_64 | amd64) ARCH=amd64 ;; aarch64 | arm64) ARCH=arm64 ;; esac
}

# The newest v* tag, asked of the remote so the plan can name it.
resolve_ref() {
	[ -z "$REF" ] || return 0
	have git || return 0
	# A fresh Mac's /usr/bin/git only offers to install the developer tools.
	[ "$OS" != Darwin ] || [ "$(command -v git)" != /usr/bin/git ] || xcode-select -p >/dev/null 2>&1 || return 0
	local tags
	tags=$(git ls-remote --tags --refs --sort=-v:refname "$REPO_URL" 'v*' 2>>"$LOG") || return 0
	# Releases only (vX.Y.Z): version sort puts v1.0.0-rc1 above v1.0.0.
	REF=$(printf '%s\n' "$tags" | sed -n 's|.*refs/tags/\(v[0-9]*\.[0-9]*\.[0-9]*\)$|\1|p' | head -n 1)
	[ -n "$REF" ] || { REF=main NO_RELEASE=1; }
}

fetch_source() {
	if [ -d "$SRC/.git" ]; then
		git -C "$SRC" fetch --progress --tags --force origin
	else
		git clone --progress "$REPO_URL" "$SRC"
	fi
	if git -C "$SRC" rev-parse --verify --quiet "origin/$REF" >/dev/null; then
		git -C "$SRC" checkout --quiet -B "$REF" "origin/$REF"
	elif git -C "$SRC" rev-parse --verify --quiet "$REF^{commit}" >/dev/null; then
		git -C "$SRC" checkout --quiet --detach "$REF"
	else
		echo "There's no version or branch called $REF in $REPO_URL."
		return 1
	fi
}

source_step() {
	resolve_ref
	[ -n "$REF" ] || die "Couldn't read dockarr's releases from $REPO_URL. Check the internet connection, or pass --ref."
	if [ -d "$SRC/.git" ]; then
		run_step "Updating the source in $(tilde "$SRC")" fetch_source
	else
		run_step "Downloading the source to $(tilde "$SRC")" fetch_source
	fi
	# A tag names the version even when another tag shares its commit.
	if git -C "$SRC" rev-parse --verify --quiet "refs/tags/$REF" >/dev/null; then
		VERSION=$REF
	else
		VERSION=$(git -C "$SRC" describe --tags --always)
	fi
}

wait_for_dockarr() {
	local i
	for i in $(seq 60); do
		curl -fsS -o /dev/null "http://localhost:$PORT/" 2>/dev/null && return 0
		echo "No answer on port $PORT yet ($((i * 2))s)"
		sleep 2
	done
	echo "dockarr didn't answer on port $PORT within 2 minutes."
	return 1
}

# =============================================================================
# Linux: the released image, or a build from source, run with Docker Compose
# =============================================================================

COMPOSE="" PKGS=() NEED_DOCKER=0 DOCKER_REPO="" DOCKER_CODENAME=""

# deploy/.env, read by compose: DOCKARR_HOME, DOCKARR_DEPLOY_DIR, and DOCKARR_IMAGE or DOCKARR_BUILD.
env_get() { [ ! -f "$SRC/deploy/.env" ] || sed -n "s/^$1=//p" "$SRC/deploy/.env" | tail -n 1; }
env_set() { # KEY [VALUE]: an empty value removes the key
	local f="$SRC/deploy/.env"
	{ grep -v "^$1=" "$f" 2>/dev/null || true; [ -z "${2:-}" ] || echo "$1=$2"; } >"$f.tmp"
	mv "$f.tmp" "$f"
}

linux_docker_repo() {
	[ -r /etc/os-release ] || die "Can't tell which Linux this is. Install Docker (https://docs.docker.com/engine/install/) and git, then run this again."
	# shellcheck disable=SC1091
	. /etc/os-release
	case "${ID:-} ${ID_LIKE:-}" in
		ubuntu* | *ubuntu*) DOCKER_REPO=ubuntu DOCKER_CODENAME=${UBUNTU_CODENAME:-${VERSION_CODENAME:-}} ;;
		debian* | raspbian* | *debian*) DOCKER_REPO=debian DOCKER_CODENAME=${VERSION_CODENAME:-} ;;
		*) die "Installing Docker automatically is supported on Debian and Ubuntu. Install Docker Engine with the Compose plugin (https://docs.docker.com/engine/install/) and git, then run this again." ;;
	esac
	[ -n "$DOCKER_CODENAME" ] || die "Can't find this release's codename in /etc/os-release."
}

install_packages() {
	as_root apt-get update -q
	as_root env DEBIAN_FRONTEND=noninteractive apt-get install -y -q ca-certificates "$@"
}

install_docker() {
	as_root install -m 0755 -d /etc/apt/keyrings
	as_root curl -fsSL "https://download.docker.com/linux/$DOCKER_REPO/gpg" -o /etc/apt/keyrings/docker.asc
	as_root chmod a+r /etc/apt/keyrings/docker.asc
	echo "deb [arch=$(dpkg --print-architecture) signed-by=/etc/apt/keyrings/docker.asc] https://download.docker.com/linux/$DOCKER_REPO $DOCKER_CODENAME stable" |
		as_root tee /etc/apt/sources.list.d/docker.list
	install_packages docker-ce docker-ce-cli containerd.io docker-buildx-plugin docker-compose-plugin
}

# The pull can "succeed" without the image for a service that also builds.
pull_image() {
	as_root docker compose -f "$COMPOSE" pull dockarr
	as_root docker image inspect "$IMAGE_REPO:$REF" >/dev/null
}

build_image() { as_root env DOCKARR_VERSION="$VERSION" docker compose -f "$COMPOSE" build dockarr; }

start_dockarr() {
	as_root mkdir -p "$DATA"
	as_root env DOCKARR_VERSION="$VERSION" docker compose -f "$COMPOSE" up -d --no-build
}

# The data folder lives in deploy/.env, so upgrades and manual compose
# commands keep using it. --data changes it.
linux_data_dir() {
	[ -z "$DATA" ] || return 0
	DATA=$(env_get DOCKARR_HOME)
	DATA=${DATA:-/opt/dockarr}
}

# Image or source build. --build and a failed download are remembered
# (STICKY, DOCKARR_BUILD=1 in deploy/.env) until --ref names a version. A
# branch or a chip without images builds just this time.
decide_build() {
	local why=""
	if [ "$BUILD" = 1 ]; then
		[ -n "$BUILD_WHY" ] || BUILD_WHY="you passed --build"
		return 0
	fi
	case "$ARCH" in amd64 | arm64) ;; *) why="images are published for amd64 and arm64, not $ARCH" ;; esac
	case "$REF" in
		"") ;;
		v[0-9]*)
			if [ "$REF_GIVEN" = 0 ] && [ "$(env_get DOCKARR_BUILD)" = 1 ]; then
				why="it was built from source last time (--ref $REF switches to the image)" STICKY=1
			fi ;;
		*)
			if [ "$NO_RELEASE" = 1 ]; then why="there's no release yet"; else why="$REF is a branch, and images are published only for releases"; fi ;;
	esac
	[ -z "$why" ] || BUILD=1 BUILD_WHY=$why
}

# An upgrade uses the checkout the running dockarr was started from, read
# from its compose label, wherever it is and whoever runs this. A dockarr
# container that didn't come from a checkout stops here, rather than a second
# copy being set up next to it.
linux_find_source() {
	[ "$SRC_GIVEN" = 0 ] && have docker || return 0
	local f='{{index .Config.Labels "com.docker.compose.project.working_dir"}}' dir
	if ! docker version >/dev/null 2>&1; then
		as_root true 2>/dev/null || sudo_init
	fi
	dir=$(docker inspect -f "$f" dockarr 2>/dev/null || as_root docker inspect -f "$f" dockarr 2>/dev/null) || return 0
	if [ "${dir##*/}" = deploy ] && [ -f "$dir/compose.yaml" ] && [ -d "${dir%/deploy}/.git" ]; then
		SRC=${dir%/deploy}
		return 0
	fi
	die "dockarr is installed${dir:+ from $dir}, but that isn't a dockarr checkout this script can read. Run it again with --dir and the folder you installed dockarr from."
}

linux_install() {
	[ "$(id -u)" = 0 ] || have sudo || die "Run this as root, or install sudo first."
	linux_find_source
	local c
	for c in git curl; do have "$c" || PKGS+=("$c"); done
	[ ${#PKGS[@]} = 0 ] || have apt-get || die "Please install ${PKGS[*]}, then run this again."
	if ! have docker || ! docker compose version >/dev/null 2>&1; then
		NEED_DOCKER=1
		linux_docker_repo
	fi
	COMPOSE="$SRC/deploy/compose.yaml"
	linux_data_dir
	if [ -d "$SRC/.git" ] && [ -d "$DATA" ]; then
		UPGRADE=1
		OLD_VERSION=$(env_get DOCKARR_IMAGE)
		OLD_VERSION=${OLD_VERSION##*:}
		[ -n "$OLD_VERSION" ] || OLD_VERSION=$(git -C "$SRC" describe --tags --always 2>/dev/null) || true
	fi
	resolve_ref
	decide_build

	[ ${#PKGS[@]} = 0 ] || { plan "install ${PKGS[*]} with apt"; STEP_N=$((STEP_N + 1)); }
	[ "$NEED_DOCKER" = 0 ] || { plan "install Docker Engine and the Compose plugin from Docker's apt repository ($DOCKER_REPO $DOCKER_CODENAME)"; STEP_N=$((STEP_N + 1)); }
	if [ -d /run/systemd/system ]; then
		plan "start Docker now and at every boot (dockarr and the stack start with it)"
		STEP_N=$((STEP_N + 1))
	else
		plan "leave starting Docker at boot to you: systemd isn't running"
	fi
	if [ -d "$SRC/.git" ]; then plan "update the source in $(tilde "$SRC")"; else plan "download the source to $(tilde "$SRC")"; fi
	if [ "$BUILD" = 1 ]; then
		plan "build dockarr ${REF:+$REF }from source (a few minutes), since $BUILD_WHY"
	else
		plan "download the image $IMAGE_REPO:${REF:-<newest release>}"
	fi
	if [ "$UPGRADE" = 1 ]; then
		local change=" (${OLD_VERSION:-?} $ARROW ${REF:-the newest release})"
		[ "$OLD_VERSION" != "$REF" ] || change=""
		plan "restart only the dockarr container$change; the media stack keeps running"
	else
		plan "start dockarr as the container \"dockarr\" on port $PORT"
	fi
	STEP_N=$((STEP_N + 4))

	header installer "${REF:-the newest release}"
	confirm_plan
	sudo_init

	[ ${#PKGS[@]} = 0 ] || run_step "Installing ${PKGS[*]}" install_packages "${PKGS[@]}"
	[ "$NEED_DOCKER" = 0 ] || run_step "Installing Docker Engine and Compose" install_docker
	if [ -d /run/systemd/system ]; then
		run_step "Starting Docker now and at every boot" as_root systemctl enable --now docker.service containerd.service
	fi
	source_step
	env_set DOCKARR_HOME "$DATA"
	env_set DOCKARR_DEPLOY_DIR "$SRC/deploy"
	if [ "$BUILD" = 0 ]; then
		decide_build
		[ "$BUILD" = 0 ] || note "Building from source instead, since $BUILD_WHY."
	fi

	local again=""
	if [ "$BUILD" = 0 ]; then
		env_set DOCKARR_BUILD
		env_set DOCKARR_IMAGE "$IMAGE_REPO:$REF"
		run_step --soft "Downloading dockarr $REF" pull_image
		if [ "$STEP_RC" != 0 ]; then
			note "There's no $ARCH image of dockarr $REF to download (not published for this chip, or the package isn't public yet), so building from source instead."
			BUILD=1 STICKY=1 again=--again
		fi
	fi
	if [ "$BUILD" = 1 ]; then
		docker buildx version >/dev/null 2>&1 || note "docker buildx is missing, so the build may fail. Install the docker-buildx-plugin package."
		env_set DOCKARR_IMAGE
		if [ "$STICKY" = 1 ]; then env_set DOCKARR_BUILD 1; else env_set DOCKARR_BUILD; fi
		run_step ${again:+"$again"} "Building dockarr $VERSION from source" build_image
	fi
	run_step "Starting dockarr" start_dockarr
	run_step --soft "Waiting for dockarr to answer" wait_for_dockarr

	local ip code
	ip=$(hostname -I 2>/dev/null | awk '{print $1}') || true
	[ -n "$ip" ] || ip=$(ip -4 route get 1.1.1.1 2>/dev/null | sed -n 's/.* src \([0-9.]*\).*/\1/p') || true
	code=$(as_root cat "$DATA/setup-code" 2>/dev/null) || true
	summary "http://${ip:-localhost}:$PORT" "$code" "sudo docker logs -f dockarr" "sudo cat $DATA/setup-code"
}

linux_uninstall() {
	linux_find_source
	[ -f "$SRC/deploy/compose.yaml" ] || die "No dockarr source in $SRC (use --dir)."
	linux_data_dir
	header uninstaller
	sudo_init
	STEP_N=1
	run_step "Stopping and removing the dockarr container" as_root docker compose -f "$SRC/deploy/compose.yaml" down
	cat <<EOF

 dockarr is stopped. Left in place, for you to remove by hand if you want:
   $DOT the media stack:  cd $DATA/stack && sudo docker compose down
   $DOT dockarr's data:   $DATA (database, settings, app data)
   $DOT the source:       $SRC
   $DOT the NAS mount:    its /etc/fstab entry and /etc/systemd/system/docker.service.d/dockarr-*.conf

EOF
}

# =============================================================================
# macOS: built from source and run natively by a login item
# =============================================================================

FORMULAE=() NEED_BREW=0 NEED_DESKTOP=0

mac_plist() { echo "$HOME/Library/LaunchAgents/$LABEL.plist"; }

# The data folder is kept in the login item, so upgrades keep using it.
# PlistBuddy prints "File Doesn't Exist" on stdout, so only read a plist that
# exists, and ignore anything that isn't an absolute path.
# The checkout the login item runs dockarr from, unless --dir says otherwise.
mac_find_source() {
	[ "$SRC_GIVEN" = 0 ] && [ -f "$(mac_plist)" ] || return 0
	local bin
	bin=$(/usr/libexec/PlistBuddy -c 'Print :ProgramArguments:3' "$(mac_plist)" 2>/dev/null) || true
	case "$bin" in
		*/bin/dockarr) [ -d "${bin%/bin/dockarr}/.git" ] && { SRC=${bin%/bin/dockarr}; return 0; } ;;
	esac
	die "dockarr's login item runs ${bin:-something} that isn't in a dockarr checkout. Run this again with --dir and the folder you installed dockarr from."
}

mac_data_dir() {
	[ -n "$DATA" ] && return
	[ ! -f "$(mac_plist)" ] || DATA=$(/usr/libexec/PlistBuddy -c 'Print :EnvironmentVariables:DOCKARR_CONFIG_DIR' "$(mac_plist)" 2>/dev/null || true)
	case "$DATA" in /*) ;; *) DATA=$HOME/dockarr-data ;; esac
}

brew_path() {
	local b
	have brew && return 0
	for b in /opt/homebrew/bin/brew /usr/local/bin/brew; do
		if [ -x "$b" ]; then eval "$("$b" shellenv)"; return 0; fi
	done
}

install_homebrew() {
	NONINTERACTIVE=1 /bin/bash -c "$(curl -fsSL https://raw.githubusercontent.com/Homebrew/install/HEAD/install.sh)"
}

install_desktop() { brew install --cask docker-desktop || brew install --cask docker; }

start_desktop() {
	open -ga Docker
	for _ in $(seq 90); do docker info >/dev/null 2>&1 && return 0; sleep 2; done
	echo "Docker Desktop isn't up yet. dockarr will connect once it is."
	return 1
}

# Starts at login and restarts if it stops. It opens Docker Desktop first and
# waits for its socket, since dockarr picks the socket when it starts.
mac_service() {
	mkdir -p "$DATA" "$HOME/Library/LaunchAgents"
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
}

mac_install() {
	[ "$(id -u)" != 0 ] || die "On macOS, run this as your own user, not with sudo."
	mac_find_source
	mac_data_dir
	brew_path
	# Docker Desktop's CLI may not be linked into /usr/local/bin yet.
	export PATH="$PATH:$HOME/.docker/bin:/Applications/Docker.app/Contents/Resources/bin"
	have brew || NEED_BREW=1
	have git || FORMULAE+=(git)
	# Any Go 1.21+ downloads the exact toolchain go.mod asks for.
	have go || FORMULAE+=(go)
	if ! have node || [ "$(node -p 'process.versions.node.split(".")[0]')" -lt 24 ]; then FORMULAE+=(node); fi
	[ -d /Applications/Docker.app ] || NEED_DESKTOP=1
	if [ -f "$(mac_plist)" ] && [ -d "$SRC/.git" ]; then
		UPGRADE=1
		OLD_VERSION=$(git -C "$SRC" describe --tags --always 2>/dev/null) || true
	fi
	resolve_ref

	[ "$NEED_BREW" = 0 ] || { plan "install Homebrew (https://brew.sh)"; STEP_N=$((STEP_N + 1)); }
	[ ${#FORMULAE[@]} = 0 ] || { plan "install ${FORMULAE[*]} with Homebrew"; STEP_N=$((STEP_N + 1)); }
	[ "$NEED_DESKTOP" = 0 ] || { plan "install Docker Desktop with Homebrew (accept its terms when it opens)"; STEP_N=$((STEP_N + 1)); }
	if [ -d "$SRC/.git" ]; then plan "update the source in $(tilde "$SRC")"; else plan "download the source to $(tilde "$SRC")"; fi
	plan "build dockarr ${REF:-} (make build)"
	plan "add a login item that starts Docker Desktop and dockarr: $(tilde "$(mac_plist)")"
	STEP_N=$((STEP_N + 4))
	docker info >/dev/null 2>&1 || STEP_N=$((STEP_N + 1))

	header installer "${REF:-the newest release}"
	confirm_plan
	# Homebrew and Docker Desktop need administrator rights.
	[ "$NEED_BREW$NEED_DESKTOP" = 00 ] || sudo_init

	if [ "$NEED_BREW" = 1 ]; then
		run_step "Installing Homebrew" install_homebrew
		brew_path
		have brew || die "Homebrew didn't install. See $LOG"
	fi
	[ ${#FORMULAE[@]} = 0 ] || run_step "Installing ${FORMULAE[*]}" brew install "${FORMULAE[@]}"
	[ "$NEED_DESKTOP" = 0 ] || run_step "Installing Docker Desktop" install_desktop
	docker info >/dev/null 2>&1 || run_step --soft "Starting Docker Desktop" start_desktop
	source_step
	run_step "Building dockarr $VERSION" make -C "$SRC" build VERSION="$VERSION"
	run_step "Starting dockarr at login" mac_service
	run_step --soft "Waiting for dockarr to answer" wait_for_dockarr

	local code
	code=$(cat "$DATA/setup-code" 2>/dev/null) || true
	summary "http://localhost:$PORT" "$code" "tail -f $(tilde "$DATA")/dockarr.log" "cat $(tilde "$DATA")/setup-code"
}

mac_uninstall() {
	mac_find_source
	mac_data_dir
	header uninstaller
	STEP_N=1
	run_step "Stopping dockarr and removing its login item" mac_remove_service
	cat <<EOF

 dockarr is stopped and won't start at login. Left in place, for you to remove by hand if you want:
   $DOT the media stack:  cd $DATA/stack && docker compose down
   $DOT dockarr's data:   $DATA
   $DOT the source:       $SRC
   $DOT the share mount:  sudo launchctl bootout system/io.dockarr.media-share &&
                        sudo rm /Library/LaunchDaemons/io.dockarr.media-share.plist

EOF
}

mac_remove_service() {
	launchctl bootout "gui/$(id -u)/$LABEL" 2>/dev/null || true
	rm -f "$(mac_plist)"
}

# =============================================================================
# main
# =============================================================================

main() {
	while [ $# -gt 0 ]; do
		case "$1" in
			--ref) REF=${2:?--ref needs a value}; shift ;;
			--dir) SRC=${2:?--dir needs a value} SRC_GIVEN=1; shift ;;
			--data) DATA=${2:?--data needs a value}; shift ;;
			--build) BUILD=1 STICKY=1 ;;
			--yes | -y) YES=1 ;;
			--verbose | -v) VERBOSE=1 ;;
			--uninstall) ACTION=uninstall ;;
			-h | --help) usage; exit 0 ;;
			*) usage >&2; echo "Unknown option: $1" >&2; exit 2 ;;
		esac
		shift
	done
	[ -z "$REF" ] || REF_GIVEN=1
	ui_init
	arch_init
	log_init "$OS $ARCH, $ACTION${REF:+, ref $REF}"
	trap on_exit EXIT
	trap on_interrupt INT TERM
	case "$OS-$ACTION" in
		Linux-install) linux_install ;;
		Linux-uninstall) linux_uninstall ;;
		Darwin-install) mac_install ;;
		Darwin-uninstall) mac_uninstall ;;
		*) die "dockarr supports Linux and macOS." ;;
	esac
}

# Everything runs from here, so a partly downloaded script does nothing.
main "$@"
