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

Die Datei ist deterministisch: Module und Rollen nach `id` sortiert, Rechte sortiert, Schlüssel der Konfiguration sortiert, zwei Leerzeichen Einrückung, Zeilenumbruch am Ende. Sie enthält keinen Zeitstempel und keinen Rechnernamen; gleicher Zustand ergibt dieselben Bytes. Beim Lesen (`vos stand diff`) lehnt `vos` Dateien ab, die ein anderes `format` haben, unbekannte Felder enthalten, größer als 1 MiB sind, eine ID doppelt oder ungültig enthalten oder nach dem JSON-Objekt weitergehen (Exit-Code 2); die Meldung nennt den ungültigen Schlüssel oder die ungültige ID.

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

## Später

- Benannte Instanzen: `vos stand diff test prod` direkt gegen zwei Kerne.
- Ansicht und Download unter *Verwaltung → System*, Vergleich grafisch.
- Weitere Einstellungen ohne Geheimnisse und Kontaktdaten (Verein, KI-Anbieter, externe Anmeldung, Adressen der Module, OIDC-Clients).
- Der Host-Teil vom Supervisor (eigene Version, Katalog) und der Stand als Eingabe für Transport, Freigabe und Rollback sowie Updates mit signierten Images.
