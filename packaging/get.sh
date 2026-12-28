#!/bin/sh
# Installs VereinOS with one command:
#
#   curl -fsSL https://github.com/vereinos/vereinos/releases/download/v<version>/get.sh | sh
#
# as root (a fresh Debian has no sudo), else with "| sudo sh". install.sh
# asks for the domain on the terminal; options follow "sh -s --". Does
# the checks of the long block in docs/installation.md: downloads
# install.sh, the package, SHA256SUMS and SHA256SUMS.sig of the version built
# in below, verifies the signature against packaging/allowed_signers from the
# Git tag of that version and each file against its own line in SHA256SUMS,
# and only then runs install.sh. The only change before install.sh: on a
# minimal Debian it installs what it needs to check (openssh-client for
# ssh-keygen, curl, ca-certificates) with apt-get. This script itself is
# not checked when piped into sh; the long block is the safer way
# (docs/installation.md, Kurzer Weg).
#
# Texts are German when LC_ALL, LC_MESSAGES or LANG (the first one set)
# starts with "de"; they choose only the text.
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
# Help for people at the console of the server: an address, not a file.
HELP=https://github.com/vereinos/vereinos/blob/v$VOS_VERSION/docs/installation.md#fehlersuche

case ${LC_ALL:-${LC_MESSAGES:-${LANG:-}}} in de*) de=true ;; *) de=false ;; esac

# msg <en> <de>: the text in the language of the terminal; say adds a newline.
msg() { if $de; then printf '%s' "$2"; else printf '%s' "$1"; fi; }
say() { if $de; then printf '%s\n' "$2"; else printf '%s\n' "$1"; fi; }

fail() {
	printf 'get.sh: %s\n' "$*" >&2
	if [ -n "$installed" ]; then
		say "Nothing was changed apart from installing$installed." "Es wurde nichts geändert außer der Installation von$installed." >&2
	else
		say 'Nothing was changed.' 'Es wurde nichts geändert.' >&2
	fi
	exit 2
}

usage() {
	if $de; then
		cat >&2 <<'EOF'
Aufruf: curl -fsSL https://github.com/vereinos/vereinos/releases/download/v<version>/get.sh | sh
  oder: curl … | sh -s -- [--domain <domain>] [--proxy] [--yes]
        (als root; als anderer Benutzer "| sudo sh")

  --domain <domain>  die Internetadresse (Domain), z. B. verein.example; ohne
                     fragt install.sh im Terminal, leer heißt: später
  --proxy, -p        an install.sh: belegt Apache oder nginx Port 80/443,
                     VereinOS dahinter einrichten, ohne zu fragen (nur mit Domain)
  --yes, -y          an install.sh: nichts fragen, den systemweiten Docker
                     ohne Rückfrage abschalten
EOF
		return
	fi
	cat >&2 <<'EOF'
usage: curl -fsSL https://github.com/vereinos/vereinos/releases/download/v<version>/get.sh | sh
   or: curl … | sh -s -- [--domain <domain>] [--proxy] [--yes]
       (as root; as another user "| sudo sh")

  --domain <domain>  the web address (domain), e.g. verein.example; without it
                     install.sh asks on the terminal, empty means: later
  --proxy, -p        passed to install.sh: when Apache or nginx uses port
                     80/443, set up VereinOS behind it without asking (only
                     with a domain)
  --yes, -y          passed to install.sh: ask nothing, switch off the
                     system-wide Docker without asking
EOF
}

# Whether /dev/tty can be opened, that is, a terminal is attached.
have_tty() {
	(: </dev/tty) 2>/dev/null
}

fetch() {
	curl -fsSL --proto =https --tlsv1.2 -o "$1" "$2" ||
		fail "$(msg "could not download $2. Check that the server reaches the internet (ping -c 1 github.com) and run the command again. Help: $HELP" \
			"konnte $2 nicht laden. Prüfe, ob der Server ins Internet kommt (ping -c 1 github.com), und starte den Befehl noch einmal. Hilfe: $HELP")"
}

# not_your_fault: what to do when a check of the download fails.
not_your_fault() {
	msg "This is not your fault: wait a while and run the command again. If it stays, report it as a security problem. Help: $HELP" \
		"Das ist kein Fehler von dir: Warte eine Weile und starte den Befehl noch einmal. Bleibt es dabei, melde es als Sicherheitsproblem. Hilfe: $HELP"
}

# check_sum <file>: the line of <file> in SHA256SUMS, and only that one.
check_sum() {
	grep "  $1\$" SHA256SUMS | sha256sum -c - ||
		fail "$(msg "$1 does not match its line in SHA256SUMS (or has none): do not install. $(not_your_fault)" \
			"$1 passt nicht zu seiner Zeile in SHA256SUMS (oder hat keine): nicht installieren. $(not_your_fault)")"
}

# has_address: VereinOS has a web address (https) already.
has_address() { env -u VOS_CONFIG vos-core config get public_url 2>/dev/null | grep -q '^https:'; }

main() {
	printf '%s\n' "$VOS_VERSION" | grep -Eq '^20[0-9]{2}\.([1-9]|1[0-2])\.(0|[1-9][0-9]*)$' ||
		fail "$(msg "not a release build of get.sh; download get.sh from a release" "kein Release-Build von get.sh; lade get.sh aus einem Release")"

	domain=""
	yes=""
	proxy=""
	while [ $# -gt 0 ]; do
		case $1 in
		--domain)
			[ $# -ge 2 ] || { usage; fail "$(msg "--domain needs a value" "--domain braucht einen Wert")"; }
			domain=$2
			shift 2
			;;
		--domain=*)
			domain=${1#--domain=}
			shift
			;;
		--yes | -y) yes=--yes; shift ;;
		--proxy | -p) proxy=--proxy; shift ;;
		-h | --help) usage; exit 0 ;;
		*) usage; fail "$(msg "unknown option" "unbekannte Option") $1" ;;
		esac
	done

	if [ "$(id -u)" -ne 0 ]; then
		command -v sudo >/dev/null 2>&1 ||
			fail "$(msg "please run as root (log in as root or use su -, then the same command); sudo is not installed" \
				"bitte als root starten (als root anmelden oder su - nehmen, dann derselbe Befehl); sudo ist nicht installiert")"
		fail "$(msg "please run as root: curl -fsSL https://github.com/vereinos/vereinos/releases/download/v$VOS_VERSION/get.sh | sudo sh" \
			"bitte als root starten: curl -fsSL https://github.com/vereinos/vereinos/releases/download/v$VOS_VERSION/get.sh | sudo sh")"
	fi
	for tool in sha256sum dpkg mktemp; do
		command -v "$tool" >/dev/null 2>&1 || fail "$(msg "$tool is missing; is this Debian 13?" "$tool fehlt; ist das Debian 13?")"
	done
	arch=$(dpkg --print-architecture)
	case $arch in
	amd64 | arm64) ;;
	*) fail "$(msg "architecture $arch is not supported, only amd64 and arm64" "die Architektur $arch wird nicht unterstützt, nur amd64 und arm64")" ;;
	esac

	# install.sh checks the domain; here only what would break the call.
	case $domain in
	-* | *[[:space:]]*) fail "$(msg "\"$domain\" is not a domain such as verein.example" "\"$domain\" ist keine Domain wie verein.example")" ;;
	esac

	# A minimal Debian lacks ssh-keygen (and maybe curl): install them, the
	# only change before the signature is checked.
	packages=""
	command -v ssh-keygen >/dev/null 2>&1 || packages="$packages openssh-client"
	command -v curl >/dev/null 2>&1 || packages="$packages curl"
	if [ -n "$packages" ]; then
		packages="$packages ca-certificates"
		command -v apt-get >/dev/null 2>&1 || fail "$(msg "missing:$packages, and apt-get is not there to install them" "es fehlt:$packages, und apt-get ist nicht da, um es zu installieren")"
		echo "→ $(msg install installiere)$packages (apt-get)"
		DEBIAN_FRONTEND=noninteractive apt-get update -q </dev/null ||
			fail "$(msg "apt-get update failed: check the network and /etc/apt/sources.list, then run the command again" \
				"apt-get update ist fehlgeschlagen: prüfe das Netz und /etc/apt/sources.list, dann starte den Befehl noch einmal")"
		installed=$packages
		# shellcheck disable=SC2086 # a list of package names
		DEBIAN_FRONTEND=noninteractive apt-get install -y -q $packages </dev/null ||
			fail "$(msg "apt-get could not install$packages; install them with apt-get install$packages, then run the command again" \
				"apt-get konnte$packages nicht installieren; installiere es mit apt-get install$packages, dann starte den Befehl noch einmal")"
	fi
	for tool in curl ssh-keygen; do
		command -v "$tool" >/dev/null 2>&1 || fail "$(msg "$tool is missing" "$tool fehlt")"
	done
	# Before 8.1 ssh-keygen has no -Y and getopt complains about the option.
	if ssh-keygen -Y _ 2>&1 | grep -Eq '(unknown|illegal|invalid) option'; then
		fail "$(msg "OpenSSH 8.1 or newer needed (ssh-keygen -Y)" "OpenSSH 8.1 oder neuer nötig (ssh-keygen -Y)")"
	fi

	tmp=$(mktemp -d) || fail "$(msg "could not create a temporary folder" "konnte keinen temporären Ordner anlegen")"
	trap 'cd / && rm -rf "$tmp"' EXIT
	trap 'exit 2' HUP INT TERM
	chmod 0700 "$tmp"
	cd "$tmp"

	base=https://github.com/vereinos/vereinos/releases/download/v$VOS_VERSION
	deb=vereinos_${VOS_VERSION}_${arch}.deb
	echo "→ $(msg download lade) VereinOS $VOS_VERSION ($arch)"
	fetch install.sh "$base/install.sh"
	fetch "$deb" "$base/$deb"
	fetch SHA256SUMS "$base/SHA256SUMS"
	fetch SHA256SUMS.sig "$base/SHA256SUMS.sig"
	# The allowed keys from the Git repository at the tag, not from the release.
	fetch allowed_signers "https://raw.githubusercontent.com/vereinos/vereinos/v$VOS_VERSION/packaging/allowed_signers"

	echo "→ $(msg "check signature and checksums" "prüfe Signatur und Prüfsummen")"
	if ! verified=$(ssh-keygen -Y verify -f allowed_signers -I release@vereinos -n vereinos-release -s SHA256SUMS.sig <SHA256SUMS 2>&1); then
		printf '%s\n' "$verified" >&2
		fail "$(msg "the signature of SHA256SUMS is not valid: do not install. $(not_your_fault)" \
			"die Signatur von SHA256SUMS ist nicht gültig: nicht installieren. $(not_your_fault)")"
	fi
	fingerprint=$(printf '%s\n' "$verified" | grep -o 'SHA256:[A-Za-z0-9+/=]*' | head -n 1)
	say "  signed by the release key $fingerprint (docs/installation.md names it)" \
		"  signiert mit dem Release-Schlüssel $fingerprint (docs/installation.md nennt ihn)"
	check_sum install.sh
	check_sum "$deb"

	set -- --deb "$deb"
	[ -z "$domain" ] || set -- "$@" --domain "$domain"
	[ -z "$yes" ] || set -- "$@" "$yes"
	[ -z "$proxy" ] || set -- "$@" "$proxy"
	# With curl | sh stdin is the pipe; install.sh asks on /dev/tty itself.
	rc=0
	sh install.sh "$@" </dev/null || rc=$?
	# Without a terminal, or with -y, install.sh did not ask for the domain;
	# after an update there may be one already.
	if [ "$rc" -eq 0 ] && ! has_address && [ -z "$domain" ] && { [ -n "$yes" ] || ! have_tty; }; then
		say "get.sh: no domain yet. Set it up later in the administration, or run the same command again in a console without -y: it asks for the web address." \
			"get.sh: noch keine Domain. Richte sie später in der Verwaltung ein, oder starte denselben Befehl noch einmal in einer Konsole ohne -y: er fragt nach der Internetadresse."
	fi
	exit "$rc"
}

main "$@"
