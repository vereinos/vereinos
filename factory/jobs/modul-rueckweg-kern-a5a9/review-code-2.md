# Code-Review Runde 2
Prüfungen: ./scripts/check – grün (gofmt, vet, alle Go-Tests, Modul-Manifeste, shellcheck; web übersprungen, kein node_modules im Worktree)
Zusätzlich selbst geprüft: `go test -count=1 ./core/...` grün (kein Cache-Treffer versteckt etwas), `TestComposeRelay`/`TestComposeCoreURL` einzeln grün, `gofmt -l core` leer, `go vet ./core/...` leer. Den Docker-Integrationstest (`TestIntegrationRelay`, nicht `-short`) habe ich nicht selbst erneut gegen den Docker-Daemon laufen lassen (Pfadgleichheit TMPDIR/Daemon wäre in dieser Sandbox nur mit Zusatzaufwand herstellbar); laut Build-Protokoll lief er nach beiden Commits dieser Runde grün, inklusive der neuen resolv.conf-/`docker inspect`-Prüfungen.

## Befunde

Keine Befunde der Schwere hoch oder mittel.

1. [niedrig] `factory/jobs/modul-rueckweg-kern-a5a9/build.md:73` – Die niedrigen Befunde aus Runde 1 (Relay-Log-Drosselung, Sperre in `check()`, Architektur-Text für Menschen) bleiben wie vereinbart offen/Folgearbeit; das ist für diese Runde korrekt so, nur zur Erinnerung vor Abschluss des Jobs an einen Menschen zu geben.

## Würdigung

- **Umfang eingehalten:** Der Diff (`2fb5c3a..HEAD`, Commits `f4a3fdd`/`fd1db97`) beschränkt sich wie beauftragt auf die DNS-Einstellungen für Modul und `vos_relay` in der erzeugten Compose-Datei sowie Tests und Doku. Kein Code jenseits von `compose.go`/`ingress.go` angerührt, keine neue Abhängigkeit.
- **Korrektheit (security-1, Befund 1):** `dns_search: ["."]` unterdrückt Suchdomänen, `dns_opt: ["ndots:1"]` verhindert zusätzlich, dass Dockers Resolver einen einzelnen Namen ohne Punkt an den Host weiterreicht; beide Einstellungen stehen jetzt sowohl am Moduldienst (schützt den Hinweg zu `core`) als auch an `vos_relay` (schützt die Gegenrichtung zu `<id>:<port>`, der eigentliche Nachtrags-Fund `fd1db97`). `depends_on: {vos_relay: {condition: service_started}}` am Modul sorgt dafür, dass der Alias beim Start schon da ist; ein vorhandenes `depends_on.db` (Postgres) bleibt dabei unangetastet, weil die Map nur ergänzt, nicht ersetzt wird (`addRelay`, `ingress.go:195-199`). Für den Relay-Dienst gibt es bewusst kein `depends_on` (er startet zuerst).
- **Einfachheit:** Keine neue Abstraktion; zwei zusätzliche `omitempty`-Felder am Ende der `composeService`-Struktur, platziert so, dass gofmt die bestehende Spaltenausrichtung der übrigen Felder nicht umbricht (geprüft: `gofmt -l core` leer). Die verworfenen Alternativen (`extra_hosts` mit festen Subnetzen, `VOS_CORE_URL` mit Punkt) sind im Build-Protokoll nachvollziehbar begründet.
- **Byte-Gleichheit ohne ingress:** `TestComposeCoreURL` prüft jetzt explizit, dass ein Modul ohne `ingress` weder `dns_search`, `dns_opt` noch `depends_on` im JSON hat; die Golden-Dateien (`compose-sqlite.golden.json`, `compose-none.golden.json`) sind im Diff unverändert, die zugehörigen Tests liefen grün.
- **Tests decken die Kombinationen ab:** `TestComposeRelay` (Grundfall, inkl. exaktem `depends_on`-Wert für das Modul), `TestComposeCoreURL` (egress:true und postgres gemeinsam mit ingress – Modul wartet weiterhin auf `db: service_healthy` zusätzlich zu `vos_relay: service_started`, `db` selbst bekommt keine DNS-Felder, Relay bekommt kein `depends_on`). Der Integrationstest prüft zusätzlich über `docker inspect` (`DnsSearch`, `DnsOptions`) und `/etc/resolv.conf` im laufenden Modul (keine `search`/`domain`-Zeile, `ndots:1` gesetzt) für Modul und Relay getrennt – deckt damit genau den in der Spec geforderten Rückweg- und Vorweg-Fall ab.
- **Doku konsistent mit Code:** `docs/supervisor.md` (neuer Absatz „Namen nur im eigenen Netz“, Härtungstabelle, korrigierte Gruppenangabe aus security-1 „Nebenbei“), `sdk/kern-erreichen.md` (Hinweis an Modulautoren, keinen eigenen Resolver/DoH für `core` zu verwenden) sind inhaltlich deckungsgleich mit der Entscheidung im Build-Protokoll; Sprache wie vorgegeben (Code/Kommentare Englisch, Doku Deutsch).
- **Review-Punkte aus Runde 1 abgearbeitet:** security-1 Befund 1 und die „Nebenbei“-Doku-Korrektur sind behoben; code-1 Befunde 1–3 (niedrig) bleiben laut Auftrag des Koordinators außerhalb dieser Runde offen – nachvollziehbar vermerkt.

Urteil: OK
