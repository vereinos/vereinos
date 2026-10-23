# Supervisor `vos-supervisor`

Der Supervisor betreibt Module als Container. Er ist ein eigenes Programm neben dem Kern und das einzige in VereinOS, das mit Docker spricht (siehe [Architektur](architektur.md), Abschnitt 2). Der Kern kennt Docker nicht und läuft auch ohne Supervisor.

In dieser Stufe kann der Supervisor ein Modul aus seinem Manifest (`module.json`) **installieren und starten** und die installierten Module **auflisten**. Stoppen und Entfernen (#14), Ingress (#15), die Oberfläche (#16) und Updates mit Signaturprüfung (#20) folgen.

## Befehle

```sh
vos-supervisor install --manifest modules/<id>/module.json [--digest sha256:…] [--no-pull] [--allow-rootful] [--dir <ordner>]
vos-supervisor list [--dir <ordner>]
```

| Option | Wirkung |
| --- | --- |
| `--manifest` | Pfad des Manifests, Pflicht. Es wird wie bei `vos module validate` geprüft. |
| `--digest sha256:…` | erwarteter Image-Digest. Weicht das gezogene Image ab, bricht `install` ab. |
| `--no-pull` | kein `docker pull`; das Image `<image>:<version>` muss lokal vorhanden sein (Entwicklung). |
| `--allow-rootful` | erlaubt einen Docker-Daemon, der als root läuft, mit Warnung. **Nur für die Entwicklung**, etwa mit Docker Desktop. |
| `--dir` | Zustandsordner, sonst `VOS_SUPERVISOR_DIR`, sonst `/var/lib/vereinos-supervisor`. |

`install` geht so vor:

1. Manifest prüfen. `database: "postgres"` wird abgelehnt, weil der Supervisor noch keine Datenbank je Modul anlegt; `image` muss ein Repository-Name nach der Docker-Grammatik sein (z. B. `codeberg.org/oerm/vereinos-imkerei`, klein geschrieben, ohne Tag und Digest; der Tag ist immer die `version`). Das prüft schon `vos module validate`. Der Supervisor übergibt den Namen außerdem hinter `--` an `docker pull` und `docker image inspect`.
2. Zustandsordner prüfen (siehe unten) und Sperrdatei `<dir>/lock` anlegen.
3. Ist das Modul schon installiert, muss die Version gleich sein; dann wird es einfach erneut gestartet. Eine andere Version wäre ein Update; Updates kann der Supervisor noch nicht (geplant in #20), darum Abbruch mit Exit-Code 2.
4. `docker info`: Der Daemon muss rootless laufen, sonst Abbruch (außer mit `--allow-rootful`). Fehlt `docker` oder antwortet der Daemon nicht, endet `install` mit Exit-Code 1 und dem Hinweis, Docker und `DOCKER_HOST` zu prüfen.
5. `docker pull <image>:<version>` (außer mit `--no-pull`), dann `docker image inspect`: Der Repo-Digest legt das Image fest. Hat das Image keinen Repo-Digest (nur lokal gebaut), gilt die Image-ID. Mit `--digest` muss er übereinstimmen. Bei einer erneuten Installation muss er dem gespeicherten Digest entsprechen: Ein verschobener Tag gilt als Update und wird abgelehnt.
6. `compose.json` schreiben und `docker compose -p vos-<id> -f <dir>/modules/<id>/compose.json up -d --no-build` ausführen.
7. Höchstens 30 Sekunden warten, bis der Container läuft. Sonst endet `install` mit Exit-Code 1 und nennt den Befehl `docker compose … logs`. Die Logs des Moduls gibt der Supervisor selbst nicht aus.
8. `state.json` schreiben und auf stdout `Module <id> <version> is running.` ausgeben. Hat das Modul eine Oberfläche (`ingress`), folgt der Hinweis auf `vos-core oidc-client set --manifest … --redirect-uri …` (siehe [Anmeldung für Module](module-anmeldung.md)); die Redirect-URI steht erst mit dem Ingress (#15) fest, darum legt der Supervisor den Client nicht selbst an.

`list` zeigt je installiertem Modul ID, Version, Image-Digest und den Containerzustand aus `docker compose ps` (`running`, `exited`, `restarting`, …; `not created`, wenn es keinen Container gibt; `unknown` mit Exit-Code 1, wenn Docker nicht antwortet).

Meldungen gehen über `log/slog` nach stderr, die Tabelle von `list` nach stdout. Die Texte sind englisch.

**Exit-Codes** wie beim Kern: `0` Erfolg, `1` Laufzeitfehler (Docker, Zeitüberschreitung, Dateien, Sperrdatei), `2` falscher Aufruf, ungültiges Manifest oder Konfiguration (rootful ohne `--allow-rootful`, abweichender Digest, PostgreSQL, Versionswechsel).

## Docker-Zugriff

Der Supervisor ruft die Docker-CLI (`docker`, `docker compose`) ohne Shell mit fester Argumentliste auf, jeden Aufruf mit Zeitlimit (`pull` 10 Minuten, `compose up` 2 Minuten, sonst 30 Sekunden). Die Umgebung wird durchgereicht; `DOCKER_HOST` wählt also den Daemon, etwa den rootless-Socket `unix:///run/user/<uid>/docker.sock`. Eine Go-Bibliothek für Docker nutzt er bewusst nicht: Das Docker-SDK zöge viele Module in die Lieferkette (CRA).

## Härtung

Jedes Modul ist ein eigenes Compose-Projekt `vos-<id>` mit einem Dienst. Die Compose-Datei erzeugt der Supervisor als JSON (`compose.json`; Compose liest JSON wie YAML):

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
| Netz | eigenes Netz `vos-mod-<id>`, `internal: true` bei `egress: false`. Bei `egress: true` darf das Modul ins Internet; `install` warnt dann. Kein Netz zu anderen Modulen oder zum Kern. |
| `ports` | keine: Am Host wird nichts veröffentlicht (Zugriff kommt mit dem Ingress, #15) |
| Volume | nur bei `database: "sqlite"`: `vos-mod-<id>-data` unter `/data`. Das Image sollte `/data` mit Eigentümer `65532` anlegen, damit das Modul hineinschreiben kann. |
| `restart` | `unless-stopped` |
| Logging | `json-file`, `max-size: 10m`, `max-file: 3` |
| Labels | `org.vereinos.module=<id>`, `org.vereinos.version=<version>` |
| Umgebung | nur `VOS_MODULE_ID` und `VOS_MODULE_VERSION`; keine Geheimnisse in dieser Stufe |

Module erhalten weder den Docker-Socket noch Ordner des Hosts.

## Zustandsordner

```
<dir>/lock                          Sperrdatei während install
<dir>/modules/<id>/module.json      Kopie des installierten Manifests
<dir>/modules/<id>/compose.json     erzeugte Compose-Datei
<dir>/modules/<id>/state.json       {id, version, image, digest, installed_at}
```

Ordner haben Rechte `0700`, Dateien `0600`. Vor jedem Zugriff prüft `install` den Zustandsordner, `modules/` und `modules/<id>`: Jeder muss ein echtes Verzeichnis sein (kein Symlink), unter Unix dem eigenen Benutzer gehören und darf Gruppe und anderen keine Rechte geben. Sonst endet `install` mit Exit-Code 2 und nennt den Ordner (etwa mit `chmod 700 <ordner>`); der Supervisor ändert nichts still. Fehlende Ordner legt er selbst mit `0700` an. Unter Windows wird nur auf Verzeichnis und Symlink geprüft. Jede Datei wird über eine temporäre Datei und Umbenennen geschrieben, also nie halb. `installed_at` ist RFC 3339 in UTC und bleibt bei einer erneuten Installation derselben Version erhalten. Schlägt die erste Installation fehl, gibt es kein `state.json`, und `list` zeigt das Modul nicht.

Der Zustand liegt bewusst beim Supervisor und nicht in der Kerndatenbank: Supervisor und Kern laufen unter verschiedenen Benutzern, der Supervisor öffnet die Kerndatenbank nicht, und der Kern soll ohne Wissen über Docker laufen.

**Sperrdatei:** `install` legt `<dir>/lock` exklusiv an und löscht sie am Ende. Gibt es sie schon, endet `install` mit Exit-Code 1 und nennt den Pfad. Läuft kein anderer `vos-supervisor` mehr (etwa nach einem Absturz), die Datei von Hand löschen; der Supervisor übernimmt sie nie still.

## Betrieb mit rootless Docker (Debian 13)

Im Betrieb läuft Docker rootless unter einem eigenen Benutzer, damit ein Ausbruch aus einem Container keine Root-Rechte am Host bringt. Die Einrichtung beschreibt die Docker-Dokumentation unter [Rootless mode](https://docs.docker.com/engine/security/rootless/) (Pakete `uidmap`, `dbus-user-session`, dann `dockerd-rootless-setuptool.sh install` als dieser Benutzer und `loginctl enable-linger`). Danach:

```sh
export DOCKER_HOST=unix:///run/user/$(id -u)/docker.sock
vos-supervisor install --manifest modules/<id>/module.json --dir /var/lib/vereinos-supervisor
```

Der Supervisor erkennt rootless Docker an `name=rootless` in `docker info` (SecurityOptions). Eine systemd-Unit für den Dauerbetrieb folgt später.

## Entwicklung mit Docker Desktop

Docker Desktop (Windows, macOS) läuft nicht rootless. Für die Entwicklung:

```sh
docker build -t codeberg.org/oerm/vereinos-<id>:<version> modules/<id>
vos-supervisor install --manifest modules/<id>/module.json --no-pull --allow-rootful --dir ./.supervisor
vos-supervisor list --dir ./.supervisor
docker compose -p vos-<id> -f ./.supervisor/modules/<id>/compose.json logs
```

Aufräumen, bis es `vos-supervisor remove` gibt (#14): `docker compose -p vos-<id> -f … down --volumes` und den Ordner `./.supervisor/modules/<id>` löschen.

Der Integrationstest (`go test ./core/internal/supervisor/`, nicht mit `-short`) baut ein kleines Image aus `busybox`, installiert es so und prüft die Härtung am laufenden Container. Ohne erreichbaren Docker-Daemon wird er übersprungen.
