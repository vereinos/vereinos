# Supervisor: Schnittstelle für den Kern

Teil der Beschreibung von [`vos-supervisor`](supervisor.md).

Der Kern spricht nie mit Docker und importiert das Supervisor-Paket nicht. Was er über die Module wissen will, fragt er `vos-supervisor serve` (Vorbild: der Supervisor von Home Assistant mit `/addons/<slug>/stats`). Installieren und Entfernen beauftragt er, in einem festen, kleinen Rahmen: nur Module aus dem Katalog, ein Auftrag zur Zeit, keine Images, Manifeste, Pfade oder Optionen aus der Anfrage.

```sh
sudo install -d -m 0750 -o <supervisor-benutzer> -g <gruppe des kerns> /run/vereinos-supervisor
vos-supervisor serve --socket /run/vereinos-supervisor/supervisor.sock --socket-group <gruppe des kerns>
sudo vos-core config set supervisor_socket /run/vereinos-supervisor/supervisor.sock   # dann Kern neu starten
```

Das Debian-Paket erledigt diese drei Schritte selbst: den Ordner legt tmpfiles an (2750, Gruppe `vereinos`), `serve` läuft als `vos-supervisor.service`, und `supervisor_socket` steht in der ersten `core.json` (siehe [Installation](installation.md#was-das-paket-einrichtet)).

**Socket statt Port.** `serve` spricht HTTP/1.1 nur über einen Unix-Socket, nie über TCP. Vor dem Start prüft es:

- Der Elternordner des Sockets muss ein echtes Verzeichnis sein (kein Symlink), dem eigenen Benutzer gehören und darf für Gruppe und andere nicht schreibbar sein (wie beim [Zustandsordner](supervisor.md#zustandsordner), aber ohne `0700`, denn die Gruppe des Kerns muss hinein). Fehlt er, legt `serve` ihn nicht an. Sonst Exit-Code 2 mit dem passenden `chmod` oder `install -d`.
- Liegt am Pfad schon eine Datei, wird sie nur ersetzt, wenn sie ein Socket ist, auf dem niemand mehr lauscht (etwa nach einem Absturz). Jede andere Datei bleibt unangetastet, ebenso ein Socket, an dem noch ein Prozess lauscht: Exit-Code 2.
- Der Socket entsteht mit Umask `0177` und bekommt dann Rechte `0660`; mit `--socket-group` per `chown` die Gruppe. Ein Name wird über `os/user` aufgelöst; ohne cgo gebaut, findet das nur Gruppen aus `/etc/group`, nicht aus LDAP oder Active Directory. Dann hilft die numerische Gruppen-ID (`getent group <name>`). Unbekannte Gruppe oder ein `chown`, das scheitert (der Benutzer ist nicht Mitglied der Gruppe), enden mit Exit-Code 2.
- Zustandsordner und `modules/` werden wie bei `stop` geprüft, aber nicht angelegt. Fehlen sie, meldet `serve` einfach keine Module.

SIGTERM (oder Strg+C) beendet `serve` sauber (höchstens 5 Sekunden für laufende Anfragen) und löscht den Socket. Server-Grenzen: `ReadHeaderTimeout` und `ReadTimeout` 5 Sekunden, `WriteTimeout` 15 Sekunden, Kopfzeilen höchstens 8 KiB. Unter Windows (AF_UNIX ab Windows 10) prüft `serve` nur Verzeichnis und Symlink; `--socket-group` geht dort nicht.

Erreichbar ist der Supervisor so nur für Prozesse mit Zugriff auf die Socket-Datei: den Supervisor-Benutzer und die Gruppe des Kerns. Module erreichen ihn nicht: Der Socket liegt außerhalb jedes Compose-Mounts, und Container haben kein Host-Netz. Zusätzlich prüft `serve` jeden verbundenen Prozess (siehe [Wer den Socket nutzen darf](#wer-den-socket-nutzen-darf)).

**Was ein übernommener Kern tun kann** (Restrisiko): Zustand und Verbrauch lesen, Namen, Größen und Zeiten der Modul-Backups lesen (nie ihren Inhalt), Module aus dem Katalog installieren (root-eigene Dateien aus dem Paket und signierte Kataloge, auch Module eingetragener [Dritter](#kataloge-dritter) mit den Rechten aus deren signiertem Manifest), Module entfernen und dabei ihre Daten löschen, höchstens zwei [Terminals](supervisor.md#terminal) starten (ohne Netz und ohne Daten des Hosts). Images, Manifeste, Pfade, Compose-Optionen, `--allow-rootful` oder `--no-pull` kann er nicht vorgeben, ebenso wenig einen anderen Herausgeber als den des Eintrags erzwingen. Einen [Herausgeber hinzufügen](#herausgeber-im-browser-eintragen) und dessen Module installieren lassen kann er dagegen: Das ist bewusst aufgegeben, damit die Administration Anbieter im Browser eintragen kann (Ausgleich siehe [Restrisiken](#restrisiken-dritter)). Gegen das Löschen der Daten hilft erst das Backup (#17).

**Endpunkte.** `GET /v1/modules` (Zustand, unten), `GET /v1/backups` (Modul-Backups, siehe [Backups](#backups-lesen)), `GET /v1/catalog` und `GET /v1/catalog/{id}` (siehe [Katalog](#katalog)), `GET` und `POST /v1/jobs` (siehe [Aufträge](#aufträge-installieren-und-entfernen)), `GET` und `POST /v1/terminals` und `DELETE /v1/terminals/{id}` (siehe [Terminal](supervisor.md#terminal)), `GET` und `POST /v1/publishers`, `DELETE /v1/publishers/{p}` und `POST /v1/catalogs/{p}` (siehe [Herausgeber im Browser eintragen](#herausgeber-im-browser-eintragen)). Pfade müssen genau stimmen (kein Bereinigen, `/v1/../v1/modules` oder `%2e%2e` ergeben `404`, keine Weiterleitung); andere Pfade `404`, andere Methoden `405` mit `Allow` (`GET` bzw. `GET, POST`). Fehler sind JSON (`{"error":"not_found"}`). Jede Antwort hat `Cache-Control: no-store`. `GET /v1/modules`:

```json
{"modules": [{
  "id": "imkerei", "name": {"de": "Imkerei", "en": "Beekeeping"}, "version": "2026.10.0",
  "digest": "sha256:…", "installed_at": "2026-10-23T10:00:00Z", "database": "postgres",
  "state": "running", "health": "", "db_state": "running", "db_health": "healthy",
  "resources": {"memory_limit_mb": 640, "cpu_limit": 1.5, "memory_used_bytes": 125829120, "cpu_percent": 3.25},
  "update": ""
}]}
```

| Feld | Herkunft |
| --- | --- |
| `id`, `version`, `digest`, `installed_at`, `database` | `state.json` (`database` ist `""` ohne `postgres`) |
| `name` | gespeicherte `module.json`; `null`, wenn sie nicht mehr gültig ist |
| `state`, `health` | `docker compose ps` wie bei `list`: Containerzustand (`running`, `exited`, `restarting`, …, `not created`, `unknown`, wenn Docker nicht antwortet) und Health (`healthy`, `unhealthy`, `starting` oder `""`) |
| `db_state`, `db_health` | dasselbe für den Dienst `db`, sonst `""` |
| `memory_limit_mb`, `cpu_limit` | gespeicherte `compose.json`: `mem_limit` (in MiB) und `cpus` von Modul und `db` addiert (ohne `vos_relay`) |
| `memory_used_bytes`, `cpu_percent` | `docker stats`, Modul und `db` addiert (ohne `vos_relay`); `cpu_percent` bezogen auf einen Kern wie bei Docker. Ein angehaltener Container zählt `0`. `null`, wenn ein Wert fehlt oder Docker nicht antwortet |
| `update` | `update.json` (siehe [Update](supervisor.md#update)): `""` ohne Markierung, `restore_pending` nach einem Rückweg, der auf die Wiederherstellung des Backups wartet, sonst `updating` (unterbrochenes Update). Eine unlesbare oder beschädigte Markierung zählt als `updating`, wie bei `list`. Nur die Phase, keine Versionen, Digests oder Backup-Pfade |
| `rollback` | der Weg zurück (siehe [Rückbau](supervisor.md#rückbau)), sonst `null`: `{"kind": "interrupted" \| "completed", "version": <alte Version>, "with_data": <bool>, "since": <Beginn des Updates>, "until": <Ende des Rückbaus>}`. `interrupted` bei `update.json` ohne `phase` (`with_data`, wenn das Modul eine Datenbank hat; `until` ist `""`), `completed` bei gültigem `rollback.json` (siehe dort; `with_data`, wenn es einen Schnappschuss gibt). Bei `restore_pending` oder unlesbarer Markierung `null`. Zeiten RFC 3339 in UTC; keine Digests, Pfade oder Prüfsummen |

Logs, Umgebungsvariablen, Pfade der Zugangsdaten und Inhalte der Compose-Datei gibt `serve` nie heraus.

**Docker.** `list` und `serve` nutzen dieselbe Sammelfunktion; `list` fragt `docker stats` nicht. `serve` ruft für alle laufenden Container zusammen einmal `docker stats --no-stream --format '{{json .}}' -- <container…>` auf (ohne Shell, Zeitlimit 10 Sekunden). Werte wie `1.5MiB / 256MiB` (KiB, MiB, GiB, TiB, auch kB, MB, GB), `0.00%` und `--` werden gelesen; was nicht passt, wird `null`, kaputte Zeilen fallen weg, nie ein Absturz. Das Ergebnis hält `serve` 10 Sekunden vor. Ein Mutex sorgt dafür, dass Docker nie parallel gefragt wird: Gleichzeitige Anfragen warten auf denselben Lauf. Eine Sammlung dauert höchstens 12 Sekunden, und ein Client, der vorher auflegt, bricht sie nicht ab. Die Sperrdatei nimmt `serve` nicht (nur Lesen, wie `list`). Ins Log kommen nur Modul-ID und Fehler.

**Kern.** Mit `supervisor_socket` (siehe [Konfiguration](konfiguration.md#supervisor-verbinden)) fragt der Kern bei jedem Aufruf von `GET /api/v1/modules` (Recht `core.system.read`, ohne Sitzung `401`, ohne Recht `403`) den Supervisor: eigener Transport nur zum Socket, kein Proxy, keine Weiterleitungen, insgesamt höchstens 3 Sekunden, Antwort höchstens 256 KiB. Die Antwort gilt als nicht vertrauenswürdig: Jede ID muss eine gültige Modul-ID sein, die Version eine Kalenderversion, der Digest leer oder `sha256:` mit 64 Hex-Ziffern (er erscheint nur im [Stand](stand.md), nicht in `/api/v1/modules`), Namen kurz und ohne Steuerzeichen, Zustände aus der festen Liste oben, Zahlen nicht negativ und begrenzt. Ein unpassender Eintrag fällt weg und wird mit Modul-ID (falls gültig) und Art des Problems geloggt, nie mit Inhalt. Ein langsamer, fehlender oder kaputter Supervisor führt nie zu `5xx`, sondern zu `"supervisor": "unavailable"`.

```json
{"supervisor": "ok", "modules": [{
  "id": "imkerei", "name": {"de": "Imkerei", "en": "Beekeeping"}, "version": "2026.10.0", "managed": true,
  "installed_at": "2026-10-23T10:00:00Z", "state": "running", "sign_in": true,
  "url": "https://imkerei-k7m2qx9a.verein.example/", "disturbed": false, "update": "",
  "rollback": {"kind": "completed", "version": "2026.9.0", "with_data": true, "since": "2026-10-23T09:58:00Z", "until": "2026-10-30T10:00:00Z"},
  "resources": {"memory_limit_mb": 640, "cpu_limit": 1.5, "memory_used_bytes": 125829120, "cpu_percent": 3.25}
}]}
```

`supervisor` ist `ok`, `off` (kein `supervisor_socket`) oder `unavailable`. Der Kern ergänzt je Modul `sign_in` (es gibt einen OIDC-Client), `url` (nur, wenn der Ingress das Modul gerade bedient) und `disturbed` (Circuit-Breaker des Ingress offen oder halb offen). `update` reicht er vom Supervisor durch (`""`, `updating`, `restore_pending`); einen anderen Wert zeigt er als `updating`, für nicht verwaltete Module ist es `""`. `rollback` reicht er ebenso durch; ein ungültiger Wert (Art, Version, Zeiten, `until` nicht nach `since`) oder einer mit der installierten Version wird `null` und steht im Log, das Modul bleibt in der Liste. Die Oberfläche sperrt damit Starten und Sichern. Module, die nur im Kern als OIDC-Client eingetragen sind, erscheinen mit `managed: false`, Zustand `unknown` und `resources: null`. Den Zustand fasst der Kern so zusammen:

| `state` | Container |
| --- | --- |
| `running` | Modul `running` (Health leer oder `healthy`), bei `postgres` auch `db` `running` und `healthy` |
| `starting` | Modul `created` oder Health `starting`, oder `db` noch `starting` |
| `stopped` | Modul `exited`, `paused`, `removing` oder `not created` |
| `failing` | Modul `restarting`, `dead` oder `unhealthy`; oder das Modul läuft, aber `db` nicht oder `unhealthy` |
| `unknown` | Docker antwortet nicht, unbekannter Zustand, oder nicht vom Supervisor verwaltet |

Für diese Übersicht speichert der Kern nichts und schreibt keinen Eintrag ins Prüfprotokoll (nur Lesen). Personenbezogene Daten kommen nicht vor: Modul-IDs, Versionen, Zahlen. Wer `core.modules.manage` hat, sieht die Übersicht auch ohne `core.system.read`.

## Backups lesen

`GET /v1/backups` listet die Backups der Module, die im Backup-Ordner liegen. Es ist derselbe Ordner, den `backup create` ohne `--out-dir` nimmt: `VOS_BACKUP_DIR` aus der Umgebung von `serve`, sonst `/var/backups/vereinos/modules` (siehe [Backup](backup.md)). Es gelten dieselben Regeln wie bei `/v1/modules`: Peer-Prüfung, Host `supervisor`, genauer Pfad, nur `GET` (sonst `405`).

```json
{"backups": [{"module": "imkerei", "file": "vereinos-module-imkerei-20261110T031500Z.tar.age",
  "size": 1048576, "created_at": "2026-11-10T03:15:00Z", "checksum": true}],
 "last_runs": [{"module": "imkerei", "at": "2026-11-10T03:15:00Z", "result": "ok", "code": ""}]}
```

- `serve` liest nur die Einträge des Ordners, ohne Unterordner und ohne Symlinks zu folgen (`Lstat`, nur reguläre Dateien). Es öffnet keine Datei: Die Größe kommt aus `Lstat`, die Zeit aus dem Namen.
- Es zählen nur Namen, die `backup.ParseFileName` als `vereinos-module-<gültige ID>-<Zeit>.tar.age` erkennt. `.part`- und `.sha256`-Dateien, Backups des Kerns und fremde Namen fallen weg.
- Sortiert vom neuesten zum ältesten, höchstens 200 Einträge. Pfade, Inhalte und Prüfsummen gibt `serve` nie heraus.
- `checksum` sagt, ob die `.sha256` daneben liegt, das Backup also vollständig ist (auch das nur mit `Lstat`).
- `last_runs` sind die Laufmarker aus `<ordner>/.status/module-<id>.json`, die `backup create` nach jedem Versuch schreibt (siehe [Backup, Laufmarker](backup.md#status-in-der-verwaltung)): je Modul höchstens einer, sortiert nach Modul, `result` `ok` (dann `code` leer) oder `failed` mit dem Code des Auftrags. Ungültige Marker lässt `serve` weg.
- Fehlt der Ordner, sind beide Listen leer. Ist er nicht lesbar, kein Verzeichnis oder ein Symlink, antwortet `serve` mit `503 backups_unavailable` und schreibt eine Log-Zeile ohne Pfad.

Der Kern fragt den Endpunkt für `GET /api/v1/modules/backups` (siehe [Verwaltung im Kern](#verwaltung-im-kern)) und für den Stand der Backups unter `GET /api/v1/system/backup` (siehe [Backup, Status](backup.md#status-in-der-verwaltung)).

## Katalog

Der Katalog liegt unter `/usr/share/vereinos/catalog/<id>/module.json` (Ordner `0755`, Dateien `0644`, Eigentümer root); das Debian-Paket bringt ihn mit, Quelle ist `modules/<id>/module.json` im Repository. Nur der Supervisor liest ihn, bei jeder Anfrage neu: Nach einem Paket-Update gilt sofort der neue Stand. Ein Eintrag zählt nur, wenn

- Katalogordner, Unterordner und `module.json` echte Verzeichnisse bzw. eine reguläre Datei sind, keine Symlinks (die Datei wird ohne Symlink geöffnet und mit dem geprüften Eintrag verglichen),
- sie root oder dem Supervisor-Benutzer gehören und weder Gruppe noch andere schreiben dürfen (unter Windows entfällt das),
- die Datei höchstens 64 KiB groß ist; der Katalog zählt höchstens 200 Einträge (nach Namen sortiert, der Rest fällt weg),
- die Datei genau einen JSON-Wert enthält (nach ihm nur Leerraum; sie wird wörtlich als `manifest` ausgeliefert), das Manifest gültig ist wie bei `vos module validate`, der Ordnername gleich `id` ist und die Datenbank-Prüfung von `install` besteht.

Ungültige Einträge fallen weg und kommen mit Ordnername (falls eine gültige Modul-ID) und Art des Problems ins Log, nie mit Inhalt. Fehlt der Katalog, ist er leer.

**Pin:** Neben `module.json` liegt `image.json` mit `{"version": "YYYY.M.N", "digest": "sha256:<64 hex>"}`, dem Digest des Multi-Arch-Index des Images. Der Supervisor zieht dann nur `<image>@<digest>`, nie den Tag: Wer den Tag in der Registry verschiebt, bestimmt nicht, welcher Code beim Verein startet. Die Datei erzeugt `scripts/release` beim Bau und Veröffentlichen der Modul-Images (siehe [Modul-Images](installation.md#modul-images)); im Repository steht sie als `packaging/module-images.json` (nach dem Release per Pull Request übernommen, zwischen Releases von Hand eingetragen, siehe [CONTRIBUTING.md](../CONTRIBUTING.md#modul-image-festlegen)); `build-deb` schreibt sie über `packaging/write-catalog` je eingetragenem Modul ins Paket, dessen `SHA256SUMS` signiert ist. Der Pin kommt nur aus dieser root-eigenen Datei oder aus einem Katalog, den der Release-Schlüssel (siehe [Signierter Katalog](#signierter-katalog)) oder ein von der Administration eingetragener Herausgeber (siehe [Kataloge Dritter](#kataloge-dritter)) signiert hat, nie vom Kern und nie über den Socket: Ein übernommener Kern kann weder Version noch Digest wählen. `image.json` wird geprüft wie `module.json` (kein Symlink, Eigentümer, Rechte, höchstens 4 KiB), dazu genau diese beiden Felder, der Digest im Format `sha256:` und 64 kleine Hex-Zeichen und dieselbe Version wie `module.json`. Sonst fällt der ganze Eintrag weg (Log mit `problem`, etwa `image.json is for another version`). Fehlt `image.json`, bleibt der Eintrag sichtbar, lässt sich aber nur mit `--no-pull` installieren (Entwicklung mit `--catalog modules` und lokal gebauten Images); sonst endet der Auftrag mit `not_pinned`. Signaturen an den Images selbst (cosign) gibt es noch nicht.

`GET /v1/catalog` liefert je Eintrag, das Image nur mit Namen (nie Tag, Digest oder Pfade):

```json
{"modules": [{"id": "imkerei", "name": {"de": "Imkerei", "en": "Beekeeping"}, "version": "2026.10.0",
  "database": "postgres", "egress": false, "ingress": true,
  "image": "codeberg.org/oerm/vereinos-imkerei", "ingress_path": "/",
  "resources": {"memory_mb": 384, "cpu": 1},
  "permissions": ["core.members.read", "core.roles.read"], "installed": true, "publisher": "vereinos",
  "manifest_sha256": "<64 hex>", "installed_version": "2026.9.0", "update_available": true, "consent": ["permissions"],
  "unsupported": [],
  "previous": {"version": "2026.9.0", "image": "codeberg.org/oerm/vereinos-imkerei", "egress": false,
    "ingress_path": "/", "permissions": ["core.members.read"], "guest_rights": [],
    "ledger": [{"kind": "honey.sale", "name": {"de": "Honigverkauf", "en": "Honey sale"}, "personal": false}]},
  "guest_rights": ["imkerei.helfen"],
  "guest_right_names": {"imkerei.helfen": {"de": "Bei freigegebenen Völkern helfen", "en": "Help with shared hives"}},
  "role_hints": [{"role": "imkerei-lesen", "name": {"de": "Imkerei ansehen", "en": "View beekeeping"},
    "rights": ["imkerei.staende.lesen"],
    "right_names": {"imkerei.staende.lesen": {"de": "Stände und Völker ansehen", "en": "View apiaries and hives"}}}],
  "ledger": [{"kind": "honey.sale", "name": {"de": "Honigverkauf", "en": "Honey sale"}, "personal": false},
    {"kind": "sponsorship.hive", "name": {"de": "Volkspatenschaft", "en": "Hive sponsorship"}, "personal": true}]}]}
```

- `installed` heißt: Im Zustandsordner gibt es `modules/<id>/state.json`. `installed_version` ist dann die Version aus `state.json`, sonst `""`.
- `publisher` ist `vereinos` (Paket und signierter Katalog von VereinOS) oder der Herausgeber eines [Katalogs Dritter](#kataloge-dritter). Welcher Eintrag je ID gilt, regelt [Vorrang](#kataloge-dritter): Ein nicht installiertes Modul eines Dritten steht hier und ist über den Socket installierbar, ein installiertes nur mit dem Eintrag seines eigenen Herausgebers. `install` und `update` nennen `publisher` wie `version` und `manifest_sha256` (siehe [Aufträge](#aufträge-installieren-und-entfernen)).
- `manifest_sha256` ist der SHA-256 (64 kleine Hex-Zeichen) genau der Bytes, die `GET /v1/catalog/{id}` als `manifest` liefert. `install` und `update` nennen ihn, damit der Auftrag nur mit dem Manifest läuft, das die Administration gesehen hat (siehe [Aufträge](#aufträge-installieren-und-entfernen)). Er bindet nur, er ist kein Vertrauensanker: Die Echtheit sichern weiter Paket bzw. Signatur.
- `update_available` heißt: installiert, die Katalogversion ist nach `YYYY.M.N` neuer, und der Eintrag hat `image.json` (oder `serve` läuft mit `--no-pull`). Ist die gespeicherte `module.json` unlesbar, ist es `false`, und das Log nennt die Modul-ID.
- `consent` listet, was der Katalogeintrag gegenüber der installierten `module.json` ändert und eine Zustimmung braucht: `image`, `ingress`, `permissions`, `provides`, `database`, `egress` (wie Schritt 3 von [Update](supervisor.md#update)). Ohne Installation `[]`. Ein Update mit Einträgen hier braucht die Zustimmung über die Oberfläche (Knopf „Auf … aktualisieren“ in der Modulübersicht), sonst endet es mit `consent_required`.
- `image` ist der Image-Name aus `module.json` (ohne Tag und Digest), `ingress_path` der Pfad der Oberfläche (`ingress.path`), ohne Oberfläche `""`.
- `unsupported` listet, was kein Update ändern kann, auch nicht mit Zustimmung: `database` und `ingress` (Oberfläche kommt oder geht), wie Schritt 3 von [Update](supervisor.md#update). Ohne Installation `[]`. Die Oberfläche erklärt solche Updates, statt sie zu starten.
- `previous` beschreibt die installierte Version aus der gespeicherten `module.json` (`version`, `image`, `egress`, `ingress_path`, `permissions`, `guest_rights`, `ledger`), damit die Oberfläche „alt → neu“ zeigen kann; ohne Installation `null`. Ist die gespeicherte `module.json` unlesbar, steht nur `version` (aus `state.json`) darin, der Rest leer, und `update_available` ist `false`. `provides` hat keinen Vergleich im Detail, nur den Eintrag in `consent`. Der Kern prüft die Felder (`previous` genau bei `installed`, `unsupported` nur `database`/`ingress`, Image- und Pfadformat) und lässt ungültige Einträge weg.

- `role_hints` sind die [vorgeschlagenen Rollen](../sdk/pflicht-endpunkte.md#vorgeschlagene-rollen-optional) der Katalogversion (`provides.role_hints`), je mit den Namen ihrer Rechte aus `provides.right_names` (ein Recht ohne Namen fehlt dort); ohne Vorschläge `[]`. Der Kern prüft sie wie ein Manifest (`manifest.ValidRoleHints`: nur Rechte des Moduls, kein `admin`, gültige Namen); fällt einer durch, zeigt er für den Eintrag keine Vorschläge und schreibt `problem=role_hints` ins Log.
- `guest_rights` sind die [Gast-Rechte](../sdk/pflicht-endpunkte.md#gast-rechte-optional) der Katalogversion (`provides.guest_rights`), ohne `[]`; `guest_right_names` die Namen dieser Rechte aus `provides.right_names` (ein Recht ohne Namen fehlt). Der Zustimmungsdialog zeigt sie im Abschnitt „Gäste“, beim Update die neuen gegenüber `previous.guest_rights` unter `provides`. Der Kern prüft sie (`manifest.ValidGuestRights`: höchstens 8, nur Rechte des Moduls, jedes einmal; Namen nur für diese Rechte, in `de` und `en`) und lässt einen ungültigen Eintrag mit `problem=guest_rights` weg. Ein älterer Supervisor ohne die Felder ergibt `[]`.
- `ledger` sind die Arten der [Buchungsvorschläge](../sdk/pflicht-endpunkte.md#buchungsvorschläge-optional) der Katalogversion (`provides.ledger`) in Manifest-Reihenfolge, je mit `kind`, `name` (`de`, `en`) und `personal`, ohne `[]`; `previous.ledger` die der installierten Version (bei unlesbarer `module.json` `[]`). Der Zustimmungsdialog zeigt sie im Abschnitt „Buchungsvorschläge für die Kasse“, `personal: true` mit dem Hinweis, dass sie sich auf einzelne Personen beziehen; beim Update stehen unter `provides` nur neue Arten und Arten, die personenbezogen werden. Jede Änderung an `provides.ledger` steht in `consent` als `provides`. Der Kern prüft beide Listen (`manifest.ValidLedgerKinds`, dieselben Regeln wie das Manifest: höchstens 10, Muster, jede Art einmal, Name in `de` und `en`, `personal` gesetzt) und lässt einen ungültigen Eintrag mit `problem=ledger` weg. Ein älterer Supervisor ohne die Felder ergibt `[]`.

`GET /v1/catalog/{id}` liefert das Manifest eines Eintrags so, wie es im Katalog steht, ohne Leerraum davor und dahinter (höchstens 64 KiB, ohne Pfad), als `{"manifest": {…}}`; der Supervisor schreibt die Bytes unverändert in die Antwort, damit der Kern `manifest_sha256` nachrechnen kann. Gibt es den Eintrag nicht, `404 not_in_catalog`. Der Kern braucht es, um vor dem Auftrag Version und Hash zu prüfen und Adresse und Anmeldung vorzubereiten, und prüft es wie jede Antwort (`manifest.Parse`, gleiche `id`).

## Signierter Katalog

Mit dem Paket kommen neue Modul-Versionen nur zusammen mit einem neuen `.deb`. Der Maintainer kann deshalb zusätzlich einen eigenen, signierten Katalog herausgeben (Vorbild: der Add-on-Store von Home Assistant mit Versionsliste und Images per Digest, aber ohne Netzabruf). Die Administration spielt ihn von Hand ein; der Supervisor bietet dessen Module dann für `install`, `update`, den Auftrag `transport` und `GET /v1/catalog` an, ohne neues Paket.

**Format.** `vereinos-catalog.json` (höchstens 1 MiB) und daneben `vereinos-catalog.json.sig`, eine Signatur von `ssh-keygen -Y sign` (Armor `SSH SIGNATURE`):

```json
{"format": 1, "publisher": "vereinos", "issued": "2026-11-11T10:00:00Z",
 "modules": [{"id": "imkerei", "version": "2026.11.4", "digest": "sha256:<64 hex>", "manifest": {…module.json…}}]}
```

Das Manifest steht mit drin: Ohne es könnte der Supervisor weder Rechte vergleichen noch Compose bauen, und so deckt dieselbe Signatur auch das Manifest. Der Supervisor liest die Datei strikt: Unbekannte Felder, ein `format` ≠ 1, ein `publisher`, der nicht der ist, für den die Signatur gilt (`vereinos` oder ein [Herausgeber](#kataloge-dritter)), ein `issued` nicht in RFC 3339 mit `Z`, mehr als 200 Einträge, eine ID doppelt, ein Digest nicht im Format `sha256:` und 64 kleine Hex-Zeichen oder ein Manifest, das `manifest.Parse` (wie `vos module validate`) oder die Datenbank-Prüfung von `install` nicht besteht oder eine andere `id`/`version` hat als sein Eintrag: Dann ist der **ganze** Katalog ungültig.

**Untergrenze.** Weil ein einziges unbekanntes Manifest-Feld oder Recht den ganzen Katalog ungültig macht, muss jeder Katalog von VereinOS auch für ältere Supervisoren lesbar bleiben. Die älteste Kernversion, die ihn annehmen muss, steht samt dem Commit ihres Tags in `packaging/catalog-floor` (zurzeit 2026.11.14). `scripts/catalog-sign` prüft vor dem Signieren jedes festgelegte Manifest mit `vos module validate` aus diesem Commit (in Docker, ohne Netz), lässt durchfallende Einträge mit einer Meldung weg und spielt den signierten Katalog danach zur Probe mit dem `allowed_signers` dieses Commits in dessen Supervisor ein (Ablauf: [CONTRIBUTING.md, Katalog signieren](../CONTRIBUTING.md#katalog-signieren)). Ein weggelassenes Modul bekommen neuere Supervisoren weiter über ihren Paket-Katalog (siehe Vorrang). Der Supervisor selbst kennt die Untergrenze nicht; sie steigt nur per Pull Request zusammen mit einem Release-Hinweis („Installationen unter X: erst Kern aktualisieren, dann Katalog einspielen“).

**Signatur.** Der Supervisor prüft sie selbst in Go (SSHSIG wie `ssh-keygen -Y verify`, mit `golang.org/x/crypto/ssh`), aber enger: Hauptperson genau `release@vereinos` (keine Muster), Namensraum `vereinos-catalog`, Schlüssel `ssh-ed25519`, Hash `sha512` oder `sha256`. Vertrauensanker ist `/usr/share/vereinos/allowed_signers` aus dem Paket (root, `0644`, geprüft wie die Katalogdateien: kein Symlink, Eigentümer, Rechte), nie eine Datei aus dem Import. Er nimmt nur Zeilen der Form `<hauptperson>[,…] namespaces="…" ssh-ed25519 <schlüssel> [kommentar]`. Zeilen ohne `namespaces=`, mit einer anderen Option (`cert-authority`, `valid-before`, `valid-after`, …) oder mit einem anderen Schlüsseltyp fallen weg und kommen mit Zeilennummer und Grund ins Log. Das Paket erlaubt den Release-Schlüssel für `vereinos-release` und `vereinos-catalog`; es ist derselbe Schlüssel wie für die [Release-Signatur](installation.md#signieren).

**Einspielen** als Benutzer des Supervisors:

```sh
sudo -u vereinos-supervisor vos-supervisor catalog import /tmp/vereinos-catalog.json   # .sig daneben
sudo -u vereinos-supervisor vos-supervisor catalog show
```

`catalog import` prüft Signatur und Inhalt und legt beide Dateien dann in einem neuen Ordner `<dir>/catalog/pair-<zahl>/` ab (Ordner `0700`, Dateien `0600`). Erst danach nennt `<dir>/catalog/current.json` (`{"pair": "pair-<zahl>", "issued": "…"}`, über eine temporäre Datei ersetzt) den neuen Ordner: Leser sehen so immer das alte oder das neue Paar, nie eine Mischung, auch nach einem Absturz. Den vorigen Ordner lässt der Import für Leser stehen, die ihn gerade lesen, ältere und Reste abgebrochener Importe entfernt er. Ausgabe: Herausgeber, `issued`, Fingerabdruck des Schlüssels und je Modul ID und Version. Ein Katalog, dessen `issued` nicht nach dem in `current.json` liegt, wird abgelehnt (Schutz gegen Zurückspielen); das gilt auch, wenn der schon importierte die Prüfung selbst nicht mehr besteht (geändert, Schlüssel gewechselt). Einen neueren nimmt der Import dann an, mit Warnung im Log. Ebenso abgelehnt wird ein `issued` mehr als 24 Stunden nach der Uhr des Systems: Ein Katalog, der mit falscher Uhr signiert wurde, würde sonst jeden späteren Import sperren. Exit-Code 2 und keine Änderung bei ungültiger oder fehlender Signatur, ungültigem Inhalt, nicht neuerem Katalog oder `issued` zu weit in der Zukunft, 1 bei Laufzeitfehlern und bei einem unlesbaren `current.json`. `catalog show` prüft den eingespielten Katalog erneut und zeigt ihn; ohne Katalog sagt es das (Exit-Code 0), ist er ungültig, Exit-Code 2. Einen Socket-Endpunkt zum Einspielen gibt es nicht.

**Neu anfangen.** Ist doch ein Katalog mit `issued` weit in der Zukunft eingespielt (etwa weil die Uhr des Systems falsch ging), oder ist `current.json` unlesbar, lehnt `catalog import` jeden Katalog ab, der nicht noch später ausgestellt ist. Dann den eingespielten Katalog von Hand löschen und den richtigen neu einspielen; bis dahin zählt nur der Paket-Katalog:

```sh
sudo rm -r /var/lib/vereinos-supervisor/catalog   # Zustandsordner des Pakets; sonst <dir>/catalog
sudo -u vereinos-supervisor vos-supervisor catalog import /tmp/vereinos-catalog.json
```

**Vorrang.** Bei jeder Anfrage liest der Supervisor beide Kataloge neu und **prüft die Signatur jedes Mal**. Ist sie ungültig (etwa weil jemand die Datei danach geändert hat), zählt nur der Paket-Katalog; das Log nennt die Art des Problems, nie den Inhalt. Damit das Log nicht bei jeder Anfrage wächst, meldet der Supervisor ein Problem (ungültiger Katalog, weggelassene Zeile in `allowed_signers`, Konflikt einer ID mit dem Paket) nur einmal und erst wieder, wenn sich die Dateien dahinter ändern (Inhalt bzw. Größe und Änderungszeit) oder ein neuer Katalog eingespielt ist. Je ID gilt:

- Ist die Version im signierten Katalog neuer, gilt sein Eintrag: Manifest und Pin (`<image>@<digest>`).
- Bei gleicher Version müssen Manifest (als JSON-Wert, Reihenfolge der Schlüssel egal) und Digest gleich sein; sonst gilt der Paket-Eintrag, und das Log nennt die ID. Hat der Paket-Eintrag keine `image.json`, übernimmt er bei gleichem Manifest den Pin des signierten Katalogs.
- Ist sie älter, gilt der Paket-Eintrag.
- IDs, die nur im signierten Katalog stehen, sind ganz normal installierbar.

Ein Modul aus dem signierten Katalog bekommt keine Rechte ohne Zustimmung: Neue Module zeigen ihre Rechte wie bisher vor der Installation, und ein `update` mit anderen Rechten, `egress`, `ingress` oder `provides` endet ohne passende Zustimmung des Kerns mit Exit-Code 2 bzw. `consent_required`, eine andere `database` mit `update_unsupported`, beides ohne `docker pull`. Das Log von `update` nennt die Quelle (`source=package` oder `signed`).

**Restrisiko.** Wer den Zustandsordner beschreiben kann, kann ohne Schlüssel keinen Katalog fälschen, wohl aber einen älteren, echt signierten zurücklegen (oder den Katalog löschen). Der verbirgt dann einen neueren; Versionen unter dem Paket-Katalog kann er nicht durchsetzen, und `update` geht nie auf eine ältere Version zurück. Die Prüfung über `issued` greift nur beim Import; wer den Ordner beschreiben kann, kann auch `current.json` zurücksetzen.

### Kataloge Dritter

Ein Verein kann auch Module eines anderen Anbieters nutzen, mit dessen eigenem Schlüssel und Namensraum (Vorbild: zusätzliche Add-on-Repositories in Home Assistant, die die Administration selbst einträgt, F-Droid mit Adresse und Fingerabdruck je Paketquelle und `signed-by` je Quelle bei APT). Eine zentrale Stelle, die Anbieter freigibt, gibt es bewusst nicht. Es gibt zwei Wege: den [Browser](#herausgeber-im-browser-eintragen), über den der Kern den Katalog etwa stündlich und beim Öffnen der Modulseite holt, und den Expertenweg über `/etc` mit Import per Befehl. Den Ablauf für Anbieter, vom Image bis zum gehosteten, signierten Katalog, zeigt [Module anbieten](module-anbieten.md) mit Beispielen; maßgeblich für die Regeln bleibt dieser Abschnitt. Der Anbieter heißt hier **Herausgeber** `<p>`: 3 bis 32 Zeichen, `^[a-z][a-z0-9-]{1,30}[a-z0-9]$`, nicht `vereinos` und nicht mit `vereinos` am Anfang.

**Herausgeber auf dem Server eintragen.** Vertrauensanker sind `/etc/vereinos/allowed_signers` und die im Browser eingetragenen Schlüssel unter `<dir>/publishers/` (siehe unten). Die Datei unter `/etc` pflegt die Administration des Servers, das Paket liefert sie nicht aus. Er wird geprüft wie die Datei des Pakets (kein Symlink, Eigentümer root bzw. der Supervisor, nicht für Gruppe oder andere beschreibbar). Je Herausgeber eine Zeile, deren öffentlichen Schlüssel der Anbieter auf einem zweiten Weg bestätigt (Fingerabdruck vergleichen):

```sh
echo 'acme namespaces="vereinos-catalog-acme" ssh-ed25519 AAAA… acme release' > /tmp/allowed_signers
sudo install -m 0644 -o root -g root /tmp/allowed_signers /etc/vereinos/allowed_signers
```

Eine Zeile gilt nur genau in dieser Form: eine Hauptperson `<p>` (keine Muster, keine Liste) und genau ein Namensraum `vereinos-catalog-<p>`. Alle anderen Zeilen fallen weg und kommen mit Zeilennummer und Grund einmal ins Log, auch `release@vereinos` und die Namensräume `vereinos-catalog` und `vereinos-release`: Ein Schlüssel aus `/etc` kann nie für VereinOS sprechen. Umgekehrt zählt aus der Paketdatei nur `release@vereinos` mit `vereinos-catalog`.

**Signieren (Anbieter).** Der Anbieter schreibt eine Datei im [Format oben](#signierter-katalog) mit `"publisher": "<p>"` und signiert sie mit seinem eigenen Ed25519-Schlüssel für seinen Namensraum:

```sh
ssh-keygen -Y sign -f ~/.ssh/acme-catalog -n vereinos-catalog-acme vereinos-catalog.json   # schreibt vereinos-catalog.json.sig
```

**Prüfen.** Aus der noch ungeprüften Datei liest der Supervisor zuerst nur `publisher`. Bei `vereinos` läuft alles wie oben. Bei einem gültigen `<p>` prüft er die Signatur gegen die Zeilen für `<p>` aus `/etc/vereinos/allowed_signers` und den Schlüssel aus `<dir>/publishers/<p>.json`, jeweils mit Hauptperson genau `<p>` und Namensraum `vereinos-catalog-<p>`, danach den Inhalt so streng wie oben, wobei `publisher` `<p>` sein muss. Weil die Signatur den ganzen Inhalt deckt, kann kein Anbieter einen Katalog unter fremdem Namen ausstellen, auch nicht mit einem Schlüssel, den die Administration zwei Herausgebern eingetragen hat. Ein anderer `publisher` ergibt Exit-Code 2.

**Einspielen** wie oben mit `catalog import` oder über `POST /v1/catalogs/{p}`; der Herausgeber kommt aus der Datei. Der Katalog landet in `<dir>/catalogs/<p>/` mit denselben Paar-Ordnern, `current.json`, Rechten, Sperre und Aufräumen wie `<dir>/catalog/`. Der Schutz gegen Zurückspielen gilt je Herausgeber: `issued` muss nach dem zuletzt eingespielten `issued` **dieses** Herausgebers liegen und höchstens 24 Stunden nach der Uhr des Systems; der Stand von `vereinos` und anderer Herausgeber bleibt unberührt. Ein gültiger Katalog, der im Ordner eines anderen Herausgebers liegt, zählt nicht. `catalog show` zeigt alle eingespielten Kataloge mit Herausgeber, `issued`, Fingerabdruck und Modulen (Dritte mit „not published by VereinOS“), `catalog show <p>` nur den von `<p>`. Ist einer davon ungültig, nennt `show` ihn am Ende, Exit-Code 2.

#### Herausgeber im Browser eintragen

Die Administration trägt einen Anbieter in der Oberfläche ein (*Verwaltung → Module → Anbieter*, Recht `core.modules.manage`, frische Bestätigung mit Passkey, nie aus einem Web-Terminal). Der Kern reicht Kurzname und Schlüssel an den Supervisor weiter, speichert selbst nur Kurzname, Adresse, Fingerabdruck und das letzte Abrufergebnis (Tabelle `module_publishers`) und holt den Katalog. Alle Endpunkte verlangen dieselbe Berechtigung wie Aufträge ([Wer den Socket nutzen darf](#wer-den-socket-nutzen-darf)).

- `POST /v1/publishers` mit `{"publisher": "<p>", "key": "ssh-ed25519 <base64>"}`: höchstens 2 KiB, unbekannte Felder `400 invalid_request`. Der Kurzname muss die Regel oben erfüllen (`400 invalid_publisher`), der Schlüssel genau eine Zeile `ssh-ed25519 <base64>` ohne Kommentar und ohne Optionen sein (`400 invalid_key`). Steht `<p>` schon im Zustandsordner oder in `/etc/vereinos/allowed_signers`: `409 publisher_exists`. Höchstens 20 Herausgeber im Zustandsordner (`409 too_many_publishers`). Gespeichert wird `<dir>/publishers/<p>.json` (Ordner `0700`, Datei `0600`, atomar über eine temporäre Datei); ein übrig gebliebener Ordner `<dir>/catalogs/<p>/` wird vorher gelöscht. Antwort `201` mit `publisher`, `source` und `fingerprint`.
- `GET /v1/publishers`: alle Herausgeber mit `source` (`browser` aus dem Zustandsordner, `server` aus `/etc`), `fingerprint` (`SHA256:…`) und `issued` des gültigen Katalogs (oder `null`).
- `DELETE /v1/publishers/{p}`: löscht den Schlüssel und danach `<dir>/catalogs/<p>/`, Antwort `204`. Ein Herausgeber aus `/etc` ergibt `409 server_managed`, ein unbekannter `404 not_found`. Installierte Module bleiben, wie beim Widerruf unten. Der Katalogordner wird unter derselben Sperre gelöscht, die `vos-supervisor catalog import` nimmt. Steht ein im Browser eingetragener Herausgeber später zusätzlich in `/etc`, gilt er als `server_managed`; `<dir>/publishers/<p>.json` bleibt dann liegen und muss am Server gelöscht werden. Der Kern beendet auch einen Herausgeber, den der Supervisor mit `source: browser` führt, zu dem ihm aber das Abo fehlt (etwa wenn die Antwort auf das Eintragen verloren ging): Prüfprotokoll mit dem Fingerabdruck des Supervisors, dann `DELETE`, dann Mitteilung.
- `POST /v1/catalogs/{p}`: `multipart/form-data` mit den Teilen `catalog` (höchstens 1 MiB) und `signature`, zusammen höchstens 1 MiB + 8 KiB (sonst `413 too_large`). Dieselben Prüfungen wie `catalog import`, auch der Schutz gegen Zurückspielen und die 24-Stunden-Grenze; `publisher` in der Datei muss `<p>` sein, `vereinos` wird abgelehnt. Fehler: `400 invalid_signature`, `400 invalid_catalog`, `409 not_newer` (gleiches oder älteres `issued`), `409 busy`. Bei jedem Fehler bleibt alles unverändert; Antwort `200` mit `publisher` und `issued`.

Ein Schlüssel aus `<dir>/publishers/<p>.json` gilt nur für `<p>` und den Namensraum `vereinos-catalog-<p>`, nie für `vereinos`, `vereinos-catalog` oder `vereinos-release`. Vorrang, `publisher_differs` und die Herausgeber-Markierung gelten unverändert. Den Katalog von VereinOS spielt weiter nur `catalog import` ein.

**Im Kern** (Recht `core.modules.manage`): `GET /api/v1/modules/publishers` führt die Abos mit `GET /v1/publishers` zusammen, mit letztem Abruf (`last_fetch_at`, `last_fetch_result`) und den installierten Modulen je Herausgeber. `POST /api/v1/modules/publishers` mit `{"publisher", "url", "key"}` (der Schlüssel darf wie in einer `.pub`-Datei einen Kommentar haben, der Kern schneidet ihn ab) und `DELETE /api/v1/modules/publishers/{p}` verlangen eine frische Bestätigung (`403 reauth_required`) und kommen nie aus einem Web-Terminal (`403 not_in_terminal`). Reihenfolge beim Hinzufügen: Prüfprotokoll `module.publisher_added` (Ziel `publisher/<p>`, Details `fingerprint` und `host`), Supervisor, Zeile in `module_publishers` (scheitert sie, nimmt der Kern den Herausgeber beim Supervisor wieder heraus), Mitteilung an alle Konten mit `core.modules.manage`, erster Abruf; die Antwort `201` nennt dessen Ergebnis als `first_fetch` oder `pending`, wenn er nach 20 Sekunden noch läuft. Beim Beenden ebenso mit `module.publisher_removed`, Supervisor `DELETE`, Zeile löschen, Mitteilung; Antwort `204`. `POST /api/v1/modules/publishers/{p}/fetch` („Jetzt abrufen“) holt den Katalog eines bestehenden Abos sofort und antwortet `200` mit `{"result": "<code>"}` oder `pending` wie beim ersten Abruf; ohne Abo `404 not_found`. Weil er nur eine schon abonnierte Adresse liest, genügt das Recht ohne frische Bestätigung; Abrufe laufen weiter einzeln nacheinander. Läuft oder wartet schon ein Abruf desselben Abos mit derselben Adresse, stellt ein weiterer Aufruf keinen neuen an, sondern wartet auf dessen Ergebnis (oder antwortet `pending`). `POST /api/v1/modules/publishers/refresh` (ohne Body, Recht wie „Jetzt abrufen“, ohne frische Bestätigung) schickt die Oberfläche beim Öffnen der Modulseite: Der Kern holt alle Abos, deren letzter Abruf fehlt oder mindestens 15 Minuten her ist, gleichzeitig über denselben gebündelten Weg, wartet auf alle zusammen höchstens 20 Sekunden und antwortet `200` mit `{"results": {"<p>": "<code>"|"pending"}}`, ohne fällige Abos mit `{"results": {}}`. Ein so gestarteter Abruf zählt schon beim Start als letzter, damit mehrere Tabs oder Konten beim Anbieter keine Abrufserie auslösen; die 15 Minuten prüft der Kern, nicht die Oberfläche. Ohne Supervisor `503 supervisor_off` wie bei den anderen Endpunkten.

**Abruf durch den Kern.** Direkt nach dem Eintragen, danach stündlich (erste Prüfung mit Zufallsversatz innerhalb einer Stunde, dann stündlich, ob der letzte Abruf mindestens 55 Minuten her ist, damit die knapp vor der vollen Stunde laufende Prüfung nicht erst die übernächste ist) und beim Öffnen der Modulseite (siehe `…/refresh` oben) holt der Kern `<url>` und `<url>.sig` und reicht beides an `POST /v1/catalogs/{p}` weiter. Die Adresse ist nur `https://`, ohne Benutzerdaten, Abfrage oder Fragment, höchstens 512 Zeichen. Verbindung über `net/http` mit 30 s Zeitlimit, höchstens 3 Weiterleitungen und nur auf `https`, ohne Proxy aus der Umgebung; Ziele auf Loopback, Link-Local, private Netze (RFC 1918, IPv6-ULA `fc00::/7`), CGNAT `100.64.0.0/10`, NAT64 `64:ff9b::/96`, Multicast oder `0.0.0.0` werden nach der Namensauflösung abgelehnt; ein Katalog liegt öffentlich, und der Abruf soll das Netz des Servers nicht abtasten. Ein Katalog im eigenen Vereinsnetz lässt sich deshalb nicht abonnieren. Kennung `VereinOS-Katalog/1` ohne Vereinsnamen und Version, keine Cookies. Gespeichert wird nur ein Code: `ok`, `unchanged` (`not_newer`), `unreachable`, `too_large`, `invalid_signature`, `invalid_catalog`. Inhalte kommen nie ins Log und nie in die Oberfläche.

**Vorrang.** Paket und signierter Katalog von VereinOS werden wie oben zusammengeführt. Für Einträge Dritter gilt je ID:

1. Ist die ID installiert, zählt nur der Eintrag des Herausgebers aus `state.json` (Feld `publisher`; fehlt es, gilt `vereinos`), auch wenn VereinOS dieselbe ID später anbietet. Bietet dieser Herausgeber sie nicht (mehr) an, gibt es für das Modul keinen Eintrag und kein Update, auch keines von VereinOS.
2. Ist sie nicht installiert, hat VereinOS (Paket oder signierter Katalog) Vorrang; der Eintrag des Dritten fällt weg (Log mit ID, Herausgeber und `reason="offered by vereinos"`). Bieten mehrere Dritte dieselbe ID an und VereinOS nicht, fallen alle weg (`reason=ambiguous`).
3. Ein Eintrag eines Dritten für eine ID, die von VereinOS installiert ist, fällt immer weg. Eingebaute oder installierte IDs (etwa `imkerei`) kann so kein Anbieter überschreiben.

**Installieren** auf der Kommandozeile als bewusster Schritt:

```sh
sudo -u vereinos-supervisor vos-supervisor install --catalog-id foo --publisher acme
```

Fehlt `--publisher` bei einem Eintrag eines Dritten oder nennt es einen anderen Herausgeber, endet der Befehl mit Exit-Code 2 und nennt den Herausgeber des Eintrags. Die Ausgabe nennt den Herausgeber, bei Dritten mit „not published by VereinOS“. `state.json` bekommt dann `"publisher": "acme"` (nur bei Dritten), `update`, Backup und Wiederherstellung übernehmen es unverändert. Eine erneute Installation derselben ID mit einem anderen Herausgeber (auch mit `--manifest`) lehnt `install` ab; den Herausgeber wechselt nur `remove <id> --purge` und ein neues `install`. Ein `remove` ohne `--purge` reicht nicht: Der Herausgeber bleibt in `secrets/<id>/publisher` neben den behaltenen Daten stehen, und `install` von einem anderen Herausgeber endet mit Exit-Code 2 und dem Hinweis auf `remove <id> --purge`. Über den Socket installiert der Kern Module Dritter mit dem Auftrag `install`; dort nennt `publisher` den Herausgeber, den die Administration gesehen hat (an Stelle von `--publisher`), und es gelten dieselben Regeln: `state.json` bekommt den Herausgeber, ein anderer Herausgeber in `state.json` oder `secrets/<id>/publisher` lässt den Auftrag mit `publisher_differs` scheitern. Die Oberfläche zeigt den Herausgeber an jeder Karte und warnt vor der Installation, dass das Modul nicht von VereinOS stammt (siehe [Hilfe](hilfe/de/module-anbieter.md)).

**Update.** Direkt nach dem Nachschlagen im Katalog, vor allen anderen Prüfungen und vor dem Pull, muss der Herausgeber des Eintrags dem aus `state.json` entsprechen, sonst Exit-Code 2 bzw. Code `publisher_differs`, und nichts ändert sich. Das gilt auch für den Auftrag `transport`. Gegen ältere Versionen schützen wie bisher `not_newer` und „never goes back“. Die Rechte prüft das Update wie bei jedem Modul (`consent_required`, `update_unsupported`).

**Widerruf.** Im Browser „Abo beenden“ (`DELETE /v1/publishers/{p}`, löscht auch `<dir>/catalogs/<p>/`) oder die Zeile des Herausgebers aus `/etc/vereinos/allowed_signers` löschen. Ab der nächsten Anfrage gilt sein Katalog als ungültig und wird ignoriert (einmal im Log mit Herausgeber und Art des Problems); seine installierten Module laufen weiter, bekommen aber keine Updates mehr, auch nicht von VereinOS. Wer sie loswerden will, entfernt sie mit `remove`; der Auftrag braucht nur die ID und geht auch in der Oberfläche. Nach dem Löschen der Zeile in `/etc` kann die Administration den Ordner `<dir>/catalogs/<p>/` löschen; `catalog remove` gibt es noch nicht.

#### Restrisiken Dritter

Ein Anbieter, dem der Verein vertraut, kann beliebigen Code als Modul ausliefern, aber nur mit den Rechten, die sein Manifest nennt und die der Verein bei der Installation bzw. einem Update bestätigt hat. Er läuft im selben gehärteten Container wie jedes Modul. Wer den Zustandsordner beschreiben kann, kann ältere Kataloge des Anbieters zurücklegen, wie bei VereinOS. Daten, die `remove` ohne `--purge` behält, bleiben über `secrets/<id>/publisher` an ihren Herausgeber gebunden; ein anderer Anbieter bekommt Volume und Datenbank-Zugangsdaten erst nach `remove <id> --purge`, also nie die Daten eines Vorgängers. Daten, die vor dieser Markierung (Stufe 20b-iii-a) ohne `--purge` entfernt wurden, haben keine Markierung. Sie stammen sicher von VereinOS, weil vorher nur VereinOS installieren konnte: Findet die Installation eines Dritten ohne `state.json` und ohne Markierung noch Datenbank-Zugangsdaten in `secrets/<id>` oder das Volume `vos-mod-<id>-data` bzw. `vos-db-<id>`, bricht sie vor dem Pull mit `publisher_differs` ab und nennt `remove <id> --purge`. Sonst schreibt sie die Markierung des Dritten, bevor sie Daten anlegt, damit auch die Reste eines gescheiterten Versuchs an ihn gebunden bleiben; eine erfolgreiche Installation löscht sie wieder (dann bindet `state.json`). Einen anderen Herausgeber als den des Eintrags erzwingen kann auch ein übernommener Kern nicht, denn der Supervisor prüft die Bindung selbst.

**Bewusst aufgegeben:** Ein übernommener Kern (oder wer den Zustandsordner des Supervisors beschreiben kann) kann einen Herausgeber hinzufügen und dessen Module installieren lassen. Früher kam Vertrauen nur aus der root-eigenen Datei unter `/etc`; diese Grenze fällt für den Browser-Weg, damit ein Verein ohne Zugang zum Server Anbieter nutzen kann. Ausgeglichen wird das so:

- frische Bestätigung mit Passkey, Eintrag `module.publisher_added` bzw. `module.publisher_removed` im Prüfprotokoll (vor dem Aufruf des Supervisors) und eine Mitteilung an alle Konten mit `core.modules.manage`;
- Kennzeichnung „Nicht von VereinOS“, unveränderter Zustimmungsdialog und unveränderte Container-Härtung;
- ein Herausgeber kann nie für VereinOS signieren oder Module von VereinOS überschreiben; Pins kommen weiter nur aus signierten Katalogen.

**Rückweg und Entfernen.** „Entfernen“ (mit oder ohne Daten) geht für jedes Modul in der Oberfläche, unabhängig vom Herausgeber und auch nach dem Ende eines Abos; der Auftrag `remove` braucht nur die ID. Scheitert ein Update, setzt der Supervisor das Modul automatisch auf die vorige Version zurück, auch mit Daten. Nach einem gelungenen Update hält der Supervisor 7 Tage einen [Rückbau](supervisor.md#rückbau) offen; ein abgebrochenes Update lässt sich ebenfalls zurücknehmen. Beides meldet `GET /v1/modules` im Feld `rollback` (`completed` bzw. `interrupted`), der Auftrag dafür ist `rollback` (siehe [Rückbau](#rückbau) unten). In der Oberfläche steht der Weg zurück auf der Seite des Moduls unter „Vorige Version“, am Server weiter als `vos-supervisor update <id> --rollback`. Der Auftrag `update` geht dagegen nie auf eine ältere Version zurück.

## Aufträge: Installieren und Entfernen

`POST /v1/jobs` nimmt höchstens 2 KiB JSON an (`transport` 8 KiB), unbekannte Felder ergeben `400`:

```json
{"action": "install", "module": "imkerei", "version": "2026.10.0", "manifest_sha256": "<64 hex>", "publisher": "vereinos"}
{"action": "install", "module": "imkerei", "version": "2026.10.0", "manifest_sha256": "<64 hex>", "publisher": "vereinos",
 "module_url": "https://imkerei-k7m2qx9a.verein.example", "issuer": "https://verein.example", "client_secret": "<43 Zeichen base64url>"}
{"action": "update", "module": "imkerei", "version": "2026.11.0", "manifest_sha256": "<64 hex>", "publisher": "vereinos"}
{"action": "rollback", "module": "imkerei", "version": "2026.10.0"}
{"action": "remove", "module": "imkerei", "purge": true, "confirm": "imkerei"}
{"action": "start", "module": "imkerei"}
{"action": "stop", "module": "imkerei"}
{"action": "backup", "module": "imkerei"}
{"action": "backup", "all": true}
{"action": "transport", "updates": [{"module": "imkerei", "version": "2026.11.0"}]}
```

Mit `--dev-relay-ports` (nur Entwicklung) kommt bei `install` eines Moduls mit `ingress` `"relay_port": <h>` dazu.

- `data_key` (base64url ohne Padding, `^[A-Za-z0-9_-]{43}$`, 32 Byte) gibt es nur bei `install` und `update` und nur für Module mit `"data_key": true` im Katalog, sonst `400 invalid_request`. Der Kern leitet ihn aus `core.key` ab ([Datenschlüssel](../sdk/datenschluessel.md)) und schickt ihn bei jeder Installation und jedem Update mit. Er landet nur in `secrets/<id>/data_key`; nie in einer Antwort, im Log, in `GET /v1/jobs`, in `compose.json` oder in einem Backup.
- `module_url`, `issuer` und `client_secret` gibt es nur zusammen, nur bei `install` und nur für Module mit `ingress`, sonst `400 invalid_request`. `issuer` ist eine http(s)-Basis-URL (Schema, Host, Port, ohne Pfad); `module_url` hat dasselbe Schema und denselben Port und als Host `<id>-<8 Zeichen>.<Host des Issuers>`, ohne Pfad, Query und Zugangsdaten. `client_secret` passt auf `^[A-Za-z0-9_-]{43}$`. Das Secret landet nur in `secrets/<id>/oidc_client_secret` und erreicht das Modul als Compose-Secret; es steht nie in einer Antwort, im Log, in `GET /v1/jobs`, in `compose.json`, in der Umgebung oder in einem Backup.
- `relay_port` (Zahl) gibt es nur bei `install`, nur wenn `serve` mit `--dev-relay-ports <B>` läuft und nur für Module mit `ingress`; dort ist es Pflicht und muss `B+2k` mit `0 ≤ k < 100` sein. Sonst `400 invalid_request`. Ein übernommener Kern kann so keine Ports außerhalb des Bereichs veröffentlichen lassen.
- `purge` und `confirm` gibt es nur bei `remove` (sonst `400 invalid_request`). Bei `remove` ist `purge` Pflicht (sonst `400 invalid_request`), damit ein fehlendes Feld nie still „Daten behalten“ heißt. Mit `"purge": true` muss `confirm` gleich `module` sein, sonst `400 confirm_mismatch`, und Docker wird nicht gefragt.
- `start`, `stop` und `backup` (Teil 21e) nehmen nur `module`, `backup` stattdessen auch `"all": true`, nie beides und nie `"all": false`. `purge`, `confirm`, die Anmeldedaten und `relay_port` ergeben bei ihnen `400 invalid_request`, ebenso `all` bei jeder anderen Aktion. `backup` läuft immer mit den Standardwerten von `backup create` (Backup-Ordner aus `VOS_BACKUP_DIR` bzw. `/var/backups/vereinos/modules`, Empfängerdatei `/etc/vereinos/backup-recipients.txt`, 14 Tage); Optionen gibt es über den Socket keine.
- `rollback` nimmt nur `module` und `version` (`YYYY.M.N`, höchstens 32 Zeichen), sonst `400 invalid_request`: die Version, zu der der [Rückbau](supervisor.md#rückbau) zurückführt, wie `GET /v1/modules` sie in `rollback.version` meldete. Gibt es keinen Rückbau, antwortet der Supervisor sofort `409 no_rollback`, führt er zu einer anderen Version, `409 rollback_differs`; beides ohne Auftrag. Unter der Sperrdatei prüft der Auftrag erneut (Codes `not_installed`, `no_rollback`, `rollback_differs`) und läuft dann wie `vos-supervisor update <id> --rollback --yes`: die Bestätigung hat die Administration im Kern gegeben.
- `GET /v1/modules/{id}/previous` liefert `{"manifest": {…}}`, die `module.json` aus `previous/` (höchstens so groß wie ein Katalog-Manifest), solange es einen Rückbau gibt; sonst `404 no_rollback`. Nur `GET`; mehr gibt der Supervisor aus `previous/` nicht heraus.
- `transport` nimmt nur `updates` (siehe [Auftrag `transport`](#auftrag-transport)), jede andere Aktion nie `updates`.
- `install` nur für Katalog-IDs (sonst `404 not_in_catalog`). Das Manifest kommt ausschließlich aus dem Katalog. `--no-pull` und `--allow-rootful` gelten so, wie der Betreiber `serve` gestartet hat.
- **Bindung:** `install` und `update` verlangen `version` (`YYYY.M.N`), `manifest_sha256` (64 kleine Hex-Zeichen) und `publisher` (`vereinos` oder ein [Herausgeber](#kataloge-dritter)) aus `GET /v1/catalog`, sonst `400 invalid_request`; jede andere Aktion nimmt keines davon. Der Supervisor liest den Katalog neu und vergleicht alle drei mit dem Eintrag. Weicht eines ab, etwa weil dazwischen ein neuer signierter Katalog eingespielt wurde oder ein anderer Herausgeber die ID anbietet, antwortet er sofort `409 catalog_differs` und startet keinen Auftrag; das Log nennt Modul, Aktion, Version, Hash und Herausgeber. `install` installiert genau die eben geprüften Manifest-Bytes.
- `update` nimmt `module`, `version`, `manifest_sha256`, `publisher` und optional `consent`: die Liste dessen, was die Administration der Änderung zugestimmt hat, aus `egress`, `image`, `ingress`, `permissions` und `provides`, jedes höchstens einmal (sonst `400 invalid_request`; `consent` bei einem anderen Auftrag ebenso). Der Auftrag läuft wie `vos-supervisor update <id>` ohne Optionen (Empfängerdatei und Backup-Ordner wie bei `backup`, `--no-pull` und `--allow-rootful` wie bei `serve`): Sperrdatei, das Modul muss installiert sein (`not_installed`) und darf kein `update.json` haben (`updating`). Unter der Sperrdatei prüft er Version **und** Hash erneut; kam ein neuer Katalog erst nach der Annahme, endet der Auftrag mit `catalog_differs`, nie mit einer anderen Version. Ändert die neue Version `database` oder kommt eine Oberfläche hinzu bzw. fällt weg, endet er vor dem Pull mit `update_unsupported`. Ist die Menge der Änderungen, die Zustimmung brauchen, nicht genau `consent`, endet er vor dem Pull mit `consent_required`, auch bei Zustimmung zu etwas, das sich nicht ändert. Sonst folgen Backup (bei Datenbank), Pull `<image>@<digest>`, Wechsel und Rückweg wie in [Update](supervisor.md#update). `transport` bindet weiter nur an `version`.
- Ein zu großer Body ergibt `413 too_large`, eine ungültige Aktion `400 invalid_action`, eine ungültige Modul-ID `400 invalid_module`.
- Antwort `202 {"job": {…}}`. Läuft schon ein Auftrag: `409 busy`. Gegen eine gleichzeitige Kommandozeile (auch `backup create` und `backup restore`) schützt die Sperrdatei; ein solcher Auftrag endet mit `locked`.

Ein Auftrag läuft im Hintergrund wie `install`, `remove`, `start`, `stop`, `backup create` bzw. `update` auf der Kommandozeile (dieselben Funktionen, ohne Ausgabe auf stdout), höchstens 15 Minuten, `backup` mit `all`, `update` und `rollback` höchstens 60 Minuten (Annahme: Backup und Pull eines Moduls dauern nicht länger als ein Backup aller Module), `transport` höchstens 60 Minuten und 15 je Update. SIGTERM bricht ihn ab (`interrupted`) und gibt die Sperrdatei frei; weil beide wiederholbar sind, setzt ein neuer Auftrag fort. Danach verwirft `serve` den Zwischenspeicher von `GET /v1/modules`.

`GET /v1/jobs` liefert die letzten höchstens 10 Aufträge, neueste zuerst, nur aus dem Arbeitsspeicher (nach einem Neustart leer):

```json
{"jobs": [{"id": "<32 hex>", "action": "install", "module": "imkerei", "all": false, "purge": false, "state": "failed",
  "code": "pull_failed", "started_at": "2026-10-26T09:00:00Z", "finished_at": "2026-10-26T09:01:12Z"}]}
```

`state` ist `running`, `succeeded` oder `failed`; `code` bei `failed` einer von `locked`, `docker_unavailable`, `rootful`, `pull_failed`, `image_not_found`, `not_pinned`, `digest_mismatch`, `update_not_supported`, `foreign_object`, `start_timeout`, `not_installed`, `updating`, `no_recipients`, `recipients_unreadable`, `interrupted`, `failed`, `catalog_differs`, `not_newer`, `consent_required`, `update_unsupported`, `publisher_differs`, `data_key_changed`, `no_rollback`, `rollback_differs`, sonst `""`. `data_key_changed` heißt: In `secrets/<id>/data_key` liegt ein anderer Datenschlüssel als der, den der Kern geschickt hat; der Supervisor überschreibt ihn nie (siehe [Datenschlüssel](../sdk/datenschluessel.md)). `publisher_differs` heißt: Der Katalog bietet ein installiertes Modul von einem anderen Herausgeber an als dem in `state.json`, oder `install` fände behaltene Daten eines anderen Herausgebers (`secrets/<id>/publisher`) vor (siehe [Kataloge Dritter](#kataloge-dritter)). Ein Auftrag `transport` hat zusätzlich `steps` (siehe unten). Ein Backup aller Module hat `"all": true` und `"module": ""`. `updating` heißt: Ein Update des Moduls ist unterbrochen oder wartet auf die Wiederherstellung seines Backups (siehe [Update](supervisor.md#update)); `start` und `backup` lehnen es dann ab. `no_recipients` heißt: Für ein Backup fehlt die Empfängerdatei, oder sie enthält keinen Schlüssel (`backup.ErrNoRecipients`); `backup create` auf der Kommandozeile endet dann weiter mit Exit-Code 2 und dem Hinweis auf `vos-core backup keygen`. `recipients_unreadable` heißt: Der Supervisor darf die Empfängerdatei nicht lesen (`fs.ErrPermission`, Abhilfe `sudo chmod 644 /etc/vereinos/backup-recipients.txt`). Fehlertexte mit Pfaden gehen nur ins Log des Supervisors (`job failed … code=… err=…`), nie über den Socket.

`image_not_found` heißt: Die Registry kennt das Image des Moduls in dieser Version nicht. Der Supervisor erkennt das am Fehlertext des Pulls (ohne Rücksicht auf Groß- und Kleinschreibung: `manifest unknown`, `name unknown`, `not found: manifest`, `pull access denied`, `repository does not exist`, nach den OCI-Fehlercodes `MANIFEST_UNKNOWN`, `NAME_UNKNOWN` und `DENIED`). Das gilt nur für den Pull des Modul-Images; jeder andere Fehler dort, `ImageInspect` danach, `--no-pull` und der Pull von PostgreSQL bleiben `pull_failed`. Die Oberfläche sagt dann nicht, dass die Internetverbindung schuld sei, sondern dass es die Version (noch) nicht gibt.

`not_pinned` heißt: Der Katalog hat für das Modul keine `image.json` (siehe [Katalog](#katalog)), und `serve` läuft ohne `--no-pull`. `digest_mismatch` heißt: Das gezogene Image hat nicht den Digest aus `image.json`; das Modul wurde nicht gestartet. `update_not_supported` heißt: Eine andere Version oder ein anderes Image des Moduls ist installiert; `install` aktualisiert nie. Die Oberfläche verweist dazu auf den Knopf „Auf … aktualisieren“ auf der Karte des Moduls (Auftrag `update`); auf der Kommandozeile geht es mit `vos-supervisor update <id>`.

## Auftrag `transport`

Ein Transport ([Stand – Transport anwenden](stand.md#transport-anwenden)) spielt mehrere Modul-Updates als **ein** Auftrag ein; er schließt wie jeder Auftrag alle anderen aus (`409 busy`).

```json
{"action": "transport", "updates": [{"module": "imkerei", "version": "2026.11.0"}, {"module": "kasse", "version": "2026.11.0"}]}
```

`updates` hat 1 bis 32 Einträge mit genau `module` (Modul-ID) und `version` (Kalenderversion `YYYY.M.N` eines Releases), jedes Modul höchstens einmal; sonst `400 invalid_request`, `400 invalid_module` bzw. `400 invalid_version`. Weitere Felder (`module`, `all`, `purge`, …) ergeben `400 invalid_request`. Der Ablauf:

1. **Vorprüfung ohne Änderung**, je Eintrag unter der Sperrdatei: Das Modul ist installiert (sonst `not_installed`) und hat kein `update.json`, auch nicht in „Restore ausstehend“ (`updating`). Der Katalog hat genau die verlangte Version (`catalog_differs`, auch wenn das Modul im Katalog fehlt) und legt sie mit `image.json` auf einen Digest fest (`not_pinned`, auch mit `--no-pull`). Die Version ist neuer als die installierte (`not_newer`). Das neue Manifest ändert nichts, was eine Zustimmung braucht (Image, Ingress, Rechte, `provides`, Datenbank, `egress`; sonst `consent_required`).
2. **Backup aller Module** wie `backup create --all` mit den Standardwerten. Scheitert es, endet der Auftrag, und kein Modul wurde geändert.
3. **Updates** in der Reihenfolge der Anfrage, jedes wie `vos-supervisor update` unter der Sperrdatei: noch einmal geprüft wie in 1., mit eigenem Backup bei Modulen mit Datenbank, und erst fertig, wenn das Modul danach läuft und nicht neu startet. Beim ersten Fehler rollt das Update dieses Modul selbst zurück (siehe [Update](supervisor.md#update)); ein Modul mit Datenbank bleibt dann in „Restore ausstehend“. Alle weiteren Schritte werden übersprungen, schon erledigte bleiben auf der neuen Version.

`GET /v1/jobs` zeigt für `transport` `"module": ""` und die Schritte, ohne Meldungstexte und Pfade:

```json
{"id": "<32 hex>", "action": "transport", "module": "", "all": false, "purge": false, "state": "failed", "code": "start_timeout",
 "started_at": "…", "finished_at": "…",
 "steps": [{"module": "imkerei", "from": "2026.10.0", "to": "2026.11.0", "state": "failed", "code": "start_timeout"},
           {"module": "kasse", "from": "2026.10.1", "to": "2026.11.0", "state": "skipped", "code": ""}]}
```

`state` eines Schritts ist `pending`, `running`, `succeeded`, `failed` oder `skipped`, `code` nur bei `failed` gesetzt (dieselben Codes wie beim Auftrag); `from` ist `""`, bis die Vorprüfung die installierte Version gelesen hat. Scheitert das Backup, sind alle Schritte `skipped`, und der Code steht nur am Auftrag. Der Auftrag dauert höchstens `60 min + 15 min × Zahl der Updates`. Das Log des Supervisors nennt je Schritt Modul, Version und Code, nie Konfigurationswerte.

## Wer den Socket nutzen darf

`serve` holt unter Linux bei jeder Verbindung `SO_PEERCRED` (über `http.Server.ConnContext`) und lässt nur zwei Fälle zu: die eigene UID oder, mit `--socket-group`, die effektive GID gleich der Socket-Gruppe. Alles andere ergibt `403 peer_not_allowed`, auch für `GET`, und eine Log-Zeile mit UID und PID. Das schützt auch bei falsch gesetzten Dateirechten. Auf anderen Systemen bleiben `GET`-Anfragen offen, `POST` endet ohne `--allow-unverified-peer` mit `403 peer_unverified` (unter macOS bräuchte die Prüfung `golang.org/x/sys`). Danach muss die Anfrage an den Host `supervisor` gehen (der Kern ruft `http://supervisor/…`) und darf weder `X-Forwarded-Proto` noch `X-Forwarded-Host` tragen, sonst `403 not_for_supervisor`. Der Ingress des Kerns behält den Host des Besuchers und setzt beide Header immer: Eine Besucher-Anfrage, die ein übernommenes Relay per Symlink auf diesen Socket umlenkt, startet so nie einen Auftrag.

## Verwaltung im Kern

Die Oberfläche (**Verwaltung → Module**) nutzt diese Endpunkte des Kerns, alle mit dem Recht `core.modules.manage` (siehe [Rollen](rollen.md)):

| Endpunkt | Wirkung |
| --- | --- |
| `GET /api/v1/modules/catalog` | Katalog des Supervisors, nach Prüfung mit denselben Feldern wie `GET /v1/catalog` (siehe [Katalog](#katalog)) |
| `GET /api/v1/modules/jobs` | letzte Aufträge, mit `steps` bei `transport`; auch mit `core.transport.apply` allein, damit `vos stand apply` den Transport verfolgen kann |
| `POST /api/v1/modules/{id}/install` | Auftrag `install`, Body `{"version": "<YYYY.M.N>", "manifest_sha256": "<64 hex>", "publisher": "<herausgeber>"}` aus dem Katalog |
| `POST /api/v1/modules/{id}/update` | Auftrag `update`, Body wie bei `install`, dazu optional `"consent": [...]` (siehe [Update mit Zustimmung](#update-mit-zustimmung); in der Oberfläche der Knopf „Auf … aktualisieren“ der Modulübersicht) |

`install` und `update` nehmen zusätzlich optional `"address_consent": true`: das Häkchen, dass das Modul Anschriften von Mitgliedern lesen darf (`core.register.address`, siehe [Anschrift für Belege](datenschutz/rueckweg-mitglieder.md#anschrift-für-belege)). Nennt das Manifest des Katalogeintrags das Recht und hat das Modul noch keine Zustimmung (Katalog: `"address_consented": false`), antwortet der Kern ohne das Feld nach der Prüfung gegen den Katalog mit `409 consent_required` und startet keinen Auftrag. Mit dem Feld legt er, sobald der Supervisor den Auftrag angenommen hat, die Zeile in `module_address_consents` an und schreibt `module.address_consented`. Ein `install` einer Version ohne das Recht, ein erfolgreiches `update` auf eine solche und `remove` löschen die Zeile; ebenso das Entfernen des OIDC-Clients und das Scheitern des Auftrags, mit dem die Zustimmung kam (bis dahin steht dessen ID in `job_id`). Scheitert beim `install` das Speichern der Anmeldung, entsteht keine Zeile. „Einrichten“ in der Oberfläche ist ein `install` und zeigt das Häkchen ebenso. Beim Umzug und über die CLI entsteht keine Zustimmung.
| `POST /api/v1/modules/{id}/remove` | Auftrag `remove`, Body `{"purge": false}` oder `{"purge": true, "confirm": "<id>"}` |
| `POST /api/v1/modules/{id}/start` | Auftrag `start`, leerer Body (21e) |
| `POST /api/v1/modules/{id}/stop` | Auftrag `stop`, leerer Body (21e) |
| `POST /api/v1/modules/backups` | Auftrag `backup`, Body `{"module": "<id>"}` oder `{"all": true}` (21e) |
| `POST /api/v1/modules/{id}/role-hints` | vorgeschlagene Rollen des installierten Moduls übernehmen, siehe [Vorgeschlagene Rollen](#vorgeschlagene-rollen) |

`start`, `stop` und `backup` verhalten sich je nach Weg verschieden. Aus dem Browser gilt dasselbe wie bei `install` und `remove`: ohne frische Bestätigung `403 reauth_required`, sonst startet der Auftrag sofort. Die Modulübersicht zeigt dafür je verwaltetem Modul **Starten** oder **Anhalten** und **Sichern** sowie **Alle Module sichern** (siehe [Hilfe](hilfe/de/module.md#starten-anhalten)). Über `core.sock` eines Web-Terminals startet nie ein Auftrag: Der Kern legt eine Bestätigung an, die der Browser neben dem Terminal zeigt (siehe [Supervisor-Befehle in der Shell](terminal.md#supervisor-befehle-in-der-shell)).

### Vorgeschlagene Rollen

`GET /api/v1/modules/catalog` ergänzt je Eintrag mit Oberfläche (`ingress: true`) die `role_hints` des Supervisors um den Stand für die anfragende Person; ein Modul ohne Oberfläche registriert der Kern nicht, seine Rechte kann niemand vergeben, deshalb dort `[]`:

| Feld | Bedeutung |
| --- | --- |
| `state` | `create` (keine Rolle mit dieser Kennung), `extend` (Rolle gibt es, ihr fehlen Rechte) oder `present` (sie hat alle); `present` blendet die Oberfläche aus |
| `missing` | vorgeschlagene Rechte, die der Rolle fehlen (bei `create` alle) |
| `role_name`, `role_rights` | Name und Rechte der bestehenden Rolle (bei `create` `""` und `[]`); die Oberfläche schickt sie als `from_name`/`from_rights` zurück |
| `holders` | Zahl der direkt Zugewiesenen der bestehenden Rolle (`HolderCounts`), nie wer |
| `allowed`, `reason` | ob die Person den Vorschlag übernehmen darf; sonst `builtin` (eingebaute Rolle) oder `escalation` ([Regeln gegen Rechteausweitung](rollen.md#schutz-vor-rechteausweitung): Sie müsste alle Rechte der Rolle nach dem Übernehmen selbst haben) |

`POST /api/v1/modules/{id}/role-hints` übernimmt Vorschläge: Recht `core.modules.manage` und frische Bestätigung (`403 reauth_required`), Body höchstens 4 KiB, streng (`DisallowUnknownFields`):

```json
{"lang": "de", "apply": [{"role": "imkerei-lesen", "rights": ["imkerei.staende.lesen"]},
  {"role": "imker", "rights": ["imkerei.staende.lesen", "imkerei.staende.schreiben"],
   "from_name": "Imker", "from_rights": ["imkerei.staende.lesen"]}]}
```

`apply` hat 1–10 Einträge, jede Rolle einmal. `rights` (Pflicht) sind die vorgeschlagenen Rechte, die die Oberfläche gezeigt hat (`rights` des Katalogeintrags); weichen sie von denen des installierten Manifests ab, etwa weil jemand inzwischen ein Update abgeschlossen hat, antwortet der Kern `409 changed` und schreibt nichts. `from_name` und `from_rights` (die gesehene Rolle) stehen zusammen bei einer bestehenden Rolle und fehlen beim Anlegen. Name und Rechte kommen nie aus der Anfrage, sondern aus dem Manifest, das der Kern für das installierte Modul gespeichert hat (`ParseInstalled`): Anlegen mit `name[lang]`, Erweitern um die Vereinigung aus bestehenden und vorgeschlagenen Rechten, Name unverändert. Der Kern wendet alles mit `roles.ApplyDefinitionsFrom` in **einer** Transaktion an, mit der bestätigenden Person als Handelnder; Zuweisungen und eingebaute Rollen ändern sich nie. Antworten: `204`; `400 invalid_request` (Body) oder `400 unknown_role_hint` (Rolle nicht im installierten Manifest); `403 forbidden` (eine Rolle verletzt die Regeln gegen Rechteausweitung, dann ändert sich keine); `404 not_installed`; `409 changed` (eine Rolle oder ein Vorschlag ist nicht mehr so, wie die Oberfläche ihn zeigte, oder die Rolle gibt es inzwischen). Die Oberfläche ruft den Endpunkt erst, wenn der Auftrag `install` oder `update` mit `succeeded` endete; Fehler lassen das Modul installiert. Das [Prüfprotokoll](rollen.md#prüfprotokoll) zeigt `role.create` und `role.right_grant` mit `source=module_hint` und `module=<id>`.

**Backups:** `GET /api/v1/modules/backups[?module=<id>]` listet die Modul-Backups des Supervisors, mit denselben Rechten wie `GET /api/v1/modules` (`core.system.read` oder `core.modules.manage`, ohne frische Bestätigung). Antwort wie bei `GET /v1/backups`. Den Filter auf ein Modul setzt der Kern; eine ungültige ID ergibt `400 invalid_request`. Die Antwort des Supervisors prüft der Kern: Jeder Dateiname muss nach `backup.ParseFileName` ein Backup genau des genannten Moduls sein, die Größe ist mindestens 0, es gibt höchstens 200 Einträge; jeder Laufmarker hat eine gültige Modul-ID, eine Zeit, `result` `ok` ohne Code oder `failed` mit einem Code aus Kleinbuchstaben, Ziffern und `_` (höchstens 40 Zeichen), je Modul höchstens einen, höchstens 200. Sonst verwirft er die ganze Antwort (`503 supervisor_unavailable`). Andere Felder, etwa ein Pfad, gibt er nie weiter. Ohne `supervisor_socket` kommt `503 supervisor_off`. Weil der Endpunkt nur liest, schreibt er keinen Eintrag ins Prüfprotokoll, wie `GET /api/v1/modules`. Personenbezogene Daten kommen nicht vor: Die Dateinamen enthalten nur Modul-ID und Zeit.

Die `POST`-Endpunkte verlangen eine frische Bestätigung (`403 reauth_required`), dann prüft der Kern ID und `confirm` (`400 invalid_module`, `400 confirm_mismatch`). Bei `install` und `update` ist der Body streng: genau `version`, `manifest_sha256` und `publisher` (bei `update` dazu `consent`), unbekannte Felder oder ein anderes Format ergeben `400 invalid_request`; `publisher` muss `vereinos` oder ein Herausgeber-Name sein (gleiche Regel wie im Supervisor). Den Herausgeber gibt der Kern nur weiter, prüfen tut ihn der Supervisor gegen seinen Katalog. Vor `Prepare` und `Register` (also bevor ein OIDC-Client entsteht) holt der Kern das Manifest über `GET /v1/catalog/{id}`, rechnet den SHA-256 über genau diese Bytes und vergleicht Version und Hash mit dem Body; weicht eines ab, antwortet er `409 catalog_differs` und fragt den Supervisor nicht nach einem Auftrag. Der Client bekommt so nur die Rechte des Manifests, das die Administration gesehen hat. Der Supervisor prüft beim Anlegen und beim Update unter der Sperrdatei noch einmal. Die Antwort auf `install` hat zusätzlich `"sign_in_failed": true`, wenn der Kern die Anmeldung nicht speichern konnte (siehe unten). Ohne `supervisor_socket` antworten alle vier mit `503 supervisor_off`, antwortet der Supervisor nicht oder falsch, mit `503 supervisor_unavailable`; `409 busy`, `409 catalog_differs` und `404 not_in_catalog` reicht der Kern durch. Antworten des Supervisors prüft er wie oben: höchstens 256 KiB und 3 Sekunden, IDs als Modul-IDs, Rechte nach Muster, Zustände und Codes aus festen Listen.

**Prüfprotokoll:** Der Kern schreibt drei Einträge je Auftrag, alle mit Ziel `module/<id>`, ein Backup aller Module mit Ziel `modules/all`:

1. `module.install_requested`, `module.remove_requested`, `module.start_requested`, `module.stop_requested`, `module.backup_requested` bzw. `module.update_requested` (Akteur das Konto, Detail `via` = `web` oder `terminal`, bei `install` und `remove` `purge`, bei `backup` `all`, bei `install` und `update` `version`, `manifest_sha256` und `publisher`, bei `update` `consent` (sortiert, mit Komma getrennt, `""` ohne), mit dem Häkchen für Anschriften `address_consent` = `true`, über das Terminal `terminal` = ID der Sitzung aus `terminal.started`; nie die Befehlszeile), **bevor** er den Supervisor fragt. Lässt sich der Eintrag nicht schreiben, antwortet er `500 internal` und ruft den Supervisor gar nicht auf: Kein Auftrag läuft ohne Eintrag mit Akteur.
2. `module.job_started` (Akteur das Konto, Details `job`, `action`, bei `install` und `remove` `purge`, und `request` = Nummer des Eintrags aus 1.), sobald der Supervisor mit `202` angenommen hat. Scheitert nur dieser Eintrag, bleibt die Antwort `202` (der Auftrag läuft schon), der Fehler steht im Log.
3. `module.job_finished` (Akteur das Konto aus 1., Details `job`, `action`, bei `install` und `remove` `purge`, bei `backup` `all`, `result`, `code` und `reported_by` = `system`), sobald `GET /api/v1/modules/jobs` das Ergebnis zum ersten Mal sieht, genau einmal. Weil das Konto Akteur ist, findet die Auskunft nach Art. 15 DSGVO (`ListBySubject`) auch das Ende seines Auftrags; `reported_by` sagt, dass der Kern den Eintrag geschrieben hat und nicht das Konto.

Bei `update` kommt zwischen 1. und 2. `module.update_consented`, wenn `consent` nicht leer ist (siehe [Update mit Zustimmung](#update-mit-zustimmung)).

Ist ein `remove` mit `purge` erfolgreich beendet, schließt der Kern danach die offenen Löschungen dieses Moduls als `removed`, denn seine Daten sind weg. Ohne `purge` warten sie, bis das Modul wieder installiert ist (siehe [Löschung über Kern und Module](datenschutz/loeschung.md#ablauf)).

Steht ein `*_requested` ohne `module.job_started` im Protokoll, haben Kern oder Supervisor abgelehnt (`busy`, `not_in_catalog`, `catalog_differs`, `confirm_mismatch`) oder nicht rechtzeitig geantwortet (`supervisor_unavailable`). Im zweiten Fall kann er den Auftrag trotzdem angenommen haben; ob er lief, zeigen `GET /v1/jobs` und das Log des Supervisors, ein `job_finished` schreibt der Kern dafür nicht. Welche Aufträge offen sind, hält der Kern nur im Arbeitsspeicher; nach einem Neustart des Kerns fehlt also nur `module.job_finished`.

Ab dem Aufruf des Supervisors hängt nichts mehr an der Anfrage des Browsers: Schließt jemand den Tab, während der Supervisor den Auftrag annimmt, schreibt der Kern trotzdem `module.job_started`, speichert bzw. löscht Anmeldung und Adresse und merkt sich den Auftrag für `module.job_finished`. Die Grenze von 3 Sekunden für die Antwort des Supervisors bleibt.

**Adresse, Anmeldung und Upstream.** Für ein Modul mit `ingress` (und einen Hostnamen in `public_url`) richtet der Kern bei `install` alles selbst ein, ohne Neustart:

1. Nach `module.install_requested` holt er das Manifest über `GET /v1/catalog/{id}`, prüft es und vergleicht Version und `manifest_sha256` mit dem Body (sonst `409 catalog_differs`, ohne Adresse und Client).
2. Er legt die Adresse `<id>-<zufall>` an, falls es noch keine gibt, und erzeugt ein neues Client-Secret.
3. Er startet den Auftrag mit `module_url`, `issuer` (= `public_url`) und `client_secret`.
4. Erst nach `202` speichert er in **einer** Transaktion den OIDC-Client mit diesem Secret (Redirect-URI `<module_url>/callback`) und den Upstream `unix:<Ordner von supervisor_socket>/ingress/<id>/http.sock` (Einträge `oidc.client_set` und `ingress.set`, Akteur das Konto) und lädt dann Ingress, Rechte-Katalog und Übersicht neu. So bekommt ein Client nie ein neues Secret, ohne dass das laufende Modul es auch bekommt. Bei `busy` und jedem anderen Fehler vor `202` löscht er die eben angelegte Adresse wieder, ein vorhandenes Secret bleibt.

Den Upstream leitet der Kern selbst ab (Modul-ID nach dem Manifest-Muster, Pfad höchstens 103 Byte), nie aus einer Antwort des Supervisors: Ein falscher Pfad kann so nicht auf `supervisor.sock` zeigen. Weil das Relay in seinen Ordner schreiben darf, prüft der Kern vor jeder Verbindung, dass am Pfad ein Socket liegt und kein Symlink (Restrisiko: ein übernommenes Relay könnte zwischen Prüfung und Verbindung tauschen). **Teilzustände:** Scheitert die Transaktion nach `202`, bleibt die Antwort `202` mit `sign_in_failed: true`, der Fehler steht im Log, und die Adresse wird wieder gelöscht. Ein erneutes `install` (gleiche Version) startet das Modul mit neuem Secret neu und richtet alles ein; dafür hat die Karte den Knopf „Einrichten“. Meldet `GET /api/v1/modules/jobs` eine fehlgeschlagene Installation, entfernt der Kern Client und Adresse (`oidc.client_remove`, Akteur das Konto, das den Auftrag gestartet hat, Details `job` und `reported_by` = `system`) und lädt neu, wenn der Supervisor das Modul nicht als installiert führt oder der Auftrag ein neues Secret mitbrachte. Im zweiten Fall (etwa „Einrichten“ mit `update_not_supported` oder `start_timeout`) weiß der Kern nicht, ob das weiterlaufende Modul das neue Secret bekommen hat; er behält keinen Client, dessen Secret dem Modul fehlen kann. Die Karte zeigt dann wieder „Anmeldung nicht eingerichtet“ mit „Einrichten“. Sieht niemand das Ergebnis, bleiben die Einträge bis zum nächsten `install` oder `remove` des Moduls; beide räumen auf. Nimmt der Supervisor einen neuen Auftrag für dasselbe Modul an, gilt jeder ältere offene Auftrag des Moduls als abgelöst: Der Supervisor führt nur einen Auftrag aus, der alte ist also schon zu Ende. Für ihn schreibt der Kern weiter `module.job_finished`, räumt aber nicht mehr auf, denn das nähme dem neuen Auftrag Client und Adresse. Ein Auftrag für ein anderes Modul löst nichts ab. Restrisiko: Hat eine Anfrage das Ende des alten Auftrags gerade schon übernommen, während der neue startet, kann sie noch aufräumen; die Anmeldung fehlt dann, und „Einrichten“ behebt das. „Einrichten“ zeigt die Karte nur für Module, deren Katalogeintrag `ingress` hat, denn nur für sie richtet `install` etwas ein; bei den anderen verweist sie auf die Hilfe zur Anmeldung.

Bei `remove` löscht der Kern nach `202` den Client (mit Upstream, Codes, Tokens und Adresse, Eintrag `oidc.client_remove`, Akteur das Konto) und lädt neu: Die Adresse antwortet sofort mit `404`, und eine neue Installation bekommt eine neue Adresse.

### Update mit Zustimmung

Ändert eine neue Version eines Moduls Rechte (`permissions`), `provides`, `egress`, `ingress` (Port, Pfad) oder `image`, stimmt die Administration im selben Aufruf von `POST /api/v1/modules/{id}/update` zu: `{"version": "…", "manifest_sha256": "…", "publisher": "…", "consent": ["permissions", …]}`. Erlaubt sind `image`, `ingress`, `permissions`, `provides` und `egress`, jedes höchstens einmal; fehlt `consent`, gilt `[]`. Ein unbekannter Wert oder ein doppelter ergibt `400 invalid_request`, `database` gleich `409 update_unsupported`, beides ohne Eintrag im Prüfprotokoll und ohne Auftrag. Es bleibt bei `core.modules.manage` mit frischer Bestätigung. Eine gespeicherte Zustimmung, die später ohne Bestätigung einen Auftrag auslöst, gibt es nicht. Vorbild sind YunoHost (neue Berechtigungen erst nach erfolgreichem Upgrade) und der Home-Assistant-Supervisor (geänderte Rechte vor dem Update zeigen).

Reihenfolge im Kern:

1. `module.update_requested` mit Detail `consent`.
2. Bindung prüfen wie bei `install`: Manifest über `GET /v1/catalog/{id}`, Version und SHA-256 der Bytes (sonst `409 catalog_differs`, ohne Zeile und ohne Zustimmung im Protokoll). Führt der Supervisor das Modul laut `GET /v1/modules` nicht, antwortet der Kern `409 not_installed`; läuft es schon in dieser Version, `409 not_newer`; beides ebenso ohne Zeile; ohne Antwort des Supervisors `503 supervisor_unavailable`. Ein Update muss die Version wechseln, sonst ließe sich ein unbekannter Auftrag (siehe Abgleich) nicht an der Version erkennen.
3. Hat das Modul schon eine Zeile in `module_update_consents`, gleicht der Kern sie zuerst ab (siehe unten). Bleibt sie stehen, antwortet er `409 busy`.
4. Er speichert die Zeile: Modul, Version, die installierte Version (`from_version`), `manifest_sha256`, **die geprüften Manifest-Bytes**, die Änderungen, das Konto und den Zeitpunkt. Jedes Update des Kerns bekommt eine Zeile, auch eines ohne Zustimmung; so ziehen Version und Name im gespeicherten Manifest des Clients mit. Ist `consent` nicht leer, folgt `module.update_consented` (Akteur das Konto, Ziel `module/<id>`, Details `via`, `version`, `manifest_sha256`, `changes`). Scheitert eines davon, antwortet er `500 internal`, und es gibt keinen Auftrag.
5. Auftrag `update` mit `consent` beim Supervisor. Lehnt er ab, löscht der Kern die Zeile; sonst trägt er die `job_id` ein und schreibt `module.job_started`. Von 3. bis zum Eintragen der `job_id` gleicht der Kern keine Zeile ab.

Nimmt der Supervisor ein `install` oder `remove` desselben Moduls an, löscht der Kern dessen Zeile: Das früher zugestimmte Manifest überschreibt nie das eines neu installierten Moduls.

Der Supervisor prüft unter der Sperrdatei noch einmal Version, Hash und die Menge der Änderungen gegen die gespeicherte `module.json` (siehe [Update](supervisor.md#update), Schritt 3).

**Abgleich** (`settleUpdates`): bei `GET /api/v1/modules/jobs` (nach `module.job_finished`), einmal beim Start des Kerns und vor einem neuen Update desselben Moduls. Je Zeile:

- Auftrag `succeeded`, oder der Auftrag ist dem Supervisor unbekannt (etwa nach seinem Neustart, nach mehr als 10 neueren Aufträgen oder ohne eingetragene `job_id`) und das Modul läuft in der Version der Zeile, die nicht `from_version` ist (eine Zeile mit leerem `from_version` gilt so nie als erfolgreich), ohne offenes Update: Der Kern übernimmt die gespeicherten Manifest-Bytes für den OIDC-Client (`oidc.SetManifestTx`: nur das Manifest, Secret und Redirect-URIs bleiben; dieselben Prüfungen wie beim Einrichten, auch dass kein anderer Client einen Zähler aus `provides.counters` hat; Eintrag `oidc.client_set` mit dem Konto als Akteur) und lädt die Module neu. Danach ist die Zeile weg. Ein Modul ohne Client (ohne Oberfläche) ist kein Fehler; der Upstream bleibt, `ingress.path` gilt über das Manifest. Scheitert die Übernahme, bleibt die Zeile, und der nächste Abgleich versucht es erneut. Das Log nennt Modul, Version, Hash und Fehler einmal je Zeile als Fehler (bis zum Neustart des Kerns), die Wiederholungen nur auf Stufe Debug; sonst schriebe jede Abfrage der Aufträge denselben Fehler.
- Auftrag `failed`: Die Zeile geht, die Rechte bleiben unverändert, auch wenn das Modul inzwischen in der Version der Zeile läuft.
- Sonst wartet die Zeile; nach 7 Tagen geht sie ohne Übernahme (Log mit Modul und Version).

Ein Rollback heißt im Kern also immer: nichts übernehmen. Neue Rechte bekommt ein Modul erst **nach** dem erfolgreichen Update, nie hat die alte Version schon die neuen. Entzieht eine neue Version Rechte, hat sie bis zum Abgleich (spätestens beim nächsten Blick auf die Aufträge) noch die alten; das sind höchstens die Rechte, die die vorige Version schon hatte.

**Nicht möglich** (`update_unsupported`): eine andere `database` (bräuchte eine Migration der Daten) und eine Oberfläche, die hinzukommt oder wegfällt (bräuchte `Prepare` mit neuem Secret bzw. das Entfernen des Clients). Solche Versionen bleiben bis zu einer späteren Stufe abgelehnt. Der Terminal-Befehl `vos-supervisor update` gibt nie eine Zustimmung mit.

**Neu laden** (`reloadModules`): Der Kern liest Ingress-Einträge und OIDC-Clients, baut Rechte-Katalog, Routen, Topbar und Adressen vollständig neu und tauscht erst dann: zuerst den Rechte-Katalog, dann einen gemeinsamen Schnappschuss für Proxy, Topbar, Kacheln, Kalender, Benachrichtigungen und `GET /api/v1/modules`. Schlägt etwas fehl, bleibt der alte Stand. Unveränderte Module behalten Verbindungen und Circuit-Breaker; bei entfernten werden die freien Verbindungen geschlossen, laufende Anfragen laufen zu Ende. Änderungen über `vos-core oidc-client set` und `vos-core ingress set` brauchen weiter einen Neustart.

### Rückbau

`POST /api/v1/modules/{id}/rollback` (Recht `core.modules.manage`, frisch bestätigte Sitzung, sonst `403 reauth_required`) nimmt genau `{"version": "…"}`: die Version aus `rollback.version` der Übersicht. Unbekannte Felder, ein zweites JSON-Objekt oder eine ungültige Version ergeben `400 invalid_request`. Reihenfolge im Kern:

1. Supervisor fragen (`GET /v1/modules`): Fehlt das Modul, `409 not_installed`; ohne `rollback` `409 no_rollback`; nennt `rollback` eine andere Version, `409 rollback_differs` (Log mit beiden Versionen). Dabei schreibt der Kern nichts ins Prüfprotokoll.
2. `module.rollback_requested` (Akteur das Konto, Ziel `module/<id>`, Details `via`, `version`, `kind`, `with_data`).
3. Manifest der alten Version über `GET /v1/modules/{id}/previous`; nennt es eine andere Version oder antwortet der Supervisor nicht, `503`, bei `404` `409 no_rollback`. Dann gleicht der Kern eine wartende Zeile des Moduls in `module_update_consents` erst ab. Bleibt eine, deren Auftrag der Supervisor noch kennt (er läuft, oder sein Ende ist noch nicht übernommen), oder kann er die Aufträge nicht lesen, antwortet er `409 busy`: Die Zeile eines laufenden Updates geht nie verloren. Kennt der Supervisor ihren Auftrag nicht mehr (Update abgebrochen), ersetzt der Kern sie durch eine neue mit diesem Manifest, `from_version` (die laufende Version) und bei `with_data` `erase_since` (Beginn des Updates, Spalte aus Migration 0055).
4. Auftrag `rollback` beim Supervisor wie bei `update` (Zeile löschen, wenn er ablehnt; sonst `job_id` und `module.job_started`).

Der **Abgleich** behandelt die Zeile wie die eines Updates: Läuft das Modul danach in der alten Version, übernimmt der Kern deren Manifest für den OIDC-Client, und das Modul hat wieder genau die Rechte von vorher. Eine Zustimmung zu Anschriften fragt der Rückbau nicht ab; hatte die alte Version keine, bekommt das Modul keine Anschriften. Steht `erase_since` in der Zeile, reiht der Kern vorher in einer Transaktion alle Löschungen von Mitgliedern und Konten seit diesem Zeitpunkt aus dem Prüfprotokoll (`member.erase`, `account.delete`) als Wiederholungen nur für `module/<id>` ein (`erasure.QueueReplaysTx`, wie nach einem Restore) und löscht `erase_since`; dann führt er sie sofort aus, im Hintergrund mit einem Zeitlimit von 10 Minuten und außerhalb der Sperre des Abgleichs. Scheitert das Einreihen, bleibt die Zeile und der nächste Abgleich versucht es erneut; scheitert erst das Ausführen, holt der normale Lauf der Wiederholungen es nach. So wird nichts doppelt eingereiht.

**Prüfen von Hand:** `vos-supervisor serve --socket /tmp/vs/s.sock --dir ./.supervisor --catalog modules --no-pull --allow-rootful` (Ordner `/tmp/vs` mit `0700`; außerhalb von Linux zusätzlich `--allow-unverified-peer`), Kern mit `VOS_SUPERVISOR_SOCKET=/tmp/vs/s.sock` starten. Auf der Seite **Verwaltung → Module** ein Modul hinzufügen; es zeigt „läuft“ und den Verbrauch, nach `vos-supervisor stop <id>` und „Aktualisieren“ (spätestens nach 10 Sekunden) „angehalten“. Mit `curl --unix-socket /tmp/vs/s.sock http://supervisor/v1/jobs` lassen sich die Antworten direkt ansehen; ein anderer Host als `supervisor` ergibt `403`.
