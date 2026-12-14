#!/bin/sh
# Installs VereinOS with one command:
#
#   curl -fsSL https://codeberg.org/oerm/vereinos/releases/download/v<version>/get.sh | sh -s -- --domain verein.example
#
# as root (a fresh Debian has no sudo), else with "| sudo sh -s --". Does
# the checks of the long block in docs/installation.md: downloads
# install.sh, the package, SHA256SUMS and SHA256SUMS.sig of the version built
# in below, verifies the signature against packaging/allowed_signers from the
# Git tag of that version and each file against its own line in SHA256SUMS,
# and only then runs install.sh. The only change before install.sh: on a
# minimal Debian it installs what it needs to check (openssh-client for
# ssh-keygen, curl, ca-certificates) with apt-get. This script itself is not checked when piped into sh; the long
# block is the safer way (docs/installation.md, Kurzer Weg).
#
# The version, the addresses and the key source are built in on purpose:
# scripts/release replaces the version line, there is no option for them.
#
# Exit codes: 2 a check, download, signature or checksum failed or wrong
# usage (nothing was changed but those packages), else that of install.sh.
#
# Everything runs in main, called on the last line: a download cut short
# by the pipe runs nothing.
set -eu

VOS_VERSION=@VERSION@

tmp=""
installed=""

fail() {
	printf 'get.sh: %s\n' "$*" >&2
	if [ -n "$installed" ]; then
		printf 'Nothing was changed apart from installing%s.\n' "$installed" >&2
	else
		printf 'Nothing was changed.\n' >&2
	fi
	exit 2
}

usage() {
	cat >&2 <<'EOF'
usage: curl -fsSL https://codeberg.org/oerm/vereinos/releases/download/v<version>/get.sh | sh -s -- [--domain <domain>] [--yes]
       (as root; as another user "| sudo sh -s -- …")

  --domain <domain>  e.g. verein.example; without it get.sh asks on the
                     terminal, empty means: set the domain later
  --yes              passed to install.sh: do not ask before switching off
                     the system-wide Docker
EOF
}

# Whether /dev/tty can be opened, that is, a terminal is attached.
have_tty() {
	(: </dev/tty) 2>/dev/null
}

fetch() {
	curl -fsSL --proto =https --tlsv1.2 -o "$1" "$2" ||
		fail "could not download $2"
}

# check_sum <file>: the line of <file> in SHA256SUMS, and only that one.
check_sum() {
	grep "  $1\$" SHA256SUMS | sha256sum -c - ||
		fail "$1 does not match its line in SHA256SUMS (or has none): do not install, see docs/installation.md, Fehlersuche"
}

main() {
	printf '%s\n' "$VOS_VERSION" | grep -Eq '^20[0-9]{2}\.([1-9]|1[0-2])\.(0|[1-9][0-9]*)$' ||
		fail "not a release build of get.sh; download get.sh from a release"

	domain=""
	domain_set=false
	yes=""
	while [ $# -gt 0 ]; do
		case $1 in
		--domain)
			[ $# -ge 2 ] || { usage; fail "--domain needs a value"; }
			domain=$2
			domain_set=true
			shift 2
			;;
		--domain=*)
			domain=${1#--domain=}
			domain_set=true
			shift
			;;
		--yes | -y) yes=--yes; shift ;;
		-h | --help) usage; exit 0 ;;
		*) usage; fail "unknown option $1" ;;
		esac
	done

	if [ "$(id -u)" -ne 0 ]; then
		command -v sudo >/dev/null 2>&1 ||
			fail "please run as root (log in as root or use su -, then the same command); sudo is not installed"
		fail "please run as root: curl -fsSL https://codeberg.org/oerm/vereinos/releases/download/v$VOS_VERSION/get.sh | sudo sh -s -- --domain <domain>"
	fi
	for tool in sha256sum dpkg mktemp; do
		command -v "$tool" >/dev/null 2>&1 || fail "$tool is missing; is this Debian 13?"
	done
	arch=$(dpkg --print-architecture)
	case $arch in
	amd64 | arm64) ;;
	*) fail "architecture $arch is not supported, only amd64 and arm64" ;;
	esac

	if ! $domain_set && have_tty; then
		printf 'Domain (e.g. verein.example), empty = later: ' >/dev/tty
		read -r domain </dev/tty || domain=""
	fi
	# install.sh checks the domain; here only what would break the call.
	case $domain in
	-* | *[[:space:]]*) fail "\"$domain\" is not a domain such as verein.example" ;;
	esac

	# A minimal Debian lacks ssh-keygen (and maybe curl): install them, the
	# only change before the signature is checked.
	packages=""
	command -v ssh-keygen >/dev/null 2>&1 || packages="$packages openssh-client"
	command -v curl >/dev/null 2>&1 || packages="$packages curl"
	if [ -n "$packages" ]; then
		packages="$packages ca-certificates"
		command -v apt-get >/dev/null 2>&1 || fail "missing:$packages, and apt-get is not there to install them"
		echo "→ install$packages (apt-get)"
		DEBIAN_FRONTEND=noninteractive apt-get update -q </dev/null ||
			fail "apt-get update failed: check the network and /etc/apt/sources.list, then run the command again"
		installed=$packages
		# shellcheck disable=SC2086 # a list of package names
		DEBIAN_FRONTEND=noninteractive apt-get install -y -q $packages </dev/null ||
			fail "apt-get could not install$packages; install them with apt-get install$packages, then run the command again"
	fi
	for tool in curl ssh-keygen; do
		command -v "$tool" >/dev/null 2>&1 || fail "$tool is missing"
	done
	# Before 8.1 ssh-keygen has no -Y and getopt complains about the option.
	if ssh-keygen -Y _ 2>&1 | grep -Eq '(unknown|illegal|invalid) option'; then
		fail "OpenSSH 8.1 or newer needed (ssh-keygen -Y)"
	fi

	tmp=$(mktemp -d) || fail "could not create a temporary folder"
	trap 'cd / && rm -rf "$tmp"' EXIT
	trap 'exit 2' HUP INT TERM
	chmod 0700 "$tmp"
	cd "$tmp"

	base=https://codeberg.org/oerm/vereinos/releases/download/v$VOS_VERSION
	deb=vereinos_${VOS_VERSION}_${arch}.deb
	echo "→ download VereinOS $VOS_VERSION ($arch)"
	fetch install.sh "$base/install.sh"
	fetch "$deb" "$base/$deb"
	fetch SHA256SUMS "$base/SHA256SUMS"
	fetch SHA256SUMS.sig "$base/SHA256SUMS.sig"
	# The allowed keys from the Git repository at the tag, not from the release.
	fetch allowed_signers "https://codeberg.org/oerm/vereinos/raw/tag/v$VOS_VERSION/packaging/allowed_signers"

	echo "→ check signature and checksums"
	if ! verified=$(ssh-keygen -Y verify -f allowed_signers -I release@vereinos -n vereinos-release -s SHA256SUMS.sig <SHA256SUMS 2>&1); then
		printf '%s\n' "$verified" >&2
		fail "the signature of SHA256SUMS is not valid: do not install, see docs/installation.md, Fehlersuche"
	fi
	fingerprint=$(printf '%s\n' "$verified" | grep -o 'SHA256:[A-Za-z0-9+/=]*' | head -n 1)
	echo "  signed by the release key $fingerprint (docs/installation.md names it)"
	check_sum install.sh
	check_sum "$deb"

	set -- --deb "$deb"
	[ -z "$domain" ] || set -- "$@" --domain "$domain"
	[ -z "$yes" ] || set -- "$@" "$yes"
	# With curl | sh stdin is the pipe; the question of install.sh needs the terminal.
	input=/dev/null
	! have_tty || input=/dev/tty
	rc=0
	sh install.sh "$@" <"$input" || rc=$?
	if [ "$rc" -eq 0 ] && [ -z "$domain" ]; then
		echo "get.sh: set the domain later in the administration, or run the same command again with --domain <domain>."
	fi
	exit "$rc"
}

main "$@"
