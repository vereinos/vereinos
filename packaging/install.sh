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
#   sudo sh install.sh --deb vereinos_<version>_<arch>.deb [--domain verein.example] [--proxy] [--yes]
#
# Questions come from the terminal ($TTY), not from stdin, so they also work
# with curl | sh; without a terminal it asks nothing. Texts are German when
# LC_ALL, LC_MESSAGES or LANG (the first one set) starts with "de".
#
# Exit codes: 0 done, 1 a step failed (apt-get, systemctl), 2 a check failed
# or wrong usage; with 2 nothing was changed.
set -eu

TTY=/dev/tty

PORTS="80 443"
CODE_WAIT=30
WEBSERVER_DIR=/etc/vereinos/webserver
CONFIG=/etc/vereinos/core.json
GUIDE=https://github.com/vereinos/vereinos/blob/main/docs

case ${LC_ALL:-${LC_MESSAGES:-${LANG:-}}} in de*) de=true ;; *) de=false ;; esac

# msg <en> <de>: the text in the language of the terminal; say adds a newline.
msg() { if $de; then printf '%s' "$2"; else printf '%s' "$1"; fi; }
say() { if $de; then printf '%s\n' "$2"; else printf '%s\n' "$1"; fi; }

usage() {
	if $de; then
		cat >&2 <<'EOF'
Aufruf: sudo sh install.sh --deb <vereinos_<version>_<arch>.deb> [--domain <domain>] [--proxy] [--yes]

  --deb <datei>      das Paket; SHA256SUMS muss daneben liegen (vorher die
                     Signatur prüfen, siehe docs/installation.md)
  --domain <domain>  die Internetadresse (Domain), z. B. verein.example: setzt
                     public_url https://<domain> und tls acme (Zertifikate von
                     Let's Encrypt); ohne fragt das Skript im Terminal
  --proxy, -p        belegt Apache oder nginx schon Port 80/443: VereinOS
                     dahinter einrichten, ohne zu fragen (nur mit Domain)
  --yes, -y          nicht fragen (keine Domain-Frage, den systemweiten
                     Docker ohne Rückfrage abschalten)
EOF
	else
		cat >&2 <<'EOF'
usage: sudo sh install.sh --deb <vereinos_<version>_<arch>.deb> [--domain <domain>] [--proxy] [--yes]

  --deb <file>       the package; SHA256SUMS must lie next to it (verify its
                     signature first, see docs/installation.md)
  --domain <domain>  the web address (domain), e.g. verein.example: sets
                     public_url https://<domain> and tls acme (certificates
                     from Let's Encrypt); without it the script asks on the
                     terminal
  --proxy, -p        when Apache or nginx uses port 80/443 already: set up
                     VereinOS behind it without asking (only with a domain)
  --yes, -y          do not ask (no question for the domain, switch off the
                     system-wide Docker without asking)
EOF
	fi
	exit 2
}
fail() {
	printf 'install.sh: %s\n' "$*" >&2
	say 'Nothing was changed.' 'Es wurde nichts geändert.' >&2
	exit 2
}
warn() { printf '%s %s\n' "$(msg warning: Warnung:)" "$*" >&2; }
step() { printf '→ %s\n' "$*"; }

deb=""
domain=""
yes=false
proxy=false
while [ $# -gt 0 ]; do
	case $1 in
	--deb) [ $# -ge 2 ] || usage; deb=$2; shift 2 ;;
	--deb=*) deb=${1#--deb=}; shift ;;
	--domain) [ $# -ge 2 ] || usage; domain=$2; shift 2 ;;
	--domain=*) domain=${1#--domain=}; shift ;;
	--yes | -y) yes=true; shift ;;
	--proxy | -p) proxy=true; shift ;;
	-h | --help) usage ;;
	*) printf 'install.sh: %s %s\n' "$(msg 'unknown option' 'unbekannte Option')" "$1" >&2; usage ;;
	esac
done
[ -n "$deb" ] || usage

# Questions only with a terminal; it stays open on descriptor 3, so a file
# of answers (in tests) is read line by line.
tty_ok=false
if (: <"$TTY") 2>/dev/null; then
	exec 3<"$TTY"
	tty_ok=true
fi

# ask <en> <de>: shows the question and reads one line from the terminal
# into answer (blanks around it removed); fails at the end of input.
ask() {
	printf '%s ' "$(msg "$1" "$2")" >&2
	answer=""
	read -r answer <&3 || return 1
}

# confirm <y|n> <en> <de>: a yes/no question, Enter gives the default;
# 0 yes, 1 no or end of input.
confirm() {
	default=$1
	shift
	while :; do
		if [ "$default" = y ]; then
			ask "$1 [Y/n]" "$2 [J/n]" || return 1
		else
			ask "$1 [y/N]" "$2 [j/N]" || return 1
		fi
		[ -n "$answer" ] || answer=$default
		case $answer in
		j | J | ja | Ja | JA | y | Y | yes | Yes | YES) return 0 ;;
		n | N | nein | Nein | NEIN | no | No | NO) return 1 ;;
		esac
		say 'Please answer y (yes) or n (no).' 'Bitte antworte mit j (ja) oder n (nein).' >&2
	done
}

# shown <text>: text typed by someone, safe to show (no control characters).
shown() { printf '%s' "$1" | tr -c '[:alnum:].:/_-' '?'; }

# normalize_domain <text>: lower case, without the dot at the end.
normalize_domain() {
	d=$(printf '%s' "$1" | tr '[:upper:]' '[:lower:]')
	printf '%s' "${d%.}"
}

# domain_problem <domain>: why it is not a domain for VereinOS; empty if it is.
domain_problem() {
	case $1 in
	*[!a-z0-9.-]* | '') ;;
	localhost | *.localhost)
		msg "localhost gets no certificate; use the public domain of the server" \
			"localhost bekommt kein Zertifikat; nimm die öffentliche Domain des Servers"
		return
		;;
	*) printf '%s\n' "$1" | grep -Eq '^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z][a-z0-9-]{0,61}[a-z0-9]$' && return ;;
	esac
	msg "$(shown "$1") is not a domain such as verein.example (no https://, no path, no IP address)" \
		"$(shown "$1") ist keine Domain wie verein.example (ohne https://, ohne Pfad, keine IP-Adresse)"
}

# typed_domain <text>: an answer to the question for the domain, without
# http:// or https:// in front and / at the end, which people often type.
typed_domain() {
	d=$(normalize_domain "$1")
	d=${d#http://}
	d=${d#https://}
	d=${d%/}
	normalize_domain "$d"
}

# core_get <key>: the value in the configuration of an installed vos-core.
core_get() {
	command -v vos-core >/dev/null 2>&1 && [ -e "$CONFIG" ] || return 0
	env -u VOS_CONFIG vos-core config get "$1" 2>/dev/null || true
}

# --- Checks: nothing below changes the system until "Install". ---

[ "$(id -u)" -eq 0 ] || fail "$(msg "please run as root: sudo sh install.sh …" "bitte als root starten: sudo sh install.sh …")"

[ -r /etc/os-release ] || fail "$(msg "/etc/os-release is missing; VereinOS needs Debian 13" "/etc/os-release fehlt; VereinOS braucht Debian 13")"
# shellcheck source=/dev/null
os_id=$(. /etc/os-release && printf '%s' "${ID:-}")
# shellcheck source=/dev/null
os_version=$(. /etc/os-release && printf '%s' "${VERSION_ID:-}")
[ "$os_id" = debian ] && [ "$os_version" = 13 ] ||
	fail "$(msg "this is $os_id $os_version; VereinOS needs Debian 13 (trixie)" "das hier ist $os_id $os_version; VereinOS braucht Debian 13 (trixie)")"

arch=$(dpkg --print-architecture)
case $arch in amd64 | arm64) ;; *) fail "$(msg "architecture $arch is not supported, only amd64 and arm64" "die Architektur $arch wird nicht unterstützt, nur amd64 und arm64")" ;; esac

[ -f "$deb" ] || fail "$(msg "package $deb not found" "Paket $deb nicht gefunden")"
case $deb in /*) ;; *) deb=$(pwd)/$deb ;; esac
# The checksum first, so the fields below come from the checked download.
# It protects against broken downloads, not against a tampered server:
# signatures come later (docs/installation.md).
sums=$(dirname "$deb")/SHA256SUMS
[ -f "$sums" ] || fail "$(msg "SHA256SUMS is missing next to $deb; download it from the same release" "SHA256SUMS fehlt neben $deb; lade es aus demselben Release")"
name=$(basename "$deb")
want=$(awk -v f="$name" '$2 == f || $2 == "*" f { print $1; exit }' "$sums")
[ -n "$want" ] || fail "$(msg "SHA256SUMS has no entry for $name" "SHA256SUMS hat keinen Eintrag für $name")"
have=$(sha256sum "$deb" | cut -d' ' -f1)
[ "$have" = "$want" ] || fail "$(msg "checksum of $name does not match SHA256SUMS: the download is broken, download it again" "die Prüfsumme von $name passt nicht zu SHA256SUMS: der Download ist kaputt, lade ihn noch einmal")"
[ "$(dpkg-deb --field "$deb" Package 2>/dev/null)" = vereinos ] || fail "$(msg "$deb is not the package vereinos" "$deb ist nicht das Paket vereinos")"
deb_arch=$(dpkg-deb --field "$deb" Architecture)
[ "$deb_arch" = "$arch" ] || fail "$(msg "$deb is for $deb_arch, this server is $arch: download vereinos_*_$arch.deb" "$deb ist für $deb_arch, dieser Server ist $arch: lade vereinos_*_$arch.deb")"
deb_version=$(dpkg-deb --field "$deb" Version)

# What cheap container servers (LXC, OpenVZ) lack; the fix is another kind of server.
server_type=$(msg "This depends on the type of server: order a virtual machine (KVM) with Debian 13 at your provider, not a container." \
	"Das liegt am Server-Typ: Bestelle beim Anbieter eine virtuelle Maschine (KVM) mit Debian 13, keinen Container.")
[ "$(cat /proc/1/comm 2>/dev/null)" = systemd ] && [ -d /run/systemd/system ] ||
	fail "$(msg "systemd is not running as PID 1 (containers without systemd are not supported)." "systemd läuft nicht als PID 1 (Container ohne systemd gehen nicht).") $server_type"
[ "$(stat -fc %T /sys/fs/cgroup)" = cgroup2fs ] ||
	fail "$(msg "the server does not use cgroup v2, which rootless Docker needs for module limits." "der Server nutzt kein cgroup v2, das rootless Docker für die Grenzen der Module braucht.") $server_type"
userns=$(cat /proc/sys/user/max_user_namespaces 2>/dev/null || echo 0)
[ "$userns" -gt 0 ] || fail "$(msg "user namespaces are off (user.max_user_namespaces = 0); rootless Docker needs them." "User-Namespaces sind aus (user.max_user_namespaces = 0); rootless Docker braucht sie.") $server_type"
if [ -r /proc/sys/kernel/unprivileged_userns_clone ] && [ "$(cat /proc/sys/kernel/unprivileged_userns_clone)" != 1 ]; then
	fail "$(msg "unprivileged user namespaces are off (kernel.unprivileged_userns_clone = 0); rootless Docker needs them." "unprivilegierte User-Namespaces sind aus (kernel.unprivileged_userns_clone = 0); rootless Docker braucht sie.") $server_type"
fi
command -v ss >/dev/null 2>&1 || fail "$(msg "ss is missing: apt-get install iproute2" "ss fehlt: apt-get install iproute2")"

# The domain: from --domain, else asked (at most three tries), else none.
# A second run keeps the https address set before without asking.
if [ -z "$domain" ] && ! $yes && $tty_ok; then
	current=$(core_get public_url)
	case $current in https://*) [ -n "$(domain_problem "${current#https://}")" ] || domain=${current#https://} ;; esac
	if [ -n "$domain" ]; then
		say "VereinOS uses the web address $domain already." "VereinOS nutzt schon die Internetadresse $domain."
	else
		tries=0
		while [ $tries -lt 3 ]; do
			tries=$((tries + 1))
			ask "Which web address (domain) should VereinOS use, e.g. club.example? It must be yours (bought from a domain provider). Leave empty to test first:" \
				"Unter welcher Internetadresse (Domain) soll VereinOS erreichbar sein, z. B. verein.example? Sie muss dir gehören (z. B. bei einem Domain-Anbieter gekauft). Leer lassen, wenn du erst testen willst:" || answer=""
			[ -n "$answer" ] || break
			candidate=$(typed_domain "$answer")
			problem=$(domain_problem "$candidate")
			if [ -n "$problem" ]; then
				printf '%s\n' "$problem" >&2
				say "Type it once more, or press Enter without text to set it up later." "Tipp sie noch einmal, oder drück Enter ohne Text, um sie später einzurichten." >&2
				continue
			fi
			# www.<domain> would put the modules under *.www.<domain>.
			case $candidate in
			www.*.*)
				if confirm y "VereinOS uses the address without www. Did you mean ${candidate#www.}?" \
					"VereinOS nutzt die Adresse ohne www. Meinst du ${candidate#www.}?"; then
					candidate=${candidate#www.}
				fi
				;;
			esac
			domain=$candidate
			break
		done
		[ -n "$domain" ] || [ -z "$answer" ] ||
			say "Continuing without a web address; you can set it up later." "Es geht ohne Internetadresse weiter; du kannst sie später einrichten." >&2
	fi
fi

if [ -n "$domain" ]; then
	domain=$(normalize_domain "$domain")
	problem=$(domain_problem "$domain")
	[ -z "$problem" ] || fail "$problem"
	current=$(core_get public_url)
	case $current in
	'' | "https://$domain" | http://localhost* | http://*.localhost | http://*.localhost:*) ;;
	*) fail "$(msg "public_url is already $current: VereinOS has another web address. Change it in the administration (Administration → Club → Domain and certificates), or with: sudo vos-core config set public_url https://$domain" \
		"public_url ist schon $current: VereinOS hat schon eine andere Internetadresse. Ändere sie in der Verwaltung (Verwaltung → Verein → Domain und Zertifikate) oder mit: sudo vos-core config set public_url https://$domain")" ;;
	esac
fi

# Ports 80 and 443: free, used by vos-core itself (a second run with tls
# acme), or by another web server that VereinOS can run behind.
busy=""
prog=""
for port in $PORTS; do
	users=$(ss -Hltnp "sport = :$port" 2>/dev/null)
	[ -n "$users" ] || continue
	case $users in *'"vos-core"'*) continue ;; esac
	busy="$busy${busy:+/}$port"
	[ -n "$prog" ] || prog=$(printf '%s\n' "$users" | sed -n 's/.*users:(("\([A-Za-z0-9._-]*\)".*/\1/p' | head -n 1)
done
proxy_mode=false
if [ -n "$domain" ] && $proxy; then
	proxy_mode=true
elif [ -n "$busy" ]; then
	who=${prog:-$(msg "another program" "ein anderes Programm")}
	if [ -z "$domain" ]; then
		# An update with --yes leaves the address and the web server as they are.
		case $(core_get public_url) in https://*) ;; *)
			say "Note: port $busy is used by $who. Without a web address this does not matter: VereinOS listens on this server only (127.0.0.1:8300)." \
				"Hinweis: Port $busy benutzt schon $who. Ohne Internetadresse macht das nichts: VereinOS lauscht dann nur auf diesem Server (127.0.0.1:8300)."
			;;
		esac
	elif [ "$(core_get public_url)" = "https://$domain" ] && [ "$(core_get tls)" = off ] && [ "$(core_get trusted_proxies)" = "127.0.0.1,::1" ]; then
		proxy_mode=true
	else
		# What to do instead: a fresh server, or switch the program off.
		if [ -n "$prog" ]; then
			instead=$(msg "VereinOS needs ports 80 and 443 for itself: use a fresh server, or switch off $prog (systemctl stop $prog, then systemctl disable $prog) and run the command again." \
				"VereinOS braucht Port 80 und 443 für sich: Nimm einen frischen Server, oder schalte $prog ab (systemctl stop $prog, dann systemctl disable $prog) und starte den Befehl noch einmal.")
		else
			instead=$(msg "VereinOS needs ports 80 and 443 for itself: use a fresh server, or switch off the program (ss -ltnp shows it) and run the command again." \
				"VereinOS braucht Port 80 und 443 für sich: Nimm einen frischen Server, oder schalte das Programm ab (ss -ltnp zeigt es) und starte den Befehl noch einmal.")
		fi
		if $tty_ok; then
			if confirm n "Port $busy is used by $who already. VereinOS can run behind $who (reverse proxy), but that is work for someone who knows $who: you need certificates for $domain and *.$domain (wildcard), copy a prepared file into the configuration of $who and reload it. Without that knowledge a fresh server is simpler. Set up VereinOS behind $who?" \
				"Port $busy benutzt schon $who. VereinOS kann hinter $who laufen (Reverse-Proxy), aber das ist Arbeit für jemanden, der sich mit $who auskennt: Du brauchst Zertifikate für $domain und *.$domain (Wildcard), kopierst eine vorbereitete Datei in die Konfiguration von $who und lädst sie neu. Ohne diese Kenntnisse ist ein frischer Server einfacher. VereinOS hinter $who einrichten?"; then
				proxy_mode=true
			else
				fail "$(msg "cancelled." "abgebrochen.") $instead"
			fi
		else
			fail "$(msg "port $busy is used by $who already. VereinOS can run behind it (reverse proxy): start the command in a console to answer the question, or add -p." \
				"Port $busy benutzt schon $who. VereinOS kann dahinter laufen (Reverse-Proxy): Starte den Befehl in einer Konsole, um die Frage zu beantworten, oder hänge -p an.") $instead"
		fi
	fi
fi

# The system-wide Docker daemon of docker.io runs as root; VereinOS uses its
# own rootless Docker (vos-docker) and switches the other one off. Only on a
# server without containers: they would stop.
docker_off=false
has_containers=$(msg "the system-wide Docker daemon has containers. VereinOS needs a server of its own; use a fresh server or remove the containers first (docker ps -a shows them)" \
	"der systemweite Docker hat Container. VereinOS braucht einen eigenen Server; nimm einen frischen Server oder entferne erst die Container (docker ps -a zeigt sie)")
if [ -d /var/lib/docker/containers ] && [ -n "$(ls -A /var/lib/docker/containers 2>/dev/null)" ]; then
	fail "$has_containers"
fi
docker_running=false
if systemctl -q is-enabled docker.service docker.socket 2>/dev/null || systemctl -q is-active docker.service docker.socket 2>/dev/null; then
	docker_running=true
	# Also containers outside /var/lib/docker (data-root in /etc/docker/daemon.json).
	if command -v docker >/dev/null 2>&1 && [ -n "$(docker ps -aq 2>/dev/null | head -n 1)" ]; then
		fail "$has_containers"
	fi
fi
if ! $docker_running && dpkg-query -W -f='${Status}' docker.io 2>/dev/null | grep -q 'install ok installed'; then
	: # installed and switched off already
elif ! $docker_running; then
	# A fresh server: docker.io comes with the package and is switched off
	# right after, nothing to ask.
	docker_off=true
else
	docker_off=true
	if ! $yes; then
		$tty_ok || fail "$(msg "Docker is set up on this server already. VereinOS brings its own, secured Docker and switches off the existing one. Without keyboard input I cannot ask: start the command in a console or add -y." \
			"Auf diesem Server ist schon Docker eingerichtet. VereinOS bringt ein eigenes, abgesichertes Docker mit und schaltet das vorhandene ab. Ohne Bildschirm-Eingabe kann ich nicht fragen: starte den Befehl in einer Konsole oder hänge -y an.")"
		confirm y "Docker is set up on this server already. VereinOS brings its own, secured Docker and switches off the existing one. There are no containers in it (checked), nothing is lost. Switch it off and go on?" \
			"Auf diesem Server ist schon Docker eingerichtet. VereinOS bringt ein eigenes, abgesichertes Docker mit und schaltet das vorhandene ab. Darin laufen keine Container (geprüft), es geht nichts verloren. Abschalten und weitermachen?" ||
			fail "$(msg cancelled abgebrochen)"
	fi
fi

mem_kb=$(awk '/^MemTotal:/ { print $2 }' /proc/meminfo)
# A "2 GB" server shows a bit less than 2 GiB.
[ "$mem_kb" -ge 1900000 ] || warn "$(msg "only $((mem_kb / 1024)) MB RAM; VereinOS with modules needs about 2 GB" "nur $((mem_kb / 1024)) MB Arbeitsspeicher; VereinOS mit Modulen braucht etwa 2 GB")"
if [ "$(timedatectl show -p NTPSynchronized --value 2>/dev/null)" != yes ]; then
	warn "$(msg "the clock is not synchronized; passkeys and certificates need the right time. Switch on the time sync with: timedatectl set-ntp true" "die Uhr ist nicht synchronisiert; Passkeys und Zertifikate brauchen die richtige Zeit. Zeitabgleich einschalten mit: timedatectl set-ntp true")"
fi

# --- Install ---

step "$(msg "Installing vereinos $deb_version" "Installiere vereinos $deb_version")"
export DEBIAN_FRONTEND=noninteractive
# postinst then leaves the hint about the system-wide Docker to this script.
export VOS_INSTALL_SH=1
# Without the terminal on descriptor 3: debconf in maintainer scripts uses it.
# stepfail <en> <de>: a step failed after changes began (exit 1).
stepfail() {
	printf 'install.sh: %s\n' "$(msg "$1" "$2")" >&2
	exit 1
}
# The version before, empty on the first installation.
old_version=$(dpkg-query -W -f='${Status} ${Version}' vereinos 2>/dev/null | sed -n 's/^[a-z]* ok installed //p')
apt-get update -q >/dev/null 3<&- ||
	stepfail "apt-get update failed: check that the server reaches the internet (ping -c 1 deb.debian.org), then run the command again." \
		"apt-get update ist fehlgeschlagen: Prüfe, ob der Server ins Internet kommt (ping -c 1 deb.debian.org), dann starte den Befehl noch einmal."
apt-get install -y -q "$deb" 3<&- ||
	stepfail "apt-get install failed (the reason is above). Run the command again; what is set up already stays." \
		"apt-get install ist fehlgeschlagen (der Grund steht darüber). Starte den Befehl noch einmal; was schon eingerichtet ist, bleibt."

if $docker_off; then
	if [ -n "$(ls -A /var/lib/docker/containers 2>/dev/null)" ]; then
		stepfail "the system-wide Docker daemon has containers now; it keeps running. VereinOS is installed, but needs a server of its own." \
			"der systemweite Docker hat jetzt Container; er läuft weiter. VereinOS ist installiert, braucht aber einen eigenen Server."
	fi
	step "$(msg "Switching off the system-wide Docker daemon (docker.service)" "Schalte den systemweiten Docker ab (docker.service)")"
	systemctl disable --now docker.socket docker.service >/dev/null 2>&1 || true
fi

# set_config <key> <value> [always]: sets the key unless it has the value
# already (with "always" it writes it into the file anyway, without counting
# as a change); changed tells whether vos-core needs a restart.
changed=false
set_config() {
	if [ "$(env -u VOS_CONFIG vos-core config get "$1" 2>/dev/null || true)" != "$2" ]; then
		changed=true
	elif [ "${3:-}" != always ]; then
		return 0
	fi
	env -u VOS_CONFIG vos-core config set "$1" "$2" >/dev/null || exit 1
}

if [ -n "$domain" ]; then
	if $proxy_mode; then
		step "$(msg "Setting the domain $domain behind ${prog:-the web server} (public_url, tls off, trusted_proxies)" "Setze die Domain $domain hinter ${prog:-dem Webserver} (public_url, tls off, trusted_proxies)")"
		set_config public_url "https://$domain"
		# Explicitly, also where it is the default: VereinOS must not take
		# the ports of the web server.
		set_config tls off always
		# Only this machine: the web server runs here.
		set_config trusted_proxies "127.0.0.1,::1"
	else
		step "$(msg "Setting the domain $domain (public_url, tls acme)" "Setze die Domain $domain (public_url, tls acme)")"
		# public_url first: tls acme requires an https public_url.
		set_config public_url "https://$domain"
		set_config tls acme
	fi
	if $changed; then
		systemctl restart vos-core.service ||
			stepfail "restarting vos-core failed; the reason shows: journalctl -u vos-core" \
				"der Neustart von vos-core ist fehlgeschlagen; den Grund zeigt: journalctl -u vos-core"
	fi
fi

# nginx_snippet, apache_snippet: the lines for the web server; the files are
# readable for all, they hold no secret, only the domain.
nginx_snippet() {
	cat <<EOF
# VereinOS behind nginx: copy into /etc/nginx/sites-available/vereinos,
# link it into /etc/nginx/sites-enabled/, then: nginx -t && systemctl reload nginx
# The certificates come from you (e.g. certbot); for *.$domain a wildcard
# certificate or one per module ($GUIDE/ingress.md#zertifikate).
server {
    listen 80;
    listen [::]:80;
    server_name $domain *.$domain;
    return 301 https://\$host\$request_uri;
}

server {
    listen 443 ssl;
    listen [::]:443 ssl;
    server_name $domain *.$domain;
    ssl_certificate     /etc/letsencrypt/live/$domain/fullchain.pem;
    ssl_certificate_key /etc/letsencrypt/live/$domain/privkey.pem;
    # As VereinOS itself with tls acme: browsers keep to https.
    add_header Strict-Transport-Security "max-age=31536000" always;
    # No limit here, VereinOS sets the limits: nginx passes the body on
    # while it comes in instead of storing it on disk first.
    client_max_body_size 0;

    location / {
        proxy_pass http://127.0.0.1:8300;
        proxy_set_header Host \$host;
        proxy_set_header X-Forwarded-For \$proxy_add_x_forwarded_for;
        proxy_http_version 1.1;
        proxy_request_buffering off;
        # Event streams (e.g. the chat) without delay.
        proxy_buffering off;
    }
}
EOF
}
apache_snippet() {
	cat <<EOF
# VereinOS behind Apache: first a2enmod proxy proxy_http ssl rewrite headers,
# then copy into /etc/apache2/sites-available/vereinos.conf, a2ensite vereinos,
# apache2ctl configtest && systemctl reload apache2
# The certificates come from you (e.g. certbot); for *.$domain a wildcard
# certificate or one per module ($GUIDE/ingress.md#zertifikate).
<VirtualHost *:80>
    ServerName $domain
    ServerAlias *.$domain
    RewriteEngine On
    RewriteRule ^ https://%{HTTP_HOST}%{REQUEST_URI} [R=301,L]
</VirtualHost>

<VirtualHost *:443>
    ServerName $domain
    ServerAlias *.$domain
    SSLEngine on
    SSLCertificateFile    /etc/letsencrypt/live/$domain/fullchain.pem
    SSLCertificateKeyFile /etc/letsencrypt/live/$domain/privkey.pem
    # As VereinOS itself with tls acme: browsers keep to https.
    Header always set Strict-Transport-Security "max-age=31536000"
    # No limit here, VereinOS sets the limits (mod_proxy passes the body on).
    LimitRequestBody 0
    ProxyPreserveHost On
    ProxyPass        / http://127.0.0.1:8300/
    ProxyPassReverse / http://127.0.0.1:8300/
</VirtualHost>
EOF
}

snippets=""
if [ -n "$domain" ] && $proxy_mode; then
	case $prog in
	nginx*) kinds=nginx ;;
	apache* | httpd*) kinds=apache ;;
	*) kinds="nginx apache" ;;
	esac
	(umask 022 && mkdir -p "$WEBSERVER_DIR")
	for kind in $kinds; do
		file=$WEBSERVER_DIR/$kind.conf
		"${kind}_snippet" >"$file.new"
		chmod 0644 "$file.new"
		mv -f "$file.new" "$file"
		snippets="$snippets $file"
	done
fi

# --- Next steps ---

# public_addrs <4|6>: global addresses of the own interfaces without
# private, shared (CGNAT) and unique-local ranges; the setup step "Domain"
# checks the records in detail.
public_addrs() {
	ip -o "-$1" addr show scope global 2>/dev/null | awk '$0 !~ / (temporary|deprecated) / { split($4, a, "/"); print a[1] }' |
		grep -Ev '^(10\.|127\.|169\.254\.|192\.168\.|172\.(1[6-9]|2[0-9]|3[01])\.|100\.(6[4-9]|[7-9][0-9]|1[01][0-9]|12[0-7])\.|f[cd]|fe[89ab])' || true
}

# resolve <name>: the addresses the resolver of this server gives for name.
resolve() {
	{
		getent ahostsv4 "$1" 2>/dev/null || true
		getent ahostsv6 "$1" 2>/dev/null || true
	} | awk '{ print $1 }' | grep -v '^::ffff:' | sort -u || true
}

# oneline: the lines of stdin as one line, separated by blanks.
oneline() { tr '\n' ' ' | sed 's/ *$//'; }

# check_dns: compares the records of the domain and of a random name below
# it (for *.domain) with the own public addresses; 0 all fine, 1 not yet,
# 2 cannot check (no getent).
check_dns() {
	command -v getent >/dev/null 2>&1 || return 2
	own=$({ public_addrs 4; public_addrs 6; } | oneline)
	random=$(tr -dc 'a-z0-9' </dev/urandom | head -c 12)
	result=0
	for host in "$domain" "$random.$domain"; do
		label=$host
		[ "$host" = "$domain" ] || label="*.$domain"
		got=$(resolve "$host")
		if [ -z "$got" ]; then
			state=$(msg "missing" "fehlt noch")
			result=1
		elif [ -z "$own" ]; then
			state="→ $(printf '%s\n' "$got" | oneline)"
		else
			other=""
			for a in $got; do
				case " $own " in *" $a "*) ;; *) other="$other${other:+ }$a" ;; esac
			done
			if [ -z "$other" ]; then
				state=$(msg "correct" "stimmt")
			else
				state="$(msg "points to another address" "zeigt auf eine andere Adresse") ($other)"
				result=1
			fi
		fi
		printf '  %-28s %s\n' "$label" "$state"
	done
	return $result
}

# find_code: the one-time code of the setup into code; empty when there is an
# administrator already or vos-core does not start.
# The code is in the journal of the current run of vos-core only.
find_code() {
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
}

# setup_done: vos-core says that there is an administrator. The journal alone
# cannot tell: without a restart since the setup (same version once more) it
# still shows the used code. Asks this server only, with the public status of
# the sign-in page; -k: the certificate may be missing or be for the domain
# only. Fails when there is no answer, then the code is shown.
setup_done() {
	command -v curl >/dev/null 2>&1 || return 1
	host=$(core_get public_url)
	host=${host#*://}
	case $(core_get tls) in
	off | "") scheme=http addr=$(core_get addr) ;;
	*) scheme=https addr=$(core_get tls_https_addr) ;;
	esac
	curl -q -fsk --noproxy '*' --max-time 5 --connect-to "::127.0.0.1:${addr##*:}" \
		"$scheme://${host%%/*}/api/v1/auth/status" 2>/dev/null | grep -q '"setup_required":false'
}

# An update of a server that is set up: no DNS records, tunnel or next steps,
# they are done. With a new web address or an open setup it goes on as after
# the first installation.
code=""
updated=false
if [ -n "$old_version" ] && ! $changed; then
	updated=true
	find_code
	if [ -n "$code" ] && setup_done; then code=""; fi
fi
if $updated && [ -z "$code" ]; then
	echo
	if ! systemctl -q is-active vos-core.service 2>/dev/null; then
		say "VereinOS $deb_version is installed, but vos-core is not running. The reason shows: sudo journalctl -u vos-core" \
			"VereinOS $deb_version ist installiert, aber vos-core läuft nicht. Den Grund zeigt: sudo journalctl -u vos-core"
		exit 0
	fi
	if [ "$old_version" = "$deb_version" ]; then
		say "VereinOS $deb_version is installed already." "VereinOS $deb_version ist schon installiert."
	else
		say "Updated to $deb_version." "Aktualisiert auf $deb_version."
	fi
	# Only shown: an update sets no address by itself.
	address=$(core_get public_url)
	case $address in
	https://*) say "Open VereinOS in the browser as usual: $(shown "$address")" "Öffne VereinOS wie gewohnt im Browser: $(shown "$address")" ;;
	*) say "Open VereinOS in the browser as usual." "Öffne VereinOS wie gewohnt im Browser." ;;
	esac
	exit 0
fi

dns=0
if [ -n "$domain" ]; then
	echo
	say "DNS records at your domain provider (both names to this server):" "DNS-Einträge beim Anbieter deiner Domain (beide Namen auf diesen Server):"
	found=false
	for a in $(public_addrs 4); do
		printf '  %-28s A     %s\n' "$domain" "$a" "*.$domain" "$a"
		found=true
	done
	for a in $(public_addrs 6); do
		printf '  %-28s AAAA  %s\n' "$domain" "$a" "*.$domain" "$a"
		found=true
	done
	$found || say "  (no public address found on the interfaces; use the address your provider shows)" \
		"  (keine öffentliche Adresse auf den Netzwerkschnittstellen; nimm die Adresse, die dein Anbieter zeigt)"
	say "  Type A = address with dots (IPv4), type AAAA = with colons (IPv6): enter every line." \
		"  Typ A = Adresse mit Punkten (IPv4), Typ AAAA = mit Doppelpunkten (IPv6): trag jede Zeile ein."
	say "  Ports 80 and 443 (TCP) must be open, also in the firewall of the provider." \
		"  Port 80 und 443 (TCP) müssen offen sein, auch in der Firewall des Anbieters."
	echo
	say "Checking whether the records are known on the internet yet:" "Prüfe, ob die Einträge schon im Internet bekannt sind:"
	while :; do
		dns=0
		check_dns || dns=$?
		if [ "$dns" -ne 1 ] || ! $tty_ok; then break; fi
		ask "Enter the records at your domain provider now (see above). Enter = check again, w = go on (this can take a few minutes)" \
			"Trag die Einträge jetzt beim Anbieter deiner Domain ein (siehe oben). Enter = noch einmal prüfen, w = weiter (das kann einige Minuten dauern)" || break
		case $answer in w | W | weiter | Weiter) break ;; esac
	done
	[ "$dns" -ne 2 ] || say "  (cannot check: getent is missing)" "  (Prüfung nicht möglich: getent fehlt)"
	url="https://$domain/einrichten"
else
	url="http://localhost:8300/einrichten"
	server=$(public_addrs 4 | head -n 1)
	[ -n "$server" ] || server=$(public_addrs 6 | head -n 1)
	[ -n "$server" ] || server=$(msg "YOUR-SERVER-ADDRESS" "DEINE-SERVER-ADRESSE")
	echo
	say "No web address (domain) yet. Recommended: set one up, then VereinOS works in every" \
		"Noch keine Internetadresse (Domain). Empfohlen: Richte eine ein, dann geht VereinOS in jedem"
	say "browser. Start the same command again, or later in the administration" \
		"Browser. Starte denselben Befehl noch einmal, oder später in der Verwaltung"
	say "(Administration → Club → Domain and certificates)." \
		"(Verwaltung → Verein → Domain und Zertifikate)."
	echo
	say "To test without a domain: VereinOS can be reached on this server only. Your own" \
		"Zum Testen ohne Domain: VereinOS ist nur auf diesem Server erreichbar. Dein eigener"
	say "computer gets there through a secure connection (SSH tunnel). On your own computer" \
		"Rechner kommt über eine sichere Verbindung (SSH-Tunnel) heran. Auf deinem eigenen Rechner"
	say "(not here), type in a terminal (Windows: PowerShell):" \
		"(nicht hier) in einem Terminal eingeben (Windows: PowerShell):"
	echo "  ssh -L 8300:localhost:8300 root@$server"
	[ "$server" != "$(msg "YOUR-SERVER-ADDRESS" "DEINE-SERVER-ADRESSE")" ] ||
		say "  (the address your provider shows for the server)" "  (die Adresse, die dein Anbieter für den Server zeigt)"
	say "and, while it stays open, open in the browser there: $url" \
		"und, solange er offen bleibt, dort im Browser öffnen: $url"
	say "Is the login as root refused? A fresh Debian lets root in over SSH with a key only." \
		"Wird die Anmeldung als root abgelehnt? Ein frisches Debian lässt root über SSH nur mit Schlüssel herein."
	say "Then create a user here for the test (adduser verein) with a long password (16 characters" \
		"Dann leg hier für den Test einen Benutzer an (adduser verein) mit einem langen Passwort"
	say "or more: the server is on the internet) and type verein@ instead of root@." \
		"(mindestens 16 Zeichen: der Server ist im Internet) und tippe verein@ statt root@."
	say "Remove it after the test: userdel -r verein" \
		"Nach dem Test wieder entfernen: userdel -r verein"
	say "Note: a passkey (sign-in without a password, by fingerprint, face or security key)" \
		"Hinweis: Ein Passkey (Anmeldung ohne Passwort, mit Fingerabdruck, Gesicht oder Sicherheitsschlüssel)"
	say "only works for the address it was created under: one made under localhost does not" \
		"gilt nur für die Adresse, unter der er angelegt wurde: Einer für localhost geht später"
	say "work under your domain later. For good use, set up the domain first." \
		"unter deiner Domain nicht. Für den Dauerbetrieb richte zuerst die Domain ein."
fi

$updated || find_code

echo
say "Next steps:" "Nächste Schritte:"
n=0
next() { n=$((n + 1)); printf '%s. %s\n' "$n" "$*"; }
if [ -n "$domain" ]; then
	[ "$dns" -eq 0 ] || next "$(msg "Enter the DNS records above at your domain provider (they may take a while to work)." \
		"Trag die DNS-Einträge von oben beim Anbieter deiner Domain ein (bis sie wirken, kann es etwas dauern).")"
	if [ -n "$snippets" ]; then
		next "$(msg "Set up ${prog:-your web server}: first get the certificates for $domain and *.$domain (e.g. with certbot; the" \
			"Richte ${prog:-deinen Webserver} ein: Besorge zuerst die Zertifikate für $domain und *.$domain (z. B. mit certbot; das")"
		say "   wildcard needs a DNS record: $GUIDE/ingress.md#zertifikate). Then copy the prepared file and reload:" \
			"   Wildcard braucht einen DNS-Eintrag: $GUIDE/ingress.md#zertifikate). Dann die vorbereitete Datei kopieren und neu laden:"
		for file in $snippets; do
			case $file in
			*/nginx.conf)
				echo "     cp $file /etc/nginx/sites-available/vereinos"
				echo "     ln -s /etc/nginx/sites-available/vereinos /etc/nginx/sites-enabled/"
				echo "     nginx -t && systemctl reload nginx"
				;;
			*)
				echo "     a2enmod proxy proxy_http ssl rewrite headers"
				echo "     cp $file /etc/apache2/sites-available/vereinos.conf"
				echo "     a2ensite vereinos"
				echo "     apache2ctl configtest && systemctl reload apache2"
				;;
			esac
			say "   Show the file: cat $file" "   Datei ansehen: cat $file"
		done
	fi
	next "$(msg "Open in the browser: $url" "Öffne im Browser: $url")"
else
	next "$(msg "Open in the browser through the tunnel above: $url" "Öffne im Browser über den Tunnel von oben: $url")"
fi
if [ -n "$code" ]; then
	next "$(msg "Enter this one-time code (valid 60 minutes, once): $code" "Gib diesen Einmal-Code ein (60 Minuten gültig, einmal): $code")"
else
	next "$(msg "No one-time code: an administrator exists already, or vos-core has not started." \
		"Kein Einmal-Code: Es gibt schon eine Administration, oder vos-core ist nicht gestartet.")"
	say "   See: sudo journalctl -u vos-core   (a restart gives a new code while there is no administrator)" \
		"   Siehe: sudo journalctl -u vos-core   (ein Neustart gibt einen neuen Code, solange es keine Administration gibt)"
fi
# shellcheck disable=SC1111 # German quotation marks in the text
next "$(msg "Later, in peace: set up backups in the browser (Administration → Backup, \"Set up backup\")." \
	"Später, in Ruhe: Richte im Browser die Backups ein (Verwaltung → Backup, „Backup einrichten“).")"
say "   Until then the server backs up nothing." "   Bis dahin sichert der Server nichts."
