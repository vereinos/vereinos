# Stand einer Installation

Wer Test und Produktion betreibt, will wissen, worin sich die beiden Installationen unterscheiden: Kern-Version, Module, Einstellungen, Rollen. Dafür liefert jeder Kern seinen **Stand** als JSON-Datei, und `vos stand diff` zeigt den Unterschied zweier Stände an. Das Format ist die Grundlage für den späteren Transport von Test nach Produktion und für Updates (siehe [Architektur](architektur.md), Abschnitt 8).

## Inhalt

Ein Stand enthält nur:

- **Kern:** Version (`version`) und Schema, die Nummer der letzten angewandten Migration (`schema`).
- **Konfiguration:** die Werte der Konfigurationsdatei ([Konfiguration](konfiguration.md)) aus einer Positivliste, als Zeichenketten wie bei `vos-core config get` (Listen mit Komma). Wirksam ist der Wert, mit dem der Kern läuft, also auch aus `VOS_*`-Umgebungsvariablen. Heute stehen alle Schlüssel in der Liste; keiner ist geheim. Von `public_url` und `acme_directory_url` kommen nur Schema, Host, Port und Pfad hinein, nie Zugangsdaten (`user:pass@`), Query oder Fragment – auch dann nicht, wenn die Konfiguration den Wert nicht prüft (`acme_directory_url` mit `tls: "off"`). Ein Wert, der keine URL ist, erscheint als `"(not a valid URL)"`.
- **Module:** je Modul, das der Supervisor installiert hat, `id`, `version` und `digest` des Images (`""`, wenn der Supervisor ihn nicht kennt). Ohne `supervisor_socket` steht dort `null`: Der Kern weiß dann nicht, welche Module laufen.
- **Rollen:** die Definitionen mit `id`, `name`, `builtin` und den Rechten, nie die Zuweisungen an Konten.

Nicht enthalten sind Schlüssel, Token, Passwörter, Zugangsdaten der Module, Mitglieder, Konten und Rollenzuweisungen, also keine personenbezogenen Daten. Weitere Einstellungen aus der Datenbank (Verein, KI-Anbieter, externe Anmeldung, OIDC-Clients, Adressen der Module) gehören noch nicht dazu.

Neue Konfigurationsschlüssel muss der Kern bewusst aufnehmen oder weglassen: Die Liste steht in `core/cmd/vos-core/stand_wiring.go` (`standConfigKeys`), und ein Test schlägt fehl, solange ein Schlüssel dort fehlt. Aufgenommen wird nur, was weder geheim noch personenbezogen ist.

## Format

```json
{
  "format": "vereinos-stand/1",
  "core": {
    "version": "2026.11.1",
    "schema": 36
  },
  "config": {
    "log_level": "info",
    "member_retention_years": "3",
    "public_url": "https://verein.example",
    "tls": "acme"
  },
  "modules": [
    {
      "id": "imkerei",
      "version": "2026.10.0",
      "digest": "sha256:3f1c…"
    }
  ],
  "roles": [
    {
      "id": "admin",
      "name": "Administration",
      "builtin": true,
      "rights": [
        "core.members.read",
        "core.system.read"
      ]
    }
  ]
}
```

(Gekürzt: `config` enthält alle Schlüssel der Positivliste.)

Die Datei ist deterministisch: Module und Rollen nach `id` sortiert, Rechte sortiert, Schlüssel der Konfiguration sortiert, zwei Leerzeichen Einrückung, Zeilenumbruch am Ende. Sie enthält keinen Zeitstempel und keinen Rechnernamen; gleicher Zustand ergibt dieselben Bytes. Beim Lesen (`vos stand diff`, `vos stand plan`) lehnt `vos` Dateien ab, die ein anderes `format` haben, unbekannte Felder enthalten, größer als 1 MiB sind, eine ID doppelt oder ungültig enthalten oder nach dem JSON-Objekt weitergehen (Exit-Code 2); die Meldung nennt den ungültigen Schlüssel oder die ungültige ID.

Steuer- und Formatzeichen ab U+007F (Unicode-Kategorien Cc und Cf, etwa C1-Steuerzeichen wie U+009B, `DEL` und Bidi-Zeichen wie U+202E) stehen in der Datei und in der Ausgabe von `vos stand diff` immer als `\uXXXX`. `encoding/json` maskiert nur U+0000 bis U+001F; ohne diesen Schritt könnte ein Rollenname aus einer fremden Datei im Terminal Zeilen ausblenden oder umdrehen und so eine Rechteerweiterung verbergen.

## Stand abrufen

```sh
vos login --url https://test.verein.example
vos stand show --out test.json
```

`vos stand show` braucht die Rechte `core.system.read` **und** `core.roles.read` (der Stand enthält alle Rollen-Definitionen, die `core.system.read` allein nicht zeigt) und dieselbe Anmeldung wie `vos members`. Ohne `--out` geht der Stand nach stdout. `--out` legt die Datei neu an (Rechte `0600`) und überschreibt nie; eine vorhandene Datei ergibt Exit-Code 1, ohne den Kern zu fragen. Fehlt ein Recht, nennt die Meldung (Exit-Code 1) die fehlenden Rechte aus der `403`-Antwort des Kerns, also `core.roles.read`, `core.system.read` oder beide.

Die API dahinter ist `GET /api/v1/stand`: ohne Anmeldung `401`, ohne eines der beiden Rechte `403` mit allen fehlenden in `rights` ([Antwort bei fehlendem Recht](rollen.md#antwort-bei-fehlendem-recht)), sonst `200` mit `application/json` und `Cache-Control: no-store`. Ist `supervisor_socket` gesetzt und der Supervisor antwortet nicht (oder nicht wie erwartet), antwortet der Kern `503 {"error": "supervisor_unavailable"}`: Ein Stand ohne Module sähe aus, als liefe keines. Die API ändert nichts, und der Kern loggt den Inhalt nicht.

## Test und Produktion vergleichen

Die Sitzung von `vos` gilt für eine Adresse; für zwei Kerne also nacheinander anmelden:

```sh
vos login --url https://test.verein.example
vos stand show --out test.json
vos login --url https://verein.example
vos stand show --out prod.json
vos stand diff test.json prod.json
```

`vos stand diff` arbeitet offline: Es liest nur die beiden Dateien, ohne Anmeldung und ohne Netz. Die erste Zeile nennt beide Dateien, danach folgt eine Zeile je Unterschied, sortiert nach Pfad. Werte stehen als JSON da (Zeichenketten in Anführungszeichen):

```text
test.json -> prod.json
~ config.log_level: "debug" -> "info"
+ config.trusted_proxies: "10.0.0.1"
~ core.version: "2026.11.1" -> "2026.10.3"
- modules.chat: {"version":"2026.11.0","digest":"sha256:1111…"}
~ modules.imkerei.version: "2026.11.0" -> "2026.10.0"
+ modules.kasse: {"version":"2026.10.1","digest":""}
- roles.jugend: {"name":"Jugendwart","builtin":false,"rights":["core.members.read"]}
- roles.kasse.rights: "kasse.bookings.write"
+ roles.kasse.rights: "kasse.bookings.read"
```

| Zeile | Bedeutung |
| --- | --- |
| `~ pfad: alt -> neu` | in beiden Ständen, mit anderem Wert |
| `- pfad: wert` | nur im ersten Stand (a) |
| `+ pfad: wert` | nur im zweiten Stand (b) |

Pfade sind `core.version`, `core.schema`, `config.<schlüssel>`, `modules.<id>` (ganzes Modul nur auf einer Seite), `modules.<id>.version`, `modules.<id>.digest`, `roles.<id>` (ganze Rolle nur auf einer Seite), `roles.<id>.name`, `roles.<id>.builtin` und `roles.<id>.rights` (je hinzugekommenem oder weggefallenem Recht eine Zeile). Hat nur eine Seite einen Supervisor, steht zusätzlich `~ modules: [...] -> null` (oder umgekehrt) da.

Exit-Code wie bei `diff`: `0` gleich (Ausgabe „no differences“), `1` verschieden, `2` falscher Aufruf oder ungültige Datei.

## Transport planen

**Transport** heißt: Die Produktion kommt auf die Programm-Versionen der Test-Installation, also auf dieselbe Version des Kern-Pakets und dieselben Modul-Versionen. Modul-Versionen kommen nur aus dem [Katalog](supervisor.md#katalog) des installierten Pakets, festgelegt auf Digests; gleiche Paketversion heißt gleicher Katalog. Konfiguration und Rollen transportiert `vos` noch nicht, sie erscheinen nur als Hinweis (Instanz-Werte wie `public_url` müssen sich ohnehin unterscheiden).

`vos stand plan` macht aus dem Stand der Test-Installation (Ziel) und dem der Produktion (Ist) einen Plan. Es arbeitet offline wie `vos stand diff`, ohne Anmeldung und ohne `--url`, liest dieselben Dateien mit derselben Prüfung und ändert nichts. Es ist ein Trockenlauf; Ausführen mit Freigabe folgt später.

```sh
vos stand plan test.json prod.json
```

```text
test.json -> prod.json
1. backup: back up the core and all modules
   sudo -u vereinos vos-core backup create
   sudo -u vereinos-supervisor vos-supervisor backup create --all
2. core_update: core 2026.10.3 -> 2026.11.1; the package brings the module catalog. Download vereinos_2026.11.1_ARCH.deb (ARCH: amd64 or arm64) with SHA256SUMS and SHA256SUMS.sig, check them with ssh-keygen -Y verify and sha256sum -c as in docs/installation.md#update, then install it:
   sudo apt-get install ./vereinos_2026.11.1_ARCH.deb
3. module_update: imkerei 2026.10.0 -> 2026.11.0
   sudo -u vereinos-supervisor vos-supervisor update imkerei
4. module_install: chat 2026.11.0
   sudo -u vereinos-supervisor vos-supervisor install --catalog-id chat
5. verify: 1) save the stand of production to a new file with vos stand show --out; 2) run vos stand plan again with that file as the current stand: it must report "nothing to transport"; 3) this list must show every module running:
   sudo -u vereinos-supervisor vos-supervisor list
note: config.log_level: differs; configuration is not transported yet
note: modules.kasse: only in the current stand; a transport never removes modules
note: roles.kasse.rights: differs; roles are not transported yet
```

Die Schritte stehen immer in dieser Reihenfolge, unter jedem die Befehle aus [Backup](backup.md) und [Supervisor](supervisor.md):

| Schritt | Wann | Rückweg |
| --- | --- | --- |
| `backup` | immer, sobald es einen weiteren Schritt gibt: Kern und alle Module mit eigener Datenbank | – |
| `core_update` | Kern-Version im Ziel neuer; vor den Modulen, denn erst das Paket bringt den Katalog mit den neuen Modul-Versionen. Ein APT-Repository gibt es noch nicht: Das signierte Paket der Ziel-Version laden und prüfen wie unter [Update](installation.md#update) (`ssh-keygen -Y verify`, `sha256sum -c`), dann `sudo apt-get install ./vereinos_<version>_ARCH.deb`. Die Architektur (`amd64` oder `arm64`) kennt der Stand nicht, darum steht im Befehl `ARCH` | Kern-Backup aus Schritt 1 ([Backup](backup.md)) und das alte Paket |
| `module_update` | je Modul in beiden Ständen mit neuerer Version im Ziel, nach ID sortiert | `vos-supervisor update` rollt bei einem Fehler selbst zurück; mit Datenbank bleibt das Modul in „Restore ausstehend“ (`restore_pending`) bis zum Restore des Vorher-Backups ([Update](supervisor.md#update)) |
| `module_install` | je Modul nur im Ziel, nach ID sortiert | von Hand `vos-supervisor remove <id>`; der Plan selbst gibt nie `remove` aus |
| `verify` | zuletzt drei Handlungen: 1. Stand der Produktion in eine neue Datei holen (`vos stand show --out …`), 2. `vos stand plan` mit dieser Datei als Ist erneut aufrufen; er muss „nothing to transport“ melden, 3. `vos-supervisor list` muss alle Module als `running` zeigen. Nur der letzte Befehl steht fertig in der Ausgabe, denn den Dateinamen wählt die Administration | – |

Module, die nur in der Produktion stehen, entfernt ein Transport nie; dafür gibt es nur einen Hinweis (`note:`), nie einen `remove`-Befehl. Unterschiede in `config.*` und `roles.*` erscheinen als `note:` mit dem Pfad wie bei `diff`, aber ohne Werte.

**Hindernisse:** Manches lässt sich nicht als Plan transportieren. Dann gibt `vos stand plan` keine Schritte aus, sondern je Grund eine Zeile `blocked: <grund>: <kern oder modul>: …`, danach die Hinweise:

| Grund | Bedeutung |
| --- | --- |
| `downgrade` | Kern- oder Modul-Version im Ziel ist älter als in der Produktion; eine Rückstufung macht der Transport nicht |
| `digest_differs` | gleiche Modul-Version, aber beide Stände kennen den Digest des Images, und er ist verschieden |
| `schema_differs` | gleiche Kern-Version, aber anderes Schema der Datenbank |
| `not_a_release` | eine Version ist keine Kalenderversion `YYYY.M.N` (Jahr, Monat 1–12, Nummer, ohne führende Nullen), etwa ein Entwicklungsstand `dev+abc` |
| `modules_unknown` | ein Stand hat `"modules": null`; sein Kern lief ohne Supervisor und kennt die Module nicht |
| `invalid_id` | eine Modul- oder Rollen-ID oder ein Konfigurationsschlüssel ist ungültig; kommt aus gelesenen Dateien nicht vor, weil `vos` sie schon beim Lesen ablehnt |

Exit-Codes wie bei `terraform plan -detailed-exitcode`, damit ein Skript sie auswerten kann: `0` nichts zu transportieren („nothing to transport“, auch wenn es Hinweise gibt), `1` Plan mit Schritten, `2` falscher Aufruf oder ungültige Datei, `3` Hindernisse.

Die Ausgabe ist zum Kopieren gedacht. Darum stehen in Befehlen nur Modul-IDs, die das Muster für IDs erfüllen, und Versionen, die `vos` als `YYYY.M.N` gelesen hat. Eine Version mit anderen Zeichen (`2026.11.0; rm -rf /`) ist `not_a_release` und erscheint gar nicht; Rollennamen und Werte der Konfiguration erscheinen nie, nur ihre Pfade. Die Kopfzeile nennt die beiden Dateinamen so, wie sie übergeben wurden.

## Später

- Benannte Instanzen: `vos stand diff test prod` direkt gegen zwei Kerne.
- Ansicht und Download unter *Verwaltung → System*, Vergleich grafisch.
- Weitere Einstellungen ohne Geheimnisse und Kontaktdaten (Verein, KI-Anbieter, externe Anmeldung, Adressen der Module, OIDC-Clients).
- Den Plan anwenden, mit Freigabe und Prüfprotokoll; Kern-Update mit Rückweg; Transport ausgewählter Konfigurationsschlüssel und Rollen-Definitionen; Plan als JSON.
- Der Host-Teil vom Supervisor (eigene Version, Katalog) und Updates mit signierten Images.
