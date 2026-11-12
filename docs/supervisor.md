# Supervisor `vos-supervisor`

Der Supervisor betreibt Module als Container. Er ist ein eigenes Programm neben dem Kern und das einzige in VereinOS, das mit Docker spricht (siehe [Architektur](architektur.md), Abschnitt 2). Der Kern kennt Docker nicht und läuft auch ohne Supervisor.

In dieser Stufe kann der Supervisor ein Modul aus seinem Manifest (`module.json`) **installieren und starten** und seine Oberfläche über ein [Relay](#relay) an einem Unix-Socket erreichbar machen, die installierten Module **auflisten**, dem Kern ihren Zustand und Verbrauch über einen Unix-Socket **melden** (siehe [Schnittstelle für den Kern](#schnittstelle-für-den-kern)) und ein Modul **anhalten, wieder starten und entfernen** – wahlweise mit seinen Daten. Über denselben Socket installiert und entfernt er im Auftrag des Kerns Module aus dem [Katalog](#katalog), den das Paket mitbringt; so geht das auch in der Oberfläche. Ein Modul mit `database: "postgres"` bekommt dabei eine eigene PostgreSQL-Instanz (siehe [PostgreSQL je Modul](#postgresql-je-modul)). Deren Datenbank, bei `database: "sqlite"` das Datenvolume, kann der Supervisor verschlüsselt **sichern und wiederherstellen** (siehe [Backup](#backup)). Ein installiertes Modul bringt `update` auf die Version des Katalogs, mit verschlüsseltem Backup vorher und Rückweg bei Fehlern (siehe [Update](#update)); die Images der Katalog-Module sind dabei auf einen Digest aus dem signierten Paket festgelegt. Neue Modul-Versionen kommen auch ohne neues Paket, über einen [signierten Katalog](#signierter-katalog) des Maintainers. Die Administration startet Updates auch in der Oberfläche (Modulübersicht, Knopf „Auf … aktualisieren“, mit Vergleich alt → neu und Zustimmung); Signaturen an den Images selbst folgen.

## Befehle

```sh
vos-supervisor install --manifest modules/<id>/module.json [--digest sha256:…] [--no-pull] [--allow-rootful]
                       [--ingress-dir <ordner>] [--dev-relay-port <port>] [--relay-binary <datei>] [--dir <ordner>]
vos-supervisor install --catalog-id <id> [--publisher <name>] [--catalog <ordner>] [--signers <datei>] [--publisher-signers <datei>]
                       [--no-pull] [--allow-rootful] [--ingress-dir <ordner>] [--dir <ordner>]
vos-supervisor update <id> [--catalog <ordner>] [--signers <datei>] [--publisher-signers <datei>] [--no-pull] [--allow-rootful]
                      [--recipients <datei>] [--out-dir <ordner>] [--dir <ordner>]
vos-supervisor update <id> --rollback [--dir <ordner>]
vos-supervisor list [--dir <ordner>]
vos-supervisor serve --socket <pfad> [--socket-group <gruppe>] [--dir <ordner>] [--catalog <ordner>] [--signers <datei>]
                     [--publisher-signers <datei>] [--no-pull] [--allow-rootful] [--allow-unverified-peer]
                     [--dev-relay-ports <basis>] [--relay-binary <datei>]
vos-supervisor stop <id> [--dir <ordner>]
vos-supervisor start <id> [--dir <ordner>]
vos-supervisor remove <id> [--purge] [--yes] [--ingress-dir <ordner>] [--dir <ordner>]
vos-supervisor catalog import <datei> [--signers <datei>] [--publisher-signers <datei>] [--dir <ordner>]
vos-supervisor catalog show [<herausgeber>] [--signers <datei>] [--publisher-signers <datei>] [--dir <ordner>]
vos-supervisor backup create <id>|--all [--out-dir <ordner>] [--keep-days N] [--recipients <datei>] [--dir <ordner>]
vos-supervisor backup verify <datei> [--identity <datei>|-]
vos-supervisor backup restore <datei> --identity <datei>|- [--yes] [--out-dir <ordner>] [--recipients <datei>] [--dir <ordner>]
vos-supervisor compose refresh <id>|--all [--dir <ordner>]
vos-supervisor relay --listen <socket>|--listen-tcp <adresse> --to <host>:<port>
                     [--core-listen <adresse> --core-to <socket>|--core-to-tcp <host>:<port>]   # intern: läuft im Relay-Container
vos-supervisor terminal-agent                                                                   # intern: läuft im Terminal-Container
```

`vos-supervisor version` (oder `--version`) gibt die Version aus, Exit-Code 0.

| Option | Wirkung |
| --- | --- |
| `--manifest` | Pfad des Manifests; bei `install` Pflicht, außer mit `--catalog-id`. Es wird wie bei `vos module validate` geprüft. |
| `--catalog-id <id>` | nur `install`, statt `--manifest`: das Modul `<id>` aus dem [Katalog](#katalog), gezogen über den Digest aus seiner `image.json` (sonst `not_pinned`, außer mit `--no-pull`). Mit `--digest` Exit-Code 2. |
| `--publisher <name>` | nur `install --catalog-id`: Herausgeber des Moduls. Pflicht für ein Modul aus dem [Katalog eines Dritten](#kataloge-dritter); fehlt die Option dort oder nennt sie einen anderen Herausgeber, Exit-Code 2 mit dem Herausgeber des Eintrags. |
| `--digest sha256:…` | nur `install --manifest`: erwarteter Image-Digest. Weicht das gezogene Image ab, bricht `install` ab (`digest_mismatch`). |
| `--no-pull` | kein `docker pull`; das Image `<image>:<version>` muss lokal vorhanden sein (Entwicklung). Bei `serve` gilt es für jeden Auftrag. |
| `--allow-rootful` | erlaubt einen Docker-Daemon, der als root läuft, mit Warnung. **Nur für die Entwicklung**, etwa mit Docker Desktop. Bei `serve` gilt es für jeden Auftrag. |
| `--purge` | nur `remove`: auch die Daten des Moduls löschen, unwiederbringlich. |
| `--yes` | nur `remove --purge` und `backup restore`: ohne Sicherheitsabfrage. |
| `--out-dir`, `--keep-days`, `--recipients`, `--identity`, `--all` | nur `backup`, siehe [Backup](#backup); `--out-dir` und `--recipients` auch bei `update` für das Vorher-Backup, `--all` auch bei `compose refresh`. |
| `--rollback` | nur `update`: ein abgebrochenes Update zurücknehmen, siehe [Update](#update). |
| `--socket` | nur `serve`: absoluter Pfad des Unix-Sockets, höchstens 103 Byte. |
| `--socket-group` | nur `serve`: Gruppe des Sockets, in der Regel die Gruppe, unter der `vos-core` läuft; Name oder numerische Gruppen-ID. |
| `--catalog` | `serve`, `install --catalog-id` und `update`: Ordner des [Katalogs](#katalog), Standard `/usr/share/vereinos/catalog`; in der Entwicklung `--catalog modules` (dort gibt es keine `image.json`, also nur mit `--no-pull` und lokal gebauten Images). |
| `--signers <datei>` | `serve`, `install --catalog-id`, `update` und `catalog`: Vertrauensanker des [signierten Katalogs](#signierter-katalog), Standard `/usr/share/vereinos/allowed_signers` aus dem Paket; für Tests und Entwicklung. |
| `--publisher-signers <datei>` | `serve`, `install --catalog-id`, `update` und `catalog`: Vertrauensanker der [Kataloge Dritter](#kataloge-dritter), Standard `/etc/vereinos/allowed_signers`; für Tests und Entwicklung. Der Auftrag `transport` nutzt den von `serve`. |
| `--allow-unverified-peer` | nur `serve` und nur außerhalb von Linux: nimmt Aufträge an, obwohl das System den verbundenen Prozess nicht nennt (siehe [Wer den Socket nutzen darf](#wer-den-socket-nutzen-darf)). **Nur für die Entwicklung**, mit Warnung; unter Linux Exit-Code 2. |
| `--ingress-dir` | nur `install` und `remove`: Ordner der Relay-Sockets (`<ingress_dir>`, siehe [Relay](#relay)), Standard `/run/vereinos-supervisor/ingress`. Sein Elternordner muss existieren. Bei `serve` liegt er immer neben dem Socket. |
| `--dev-relay-ports <basis>` | nur `serve`, nur mit `--allow-rootful`, **nur für die Entwicklung** mit Docker Desktop: Die Relays sprechen TCP statt Unix-Sockets; der Kern vergibt je Modul `<basis>+2k` (`k` < 100). `<basis>` von 1024 bis 65336, sonst Exit-Code 2. Siehe [Relay über TCP](#module-mit-oberfläche-relay-über-tcp). |
| `--dev-relay-port <port>` | nur `install`, nur mit `--allow-rootful`, nur für die Entwicklung: dasselbe für ein Modul mit `ingress` auf der Kommandozeile, Port 1024 bis 65534. Bei einem Modul ohne `ingress` Exit-Code 2. |
| `--relay-binary <datei>` | nur `install` und `serve`, nur mit `--allow-rootful`, nur für die Entwicklung: Das Relay-Image kommt aus dieser statischen Linux-Datei statt aus dem eigenen Programm (unter Windows ist `vos-supervisor.exe` kein Linux-Programm). Geprüft wie das eigene Programm (ELF ohne `PT_INTERP`), sofort beim Start; sonst Exit-Code 2 mit dem Hinweis `GOOS=linux CGO_ENABLED=0 go build`. |
| `--dir` | Zustandsordner, sonst `VOS_SUPERVISOR_DIR`, sonst `/var/lib/vereinos-supervisor`. |

`install` geht so vor:

1. Manifest prüfen. Bei `database: "postgres"` muss die Modul-ID einen brauchbaren Namen für Rolle und Datenbank ergeben (siehe unten) und darf nicht `db` sein (so heißt schon der Datenbankdienst), sonst Exit-Code 2. `image` muss ein Repository-Name nach der Docker-Grammatik sein (z. B. `codeberg.org/oerm/vereinos-imkerei`, klein geschrieben, ohne Tag und Digest; der Tag ist immer die `version`). Das prüft schon `vos module validate`. Der Supervisor übergibt den Namen außerdem hinter `--` an `docker pull` und `docker image inspect`. Hat das Modul eine Oberfläche (`ingress`), muss das eigene Programm statisch gebunden sein (ELF ohne `PT_INTERP`), denn es läuft auch als [Relay](#relay); sonst Exit-Code 2 mit dem Hinweis `CGO_ENABLED=0`.
2. Zustandsordner prüfen (siehe unten, bei `postgres` und mit Anmeldung auch `secrets/` und `secrets/<id>`) und Sperrdatei `<dir>/lock` anlegen. Bei `ingress` `<ingress_dir>` und `<ingress_dir>/<id>` anlegen bzw. prüfen (siehe [Relay](#relay)); mit `--dev-relay-port` nicht, das Relay über TCP braucht keinen Ordner.
3. Ist das Modul schon installiert, muss die Version gleich sein; dann wird es einfach erneut gestartet. Eine andere Version wäre ein Update, das `install` nicht macht: Abbruch mit Exit-Code 2 (`update_not_supported`) und dem Hinweis auf `vos-supervisor update <id>`. Steht ein Update noch aus (`modules/<id>/update.json`), Exit-Code 2 mit dem Hinweis auf `update <id> --rollback` bzw. bei „Restore ausstehend“ auf den Restore-Befehl. Ist es nicht installiert, hat aber ein früheres `remove` ohne `--purge` seine Daten behalten, muss der Herausgeber in `secrets/<id>/publisher` dem der Installation entsprechen (ohne `--publisher`: `vereinos`); sonst Exit-Code 2 mit dem Hinweis auf `remove <id> --purge`. Behaltene Daten ohne Markierung (vor 20b-iii-a) zählen als `vereinos` (siehe [Kataloge Dritter](#kataloge-dritter)).
4. `docker info`: Der Daemon muss rootless laufen, sonst Abbruch (außer mit `--allow-rootful`). Fehlt `docker` oder antwortet der Daemon nicht, endet `install` mit Exit-Code 1 und dem Hinweis, Docker und `DOCKER_HOST` zu prüfen.
5. `docker pull <image>:<version>` (außer mit `--no-pull`), dann `docker image inspect`: Der Repo-Digest legt das Image fest. Hat das Image keinen Repo-Digest (nur lokal gebaut), gilt die Image-ID. Mit `--digest` muss er übereinstimmen, sonst Exit-Code 2 (`digest_mismatch`). Ein Modul aus dem Katalog (`--catalog-id`, Auftrag von `serve`) mit `image.json` wird nie über den Tag gezogen, sondern als `docker pull <image>@<digest>`; danach muss `docker image inspect` genau diesen Repo-Digest nennen, sonst `digest_mismatch`, und Compose startet nicht. Ohne `image.json` endet ein Katalog-Install mit `not_pinned` (Exit-Code 2), außer mit `--no-pull`. Bei einer erneuten Installation muss der Digest dem gespeicherten entsprechen: Ein verschobener Tag gilt als Update und wird abgelehnt.
6. Netze und Volumes prüfen, die `compose.json` nennt (siehe [Namen](#namen), über TCP auch `vos-relay-<id>`): Gibt es eines davon schon, muss es das Label `com.docker.compose.project=vos-<id>` tragen, also von Compose für genau dieses Modul angelegt sein. Sonst endet `install` mit Exit-Code 2, ohne etwas zu schreiben oder zu starten, und nennt das Objekt. Compose selbst würde ein fremdes Netz nur mit einer Warnung übernehmen.
7. Nur bei `postgres`: das gepinnte PostgreSQL-Image per Digest ziehen (mit `--no-pull` muss es lokal vorhanden sein), die Zugangsdaten beim ersten Mal erzeugen und das Init-Skript schreiben (siehe [PostgreSQL je Modul](#postgresql-je-modul)).
8. Nur bei `ingress`: das Relay-Image `vos-relay:<12 Hex-Zeichen des SHA-256>` aus dem eigenen Programm importieren, falls es fehlt (siehe [Relay](#relay)). Kommt der Auftrag mit Anmeldung vom Kern, das Client-Secret nach `secrets/<id>/oidc_client_secret` schreiben (`0644` im `0700`-Ordner wie `db_password`); ohne Anmeldung (Kommandozeile) ein altes Secret löschen.
9. `compose.json` schreiben und `docker compose -p vos-<id> -f <dir>/modules/<id>/compose.json up -d --no-build` ausführen.
10. Höchstens 30 Sekunden warten, bis der Container läuft (bei `postgres` auch der Container `db`, und zwar `healthy`, bei `ingress` auch `vos_relay`). Sonst endet `install` mit Exit-Code 1 und nennt den Befehl `docker compose … logs`. Die Logs des Moduls gibt der Supervisor selbst nicht aus.
11. `state.json` schreiben, `secrets/<id>/publisher` löschen (ab jetzt bindet `state.json`) und auf stdout `Module <id> <version> is running.` ausgeben. Hat das Modul eine Oberfläche und kam die Anmeldung nicht vom Kern (Kommandozeile), folgt der Hinweis auf `vos-core oidc-client set --manifest … --redirect-uri /callback` und `vos-core ingress set <id> --upstream unix:<ingress_dir>/<id>/http.sock` (über TCP `--upstream http://127.0.0.1:<port>`) (siehe [Anmeldung für Module](module-anmeldung.md)). Über die Oberfläche richtet der Kern beides selbst ein (siehe [Verwaltung im Kern](#verwaltung-im-kern)).

`list` zeigt je installiertem Modul ID, Version, Image-Digest und den Containerzustand aus `docker compose ps` (`running`, `exited`, `restarting`, …; `not created`, wenn es keinen Container gibt; `unknown` mit Exit-Code 1, wenn Docker nicht antwortet). Bei einem Modul mit `postgres` steht dort der Zustand des Moduls; läuft `db` nicht, folgt `(db: <zustand>)`, etwa `running (db: exited)`, läuft es, ist aber (noch) nicht `healthy`, auch das, etwa `running (db: running, starting)`.

### Anhalten und wieder starten

`stop <id>` führt `docker compose -p vos-<id> -f <dir>/modules/<id>/compose.json stop` aus und gibt `Module <id> is stopped.` aus. Container, Netz, Volume und Zustand bleiben; `list` zeigt `exited`. Wegen `restart: unless-stopped` bleibt das Modul auch nach einem Neustart des Docker-Daemons aus. Eine liegengebliebene Markierung `backup-tmp/stopped-<id>` eines hart abgebrochenen Backups löscht `stop`, damit kein späterer Lauf das Modul wieder startet.

`start <id>` legt bei einem Modul mit Relay erst dessen Socket-Ordner wieder an (siehe [Relay](#relay)) und startet es dann mit der gespeicherten `compose.json` wieder (`up -d --no-build`), wartet wie `install` höchstens 30 Sekunden, bis der Container läuft, und gibt `Module <id> <version> is running.` aus. Weil `start` nur die schon gehärtete `compose.json` nutzt und kein neues Image zieht, prüfen `stop` und `start` nicht auf rootless Docker.

Bei einem Modul mit `postgres` gelten `stop` und `start` für beide Dienste, Modul und `db`; `start` wartet auch, bis `db` `healthy` ist (Compose startet das Modul ohnehin erst danach).

Beide brauchen ein installiertes Modul (`state.json`), sonst Exit-Code 2 „module <id> is not installed (installed modules: vos-supervisor list)“. Solange ein Update aussteht (`modules/<id>/update.json`), lehnt `start` mit Exit-Code 2 ab und nennt `vos-supervisor update <id> --rollback` bzw. bei „Restore ausstehend“ den Restore-Befehl (siehe [Update](#update)).

### Update

`update <id>` bringt ein installiertes Modul auf die Version, die der [Katalog](#katalog) mitbringt. Vorbild ist `app upgrade` von YunoHost: erst ein Backup, dann die neue Version, bei einem Fehler automatisch zurück auf den Stand davor. Das verschlüsselte Backup spielt der Supervisor aber nie selbst ein, denn die Identität liegt nie auf dem Server. Für den Rückweg legt er deshalb zusätzlich einen lokalen **Schnappschuss** der Daten an (siehe unten).

1. Sperrdatei nehmen. Das Modul muss installiert sein und im Katalog stehen, sonst Exit-Code 2. Ohne `image.json` im Katalog endet `update` mit `not_pinned` (Exit-Code 2), außer mit `--no-pull` (Entwicklung).
2. Versionen numerisch vergleichen (`YYYY.M.N`). Eine ältere Version: Exit-Code 2.
3. Das neue Manifest mit der gespeicherten `module.json` vergleichen, auch bei gleicher Version. Eine andere `database` oder eine Oberfläche (`ingress`), die hinzukommt oder wegfällt, kann kein Update ändern: Exit-Code 2 bzw. Code `update_unsupported`, auch mit Zustimmung. Andere `permissions` (Reihenfolge egal), `ingress` (Port, Pfad), `egress`, `provides` oder `image` brauchen die Zustimmung der Administration; die gibt nur der Kern über den Socket mit (siehe [Update mit Zustimmung](#update-mit-zustimmung)). Auf der Kommandozeile darf das Manifest deshalb nur `name` und `resources` ändern, sonst Exit-Code 2 mit „needs the consent of the administration, which only the core asks for“; die installierte Version bleibt, wie sie ist. Vorher noch: Bietet der Katalog die installierte Version mit einer anderen `module.json` an (andere Bytes), endet `update` mit Exit-Code 2 bzw. Code `not_newer`, denn ein Update braucht eine neue Version. Danach: gleiche Version und gleicher Digest: `Module <id> <version> is up to date.`, Exit-Code 0. Gleiche Version mit anderem Digest: Exit-Code 2.
4. Bei `postgres` und `sqlite` die Empfängerdatei lesen (`--recipients`, Standard `/etc/vereinos/backup-recipients.txt`) und den Zielordner prüfen (`--out-dir`, sonst `VOS_BACKUP_DIR`, sonst `/var/backups/vereinos/modules`); fehlt die Datei, Exit-Code 2 mit dem Hinweis auf `vos-core backup keygen`. Ein Update ohne Backup gibt es nicht. Bis hierher hat `update` weder Docker gefragt noch etwas geändert.
5. `docker info` muss rootless melden (sonst Exit-Code 2, außer mit `--allow-rootful`). Dann `docker pull <image>@<digest>` und der Digest-Vergleich wie bei `install` (`digest_mismatch`), bevor das Modul angefasst wird.
6. **Vorher-Backup** wie `backup create`, aber ohne Rotation: bei `postgres` `pg_dump` im laufenden `db`, bei `sqlite` das Datenvolume. Die Datei liegt im normalen Zielordner und läuft dort mit der nächtlichen Rotation aus (14 Tage, die 3 neuesten bleiben). Ausgabe `Backup before the update: <datei>`. Module ohne Datenbank brauchen weder Backup noch Schnappschuss. Vorher räumt `update` einen verwaisten Schnappschuss des Moduls auf (siehe unten).
7. **Schnappschuss:** Bei `sqlite` behält der Supervisor die gefilterte Klartext-Kopie aus dem Backup (`backup-tmp/volume-*`, ein zweites `docker cp` gibt es nicht) und verschiebt sie per `rename` nach `modules/<id>/snapshot/volume.tar` (Ordner `0700`, Datei `0600`, selbes Dateisystem); ihre SHA-256 kommt in die Markierung. Das Modul bleibt seit dem Backup aus, damit danach nichts mehr verloren geht. Bei `postgres` hält er nur den Dienst `<id>` an (`db` läuft weiter), mit derselben Markierung `backup-tmp/stopped-<id>` wie beim Backup, beendet die Sitzungen auf `<name>` (`pg_terminate_backend`) und führt `DROP DATABASE IF EXISTS "<name>_preupdate"`, `CREATE DATABASE "<name>_preupdate" TEMPLATE "<name>" OWNER "postgres"` und `REVOKE CONNECT ON DATABASE "<name>_preupdate" FROM PUBLIC` aus. Die Objekte darin gehören weiter der Rolle des Moduls, die Datenbank selbst nicht: So kann sich die neue Version weder mit dem Schnappschuss verbinden noch ihn umbenennen oder löschen. Wäre `<name>_preupdate` oder `<name>_failed` länger als 63 Byte (die Grenze von PostgreSQL), endet `update` schon vor Docker mit Exit-Code 2; mit den Namen aus `dbName` (höchstens 32 Zeichen) kommt das nicht vor. **Scheitern Backup oder Schnappschuss** (kein Platz, `CREATE DATABASE` scheitert, …), ist nichts geändert: Eine Teilkopie wird gelöscht, das angehaltene Modul läuft in der alten Version wieder, Ausgabe „the backup/snapshot before the update failed; nothing was changed“, Exit-Code 1.
8. `module.json`, `compose.json` und `state.json` der alten Version nach `modules/<id>/previous/` (`0700`) kopieren, dann die Markierung `modules/<id>/update.json` (`0600`) schreiben: alte und neue Version, beide Digests, Art der Datenbank, Backup-Datei, Art des Schnappschusses (`snapshot`: `volume`, `database` oder leer) und bei `volume` seine Prüfsumme (`snapshot_sha256`); keine Daten des Moduls und keine Geheimnisse (die bleiben in `secrets/<id>` und werden nicht kopiert). Ab hier steht die Markierung für das angehaltene Modul, `stopped-<id>` geht weg.
9. Neue `module.json` und `compose.json` schreiben. Die `compose.json` erzeugt der Supervisor wie `install` neu, also mit der aktuellen [Härtung](#härtung), dem neuen Image (`<image>@<digest>`), den Grenzen aus `resources`, der neuen Version, `internal` des Netzes `vos-mod-<id>` nach `egress` und dem Ziel des Relays (`--to <id>:<ingress.port>`). Was nicht aus dem Manifest kommt, liest er aus der alten `compose.json`: die Dateien der Datenbank (Passwörter, Init-Skript), das Relay (Image, Socket-Ordner bzw. Port über TCP) und die Anmeldung (Secret-Datei, URLs, Revision). Das Image von `db` bleibt das alte, ein Update wechselt PostgreSQL nie. Lässt sich das aus der alten Datei nicht lesen, leitet der Supervisor die neue wie früher aus der alten ab (nur Image, Grenzen, Version, `internal` und Ziel des Relays neu, alles andere, auch die Härtung, wie es war), schreibt eine Warnung ins Log (Code `hardening_not_refreshed`) und eine Zeile in die Ausgabe; das Update läuft trotzdem weiter. Ein Rückweg (Schritt 11) stellt mit der alten `compose.json` auch Netz und Relay wieder her. Ändert sich `internal` des Netzes, nimmt `update` das Modul vorher mit `compose down` (alte `compose.json`, Volumes bleiben) herunter, damit Compose das Netz sicher neu anlegt; ältere Compose-Versionen behalten ein vorhandenes Netz sonst mit der alten Einstellung, und ein Modul ohne `egress` käme weiter ins Internet. Scheitert `compose down`, ist nichts geschrieben, und der Rückweg startet die alte Version. Dann `compose up -d --no-build` und warten wie bei `install` (30 Sekunden, `db` `healthy`, Relay). Danach muss der Container weitere 10 Sekunden laufen, ohne `restarting` zu sein und ohne dass sein `RestartCount` steigt.
10. **Erfolg:** `state.json` neu schreiben (`installed_at` bleibt, dazu `updated_at`), Schnappschuss löschen (die Datei bzw. `DROP DATABASE "<name>_preupdate"`), dann die Markierung löschen. Scheitert das Löschen des Schnappschusses, steht eine Warnung im Log, und das Aufräumen (unten) erledigt ihn. `previous/` bleibt bis zum nächsten Update (`remove` löscht es mit). Ausgabe `Module <id> updated from <alt> to <neu>.`
11. **Fehler** in Schritt 9, auch nach SIGTERM: `compose stop`, die Dateien aus `previous/` zurückschreiben, dann immer `compose down` mit der alten `compose.json` (Volumes bleiben). So legt Compose das Netz auch dann neu an, wenn ein erster Rückweg an `compose down` scheiterte und `update --rollback` die Dateien schon zurückgeschrieben vorfindet. Ohne Datenbank startet die alte Version wieder (ihr Image ist per Digest noch lokal vorhanden), die Markierung wird gelöscht: `Module <id> rolled back to <alt>; it is running.`, Exit-Code 1. **Mit Datenbank** holt der Supervisor die Daten aus dem Schnappschuss zurück (**Rückweg mit Daten**):
    - `sqlite`: die SHA-256 von `snapshot/volume.tar` mit der Markierung vergleichen, dann wie beim Restore das Volume `vos-mod-<id>-data` entfernen, mit `compose up --no-start --no-build` neu anlegen und die Datei durch denselben Filter wie ein Backup mit `docker cp` hineinschreiben (außerhalb von `/data` landet nichts).
    - `postgres`: `db` starten und warten, bis es `healthy` ist, dann `<name>` in `<name>_failed` und `<name>_preupdate` in `<name>` umbenennen und `<name>` wieder der Rolle des Moduls geben (`ALTER DATABASE "<name>" OWNER TO "<name>"`). Vor jedem Schritt sieht der Supervisor nach, welche dieser Datenbanken es schon gibt, so kommt `update <id> --rollback` nach einem Abbruch an jeder Stelle weiter.

    Danach startet die alte Version wie bei `start`, die Markierung wird gelöscht und dann der Schnappschuss (die Datei bzw. `<name>_failed`; in dieser Reihenfolge findet ein abgebrochener Lauf entweder noch die Markierung mit dem Schnappschuss oder nur einen verwaisten Schnappschuss). Ausgabe `Module <id> rolled back to <alt> with its data from before the update; it is running. The changes made by version <neu> are lost.` und `Everything changed or deleted in the module after <beginn> is missing. Delete again what was deleted since then (docs/backup.md).`, Exit-Code 1; dieselbe Aufforderung steht als Warnung mit Modul-ID und Beginn im Log. Alles, was die neue Version geschrieben hat, ist damit weg, und was sie gelöscht hat, ist wieder da. Das betrifft auch Löschersuchen des Kerns: Die neue Version läuft ab `compose up` bis zur Entscheidung, und nach einem harten Abbruch des Updates weiter (`restart: unless-stopped`, auch nach einem Neustart), bis `update <id> --rollback` läuft. Die Administration führt die Löschungen seit `<beginn>` erneut aus, wie nach einem Restore. Startet die alte Version nicht, bleibt die Markierung, und ein weiteres `--rollback` versucht es erneut.

    **Vorübergehender Fehler:** Scheitert das Zurückholen, ohne dass der Schnappschuss fehlt oder beschädigt ist (`db` wird nicht rechtzeitig `healthy`, `docker cp` oder eine Umbenennung scheitert), bleiben Schnappschuss und Markierung ohne `phase` stehen, das Modul bleibt aus. Die Meldung nennt den Grund und „the snapshot stays and the module stays stopped; run vos-supervisor update <id> --rollback again“, Exit-Code 1. Ein weiteres `--rollback` setzt dort fort, wo der Lauf stand; die Identität braucht es dafür nicht.

    **Rückfall:** Fehlt der Schnappschuss oder ist er beschädigt (Prüfsumme, keine Prüfsumme in der Markierung, keine reguläre Datei, unpassende Art), und ebenso bei einer Markierung eines älteren Supervisors ohne Feld `snapshot`, gilt der Weg ohne Schnappschuss: Das Modul bleibt aus, weil die neue Version die Daten schon migriert haben kann (bei `postgres` startet nur `db`, damit das Einspielen geht). Die Ausgabe nennt den Grund („the snapshot of its data from before the update could not be restored (…)“), der Schnappschuss wird gelöscht (bei `postgres` nur, solange `<name>` existiert; fehlt `<name>` nach einer abgebrochenen Umbenennung, wird `<name>_failed` erst wieder zu `<name>`). Die Markierung bleibt mit `"phase": "restore_pending"` stehen (**Restore ausstehend**, siehe unten). Die Ausgabe nennt die Backup-Datei und den Befehl, Exit-Code 1:

```sh
vos-supervisor backup restore <datei> --identity - --yes   # Identität auf stdin einfügen; startet das Modul wieder
```

**Restore ausstehend:** Solange `update.json` mit `restore_pending` besteht, lehnen `start`, `install`, `update` und `backup create` mit Exit-Code 2 ab und nennen den Restore-Befehl mit dem Backup von vor dem Update; `list` zeigt `restore pending`, und `serve` startet das Modul nicht. So startet die alte Version nicht auf womöglich migrierten Daten, und kein späteres Backup mit migrierten Daten wird mit dem echten Vorher-Backup verwechselt. `backup restore` nimmt dann nur das Backup aus `update.json` (dieselbe Datei) oder eines, das vor dem Beginn des Updates entstand; ein jüngeres lehnt es mit Exit-Code 2 ab und nennt das richtige. Erst ein erfolgreicher Restore löscht die Markierung; danach läuft das Modul wieder. Scheitert der Restore (beschädigtes Backup, Fehler in `pg_restore`, voller Speicher, …), bleibt das Modul aus, auch wenn es sonst wieder gestartet würde: Die Datenbank bzw. das Datenvolume hat dann noch den Stand der neuen Version. Bei `postgres` läuft nur `db` weiter, die halb eingespielte Datenbank `<name>_restore` wird gelöscht. Die Meldung nennt den Restore-Befehl erneut, die Markierung bleibt. Ein erneutes `update <id> --rollback` startet bei `postgres` `db` noch einmal und wiederholt den Hinweis (Exit-Code 0). Ist das Backup verloren, bleibt nur `remove <id>` (die Daten bleiben, die Markierung geht) und eine bewusste Neuinstallation, die dann mit den Daten so weiterarbeitet, wie die neue Version sie hinterlassen hat.

Wird `update` hart abgebrochen (SIGKILL, Stromausfall), bleibt `update.json` ohne `phase` stehen. Solange sie besteht, lehnen `start`, `install`, `update`, `backup create` und `backup restore` mit Exit-Code 2 ab und nennen `vos-supervisor update <id> --rollback`; `list` zeigt `updating`, und `serve` startet das Modul nicht. `update <id> --rollback` macht dann Schritt 11 (Exit-Code 0, wenn der Rückweg gelang, auch mit Daten aus dem Schnappschuss; ohne Schnappschuss folgt „Restore ausstehend“). Schlägt schon `compose stop` fehl, bleibt alles, wie es ist, und ein zweites `--rollback` setzt fort. Bricht `update` zwischen Schnappschuss und Markierung ab, ist nichts geändert: Das Modul steht mit der Markierung `stopped-<id>`, `serve` beim Start oder der nächste Backup-Lauf startet es wieder, und der Schnappschuss ist verwaist.

**Schnappschuss und Aufräumen:** Der Schnappschuss ist eine vollständige Klartext-Kopie der Moduldaten und liegt auf demselben Datenträger und hinter derselben Vertrauensgrenze wie die Live-Daten: `modules/<id>/snapshot/` gehört `vereinos-supervisor` (`0700`/`0600`), `<name>_preupdate` liegt im Volume des Moduls, gehört `postgres`, und `CONNECT` ist für `PUBLIC` widerrufen, die Rolle des Moduls kommt also nicht heran. Er wird nie ins Backup-Ziel kopiert, nie über den Socket ausgeliefert und nie exportiert; der Supervisor liest keine Inhalte, er kopiert Dateien und führt `CREATE`, `ALTER … RENAME`, `ALTER … OWNER` und `DROP` auf Datenbankebene aus. Gelöscht wird er sofort nach dem Update bzw. dem Rückweg. Ein **verwaister Schnappschuss** (ohne `update.json`) verschwindet beim Start von `serve` (`sqlite`), zu Beginn des nächsten `update`, bei `backup create` (auch `--all`, also spätestens beim nächsten nächtlichen Lauf) und bei `remove`; bei `postgres` nur, wenn `db` läuft (er löscht `<name>_preupdate` und `<name>_failed`, solange `<name>` existiert). `remove` und `remove --purge` löschen `snapshot/` mit dem Modulordner. Ein unterbrochenes Update hält den Schnappschuss, bis `update --rollback` läuft. Für die Dauer des Updates braucht es doppelten Speicher; ist kein Platz, scheitert das Update, ohne etwas zu ändern. Das Verarbeitungsverzeichnis steht in [Backups](datenschutz/backup.md).

Ins Log kommen nur Modul-ID, Versionen, Digests, Art und Größe des Schnappschusses, Dauer und Fehlerart, keine Ausgabe von `pg_dump` oder `docker cp` und keine Namen aus dem Volume. Ein `update` auf der Kommandozeile steht nicht im Prüfprotokoll des Kerns.

### Härtung nachziehen

`compose refresh <id>` schreibt die `compose.json` eines installierten Moduls so neu, wie dieser Supervisor sie schreibt, also mit der aktuellen [Härtung](#härtung). So bekommt auch ein Modul, das nie aktualisiert wird, die Container-Einstellungen eines neueren Supervisors. Das Paket-Update weist darauf hin, führt es aber nicht selbst aus: Sonst würde jedes Paket-Update Module neu starten.

1. Sperrdatei nehmen. Das Modul muss installiert sein (sonst Exit-Code 2). Steht ein Update aus (`modules/<id>/update.json`), Exit-Code 2 mit dem Hinweis auf `update <id> --rollback` bzw. bei „Restore ausstehend“ auf den Restore-Befehl.
2. Neue Datei wie bei `update` Schritt 9 aus dem gespeicherten `module.json`, dem Image des Moduldienstes aus der alten `compose.json` und den Eingaben, die sie liefert (Dateien der Datenbank, Relay, Anmeldung). Das Image von `db` bleibt das alte, Secrets und Volumes bleiben, wie sie sind; Inhalte von Secrets liest der Supervisor nicht. Lässt sich die alte Datei nicht so lesen, bleibt alles unverändert: Log-Code `hardening_not_refreshed`, eine Zeile in der Ausgabe, Exit-Code 1. Anders als bei `update` gibt es keinen Rückfall auf die abgeleitete Datei, der würde nichts ändern.
3. Läuft das Modul nicht, wird nur die Datei geschrieben (atomar, `0600`): `Module <id> refreshed; applies at its next start.` Ist sie unverändert: `Module <id> is up to date.`
4. Läuft es, gilt dasselbe wie bei `update`: Ändert sich `internal` des Netzes, erst `compose down` mit der alten Datei; dann Datei schreiben, `compose up -d --no-build` (Compose erzeugt nur geänderte Container neu, Volumes bleiben), warten wie bei `install` und 10 Sekunden stabil. Ausgabe `Module <id> refreshed; it is running.` Startet es so nicht, kommt die alte Datei byte-gleich zurück, das Modul startet wieder damit (bei geändertem Netz vorher `down`), Ausgabe `Module <id> kept the previous settings; it is running.`, Exit-Code 1.
5. Läuft das Modul und ist die Datei unverändert, folgt trotzdem `compose up -d --no-build`, ohne Änderung ein Leerlauf. So holt ein zweiter Lauf nach einem Abbruch (neue Datei, alte Container) den Rest nach. Ausgabe `Module <id> is up to date.`

`compose refresh --all` macht das für jedes installierte Modul nacheinander. Ein Modul mitten im Update oder ein gescheitertes hält die anderen nicht auf; es bekommt eine Zeile auf stderr, am Ende folgt `compose refresh: not refreshed: <ids>` mit Exit-Code 1. Exit-Codes: 0 alles erledigt, 1 mindestens ein Modul gescheitert, 2 falscher Aufruf oder (bei `<id>`) ein ausstehendes Update. Ins Log kommen nur Modul-ID, Ergebnis und Code, keine Pfade und keine Inhalte. Der Befehl läuft als `vereinos-supervisor` mit dessen Docker-Zugriff:

```sh
sudo -u vereinos-supervisor vos-supervisor compose refresh --all
```

### Entfernen

`remove <id>` entfernt Container, Netze und Zustand eines Moduls. **Die Daten bleiben** im Volume `vos-mod-<id>-data` bzw. bei `postgres` im Volume `vos-db-<id>` samt den Zugangsdaten in `<dir>/secrets/<id>/`; eine spätere Installation desselben Moduls findet sie wieder. Erst `remove <id> --purge` löscht auch die Daten, unwiederbringlich. Vorher sichern: `vos-supervisor backup create <id>` (siehe [Backup](#backup)).

1. Die ID muss eine gültige Modul-ID sein (wie im Manifest, nicht `core`), sonst Exit-Code 2. So gelangt kein `../` in einen Pfad.
2. Nur mit `--purge` und ohne `--yes`: Sicherheitsabfrage auf stderr „This permanently deletes the data of module <id>. Type the module ID to confirm:“. Nur die genaue ID bestätigt; jede andere Eingabe endet mit Exit-Code 2, ohne dass etwas geändert wurde. Ist stdin kein Terminal (Skript, Pipe), gibt es keine Abfrage, sondern Exit-Code 2 mit dem Hinweis auf `--yes`. Die Abfrage kommt vor der Sperrdatei und vor jedem Docker-Aufruf.
3. Zustandsordner und `modules/` prüfen wie bei `install`, Sperrdatei anlegen. `modules/<id>` wird nicht angelegt; gibt es den Ordner (oder `secrets/` und `secrets/<id>`), muss er dieselben Prüfungen bestehen (kein Symlink, `0700`, eigener Benutzer), sonst Exit-Code 2 und nichts wird gelöscht.
4. Gibt es weder `modules/<id>` noch `--purge`, ist das Modul nicht installiert: Exit-Code 2.
5. `docker compose -p vos-<id> -f <datei> down --remove-orphans` entfernt Container und Netz. `<datei>` ist `compose.json`, wenn es sie gibt. Sonst schreibt der Supervisor für diesen einen Aufruf eine Ersatzdatei `<dir>/.down-<id>.json` (`0600`, im geprüften privaten Zustandsordner): Sie nennt nur die Netze `vos-mod-<id>`, `vos-db-<id>` und `vos-relay-<id>` (Relay über TCP, siehe [Entwicklung mit Docker Desktop](#entwicklung-mit-docker-desktop)) und einen Dienst mit `scale: 0`, der nie angelegt wird (Compose entfernt nur Netze, die ein Dienst nutzt). `--remove-orphans` findet die Container über das Projekt-Label. Danach löscht er die Datei wieder. `down` läuft immer mit `-f`, im Ordner dieser Datei und ohne `COMPOSE_FILE`: Ohne `-f` sucht Compose eine `compose.yaml` auch im Arbeitsordner und dessen Elternordnern (etwa in `/tmp`, wo jeder Benutzer schreiben darf); so liest es weder eine fremde Compose-Datei noch eine fremde `.env`. Gibt es keinen Container und kein Netz mehr, gilt das als Erfolg.
6. Immer, auch ohne `--purge`: `<ingress_dir>/<id>/` mit dem Socket des Relays und `secrets/<id>/oidc_client_secret` löschen (ist `secrets/<id>` danach leer, auch den Ordner). Beides sind keine Daten des Moduls.
   Ohne `--purge` schreibt `remove` vor dem Löschen von `state.json` den Herausgeber des Moduls nach `secrets/<id>/publisher` (`0600`, auch `vereinos`). So bleiben die behaltenen Daten an ihn gebunden: Ein anderer Herausgeber (auch `--manifest`) kann sie bei einer späteren Installation nicht übernehmen.
7. Nur mit `--purge`: die Daten löschen, Schritt für Schritt je Datenart, in dieser Reihenfolge: `docker volume rm -- vos-mod-<id>-data`, `docker volume rm -- vos-db-<id>` (damit sind Datenbank und Rolle weg), zuletzt `<dir>/secrets/<id>/` mit beiden Passwortdateien und der Datei `publisher`. Jeder Schritt gilt als erledigt, wenn es die Daten schon nicht mehr gibt. Schlägt einer fehl, bleiben die späteren Schritte und der Zustand erhalten; so gibt es nie eine Datenbank ohne ihre Zugangsdaten.
8. Erst danach die Zustandsdateien löschen: `state.json` zuerst, dann `compose.json`, `module.json`, `initdb.sql` und liegengebliebene temporäre Dateien (`.state.json.*` usw.), zuletzt den leeren Ordner. Andere Dateien löscht der Supervisor nicht: Liegen fremde Dateien im Ordner, bleibt er stehen, und `remove` endet mit Exit-Code 1 und nennt den Pfad.
9. Ausgabe auf stdout: `Module <id> removed; its data was kept (volume vos-mod-<id>-data). Delete it with: vos-supervisor remove <id> --purge`, bei `postgres` (es gibt Zugangsdaten in `secrets/<id>`) `Module <id> removed; its database was kept (volume vos-db-<id>, credentials in <dir>/secrets/<id>). Delete them with: vos-supervisor remove <id> --purge`, bzw. mit `--purge` `Module <id> and its data removed.` Danach folgt, nur beim Befehl `remove` und dort auf stdout und als slog-Zeile, der Hinweis `If the module was registered for sign-in, also remove its client in the core: vos-core oidc-client remove <id>`: War das Modul auf der Kommandozeile zur Anmeldung registriert, muss der Admin den Client im Kern selbst entfernen; der Supervisor fasst den Kern nicht an. Ein Auftrag aus der Oberfläche erledigt das im Kern (siehe [Verwaltung im Kern](#verwaltung-im-kern)), deshalb fehlt der Hinweis im Log von `serve`.

**Teilzustand:** `remove` braucht kein `state.json`. Ist es aber vorhanden und unlesbar, bricht `remove` ohne `--purge` ab, bevor `modules/<id>` gelöscht wird (die Container sind dann schon gestoppt), damit die behaltenen Daten nicht ohne Herausgeber-Markierung zurückbleiben; `remove <id> --purge` räumt in diesem Fall auf. Es räumt auch die Reste einer fehlgeschlagenen ersten Installation auf (nur `compose.json` und `module.json`, ein leerer Ordner, ein Ordner ohne `compose.json`). Antwortet Docker nicht oder schlägt `down` oder `volume rm` fehl, endet `remove` mit Exit-Code 1, und der Zustand bleibt unverändert: Ein erneutes `remove` setzt fort; die Fehlermeldung sagt das und nennt den Befehl (`run vos-supervisor remove <id> [--purge] again to continue`). `remove <id> --purge` auf ein schon entferntes Modul (Ordner weg, Volume noch da) löscht das Volume.

Ins Log schreibt der Supervisor nur Modul-ID, Aktion und `purge=true/false`, keine Inhalte der Moduldaten. Ein `remove` auf der Kommandozeile steht nicht im Prüfprotokoll des Kerns; ein Auftrag aus der Oberfläche schon (siehe [Aufträge](#aufträge-installieren-und-entfernen)).

Meldungen gehen über `log/slog` nach stderr, die Tabelle von `list` nach stdout. Die Texte sind englisch.

**Exit-Codes** wie beim Kern: `0` Erfolg, `1` Laufzeitfehler (Docker, Zeitüberschreitung, Dateien, Sperrdatei), `2` falscher Aufruf, ungültiges Manifest oder Konfiguration (rootful ohne `--allow-rootful`, abweichender Digest, fehlende `image.json`, ausstehendes Update, Update mit neuen Rechten oder auf eine ältere Version, Modul-ID ohne brauchbaren Datenbanknamen, Symlink oder fremde Rechte an `secrets/<id>`, Versionswechsel, ungültige Modul-ID, Modul nicht installiert, Sicherheitsabfrage nicht bestätigt, bei `backup` auch Empfängerdatei, Zielordner, Identität oder Version), `3` beschädigtes Backup.

## Docker-Zugriff

Der Supervisor ruft die Docker-CLI (`docker`, `docker compose`) ohne Shell mit fester Argumentliste auf, jeden Aufruf mit Zeitlimit (`pull` 10 Minuten, `compose up`, `stop` und `down` 2 Minuten, sonst 30 Sekunden). Die Umgebung wird durchgereicht; `DOCKER_HOST` wählt also den Daemon, etwa den rootless-Socket `unix:///run/user/<uid>/docker.sock`. Eine Go-Bibliothek für Docker nutzt er bewusst nicht: Das Docker-SDK zöge viele Module in die Lieferkette (CRA).

## Schnittstelle für den Kern

Der Kern spricht nie mit Docker und importiert das Supervisor-Paket nicht. Was er über die Module wissen will, fragt er `vos-supervisor serve` (Vorbild: der Supervisor von Home Assistant mit `/addons/<slug>/stats`). Installieren und Entfernen beauftragt er, in einem festen, kleinen Rahmen: nur Module aus dem Katalog, ein Auftrag zur Zeit, keine Images, Manifeste, Pfade oder Optionen aus der Anfrage.

```sh
sudo install -d -m 0750 -o <supervisor-benutzer> -g <gruppe des kerns> /run/vereinos-supervisor
vos-supervisor serve --socket /run/vereinos-supervisor/supervisor.sock --socket-group <gruppe des kerns>
sudo vos-core config set supervisor_socket /run/vereinos-supervisor/supervisor.sock   # dann Kern neu starten
```

Das Debian-Paket erledigt diese drei Schritte selbst: den Ordner legt tmpfiles an (2750, Gruppe `vereinos`), `serve` läuft als `vos-supervisor.service`, und `supervisor_socket` steht in der ersten `core.json` (siehe [Installation](installation.md#was-das-paket-einrichtet)).

**Socket statt Port.** `serve` spricht HTTP/1.1 nur über einen Unix-Socket, nie über TCP. Vor dem Start prüft es:

- Der Elternordner des Sockets muss ein echtes Verzeichnis sein (kein Symlink), dem eigenen Benutzer gehören und darf für Gruppe und andere nicht schreibbar sein (wie beim [Zustandsordner](#zustandsordner), aber ohne `0700`, denn die Gruppe des Kerns muss hinein). Fehlt er, legt `serve` ihn nicht an. Sonst Exit-Code 2 mit dem passenden `chmod` oder `install -d`.
- Liegt am Pfad schon eine Datei, wird sie nur ersetzt, wenn sie ein Socket ist, auf dem niemand mehr lauscht (etwa nach einem Absturz). Jede andere Datei bleibt unangetastet, ebenso ein Socket, an dem noch ein Prozess lauscht: Exit-Code 2.
- Der Socket entsteht mit Umask `0177` und bekommt dann Rechte `0660`; mit `--socket-group` per `chown` die Gruppe. Ein Name wird über `os/user` aufgelöst; ohne cgo gebaut, findet das nur Gruppen aus `/etc/group`, nicht aus LDAP oder Active Directory. Dann hilft die numerische Gruppen-ID (`getent group <name>`). Unbekannte Gruppe oder ein `chown`, das scheitert (der Benutzer ist nicht Mitglied der Gruppe), enden mit Exit-Code 2.
- Zustandsordner und `modules/` werden wie bei `stop` geprüft, aber nicht angelegt. Fehlen sie, meldet `serve` einfach keine Module.

SIGTERM (oder Strg+C) beendet `serve` sauber (höchstens 5 Sekunden für laufende Anfragen) und löscht den Socket. Server-Grenzen: `ReadHeaderTimeout` und `ReadTimeout` 5 Sekunden, `WriteTimeout` 15 Sekunden, Kopfzeilen höchstens 8 KiB. Unter Windows (AF_UNIX ab Windows 10) prüft `serve` nur Verzeichnis und Symlink; `--socket-group` geht dort nicht.

Erreichbar ist der Supervisor so nur für Prozesse mit Zugriff auf die Socket-Datei: den Supervisor-Benutzer und die Gruppe des Kerns. Module erreichen ihn nicht: Der Socket liegt außerhalb jedes Compose-Mounts, und Container haben kein Host-Netz. Zusätzlich prüft `serve` jeden verbundenen Prozess (siehe [Wer den Socket nutzen darf](#wer-den-socket-nutzen-darf)).

**Was ein übernommener Kern tun kann** (Restrisiko): Zustand und Verbrauch lesen, Namen, Größen und Zeiten der Modul-Backups lesen (nie ihren Inhalt), Module aus dem Katalog installieren (root-eigene Dateien aus dem Paket und signierte Kataloge, auch Module eingetragener [Dritter](#kataloge-dritter) mit den Rechten aus deren signiertem Manifest), Module entfernen und dabei ihre Daten löschen, höchstens zwei [Terminals](#terminal) starten (ohne Netz und ohne Daten des Hosts). Images, Manifeste, Pfade, Compose-Optionen, `--allow-rootful` oder `--no-pull` kann er nicht vorgeben, ebenso wenig einen Herausgeber hinzufügen oder einen anderen als den des Eintrags erzwingen. Gegen das Löschen der Daten hilft erst das Backup (#17).

**Endpunkte.** `GET /v1/modules` (Zustand, unten), `GET /v1/backups` (Modul-Backups, siehe [Backups](#backups-lesen)), `GET /v1/catalog` und `GET /v1/catalog/{id}` (siehe [Katalog](#katalog)), `GET` und `POST /v1/jobs` (siehe [Aufträge](#aufträge-installieren-und-entfernen)), `GET` und `POST /v1/terminals` und `DELETE /v1/terminals/{id}` (siehe [Terminal](#terminal)). Pfade müssen genau stimmen (kein Bereinigen, `/v1/../v1/modules` oder `%2e%2e` ergeben `404`, keine Weiterleitung); andere Pfade `404`, andere Methoden `405` mit `Allow` (`GET` bzw. `GET, POST`). Fehler sind JSON (`{"error":"not_found"}`). Jede Antwort hat `Cache-Control: no-store`. `GET /v1/modules`:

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
| `update` | `update.json` (siehe [Update](#update)): `""` ohne Markierung, `restore_pending` nach einem Rückweg, der auf die Wiederherstellung des Backups wartet, sonst `updating` (unterbrochenes Update). Eine unlesbare oder beschädigte Markierung zählt als `updating`, wie bei `list`. Nur die Phase, keine Versionen, Digests oder Backup-Pfade |

Logs, Umgebungsvariablen, Pfade der Zugangsdaten und Inhalte der Compose-Datei gibt `serve` nie heraus.

**Docker.** `list` und `serve` nutzen dieselbe Sammelfunktion; `list` fragt `docker stats` nicht. `serve` ruft für alle laufenden Container zusammen einmal `docker stats --no-stream --format '{{json .}}' -- <container…>` auf (ohne Shell, Zeitlimit 10 Sekunden). Werte wie `1.5MiB / 256MiB` (KiB, MiB, GiB, TiB, auch kB, MB, GB), `0.00%` und `--` werden gelesen; was nicht passt, wird `null`, kaputte Zeilen fallen weg, nie ein Absturz. Das Ergebnis hält `serve` 10 Sekunden vor. Ein Mutex sorgt dafür, dass Docker nie parallel gefragt wird: Gleichzeitige Anfragen warten auf denselben Lauf. Eine Sammlung dauert höchstens 12 Sekunden, und ein Client, der vorher auflegt, bricht sie nicht ab. Die Sperrdatei nimmt `serve` nicht (nur Lesen, wie `list`). Ins Log kommen nur Modul-ID und Fehler.

**Kern.** Mit `supervisor_socket` (siehe [Konfiguration](konfiguration.md#supervisor-verbinden)) fragt der Kern bei jedem Aufruf von `GET /api/v1/modules` (Recht `core.system.read`, ohne Sitzung `401`, ohne Recht `403`) den Supervisor: eigener Transport nur zum Socket, kein Proxy, keine Weiterleitungen, insgesamt höchstens 3 Sekunden, Antwort höchstens 256 KiB. Die Antwort gilt als nicht vertrauenswürdig: Jede ID muss eine gültige Modul-ID sein, die Version eine Kalenderversion, der Digest leer oder `sha256:` mit 64 Hex-Ziffern (er erscheint nur im [Stand](stand.md), nicht in `/api/v1/modules`), Namen kurz und ohne Steuerzeichen, Zustände aus der festen Liste oben, Zahlen nicht negativ und begrenzt. Ein unpassender Eintrag fällt weg und wird mit Modul-ID (falls gültig) und Art des Problems geloggt, nie mit Inhalt. Ein langsamer, fehlender oder kaputter Supervisor führt nie zu `5xx`, sondern zu `"supervisor": "unavailable"`.

```json
{"supervisor": "ok", "modules": [{
  "id": "imkerei", "name": {"de": "Imkerei", "en": "Beekeeping"}, "version": "2026.10.0", "managed": true,
  "installed_at": "2026-10-23T10:00:00Z", "state": "running", "sign_in": true,
  "url": "https://imkerei-k7m2qx9a.verein.example/", "disturbed": false, "update": "",
  "resources": {"memory_limit_mb": 640, "cpu_limit": 1.5, "memory_used_bytes": 125829120, "cpu_percent": 3.25}
}]}
```

`supervisor` ist `ok`, `off` (kein `supervisor_socket`) oder `unavailable`. Der Kern ergänzt je Modul `sign_in` (es gibt einen OIDC-Client), `url` (nur, wenn der Ingress das Modul gerade bedient) und `disturbed` (Circuit-Breaker des Ingress offen oder halb offen). `update` reicht er vom Supervisor durch (`""`, `updating`, `restore_pending`); einen anderen Wert zeigt er als `updating`, für nicht verwaltete Module ist es `""`. Die Oberfläche sperrt damit Starten und Sichern. Module, die nur im Kern als OIDC-Client eingetragen sind, erscheinen mit `managed: false`, Zustand `unknown` und `resources: null`. Den Zustand fasst der Kern so zusammen:

| `state` | Container |
| --- | --- |
| `running` | Modul `running` (Health leer oder `healthy`), bei `postgres` auch `db` `running` und `healthy` |
| `starting` | Modul `created` oder Health `starting`, oder `db` noch `starting` |
| `stopped` | Modul `exited`, `paused`, `removing` oder `not created` |
| `failing` | Modul `restarting`, `dead` oder `unhealthy`; oder das Modul läuft, aber `db` nicht oder `unhealthy` |
| `unknown` | Docker antwortet nicht, unbekannter Zustand, oder nicht vom Supervisor verwaltet |

Für diese Übersicht speichert der Kern nichts und schreibt keinen Eintrag ins Prüfprotokoll (nur Lesen). Personenbezogene Daten kommen nicht vor: Modul-IDs, Versionen, Zahlen. Wer `core.modules.manage` hat, sieht die Übersicht auch ohne `core.system.read`.

### Backups lesen

`GET /v1/backups` listet die Backups der Module, die im Backup-Ordner liegen. Es ist derselbe Ordner, den `backup create` ohne `--out-dir` nimmt: `VOS_BACKUP_DIR` aus der Umgebung von `serve`, sonst `/var/backups/vereinos/modules` (siehe [Backup](backup.md)). Es gelten dieselben Regeln wie bei `/v1/modules`: Peer-Prüfung, Host `supervisor`, genauer Pfad, nur `GET` (sonst `405`).

```json
{"backups": [{"module": "imkerei", "file": "vereinos-module-imkerei-20261110T031500Z.tar.age",
  "size": 1048576, "created_at": "2026-11-10T03:15:00Z"}]}
```

- `serve` liest nur die Einträge des Ordners, ohne Unterordner und ohne Symlinks zu folgen (`Lstat`, nur reguläre Dateien). Es öffnet keine Datei: Die Größe kommt aus `Lstat`, die Zeit aus dem Namen.
- Es zählen nur Namen, die `backup.ParseFileName` als `vereinos-module-<gültige ID>-<Zeit>.tar.age` erkennt. `.part`- und `.sha256`-Dateien, Backups des Kerns und fremde Namen fallen weg.
- Sortiert vom neuesten zum ältesten, höchstens 200 Einträge. Pfade, Inhalte und Prüfsummen gibt `serve` nie heraus.
- Fehlt der Ordner, ist die Liste leer. Ist er nicht lesbar, kein Verzeichnis oder ein Symlink, antwortet `serve` mit `503 backups_unavailable` und schreibt eine Log-Zeile ohne Pfad.

Der Kern fragt den Endpunkt für `GET /api/v1/modules/backups` (siehe [Verwaltung im Kern](#verwaltung-im-kern)).

### Katalog

Der Katalog liegt unter `/usr/share/vereinos/catalog/<id>/module.json` (Ordner `0755`, Dateien `0644`, Eigentümer root); das Debian-Paket bringt ihn mit, Quelle ist `modules/<id>/module.json` im Repository. Nur der Supervisor liest ihn, bei jeder Anfrage neu: Nach einem Paket-Update gilt sofort der neue Stand. Ein Eintrag zählt nur, wenn

- Katalogordner, Unterordner und `module.json` echte Verzeichnisse bzw. eine reguläre Datei sind, keine Symlinks (die Datei wird ohne Symlink geöffnet und mit dem geprüften Eintrag verglichen),
- sie root oder dem Supervisor-Benutzer gehören und weder Gruppe noch andere schreiben dürfen (unter Windows entfällt das),
- die Datei höchstens 64 KiB groß ist; der Katalog zählt höchstens 200 Einträge (nach Namen sortiert, der Rest fällt weg),
- die Datei genau einen JSON-Wert enthält (nach ihm nur Leerraum; sie wird wörtlich als `manifest` ausgeliefert), das Manifest gültig ist wie bei `vos module validate`, der Ordnername gleich `id` ist und die Datenbank-Prüfung von `install` besteht.

Ungültige Einträge fallen weg und kommen mit Ordnername (falls eine gültige Modul-ID) und Art des Problems ins Log, nie mit Inhalt. Fehlt der Katalog, ist er leer.

**Pin:** Neben `module.json` liegt `image.json` mit `{"version": "YYYY.M.N", "digest": "sha256:<64 hex>"}`, dem Digest des Multi-Arch-Index des Images. Der Supervisor zieht dann nur `<image>@<digest>`, nie den Tag: Wer den Tag in der Registry verschiebt, bestimmt nicht, welcher Code beim Verein startet. Die Datei kommt aus `packaging/module-images.json` im Repository (von Hand per Pull Request eingetragen, sobald das Image veröffentlicht ist, siehe [CONTRIBUTING.md](../CONTRIBUTING.md#modul-image-festlegen)); `build-deb` schreibt sie über `packaging/write-catalog` je eingetragenem Modul ins Paket, dessen `SHA256SUMS` signiert ist. Der Pin kommt nur aus dieser root-eigenen Datei oder aus einem Katalog, den der Release-Schlüssel (siehe [Signierter Katalog](#signierter-katalog)) oder ein von der Administration eingetragener Herausgeber (siehe [Kataloge Dritter](#kataloge-dritter)) signiert hat, nie vom Kern und nie über den Socket: Ein übernommener Kern kann weder Version noch Digest wählen. `image.json` wird geprüft wie `module.json` (kein Symlink, Eigentümer, Rechte, höchstens 4 KiB), dazu genau diese beiden Felder, der Digest im Format `sha256:` und 64 kleine Hex-Zeichen und dieselbe Version wie `module.json`. Sonst fällt der ganze Eintrag weg (Log mit `problem`, etwa `image.json is for another version`). Fehlt `image.json`, bleibt der Eintrag sichtbar, lässt sich aber nur mit `--no-pull` installieren (Entwicklung mit `--catalog modules` und lokal gebauten Images); sonst endet der Auftrag mit `not_pinned`. Signaturen an den Images selbst (cosign) gibt es noch nicht.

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
    "ingress_path": "/", "permissions": ["core.members.read"]}}]}
```

- `installed` heißt: Im Zustandsordner gibt es `modules/<id>/state.json`. `installed_version` ist dann die Version aus `state.json`, sonst `""`.
- `publisher` ist `vereinos` (Paket und signierter Katalog von VereinOS) oder der Herausgeber eines [Katalogs Dritter](#kataloge-dritter). Welcher Eintrag je ID gilt, regelt [Vorrang](#kataloge-dritter): Ein nicht installiertes Modul eines Dritten steht hier und ist über den Socket installierbar, ein installiertes nur mit dem Eintrag seines eigenen Herausgebers. `install` und `update` nennen `publisher` wie `version` und `manifest_sha256` (siehe [Aufträge](#aufträge-installieren-und-entfernen)).
- `manifest_sha256` ist der SHA-256 (64 kleine Hex-Zeichen) genau der Bytes, die `GET /v1/catalog/{id}` als `manifest` liefert. `install` und `update` nennen ihn, damit der Auftrag nur mit dem Manifest läuft, das die Administration gesehen hat (siehe [Aufträge](#aufträge-installieren-und-entfernen)). Er bindet nur, er ist kein Vertrauensanker: Die Echtheit sichern weiter Paket bzw. Signatur.
- `update_available` heißt: installiert, die Katalogversion ist nach `YYYY.M.N` neuer, und der Eintrag hat `image.json` (oder `serve` läuft mit `--no-pull`). Ist die gespeicherte `module.json` unlesbar, ist es `false`, und das Log nennt die Modul-ID.
- `consent` listet, was der Katalogeintrag gegenüber der installierten `module.json` ändert und eine Zustimmung braucht: `image`, `ingress`, `permissions`, `provides`, `database`, `egress` (wie Schritt 3 von [Update](#update)). Ohne Installation `[]`. Ein Update mit Einträgen hier braucht die Zustimmung über die Oberfläche (Knopf „Auf … aktualisieren“ in der Modulübersicht), sonst endet es mit `consent_required`.
- `image` ist der Image-Name aus `module.json` (ohne Tag und Digest), `ingress_path` der Pfad der Oberfläche (`ingress.path`), ohne Oberfläche `""`.
- `unsupported` listet, was kein Update ändern kann, auch nicht mit Zustimmung: `database` und `ingress` (Oberfläche kommt oder geht), wie Schritt 3 von [Update](#update). Ohne Installation `[]`. Die Oberfläche erklärt solche Updates, statt sie zu starten.
- `previous` beschreibt die installierte Version aus der gespeicherten `module.json` (`version`, `image`, `egress`, `ingress_path`, `permissions`), damit die Oberfläche „alt → neu“ zeigen kann; ohne Installation `null`. Ist die gespeicherte `module.json` unlesbar, steht nur `version` (aus `state.json`) darin, der Rest leer, und `update_available` ist `false`. `provides` hat keinen Vergleich im Detail, nur den Eintrag in `consent`. Der Kern prüft die Felder (`previous` genau bei `installed`, `unsupported` nur `database`/`ingress`, Image- und Pfadformat) und lässt ungültige Einträge weg.

`GET /v1/catalog/{id}` liefert das Manifest eines Eintrags so, wie es im Katalog steht, ohne Leerraum davor und dahinter (höchstens 64 KiB, ohne Pfad), als `{"manifest": {…}}`; der Supervisor schreibt die Bytes unverändert in die Antwort, damit der Kern `manifest_sha256` nachrechnen kann. Gibt es den Eintrag nicht, `404 not_in_catalog`. Der Kern braucht es, um vor dem Auftrag Version und Hash zu prüfen und Adresse und Anmeldung vorzubereiten, und prüft es wie jede Antwort (`manifest.Parse`, gleiche `id`).

### Signierter Katalog

Mit dem Paket kommen neue Modul-Versionen nur zusammen mit einem neuen `.deb`. Der Maintainer kann deshalb zusätzlich einen eigenen, signierten Katalog herausgeben (Vorbild: der Add-on-Store von Home Assistant mit Versionsliste und Images per Digest, aber ohne Netzabruf). Die Administration spielt ihn von Hand ein; der Supervisor bietet dessen Module dann für `install`, `update`, den Auftrag `transport` und `GET /v1/catalog` an, ohne neues Paket.

**Format.** `vereinos-catalog.json` (höchstens 1 MiB) und daneben `vereinos-catalog.json.sig`, eine Signatur von `ssh-keygen -Y sign` (Armor `SSH SIGNATURE`):

```json
{"format": 1, "publisher": "vereinos", "issued": "2026-11-11T10:00:00Z",
 "modules": [{"id": "imkerei", "version": "2026.11.4", "digest": "sha256:<64 hex>", "manifest": {…module.json…}}]}
```

Das Manifest steht mit drin: Ohne es könnte der Supervisor weder Rechte vergleichen noch Compose bauen, und so deckt dieselbe Signatur auch das Manifest. Der Supervisor liest die Datei strikt: Unbekannte Felder, ein `format` ≠ 1, ein `publisher`, der nicht der ist, für den die Signatur gilt (`vereinos` oder ein [Herausgeber](#kataloge-dritter)), ein `issued` nicht in RFC 3339 mit `Z`, mehr als 200 Einträge, eine ID doppelt, ein Digest nicht im Format `sha256:` und 64 kleine Hex-Zeichen oder ein Manifest, das `manifest.Parse` (wie `vos module validate`) oder die Datenbank-Prüfung von `install` nicht besteht oder eine andere `id`/`version` hat als sein Eintrag: Dann ist der **ganze** Katalog ungültig.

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

#### Kataloge Dritter

Ein Verein kann auch Module eines anderen Anbieters nutzen, mit dessen eigenem Schlüssel und Namensraum (Vorbild: zusätzliche Add-on-Repositories in Home Assistant, die die Administration selbst einträgt, und `signed-by` je Quelle bei APT, aber ohne Netzabruf). Der Anbieter heißt hier **Herausgeber** `<p>`: 3 bis 32 Zeichen, `^[a-z][a-z0-9-]{1,30}[a-z0-9]$`, nicht `vereinos` und nicht mit `vereinos` am Anfang.

**Herausgeber eintragen.** Vertrauensanker ist `/etc/vereinos/allowed_signers`. Ihn pflegt die Administration, das Paket liefert ihn nicht aus; fehlt er, gibt es keine Dritten. Er wird geprüft wie die Datei des Pakets (kein Symlink, Eigentümer root bzw. der Supervisor, nicht für Gruppe oder andere beschreibbar). Je Herausgeber eine Zeile, deren öffentlichen Schlüssel der Anbieter auf einem zweiten Weg bestätigt (Fingerabdruck vergleichen):

```sh
echo 'acme namespaces="vereinos-catalog-acme" ssh-ed25519 AAAA… acme release' > /tmp/allowed_signers
sudo install -m 0644 -o root -g root /tmp/allowed_signers /etc/vereinos/allowed_signers
```

Eine Zeile gilt nur genau in dieser Form: eine Hauptperson `<p>` (keine Muster, keine Liste) und genau ein Namensraum `vereinos-catalog-<p>`. Alle anderen Zeilen fallen weg und kommen mit Zeilennummer und Grund einmal ins Log, auch `release@vereinos` und die Namensräume `vereinos-catalog` und `vereinos-release`: Ein Schlüssel aus `/etc` kann nie für VereinOS sprechen. Umgekehrt zählt aus der Paketdatei nur `release@vereinos` mit `vereinos-catalog`.

**Signieren (Anbieter).** Der Anbieter schreibt eine Datei im [Format oben](#signierter-katalog) mit `"publisher": "<p>"` und signiert sie mit seinem eigenen Ed25519-Schlüssel für seinen Namensraum:

```sh
ssh-keygen -Y sign -f ~/.ssh/acme-catalog -n vereinos-catalog-acme vereinos-catalog.json   # schreibt vereinos-catalog.json.sig
```

**Prüfen.** Aus der noch ungeprüften Datei liest der Supervisor zuerst nur `publisher`. Bei `vereinos` läuft alles wie oben. Bei einem gültigen `<p>` prüft er die Signatur gegen `/etc/vereinos/allowed_signers` mit Hauptperson genau `<p>` und Namensraum `vereinos-catalog-<p>`, danach den Inhalt so streng wie oben, wobei `publisher` `<p>` sein muss. Weil die Signatur den ganzen Inhalt deckt, kann kein Anbieter einen Katalog unter fremdem Namen ausstellen, auch nicht mit einem Schlüssel, den die Administration zwei Herausgebern eingetragen hat. Ein anderer `publisher` ergibt Exit-Code 2.

**Einspielen** wie oben mit `catalog import`; der Herausgeber kommt aus der Datei. Der Katalog landet in `<dir>/catalogs/<p>/` mit denselben Paar-Ordnern, `current.json`, Rechten, Sperre und Aufräumen wie `<dir>/catalog/`. Der Schutz gegen Zurückspielen gilt je Herausgeber: `issued` muss nach dem zuletzt eingespielten `issued` **dieses** Herausgebers liegen und höchstens 24 Stunden nach der Uhr des Systems; der Stand von `vereinos` und anderer Herausgeber bleibt unberührt. Ein gültiger Katalog, der im Ordner eines anderen Herausgebers liegt, zählt nicht. `catalog show` zeigt alle eingespielten Kataloge mit Herausgeber, `issued`, Fingerabdruck und Modulen (Dritte mit „not published by VereinOS“), `catalog show <p>` nur den von `<p>`. Ist einer davon ungültig, nennt `show` ihn am Ende, Exit-Code 2.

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

**Widerruf.** Die Zeile des Herausgebers aus `/etc/vereinos/allowed_signers` löschen. Ab der nächsten Anfrage gilt sein Katalog als ungültig und wird ignoriert (einmal im Log mit Herausgeber und Art des Problems); seine installierten Module laufen weiter, bekommen aber keine Updates mehr, auch nicht von VereinOS. Wer sie loswerden will, entfernt sie mit `remove`. Den Ordner `<dir>/catalogs/<p>/` kann die Administration danach löschen; `catalog remove` gibt es noch nicht.

**Restrisiken.** Ein Anbieter, dem der Verein vertraut, kann beliebigen Code als Modul ausliefern, aber nur mit den Rechten, die sein Manifest nennt und die der Verein bei der Installation bzw. einem Update bestätigt hat. Er läuft im selben gehärteten Container wie jedes Modul. Wer den Zustandsordner beschreiben kann, kann ältere Kataloge des Anbieters zurücklegen, wie bei VereinOS. Einen Anbieter hinzufügen kann er nicht: Vertrauen kommt nur aus der root-eigenen Datei unter `/etc`, nie vom Kern oder aus dem Zustandsordner. Daten, die `remove` ohne `--purge` behält, bleiben über `secrets/<id>/publisher` an ihren Herausgeber gebunden; ein anderer Anbieter bekommt Volume und Datenbank-Zugangsdaten erst nach `remove <id> --purge`, also nie die Daten eines Vorgängers. Daten, die vor dieser Markierung (Stufe 20b-iii-a) ohne `--purge` entfernt wurden, haben keine Markierung. Sie stammen sicher von VereinOS, weil vorher nur VereinOS installieren konnte: Findet die Installation eines Dritten ohne `state.json` und ohne Markierung noch Datenbank-Zugangsdaten in `secrets/<id>` oder das Volume `vos-mod-<id>-data` bzw. `vos-db-<id>`, bricht sie vor dem Pull mit `publisher_differs` ab und nennt `remove <id> --purge`. Sonst schreibt sie die Markierung des Dritten, bevor sie Daten anlegt, damit auch die Reste eines gescheiterten Versuchs an ihn gebunden bleiben; eine erfolgreiche Installation löscht sie wieder (dann bindet `state.json`). Ein übernommener Kern kann Module eingetragener Dritter installieren, mit den Rechten aus deren signiertem Manifest; einen Herausgeber hinzufügen oder einen anderen als den des Eintrags erzwingen kann er nicht, denn der Supervisor prüft die Bindung selbst.

### Aufträge: Installieren und Entfernen

`POST /v1/jobs` nimmt höchstens 2 KiB JSON an (`transport` 8 KiB), unbekannte Felder ergeben `400`:

```json
{"action": "install", "module": "imkerei", "version": "2026.10.0", "manifest_sha256": "<64 hex>", "publisher": "vereinos"}
{"action": "install", "module": "imkerei", "version": "2026.10.0", "manifest_sha256": "<64 hex>", "publisher": "vereinos",
 "module_url": "https://imkerei-k7m2qx9a.verein.example", "issuer": "https://verein.example", "client_secret": "<43 Zeichen base64url>"}
{"action": "update", "module": "imkerei", "version": "2026.11.0", "manifest_sha256": "<64 hex>", "publisher": "vereinos"}
{"action": "remove", "module": "imkerei", "purge": true, "confirm": "imkerei"}
{"action": "start", "module": "imkerei"}
{"action": "stop", "module": "imkerei"}
{"action": "backup", "module": "imkerei"}
{"action": "backup", "all": true}
{"action": "transport", "updates": [{"module": "imkerei", "version": "2026.11.0"}]}
```

Mit `--dev-relay-ports` (nur Entwicklung) kommt bei `install` eines Moduls mit `ingress` `"relay_port": <h>` dazu.

- `module_url`, `issuer` und `client_secret` gibt es nur zusammen, nur bei `install` und nur für Module mit `ingress`, sonst `400 invalid_request`. `issuer` ist eine http(s)-Basis-URL (Schema, Host, Port, ohne Pfad); `module_url` hat dasselbe Schema und denselben Port und als Host `<id>-<8 Zeichen>.<Host des Issuers>`, ohne Pfad, Query und Zugangsdaten. `client_secret` passt auf `^[A-Za-z0-9_-]{43}$`. Das Secret landet nur in `secrets/<id>/oidc_client_secret` und erreicht das Modul als Compose-Secret; es steht nie in einer Antwort, im Log, in `GET /v1/jobs`, in `compose.json`, in der Umgebung oder in einem Backup.
- `relay_port` (Zahl) gibt es nur bei `install`, nur wenn `serve` mit `--dev-relay-ports <B>` läuft und nur für Module mit `ingress`; dort ist es Pflicht und muss `B+2k` mit `0 ≤ k < 100` sein. Sonst `400 invalid_request`. Ein übernommener Kern kann so keine Ports außerhalb des Bereichs veröffentlichen lassen.
- `purge` und `confirm` gibt es nur bei `remove` (sonst `400 invalid_request`). Bei `remove` ist `purge` Pflicht (sonst `400 invalid_request`), damit ein fehlendes Feld nie still „Daten behalten“ heißt. Mit `"purge": true` muss `confirm` gleich `module` sein, sonst `400 confirm_mismatch`, und Docker wird nicht gefragt.
- `start`, `stop` und `backup` (Teil 21e) nehmen nur `module`, `backup` stattdessen auch `"all": true`, nie beides und nie `"all": false`. `purge`, `confirm`, die Anmeldedaten und `relay_port` ergeben bei ihnen `400 invalid_request`, ebenso `all` bei jeder anderen Aktion. `backup` läuft immer mit den Standardwerten von `backup create` (Backup-Ordner aus `VOS_BACKUP_DIR` bzw. `/var/backups/vereinos/modules`, Empfängerdatei `/etc/vereinos/backup-recipients.txt`, 14 Tage); Optionen gibt es über den Socket keine.
- `transport` nimmt nur `updates` (siehe [Auftrag `transport`](#auftrag-transport)), jede andere Aktion nie `updates`.
- `install` nur für Katalog-IDs (sonst `404 not_in_catalog`). Das Manifest kommt ausschließlich aus dem Katalog. `--no-pull` und `--allow-rootful` gelten so, wie der Betreiber `serve` gestartet hat.
- **Bindung:** `install` und `update` verlangen `version` (`YYYY.M.N`), `manifest_sha256` (64 kleine Hex-Zeichen) und `publisher` (`vereinos` oder ein [Herausgeber](#kataloge-dritter)) aus `GET /v1/catalog`, sonst `400 invalid_request`; jede andere Aktion nimmt keines davon. Der Supervisor liest den Katalog neu und vergleicht alle drei mit dem Eintrag. Weicht eines ab, etwa weil dazwischen ein neuer signierter Katalog eingespielt wurde oder ein anderer Herausgeber die ID anbietet, antwortet er sofort `409 catalog_differs` und startet keinen Auftrag; das Log nennt Modul, Aktion, Version, Hash und Herausgeber. `install` installiert genau die eben geprüften Manifest-Bytes.
- `update` nimmt `module`, `version`, `manifest_sha256`, `publisher` und optional `consent`: die Liste dessen, was die Administration der Änderung zugestimmt hat, aus `egress`, `image`, `ingress`, `permissions` und `provides`, jedes höchstens einmal (sonst `400 invalid_request`; `consent` bei einem anderen Auftrag ebenso). Der Auftrag läuft wie `vos-supervisor update <id>` ohne Optionen (Empfängerdatei und Backup-Ordner wie bei `backup`, `--no-pull` und `--allow-rootful` wie bei `serve`): Sperrdatei, das Modul muss installiert sein (`not_installed`) und darf kein `update.json` haben (`updating`). Unter der Sperrdatei prüft er Version **und** Hash erneut; kam ein neuer Katalog erst nach der Annahme, endet der Auftrag mit `catalog_differs`, nie mit einer anderen Version. Ändert die neue Version `database` oder kommt eine Oberfläche hinzu bzw. fällt weg, endet er vor dem Pull mit `update_unsupported`. Ist die Menge der Änderungen, die Zustimmung brauchen, nicht genau `consent`, endet er vor dem Pull mit `consent_required`, auch bei Zustimmung zu etwas, das sich nicht ändert. Sonst folgen Backup (bei Datenbank), Pull `<image>@<digest>`, Wechsel und Rückweg wie in [Update](#update). `transport` bindet weiter nur an `version`.
- Ein zu großer Body ergibt `413 too_large`, eine ungültige Aktion `400 invalid_action`, eine ungültige Modul-ID `400 invalid_module`.
- Antwort `202 {"job": {…}}`. Läuft schon ein Auftrag: `409 busy`. Gegen eine gleichzeitige Kommandozeile (auch `backup create` und `backup restore`) schützt die Sperrdatei; ein solcher Auftrag endet mit `locked`.

Ein Auftrag läuft im Hintergrund wie `install`, `remove`, `start`, `stop`, `backup create` bzw. `update` auf der Kommandozeile (dieselben Funktionen, ohne Ausgabe auf stdout), höchstens 15 Minuten, `backup` mit `all` und `update` höchstens 60 Minuten (Annahme: Backup und Pull eines Moduls dauern nicht länger als ein Backup aller Module), `transport` höchstens 60 Minuten und 15 je Update. SIGTERM bricht ihn ab (`interrupted`) und gibt die Sperrdatei frei; weil beide wiederholbar sind, setzt ein neuer Auftrag fort. Danach verwirft `serve` den Zwischenspeicher von `GET /v1/modules`.

`GET /v1/jobs` liefert die letzten höchstens 10 Aufträge, neueste zuerst, nur aus dem Arbeitsspeicher (nach einem Neustart leer):

```json
{"jobs": [{"id": "<32 hex>", "action": "install", "module": "imkerei", "all": false, "purge": false, "state": "failed",
  "code": "pull_failed", "started_at": "2026-10-26T09:00:00Z", "finished_at": "2026-10-26T09:01:12Z"}]}
```

`state` ist `running`, `succeeded` oder `failed`; `code` bei `failed` einer von `locked`, `docker_unavailable`, `rootful`, `pull_failed`, `image_not_found`, `not_pinned`, `digest_mismatch`, `update_not_supported`, `foreign_object`, `start_timeout`, `not_installed`, `updating`, `no_recipients`, `interrupted`, `failed`, `catalog_differs`, `not_newer`, `consent_required`, `update_unsupported`, `publisher_differs`, sonst `""`. `publisher_differs` heißt: Der Katalog bietet ein installiertes Modul von einem anderen Herausgeber an als dem in `state.json`, oder `install` fände behaltene Daten eines anderen Herausgebers (`secrets/<id>/publisher`) vor (siehe [Kataloge Dritter](#kataloge-dritter)). Ein Auftrag `transport` hat zusätzlich `steps` (siehe unten). Ein Backup aller Module hat `"all": true` und `"module": ""`. `updating` heißt: Ein Update des Moduls ist unterbrochen oder wartet auf die Wiederherstellung seines Backups (siehe [Update](#update)); `start` und `backup` lehnen es dann ab. `no_recipients` heißt: Für ein Backup fehlt die Empfängerdatei, oder sie enthält keinen Schlüssel (`backup.ErrNoRecipients`); `backup create` auf der Kommandozeile endet dann weiter mit Exit-Code 2 und dem Hinweis auf `vos-core backup keygen`. Fehlertexte mit Pfaden gehen nur ins Log des Supervisors (`job failed … code=… err=…`), nie über den Socket.

`image_not_found` heißt: Die Registry kennt das Image des Moduls in dieser Version nicht. Der Supervisor erkennt das am Fehlertext des Pulls (ohne Rücksicht auf Groß- und Kleinschreibung: `manifest unknown`, `name unknown`, `not found: manifest`, `pull access denied`, `repository does not exist`, nach den OCI-Fehlercodes `MANIFEST_UNKNOWN`, `NAME_UNKNOWN` und `DENIED`). Das gilt nur für den Pull des Modul-Images; jeder andere Fehler dort, `ImageInspect` danach, `--no-pull` und der Pull von PostgreSQL bleiben `pull_failed`. Die Oberfläche sagt dann nicht, dass die Internetverbindung schuld sei, sondern dass es die Version (noch) nicht gibt.

`not_pinned` heißt: Der Katalog hat für das Modul keine `image.json` (siehe [Katalog](#katalog)), und `serve` läuft ohne `--no-pull`. `digest_mismatch` heißt: Das gezogene Image hat nicht den Digest aus `image.json`; das Modul wurde nicht gestartet. `update_not_supported` heißt: Eine andere Version oder ein anderes Image des Moduls ist installiert; `install` aktualisiert nie. Die Oberfläche verweist dazu auf den Knopf „Auf … aktualisieren“ auf der Karte des Moduls (Auftrag `update`); auf der Kommandozeile geht es mit `vos-supervisor update <id>`.

### Auftrag `transport`

Ein Transport ([Stand – Transport anwenden](stand.md#transport-anwenden)) spielt mehrere Modul-Updates als **ein** Auftrag ein; er schließt wie jeder Auftrag alle anderen aus (`409 busy`).

```json
{"action": "transport", "updates": [{"module": "imkerei", "version": "2026.11.0"}, {"module": "kasse", "version": "2026.11.0"}]}
```

`updates` hat 1 bis 32 Einträge mit genau `module` (Modul-ID) und `version` (Kalenderversion `YYYY.M.N` eines Releases), jedes Modul höchstens einmal; sonst `400 invalid_request`, `400 invalid_module` bzw. `400 invalid_version`. Weitere Felder (`module`, `all`, `purge`, …) ergeben `400 invalid_request`. Der Ablauf:

1. **Vorprüfung ohne Änderung**, je Eintrag unter der Sperrdatei: Das Modul ist installiert (sonst `not_installed`) und hat kein `update.json`, auch nicht in „Restore ausstehend“ (`updating`). Der Katalog hat genau die verlangte Version (`catalog_differs`, auch wenn das Modul im Katalog fehlt) und legt sie mit `image.json` auf einen Digest fest (`not_pinned`, auch mit `--no-pull`). Die Version ist neuer als die installierte (`not_newer`). Das neue Manifest ändert nichts, was eine Zustimmung braucht (Image, Ingress, Rechte, `provides`, Datenbank, `egress`; sonst `consent_required`).
2. **Backup aller Module** wie `backup create --all` mit den Standardwerten. Scheitert es, endet der Auftrag, und kein Modul wurde geändert.
3. **Updates** in der Reihenfolge der Anfrage, jedes wie `vos-supervisor update` unter der Sperrdatei: noch einmal geprüft wie in 1., mit eigenem Backup bei Modulen mit Datenbank, und erst fertig, wenn das Modul danach läuft und nicht neu startet. Beim ersten Fehler rollt das Update dieses Modul selbst zurück (siehe [Update](#update)); ein Modul mit Datenbank bleibt dann in „Restore ausstehend“. Alle weiteren Schritte werden übersprungen, schon erledigte bleiben auf der neuen Version.

`GET /v1/jobs` zeigt für `transport` `"module": ""` und die Schritte, ohne Meldungstexte und Pfade:

```json
{"id": "<32 hex>", "action": "transport", "module": "", "all": false, "purge": false, "state": "failed", "code": "start_timeout",
 "started_at": "…", "finished_at": "…",
 "steps": [{"module": "imkerei", "from": "2026.10.0", "to": "2026.11.0", "state": "failed", "code": "start_timeout"},
           {"module": "kasse", "from": "2026.10.1", "to": "2026.11.0", "state": "skipped", "code": ""}]}
```

`state` eines Schritts ist `pending`, `running`, `succeeded`, `failed` oder `skipped`, `code` nur bei `failed` gesetzt (dieselben Codes wie beim Auftrag); `from` ist `""`, bis die Vorprüfung die installierte Version gelesen hat. Scheitert das Backup, sind alle Schritte `skipped`, und der Code steht nur am Auftrag. Der Auftrag dauert höchstens `60 min + 15 min × Zahl der Updates`. Das Log des Supervisors nennt je Schritt Modul, Version und Code, nie Konfigurationswerte.

### Wer den Socket nutzen darf

`serve` holt unter Linux bei jeder Verbindung `SO_PEERCRED` (über `http.Server.ConnContext`) und lässt nur zwei Fälle zu: die eigene UID oder, mit `--socket-group`, die effektive GID gleich der Socket-Gruppe. Alles andere ergibt `403 peer_not_allowed`, auch für `GET`, und eine Log-Zeile mit UID und PID. Das schützt auch bei falsch gesetzten Dateirechten. Auf anderen Systemen bleiben `GET`-Anfragen offen, `POST` endet ohne `--allow-unverified-peer` mit `403 peer_unverified` (unter macOS bräuchte die Prüfung `golang.org/x/sys`). Danach muss die Anfrage an den Host `supervisor` gehen (der Kern ruft `http://supervisor/…`) und darf weder `X-Forwarded-Proto` noch `X-Forwarded-Host` tragen, sonst `403 not_for_supervisor`. Der Ingress des Kerns behält den Host des Besuchers und setzt beide Header immer: Eine Besucher-Anfrage, die ein übernommenes Relay per Symlink auf diesen Socket umlenkt, startet so nie einen Auftrag.

### Verwaltung im Kern

Die Oberfläche (**Verwaltung → Module**) nutzt diese Endpunkte des Kerns, alle mit dem Recht `core.modules.manage` (siehe [Rollen](rollen.md)):

| Endpunkt | Wirkung |
| --- | --- |
| `GET /api/v1/modules/catalog` | Katalog des Supervisors, nach Prüfung mit denselben Feldern wie `GET /v1/catalog` (siehe [Katalog](#katalog)) |
| `GET /api/v1/modules/jobs` | letzte Aufträge, mit `steps` bei `transport`; auch mit `core.transport.apply` allein, damit `vos stand apply` den Transport verfolgen kann |
| `POST /api/v1/modules/{id}/install` | Auftrag `install`, Body `{"version": "<YYYY.M.N>", "manifest_sha256": "<64 hex>", "publisher": "<herausgeber>"}` aus dem Katalog |
| `POST /api/v1/modules/{id}/update` | Auftrag `update`, Body wie bei `install`, dazu optional `"consent": [...]` (siehe [Update mit Zustimmung](#update-mit-zustimmung); in der Oberfläche der Knopf „Auf … aktualisieren“ der Modulübersicht) |
| `POST /api/v1/modules/{id}/remove` | Auftrag `remove`, Body `{"purge": false}` oder `{"purge": true, "confirm": "<id>"}` |
| `POST /api/v1/modules/{id}/start` | Auftrag `start`, leerer Body (21e) |
| `POST /api/v1/modules/{id}/stop` | Auftrag `stop`, leerer Body (21e) |
| `POST /api/v1/modules/backups` | Auftrag `backup`, Body `{"module": "<id>"}` oder `{"all": true}` (21e) |

`start`, `stop` und `backup` verhalten sich je nach Weg verschieden. Aus dem Browser gilt dasselbe wie bei `install` und `remove`: ohne frische Bestätigung `403 reauth_required`, sonst startet der Auftrag sofort. Die Modulübersicht zeigt dafür je verwaltetem Modul **Starten** oder **Anhalten** und **Sichern** sowie **Alle Module sichern** (siehe [Hilfe](hilfe/de/module.md#starten-anhalten)). Über `core.sock` eines Web-Terminals startet nie ein Auftrag: Der Kern legt eine Bestätigung an, die der Browser neben dem Terminal zeigt (siehe [Supervisor-Befehle in der Shell](#supervisor-befehle-in-der-shell)).

**Backups:** `GET /api/v1/modules/backups[?module=<id>]` listet die Modul-Backups des Supervisors, mit denselben Rechten wie `GET /api/v1/modules` (`core.system.read` oder `core.modules.manage`, ohne frische Bestätigung). Antwort wie bei `GET /v1/backups`. Den Filter auf ein Modul setzt der Kern; eine ungültige ID ergibt `400 invalid_request`. Die Antwort des Supervisors prüft der Kern: Jeder Dateiname muss nach `backup.ParseFileName` ein Backup genau des genannten Moduls sein, die Größe ist mindestens 0, es gibt höchstens 200 Einträge. Sonst verwirft er die ganze Antwort (`503 supervisor_unavailable`). Andere Felder, etwa ein Pfad, gibt er nie weiter. Ohne `supervisor_socket` kommt `503 supervisor_off`. Weil der Endpunkt nur liest, schreibt er keinen Eintrag ins Prüfprotokoll, wie `GET /api/v1/modules`. Personenbezogene Daten kommen nicht vor: Die Dateinamen enthalten nur Modul-ID und Zeit.

Die `POST`-Endpunkte verlangen eine frische Bestätigung (`403 reauth_required`), dann prüft der Kern ID und `confirm` (`400 invalid_module`, `400 confirm_mismatch`). Bei `install` und `update` ist der Body streng: genau `version`, `manifest_sha256` und `publisher` (bei `update` dazu `consent`), unbekannte Felder oder ein anderes Format ergeben `400 invalid_request`; `publisher` muss `vereinos` oder ein Herausgeber-Name sein (gleiche Regel wie im Supervisor). Den Herausgeber gibt der Kern nur weiter, prüfen tut ihn der Supervisor gegen seinen Katalog. Vor `Prepare` und `Register` (also bevor ein OIDC-Client entsteht) holt der Kern das Manifest über `GET /v1/catalog/{id}`, rechnet den SHA-256 über genau diese Bytes und vergleicht Version und Hash mit dem Body; weicht eines ab, antwortet er `409 catalog_differs` und fragt den Supervisor nicht nach einem Auftrag. Der Client bekommt so nur die Rechte des Manifests, das die Administration gesehen hat. Der Supervisor prüft beim Anlegen und beim Update unter der Sperrdatei noch einmal. Die Antwort auf `install` hat zusätzlich `"sign_in_failed": true`, wenn der Kern die Anmeldung nicht speichern konnte (siehe unten). Ohne `supervisor_socket` antworten alle vier mit `503 supervisor_off`, antwortet der Supervisor nicht oder falsch, mit `503 supervisor_unavailable`; `409 busy`, `409 catalog_differs` und `404 not_in_catalog` reicht der Kern durch. Antworten des Supervisors prüft er wie oben: höchstens 256 KiB und 3 Sekunden, IDs als Modul-IDs, Rechte nach Muster, Zustände und Codes aus festen Listen.

**Prüfprotokoll:** Der Kern schreibt drei Einträge je Auftrag, alle mit Ziel `module/<id>`, ein Backup aller Module mit Ziel `modules/all`:

1. `module.install_requested`, `module.remove_requested`, `module.start_requested`, `module.stop_requested`, `module.backup_requested` bzw. `module.update_requested` (Akteur das Konto, Detail `via` = `web` oder `terminal`, bei `install` und `remove` `purge`, bei `backup` `all`, bei `install` und `update` `version`, `manifest_sha256` und `publisher`, bei `update` `consent` (sortiert, mit Komma getrennt, `""` ohne), über das Terminal `terminal` = ID der Sitzung aus `terminal.started`; nie die Befehlszeile), **bevor** er den Supervisor fragt. Lässt sich der Eintrag nicht schreiben, antwortet er `500 internal` und ruft den Supervisor gar nicht auf: Kein Auftrag läuft ohne Eintrag mit Akteur.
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

#### Update mit Zustimmung

Ändert eine neue Version eines Moduls Rechte (`permissions`), `provides`, `egress`, `ingress` (Port, Pfad) oder `image`, stimmt die Administration im selben Aufruf von `POST /api/v1/modules/{id}/update` zu: `{"version": "…", "manifest_sha256": "…", "publisher": "…", "consent": ["permissions", …]}`. Erlaubt sind `image`, `ingress`, `permissions`, `provides` und `egress`, jedes höchstens einmal; fehlt `consent`, gilt `[]`. Ein unbekannter Wert oder ein doppelter ergibt `400 invalid_request`, `database` gleich `409 update_unsupported`, beides ohne Eintrag im Prüfprotokoll und ohne Auftrag. Es bleibt bei `core.modules.manage` mit frischer Bestätigung. Eine gespeicherte Zustimmung, die später ohne Bestätigung einen Auftrag auslöst, gibt es nicht. Vorbild sind YunoHost (neue Berechtigungen erst nach erfolgreichem Upgrade) und der Home-Assistant-Supervisor (geänderte Rechte vor dem Update zeigen).

Reihenfolge im Kern:

1. `module.update_requested` mit Detail `consent`.
2. Bindung prüfen wie bei `install`: Manifest über `GET /v1/catalog/{id}`, Version und SHA-256 der Bytes (sonst `409 catalog_differs`, ohne Zeile und ohne Zustimmung im Protokoll). Führt der Supervisor das Modul laut `GET /v1/modules` nicht, antwortet der Kern `409 not_installed`; läuft es schon in dieser Version, `409 not_newer`; beides ebenso ohne Zeile; ohne Antwort des Supervisors `503 supervisor_unavailable`. Ein Update muss die Version wechseln, sonst ließe sich ein unbekannter Auftrag (siehe Abgleich) nicht an der Version erkennen.
3. Hat das Modul schon eine Zeile in `module_update_consents`, gleicht der Kern sie zuerst ab (siehe unten). Bleibt sie stehen, antwortet er `409 busy`.
4. Er speichert die Zeile: Modul, Version, die installierte Version (`from_version`), `manifest_sha256`, **die geprüften Manifest-Bytes**, die Änderungen, das Konto und den Zeitpunkt. Jedes Update des Kerns bekommt eine Zeile, auch eines ohne Zustimmung; so ziehen Version und Name im gespeicherten Manifest des Clients mit. Ist `consent` nicht leer, folgt `module.update_consented` (Akteur das Konto, Ziel `module/<id>`, Details `via`, `version`, `manifest_sha256`, `changes`). Scheitert eines davon, antwortet er `500 internal`, und es gibt keinen Auftrag.
5. Auftrag `update` mit `consent` beim Supervisor. Lehnt er ab, löscht der Kern die Zeile; sonst trägt er die `job_id` ein und schreibt `module.job_started`. Von 3. bis zum Eintragen der `job_id` gleicht der Kern keine Zeile ab.

Nimmt der Supervisor ein `install` oder `remove` desselben Moduls an, löscht der Kern dessen Zeile: Das früher zugestimmte Manifest überschreibt nie das eines neu installierten Moduls.

Der Supervisor prüft unter der Sperrdatei noch einmal Version, Hash und die Menge der Änderungen gegen die gespeicherte `module.json` (siehe [Update](#update), Schritt 3).

**Abgleich** (`settleUpdates`): bei `GET /api/v1/modules/jobs` (nach `module.job_finished`), einmal beim Start des Kerns und vor einem neuen Update desselben Moduls. Je Zeile:

- Auftrag `succeeded`, oder der Auftrag ist dem Supervisor unbekannt (etwa nach seinem Neustart, nach mehr als 10 neueren Aufträgen oder ohne eingetragene `job_id`) und das Modul läuft in der Version der Zeile, die nicht `from_version` ist (eine Zeile mit leerem `from_version` gilt so nie als erfolgreich), ohne offenes Update: Der Kern übernimmt die gespeicherten Manifest-Bytes für den OIDC-Client (`oidc.SetManifestTx`: nur das Manifest, Secret und Redirect-URIs bleiben; dieselben Prüfungen wie beim Einrichten, auch dass kein anderer Client einen Zähler aus `provides.counters` hat; Eintrag `oidc.client_set` mit dem Konto als Akteur) und lädt die Module neu. Danach ist die Zeile weg. Ein Modul ohne Client (ohne Oberfläche) ist kein Fehler; der Upstream bleibt, `ingress.path` gilt über das Manifest. Scheitert die Übernahme, bleibt die Zeile, und der nächste Abgleich versucht es erneut. Das Log nennt Modul, Version, Hash und Fehler einmal je Zeile als Fehler (bis zum Neustart des Kerns), die Wiederholungen nur auf Stufe Debug; sonst schriebe jede Abfrage der Aufträge denselben Fehler.
- Auftrag `failed`: Die Zeile geht, die Rechte bleiben unverändert, auch wenn das Modul inzwischen in der Version der Zeile läuft.
- Sonst wartet die Zeile; nach 7 Tagen geht sie ohne Übernahme (Log mit Modul und Version).

Ein Rollback heißt im Kern also immer: nichts übernehmen. Neue Rechte bekommt ein Modul erst **nach** dem erfolgreichen Update, nie hat die alte Version schon die neuen. Entzieht eine neue Version Rechte, hat sie bis zum Abgleich (spätestens beim nächsten Blick auf die Aufträge) noch die alten; das sind höchstens die Rechte, die die vorige Version schon hatte.

**Nicht möglich** (`update_unsupported`): eine andere `database` (bräuchte eine Migration der Daten) und eine Oberfläche, die hinzukommt oder wegfällt (bräuchte `Prepare` mit neuem Secret bzw. das Entfernen des Clients). Solche Versionen bleiben bis zu einer späteren Stufe abgelehnt. Der Terminal-Befehl `vos-supervisor update` gibt nie eine Zustimmung mit.

**Neu laden** (`reloadModules`): Der Kern liest Ingress-Einträge und OIDC-Clients, baut Rechte-Katalog, Routen, Topbar und Adressen vollständig neu und tauscht erst dann: zuerst den Rechte-Katalog, dann einen gemeinsamen Schnappschuss für Proxy, Topbar, Kacheln, Kalender, Benachrichtigungen und `GET /api/v1/modules`. Schlägt etwas fehl, bleibt der alte Stand. Unveränderte Module behalten Verbindungen und Circuit-Breaker; bei entfernten werden die freien Verbindungen geschlossen, laufende Anfragen laufen zu Ende. Änderungen über `vos-core oidc-client set` und `vos-core ingress set` brauchen weiter einen Neustart.

**Prüfen von Hand:** `vos-supervisor serve --socket /tmp/vs/s.sock --dir ./.supervisor --catalog modules --no-pull --allow-rootful` (Ordner `/tmp/vs` mit `0700`; außerhalb von Linux zusätzlich `--allow-unverified-peer`), Kern mit `VOS_SUPERVISOR_SOCKET=/tmp/vs/s.sock` starten. Auf der Seite **Verwaltung → Module** ein Modul hinzufügen; es zeigt „läuft“ und den Verbrauch, nach `vos-supervisor stop <id>` und „Aktualisieren“ (spätestens nach 10 Sekunden) „angehalten“. Mit `curl --unix-socket /tmp/vs/s.sock http://supervisor/v1/jobs` lassen sich die Antworten direkt ansehen; ein anderer Host als `supervisor` ergibt `403`.

## Härtung

Jedes Modul ist ein eigenes Compose-Projekt `vos-<id>` mit einem Dienst, bei `database: "postgres"` mit einem zweiten Dienst `db` (siehe unten). Die Compose-Datei erzeugt der Supervisor als JSON (`compose.json`; Compose liest JSON wie YAML):

| Einstellung | Wert |
| --- | --- |
| `image` | `<image>@sha256:…` bzw. die Image-ID; ein Tag allein wird nie gestartet |
| `user` | `65532:65532` (ohne Rechte, wie `nonroot` in Distroless-Images) |
| `read_only` | `true`; beschreibbar sind nur `/tmp` und ggf. `/data` |
| `cap_drop` | `ALL` |
| `security_opt` | `no-new-privileges:true` |
| `pids_limit`, `init` | `256`, `true` |
| `mem_limit`, `memswap_limit` | `resources.memory_mb` MiB, beide gleich: kein Swap |
| `cpus` | `resources.cpu` |
| `tmpfs` | `/tmp`, 16 MiB, `noexec,nosuid,nodev` |
| Netz | eigenes Netz `vos-mod-<id>`, `internal: true` bei `egress: false`. Bei `egress: true` darf das Modul ins Internet; `install` warnt dann. Kein Netz zu anderen Modulen oder zum Kern; ein Modul mit `ingress` erreicht den Kern nur über sein Relay unter `http://core:8080` (siehe [Relay](#relay)). |
| `ports` | keine: Am Host wird nichts veröffentlicht. Die Oberfläche erreicht der Kern über das [Relay](#relay) und einen Unix-Socket (nur in der Entwicklung mit Docker Desktop veröffentlicht das Relay einen Port auf 127.0.0.1, das Modul nie). |
| Volume | nur bei `database: "sqlite"`: `vos-mod-<id>-data` unter `/data`. Das Image sollte `/data` mit Eigentümer `65532` anlegen, damit das Modul hineinschreiben kann. |
| `restart` | `unless-stopped` |
| Logging | `json-file`, `max-size: 10m`, `max-file: 3` |
| Labels | `org.vereinos.module=<id>`, `org.vereinos.version=<version>` |
| Umgebung | `VOS_MODULE_ID` und `VOS_MODULE_VERSION`, bei `postgres` zusätzlich `VOS_DB_*` (siehe unten), bei `ingress` `VOS_CORE_URL=http://core:8080`, mit Anmeldung `VOS_MODULE_URL`, `VOS_OIDC_*` (siehe [Relay](#relay)). Passwörter und Secrets stehen nie in der Umgebung. |

Module erhalten weder den Docker-Socket noch Ordner des Hosts; bei `postgres` die Datei `db_password` und mit Anmeldung `oidc_client_secret`, beide read-only.

Die `compose.json` entsteht bei `install` und bei jedem `update` neu (siehe [Update](#update), Schritt 9). Eine geänderte Härtung in einer neuen Supervisor-Version gilt für ein installiertes Modul also ab seinem nächsten Update **oder** ab `compose refresh` (siehe [Härtung nachziehen](#härtung-nachziehen)); bis dahin läuft es mit den Einstellungen seiner letzten Installation, seines letzten Updates bzw. Refreshs.

## Relay

Ein Modul mit Oberfläche (`ingress`) lauscht in seinem eigenen Netz auf `ingress.port`; daran ändert sich nichts. Damit der Kern es erreicht, bekommt das Compose-Projekt einen zweiten Dienst **`vos_relay`**: Er lauscht auf `<ingress_dir>/<id>/http.sock` und reicht jede Verbindung an `<id>:<ingress.port>` weiter. Der Kern spricht den Socket als Upstream an (Vorbild: Ingress des Supervisors von Home Assistant, Socket-Aktivierung bei Podman rootless).

**Rückweg.** Dasselbe Relay führt umgekehrt vom Modul zum Kern: Es lauscht im Netz `vos-mod-<id>` unter dem Alias `core` auf TCP-Port 8080 und reicht jede Verbindung an `<ingress_dir>/<id>/core.sock` weiter. Diesen Socket legt der **Kern** an, je Modul einen; welcher Socket eine Anfrage bekommt, ist die Identität des Moduls (siehe [Ingress, „Rückweg“](ingress.md#rückweg)). Das Modul erreicht den Kern so unter `VOS_CORE_URL=http://core:8080`, auch mit `egress: false` (Vorbild: `http://supervisor/core/api` bei Home Assistant). Der Alias `core` kollidiert nie mit einem Modul, denn die ID `core` ist reserviert; Port 8080 ist unprivilegiert.

**Warum ein Socket und kein Port:** Docker veröffentlicht keine Ports von Containern, die nur in `internal`-Netzen hängen (moby#36174), und so sind Module mit `egress: false` angebunden. Ein Port auf 127.0.0.1 wäre außerdem für jeden lokalen Benutzer erreichbar, an der `/vos`-Sperre und der Header-Bereinigung des Ingress vorbei. Den Pfad des Sockets leitet der Kern ab, er wird nicht gemeldet.

**Ordner.** `<ingress_dir>` ist bei `serve` `dirname(--socket)/ingress`, im Paket also `/run/vereinos-supervisor/ingress`; das ist auch der Standard von `--ingress-dir`. `install` legt ihn mit `0750` an (die Gruppe `vereinos` kommt beim Anlegen über das setgid-Bit des Elternordners; selbst setzt der Supervisor kein setgid-Bit, das verbietet `RestrictSUIDSGID=` der Unit) und prüft ihn wie den Socket-Ordner: echtes Verzeichnis, eigener Benutzer, für die Gruppe nicht schreibbar, kein Zugriff für andere, sonst Exit-Code 2. `<id>/` bekommt `01733`: Das Relay (UID 65532, am Host unter rootless Docker eine Sub-UID, also „andere“) legt darin `http.sock` an, der Kern `core.sock` (im Paket ist er dort ebenfalls „andere“: `<id>/` bekommt die Gruppe des Supervisors, weil `ingress/` kein setgid-Bit trägt). Das Sticky-Bit verhindert, dass einer den Socket des anderen löscht oder umbenennt; nur der Supervisor als Eigentümer des Ordners darf beide löschen (`remove`). `RestrictSUIDSGID=` der Unit verbietet nur setuid und setgid, das Sticky-Bit ist erlaubt. `install`, `start` und `serve` setzen den Modus auch bei einem vorhandenen Ordner, ein `0713`-Ordner einer älteren Version bekommt ihn also beim nächsten Start. Andere lokale Benutzer hält der Elternordner fern. Das Relay sieht nur den Ordner seines Moduls, das Modul gar keinen.

**Nach einem Neustart des Servers** ist `/run` leer: tmpfiles legt `/run/vereinos-supervisor` neu an, die Socket-Ordner fehlen aber, und Docker kann die Relays nicht starten („no such file or directory“). Darum legt `serve` beim Start für jedes installierte Modul mit Relay `<ingress_dir>/<id>` wieder an (Pfad aus seiner `compose.json`) und startet das Relay neu (`docker compose … up -d --no-deps vos_relay`), wenn das Modul läuft und sein Relay nicht. Ein angehaltenes Modul bleibt angehalten. Dasselbe macht `start` für sein Modul. Unter rootless Docker sieht `dockerd` neue Ordner unter `/run/vereinos-supervisor`, weil es den Ordner beim Start (`--copy-up=/run` von rootlesskit) schon gibt; Änderungen an den Units waren dafür nicht nötig.

**Programm.** Das Relay ist das Programm `vos-supervisor` selbst mit dem internen Befehl `relay --listen /run/vos-ingress/http.sock --to <id>:<port> --core-listen :8080 --core-to /run/vos-ingress/core.sock` (`--core-listen` gibt es nur zusammen mit `--core-to`; ohne beide gibt es keinen Rückweg). In der Entwicklung mit Docker Desktop ersetzen `--listen-tcp <[host]:port>` und `--core-to-tcp <host:port>` die beiden Sockets; je Strecke gilt genau eines, sonst Exit-Code 2 (siehe [Relay über TCP](#module-mit-oberfläche-relay-über-tcp)):

- Umask 0, der Socket bekommt `0666` (der Kern ist für den Container ein fremder Benutzer; den Zugriff regeln die Ordner). Eine alte Datei am Pfad ersetzt es nur, wenn sie ein Socket ist; sonst Exit-Code 2.
- Je Verbindung zum Modul: Verbindungsaufbau mit 2 Sekunden Zeitlimit, Kopieren in beide Richtungen mit Half-Close, höchstens 64 Verbindungen zugleich (die 65. wartet).
- Je Verbindung zum Kern: dasselbe zum festen Pfad `core.sock`, höchstens 16 Verbindungen zugleich (die 17. wartet). Fehlt `core.sock` (der Kern läuft nicht oder hat das Modul noch nicht übernommen), schließt das Relay die Verbindung und läuft weiter; die nächste klappt, sobald der Socket da ist.
- SIGTERM beendet beide Strecken: Der Socket schließt (die Datei verschwindet), laufende Verbindungen haben bis zu 5 Sekunden.
- Ins Log kommen weder Adressen noch Inhalte, nur die Art eines Fehlers (etwa `connection refused`).

**Image.** `install` importiert das eigene, statisch gebundene Programm (`os.Executable()`) per `docker import` als Image aus genau einer Datei `/vos-supervisor` (Eigentümer root, `0755`, `ENTRYPOINT ["/vos-supervisor"]`) mit dem Tag `vos-relay:<12 Hex-Zeichen des SHA-256>`. Gibt es das Image schon, nutzt er es wieder. Kein Pull, keine fremde Lieferkette. Alte `vos-relay`-Images räumt er noch nicht auf.

**Härtung von `vos_relay`:**

| Einstellung | Wert |
| --- | --- |
| `image` | die Image-ID (`sha256:…`) |
| `user`, `read_only`, `cap_drop`, `security_opt`, `init` | wie beim Modul: `65532:65532`, `true`, `ALL`, `no-new-privileges:true`, `true` |
| `mem_limit` = `memswap_limit`, `cpus`, `pids_limit` | 32 MiB, `0.25`, `32` |
| Netz | nur `vos-mod-<id>`, dort mit dem Alias `core`; das Relay verbindet nur fest zu `<id>:<port>` und zu `/run/vos-ingress/core.sock` |
| DNS | `dns_search: ["."]`, `dns_opt: ["ndots:1"]`: `<id>` wird nur im eigenen Netz aufgelöst (siehe unten, „Namen nur im eigenen Netz“) |
| `ports` | keine; Port 8080 ist nur im Netz des Moduls erreichbar (über TCP in der Entwicklung: `127.0.0.1:<h>`, siehe [Entwicklung mit Docker Desktop](#module-mit-oberfläche-relay-über-tcp)) |
| Mount | genau einer: `<ingress_dir>/<id>` nach `/run/vos-ingress` (über TCP keiner) |
| Labels | `org.vereinos.module`, `org.vereinos.version`, `org.vereinos.role=ingress` |

Der Name `vos_relay` enthält einen Unterstrich, kann also nie eine Modul-ID sein, und der Containername `vos-<id>-vos_relay-1` keinem Modul gehören. `install` und `start` warten auch, bis `vos_relay` läuft. Seine Grenzen und sein Verbrauch zählen in der Übersicht nicht zum Modul: Das Relay gehört zur Plattform wie der Ingress, und die Zahlen bleiben die aus dem Manifest.

**Anmeldung.** Kommt der Auftrag mit Anmeldung vom Kern, bekommt das Modul:

| Variable | Wert |
| --- | --- |
| `VOS_MODULE_URL` | seine Adresse, z. B. `https://imkerei-k7m2qx9a.verein.example` |
| `VOS_OIDC_ISSUER` | `public_url` des Kerns |
| `VOS_OIDC_CLIENT_ID` | die Modul-ID |
| `VOS_OIDC_CLIENT_SECRET_FILE` | `/run/secrets/oidc_client_secret` (Compose-Secret aus `secrets/<id>/oidc_client_secret`) |

Ein neues Secret ändert das Label `org.vereinos.sign-in` (eine Zufallszahl, nicht aus dem Secret abgeleitet), damit Compose das Modul neu erzeugt und es das neue Secret liest. Was das Modul damit tut, beschreibt [Anmeldung für Module](module-anmeldung.md).

**Umgebung des Rückwegs:** Jedes Modul mit `ingress` bekommt `VOS_CORE_URL=http://core:8080`, unabhängig von `egress` und von der Anmeldung. Die Compose-Datei eines Moduls ohne `ingress` bleibt byte-gleich.

**Namen nur im eigenen Netz:** Der Name `core` darf nie bei den DNS-Servern des Hosts landen. Mit einer Suchdomäne des Hosts (`search example.org`) würde aus `core` sonst `core.example.org`, und Client-Secret, Code und `code_verifier` gingen dorthin, etwa wenn das Relay gerade neu startet und der Alias fehlt. Darum bekommt der Moduldienst mit `ingress`:

- `dns_search: ["."]`: keine Suchdomänen, `/etc/resolv.conf` im Modul hat keine `search`-Zeile.
- `dns_opt: ["ndots:1"]`: Ist `ndots` ausdrücklich gesetzt, beantwortet Dockers eingebauter Resolver (127.0.0.11) Namen ohne Punkt selbst und reicht sie nicht an den Host weiter. Ohne die Option fragt er den Host auch nach `core.`, und ein Resolver im lokalen Netz (Router, dnsmasq, LLMNR) könnte ein Gerät namens `core` nennen.
- `depends_on: {vos_relay: {condition: service_started}}`: Das Relay und damit der Alias sind da, bevor das Modul startet.

Fehlt das Relay doch einmal, schlägt die Namensauflösung fehl; das Modul versucht es später erneut.

Dasselbe gilt in der Gegenrichtung: Das Relay löst `<id>` aus `--to <id>:<port>` auf. Läuft das Modul gerade nicht, hätte Docker sonst `<id>.example.org` beim Host erfragt, und die Anfragen der Oberfläche samt Kopfzeilen der Nutzer wären dorthin gegangen. Darum bekommt auch `vos_relay` `dns_search: ["."]` und `dns_opt: ["ndots:1"]` (ohne `depends_on`, es startet zuerst); fehlt das Modul, schlägt die Verbindung fehl, und der Kern antwortet mit einem Fehler.

Suchdomänen aus und `ndots` gesetzt reicht; eine feste Adresse für das Relay (`extra_hosts`) bräuchte feste Subnetze je Modulnetz. Module mit `egress: false` betrifft das ohnehin nicht, ihr Netz ist `internal`, und Docker fragt dort keinen Server außerhalb.

**Grenzen:** Unter Docker Desktop (macOS, Windows) gehen Unix-Sockets nicht über die Grenze der VM: Weder Oberfläche noch Rückweg funktionieren dort mit Sockets; für die Entwicklung gibt es dort das [Relay über TCP](#module-mit-oberfläche-relay-über-tcp). Unter Linux gehen die Sockets auch mit rootful Docker und `--allow-rootful`. Den Rückweg bekommt ein Modul mit seiner `compose.json`: Ein vor dieser Version installiertes Modul bekommt ihn erst nach Entfernen und erneuter Installation (vor dem ersten Release gibt es keine Bestandsanlagen).

## Terminal

Admins sollen `vos`-Befehle ausführen können, ohne SSH auf dem Server zu haben (#21). Das Terminal ist der heikelste Zugang im System, deshalb steht zuerst die Grenze (Teil 21a): Je Sitzung startet `serve` einen **Wegwerf-Container** mit einer BusyBox-Shell und `vos`. Er hat kein Netz, keinen Docker-Socket, keinen Supervisor-Socket und keine Daten des Hosts. Der einzige Weg hinaus ist `core.sock`; dort entscheidet der Kern mit einem Token, das nur für dieses Terminal gilt. Den Kern mit WebSocket beschreibt [Kern: WebSocket und `core.sock`](#kern-websocket-und-coresock) (21b). Die Seite im Browser beschreibt [Oberfläche](#oberfläche-verwaltungterminal) (21c), die Befehle `vos-supervisor` in der Shell [Supervisor-Befehle in der Shell](#supervisor-befehle-in-der-shell) (21d lesend, 21e `start`, `stop` und `backup create` mit Bestätigung im Browser). Sie setzen auf genau diese Schnittstelle auf. Vorbilder: Cockpit (eigene schmale Brücke statt SSH), das Add-on „Terminal & SSH“ von Home Assistant (eigener Container, `ha`-Befehle über die Supervisor-API mit Token), `kubectl debug` (Wegwerf-Shell).

**Entscheidungen des Maintainers (2026-11-10):**

1. Die Shell bekommt BusyBox **ohne Netz** (die Applet-Liste füllt nur `/bin` und ist keine Grenze, siehe [Restrisiken](#restrisiken)), `vos` mit den API-Rechten des Kontos und später (21d) eine feste Liste von `vos-supervisor`-Befehlen, die über den Kern laufen. Ergänzt am 2026-11-10: `busybox-static` bleibt, obwohl es jedes Applet über seinen Namen ausführt. Eine eigene BusyBox ohne diesen Modus kostete die Sicherheitsupdates über Debian und brächte eine eigene Pflegepflicht nach CRA. Geprüft wird deshalb: `wget` und `nc` scheitern, weil es außer dem Kern kein Netz gibt.
2. Befehle und Eingaben kommen nie ins Prüfprotokoll und in kein Log. Protokolliert werden nur Start, Ende, Dauer, Grund und Byte-Zahlen.
3. `@xterm/xterm` und `github.com/coder/websocket` sind für 21b/21c erlaubt. 21a bringt keine neue Go-Abhängigkeit, nur das Debian-Paket `busybox-static`.

### Image

`vos-terminal:<12 Hex-Zeichen des SHA-256 über das Archiv>` entsteht wie das Relay-Image per `docker import` aus einem im Speicher gebauten tar, ohne Pull:

| Pfad | Herkunft |
| --- | --- |
| `/bin/busybox` | `/bin/busybox` des Hosts aus dem Debian-Paket `busybox-static` (Abhängigkeit des Pakets; Sicherheitsupdates kommen über Debian, das nächste `POST` baut dann ein neues Image) |
| `/bin/<applet>` | Symlinks auf `busybox` (Bequemlichkeit, keine Grenze), nur für die feste Liste in [`terminal_applets.go`](../core/internal/supervisor/terminal_applets.go): `sh ls cat less more grep sed awk head tail wc sort uniq cut tr env date clear printf echo test [ true false mkdir rm cp mv vi find xargs basename dirname id pwd sleep stty reset` |
| `/usr/bin/vos` | `vos` neben dem eigenen Programm (`/usr/bin/vos`) |
| `/usr/bin/vos-supervisor` | Symlink auf `vos`, das unter diesem Namen nur die Befehle aus [Supervisor-Befehle in der Shell](#supervisor-befehle-in-der-shell) anbietet |
| `/vos-supervisor` | das eigene Programm, nur als Einstiegspunkt (`ENTRYPOINT ["/vos-supervisor", "terminal-agent"]`), nicht im `PATH` |

Dazu leere Ordner für die Mounts. Alle Dateien gehören root, die Zeit ist fest, gleiche Programme ergeben also dasselbe Image. Alle drei Programme müssen statisch gebundene Linux-Programme sein. Fehlt eines (etwa `/bin/busybox` ohne `busybox-static`), antwortet `POST` mit `503 terminal_unavailable`; `serve` läuft weiter. Ein Test prüft, dass die Applet-Liste nichts aus einer Sperrliste nach `/bin` legt (Netz: `wget`, `nc`, `telnet`, `ftp*`, `ping`, `ip`, `ifconfig`, `httpd`, ssh-artige; `su`, `mount`, `chroot`, Laden von Kernel-Modulen). `serve` baut das Image schon beim Start im Hintergrund, damit das erste `POST` nicht darauf wartet.

### Container

`docker run --rm -d` ohne Compose, Name `vos-term-<tid>` (`<tid>`: 16 zufällige Hex-Zeichen), Image über seine ID:

| Einstellung | Wert |
| --- | --- |
| Netz | `--network none` (nur `lo`) |
| Benutzer, Dateisystem | `--user 65532:65532`, `--read-only` |
| Rechte | `--cap-drop ALL`, `--security-opt no-new-privileges:true`, `--init` |
| Grenzen | `--pids-limit 64`, `--memory 64m --memory-swap 64m`, `--cpus 0.5` |
| tmpfs | `/tmp` 16 MiB und `/home` 8 MiB (Eigentümer 65532), beide `noexec,nosuid,nodev` |
| Log | `--log-driver none` |
| Mount | genau einer: `<run>/terminal/<tid>` nach `/run/vos-terminal` |
| Labels | `org.vereinos.role=terminal`, `org.vereinos.terminal=<tid>` |

`<run>` ist der Ordner des Sockets von `serve`, im Paket `/run/vereinos-supervisor`. `<run>/terminal` bekommt `0750` wie `ingress/`, `<tid>/` zuerst `01733` wie die Ingress-Ordner: Der Agent (UID 65532, unter rootless Docker eine Sub-UID, also „andere“) legt darin `pty.sock` an. Sobald der Socket da ist, nimmt `serve` „anderen“ das Schreibrecht (`01731`). Die Shell kann so weder Dateien in `/run` des Hosts schreiben (ein tmpfs im Arbeitsspeicher) noch Sockets ersetzen; der Kern (Gruppe) legt `core.sock` weiterhin an. Zugriff auf `pty.sock` hat nur die Gruppe `vereinos` über den Elternordner (2750), wie bei den Relays.

### Agent und Rahmenformat

Der interne Befehl `vos-supervisor terminal-agent` ist der Einstiegspunkt im Container (nur Standardbibliothek und `syscall`, PTY über `/dev/ptmx`). Er nimmt keine Optionen. Er:

- lauscht auf `/run/vos-terminal/pty.sock` (`0666`; gibt es die Datei schon, endet er: ein Agent, eine Sitzung) und nimmt **genau eine** Verbindung an; danach schließt er den Listener;
- leitet `127.0.0.1:8300` im Container an `/run/vos-terminal/core.sock` weiter (Code des Relays, höchstens 16 Verbindungen). Den Socket legt der Kern an (21b). So erreicht `vos` den Kern über seine Standardadresse, ohne Änderung;
- schreibt nach dem Init-Rahmen `~/.config/vereinos/session.json` (`0600`) für `http://127.0.0.1:8300` mit dem Token, gültig bis zur Höchstdauer der Sitzung, und startet erst danach `/bin/sh -l` (ash) in einer PTY als Leiter einer eigenen Sitzung, in `/home` mit nur `HOME=/home`, `PATH=/bin:/usr/bin` und `TERM=xterm-256color`. Das Token sieht der Supervisor nie.

Rahmen auf `pty.sock`: 1 Byte Typ, 4 Byte Länge (big-endian), dann höchstens 32 KiB Nutzdaten. Agent und Kern nutzen dafür dasselbe Paket `core/internal/termframe` (nur Standardbibliothek).

| Typ | Richtung | Nutzdaten |
| --- | --- | --- |
| `0x01` Eingabe | Kern → Agent | Bytes für die PTY |
| `0x02` Ausgabe | Agent → Kern | Bytes aus der PTY |
| `0x03` Größe | Kern → Agent | Zeilen und Spalten, je `uint16` (big-endian), 1–500 |
| `0x04` Init | Kern → Agent | nur als erster Rahmen und nur einmal: JSON `{"token":"…"}`, höchstens 1 KiB, Token aus sichtbaren ASCII-Zeichen |
| `0x05` Ende | Agent → Kern | Exit-Code der Shell als `int32` (big-endian); nach einem Signal 128 + Signal, ohne Shell `-1` |

Die Sitzung endet, wenn die Shell sich beendet, die Verbindung schließt, ein Rahmen ungültig ist (unbekannter Typ, Länge über 32 KiB, Init nicht zuerst oder doppelt, Größe 0 oder über 500), 15 Minuten keine Eingabe kommt (Größen zählen nicht) oder 60 Minuten vergangen sind. Kommt der Init-Rahmen nicht binnen 30 Sekunden nach der Verbindung, endet sie ebenfalls. Dann schickt der Agent SIGHUP an die Prozessgruppe der Shell und nach höchstens 2 Sekunden SIGKILL, sendet danach den Rahmen `0x05` und beendet sich; `--rm` entfernt den Container. Ins Log (das ohnehin nirgends landet, `--log-driver none`) kommen nur Grund, Exit-Code, Dauer und Byte-Zahlen, nie Eingabe, Ausgabe oder Token.

### Endpunkte

Gleiche Regeln wie bei `/v1/jobs`: Peer-Prüfung, Host `supervisor`, genaue Pfade, `POST` und `DELETE` ohne `SO_PEERCRED` nur mit `--allow-unverified-peer`. `serve` nimmt keine Optionen aus der Anfrage an: Image, Applets, Grenzen und Mounts liegen fest.

- `POST /v1/terminals` mit leerem Body (sonst `400 invalid_request`) → `201 {"id":"<tid>","socket":"terminal/<tid>/pty.sock"}`. `socket` ist relativ zum Ordner des Sockets von `serve`; der Kern leitet den Pfad selbst ab, wie beim Relay. Höchstens **2** Terminals zugleich, sonst `409 terminal_limit`. `serve` wartet höchstens 10 Sekunden auf `pty.sock`; kommt er nicht, entfernt es Container und Ordner und antwortet `503 terminal_start_timeout`. Fehlt ein Programm des Images: `503 terminal_unavailable`. Das erste `POST` nach einem Update kann das Image importieren; dafür hat es bis zu 60 Sekunden statt des `WriteTimeout`.
- `GET /v1/terminals` → `{"terminals":[{"id":"<tid>","started_at":"2026-11-10T12:00:00Z"}]}`, älteste zuerst.
- `DELETE /v1/terminals/{id}` → `docker rm --force`, Ordner löschen, `204`. Ein unbekannter Eintrag ergibt `404 not_found`.

Ins Log von `serve` kommen nur die ID des Terminals und der Grund des Endes.

### Aufräumen

`serve` merkt sich die Terminals nur im Speicher. Beim Start entfernt es alle Container mit `org.vereinos.role=terminal` (also auch jeden ohne Ordner) und alle Ordner unter `<run>/terminal`: Ein Neustart des Supervisors beendet alle Terminals. Antwortet Docker beim Start noch nicht, holt `serve` das jede Minute nach, bis es gelingt. Danach jede Minute: Container, die älter als 61 Minuten sind, und Ordner ohne Container. Endet eine Sitzung von selbst (der Agent beendet sich, `--rm` entfernt den Container), vergisst `serve` das Terminal beim nächsten `GET`, `POST` oder Durchlauf und löscht seinen Ordner.

### Kern: WebSocket und `core.sock`

Teil 21b verbindet den Container mit dem angemeldeten Konto (Paket `core/internal/terminal`, Verdrahtung in `core/cmd/vos-core/terminal_wiring.go`). Ohne `supervisor_socket` antwortet der Endpunkt immer `503 supervisor_off`. Vorbilder: Cockpit (`cockpit-ws`, WebSocket hinter der Cookie-Sitzung mit strenger Origin-Prüfung), Kubernetes `exec` (Größe als eigene Nachricht neben dem Datenstrom), Home Assistant „Terminal & SSH“ (Token je Container).

**Recht:** `core.terminal.use` (siehe [Rollen](rollen.md)). `admin` hat es wie jedes Recht des Katalogs, andere Rollen nur, wenn jemand es ausdrücklich vergibt.

**Endpunkt** `GET /api/v1/terminal`, WebSocket nur über HTTP/1.1 (Go schaltet das erweiterte `CONNECT` von HTTP/2 ab Werk ab, Browser nehmen dann HTTP/1.1). Die Prüfungen laufen in dieser Reihenfolge, Fehler kommen als JSON vor dem Upgrade:

1. `Origin` ist genau der eigene Origin (`public_url`), und `Sec-Fetch-Site` ist, wenn gesetzt, `same-origin`. Sonst `403 origin_mismatch`. Das ist der Schutz gegen CSRF: Browser senden `Origin` bei jedem WebSocket, ein fehlender gilt als fremd.
2. Sitzung per Cookie (Bearer geht auch), sonst `401 unauthenticated`.
3. Recht, sonst `403 forbidden`.
4. Bestätigung innerhalb der letzten 10 Minuten, sonst `403 reauth_required`. Ein Konto ohne zweiten Faktor ist nie frisch.
5. Kein Upgrade-Request: `426 upgrade_required`.
6. Höchstens ein Terminal je Konto, sonst `409 terminal_open`.
7. Supervisor: `503 supervisor_off`, `503 supervisor_unavailable`, `409 terminal_limit`, `503 terminal_unavailable`, `503 terminal_start_timeout` wie bei den Modulen.

Der Kern prüft den Origin selbst; `github.com/coder/websocket` läuft deshalb mit `InsecureSkipVerify`. Kompression ist aus, eine Nachricht hat höchstens 32 KiB. Vor dem Start setzt der Kern Lese- und Schreib-Deadline der Verbindung auf jetzt + 80 Sekunden (`POST` höchstens 70 Sekunden plus 10 Sekunden Puffer, über `http.ResponseController`): Das erste `POST` nach einem Update importiert das Image und dauert länger als `ReadTimeout` und `WriteTimeout` von 30 Sekunden. Ohne das brach die Verbindung ab, und auch eine JSON-Fehlerantwort kam nicht mehr an. Vor dem Upgrade setzt er beide Deadlines zurück, sonst kappte der `WriteTimeout` den WebSocket. Keine Middleware im Weg umhüllt den `ResponseWriter`, `Hijack` erreicht also die Verbindung. `http.Server.Shutdown` kennt übernommene Verbindungen nicht: Beim Herunterfahren beendet der Kern alle Terminals selbst (`shutdown`) und wartet auf ihr Aufräumen höchstens so lange, wie eines im schlimmsten Fall braucht (`DELETE` 10 s + `terminal.ended` 5 s + Endnachricht 10 s), plus 5 Sekunden Puffer. Die Goroutinen einer Sitzung (WebSocket lesen, `pty.sock` lesen, Ping) hängen an einer `sync.WaitGroup`; erst wenn sie nach dem Schließen von `pty.sock` und WebSocket beendet sind, gilt die Sitzung als beendet.

**Nachrichten:**

| Richtung | Art | Inhalt |
| --- | --- | --- |
| Browser → Kern | binär | Eingabe, höchstens 32 KiB, geht als Rahmen `0x01` an den Agenten |
| Browser → Kern | Text | `{"type":"resize","rows":24,"cols":80}`, genau diese Felder, je 1–500, höchstens 128 Byte, geht als Rahmen `0x03` an den Agenten |
| Kern → Browser | binär | Ausgabe aus dem Rahmen `0x02` |
| Kern → Browser | Text | zum Schluss `{"type":"end","reason":"…"}`, danach Close 1000 |

Jede andere Nachricht beendet die Sitzung (`invalid`). Alle 30 Sekunden schickt der Kern einen Ping. Kommt binnen 30 Sekunden kein Pong oder hängt ein Schreibvorgang länger als 10 Sekunden, endet die Sitzung (`client_gone`).

**Start:**

1. `terminal.started` ins Prüfprotokoll. Scheitert das, antwortet der Kern `500` und fragt den Supervisor nicht.
2. `POST /v1/terminals` (höchstens 70 Sekunden, losgelöst vom Request: geht der Browser während des Starts, erfährt der Kern trotzdem die ID und räumt auf).
3. Pfade leitet der Kern ab, nie aus der Antwort: `<Ordner von supervisor_socket>/terminal/<tid>/{pty,core}.sock`, jeder höchstens 103 Byte. Die ID muss 16 Hex-Zeichen haben.
4. `core.sock` mit `0666` anlegen; gibt es die Datei schon, ist das ein Fehler.
5. `pty.sock` per `Lstat` prüfen (Socket, kein Symlink) und verbinden.
6. Init-Rahmen mit dem Token, dann Upgrade.

Scheitert ein Schritt nach 1, antwortet der Kern mit dem passenden Fehler und räumt auf wie am Ende (Grund `start_failed`).

**Token:** 32 Zufallsbyte, base64url. Der Kern hält nur den SHA-256 im Speicher, nie in der Datenbank oder im Log; jeder Neustart des Kerns macht es ungültig. Es gehört zu Konto, Sitzung und Terminal und läuft spätestens 60 Minuten nach dem Start ab. Es gilt nur als Bearer auf dem `core.sock` seines Terminals: Der Listener markiert jede Anfrage, die Anmeldung prüft dort nur Terminal-Tokens, Cookies und Sitzungstokens zählen dort nicht, und auf dem normalen Listener gilt ein Terminal-Token nie. Bei jeder Anfrage muss die Sitzung, die das Terminal geöffnet hat, noch gültig sein. In der Shell ist die Sitzung nie frisch, und `last_seen_at` bewegt sich nicht: Das Terminal hält die Sitzung im Browser nicht am Leben. Was eine frische Bestätigung braucht (Rollen von Admins, Module, KI, Sperren), geht also nicht über das Terminal.

**`core.sock`:** eigener `http.Server` je Terminal mit den Zeitlimits des Kerns.

- `Host` muss genau `127.0.0.1:8300` sein (die Standardadresse von `vos`, die der Agent weiterleitet), sonst `403 not_for_terminal`; ebenso bei `X-Forwarded-*` oder `Forwarded`.
- Erlaubt sind nur saubere Pfade unter `/api/v1/` (ohne `..`, `//` oder kodierte Zeichen), aus der Anmelde-API nur `GET /api/v1/auth/status`. Abmelden, Bestätigen, die CLI-Anmeldung und `/api/v1/terminal` sind nicht erreichbar, ebenso Oberfläche, `/oidc`, `/vos/health` und Modul-Adressen: `404`.

**Ende:** Die Sitzung endet bei

| Grund | Anlass |
| --- | --- |
| `exit` | die Shell hat sich beendet (Rahmen `0x05`, nur ein Hinweis) |
| `closed` | `pty.sock` ist zu |
| `client_gone` | der WebSocket ist zu, kein Pong, Schreiben hängt |
| `idle` | 15 Minuten keine Eingabe (Größenänderungen zählen nicht) |
| `max_duration` | 60 Minuten nach dem Start |
| `session_ended` | die Sitzung ist abgemeldet (auch „überall abmelden“) oder abgelaufen |
| `account_locked` | das Konto ist gesperrt oder gelöscht |
| `right_revoked` | dem Konto fehlt `core.terminal.use` |
| `invalid` | eine Nachricht des Browsers oder ein Rahmen des Agenten passt nicht |
| `shutdown` | der Kern fährt herunter |

Sitzung, Konto und Recht prüft der Kern alle 15 Sekunden; eine Prüfung darf höchstens 5 Sekunden dauern. Scheitert die Prüfung selbst (etwa die Datenbank oder dieses Zeitlimit), bleibt das Terminal offen und der Kern versucht es beim nächsten Mal (Stabilität zuerst); Höchstdauer und Leerlauf greifen trotzdem. Danach immer in dieser Reihenfolge: Token widerrufen, `core.sock` schließen und löschen, `DELETE /v1/terminals/{id}` (losgelöst vom Request, Versuche je höchstens 3 Sekunden, zusammen höchstens 10 Sekunden; `404` gilt als erledigt), `terminal.ended`. Die Endnachricht an den Browser geht parallel dazu.

**Waisen:** Beim Start entfernt der Kern jedes Terminal, das `GET /v1/terminals` meldet und das keiner seiner Sitzungen gehört, und schreibt dazu höchstens eine Log-Zeile mit der Anzahl.

**Prüfprotokoll:** Auslöser ist das Konto, Ziel `terminal/<sitzung>` (16 Hex-Zeichen, die der Kern selbst vergibt: Die ID des Containers kennt er erst nach dem ersten Eintrag). `terminal.started` hat keine Details, `terminal.ended` genau `reason`, `duration_s`, `bytes_in` und `bytes_out` (siehe [Prüfprotokoll](datenschutz/pruefprotokoll.md)). Ins Log des Kerns kommen Sitzung, ID des Terminals, Grund, Dauer und Byte-Zahlen, nie Konto, Eingaben, Ausgaben oder Token.

**Vorprüfung** `GET /api/v1/terminal/check`: Ein Browser liest den Status eines gescheiterten Upgrades nicht (nur `onerror` und Close 1006). Die Seite fragt deshalb vorher mit normaler Sitzung, ob ein Start jetzt möglich wäre. Die Prüfung startet nichts, ruft den Supervisor nicht auf, schreibt nichts ins Prüfprotokoll und antwortet mit `Cache-Control: no-store`. Reihenfolge: ohne Sitzung `401 unauthenticated`, ohne Recht `403 forbidden` (verrät also nichts über den Supervisor), ohne `supervisor_socket` `503 supervisor_off`, beim Herunterfahren `503 terminal_unavailable`, bei offenem Terminal des Kontos `409 terminal_open`, nicht frisch bestätigt `403 reauth_required`, sonst `204`. Die Bestätigung kommt zuletzt, damit die Seite nur dann danach fragt, wenn ein Start überhaupt möglich ist. `Origin` prüft sie nicht: Sie hat keine Wirkung, und der WebSocket prüft ihn danach wie oben.

**Abhängigkeit:** `github.com/coder/websocket` (ISC, selbst ohne Abhängigkeiten, Entscheidung des Maintainers vom 2026-11-10). RFC 6455 mit Masking, Fragmenten, Close-Handshake und Ping selbst zu bauen wäre fehleranfälliger als eine kleine, gepflegte Bibliothek. Sie steht in SBOM und `LICENSE-3RD-PARTY` des Kerns.

### Oberfläche: `/verwaltung/terminal`

Teil 21c (`web/app/src/pages/admin-terminal.tsx`, `web/app/src/terminal/`). Die Seite steht hinter `core.terminal.use`; ohne das Recht zeigt sie „Dafür fehlt dir die Berechtigung“, und die Kachel auf der Startseite der Verwaltung fehlt. Die Navigationsleiste der Verwaltung hat schon fünf Ziele (mehr hält die M3-Leiste unter 600 px nicht), das Terminal ist deshalb eine Kachel (`ADMIN_TILES` in `destinations.ts`).

**Ablauf:** Einstiegskarte mit dem Hinweis für Laien (Befehle wirken sofort, mit den eigenen Rechten; höchstens 60 Minuten, nach 15 Minuten ohne Eingabe Ende, ein Terminal je Konto), „Terminal öffnen“ und „Jetzt nicht“ (zurück zur Verwaltung). „Später“ gibt es nicht, es gibt nichts zu merken. Dann `GET /api/v1/terminal/check`; bei `reauth_required` der Bestätigungsdialog (Abbrechen führt zurück zur Einstiegskarte), danach die Prüfung noch einmal. Erst nach `204` öffnet die Seite den WebSocket (`binaryType = arraybuffer`, Ein- und Ausgabe binär). Zustände: `intro`, `checking`, `reauth`, `connecting` („beim ersten Mal nach einem Update bis zu einer Minute“), `connected`, `ended` mit eigenem Text je Grund (`exit` und `closed` gleich), `unavailable` (`supervisor_off`), `already_open` (`409`) und `error` (jeder andere Grund, ein Close ohne Endnachricht). Scheitert das Upgrade trotz `204` (Wettlauf), läuft die Prüfung einmal neu und zeigt ihren Grund; sagt sie wieder `204`, zeigt die Seite `error`. In `ended`, `already_open` und `error` gibt es „Neu verbinden“, wieder ab der Prüfung. Nach `session_ended` liest die Seite den Anmeldestatus neu, die Anmeldeseite folgt. „Beenden“ ist ein normaler Knopf unter dem Terminal und schließt mit Close 1000. Nach dem Ende bleibt die Ausgabe lesbar, Eingaben gehen nicht mehr.

**xterm.js:** `@xterm/xterm` 6.0.0 (MIT, Freigabe des Maintainers vom 2026-11-10), exakt gepinnt, ohne Addon. Gerendert wird mit dem DOM-Renderer. Zeilen und Spalten berechnet die Seite selbst: Sie misst eine Zeichenzelle in der Terminal-Schrift, beobachtet die Größe mit `ResizeObserver` und schickt `{"type":"resize"}` entprellt (150 ms) und beim Öffnen. Seite und xterm liegen in einem eigenen Chunk (`React.lazy`); nur Dateien unter `web/app/src/terminal/` importieren xterm (ein Test prüft das). `xterm.css` kommt als Datei dieses Chunks (`<link>`).

**CSP:** bleibt `default-src 'self'; frame-ancestors 'none'`, ohne `unsafe-inline`, Nonce oder Hash. xterm 6.0.0 fügt drei `<style>`-Elemente ein (Viewport: Farben der Bildlaufleiste; DomRenderer: Maße und Theme; xterm.js Issue 4445), jeweils mit `document.createElement('style')` und `appendChild` auf ein eigenes Element. Ein Shim (`web/app/src/terminal/styles.ts`) fängt genau diese Elemente ab, solange das Terminal offen ist: Ein `<style>`, das in den Container des Terminals gehängt würde, landet nicht im DOM, sein Text kommt in ein konstruiertes `CSSStyleSheet` in `document.adoptedStyleSheets` (erlaubt die CSP). Ändert xterm den Text, zieht ein `MutationObserver` nach; beim Schließen verschwinden die Stylesheets, `createElement` und `appendChild` sind wieder die ursprünglichen. Style-Attribute setzt xterm über CSSOM, das ist erlaubt. Der Shim fällt weg, sobald xterm selbst konstruierte Stylesheets nutzt; bei einem Update von xterm die Stellen im Code der neuen Version neu prüfen.

**Tastatur und Barrierefreiheit:** Das Terminal ist eine benannte Gruppe, beschrieben vom Hinweis über ihm. Tab und Umschalt+Tab gehen an die Shell. Esc und dann innerhalb einer Sekunde Tab bzw. Umschalt+Tab verlässt das Terminal (wie in CodeMirror; WCAG 2.1.2): Das Esc geht an die Shell, der Tab danach nicht, der Fokus geht zu „Beenden“ bzw. zum Schalter „Bildschirmleser-Modus“. Der Schalter setzt `screenReaderMode` von xterm und wird nicht gespeichert. Das Eingabefeld von xterm heißt „Eingabe im Terminal“ (`Terminal.strings`). Auf schmalen Bildschirmen sagt ein Hinweis, dass das Terminal auf dem Handy nur eingeschränkt nutzbar ist.

**Farben:** aus den Material-3-Tokens per `getComputedStyle`: Hintergrund `surface-container`, Text `on-surface`, Cursor `primary`, Auswahl `primary-container`/`on-primary-container`, Bildlaufleiste `outline-variant`/`outline`. Wechselt das Theme (Stil oder Klasse an `<html>`), setzt die Seite es neu. Die ANSI-Palette bleibt die von xterm.

**Datenschutz:** Ein- und Ausgaben bleiben im Speicher des Tabs: kein `localStorage`, keine Logs, keine Telemetrie.

**Bestätigungsdialog (21e,** `terminal-confirm-dialog.tsx`**):** Kommt über den WebSocket `confirm`, zeigt die Seite einen Dialog mit `role="alertdialog"`: Titel „Im Terminal angefordert“, die Aktion in Worten („Modul imkerei anhalten“, „Alle Module sichern“) und „gültig bis 14:32“ (Ortszeit, ohne laufenden Countdown). Es ist ein Bestätigungsdialog, kein Assistent, daher „Bestätigen“ und „Ablehnen“ statt „Später“/„Jetzt nicht“. Der Fokus liegt zuerst auf „Ablehnen“. „Bestätigen“ schickt `POST` mit Aktion, Modul und `all`; bei `reauth_required` öffnet sich der Dialog für den zweiten Faktor (`useReauth`), danach wird einmal wiederholt. Während der Anfrage ist der Knopf deaktiviert. „Ablehnen“ und Escape schicken `DELETE`. `confirm_closed` schließt den Dialog, danach liegt der Fokus wieder im Terminal. Ergebnisse und Fehler (`410` abgelaufen, `409` schon beantwortet oder Supervisor beschäftigt) stehen in einer `aria-live`-Region. `parseConfirm` und `parseConfirmClosed` (`lib/terminal.ts`) sind streng; unbekannte oder fehlerhafte Textnachrichten ignoriert die Seite, ohne das Terminal zu beenden.

**Entwicklung:** Der Vite-Proxy leitet `/api` mit `ws: true` weiter, das Terminal geht also auch unter `pnpm dev`.

### Supervisor-Befehle in der Shell

Teil 21d und 21e. Admins sehen in der Shell, welche Module laufen und welche Backups es gibt, und können Module anhalten, starten und sichern, ohne SSH. Dafür liegt im Image `/usr/bin/vos-supervisor` als Symlink auf `vos`. Ist `filepath.Base(argv[0])` gleich `vos-supervisor`, bietet `vos` einen eigenen, festen Befehlssatz an (`core/cmd/vos/supervisor.go`, `supervisor_actions.go`), mit derselben Sitzung (`session.json`) und Adresse (`--url`, `VOS_URL`) wie `vos`. Der echte Supervisor (`/vos-supervisor`, der Agent) bleibt außerhalb des `PATH`.

**Positivliste, lesen** (21d):

| Befehl | Weg | Ausgabe |
| --- | --- | --- |
| `list [--json]` | `GET /api/v1/modules` | Tabelle `ID  VERSION  STATE`; bei `supervisor` `off` oder `unavailable` ein Hinweis auf stderr |
| `status <id> [--json]` | `GET /api/v1/modules`, gefiltert in `vos` | Name (en, sonst de), Version, Zustand, installiert seit, URL, Anmeldung, Störung, Speicher und CPU. Ein unbekanntes Modul ergibt `module <id> is not installed` und Exit-Code 1 |
| `backup list [<id>] [--json]` | `GET /api/v1/modules/backups[?module=<id>]` | Tabelle `MODULE  FILE  SIZE  CREATED` (Zeit in UTC, Größe lesbar, etwa `1.5 MiB`) |
| `help`, `-h`, `--help` | – | Hilfe |

**Positivliste, ändern** (21e), jeweils nur mit `--url` als Option:

| Befehl | Anfrage |
| --- | --- |
| `start <id>` | `POST /api/v1/modules/<id>/start` |
| `stop <id>` | `POST /api/v1/modules/<id>/stop` |
| `backup create <id>` | `POST /api/v1/modules/backups` mit `{"module":"<id>"}` |
| `backup create --all` | `POST /api/v1/modules/backups` mit `{"all":true}` |

`backup create` ohne Argument, mit ID und `--all` zugleich oder mit einer Option der echten Kommandozeile (`--out-dir`, `--keep-days`, `--recipients`, `--dir`) ist ein Bedienfehler (Exit-Code 2, keine Anfrage). Ein Backup aus dem Terminal nimmt immer die Standardwerte des Servers.

**Bestätigung je Aktion** (Entscheidungen 2026-11-10). Die Shell kann nur **anfragen**. Ausführen kann nur die Browser-Sitzung, die das Terminal geöffnet hat, mit frischem zweitem Faktor; das Terminal-Token wird nie frisch. Vorbild: polkit/`pkexec` und die Rechteabfrage von Cockpit, bei denen eine getrennte, vertrauenswürdige Oberfläche genau die angefragte Aktion zeigt und einmalig bestätigt.

1. Der Befehl schickt die Anfrage über `core.sock`. Der Kern prüft `core.modules.manage` (Token), ohne Supervisor kommt `503 supervisor_off`, für ein Modul, das der Supervisor nicht führt, `404 not_installed` (bei `--all` entfällt das). Sonst legt er eine Bestätigung an und antwortet `202 {"confirmation":{"id","action","module","all","expires_at"}}`. Ist schon eine offen oder startet ihr bestätigter Auftrag gerade: `409 confirmation_pending`. Liegt die letzte Anfrage des Terminals keine 2 Sekunden zurück: `429 too_many_requests`.
2. Über den WebSocket des Terminals geht `{"type":"confirm","id","action","module","all","expires_at"}` an den Browser. Die Seite zeigt einen Dialog („Im Terminal angefordert“, etwa „Modul imkerei anhalten“, gültig bis 14:32). „Bestätigen“ ist nach jedem Öffnen und jedem Wechsel des Inhalts 1 Sekunde lang gesperrt, damit ein Prozess in der Shell den Dialog nicht kurz vor dem Klick gegen eine andere Aktion tauschen kann. Der Befehl schreibt „Please confirm in the browser next to the terminal (until HH:MM UTC) …“ auf stderr und fragt jede Sekunde `GET /api/v1/terminal/confirmations/<id>` ab.
3. „Bestätigen“ schickt `POST /api/v1/terminal/confirmations/<id>` mit `{"action","module","all"}`, „Ablehnen“ (oder Escape) `DELETE`. Der Kern prüft in dieser Reihenfolge: Origin und `Sec-Fetch-Site` wie beim WebSocket (`403 origin_mismatch`), Sitzung und `core.terminal.use` (`401` bzw. `403`), die Bestätigung gehört zu einem Terminal, das genau diese Sitzung geöffnet hat (`404 not_found`), `core.modules.manage`, bei einem Transport `core.transport.apply` (`403 forbidden`), frische Bestätigung (`403 reauth_required`, nur `POST`), Body gleich der gespeicherten Aktion (`409 confirmation_mismatch`, nur `POST`), abgelaufen (`410 confirmation_expired`), nicht mehr offen (`409 confirmation_closed`). Erst dann wechselt die Bestätigung atomar auf `confirmed`, und der Kern startet genau die gespeicherte Aktion als Konto der Sitzung: `202 {"job":{…}}`. Lehnt der Supervisor ab, wird sie `failed` mit Code (`409 busy`, `503 supervisor_unavailable`). `DELETE` setzt `rejected` und antwortet `204`.

   **Transport** ([Stand – Transport anwenden](stand.md#transport-anwenden)): `vos stand apply` fragt über `POST /api/v1/transport/apply` an (Recht `core.transport.apply`). Die Nachricht an den Browser hat dann `"action":"transport"`, `"module":""` und zusätzlich `"plan_id"`, `"steps"` (höchstens 32 Einträge `{"module","from","to"}`) und `"roles"` (höchstens 64 Einträge `{"kind","role","name","add","remove"}`, bei wegfallenden Rechten mit `"holders"`, der Zahl der Konten mit der Rolle); der Dialog zeigt die Rollen-Schritte, die Liste „Modul X: von → nach“ und den Hinweis, dass der Supervisor vorher alle Module sichert. „Bestätigen“ schickt `{"action","module","all","plan_id"}`; eine andere `plan_id` ergibt `409 confirmation_mismatch`, eine fehlende `400`. Die Zieldatei selbst geht nie an den Browser. Beim Bestätigen rechnet der Kern den Plan gegen seinen dann aktuellen Stand neu; hat er sich geändert, wird die Bestätigung `failed` mit `plan_changed`, und nichts startet. Ein Plan nur mit Rollen hat keinen Auftrag: Die Bestätigung ist dann `confirmed` ohne `job`, mit `"done": true`. Sind die Rollen angepasst, startet der Auftrag aber nicht, wird sie `failed` mit `roles_applied_only`.

4. Danach geht `{"type":"confirm_closed","id","state"}` an den Browser, und der Dialog schließt sich. Der Befehl wartet auf das Ende des Auftrags über `GET /api/v1/modules/jobs`, höchstens das Zeitlimit des Auftrags plus eine Minute, und meldet das Ergebnis: Exit-Code 0 bei Erfolg, 1 bei `rejected`, `expired`, `failed` oder einem fehlgeschlagenen Auftrag, mit einer Meldung je Code.

**Zustände:** `pending`, `confirmed` (mit `job`; ohne `job`, solange der Kern den Auftrag beim Supervisor startet), `rejected`, `expired` (nach 2 Minuten), `cancelled` oder `failed` (mit `code`). Je Terminal gibt es höchstens eine Bestätigung, nur im Arbeitsspeicher des Kerns. Ist sie abgeschlossen, bleibt sie danach 2 Minuten für `GET` stehen; `DELETE` auf eine bestätigte ergibt `409 confirmation_closed` und ändert nichts; eine neue Anfrage ersetzt sie. Endet das Terminal, wird eine offene `cancelled`. `GET` und `DELETE` (`cancelled`) erreicht nur die Shell über `core.sock` und nur für ihr eigenes Terminal; der Pfadfilter von `core.sock` lässt unter `/api/v1/terminal` genau diese zwei Methoden auf `/api/v1/terminal/confirmations/<32 hex>` durch. Aus dem Browser gibt es nur `POST` und `DELETE`.

**Ctrl-C:** vor der Bestätigung schickt der Befehl `DELETE` und endet mit Exit-Code 130. Danach hört er nur auf zu warten („the job continues“), ebenfalls mit 130; der Auftrag läuft weiter.

**Gesperrt** (Exit-Code 2, „not available in the web terminal; use the browser or SSH on the server“): `install`, `update`, `remove`, `backup restore`, `backup verify`, `logs`, `serve`, `relay`, `terminal-agent`. Installieren und Entfernen gehen über die Oberfläche; Wiederherstellen und Prüfen brauchen den Schlüssel, der nicht in eine Shell im Browser gehört; Logs können personenbezogene Daten enthalten; die übrigen sind interne Befehle des Supervisors.

Jede andere Option (`--dir`, `--out-dir`, `--recipients`, …) und jeder unbekannte Befehl sind ein Bedienfehler mit Exit-Code 2. Keiner dieser Fälle schickt eine Anfrage. Exit-Codes und Fehlermeldungen sind die von `vos` (siehe [Kommandozeile](cli.md#vos-supervisor-im-web-terminal)).

**Grenze ist der Kern, nicht `vos`.** Die Positivliste dient nur der Bedienung: Wer in der Shell sitzt, kann über `core.sock` jede Anfrage selbst schicken. Der Container bekommt keinen neuen Kanal. Es gelten Terminal-Token, Pfadfilter und „nie frisch“ aus 21b unverändert. Lesen braucht `core.system.read` oder `core.modules.manage`, anfragen `core.modules.manage` (Transport: `core.transport.apply`), bestätigen `core.terminal.use` und dasselbe Recht in der Browser-Sitzung. Weil die Bestätigung an ID, Aktion, Modul, Terminal und Sitzung gebunden ist, lässt sie sich nicht gegen eine andere Aktion tauschen; sie gilt einmal und 2 Minuten. Weil je Terminal nur eine offen sein kann und höchstens eine Anfrage alle 2 Sekunden, lässt sich der Browser nicht mit Dialogen fluten. Nichts geht direkt an den Supervisor. Vorbild: die `ha`-CLI im Add-on „Terminal & SSH“ von Home Assistant, die mit Token über die Supervisor-API geht und nicht mit Docker spricht.

**Datenschutz:** Backup-Dateinamen enthalten nur Modul-ID und Zeit. Befehlszeilen kommen in kein Log und kein Protokoll (Entscheidung 2). Ins Prüfprotokoll kommt nur der Auftrag (`*_requested` mit `via` und der ID der Terminal-Sitzung); abgelehnte oder abgelaufene Anfragen nicht, denn dann ist nichts passiert. Logs enthalten nur IDs, Aktionen und Codes. Bestätigungen liegen nur im Arbeitsspeicher, höchstens 4 Minuten; ein Neustart des Kerns löscht sie. Personenbezogene Daten kommen nicht hinzu.

**Restrisiken der Bestätigung:**

- Wer die Shell übernimmt, kann beliebig viele Anfragen nacheinander stellen; jede erscheint als eigener Dialog, und keine läuft ohne Klick mit frischem Faktor. Der Dialog nennt Aktion und Modul, damit niemand blind bestätigt.
- Läuft die Bestätigung im Browser, aber der Supervisor antwortet nicht rechtzeitig, kann er den Auftrag trotzdem angenommen haben (wie bei `install`); die Bestätigung steht dann auf `failed` mit `supervisor_unavailable`.
- Geht eine Nachricht an den Browser verloren (Warteschlange von 8 voll), sieht die Person keinen Dialog; die Anfrage läuft nach 2 Minuten ab.

### Restrisiken

- **Ausbruch aus dem Container:** Die Shell läuft als UID 65532. Unter rootless Docker ist das am Host eine Sub-UID aus dem Bereich von `vereinos-supervisor`, ohne Rechte an dessen Dateien. UID 0 im Container wäre unter rootless Docker dagegen `vereinos-supervisor` selbst; das Terminal läuft deshalb nie als 0. Wer über eine Lücke im Kernel ausbricht, landet so als Sub-UID, nicht als root. Den Supervisor-Benutzer und damit Docker schützt das nicht vollständig.
- **Applets:** BusyBox aus `busybox-static` ist als „standalone shell“ gebaut (`FEATURE_SH_STANDALONE`): `ash` führt jedes eingebaute Applet über seinen Namen aus, auch ohne Symlink (`wget`, `nc`, `dd`, `setsid`, `nsenter`, …), ebenso `busybox <applet>`. **Die Applet-Liste füllt nur `/bin` und ist keine Grenze.** Die Grenze bilden der Container und Docker: kein Netz außer dem Kern (`wget` und `nc` melden „Network is unreachable“, erreichbar ist nur `127.0.0.1:8300`, also der Kern mit dem Token der Sitzung), keine Capabilities und `no-new-privileges` (`su`, `mount`, `chroot`, `insmod`, `nsenter` scheitern; `unshare` sperrt das Seccomp-Profil von Docker), schreibgeschütztes Dateisystem, alle beschreibbaren Mounts `noexec`, rootless Docker. Selbst beliebiger Code in der Shell hätte nicht mehr als ein Modul-Container, sogar weniger: kein Netz. So hat es der Maintainer am 2026-11-10 entschieden; Akzeptanzkriterium 3 heißt seitdem „`wget` und `nc` scheitern ohne Netz“, und so prüft es der Integrationstest.
- **Shell gegen Agent:** Shell und Agent laufen unter derselben UID 65532. Die Shell kann den Agenten deshalb mit `kill -STOP $PPID` anhalten oder mit `kill -9 $PPID` beenden. Dann setzt er Leerlauf, Höchstdauer, SIGHUP/SIGKILL und den Rahmen `0x05` nicht mehr durch, und mit `setsid` gestartete Prozesse laufen weiter. Mehr Rechte gewinnt die Shell nicht: Die Weiterleitung zum Kern steht dann ebenfalls still, und `session.json` enthält nur das Token, das sie ohnehin hat. Der Container belegt aber einen der zwei Plätze, bis `serve` ihn beim Aufräumen entfernt (älter als 61 Minuten, also nach spätestens etwa 62 Minuten). Eine andere UID für die Shell ginge nur mit `CAP_SETUID` im Container; die bekommt er bewusst nicht. Die Grenzen des Agenten gelten gegen die eigene Shell daher nur nach bestem Bemühen. **Erledigt mit 21b** (verbindlich für 21b): Der Kern setzt Leerlauf und Höchstdauer selbst durch, widerruft das Terminal-Token, sobald WebSocket oder `pty.sock` enden, und ruft danach immer `DELETE /v1/terminals/{id}` auf. Er verlässt sich nicht auf den Rahmen `0x05` (siehe [Kern: WebSocket und `core.sock`](#kern-websocket-und-coresock)). Was dann noch bleibt, beendet das Aufräumen von `serve`.
- **`pty.sock`:** Wer ihn öffnen darf, steuert die Shell. Zugriff hat nur die Gruppe `vereinos`; der Agent nimmt nur die erste Verbindung an.
- **`/vos-supervisor` im Image** kann ohne Docker und Netz nichts verwalten; ruft die Shell es auf, ist das harmlos (ein zweiter Agent startet nicht, weil `pty.sock` schon da ist).
- **Personenbezogene Daten** liegen nur im tmpfs der Sitzung (etwa die Ausgabe von `vos member list`) und verschwinden mit dem Container. Es gibt keine Logs und nichts auf der Platte, also auch keine Löschfrist. Eingaben werden nirgends gespeichert.

## PostgreSQL je Modul

Ein Modul mit `database: "postgres"` (zuerst Imkerei) bekommt eine **eigene PostgreSQL-Instanz** als zweiten Dienst `db` im selben Compose-Projekt `vos-<id>`, mit eigener Rolle und Datenbank. Nur dieses Modul sieht die Zugangsdaten, und die Datenbank ist nur über ein Netz zu diesem Modul erreichbar.

**Warum ein Container je Modul und keine gemeinsame Instanz:** [Architektur](architektur.md), Abschnitt 2, sieht noch eine gemeinsame Instanz mit je einer Datenbank und Rolle pro Modul vor; die Anpassung dort folgt als eigener Schritt. Nach den Leitplanken gehen Stabilität und Sicherheit vor Ressourcen: Ein hängendes oder kompromittiertes Modul trifft nur die eigene Datenbank, ein Major-Update von PostgreSQL betrifft ein Modul und nicht alle, und es braucht weder `docker network connect` in fremde Netze noch `pg_hba.conf` je Subnetz. Anhalten, Starten und Entfernen erledigt Compose im Projekt des Moduls. Das kostet etwa 30–60 MiB RAM je Modul bei den kleinen Einstellungen unten. Eine gemeinsame Instanz bleibt eine Option, falls der Speicher auf kleinen Servern nicht reicht.

### Dienst `db`

| Einstellung | Wert |
| --- | --- |
| `image` | `docker.io/library/postgres:18-alpine@sha256:898c60cb…d6a5`, im Code als Konstante gepinnt (Index-Digest, multi-arch). `install` zieht es per Digest (`docker pull -- docker.io/library/postgres@sha256:…`); mit `--no-pull` muss es lokal vorhanden sein (`docker image inspect`). Ein neuer Digest kommt nur mit einer Code-Änderung. |
| `container_name` | `vos-db-<id>-postgres`, siehe [Namen](#namen) |
| `user` | `70:70`, der Benutzer `postgres` im Alpine-Image. Das Entrypoint-Skript läuft so ohne root und ohne Capabilities. |
| `read_only`, `cap_drop`, `security_opt`, `init` | `true`, `ALL`, `no-new-privileges:true`, `true` wie beim Modul |
| `tmpfs` | `/tmp` (16 MiB) und `/var/run/postgresql` (1 MiB, für den Socket), beide `noexec,nosuid,nodev` |
| Limits | fest: `mem_limit` = `memswap_limit` = 256 MiB, `cpus: 0.5`, `pids_limit: 128`; Start mit `-c shared_buffers=32MB -c max_connections=20` |
| `healthcheck` | `pg_isready` über TCP (`127.0.0.1:5432`) alle 2 Sekunden. Über TCP, weil der Entrypoint beim ersten Start einen vorläufigen Server nur am Socket startet: `healthy` heißt so, dass Rolle und Datenbank angelegt sind. |
| Volume | `vos-db-<id>` unter `/var/lib/postgresql`, dem Datenpfad des Images ab Version 18 (`PGDATA` liegt darunter) |
| Netz | nur `vos-db-<id>`, siehe unten |
| `ports` | keine |
| `restart`, Logging | `unless-stopped`; `json-file`, `max-size: 10m`, `max-file: 3` |
| Labels | wie beim Modul plus `org.vereinos.role=db` |
| Umgebung | `POSTGRES_PASSWORD_FILE=/run/secrets/db_admin_password`, `POSTGRES_HOST_AUTH_METHOD=scram-sha-256`, `POSTGRES_INITDB_ARGS=--auth-local=peer --auth-host=scram-sha-256`, `VOS_DB_NAME=<name>` |

Das Modul hängt mit `depends_on: {db: {condition: service_healthy}}` an `db`: Compose startet es erst, wenn die Datenbank bereit ist.

**Anmeldung:** Über TCP gilt nur `scram-sha-256` mit Passwort. Am Socket im Container gilt `peer`: Dort kommt nur der Betriebssystembenutzer `postgres` als gleichnamige Rolle an (Entrypoint, Wartung per `docker exec`).

### Netz

Das Netz `vos-db-<id>` ist immer `internal: true` und verbindet nur `db` und das Modul. `db` hängt **nicht** am Netz `vos-mod-<id>`. So erreichen weder der Ingress (#15, im Netz `vos-mod-<id>`) noch das Internet (bei `egress: true`) die Datenbank. Das Netz `vos-mod-<id>` bleibt, wie es ist. Die Ersatzdatei `.down-<id>.json` von `remove` nennt beide Netze.

Die Vorsilbe `vos-db-` statt `vos-mod-` ist Absicht: Hieße das Netz `vos-mod-<id>-db`, wäre es zugleich das Modulnetz eines Moduls `<id>-db` (eine gültige ID). Das fremde Modul und später der Ingress hingen dann im Datenbanknetz, oder `db` in einem Netz mit Internet. Siehe [Namen](#namen).

### Rolle und Datenbank

Rolle und Datenbank heißen wie die Modul-ID, mit `_` statt `-` (`imkerei`, `kasse_2`). Wegen des Musters der Modul-ID ist das ein sicherer Bezeichner; der Supervisor prüft ihn trotzdem und lehnt Namen ab, die PostgreSQL reserviert oder selbst nutzt (`pg_…`, `postgres`, `public`, `none`, `template0`, `template1`; Exit-Code 2).

Ein konstantes Init-Skript im Supervisor (`<dir>/modules/<id>/initdb.sql`, eingebunden unter `/docker-entrypoint-initdb.d/`) läuft nur beim ersten Start, solange das Volume leer ist. Es liest den Namen aus `VOS_DB_NAME` und das Passwort aus `/run/secrets/db_password` in eine psql-Variable (`:'pw'`), nie über argv. Es legt die Rolle mit `LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS` an, dann die Datenbank mit dieser Rolle als Eigentümer, und entzieht `PUBLIC` das `CONNECT` an dieser Datenbank und an `postgres`. Vor `CREATE ROLE` setzt es für seine Sitzung `log_min_error_statement = panic` (danach wieder zurück): Schlägt die Anweisung fehl, protokolliert PostgreSQL nur den Fehler, nicht die Anweisung mit dem Passwort.

**Scheitert das Init-Skript beim ersten Start** (der Container `db` bricht ab, `install` endet mit Exit-Code 1), liegt im Volume schon ein Datenverzeichnis. Das Image führt das Skript dann nie wieder aus; Rolle und Datenbank fehlen, auch wenn `db` später `healthy` wird, und das Modul kann sich nicht anmelden. Abhilfe: `vos-supervisor remove <id> --purge` (löscht das Volume samt Zugangsdaten) und neu installieren. Die Logs zeigt `docker compose -p vos-<id> -f <dir>/modules/<id>/compose.json logs db`.

### Zugangsdaten

`install` erzeugt beim ersten Mal zwei Passwörter mit `crypto/rand`, je 32 Byte, hex-kodiert (64 Zeichen): `db_admin_password` für den Superuser `postgres` und `db_password` für die Modulrolle. Sie liegen in `<dir>/secrets/<id>/`; der Ordner hat `0700` und dieselben Prüfungen wie `modules/<id>` (kein Symlink, eigener Benutzer, sonst Exit-Code 2). Bei einer erneuten Installation bleiben sie, wie sie sind. Der Supervisor liest sie nur an einer Stelle zurück: `backup restore` meldet `pg_restore` mit `db_password` als Modulrolle an (siehe Backup); sonst prüft er nur, ob es sie gibt (als normale Datei, kein Symlink).

**Warum `0644`:** Die Passwortdateien (und `initdb.sql`) haben `0644`, nicht `0600`. Compose bindet sie per Bind-Mount ein, und der Benutzer im Container (70 für `db`, 65532 für das Modul) muss sie lesen können. Unter rootless Docker gehört eine Datei des Host-Benutzers im Container root; mit `0600` könnte sie dort niemand außer root lesen. Den Schutz am Host übernimmt der Ordner `secrets/<id>` mit `0700`: Andere Benutzer kommen gar nicht bis zur Datei.

Der Ordner liegt bewusst außerhalb von `modules/<id>`: `remove` ohne `--purge` löscht `modules/<id>`, die Datenbank bleibt aber bestehen und braucht ihre Zugangsdaten bei der nächsten Installation wieder.

**Übergabe** über Compose-`secrets` (`file:`), nie über Umgebungsvariablen: `db` bekommt beide Dateien unter `/run/secrets/`, das Modul nur `db_password`. Passwörter stehen weder in `compose.json` noch in `state.json`, in Logs, auf stdout oder in einem Aufruf von `docker`.

**Bekannte Eigenschaft des Images:** Das Entrypoint-Skript von `postgres` liest `POSTGRES_PASSWORD_FILE` und exportiert den Inhalt als `POSTGRES_PASSWORD`. Diese Variable bleibt in der Prozessumgebung des Servers im Container `db` (lesbar über `/proc/<pid>/environ`, nur im Container `db`). Das Modul kommt daran nicht heran, und `docker inspect` zeigt sie nicht, weil sie nicht in der Container-Konfiguration steht. Ein eigenes Wrapper-Skript mit `unset` vor dem Start lohnt den Aufwand nicht.

Gibt es das Volume `vos-db-<id>`, aber die Zugangsdaten (oder eine der beiden Dateien) nicht mehr, endet `install` mit Exit-Code 1: Ein neues Passwort passte nicht zur Rolle in der Datenbank. Die Meldung nennt `vos-supervisor remove <id> --purge`, um neu zu beginnen, und sagt dazu, dass das die Datenbank des Moduls samt allen Daten löscht.

### Umgebung des Moduls

| Variable | Wert |
| --- | --- |
| `VOS_DB_HOST` | `db` |
| `VOS_DB_PORT` | `5432` |
| `VOS_DB_NAME`, `VOS_DB_USER` | Name von Datenbank und Rolle, z. B. `imkerei` |
| `VOS_DB_PASSWORD_FILE` | `/run/secrets/db_password` |

Das Modul liest das Passwort aus der Datei. Den Vertrag für `VOS_DB_*` beschreibt später auch `sdk/`.

### Lebenszyklus

- `install`, `stop` und `start` behandeln beide Dienste. `install` und `start` warten, bis das Modul läuft und `db` `healthy` ist.
- `list` zeigt den Zustand des Moduls; läuft `db` nicht oder ist nicht `healthy`, hängt es `(db: <zustand>)` an.
- `remove` ohne `--purge` behält das Volume `vos-db-<id>` und `secrets/<id>` und nennt beide in der Ausgabe. Eine erneute Installation findet Datenbank und Zugangsdaten wieder.
- `remove --purge` löscht nach `down` das Daten-Volume, dann `vos-db-<id>` (damit sind Datenbank und Rolle weg) und zuletzt `secrets/<id>`. Jeder Schritt ist wiederholbar; schlägt einer fehl, bleiben die späteren Schritte und der Zustand erhalten, und ein erneutes `remove <id> --purge` setzt fort. Die Moduldaten in PostgreSQL sind personenbezogen; sie werden nur so gelöscht, mit der Sicherheitsabfrage. Löschfristen bleiben Sache des Moduls (`/vos/erase`).

Major-Upgrades von PostgreSQL, Rotation der Passwörter und Limits für `db` aus dem Manifest gibt es noch nicht. Backups: siehe [Backup](#backup).

## Backup

`vos-supervisor backup` sichert die Daten eines Moduls verschlüsselt und spielt sie wieder ein: bei `database: "postgres"` die Datenbank, bei `database: "sqlite"` das ganze Datenvolume `vos-mod-<id>-data`. Schlüssel, Ablageorte, Rotation, Format und die Wiederherstellung auf einem leeren System beschreibt [Backup und Wiederherstellung](backup.md); hier das Wichtigste für den Supervisor.

```sh
vos-supervisor backup create imkerei                       # Pfad der neuen Datei auf stdout
vos-supervisor backup create --all                         # alle Module mit eigener Datenbank, ein Pfad je Zeile
vos-supervisor backup verify <datei> --identity <datei>
vos-supervisor backup restore <datei> --identity <datei>   # fragt nach der Modul-ID
```

- **Wer sichert was:** Der Supervisor sichert als sein eigener Benutzer nur die Daten der Module, per `pg_dump` im Container `db` bzw. per `docker cp` aus dem angehaltenen Container des Moduls; eine Datenbank öffnet er dabei nie selbst, die Kerndatenbank schon gar nicht. Den Kern sichert `vos-core backup create`, das nie mit Docker spricht. Darum entstehen je Lauf getrennte Dateien.
- **Welche Module:** `postgres` und `sqlite`. Module ohne eigene Datenbank enden mit Exit-Code 2 „not supported yet“ (bei `--all`: übersprungen, Log `info`). Die Art liest der Supervisor aus dem gespeicherten `module.json`; das Backup erkennt man an seinem Eintrag (`database.pgdump` oder `volume.tar`). Ein Backup der einen Art lässt sich nicht auf ein Modul der anderen einspielen (Exit-Code 2).
- **create (`postgres`):** Sperrdatei; Reste `backup-tmp/dump-*` und `backup-tmp/volume-*` eines abgebrochenen Laufs (z. B. nach `SIGKILL` mitten im `pg_dump`) löscht jeder `create`- und `restore`-Lauf gleich nach der Sperre. `db` muss laufen und `healthy` sein (sonst Exit-Code 1 mit `vos-supervisor start <id>`). Dann `docker exec vos-db-<id>-postgres pg_dump --format=custom -U postgres -d <name>` (Peer-Anmeldung am Socket, kein Passwort, Zeitlimit 30 Minuten) in eine Datei unter `<dir>/backup-tmp/` (`0700`), die nach dem Verschlüsseln gelöscht wird. Zugangsdaten aus `secrets/<id>` kommen nie ins Backup. Zielordner `--out-dir`, sonst `VOS_BACKUP_DIR`, sonst `/var/backups/vereinos/modules` (`0700`, eigener Benutzer). Danach löscht er Backups dieses Moduls, die älter als `--keep-days` (Standard 14) sind; die 3 neuesten bleiben.
- **create (`sqlite`), „cold backup“:** Sperrdatei und Aufräumen wie oben. Läuft der Dienst `<id>`, legt der Supervisor die Markierung `backup-tmp/stopped-<id>` (`0600`) an, hält nur den Dienst an (`compose stop <id>`, ein Relay läuft weiter) und prüft, dass er wirklich steht. Hat das Modul noch keinen Container, legt `compose up --no-start --no-build` ihn an, ohne ihn zu starten. Dann liest `docker cp <container>:/data -` das Volume als tar (Zeitlimit 30 Minuten) in eine Datei `backup-tmp/volume-*` (`0600`). Dabei schreibt ein Filter das Archiv neu: nur Ordner und reguläre Dateien, Namen relativ zu `/data`, jeder Ordner vor seinem Inhalt, Besitzer `65532:65532`, Rechte ohne setuid, setgid und sticky. Symlinks, Hardlinks und Geräte fallen weg; im Log steht nur ihre Anzahl (`warn`, `skipped=N`). Danach startet der Supervisor nur diesen Dienst wieder (`compose up -d --no-deps <id>`) und wartet, bis er läuft, auch nach `SIGTERM`, und löscht die Markierung; erst dann verschlüsselt er die Kopie als Eintrag `volume.tar` und löscht sie (beim Vorher-Backup eines `update` wird sie stattdessen zum Schnappschuss, und das Modul bleibt aus, siehe [Update](#update)). Ein angehaltenes Modul wird gesichert und bleibt aus. Scheitert die Kopie, startet das Modul wieder, Exit-Code 1, es entsteht keine Datei. Scheitert nur der Neustart, ist das Backup geschrieben, Exit-Code 1 mit „module did not start“. Rotation wie oben. Bleibt nach einem hart abgebrochenen Lauf (`SIGKILL`, Stromausfall) die Markierung liegen, startet der nächste `create`-Lauf für das Modul es vor dem Backup wieder (auch bei `postgres`, deren Dienst ein abgebrochener Schnappschuss eines `update` angehalten hat) (`compose up -d --no-deps <id>`, Log `warn`), ebenso `serve` beim Start (vor dem Wiederherstellen der Relays); danach ist die Markierung weg. Scheitert der Start, bleibt sie, und `create` endet nach dem Backup mit Exit-Code 1. `stop` und `remove` löschen die Markierung, damit ein absichtlich angehaltenes Modul aus bleibt. Warum kein Online-Backup: Die Modul-Images haben kein `sqlite3` (distroless), der Supervisor öffnet keine Moduldatenbank und kennt unter rootless Docker den Pfad des Volumes nicht, und ein Schnappschuss nur der Datenbank passte nicht zu den Dateien daneben (etwa Anhänge). Ein angehaltenes Modul hat Datenbank, WAL und Dateien in einem Stand; nach einem `SIGKILL` beim Anhalten ist die Kopie absturzkonsistent, SQLite spielt das WAL beim Öffnen nach. Preis: Das Modul ist für die Dauer der Kopie aus (bei 5 GB etwa eine Minute), nachts also kurz nicht erreichbar.
- **Verwaiste Schnappschüsse:** Jeder `create`-Lauf (auch `--all`) löscht nach der Sperre einen Schnappschuss eines Updates, für den keine `update.json` mehr steht, bei `postgres` nur, wenn `db` läuft (siehe [Update](#update)).
- **create --all:** prüft Empfängerdatei und Zielordner einmal vorab (Fehler: Exit-Code 2, kein Modul angefasst) und sichert dann jedes installierte Modul mit `postgres` oder `sqlite` nacheinander wie `create <id>`, jedes mit eigener Sperrdatei und Rotation, `sqlite`-Module auch, wenn sie angehalten sind. Module ohne Datenbank und `postgres`-Module mit angehaltenem `db` überspringt er mit einer Log-Zeile (bei angehaltenen bleiben die alten Backups, weil die Rotation nur nach einem Erfolg läuft). Ein Fehler bei einem Modul (`db` nicht `healthy`, Sperrdatei, `pg_dump`, `docker cp`) hält die übrigen nicht auf. Schluss auf stderr: `backed up N, skipped M, failed: <ids>`; Exit-Code `1`, sobald ein Modul fehlschlug. Das Debian-Paket ruft das jede Nacht über `vos-supervisor-backup.timer` auf (siehe [Backup und Wiederherstellung](backup.md#zeitplan)).
- **restore (`postgres`):** Das Modul muss installiert sein, in der Version des Backups oder einer neueren (sonst Exit-Code 2 mit dem passenden `install`-Hinweis; ein älteres Backup geht mit Warnung). Ablauf: Sicherheitsabfrage wie bei `remove --purge` (mit `--identity -` oder ohne Terminal nur mit `--yes`), Sperrdatei, vollständige Prüfung (beschädigt: Exit-Code 3, nichts geändert), Dienst `<id>` anhalten (`db` läuft weiter), neue Datenbank `<name>_restore` (Eigentümer `<name>`, `REVOKE CONNECT … FROM PUBLIC`), `docker exec -i -e PGPASSWORD … pg_restore --single-transaction --exit-on-error --no-password -h 127.0.0.1 -p 5432 -U <name> -d <name>_restore` aus dem entschlüsselten Strom: angemeldet als Modulrolle über TCP mit `scram-sha-256`, nicht als Superuser (`--role` wäre nur `SET ROLE` und ließe sich mit `RESET ROLE` zurücknehmen). Das Passwort aus `secrets/<id>/db_password` steht nur in der Umgebung des `docker`-Aufrufs, nicht in den Argumenten. Bei einem Fehler: `<name>_restore` löschen, Modul starten, Exit-Code 1, alte Daten unverändert. Sonst in einer Transaktion `<name>` → `<name>_old` und `<name>_restore` → `<name>` umbenennen, `<name>_old` löschen, Modul starten und wie `start` höchstens 30 Sekunden warten.
- **restore (`sqlite`):** Version und Sicherheitsabfrage wie oben; Empfängerdatei und Zielordner (`--recipients`, `--out-dir`, wie bei `create`) prüft er gleich nach der Sperre (Fehler: Exit-Code 2). Dann die vollständige Prüfung samt innerem Aufbau von `volume.tar` (nur Ordner und reguläre Dateien, gültige relative Namen, keine doppelten, jeder Ordner vor seinem Inhalt; sonst Exit-Code 3, nichts geändert). Danach ein **Vorher-Backup** des aktuellen Volumes über den `create`-Weg in den Zielordner, ohne Rotation; das Modul bleibt dabei angehalten. Scheitert es oder `compose down`, startet das Modul wieder, falls es vorher lief (die Markierung zeigt das), Exit-Code 1, nichts geändert; ein vorher angehaltenes bleibt aus. Steht der Restore nach einem zurückgenommenen Update aus (`restore_pending`), legt das Vorher-Backup keine Markierung an und startet das Modul nie, auch nicht ein von Hand gestartetes und auch nicht nach einem Fehler: Die alte Version darf nicht auf womöglich migrierten Daten laufen, und `serve` fände sonst eine Markierung, die es wieder startet. Die Markierung geht vor `compose down` weg, so startet nach einem hart abgebrochenen Restore niemand das Modul mit leerem Volume. Die Ausgabe nennt das Vorher-Backup; liegt es nicht im Standard-Zielordner (`--out-dir` ungleich `VOS_BACKUP_DIR` bzw. `/var/backups/vereinos/modules`), rotiert es kein nächtlicher Lauf, und die Ausgabe fordert auf, die Datei zu löschen. Dann `compose down`, `docker volume rm vos-mod-<id>-data` und `compose up --no-start --no-build`: Das neue Volume füllt Docker wie bei der Installation aus dem Image (so gehört `/data` wieder `65532`; Dateien, die das Image in `/data` mitbringt, sind danach wieder da). Ein zweiter Lesedurchgang schreibt `volume.tar` durch denselben Filter direkt aus dem entschlüsselten Strom in `docker cp -a - <container>:/data`, unverschlüsselt liegt nichts auf der Platte, und vergleicht die SHA-256 mit der Prüfsumme. Zuletzt startet das Modul und `restore` nennt die Datei des Vorher-Backups. **Fehler nach dem Löschen des Volumes:** Exit-Code 1, das Modul bleibt aus (es startete sonst mit leeren Daten), die Meldung nennt das Vorher-Backup und den Befehl, es einzuspielen. Denselben Restore noch einmal auszuführen ist gefahrlos.
- **Logs:** Modul-ID, Dateiname, Größe, Dauer, Ausfalldauer (`downtime`), Anzahl übersprungener Einträge, Fehlerart. Die Meldungen von `pg_restore` und `docker cp` gibt der Supervisor nicht aus, weil sie Datensätze oder Dateinamen aus dem Volume zitieren können; die von `pg_restore` stehen im Log von `db`.
- **Prüfprotokoll:** Der Supervisor erreicht das Prüfprotokoll des Kerns nicht; Modul-Backups stehen nur in seinem Log.

## Namen

Modul-IDs dürfen Bindestriche enthalten (`^[a-z][a-z0-9-]{1,31}$`). Darum darf kein Name eines Moduls gleich einem Namen eines anderen Moduls sein, dessen ID nur länger ist (`foo` und `foo-db`, `foo-data`, `foo-pg`). Die Regel: Jede Art von Objekt der Datenbank hat eine eigene Vorsilbe (`vos-db-`, die Modulobjekte behalten `vos-mod-`), und nach der ID folgt nichts oder eine feste Endung, mit der kein anderer Name derselben Art endet.

| Objekt | Name | bei |
| --- | --- | --- |
| Compose-Projekt | `vos-<id>` | allen |
| Netz des Moduls | `vos-mod-<id>` | allen |
| Netz der Datenbank | `vos-db-<id>` | `postgres` |
| Volume des Moduls | `vos-mod-<id>-data` | `sqlite` |
| Volume der Datenbank | `vos-db-<id>` | `postgres` |
| Container des Moduls | `vos-<id>-<id>-1` (von Compose: Projekt, Dienst, Nummer) | allen |
| Container `db` | `vos-db-<id>-postgres` (`container_name`) | `postgres` |
| Container des Relays | `vos-<id>-vos_relay-1` (Dienst `vos_relay`) | `ingress` |
| Netz des Relays über TCP | `vos-relay-<id>` (nicht `internal`) | `ingress` mit `--dev-relay-port(s)`, nur Entwicklung |
| Socket-Ordner | `<ingress_dir>/<id>/` | `ingress` |
| Compose-Secrets, -Configs | Schlüssel in `compose.json` des Projekts; Dateien unter `secrets/<id>/` und `modules/<id>/` | `postgres` |
| Ersatzdatei, Ordner | `<dir>/.down-<id>.json`, `<dir>/modules/<id>/`, `<dir>/secrets/<id>/` | allen |

Docker trennt Netze, Volumes und Container; gleiche Namen verschiedener Arten (Netz und Volume `vos-db-<id>`) stören sich nicht. Warum es kollisionsfrei ist:

- `vos-mod-<a>`, `vos-db-<b>` und `vos-relay-<c>` unterscheiden sich schon in der Vorsilbe; `vos-mod-<a>-data` und `vos-db-<b>` ebenso. Innerhalb einer Vorsilbe ist der Name nur für dieselbe ID gleich.
- Compose benennt Container `<projekt>-<dienst>-<nummer>`; der Dienst des Moduls heißt wie seine ID. `vos-<a>-<a>-1` ist nur für dieselbe ID gleich. Ohne eigenen Namen hieße der Container `db` von `c-db-c` wie der Modulcontainer von `c-db` (`vos-c-db-c-db-1`); darum bekommt `db` einen Namen, der nicht auf eine Nummer endet. Aus demselben Grund darf ein Modul mit `postgres` nicht `db` heißen.
- Compose-Secrets und -Configs mit `file:` sind keine Docker-Objekte, sondern Bind-Mounts innerhalb des Projekts.

Zusätzlich prüft `install` vor `compose up`, ob ein vorhandenes Netz oder Volume mit dem Zielnamen das Projekt-Label `vos-<id>` trägt (Exit-Code 2 sonst, siehe oben). Ein Unit-Test prüft alle Namen paarweise über viele IDs aus Teilen wie `foo`, `db`, `data`, `pg`, `relay`; ein Integrationstest installiert `<id>-db` und `<id>` nebeneinander.

### Fremdes Volume

Bricht `install` ab, weil ein Volume mit dem Zielnamen ohne passendes Label existiert (etwa von Hand angelegt, um Daten zurückzuspielen), hilft Umbenennen nicht: Docker kann Volumes nicht umbenennen, und Labels lassen sich nachträglich nicht setzen. Hat das Volume keine Daten, die du brauchst, reicht `docker volume rm -- <name>`. Sonst die Daten erst sichern:

1. `docker volume create vos-sicherung-<id>` und kopieren: `docker run --rm -v <name>:/von:ro -v vos-sicherung-<id>:/nach busybox cp -a /von/. /nach/`
2. Prüfen, dass die Kopie vollständig ist, dann `docker volume rm -- <name>`.
3. `vos-supervisor install …` legt das Volume neu und mit Label an; danach `vos-supervisor stop <id>`.
4. Zurückkopieren: `docker run --rm -v vos-sicherung-<id>:/von:ro -v <name>:/nach busybox cp -a /von/. /nach/`, dann `vos-supervisor start <id>` und `docker volume rm -- vos-sicherung-<id>`.

Beim Volume `vos-db-<id>` passt das nur zu Daten desselben Moduls mit denselben Zugangsdaten in `<dir>/secrets/<id>/`; sonst kann sich das Modul nicht an seiner Datenbank anmelden.

**Bestand:** Für Module ohne `postgres` (aus #13 und #14 installiert) ändert sich kein Name: Projekt, Netz `vos-mod-<id>`, Volume `vos-mod-<id>-data` und Container bleiben, ihre `compose.json` ist byte-gleich. Nur die Ersatzdatei von `remove` nennt als zweites Netz jetzt `vos-db-<id>` statt `vos-mod-<id>-db`, als drittes `vos-relay-<id>`; solche Netze gab es vorher nie. Module mit `postgres` gab es vor dieser Benennung nicht.

## Zustandsordner

```
<dir>/lock                          Sperrdatei während install, update, stop, start, remove, backup create und restore
<dir>/catalog/current.json          gültiges Paar und höchstes eingespieltes issued des signierten Katalogs (0600; lock während catalog import), siehe Signierter Katalog
<dir>/catalog/pair-<zahl>/          vereinos-catalog.json und vereinos-catalog.json.sig eines Imports (Ordner 0700, Dateien 0600); der vorige bleibt stehen
<dir>/catalogs/<p>/                 dasselbe für den Katalog des Herausgebers <p> (Kataloge Dritter), mit eigenem current.json und lock
<dir>/backup-tmp/                   unverschlüsselter Abzug (dump-*) oder Volume-Kopie (volume-*), nur während backup create und der Vorher-Backups von restore und update (0700); stopped-<id>, solange ein Backup oder der Schnappschuss eines Updates das Modul angehalten hat
<dir>/.down-<id>.json               Ersatz-Compose-Datei, nur während remove ohne compose.json
<dir>/modules/<id>/module.json      Kopie des installierten Manifests
<dir>/modules/<id>/compose.json     erzeugte Compose-Datei
<dir>/modules/<id>/state.json       {id, version, image, digest, installed_at, updated_at, database, ingress, publisher}; updated_at nur nach einem Update, database nur bei postgres, ingress nur mit Relay, publisher nur für Module Dritter
<dir>/modules/<id>/update.json      Markierung, solange ein Update läuft, abgebrochen ist oder sein Restore aussteht (phase): Versionen, Digests, Datenbank, Backup-Datei, Art des Schnappschusses (snapshot) und seine Prüfsumme (snapshot_sha256)
<dir>/modules/<id>/previous/        module.json, compose.json, state.json der Version vor dem letzten Update (0700)
<dir>/modules/<id>/snapshot/        volume.tar, Schnappschuss der Daten eines sqlite-Moduls nur während eines Updates (Ordner 0700, Datei 0600; bei postgres die Datenbank <name>_preupdate in db), siehe Update
<dir>/modules/<id>/initdb.sql       Init-Skript der Datenbank, nur bei postgres (0644)
<dir>/secrets/<id>/db_admin_password  Passwort des Superusers postgres, nur bei postgres (0644)
<dir>/secrets/<id>/db_password      Passwort der Modulrolle, nur bei postgres (0644)
<dir>/secrets/<id>/oidc_client_secret  Client-Secret, nur mit Anmeldung durch den Kern (0644)
<dir>/secrets/<id>/publisher        Herausgeber behaltener Daten: nach remove ohne --purge, während der Installation eines Dritten (0600)
<ingress_dir>/<id>/http.sock        Socket des Relays, nur bei ingress (Ordner 01733, siehe Relay)
<ingress_dir>/<id>/core.sock        Socket des Kerns für den Rückweg; legt vos-core an, remove löscht ihn mit dem Ordner
```

Ordner haben Rechte `0700`, Dateien `0600` (Ausnahmen bei `postgres`, siehe [Zugangsdaten](#zugangsdaten)). Vor jedem Zugriff prüft `install` den Zustandsordner, `modules/` und `modules/<id>`, bei `postgres` auch `secrets/` und `secrets/<id>`: Jeder muss ein echtes Verzeichnis sein (kein Symlink), unter Unix dem eigenen Benutzer gehören und darf Gruppe und anderen keine Rechte geben. Sonst endet `install` mit Exit-Code 2 und nennt den Ordner (etwa mit `chmod 700 <ordner>`); der Supervisor ändert nichts still. Fehlende Ordner legt er selbst mit `0700` an. `stop`, `start` und `remove` prüfen genauso, legen `modules/<id>` aber nie an. Unter Windows wird nur auf Verzeichnis und Symlink geprüft. Jede Datei wird über eine temporäre Datei und Umbenennen geschrieben, also nie halb. `installed_at` ist RFC 3339 in UTC und bleibt bei einer erneuten Installation derselben Version erhalten. Schlägt die erste Installation fehl, gibt es kein `state.json`, und `list` zeigt das Modul nicht.

Der Zustand liegt bewusst beim Supervisor und nicht in der Kerndatenbank: Supervisor und Kern laufen unter verschiedenen Benutzern, der Supervisor öffnet die Kerndatenbank nicht, und der Kern soll ohne Wissen über Docker laufen.

**Sperrdatei:** `install`, `update`, `stop`, `start` und `remove` (auch als Auftrag von `serve`) sowie `backup create` und `backup restore` legen `<dir>/lock` exklusiv an und löschen sie am Ende. Gibt es sie schon, enden sie mit Exit-Code 1 und nennen den Pfad. Läuft kein anderer `vos-supervisor` mehr (etwa nach einem Absturz), die Datei von Hand löschen; der Supervisor übernimmt sie nie still.

## Betrieb mit rootless Docker (Debian 13)

Im Betrieb läuft Docker rootless unter einem eigenen Benutzer, damit ein Ausbruch aus einem Container keine Root-Rechte am Host bringt. Der Supervisor ist **nicht** in der Gruppe `docker`: Die Gruppe gäbe Root-Rechte am Host, und `install` lehnt den systemweiten (rootful) Daemon ohne `--allow-rootful` ohnehin ab.

### Im Debian-Paket

Das Paket `vereinos` (siehe [Installation](installation.md)) richtet das selbst ein:

- **`vos-docker.service`** startet `dockerd-rootless.sh` aus `docker.io` als Systemdienst unter `vereinos-supervisor`, ohne Linger (`loginctl enable-linger` ist nicht nötig). Daten in `/var/lib/vereinos-docker`, der Socket ist `/run/vereinos-docker/docker.sock`. Der Ordner `/run/vereinos-docker` hat 0700: Nur `vereinos-supervisor` erreicht Docker, der Kern nicht. Die untergeordneten IDs (`/etc/subuid`, `/etc/subgid`) trägt das Paket ein. Die Unit: [`packaging/systemd/vos-docker.service`](../packaging/systemd/vos-docker.service).
- **Grenzen der Module:** Rootless Docker setzt Speicher- und CPU-Grenzen nur mit dem Cgroup-Treiber `systemd`, und der fragt den User-Manager des Docker-Benutzers über dessen Sitzungsbus (Paket `dbus-user-session`). Mit dem Treiber `cgroupfs` oder einer an den Systemdienst delegierten Cgroup ignoriert Docker 26.1 jede Grenze („Running in rootless-mode without cgroups“). Deshalb startet `vos-docker` vor `dockerd` den User-Manager `user@<uid>.service` von `vereinos-supervisor` (als root, nur dieser eine Befehl). Ohne Linger läuft er nur, solange er gebraucht wird; beim Entfernen des Pakets hält `prerm` ihn an. Die Container liegen dann in dessen Cgroup (`user@<uid>.service`), die die Controller `cpu`, `memory` und `pids` hat; `docker info` zeigt `Cgroup Driver: systemd` und `rootless`.
- **`vos-supervisor.service`** (`serve`) läuft mit `DOCKER_HOST=unix:///run/vereinos-docker/docker.sock`, `Requires=` und `After=vos-docker.service`. `HOME` und `DOCKER_CONFIG` zeigen auf `/var/cache/vereinos-supervisor`, damit die Docker-CLI nichts in den Zustandsordner schreibt.

Ein Modul installiert die Administration (bis die Oberfläche das übernimmt) als `vereinos-supervisor` mit derselben Umgebung:

```sh
cd /    # docker build braucht einen lesbaren Arbeitsordner; install selbst nicht
sudo -u vereinos-supervisor env DOCKER_HOST=unix:///run/vereinos-docker/docker.sock \
  HOME=/var/cache/vereinos-supervisor DOCKER_CONFIG=/var/cache/vereinos-supervisor/docker \
  vos-supervisor install --manifest /usr/share/vereinos/catalog/<id>/module.json
```

`vos-docker` startet bei einem Update von `vereinos` nicht neu, damit die Module weiterlaufen. Nach einem Update von `docker.io` oder `rootlesskit` aus Debian: `sudo systemctl restart vos-docker`.

### Ohne Paket

Von Hand nach der Docker-Dokumentation [Rootless mode](https://docs.docker.com/engine/security/rootless/) (Pakete `uidmap`, `dbus-user-session`, dann `dockerd-rootless-setuptool.sh install` als dieser Benutzer und `loginctl enable-linger`). Danach:

```sh
export DOCKER_HOST=unix:///run/user/$(id -u)/docker.sock
vos-supervisor install --manifest modules/<id>/module.json --dir /var/lib/vereinos-supervisor
```

Der Supervisor erkennt rootless Docker an `name=rootless` in `docker info` (SecurityOptions).

## Entwicklung mit Docker Desktop

Docker Desktop (Windows, macOS) läuft nicht rootless. Für die Entwicklung ohne Oberfläche des Moduls reicht:

```sh
docker build -t codeberg.org/oerm/vereinos-<id>:<version> modules/<id>
vos-supervisor install --manifest modules/<id>/module.json --no-pull --allow-rootful --dir ./.supervisor
vos-supervisor list --dir ./.supervisor
docker compose -p vos-<id> -f ./.supervisor/modules/<id>/compose.json logs
```

Mit `--no-pull` muss bei einem Modul mit `postgres` auch das PostgreSQL-Image lokal vorhanden sein: `docker pull docker.io/library/postgres@sha256:898c60cb390d1085bc97bdd6a1ae968757421df394b071848b52b1c09c89d6a5` (der Digest steht in `core/internal/supervisor/compose.go`). Unter Docker Desktop (Windows, macOS) zeigt der Container die eingebundenen Passwortdateien mit anderen Rechten an; die Prüfung auf `0700` entfällt unter Windows ohnehin.

Aufräumen: `vos-supervisor remove <id> --dir ./.supervisor`, mit `--purge --yes` samt Daten. Das Image löscht der Supervisor nicht (`docker image rm`).

### Module mit Oberfläche: Relay über TCP

Unix-Sockets gehen nicht über die Grenze der VM von Docker Desktop: Weder `http.sock` (Oberfläche) noch `core.sock` (Rückweg) funktionieren dort, und unter Windows ist `vos-supervisor.exe` kein Linux-Programm, das als Relay laufen könnte. Für die Entwicklung gibt es deshalb einen **ausdrücklich eingeschalteten** Modus, in dem das Relay TCP auf 127.0.0.1 spricht. „Öffnen“ und `http://core:8080` funktionieren dann wie unter Linux. Den Ablauf Schritt für Schritt (Windows 11, Git Bash) beschreibt [CONTRIBUTING.md](../CONTRIBUTING.md#module-mit-oberfläche-unter-docker-desktop).

**Doppelt eingeschaltet, nie im Paket:** Supervisor mit `--allow-rootful --dev-relay-ports <B>` (bei `serve`) bzw. `--dev-relay-port <h>` (bei `install`), Kern mit `dev_relay_ports` = `B` (siehe [Konfiguration](konfiguration.md)). Beide schreiben beim Start eine `WARN`-Zeile „development only“. Das Debian-Paket setzt keinen dieser Schalter; ein Test (`packaging_test.go`) prüft das. Bestehende Module wechseln den Modus nicht: Dafür das Modul entfernen und neu installieren.

**Ports.** Ab der Basis `B` gibt es 100 Paare: `h = B+2k` ist die Oberfläche (das Relay veröffentlicht `127.0.0.1:h`), `h+1` der Rückweg (der Kern lauscht auf `127.0.0.1:h+1`). Der **Kern vergibt** die Ports: Bei einer Neuinstallation behält ein Modul sein `h`, wenn sein Upstream schon `http://127.0.0.1:h` im Bereich ist; sonst bekommt es das kleinste Paar, das kein anderer Upstream belegt und dessen beide Ports sich gerade auf 127.0.0.1 binden lassen. Ist keines frei, startet der Kern keinen Auftrag (`500`). Er speichert nur den Upstream `http://127.0.0.1:h` in der vorhandenen Spalte und leitet `h+1` daraus ab; der Supervisor meldet nichts, eine Migration gibt es nicht. Dynamische Ports von Docker scheiden aus: Sie ändern sich, wenn der Container neu entsteht, und der Kern müsste sie dem Supervisor glauben. Der Supervisor prüft `relay_port` gegen seinen Bereich (siehe [Aufträge](#aufträge-installieren-und-entfernen)). Der Port von `addr` des Kerns darf nicht im Bereich `[B, B+200)` liegen.

**Compose.** Gegenüber dem Socket-Modus ändert sich nur `vos_relay`:

| Einstellung | Socket-Modus | über TCP |
| --- | --- | --- |
| Mount | `<ingress_dir>/<id>` nach `/run/vos-ingress` | keiner |
| Netze | `vos-mod-<id>` (Alias `core`) | `vos-mod-<id>` (Alias `core`) und `vos-relay-<id>` (nicht `internal`): Docker veröffentlicht keine Ports eines Containers, der nur in `internal`-Netzen hängt |
| `ports` | keine | `{"target": 8081, "host_ip": "127.0.0.1", "published": "<h>"}` |
| `extra_hosts` | keine | `host.docker.internal:host-gateway` |
| Befehl | `relay --listen /run/vos-ingress/http.sock --to <id>:<port> --core-listen :8080 --core-to /run/vos-ingress/core.sock` | `relay --listen-tcp :8081 --to <id>:<port> --core-listen :8080 --core-to-tcp host.docker.internal:<h+1>` |

Der Moduldienst ist byte-gleich zum Socket-Modus: nur das eigene Netz, `VOS_CORE_URL=http://core:8080`, keine Ports. `install` legt keinen Socket-Ordner an; `serve` und `start` erkennen das Relay über TCP (kein Mount, `ports`) und starten es ohne Ordner neu. Die Ersatzdatei von `remove` nennt `vos-relay-<id>` immer mit.

**`host.docker.internal`** steht über `extra_hosts` in `/etc/hosts` des Relays. Das Relay ist rein Go, ohne cgo und ohne `nsswitch.conf`, und schaut zuerst in `/etc/hosts`: Es gibt keine DNS-Anfrage und damit keinen Abfluss an fremde Resolver. Auch ohne den Eintrag störte die Sperre aus „Namen nur im eigenen Netz“ nicht: Der Name hat zwei Punkte und wird absolut gefragt; `ndots:1` sperrt nur Namen ohne Punkt. `dns_search` und `dns_opt` bleiben unverändert.

**Annahme und Vorprobe:** Docker Desktop leitet Verbindungen zu `host.docker.internal` an den Loopback des Hosts weiter (Windows, macOS); nur so erreicht das Relay den Kern auf `127.0.0.1:h+1`. Vor dem ersten Versuch prüfen, mit dem Kern auf `127.0.0.1:<port>`:

```sh
docker run --rm --add-host host.docker.internal:host-gateway busybox wget -qO- http://host.docker.internal:<port>/vos/health
```

Antwortet das nicht, geht der Rückweg so nicht (die Oberfläche schon). Austauschbar sind dafür genau zwei Stellen: das Ziel des Relays (`hostGateway` in `core/internal/supervisor/ingress.go`) und die Adresse, auf der der Kern lauscht (`backchannel.TCP`, `core/internal/backchannel/tcp.go`). Unter Linux erreicht `host.docker.internal` einen Kern auf 127.0.0.1 nicht; dort gibt es die Sockets.

**Sicherheit und Grenzen** (nur Entwicklung):

- **127.0.0.1 ist für jeden lokalen Prozess offen – auch für Webseiten im Browser des Entwicklers.** Niemand prüft dort den `Host`-Header; eine fremde Seite kann per DNS-Rebinding Antworten von `h` lesen. Deshalb den Entwicklungsmodus nur mit Testdaten nutzen und beim Surfen nebenher vorsichtig sein.
- **127.0.0.1, lokale Prozesse:** Über `h` erreicht er die Oberfläche eines Moduls an der `/vos`-Sperre und der Header-Bereinigung des Kerns vorbei. Über `h+1` erreicht er nur die Allowlist des Rückwegs; Token und Modul-APIs brauchen weiter das Client-Secret.
- Sind Kern bzw. Relay aus, kann ein lokaler Prozess `h+1` bzw. `h` belegen und bekommt dann Token-Anfragen samt Client-Secret bzw. die Anfragen der Besucher. Belegt jemand `h+1`, warnt der Kern mit Modul-ID und Port und versucht es beim nächsten Abgleich (alle 5 Sekunden) erneut.
- **Modulgrenzen:** Unter Docker Desktop erreichen Module mit `egress: true` jeden Loopback-Port des Hosts, auch `h+1` fremder Module. Die Bindung an den Port gilt dort nur für Module ohne `egress`; sonst schützt das Client-Secret, denn der Kern prüft auch über den Rückweg, dass die Client-ID das Modul des Ports ist (ein fremdes Secret ergibt `401 invalid_client`).
- Das Relay bekommt mit `vos-relay-<id>` ein Netz mit Internet, verbindet nur zu `<id>:<port>` und `host.docker.internal:<h+1>`. Läuft der Modul-Container nicht, fragt Docker den Namen `<id>` aber beim DNS des Rechners nach; meldet das lokale Netz (z. B. ein Router) ein Gerät dieses Namens, gingen Anfragen der Besucher dorthin. Darum Modul-IDs wählen, die im eigenen Netz nicht als Gerätename vorkommen. Das Modul bleibt im `internal`-Netz.
- Die Architektur der Relay-Datei prüft der Supervisor nicht gegen `docker info`: Sie muss zu Docker Desktop passen. `go build` nimmt ohne `GOARCH` die des Rechners, und die passt.
- Logs nennen nur Modul-ID, Port und Fehlerart.

Die Integrationstests (`go test ./core/internal/supervisor/`, nicht mit `-short`) bauen ein kleines Image aus `busybox`, installieren es so und prüfen die Härtung an den laufenden Containern. Der erste prüft danach `stop`, `start`, `remove` (Daten in `/data` überleben eine erneute Installation; `remove` auch ohne `compose.json`, während kaputte `compose.yaml` und `.env` im Arbeitsordner, in `$TMPDIR` und über dem Zustandsordner liegen) und `remove --purge`. Der zweite installiert das Image als Modul mit `database: "postgres"` und prüft: beide Container gehärtet (Benutzer, read-only, `cap_drop`, keine Ports, Netze), `db:5432` aus dem Modul erreichbar, aus einem Container nur im Netz `vos-mod-<id>` weder über den Namen noch über die Adresse, Anmeldung per TCP als Modulrolle (kein Superuser, nicht an der Datenbank `postgres`, falsches Passwort abgelehnt), eine Tabelle übersteht `stop`/`start` sowie `remove` und erneutes `install` (mit denselben Zugangsdaten), ein zweiter Lauf des Init-Skripts scheitert, ohne dass ein Passwort im Log von `db` steht, und nach `remove --purge --yes` sind Container, beide Netze, beide Volumes und `secrets/<id>` weg. Der dritte installiert ein Modul `<id>-db` mit `egress: true` und daneben `<id>` mit `postgres`: Die Netze sind getrennt, `<id>-db` erreicht `db` von `<id>` weder über `db`, den Containernamen noch die Adresse, `remove <id>-db --purge` lässt `<id>` laufen, und `install` mit einem fremden Netz `vos-db-<id>` endet mit Exit-Code 2. Der vierte installiert ein Modul mit `postgres`, legt eine Tabelle mit Zeilen an, sichert, löscht eine Zeile und stellt mit `backup restore --yes` wieder her: Die Zeile ist zurück, nur die Datenbank `<name>` bleibt (gehört der Modulrolle, kein `CONNECT` für andere), das Modul läuft und schreibt als Modulrolle. Ein beschädigtes Backup endet mit Exit-Code 3, ein Abzug, an dem `pg_restore` scheitert, mit Exit-Code 1; beide Male bleiben die Daten unverändert, und das Modul läuft. Nach jedem Lauf ist `backup-tmp/` leer. Der fünfte baut `vos-supervisor` mit `CGO_ENABLED=0` und installiert ein busybox-Modul mit `ingress` und `egress: false`: Über `<ingress_dir>/<id>/http.sock` antwortet das Modul, es hat keinen Mount, nur sein `internal`-Netz und kein Internet, das Relay genau seinen einen Mount, keine Ports und den Alias `core`; ein Test-Server an `<ingress_dir>/<id>/core.sock` antwortet auf `wget -qO- http://core:8080/x` aus dem Modul, das `VOS_CORE_URL` kennt und in `/etc/resolv.conf` keine Suchdomäne, aber `ndots:1` hat; Modul und Relay haben laut `docker inspect` die Suchdomäne `.` und `ndots:1`; nach `remove` ist der Socket-Ordner weg. Er braucht den Befehl `go`, und die Pfade müssen für den Daemon dieselben sein (auf dem Host laufen lassen oder `TMPDIR` mit demselben Pfad einbinden). Der sechste (`TestIntegrationRelayTCP`) installiert dasselbe Modul mit `--dev-relay-port` und `--relay-binary` (das eigene Programm gilt dabei als unbrauchbar, wie `vos-supervisor.exe` unter Windows): `http://127.0.0.1:<h>/` erreicht das Modul vom Host aus; laut `docker inspect` hat das Relay nur `127.0.0.1:<h>→8081`, genau die Netze `vos-mod-<id>` und `vos-relay-<id>`, keinen Mount und `ExtraHosts` mit `host-gateway`, das Modul hängt nur im `internal`-Netz; es gibt keinen Socket-Ordner, und nach `remove` sind `vos-relay-<id>` und der Port weg. Läuft er in einem Container, braucht der das Netz des Hosts. Den Rückweg über `host.docker.internal` prüft er nicht (unter Linux erreicht der den Loopback des Hosts nicht). Der siebte (`TestIntegrationBackupSQLite`) installiert ein busybox-Modul mit `sqlite`, dessen Image `/data` mit Besitzer `65532` und einer Datei anlegt, schreibt Dateien (eine mit setuid-Bit, einen Symlink), sichert, ändert und löscht Dateien und stellt wieder her: Der alte Inhalt ist da, alles in `/data` gehört `65532:65532`, das setuid-Bit und der Symlink sind weg, die Datei aus dem Image ist wieder da, das Modul läuft und kann in `/data` schreiben, und das Vorher-Backup ist intakt. Damit prüft er, dass `docker cp -a` in das Volume eines nur angelegten Containers mit read-only Root schreibt und dass Docker das neue Volume aus dem Image füllt. Ein beschädigtes Backup endet mit Exit-Code 3 ohne Änderung; ein angehaltenes Modul wird gesichert und bleibt aus. `TestIntegrationComposeRefresh` startet ein busybox-Modul mit `sqlite` auf einer älteren `compose.json` ohne `pids_limit`; nach `compose refresh` zeigt `docker inspect` das Limit, die Datei gleicht der von `install`, und die Daten in `/data` sind unverändert. Ohne erreichbaren Docker-Daemon werden sie übersprungen; der zweite bis vierte auch, wenn sich das PostgreSQL-Image nicht ziehen lässt.
