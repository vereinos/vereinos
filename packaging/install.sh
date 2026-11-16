#!/bin/sh
# Installs VereinOS on a fresh Debian 13 server (amd64, arm64) from the
# downloaded package. Checks everything first and changes nothing before
# all checks pass; a second run changes nothing that is already set up.
# Guide: docs/installation.md. Writes no log file: the one-time code of the
# setup page appears on this terminal only.
#
# It checks the package against SHA256SUMS, not the signature of SHA256SUMS:
# it comes from the same server as the files it would have to check. Verify
# SHA256SUMS.sig with ssh-keygen -Y verify and packaging/allowed_signers
# from the Git tag before running it (docs/installation.md).
#
#   sudo sh install.sh --deb vereinos_<version>_<arch>.deb [--domain verein.example] [--yes]
#
# Exit codes: 0 done, 1 a step failed (apt-get, systemctl), 2 a check failed
# or wrong usage; with 2 nothing was changed.
set -eu

PORTS="80 443"
CODE_WAIT=30

usage() {
	cat >&2 <<'EOF'
usage: sudo sh install.sh --deb <vereinos_<version>_<arch>.deb> [--domain <domain>] [--yes]

  --deb <file>       the package; SHA256SUMS must lie next to it (verify its
                     signature first, see docs/installation.md)
  --domain <domain>  e.g. verein.example: sets public_url https://<domain> and
                     tls acme (certificates from Let's Encrypt)
  --yes              do not ask before switching off the system-wide Docker
EOF
	exit 2
}
fail() {
	printf 'install.sh: %s\n' "$*" >&2
	printf 'Nothing was changed.\n' >&2
	exit 2
}
warn() { printf 'warning: %s\n' "$*" >&2; }
step() { printf '→ %s\n' "$*"; }

deb=""
domain=""
yes=false
while [ $# -gt 0 ]; do
	case $1 in
	--deb) [ $# -ge 2 ] || usage; deb=$2; shift 2 ;;
	--deb=*) deb=${1#--deb=}; shift ;;
	--domain) [ $# -ge 2 ] || usage; domain=$2; shift 2 ;;
	--domain=*) domain=${1#--domain=}; shift ;;
	--yes | -y) yes=true; shift ;;
	-h | --help) usage ;;
	*) printf 'install.sh: unknown option %s\n' "$1" >&2; usage ;;
	esac
done
[ -n "$deb" ] || usage

# --- Checks: nothing below changes the system until "Install". ---

[ "$(id -u)" -eq 0 ] || fail "please run as root: sudo sh install.sh …"

[ -r /etc/os-release ] || fail "/etc/os-release is missing; VereinOS needs Debian 13"
# shellcheck source=/dev/null
os_id=$(. /etc/os-release && printf '%s' "${ID:-}")
# shellcheck source=/dev/null
os_version=$(. /etc/os-release && printf '%s' "${VERSION_ID:-}")
[ "$os_id" = debian ] && [ "$os_version" = 13 ] ||
	fail "this is $os_id $os_version; VereinOS needs Debian 13 (trixie)"

arch=$(dpkg --print-architecture)
case $arch in amd64 | arm64) ;; *) fail "architecture $arch is not supported, only amd64 and arm64" ;; esac

[ -f "$deb" ] || fail "package $deb not found"
case $deb in /*) ;; *) deb=$(pwd)/$deb ;; esac
# The checksum first, so the fields below come from the checked download.
# It protects against broken downloads, not against a tampered server:
# signatures come later (docs/installation.md).
sums=$(dirname "$deb")/SHA256SUMS
[ -f "$sums" ] || fail "SHA256SUMS is missing next to $deb; download it from the same release"
name=$(basename "$deb")
want=$(awk -v f="$name" '$2 == f || $2 == "*" f { print $1; exit }' "$sums")
[ -n "$want" ] || fail "SHA256SUMS has no entry for $name"
have=$(sha256sum "$deb" | cut -d' ' -f1)
[ "$have" = "$want" ] || fail "checksum of $name does not match SHA256SUMS: the download is broken, download it again"
[ "$(dpkg-deb --field "$deb" Package 2>/dev/null)" = vereinos ] || fail "$deb is not the package vereinos"
deb_arch=$(dpkg-deb --field "$deb" Architecture)
[ "$deb_arch" = "$arch" ] || fail "$deb is for $deb_arch, this server is $arch: download vereinos_*_$arch.deb"
deb_version=$(dpkg-deb --field "$deb" Version)


[ "$(cat /proc/1/comm 2>/dev/null)" = systemd ] && [ -d /run/systemd/system ] ||
	fail "systemd is not running as PID 1 (containers without systemd are not supported)"
[ "$(stat -fc %T /sys/fs/cgroup)" = cgroup2fs ] ||
	fail "the server does not use cgroup v2, which rootless Docker needs for module limits"
userns=$(cat /proc/sys/user/max_user_namespaces 2>/dev/null || echo 0)
[ "$userns" -gt 0 ] || fail "user namespaces are off (user.max_user_namespaces = 0); rootless Docker needs them"
if [ -r /proc/sys/kernel/unprivileged_userns_clone ] && [ "$(cat /proc/sys/kernel/unprivileged_userns_clone)" != 1 ]; then
	fail "unprivileged user namespaces are off (kernel.unprivileged_userns_clone = 0); rootless Docker needs them"
fi

command -v ss >/dev/null 2>&1 || fail "ss is missing: apt-get install iproute2"
for port in $PORTS; do
	users=$(ss -Hltnp "sport = :$port" 2>/dev/null)
	[ -n "$users" ] || continue
	# A second run: vos-core itself listens there with tls acme.
	case $users in *'"vos-core"'*) continue ;; esac
	fail "port $port is in use, often by a web server such as Apache or nginx; VereinOS needs ports 80 and 443 for itself.
Show which program: ss -ltnp 'sport = :$port'"
done

if [ -n "$domain" ]; then
	domain=$(printf '%s' "$domain" | tr '[:upper:]' '[:lower:]')
	domain=${domain%.}
	printf '%s\n' "$domain" | grep -Eq '^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z][a-z0-9-]{0,61}[a-z0-9]$' ||
		fail "$domain is not a domain such as verein.example (no https://, no path, no IP address)"
	case $domain in localhost | *.localhost) fail "localhost gets no certificate; use the public domain of the server" ;; esac
	if command -v vos-core >/dev/null 2>&1 && [ -e /etc/vereinos/core.json ]; then
		current=$(env -u VOS_CONFIG vos-core config get public_url 2>/dev/null || true)
		case $current in
		"https://$domain" | http://localhost* | http://*.localhost | http://*.localhost:*) ;;
		*) fail "public_url is already $current; change it in the administration (Domain) or with: sudo vos-core config set public_url https://$domain" ;;
		esac
	fi
fi

# The system-wide Docker daemon of docker.io runs as root; VereinOS uses its
# own rootless Docker (vos-docker) and switches the other one off. Only on a
# server without containers: they would stop.
docker_off=false
if [ -d /var/lib/docker/containers ] && [ -n "$(ls -A /var/lib/docker/containers 2>/dev/null)" ]; then
	fail "the system-wide Docker daemon has containers (/var/lib/docker/containers). VereinOS needs a server of its own; use a fresh server or remove the containers first"
fi
if ! systemctl -q is-enabled docker.service docker.socket 2>/dev/null &&
	! systemctl -q is-active docker.service docker.socket 2>/dev/null &&
	dpkg-query -W -f='${Status}' docker.io 2>/dev/null | grep -q 'install ok installed'; then
	: # installed and switched off already
else
	docker_off=true
	if ! $yes; then
		[ -t 0 ] || fail "the system-wide Docker daemon (docker.service) will be switched off; confirm with --yes"
		printf 'VereinOS runs its own rootless Docker and switches off the system-wide Docker daemon (docker.service). Continue? [y/N] '
		read -r answer || answer=""
		case $answer in y | Y | yes | j | J | ja) ;; *) fail "cancelled" ;; esac
	fi
fi

mem_kb=$(awk '/^MemTotal:/ { print $2 }' /proc/meminfo)
# A "2 GB" server shows a bit less than 2 GiB.
[ "$mem_kb" -ge 1900000 ] || warn "only $((mem_kb / 1024)) MB RAM; VereinOS with modules needs about 2 GB"
if [ "$(timedatectl show -p NTPSynchronized --value 2>/dev/null)" != yes ]; then
	warn "the clock is not synchronized (timedatectl); passkeys and certificates need the right time"
fi

# --- Install ---

step "Installing vereinos $deb_version"
export DEBIAN_FRONTEND=noninteractive
# postinst then leaves the hint about the system-wide Docker to this script.
export VOS_INSTALL_SH=1
apt-get update -q >/dev/null || { echo "install.sh: apt-get update failed" >&2; exit 1; }
apt-get install -y -q "$deb" || { echo "install.sh: apt-get install failed" >&2; exit 1; }

if $docker_off; then
	if [ -n "$(ls -A /var/lib/docker/containers 2>/dev/null)" ]; then
		echo "install.sh: the system-wide Docker daemon has containers now; left it running" >&2
		exit 1
	fi
	step "Switching off the system-wide Docker daemon (docker.service)"
	systemctl disable --now docker.socket docker.service >/dev/null 2>&1 || true
fi

if [ -n "$domain" ]; then
	current=$(env -u VOS_CONFIG vos-core config get public_url 2>/dev/null || true)
	tls=$(env -u VOS_CONFIG vos-core config get tls 2>/dev/null || true)
	if [ "$current" != "https://$domain" ] || [ "$tls" != acme ]; then
		step "Setting the domain $domain (public_url, tls acme)"
		# public_url first: tls acme requires an https public_url.
		env -u VOS_CONFIG vos-core config set public_url "https://$domain" >/dev/null || exit 1
		env -u VOS_CONFIG vos-core config set tls acme >/dev/null || exit 1
		systemctl restart vos-core.service || { echo "install.sh: restarting vos-core failed, see: journalctl -u vos-core" >&2; exit 1; }
	fi
fi

# --- Next steps ---

# public_addrs <4|6>: global addresses of the own interfaces without
# private, shared (CGNAT) and unique-local ranges; the setup step "Domain"
# checks the records in detail.
public_addrs() {
	ip -o "-$1" addr show scope global 2>/dev/null | awk '$0 !~ / (temporary|deprecated) / { split($4, a, "/"); print a[1] }' |
		grep -Ev '^(10\.|127\.|169\.254\.|192\.168\.|172\.(1[6-9]|2[0-9]|3[01])\.|100\.(6[4-9]|[7-9][0-9]|1[01][0-9]|12[0-7])\.|f[cd]|fe[89ab])' || true
}

if [ -n "$domain" ]; then
	echo
	echo "DNS records at your domain provider (both names to this server):"
	found=false
	for a in $(public_addrs 4); do
		printf '  %-28s A     %s\n' "$domain" "$a" "*.$domain" "$a"
		found=true
	done
	for a in $(public_addrs 6); do
		printf '  %-28s AAAA  %s\n' "$domain" "$a" "*.$domain" "$a"
		found=true
	done
	$found || echo "  (no public address found on the interfaces; use the address your provider shows)"
	echo "  Ports 80 and 443 (TCP) must be open, also in the firewall of the provider."
	url="https://$domain/einrichten"
else
	url="http://localhost:8300/einrichten"
	echo
	echo "No domain yet. Set it up later in the administration (Administration → Club →"
	echo "Domain and certificates, with the DNS records), or run again with"
	echo "  sudo sh install.sh --deb $name --domain <domain>"
	echo "Until then VereinOS listens on this server only. Open the page through SSH:"
	echo "  ssh -L 8300:localhost:8300 root@<server>"
fi

# The code is in the journal of the current run of vos-core only.
code=""
i=0
while [ $i -lt $CODE_WAIT ]; do
	invocation=$(systemctl show -p InvocationID --value vos-core.service 2>/dev/null || true)
	if [ -n "$invocation" ]; then
		code=$(journalctl -q -o cat "_SYSTEMD_INVOCATION_ID=$invocation" 2>/dev/null |
			sed -n 's/.*no administrator account yet.* code=\([^ ]*\).*/\1/p' | tail -n 1)
		[ -n "$code" ] && break
		# Started without a code: there is an administrator already.
		journalctl -q -o cat "_SYSTEMD_INVOCATION_ID=$invocation" 2>/dev/null | grep -q 'vos-core listening' && break
	fi
	sleep 1
	i=$((i + 1))
done

echo
echo "Set up VereinOS in the browser: $url"
if [ -n "$code" ]; then
	echo "One-time code (valid 60 minutes, once): $code"
else
	echo "No one-time code: an administrator exists already, or vos-core has not started."
	echo "See: sudo journalctl -u vos-core   (a restart gives a new code while there is no administrator)"
fi

echo
echo "Backups run every night as soon as there is a key. Create it with"
echo "  sudo vos-core backup keygen"
echo "and keep the identity it prints off this server (password manager, paper)."
