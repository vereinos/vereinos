# Supervisor `vos-supervisor`

Der Supervisor betreibt Module als Container. Er ist ein eigenes Programm neben dem Kern und das einzige in VereinOS, das mit Docker spricht (siehe [Architektur](architektur.md), Abschnitt 2). Der Kern kennt Docker nicht und läuft auch ohne Supervisor.

In dieser Stufe kann der Supervisor ein Modul aus seinem Manifest (`module.json`) **installieren und starten** und seine Oberfläche über ein [Relay](#relay) an einem Unix-Socket erreichbar machen, die installierten Module **auflisten**, dem Kern ihren Zustand und Verbrauch über einen Unix-Socket **melden** (siehe [Schnittstelle für den Kern](#schnittstelle-für-den-kern)) und ein Modul **anhalten, wieder starten und entfernen** – wahlweise mit seinen Daten. Über denselben Socket installiert und entfernt er im Auftrag des Kerns Module aus dem [Katalog](supervisor-schnittstelle.md#katalog), den das Paket mitbringt; so geht das auch in der Oberfläche. Ein Modul mit `database: "postgres"` bekommt dabei eine eigene PostgreSQL-Instanz (siehe [PostgreSQL je Modul](#postgresql-je-modul)). Deren Datenbank, bei `database: "sqlite"` das Datenvolume, kann der Supervisor verschlüsselt **sichern und wiederherstellen** (siehe [Backup](#backup)). Ein installiertes Modul bringt `update` auf die Version des Katalogs, mit verschlüsseltem Backup vorher, Rückweg bei Fehlern (siehe [Update](#update)) und 7 Tagen [Rückbau](#rückbau) danach; die Images der Katalog-Module sind dabei auf einen Digest aus dem signierten Paket festgelegt. Neue Modul-Versionen kommen auch ohne neues Paket, über einen [signierten Katalog](supervisor-schnittstelle.md#signierter-katalog) des Maintainers. Die Administration startet Updates auch in der Oberfläche (Modulübersicht, Knopf „Auf … aktualisieren“, mit Vergleich alt → neu und Zustimmung); Signaturen an den Images selbst folgen.

## Befehle

```sh
vos-supervisor install --manifest modules/<id>/module.json [--digest sha256:…] [--no-pull] [--allow-rootful]
                       [--ingress-dir <ordner>] [--dev-relay-port <port>] [--relay-binary <datei>] [--dir <ordner>]
vos-supervisor install --catalog-id <id> [--publisher <name>] [--catalog <ordner>] [--signers <datei>] [--publisher-signers <datei>]
                       [--no-pull] [--allow-rootful] [--ingress-dir <ordner>] [--dir <ordner>]
vos-supervisor update <id> [--catalog <ordner>] [--signers <datei>] [--publisher-signers <datei>] [--no-pull] [--allow-rootful]
                      [--recipients <datei>] [--out-dir <ordner>] [--dir <ordner>]
vos-supervisor update <id> --rollback [--yes | --abandon-snapshot --yes] [--dir <ordner>]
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
| `--catalog-id <id>` | nur `install`, statt `--manifest`: das Modul `<id>` aus dem [Katalog](supervisor-schnittstelle.md#katalog), gezogen über den Digest aus seiner `image.json` (sonst `not_pinned`, außer mit `--no-pull`). Mit `--digest` Exit-Code 2. |
| `--publisher <name>` | nur `install --catalog-id`: Herausgeber des Moduls. Pflicht für ein Modul aus dem [Katalog eines Dritten](supervisor-schnittstelle.md#kataloge-dritter); fehlt die Option dort oder nennt sie einen anderen Herausgeber, Exit-Code 2 mit dem Herausgeber des Eintrags. |
| `--digest sha256:…` | nur `install --manifest`: erwarteter Image-Digest. Weicht das gezogene Image ab, bricht `install` ab (`digest_mismatch`). |
| `--no-pull` | kein `docker pull`; das Image `<image>:<version>` muss lokal vorhanden sein (Entwicklung). Bei `serve` gilt es für jeden Auftrag. |
| `--allow-rootful` | erlaubt einen Docker-Daemon, der als root läuft, mit Warnung. **Nur für die Entwicklung**, etwa mit Docker Desktop. Bei `serve` gilt es für jeden Auftrag. |
| `--purge` | nur `remove`: auch die Daten des Moduls löschen, unwiederbringlich. |
| `--yes` | nur `remove --purge`, `backup restore`, `update --rollback --abandon-snapshot` und `update --rollback` nach einem gelungenen Update: ohne Sicherheitsabfrage. |
| `--out-dir`, `--keep-days`, `--recipients`, `--identity`, `--all` | nur `backup`, siehe [Backup](#backup); `--out-dir` und `--recipients` auch bei `update` für das Vorher-Backup, `--all` auch bei `compose refresh`. |
| `--rollback` | nur `update`: ein abgebrochenes Update zurücknehmen, siehe [Update](#update), oder ein gelungenes innerhalb von 7 Tagen, siehe [Rückbau](#rückbau). |
| `--socket` | nur `serve`: absoluter Pfad des Unix-Sockets, höchstens 103 Byte. |
| `--socket-group` | nur `serve`: Gruppe des Sockets, in der Regel die Gruppe, unter der `vos-core` läuft; Name oder numerische Gruppen-ID. |
| `--catalog` | `serve`, `install --catalog-id` und `update`: Ordner des [Katalogs](supervisor-schnittstelle.md#katalog), Standard `/usr/share/vereinos/catalog`; in der Entwicklung `--catalog modules` (dort gibt es keine `image.json`, also nur mit `--no-pull` und lokal gebauten Images). |
| `--signers <datei>` | `serve`, `install --catalog-id`, `update` und `catalog`: Vertrauensanker des [signierten Katalogs](supervisor-schnittstelle.md#signierter-katalog), Standard `/usr/share/vereinos/allowed_signers` aus dem Paket; für Tests und Entwicklung. |
| `--publisher-signers <datei>` | `serve`, `install --catalog-id`, `update` und `catalog`: Vertrauensanker der [Kataloge Dritter](supervisor-schnittstelle.md#kataloge-dritter), Standard `/etc/vereinos/allowed_signers`; für Tests und Entwicklung. Der Auftrag `transport` nutzt den von `serve`. |
| `--allow-unverified-peer` | nur `serve` und nur außerhalb von Linux: nimmt Aufträge an, obwohl das System den verbundenen Prozess nicht nennt (siehe [Wer den Socket nutzen darf](supervisor-schnittstelle.md#wer-den-socket-nutzen-darf)). **Nur für die Entwicklung**, mit Warnung; unter Linux Exit-Code 2. |
| `--ingress-dir` | nur `install` und `remove`: Ordner der Relay-Sockets (`<ingress_dir>`, siehe [Relay](#relay)), Standard `/run/vereinos-supervisor/ingress`. Sein Elternordner muss existieren. Bei `serve` liegt er immer neben dem Socket. |
| `--dev-relay-ports <basis>` | nur `serve`, nur mit `--allow-rootful`, **nur für die Entwicklung** mit Docker Desktop: Die Relays sprechen TCP statt Unix-Sockets; der Kern vergibt je Modul `<basis>+2k` (`k` < 100). `<basis>` von 1024 bis 65336, sonst Exit-Code 2. Siehe [Relay über TCP](#module-mit-oberfläche-relay-über-tcp). |
| `--dev-relay-port <port>` | nur `install`, nur mit `--allow-rootful`, nur für die Entwicklung: dasselbe für ein Modul mit `ingress` auf der Kommandozeile, Port 1024 bis 65534. Bei einem Modul ohne `ingress` Exit-Code 2. |
| `--relay-binary <datei>` | nur `install` und `serve`, nur mit `--allow-rootful`, nur für die Entwicklung: Das Relay-Image kommt aus dieser statischen Linux-Datei statt aus dem eigenen Programm (unter Windows ist `vos-supervisor.exe` kein Linux-Programm). Geprüft wie das eigene Programm (ELF ohne `PT_INTERP`), sofort beim Start; sonst Exit-Code 2 mit dem Hinweis `GOOS=linux CGO_ENABLED=0 go build`. |
| `--dir` | Zustandsordner, sonst `VOS_SUPERVISOR_DIR`, sonst `/var/lib/vereinos-supervisor`. |

`install` geht so vor:

1. Manifest prüfen. Bei `database: "postgres"` muss die Modul-ID einen brauchbaren Namen für Rolle und Datenbank ergeben (siehe unten) und darf nicht `db` sein (so heißt schon der Datenbankdienst), sonst Exit-Code 2. `image` muss ein Repository-Name nach der Docker-Grammatik sein (z. B. `ghcr.io/vereinos/vereinos-imkerei`, klein geschrieben, ohne Tag und Digest; der Tag ist immer die `version`). Das prüft schon `vos module validate`. Der Supervisor übergibt den Namen außerdem hinter `--` an `docker pull` und `docker image inspect`. Hat das Modul eine Oberfläche (`ingress`), muss das eigene Programm statisch gebunden sein (ELF ohne `PT_INTERP`), denn es läuft auch als [Relay](#relay); sonst Exit-Code 2 mit dem Hinweis `CGO_ENABLED=0`.
2. Zustandsordner prüfen (siehe unten, bei `postgres` und mit Anmeldung auch `secrets/` und `secrets/<id>`) und Sperrdatei `<dir>/lock` anlegen. Bei `ingress` `<ingress_dir>` und `<ingress_dir>/<id>` anlegen bzw. prüfen (siehe [Relay](#relay)); mit `--dev-relay-port` nicht, das Relay über TCP braucht keinen Ordner.
3. Ist das Modul schon installiert, muss die Version gleich sein; dann wird es einfach erneut gestartet. Eine andere Version wäre ein Update, das `install` nicht macht: Abbruch mit Exit-Code 2 (`update_not_supported`) und dem Hinweis auf `vos-supervisor update <id>`. Steht ein Update noch aus (`modules/<id>/update.json`), Exit-Code 2 mit dem Hinweis auf `update <id> --rollback` bzw. bei „Restore ausstehend“ auf den Restore-Befehl. Ist es nicht installiert, hat aber ein früheres `remove` ohne `--purge` seine Daten behalten, muss der Herausgeber in `secrets/<id>/publisher` dem der Installation entsprechen (ohne `--publisher`: `vereinos`); sonst Exit-Code 2 mit dem Hinweis auf `remove <id> --purge`. Behaltene Daten ohne Markierung (vor 20b-iii-a) zählen als `vereinos` (siehe [Kataloge Dritter](supervisor-schnittstelle.md#kataloge-dritter)).
4. `docker info`: Der Daemon muss rootless laufen, sonst Abbruch (außer mit `--allow-rootful`). Fehlt `docker` oder antwortet der Daemon nicht, endet `install` mit Exit-Code 1 und dem Hinweis, Docker und `DOCKER_HOST` zu prüfen.
5. `docker pull <image>:<version>` (außer mit `--no-pull`), dann `docker image inspect`: Der Repo-Digest legt das Image fest. Hat das Image keinen Repo-Digest (nur lokal gebaut), gilt die Image-ID. Mit `--digest` muss er übereinstimmen, sonst Exit-Code 2 (`digest_mismatch`). Ein Modul aus dem Katalog (`--catalog-id`, Auftrag von `serve`) mit `image.json` wird nie über den Tag gezogen, sondern als `docker pull <image>@<digest>`; danach muss `docker image inspect` genau diesen Repo-Digest nennen, sonst `digest_mismatch`, und Compose startet nicht. Ohne `image.json` endet ein Katalog-Install mit `not_pinned` (Exit-Code 2), außer mit `--no-pull`. Bei einer erneuten Installation muss der Digest dem gespeicherten entsprechen: Ein verschobener Tag gilt als Update und wird abgelehnt. Gespeichert wird der Digest aus `RepoDigests`, bei einem Multi-Arch-Image also der Digest der Sammelliste (Index), wie er in `packaging/module-images.json` steht, nicht der Digest des Plattform-Manifests; nur so erkennt der Kern ein Modul des Projekts wieder, das vor der Speicherung der [Herkunft](#herkunft) installiert wurde ([Fähigkeiten, Übernahme](modul-faehigkeiten.md#übernahme)). Meldet Docker nur einen anderen Digest, bricht ein Katalog-Install mit `digest_mismatch` ab, statt ihn zu speichern (Test `TestInstallStoresIndexDigest`, amd64 und arm64).
6. Netze und Volumes prüfen, die `compose.json` nennt (siehe [Namen](#namen), über TCP auch `vos-relay-<id>`): Gibt es eines davon schon, muss es das Label `com.docker.compose.project=vos-<id>` tragen, also von Compose für genau dieses Modul angelegt sein. Sonst endet `install` mit Exit-Code 2, ohne etwas zu schreiben oder zu starten, und nennt das Objekt. Compose selbst würde ein fremdes Netz nur mit einer Warnung übernehmen.
7. Nur bei `postgres`: das gepinnte PostgreSQL-Image per Digest ziehen (mit `--no-pull` muss es lokal vorhanden sein), die Zugangsdaten beim ersten Mal erzeugen und das Init-Skript schreiben (siehe [PostgreSQL je Modul](#postgresql-je-modul)).
8. Nur bei `ingress`: das Relay-Image `vos-relay:<12 Hex-Zeichen des SHA-256>` aus dem eigenen Programm importieren, falls es fehlt (siehe [Relay](#relay)). Kommt der Auftrag mit Anmeldung vom Kern, das Client-Secret nach `secrets/<id>/oidc_client_secret` schreiben (`0644` im `0700`-Ordner wie `db_password`); ohne Anmeldung (Kommandozeile) ein altes Secret löschen.
   Bei `"data_key": true` schreibt `install` schon vor dem ersten Docker-Aufruf den Datenschlüssel aus dem Auftrag nach `secrets/<id>/data_key` (32 Byte, `0644` im `0700`-Ordner) und legt ein leeres `secrets/<id>/restored_at` an, falls es fehlt (siehe [Datenschlüssel](../sdk/datenschluessel.md)). Liegt dort schon ein anderer Schlüssel, endet der Auftrag mit `data_key_changed`, und nichts wird geändert; derselbe Schlüssel wird nicht neu geschrieben. Ohne Schlüssel (Kommandozeile) bricht `install` mit Exit-Code 2 und dem Hinweis auf die Installation über den Kern ab.
9. `compose.json` schreiben und `docker compose -p vos-<id> -f <dir>/modules/<id>/compose.json up -d --no-build` ausführen.
10. Höchstens 30 Sekunden warten, bis der Container läuft (bei `postgres` auch der Container `db`, und zwar `healthy`, bei `ingress` auch `vos_relay`). Sonst endet `install` mit Exit-Code 1 und nennt den Befehl `docker compose … logs`. Die Logs des Moduls gibt der Supervisor selbst nicht aus.
11. `state.json` schreiben, `secrets/<id>/publisher` löschen (ab jetzt bindet `state.json`) und auf stdout `Module <id> <version> is running.` ausgeben. Hat das Modul eine Oberfläche und kam die Anmeldung nicht vom Kern (Kommandozeile), folgt der Hinweis auf `vos-core oidc-client set --manifest … --redirect-uri /callback` und `vos-core ingress set <id> --upstream unix:<ingress_dir>/<id>/http.sock` (über TCP `--upstream http://127.0.0.1:<port>`) (siehe [Anmeldung für Module](module-anmeldung.md)). Über die Oberfläche richtet der Kern beides selbst ein (siehe [Verwaltung im Kern](supervisor-schnittstelle.md#verwaltung-im-kern)).

`list` zeigt je installiertem Modul ID, Version, Image-Digest und den Containerzustand aus `docker compose ps` (`running`, `exited`, `restarting`, …; `not created`, wenn es keinen Container gibt; `unknown` mit Exit-Code 1, wenn Docker nicht antwortet). Bei einem Modul mit `postgres` steht dort der Zustand des Moduls; läuft `db` nicht, folgt `(db: <zustand>)`, etwa `running (db: exited)`, läuft es, ist aber (noch) nicht `healthy`, auch das, etwa `running (db: running, starting)`.

### Anhalten und wieder starten

`stop <id>` führt `docker compose -p vos-<id> -f <dir>/modules/<id>/compose.json stop` aus und gibt `Module <id> is stopped.` aus. Container, Netz, Volume und Zustand bleiben; `list` zeigt `exited`. Wegen `restart: unless-stopped` bleibt das Modul auch nach einem Neustart des Docker-Daemons aus. Eine liegengebliebene Markierung `backup-tmp/stopped-<id>` eines hart abgebrochenen Backups löscht `stop`, damit kein späterer Lauf das Modul wieder startet.

`start <id>` legt bei einem Modul mit Relay erst dessen Socket-Ordner wieder an (siehe [Relay](#relay)) und startet es dann mit der gespeicherten `compose.json` wieder (`up -d --no-build`), wartet wie `install` höchstens 30 Sekunden, bis der Container läuft, und gibt `Module <id> <version> is running.` aus. Weil `start` nur die schon gehärtete `compose.json` nutzt und kein neues Image zieht, prüfen `stop` und `start` nicht auf rootless Docker.

Bei einem Modul mit `postgres` gelten `stop` und `start` für beide Dienste, Modul und `db`; `start` wartet auch, bis `db` `healthy` ist (Compose startet das Modul ohnehin erst danach).

Beide brauchen ein installiertes Modul (`state.json`), sonst Exit-Code 2 „module <id> is not installed (installed modules: vos-supervisor list)“. Solange ein Update aussteht (`modules/<id>/update.json`), lehnt `start` mit Exit-Code 2 ab und nennt `vos-supervisor update <id> --rollback` bzw. bei „Restore ausstehend“ den Restore-Befehl (siehe [Update](#update)).

### Update

`update <id>` bringt ein installiertes Modul auf die Version, die der [Katalog](supervisor-schnittstelle.md#katalog) mitbringt. Vorbild ist `app upgrade` von YunoHost: erst ein Backup, dann die neue Version, bei einem Fehler automatisch zurück auf den Stand davor. Das verschlüsselte Backup spielt der Supervisor aber nie selbst ein, denn die Identität liegt nie auf dem Server. Für den Rückweg legt er deshalb zusätzlich einen lokalen **Schnappschuss** der Daten an (siehe unten).

1. Sperrdatei nehmen. Das Modul muss installiert sein und im Katalog stehen, sonst Exit-Code 2. Ohne `image.json` im Katalog endet `update` mit `not_pinned` (Exit-Code 2), außer mit `--no-pull` (Entwicklung).
2. Versionen numerisch vergleichen (`YYYY.M.N`). Eine ältere Version: Exit-Code 2.
3. Das neue Manifest mit der gespeicherten `module.json` vergleichen, auch bei gleicher Version. Eine andere `database` oder eine Oberfläche (`ingress`), die hinzukommt oder wegfällt, kann kein Update ändern: Exit-Code 2 bzw. Code `update_unsupported`, auch mit Zustimmung. Andere `permissions` (Reihenfolge egal), `ingress` (Port, Pfad), `egress`, `browser_origins` (Reihenfolge egal), `provides` oder `image` brauchen die Zustimmung der Administration; die gibt nur der Kern über den Socket mit (siehe [Update mit Zustimmung](supervisor-schnittstelle.md#update-mit-zustimmung)). Auf der Kommandozeile darf das Manifest deshalb nur `name` und `resources` ändern, sonst Exit-Code 2 mit „needs the consent of the administration, which only the core asks for“; die installierte Version bleibt, wie sie ist. Vorher noch: Bietet der Katalog die installierte Version mit einer anderen `module.json` an (andere Bytes), endet `update` mit Exit-Code 2 bzw. Code `not_newer`, denn ein Update braucht eine neue Version. Danach: gleiche Version und gleicher Digest: `Module <id> <version> is up to date.`, Exit-Code 0. Gleiche Version mit anderem Digest: Exit-Code 2.
4. Bei `postgres` und `sqlite` die Empfängerdatei lesen (`--recipients`, Standard `/etc/vereinos/backup-recipients.txt`) und den Zielordner prüfen (`--out-dir`, sonst `VOS_BACKUP_DIR`, sonst `/var/backups/vereinos/modules`); fehlt die Datei, Exit-Code 2 mit dem Hinweis auf `vos-core backup keygen`. Ein Update ohne Backup gibt es nicht. Bis hierher hat `update` weder Docker gefragt noch etwas geändert.
5. `docker info` muss rootless melden (sonst Exit-Code 2, außer mit `--allow-rootful`). Dann `docker pull <image>@<digest>` und der Digest-Vergleich wie bei `install` (`digest_mismatch`), bevor das Modul angefasst wird.
6. **Vorher-Backup** wie `backup create`, aber ohne Rotation: bei `postgres` `pg_dump` im laufenden `db`, bei `sqlite` das Datenvolume. Die Datei liegt im normalen Zielordner und läuft dort mit der nächtlichen Rotation aus (14 Tage, die 3 neuesten bleiben). Ausgabe `Backup before the update: <datei>`. Module ohne Datenbank brauchen weder Backup noch Schnappschuss. Vorher räumt `update` einen verwaisten Schnappschuss des Moduls auf (siehe unten) und beendet den [Rückbau](#rückbau) des vorigen Updates: Schnappschuss und `rollback.json` gehen, `previous/` wird in Schritt 8 überschrieben. Scheitert das Löschen von `rollback.json`, ist nichts geändert (Exit-Code 1).
7. **Schnappschuss:** Bei `sqlite` behält der Supervisor die gefilterte Klartext-Kopie aus dem Backup (`backup-tmp/volume-*`, ein zweites `docker cp` gibt es nicht) und verschiebt sie per `rename` nach `modules/<id>/snapshot/volume.tar` (Ordner `0700`, Datei `0600`, selbes Dateisystem); ihre SHA-256 kommt in die Markierung. Das Modul bleibt seit dem Backup aus, damit danach nichts mehr verloren geht. Bei `postgres` hält er nur den Dienst `<id>` an (`db` läuft weiter), mit derselben Markierung `backup-tmp/stopped-<id>` wie beim Backup, beendet die Sitzungen auf `<name>` (`pg_terminate_backend`) und führt `DROP DATABASE IF EXISTS "<name>_preupdate"`, `CREATE DATABASE "<name>_preupdate" TEMPLATE "<name>" OWNER "postgres"` und `REVOKE CONNECT ON DATABASE "<name>_preupdate" FROM PUBLIC` aus. Die Objekte darin gehören weiter der Rolle des Moduls, die Datenbank selbst nicht: So kann sich die neue Version weder mit dem Schnappschuss verbinden noch ihn umbenennen oder löschen. Wäre `<name>_preupdate` oder `<name>_failed` länger als 63 Byte (die Grenze von PostgreSQL), endet `update` schon vor Docker mit Exit-Code 2; mit den Namen aus `dbName` (höchstens 32 Zeichen) kommt das nicht vor. **Scheitern Backup oder Schnappschuss** (kein Platz, `CREATE DATABASE` scheitert, …), ist nichts geändert: Eine Teilkopie wird gelöscht, das angehaltene Modul läuft in der alten Version wieder, Ausgabe „the backup/snapshot before the update failed; nothing was changed“, Exit-Code 1.
8. `module.json`, `compose.json` und `state.json` der alten Version nach `modules/<id>/previous/` (`0700`) kopieren, dann die Markierung `modules/<id>/update.json` (`0600`) schreiben: alte und neue Version, beide Digests, Art der Datenbank, Backup-Datei, Art des Schnappschusses (`snapshot`: `volume`, `database` oder leer) und bei `volume` seine Prüfsumme (`snapshot_sha256`); keine Daten des Moduls und keine Geheimnisse (die bleiben in `secrets/<id>` und werden nicht kopiert). Ab hier steht die Markierung für das angehaltene Modul, `stopped-<id>` geht weg.
9. Neue `module.json` und `compose.json` schreiben. Die `compose.json` erzeugt der Supervisor wie `install` neu, also mit der aktuellen [Härtung](#härtung), dem neuen Image (`<image>@<digest>`), den Grenzen aus `resources`, der neuen Version, `internal` des Netzes `vos-mod-<id>` nach `egress` und dem Ziel des Relays (`--to <id>:<ingress.port>`). Was nicht aus dem Manifest kommt, liest er aus der alten `compose.json`: die Dateien der Datenbank (Passwörter, Init-Skript), das Relay (Image, Socket-Ordner bzw. Port über TCP) und die Anmeldung (Secret-Datei, URLs, Revision). Das Image von `db` bleibt das alte, ein Update wechselt PostgreSQL nie. Lässt sich das aus der alten Datei nicht lesen, leitet der Supervisor die neue wie früher aus der alten ab (nur Image, Grenzen, Version, `internal` und Ziel des Relays neu, alles andere, auch die Härtung, wie es war), schreibt eine Warnung ins Log (Code `hardening_not_refreshed`) und eine Zeile in die Ausgabe; das Update läuft trotzdem weiter. Ein Rückweg (Schritt 11) stellt mit der alten `compose.json` auch Netz und Relay wieder her. Ändert sich `internal` des Netzes, nimmt `update` das Modul vorher mit `compose down` (alte `compose.json`, Volumes bleiben) herunter, damit Compose das Netz sicher neu anlegt; ältere Compose-Versionen behalten ein vorhandenes Netz sonst mit der alten Einstellung, und ein Modul ohne `egress` käme weiter ins Internet. Scheitert `compose down`, ist nichts geschrieben, und der Rückweg startet die alte Version. Dann `compose up -d --no-build` und warten wie bei `install` (30 Sekunden, `db` `healthy`, Relay). Danach muss der Container weitere 10 Sekunden laufen, ohne `restarting` zu sein und ohne dass sein `RestartCount` steigt.
10. **Erfolg:** `state.json` neu schreiben (`installed_at` bleibt, dazu `updated_at` und die [Herkunft](#herkunft) der neuen Version), dann `modules/<id>/rollback.json` (`0600`) schreiben und erst danach die Markierung löschen. Schnappschuss und `previous/` bleiben für den [Rückbau](#rückbau) 7 Tage stehen. Lässt sich `rollback.json` nicht schreiben, löscht `update` den Schnappschuss wie früher sofort (Warnung im Log), und es gibt keinen Rückbau. Ausgabe `Module <id> updated from <alt> to <neu>.` und `Until <ende>, vos-supervisor update <id> --rollback --yes takes it back to <alt>.`; das Log nennt das Ende als `rollback_until`.
11. **Fehler** in Schritt 9, auch nach SIGTERM: `compose stop`, die Dateien aus `previous/` zurückschreiben, dann immer `compose down` mit der alten `compose.json` (Volumes bleiben). So legt Compose das Netz auch dann neu an, wenn ein erster Rückweg an `compose down` scheiterte und `update --rollback` die Dateien schon zurückgeschrieben vorfindet. Ohne Datenbank startet die alte Version wieder (ihr Image ist per Digest noch lokal vorhanden), die Markierung wird gelöscht: `Module <id> rolled back to <alt>; it is running.`, Exit-Code 1. **Mit Datenbank** holt der Supervisor die Daten aus dem Schnappschuss zurück (**Rückweg mit Daten**):
    - `sqlite`: die SHA-256 von `snapshot/volume.tar` mit der Markierung vergleichen, dann wie beim Restore das Volume `vos-mod-<id>-data` entfernen, mit `compose up --no-start --no-build` neu anlegen und die Datei durch denselben Filter wie ein Backup mit `docker cp` hineinschreiben (außerhalb von `/data` landet nichts).
    - `postgres`: `db` starten und warten, bis es `healthy` ist, dann `<name>` in `<name>_failed` und `<name>_preupdate` in `<name>` umbenennen und `<name>` wieder der Rolle des Moduls geben (`ALTER DATABASE "<name>" OWNER TO "<name>"`). Vor jedem Schritt sieht der Supervisor nach, welche dieser Datenbanken es schon gibt, so kommt `update <id> --rollback` nach einem Abbruch an jeder Stelle weiter.

    Danach startet die alte Version wie bei `start`, die Markierung wird gelöscht und dann der Schnappschuss (die Datei bzw. `<name>_failed`; in dieser Reihenfolge findet ein abgebrochener Lauf entweder noch die Markierung mit dem Schnappschuss oder nur einen verwaisten Schnappschuss). Ausgabe `Module <id> rolled back to <alt> with its data from before the update; it is running. The changes made by version <neu> are lost.` und `Everything changed or deleted in the module after <beginn> is missing. Delete again what was deleted since then (docs/backup.md).`, Exit-Code 1; dieselbe Aufforderung steht als Warnung mit Modul-ID und Beginn im Log. Alles, was die neue Version geschrieben hat, ist damit weg, und was sie gelöscht hat, ist wieder da. Das betrifft auch Löschersuchen des Kerns: Die neue Version läuft ab `compose up` bis zur Entscheidung, und nach einem harten Abbruch des Updates weiter (`restart: unless-stopped`, auch nach einem Neustart), bis `update <id> --rollback` läuft. Die Administration führt die Löschungen seit `<beginn>` erneut aus, wie nach einem Restore. Startet die alte Version nicht, bleibt die Markierung, und ein weiteres `--rollback` versucht es erneut.

    **Vorübergehender Fehler:** Scheitert das Zurückholen, ohne dass der Schnappschuss fehlt oder beschädigt ist (`db` wird nicht rechtzeitig `healthy`, `docker cp` oder eine Umbenennung scheitert), bleiben Schnappschuss und Markierung ohne `phase` stehen, das Modul bleibt aus. Die Meldung nennt den Grund und „the snapshot stays and the module stays stopped; run vos-supervisor update <id> --rollback again“, bei `sqlite` zusätzlich „if it keeps failing: vos-supervisor update <id> --rollback --abandon-snapshot --yes (needs the backup identity)“, Exit-Code 1. Ein weiteres `--rollback` setzt dort fort, wo der Lauf stand; die Identität braucht es dafür nicht.

    **Ausweg bei dauerhaftem Fehler (`sqlite`):** Scheitert das Zurückholen immer wieder, gibt `update <id> --rollback --abandon-snapshot --yes` den Schnappschuss auf. Der Lauf geht wie `--rollback` vor (Stopp, `previous/`, `compose down`), versucht den Schnappschuss aber nicht und folgt dem **Rückfall** (unten): Er löscht den Schnappschuss nach bestem Bemühen, setzt `restore_pending`, nennt Backup und Restore-Befehl und endet mit Exit-Code 0; das Log bekommt eine Warnung mit Modul-ID und `snapshot=abandoned`. Danach braucht das Modul das verschlüsselte Backup von vor dem Update und damit die Backup-Identität; das Backup selbst bleibt unberührt. Die Klartext-Kopie verschwindet so früher, als sie es sonst täte. Ohne `--yes` endet der Befehl mit Exit-Code 2 und beschreibt die Wirkung, ohne `--rollback` ebenso. Exit-Code 2 ohne Änderung gibt es auch ohne Markierung, ohne Schnappschuss in der Markierung, bei `restore_pending` und bei `postgres` („fix the database first; backup restore needs it too“): Dort ist der Schnappschuss eine Datenbank neben der des Moduls, und was ihn nicht zurückkommen lässt, hielte auch den Restore auf. Über den Socket gibt es den Schalter nicht.

    **Rückfall:** Fehlt der Schnappschuss oder ist er beschädigt (Prüfsumme, keine Prüfsumme in der Markierung, keine reguläre Datei, unpassende Art), und ebenso bei einer Markierung eines älteren Supervisors ohne Feld `snapshot`, gilt der Weg ohne Schnappschuss: Das Modul bleibt aus, weil die neue Version die Daten schon migriert haben kann (bei `postgres` startet nur `db`, damit das Einspielen geht). Die Ausgabe nennt den Grund („the snapshot of its data from before the update could not be restored (…)“), der Schnappschuss wird gelöscht (bei `postgres` nur, solange `<name>` existiert; fehlt `<name>` nach einer abgebrochenen Umbenennung, wird `<name>_failed` erst wieder zu `<name>`). Die Markierung bleibt mit `"phase": "restore_pending"` stehen (**Restore ausstehend**, siehe unten). Die Ausgabe nennt die Backup-Datei und den Befehl, Exit-Code 1:

```sh
vos-supervisor backup restore <datei> --identity - --yes   # Identität auf stdin einfügen; startet das Modul wieder
```

**Restore ausstehend:** Solange `update.json` mit `restore_pending` besteht, lehnen `start`, `install`, `update` und `backup create` mit Exit-Code 2 ab und nennen den Restore-Befehl mit dem Backup von vor dem Update; `list` zeigt `restore pending`, und `serve` startet das Modul nicht. So startet die alte Version nicht auf womöglich migrierten Daten, und kein späteres Backup mit migrierten Daten wird mit dem echten Vorher-Backup verwechselt. `backup restore` nimmt dann nur das Backup aus `update.json` (dieselbe Datei) oder eines, das vor dem Beginn des Updates entstand; ein jüngeres lehnt es mit Exit-Code 2 ab und nennt das richtige. Erst ein erfolgreicher Restore löscht die Markierung; danach läuft das Modul wieder. Scheitert der Restore (beschädigtes Backup, Fehler in `pg_restore`, voller Speicher, …), bleibt das Modul aus, auch wenn es sonst wieder gestartet würde: Die Datenbank bzw. das Datenvolume hat dann noch den Stand der neuen Version. Bei `postgres` läuft nur `db` weiter, die halb eingespielte Datenbank `<name>_restore` wird gelöscht. Die Meldung nennt den Restore-Befehl erneut, die Markierung bleibt. Ein erneutes `update <id> --rollback` startet bei `postgres` `db` noch einmal und wiederholt den Hinweis (Exit-Code 0). Ist das Backup verloren, bleibt nur `remove <id>` (die Daten bleiben, die Markierung geht) und eine bewusste Neuinstallation, die dann mit den Daten so weiterarbeitet, wie die neue Version sie hinterlassen hat.

Wird `update` hart abgebrochen (SIGKILL, Stromausfall), bleibt `update.json` ohne `phase` stehen. Solange sie besteht, lehnen `start`, `install`, `update`, `backup create` und `backup restore` mit Exit-Code 2 ab und nennen `vos-supervisor update <id> --rollback`; `list` zeigt `updating`, und `serve` startet das Modul nicht. `update <id> --rollback` macht dann Schritt 11 (Exit-Code 0, wenn der Rückweg gelang, auch mit Daten aus dem Schnappschuss; ohne Schnappschuss folgt „Restore ausstehend“). Schlägt schon `compose stop` fehl, bleibt alles, wie es ist, und ein zweites `--rollback` setzt fort. Bricht `update` zwischen Schnappschuss und Markierung ab, ist nichts geändert: Das Modul steht mit der Markierung `stopped-<id>`, `serve` beim Start oder der nächste Backup-Lauf startet es wieder, und der Schnappschuss ist verwaist.

**Schnappschuss und Aufräumen:** Der Schnappschuss ist eine vollständige Klartext-Kopie der Moduldaten und liegt auf demselben Datenträger und hinter derselben Vertrauensgrenze wie die Live-Daten: `modules/<id>/snapshot/` gehört `vereinos-supervisor` (`0700`/`0600`), `<name>_preupdate` liegt im Volume des Moduls, gehört `postgres`, und `CONNECT` ist für `PUBLIC` widerrufen, die Rolle des Moduls kommt also nicht heran. Er wird nie ins Backup-Ziel kopiert, nie über den Socket ausgeliefert und nie exportiert; der Supervisor liest keine Inhalte, er kopiert Dateien und führt `CREATE`, `ALTER … RENAME`, `ALTER … OWNER` und `DROP` auf Datenbankebene aus. Gelöscht wird er sofort nach dem Rückweg; nach einem gelungenen Update bleibt er mit `rollback.json` für den [Rückbau](#rückbau) bis zu 7 Tage stehen. Ein **verwaister Schnappschuss** (ohne `update.json` und ohne gültiges `rollback.json`, also auch einer, dessen Rückbau abgelaufen ist) verschwindet mit seinem `rollback.json` beim Start von `serve` (`sqlite`), zu Beginn des nächsten `update`, bei `backup create` (auch `--all`, also spätestens beim nächsten nächtlichen Lauf) und bei `remove`; bei `postgres` nur, wenn `db` läuft (er löscht `<name>_preupdate` und `<name>_failed`, solange `<name>` existiert). `remove` löscht auch einen Rückbau, der noch nicht abgelaufen ist; `remove` und `remove --purge` löschen `snapshot/` mit dem Modulordner. Ein unterbrochenes Update hält den Schnappschuss, bis `update --rollback` läuft. Für die Dauer des Updates und des Rückbaus braucht es doppelten Speicher; ist kein Platz, scheitert das Update, ohne etwas zu ändern. Das Verarbeitungsverzeichnis steht in [Backups](datenschutz/backup.md).

Ins Log kommen nur Modul-ID, Versionen, Digests, Art und Größe des Schnappschusses, Dauer und Fehlerart, keine Ausgabe von `pg_dump` oder `docker cp` und keine Namen aus dem Volume. Ein `update` auf der Kommandozeile steht nicht im Prüfprotokoll des Kerns.

### Rückbau

Nach einem gelungenen Update hält der Supervisor den Weg zurück **7 Tage** offen: `previous/` mit den Dateien der alten Version, den Schnappschuss der Daten vom Beginn des Updates und `modules/<id>/rollback.json` (`0600`) mit alter und neuer Version, beiden Digests, Datenbank, Vorher-Backup, Art und Prüfsumme des Schnappschusses, Beginn (`started_at`) und Ende des Rückbaus (`expires_at`, Ende des Updates plus 7 Tage). Daten des Moduls stehen darin nicht.

`update <id> --rollback --yes` nimmt das Update in dieser Zeit zurück. Ohne `--yes` endet der Befehl mit Exit-Code 2 und sagt, was verloren geht: Die Daten gehen auf den Stand vom Beginn des Updates zurück, alles, was seitdem im Modul eingetragen oder geändert wurde, ist weg, und was darin gelöscht wurde, ist wieder da. Ein Rückbau gilt nur, solange `rollback.json` nicht abgelaufen ist, `state.json` die neue Version mit ihrem Digest nennt und `previous/state.json` die alte; sonst endet der Befehl mit Exit-Code 2 bzw. Code `no_rollback` („there is no update to roll back“), ohne etwas zu ändern. Der Lauf schreibt zuerst `update.json` aus `rollback.json`, löscht dann `rollback.json` und geht danach wie `update <id> --rollback` nach einem abgebrochenen Update vor (Schritt 11 unter [Update](#update), mit Rückweg mit Daten, Rückfall und „Restore ausstehend“). Bricht er hart ab, steht also ein abgebrochenes Update da, das ein weiteres `--rollback` beendet.

Den Rückbau beenden: das nächste `update` des Moduls (vor seinem Backup, siehe Schritt 6), `remove` (auch vor Ablauf) und nach Ablauf der Start von `serve`, `backup create` (auch `--all`, also spätestens der nächste nächtliche Lauf) und jedes `update` des Moduls, auch eines, das abgelehnt wird oder nichts Neues findet. Auch ein Update, das erst nach diesem Punkt scheitert (zum Beispiel am Vorher-Backup oder am Schnappschuss, Schritt 6), beendet den Rückbau, obwohl sich am Modul nichts geändert hat: Sein neuer Schnappschuss ersetzt den alten. Dabei gehen Schnappschuss und `rollback.json`; bei `postgres` nur, solange `db` läuft, sonst bleiben beide bis zum nächsten Versuch. `previous/` bleibt wie bisher bis zum nächsten Update.

Über den Socket ist der Rückbau der Auftrag `rollback` (siehe [Rückbau über den Socket](supervisor-schnittstelle.md#rückbau)); `GET /v1/modules` meldet ihn im Feld `rollback`. In der Oberfläche steht er auf der Seite des Moduls unter „Vorige Version“. Nach einem Rückbau mit Daten aus der Oberfläche führt der Kern die Löschungen von Mitgliedern und Konten seit dem Beginn des Updates für dieses Modul selbst erneut aus (siehe [Backup](backup.md)); nach einem Rückbau auf der Kommandozeile tut der Kern das **nicht**: Mitglieder und Konten, die seit dem Beginn des Updates gelöscht wurden, sind im Modul wieder da, bis die Administration die Löschungen wie nach einem Restore erneut ausführt. Die Warnung von `update <id> --rollback` ohne `--yes` sagt das, die Zeiten darin stehen in der Ortszeit des Servers.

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
6. Immer, auch ohne `--purge`: `<ingress_dir>/<id>/` mit dem Socket des Relays, `secrets/<id>/oidc_client_secret` und `secrets/<id>/data_key` löschen (ist `secrets/<id>` danach leer, auch den Ordner). Das sind keine Daten des Moduls; der Datenschlüssel ist aus `core.key` abgeleitet und bei der nächsten Installation derselbe. `secrets/<id>/restored_at` bleibt bei den behaltenen Daten.
   Ohne `--purge` schreibt `remove` vor dem Löschen von `state.json` den Herausgeber des Moduls nach `secrets/<id>/publisher` (`0600`, auch `vereinos`). So bleiben die behaltenen Daten an ihn gebunden: Ein anderer Herausgeber (auch `--manifest`) kann sie bei einer späteren Installation nicht übernehmen.
7. Nur mit `--purge`: die Daten löschen, Schritt für Schritt je Datenart, in dieser Reihenfolge: `docker volume rm -- vos-mod-<id>-data`, `docker volume rm -- vos-db-<id>` (damit sind Datenbank und Rolle weg), zuletzt `<dir>/secrets/<id>/` mit beiden Passwortdateien, der Datei `publisher` und `restored_at`. Jeder Schritt gilt als erledigt, wenn es die Daten schon nicht mehr gibt. Schlägt einer fehl, bleiben die späteren Schritte und der Zustand erhalten; so gibt es nie eine Datenbank ohne ihre Zugangsdaten.
8. Erst danach die Zustandsdateien löschen: `state.json` zuerst, dann `compose.json`, `module.json`, `initdb.sql` und liegengebliebene temporäre Dateien (`.state.json.*` usw.), zuletzt den leeren Ordner. Andere Dateien löscht der Supervisor nicht: Liegen fremde Dateien im Ordner, bleibt er stehen, und `remove` endet mit Exit-Code 1 und nennt den Pfad.
9. Ausgabe auf stdout: `Module <id> removed; its data was kept (volume vos-mod-<id>-data). Delete it with: vos-supervisor remove <id> --purge`, bei `postgres` (es gibt Zugangsdaten in `secrets/<id>`) `Module <id> removed; its database was kept (volume vos-db-<id>, credentials in <dir>/secrets/<id>). Delete them with: vos-supervisor remove <id> --purge`, bzw. mit `--purge` `Module <id> and its data removed.` Danach folgt, nur beim Befehl `remove` und dort auf stdout und als slog-Zeile, der Hinweis `If the module was registered for sign-in, also remove its client in the core: vos-core oidc-client remove <id>`: War das Modul auf der Kommandozeile zur Anmeldung registriert, muss der Admin den Client im Kern selbst entfernen; der Supervisor fasst den Kern nicht an. Ein Auftrag aus der Oberfläche erledigt das im Kern (siehe [Verwaltung im Kern](supervisor-schnittstelle.md#verwaltung-im-kern)), deshalb fehlt der Hinweis im Log von `serve`.

**Teilzustand:** `remove` braucht kein `state.json`. Ist es aber vorhanden und unlesbar, bricht `remove` ohne `--purge` ab, bevor `modules/<id>` gelöscht wird (die Container sind dann schon gestoppt), damit die behaltenen Daten nicht ohne Herausgeber-Markierung zurückbleiben; `remove <id> --purge` räumt in diesem Fall auf. Es räumt auch die Reste einer fehlgeschlagenen ersten Installation auf (nur `compose.json` und `module.json`, ein leerer Ordner, ein Ordner ohne `compose.json`). Antwortet Docker nicht oder schlägt `down` oder `volume rm` fehl, endet `remove` mit Exit-Code 1, und der Zustand bleibt unverändert: Ein erneutes `remove` setzt fort; die Fehlermeldung sagt das und nennt den Befehl (`run vos-supervisor remove <id> [--purge] again to continue`). `remove <id> --purge` auf ein schon entferntes Modul (Ordner weg, Volume noch da) löscht das Volume.

Ins Log schreibt der Supervisor nur Modul-ID, Aktion und `purge=true/false`, keine Inhalte der Moduldaten. Ein `remove` auf der Kommandozeile steht nicht im Prüfprotokoll des Kerns; ein Auftrag aus der Oberfläche schon (siehe [Aufträge](supervisor-schnittstelle.md#aufträge-installieren-und-entfernen)).

Meldungen gehen über `log/slog` nach stderr, die Tabelle von `list` nach stdout. Die Texte sind englisch.

**Exit-Codes** wie beim Kern: `0` Erfolg, `1` Laufzeitfehler (Docker, Zeitüberschreitung, Dateien, Sperrdatei), `2` falscher Aufruf, ungültiges Manifest oder Konfiguration (rootful ohne `--allow-rootful`, abweichender Digest, fehlende `image.json`, ausstehendes Update, Update mit neuen Rechten oder auf eine ältere Version, Modul-ID ohne brauchbaren Datenbanknamen, Symlink oder fremde Rechte an `secrets/<id>`, Versionswechsel, ungültige Modul-ID, Modul nicht installiert, Sicherheitsabfrage nicht bestätigt, bei `backup` auch Empfängerdatei, Zielordner, Identität oder Version), `3` beschädigtes Backup.

## Docker-Zugriff

Der Supervisor ruft die Docker-CLI (`docker`, `docker compose`) ohne Shell mit fester Argumentliste auf, jeden Aufruf mit Zeitlimit (`pull` 10 Minuten, `compose up`, `stop` und `down` 2 Minuten, sonst 30 Sekunden). Die Umgebung wird durchgereicht; `DOCKER_HOST` wählt also den Daemon, etwa den rootless-Socket `unix:///run/user/<uid>/docker.sock`. Eine Go-Bibliothek für Docker nutzt er bewusst nicht: Das Docker-SDK zöge viele Module in die Lieferkette (CRA).

## Schnittstelle für den Kern

Wie der Kern den Supervisor über den Socket fragt und beauftragt (Backups lesen, Katalog, Aufträge, Verwaltung im Kern), steht in [Supervisor: Schnittstelle für den Kern](supervisor-schnittstelle.md).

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
| Netz | eigenes Netz `vos-mod-<id>`, `internal: true` bei `egress: false`. Bei `egress: true` darf das Modul ins Internet und ins eigene Netz des Servers; `install` warnt dann. Kein Netz zu anderen Modulen oder zum Kern; ein Modul mit `ingress` erreicht den Kern nur über sein Relay unter `http://core:8080` (siehe [Relay](#relay)). |
| `ports` | keine: Am Host wird nichts veröffentlicht. Die Oberfläche erreicht der Kern über das [Relay](#relay) und einen Unix-Socket (nur in der Entwicklung mit Docker Desktop veröffentlicht das Relay einen Port auf 127.0.0.1, das Modul nie). |
| Volume | nur bei `database: "sqlite"`: `vos-mod-<id>-data` unter `/data`. Das Image sollte `/data` mit Eigentümer `65532` anlegen, damit das Modul hineinschreiben kann. |
| `restart` | `unless-stopped` |
| Logging | `json-file`, `max-size: 10m`, `max-file: 3` |
| Labels | `org.vereinos.module=<id>`, `org.vereinos.version=<version>` |
| Umgebung | `VOS_MODULE_ID` und `VOS_MODULE_VERSION`, bei `postgres` zusätzlich `VOS_DB_*` (siehe unten), bei `ingress` `VOS_CORE_URL=http://core:8080`, mit Anmeldung `VOS_MODULE_URL`, `VOS_OIDC_*` (siehe [Relay](#relay)). Passwörter und Secrets stehen nie in der Umgebung. |

Module erhalten weder den Docker-Socket noch Ordner des Hosts; bei `postgres` die Datei `db_password`, mit Anmeldung `oidc_client_secret` und mit `"data_key": true` `data_key` und `restored_at`, alle read-only.

Die `compose.json` entsteht bei `install` und bei jedem `update` neu (siehe [Update](#update), Schritt 9). Eine geänderte Härtung in einer neuen Supervisor-Version gilt für ein installiertes Modul also ab seinem nächsten Update **oder** ab `compose refresh` (siehe [Härtung nachziehen](#härtung-nachziehen)); bis dahin läuft es mit den Einstellungen seiner letzten Installation, seines letzten Updates bzw. Refreshs.

## Relay

Ein Modul mit Oberfläche (`ingress`) lauscht in seinem eigenen Netz auf `ingress.port`; daran ändert sich nichts. Damit der Kern es erreicht, bekommt das Compose-Projekt einen zweiten Dienst **`vos_relay`**: Er lauscht auf `<ingress_dir>/<id>/http.sock` und reicht jede Verbindung an `<id>:<ingress.port>` weiter. Der Kern spricht den Socket als Upstream an (Vorbild: Ingress des Supervisors von Home Assistant, Socket-Aktivierung bei Podman rootless).

**Rückweg.** Dasselbe Relay führt umgekehrt vom Modul zum Kern: Es lauscht im Netz `vos-mod-<id>` unter dem Alias `core` auf TCP-Port 8080 und reicht jede Verbindung an `<ingress_dir>/<id>/core.sock` weiter. Diesen Socket legt der **Kern** an, je Modul einen; welcher Socket eine Anfrage bekommt, ist die Identität des Moduls (siehe [Ingress, „Rückweg“](ingress.md#rückweg)). Das Modul erreicht den Kern so unter `VOS_CORE_URL=http://core:8080`, auch mit `egress: false` (Vorbild: `http://supervisor/core/api` bei Home Assistant). Der Alias `core` kollidiert nie mit einem Modul, denn die ID `core` ist reserviert; Port 8080 ist unprivilegiert.

**Warum ein Socket und kein Port:** Docker veröffentlicht keine Ports von Containern, die nur in `internal`-Netzen hängen (moby#36174), und so sind Module mit `egress: false` angebunden. Ein Port auf 127.0.0.1 wäre außerdem für jeden lokalen Benutzer erreichbar, an der `/vos`-Sperre und der Header-Bereinigung des Ingress vorbei. Den Pfad des Sockets leitet der Kern ab, er wird nicht gemeldet.

**Ordner.** `<ingress_dir>` ist bei `serve` `dirname(--socket)/ingress`, im Paket also `/run/vereinos-supervisor/ingress`; das ist auch der Standard von `--ingress-dir`. Im Paket legt ihn tmpfiles mit `2750 vereinos-supervisor:vereinos` an (`packaging/tmpfiles.conf`, auch bei einem Update über `postinst`). Fehlt er, legt `install` ihn mit `0750` an (die Gruppe `vereinos` kommt beim Anlegen über das setgid-Bit des Elternordners; selbst setzt der Supervisor kein setgid-Bit, das verbietet `RestrictSUIDSGID=` der Unit). Den Modus ändert der Supervisor nur, wenn er nicht `0750` ist (etwa `0700` nach `Mkdir` mit `UMask=0077`), ein setgid-Bit aus tmpfiles bleibt also. Er prüft den Ordner wie den Socket-Ordner: echtes Verzeichnis, eigener Benutzer, für die Gruppe nicht schreibbar, kein Zugriff für andere, sonst Exit-Code 2. `<id>/` bekommt `01733`: Das Relay (UID 65532, am Host unter rootless Docker eine Sub-UID, also „andere“) legt darin `http.sock` an, der Kern `core.sock` (im Paket über die Gruppe: Durch das setgid-Bit von `ingress/` hat `<id>/` die Gruppe `vereinos`). Das Sticky-Bit verhindert, dass einer den Socket des anderen löscht oder umbenennt; nur der Supervisor als Eigentümer des Ordners darf beide löschen (`remove`). `RestrictSUIDSGID=` der Unit verbietet nur setuid und setgid, das Sticky-Bit ist erlaubt. `install`, `start` und `serve` setzen den Modus auch bei einem vorhandenen Ordner, ein `0713`-Ordner einer älteren Version bekommt ihn also beim nächsten Start. Andere lokale Benutzer hält der Elternordner fern. Das Relay sieht nur den Ordner seines Moduls, das Modul gar keinen.

**Nach einem Neustart des Servers** ist `/run` leer: tmpfiles legt `/run/vereinos-supervisor` mit `ingress/` und `terminal/` neu an, die Socket-Ordner `<id>/` fehlen aber, und Docker kann die Relays nicht starten („no such file or directory“). Darum legt `serve` beim Start für jedes installierte Modul mit Relay `<ingress_dir>/<id>` wieder an (Pfad aus seiner `compose.json`) und startet das Relay neu (`docker compose … up -d --no-deps vos_relay`), wenn das Modul läuft und sein Relay nicht. Ein angehaltenes Modul bleibt angehalten. Dasselbe macht `start` für sein Modul. Unter rootless Docker sieht `dockerd` neue Ordner unter `/run/vereinos-supervisor`, weil es den Ordner beim Start (`--copy-up=/run` von rootlesskit) schon gibt; Änderungen an den Units waren dafür nicht nötig.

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

**Datenschlüssel.** Ein Modul mit `"data_key": true` bekommt `VOS_DATA_KEY_FILE=/run/secrets/data_key` und `VOS_RESTORED_AT_FILE=/run/secrets/restored_at` (Compose-Secrets aus `secrets/<id>/data_key` und `secrets/<id>/restored_at`, nach denen von Datenbank und Anmeldung). Ein Update übernimmt beide Dateien aus der `compose.json` der installierten Version; kommt das Update vom Kern, prüft es vorher den Schlüssel wie `install` (`data_key_changed`). Ein Update ohne Schlüssel (Kommandozeile, Transport) behält die vorhandene Datei; fehlt sie, endet es mit Exit-Code 2. `backup restore` und das Zurückspielen des Schnappschusses bei einem Rollback schreiben die Zeit der Daten (Backup bzw. Beginn des Updates) an Ort und Stelle nach `restored_at`, solange das Modul steht und bevor es startet; gelingt das nicht, bleibt das Modul gestoppt. Vertrag für Module: [Datenschlüssel](../sdk/datenschluessel.md).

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

Das Web-Terminal (Image, Container, Agent, Endpunkte, WebSocket des Kerns, Oberfläche und Supervisor-Befehle in der Shell) steht in [Terminal](terminal.md).

## PostgreSQL je Modul

Ein Modul mit `database: "postgres"` bekommt eine **eigene PostgreSQL-Instanz** als zweiten Dienst `db` im selben Compose-Projekt `vos-<id>`, mit eigener Rolle und Datenbank. Nur dieses Modul sieht die Zugangsdaten, und die Datenbank ist nur über ein Netz zu diesem Modul erreichbar. Heute nutzt keines der mitgelieferten Module diesen Weg; alle haben `database: "sqlite"`.

**Warum ein Container je Modul und keine gemeinsame Instanz:** [Architektur](architektur.md), Abschnitt 2, sah früher eine gemeinsame Instanz mit je einer Datenbank und Rolle pro Modul vor und beschreibt heute diesen Weg. Nach den Leitplanken gehen Stabilität und Sicherheit vor Ressourcen: Ein hängendes oder kompromittiertes Modul trifft nur die eigene Datenbank, ein Major-Update von PostgreSQL betrifft ein Modul und nicht alle, und es braucht weder `docker network connect` in fremde Netze noch `pg_hba.conf` je Subnetz. Anhalten, Starten und Entfernen erledigt Compose im Projekt des Moduls. Das kostet etwa 30–60 MiB RAM je Modul bei den kleinen Einstellungen unten. Eine gemeinsame Instanz bleibt eine Option, falls der Speicher auf kleinen Servern nicht reicht.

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

**Warum `0644`:** Die Passwortdateien (und `initdb.sql`, `oidc_client_secret`, `data_key`, `restored_at`) haben `0644`, nicht `0600`. Compose bindet sie per Bind-Mount ein, und der Benutzer im Container (70 für `db`, 65532 für das Modul) muss sie lesen können. Unter rootless Docker gehört eine Datei des Host-Benutzers im Container root; mit `0600` könnte sie dort niemand außer root lesen. Den Schutz am Host übernimmt der Ordner `secrets/<id>` mit `0700`: Andere Benutzer kommen gar nicht bis zur Datei.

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
<dir>/publishers/<p>.json          Schlüssel eines im Browser eingetragenen Herausgebers <p> (Ordner 0700, Datei 0600), siehe Herausgeber im Browser eintragen
<dir>/backup-tmp/                   unverschlüsselter Abzug (dump-*) oder Volume-Kopie (volume-*), nur während backup create und der Vorher-Backups von restore und update (0700); stopped-<id>, solange ein Backup oder der Schnappschuss eines Updates das Modul angehalten hat
<dir>/.down-<id>.json               Ersatz-Compose-Datei, nur während remove ohne compose.json
<dir>/modules/<id>/module.json      Kopie des installierten Manifests
<dir>/modules/<id>/compose.json     erzeugte Compose-Datei
<dir>/modules/<id>/state.json       {id, version, image, digest, installed_at, updated_at, database, ingress, publisher, origin}; updated_at nur nach einem Update, database nur bei postgres, ingress nur mit Relay, publisher nur für Module Dritter, origin siehe Herkunft
<dir>/modules/<id>/update.json      Markierung, solange ein Update läuft, abgebrochen ist oder sein Restore aussteht (phase): Versionen, Digests, Datenbank, Backup-Datei, Art des Schnappschusses (snapshot) und seine Prüfsumme (snapshot_sha256)
<dir>/modules/<id>/rollback.json    Rückbau eines gelungenen Updates für 7 Tage (0600): Versionen, Digests, Datenbank, Backup-Datei, Schnappschuss mit Prüfsumme, started_at, expires_at; siehe Rückbau
<dir>/modules/<id>/previous/        module.json, compose.json, state.json der Version vor dem letzten Update (0700)
<dir>/modules/<id>/snapshot/        volume.tar, Schnappschuss der Daten eines sqlite-Moduls während eines Updates und bis zu 7 Tage danach für den Rückbau (Ordner 0700, Datei 0600; bei postgres die Datenbank <name>_preupdate in db), siehe Update
<dir>/modules/<id>/initdb.sql       Init-Skript der Datenbank, nur bei postgres (0644)
<dir>/secrets/<id>/db_admin_password  Passwort des Superusers postgres, nur bei postgres (0644)
<dir>/secrets/<id>/db_password      Passwort der Modulrolle, nur bei postgres (0644)
<dir>/secrets/<id>/oidc_client_secret  Client-Secret, nur mit Anmeldung durch den Kern (0644)
<dir>/secrets/<id>/data_key         Datenschlüssel aus core.key, nur mit "data_key": true (0644)
<dir>/secrets/<id>/restored_at      Restore-Markierung, nur mit "data_key": true (0644)
<dir>/secrets/<id>/publisher        Herausgeber behaltener Daten: nach remove ohne --purge, während der Installation eines Dritten (0600)
<ingress_dir>/<id>/http.sock        Socket des Relays, nur bei ingress (Ordner 01733, siehe Relay)
<ingress_dir>/<id>/core.sock        Socket des Kerns für den Rückweg; legt vos-core an, remove löscht ihn mit dem Ordner
```

Ordner haben Rechte `0700`, Dateien `0600` (Ausnahmen bei `postgres`, siehe [Zugangsdaten](#zugangsdaten)). Vor jedem Zugriff prüft `install` den Zustandsordner, `modules/` und `modules/<id>`, bei `postgres` auch `secrets/` und `secrets/<id>`: Jeder muss ein echtes Verzeichnis sein (kein Symlink), unter Unix dem eigenen Benutzer gehören und darf Gruppe und anderen keine Rechte geben. Sonst endet `install` mit Exit-Code 2 und nennt den Ordner (etwa mit `chmod 700 <ordner>`); der Supervisor ändert nichts still. Fehlende Ordner legt er selbst mit `0700` an. `stop`, `start` und `remove` prüfen genauso, legen `modules/<id>` aber nie an. Unter Windows wird nur auf Verzeichnis und Symlink geprüft. Jede Datei wird über eine temporäre Datei und Umbenennen geschrieben, also nie halb. `installed_at` ist RFC 3339 in UTC und bleibt bei einer erneuten Installation derselben Version erhalten. Schlägt die erste Installation fehl, gibt es kein `state.json`, und `list` zeigt das Modul nicht.

Der Zustand liegt bewusst beim Supervisor und nicht in der Kerndatenbank: Supervisor und Kern laufen unter verschiedenen Benutzern, der Supervisor öffnet die Kerndatenbank nicht, und der Kern soll ohne Wissen über Docker laufen.

### Herkunft

`origin` in `state.json` sagt, woher die installierte Version stammt. Der Supervisor legt es selbst fest, nach dem Weg, auf dem er Manifest und Image bekam. Kein Manifest, kein Katalog und kein Auftrag kann es nennen (Test `TestOriginNotFromOutside`).

| `origin` | Wann |
| --- | --- |
| `catalog` | Manifest aus dem Katalog, Image über den Digest des Katalogs gezogen und geprüft: Aufträge `install`, `update` und `transport` von `serve`, `install --catalog-id` und `update` mit Katalog und Vertrauensankern des Pakets |
| `manual` | `install --manifest`, auch mit `--digest` und auch dann, wenn das Image eines des Projekts ist |
| `unverified` | aus einem Katalog, aber ohne Prüfung des Images: mit `--no-pull` (auch bei `serve`) oder auf der Kommandozeile mit eigenem `--catalog`, `--signers` oder `--publisher-signers` (Test `TestUpdateOwnCatalogOrigin`) |
| fehlt | installiert oder zuletzt aktualisiert von einem Supervisor, der das Feld noch nicht kannte |

- Jedes gelungene Update schreibt die Herkunft der neuen Version, auch bei einem Modul, das vorher von Hand installiert war oder keine gespeicherte Herkunft hatte. Ein Lauf, der nichts Neues findet, ändert sie nicht.
- Eine erneute Installation derselben Version setzt sie neu. Eine schlechtere Herkunft schreibt `install` schon vor dem neuen Manifest: Scheitert der Start danach, bleibt nicht die bessere von vorher stehen (Test `TestReinstallOrigin`).
- Rückweg und [Rückbau](#rückbau) bringen mit `previous/state.json` auch die Herkunft der alten Version zurück (Test `TestUpdateAndRollbackOrigin`). Backup und Wiederherstellung eines Moduls ändern `state.json` nicht (Test `TestRestoreKeepsOrigin`).
- Ein älterer Supervisor nach einem Rückweg des Kern-Updates liest `state.json` weiter; er übergeht das Feld und lässt es weg, sobald er die Datei neu schreibt. Es bleibt also nie für eine andere Version stehen (Test `TestOlderSupervisorDropsOrigin`).
- Einen Wert, den er nicht kennt (von einem neueren Supervisor), meldet er als `unverified`.

Was die Oberfläche daraus macht, steht unter [Was ein Modul darf](modul-faehigkeiten.md#herkunft). Wechselt die Herkunft von `catalog` zu `manual` oder `unverified`, entzieht der Kern dem Modul die Fähigkeiten, die für ein Modul aus dem Katalog erlaubt waren ([Wechsel der Herkunft](modul-faehigkeiten.md#wechsel-der-herkunft)).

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
  vos-supervisor install --catalog-id <id>
```

Mit `--manifest` statt `--catalog-id` gilt das Modul als von Hand installiert ([Herkunft](#herkunft)), auch wenn die Datei aus dem Katalogordner stammt.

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
docker build -t ghcr.io/vereinos/vereinos-<id>:<version> modules/<id>
vos-supervisor install --manifest modules/<id>/module.json --no-pull --allow-rootful --dir ./.supervisor
vos-supervisor list --dir ./.supervisor
docker compose -p vos-<id> -f ./.supervisor/modules/<id>/compose.json logs
```

Mit `--no-pull` muss bei einem Modul mit `postgres` auch das PostgreSQL-Image lokal vorhanden sein: `docker pull docker.io/library/postgres@sha256:898c60cb390d1085bc97bdd6a1ae968757421df394b071848b52b1c09c89d6a5` (der Digest steht in `core/internal/supervisor/compose.go`). Unter Docker Desktop (Windows, macOS) zeigt der Container die eingebundenen Passwortdateien mit anderen Rechten an; die Prüfung auf `0700` entfällt unter Windows ohnehin.

Aufräumen: `vos-supervisor remove <id> --dir ./.supervisor`, mit `--purge --yes` samt Daten. Das Image löscht der Supervisor nicht (`docker image rm`).

### Module mit Oberfläche: Relay über TCP

Unix-Sockets gehen nicht über die Grenze der VM von Docker Desktop: Weder `http.sock` (Oberfläche) noch `core.sock` (Rückweg) funktionieren dort, und unter Windows ist `vos-supervisor.exe` kein Linux-Programm, das als Relay laufen könnte. Für die Entwicklung gibt es deshalb einen **ausdrücklich eingeschalteten** Modus, in dem das Relay TCP auf 127.0.0.1 spricht. „Öffnen“ und `http://core:8080` funktionieren dann wie unter Linux. Den Ablauf Schritt für Schritt (Windows 11, Git Bash) beschreibt [CONTRIBUTING.md](../CONTRIBUTING.md#module-mit-oberfläche-unter-docker-desktop).

**Doppelt eingeschaltet, nie im Paket:** Supervisor mit `--allow-rootful --dev-relay-ports <B>` (bei `serve`) bzw. `--dev-relay-port <h>` (bei `install`), Kern mit `dev_relay_ports` = `B` (siehe [Konfiguration](konfiguration.md)). Beide schreiben beim Start eine `WARN`-Zeile „development only“. Das Debian-Paket setzt keinen dieser Schalter; ein Test (`packaging_test.go`) prüft das. Bestehende Module wechseln den Modus nicht: Dafür das Modul entfernen und neu installieren.

**Ports.** Ab der Basis `B` gibt es 100 Paare: `h = B+2k` ist die Oberfläche (das Relay veröffentlicht `127.0.0.1:h`), `h+1` der Rückweg (der Kern lauscht auf `127.0.0.1:h+1`). Der **Kern vergibt** die Ports: Bei einer Neuinstallation behält ein Modul sein `h`, wenn sein Upstream schon `http://127.0.0.1:h` im Bereich ist; sonst bekommt es das kleinste Paar, das kein anderer Upstream belegt und dessen beide Ports sich gerade auf 127.0.0.1 binden lassen. Ist keines frei, startet der Kern keinen Auftrag (`500`). Er speichert nur den Upstream `http://127.0.0.1:h` in der vorhandenen Spalte und leitet `h+1` daraus ab; der Supervisor meldet nichts, eine Migration gibt es nicht. Dynamische Ports von Docker scheiden aus: Sie ändern sich, wenn der Container neu entsteht, und der Kern müsste sie dem Supervisor glauben. Der Supervisor prüft `relay_port` gegen seinen Bereich (siehe [Aufträge](supervisor-schnittstelle.md#aufträge-installieren-und-entfernen)). Der Port von `addr` des Kerns darf nicht im Bereich `[B, B+200)` liegen.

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

Die Integrationstests (`go test ./core/internal/supervisor/`, nicht mit `-short`) bauen ein kleines Image aus `busybox`, installieren es so und prüfen die Härtung an den laufenden Containern. Der erste prüft danach `stop`, `start`, `remove` (Daten in `/data` überleben eine erneute Installation; `remove` auch ohne `compose.json`, während kaputte `compose.yaml` und `.env` im Arbeitsordner, in `$TMPDIR` und über dem Zustandsordner liegen) und `remove --purge`. Der zweite installiert das Image als Modul mit `database: "postgres"` und prüft: beide Container gehärtet (Benutzer, read-only, `cap_drop`, keine Ports, Netze), `db:5432` aus dem Modul erreichbar, aus einem Container nur im Netz `vos-mod-<id>` weder über den Namen noch über die Adresse, Anmeldung per TCP als Modulrolle (kein Superuser, nicht an der Datenbank `postgres`, falsches Passwort abgelehnt), eine Tabelle übersteht `stop`/`start` sowie `remove` und erneutes `install` (mit denselben Zugangsdaten), ein zweiter Lauf des Init-Skripts scheitert, ohne dass ein Passwort im Log von `db` steht, und nach `remove --purge --yes` sind Container, beide Netze, beide Volumes und `secrets/<id>` weg. Der dritte installiert ein Modul `<id>-db` mit `egress: true` und daneben `<id>` mit `postgres`: Die Netze sind getrennt, `<id>-db` erreicht `db` von `<id>` weder über `db`, den Containernamen noch die Adresse, `remove <id>-db --purge` lässt `<id>` laufen, und `install` mit einem fremden Netz `vos-db-<id>` endet mit Exit-Code 2. Der vierte installiert ein Modul mit `postgres`, legt eine Tabelle mit Zeilen an, sichert, löscht eine Zeile und stellt mit `backup restore --yes` wieder her: Die Zeile ist zurück, nur die Datenbank `<name>` bleibt (gehört der Modulrolle, kein `CONNECT` für andere), das Modul läuft und schreibt als Modulrolle. Ein beschädigtes Backup endet mit Exit-Code 3, ein Abzug, an dem `pg_restore` scheitert, mit Exit-Code 1; beide Male bleiben die Daten unverändert, und das Modul läuft. Der **Gegentest** zur Grenze „Anmeldung als Modulrolle“: Im Inhaltsverzeichnis eines echten Abzugs ersetzt er einen Kommentar durch gleich langes `RESET ROLE; CREATE ROLE <name>_evil SUPERUSER LOGIN;`. `backup restore --yes` endet mit Exit-Code 1, das Log von `db` meldet `permission denied to create role`, die Rolle gibt es danach nicht, die Daten sind unverändert, `<name>_restore` ist gelöscht, und das Modul läuft. Nach jedem Lauf ist `backup-tmp/` leer. Der fünfte baut `vos-supervisor` mit `CGO_ENABLED=0` und installiert ein busybox-Modul mit `ingress` und `egress: false`: Über `<ingress_dir>/<id>/http.sock` antwortet das Modul, es hat keinen Mount, nur sein `internal`-Netz und kein Internet, das Relay genau seinen einen Mount, keine Ports und den Alias `core`; ein Test-Server an `<ingress_dir>/<id>/core.sock` antwortet auf `wget -qO- http://core:8080/x` aus dem Modul, das `VOS_CORE_URL` kennt und in `/etc/resolv.conf` keine Suchdomäne, aber `ndots:1` hat; Modul und Relay haben laut `docker inspect` die Suchdomäne `.` und `ndots:1`; nach `remove` ist der Socket-Ordner weg. Er braucht den Befehl `go`, und die Pfade müssen für den Daemon dieselben sein (auf dem Host laufen lassen oder `TMPDIR` mit demselben Pfad einbinden). Der sechste (`TestIntegrationRelayTCP`) installiert dasselbe Modul mit `--dev-relay-port` und `--relay-binary` (das eigene Programm gilt dabei als unbrauchbar, wie `vos-supervisor.exe` unter Windows): `http://127.0.0.1:<h>/` erreicht das Modul vom Host aus; laut `docker inspect` hat das Relay nur `127.0.0.1:<h>→8081`, genau die Netze `vos-mod-<id>` und `vos-relay-<id>`, keinen Mount und `ExtraHosts` mit `host-gateway`, das Modul hängt nur im `internal`-Netz; es gibt keinen Socket-Ordner, und nach `remove` sind `vos-relay-<id>` und der Port weg. Läuft er in einem Container, braucht der das Netz des Hosts. Den Rückweg über `host.docker.internal` prüft er nicht (unter Linux erreicht der den Loopback des Hosts nicht). Der siebte (`TestIntegrationBackupSQLite`) installiert ein busybox-Modul mit `sqlite`, dessen Image `/data` mit Besitzer `65532` und einer Datei anlegt, schreibt Dateien (eine mit setuid-Bit, einen Symlink), sichert, ändert und löscht Dateien und stellt wieder her: Der alte Inhalt ist da, alles in `/data` gehört `65532:65532`, das setuid-Bit und der Symlink sind weg, die Datei aus dem Image ist wieder da, das Modul läuft und kann in `/data` schreiben, und das Vorher-Backup ist intakt. Damit prüft er, dass `docker cp -a` in das Volume eines nur angelegten Containers mit read-only Root schreibt und dass Docker das neue Volume aus dem Image füllt. Ein beschädigtes Backup endet mit Exit-Code 3 ohne Änderung; ein angehaltenes Modul wird gesichert und bleibt aus. `TestIntegrationComposeRefresh` startet ein busybox-Modul mit `sqlite` auf einer älteren `compose.json` ohne `pids_limit`; nach `compose refresh` zeigt `docker inspect` das Limit, die Datei gleicht der von `install`, und die Daten in `/data` sind unverändert. Ohne erreichbaren Docker-Daemon werden sie übersprungen; der zweite bis vierte auch, wenn sich das PostgreSQL-Image nicht ziehen lässt.
