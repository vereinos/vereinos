# Stand einer Installation

Wer Test und Produktion betreibt, will wissen, worin sich die beiden Installationen unterscheiden: Kern-Version, Module, Einstellungen, Rollen. Dafür liefert jeder Kern seinen **Stand** als JSON-Datei, und `vos stand diff` zeigt den Unterschied zweier Stände an. Das Format ist die Grundlage für den späteren Transport von Test nach Produktion und für Updates (siehe [Architektur](architektur.md), Abschnitt 8).

## Inhalt

Ein Stand enthält nur:

- **Kern:** Version (`version`) und Schema, die Nummer der letzten angewandten Migration (`schema`).
- **Konfiguration:** die Werte der Konfigurationsdatei ([Konfiguration](konfiguration.md)) aus einer Positivliste, als Zeichenketten wie bei `vos-core config get` (Listen mit Komma). Wirksam ist der Wert, mit dem der Kern läuft, also auch aus `VOS_*`-Umgebungsvariablen. Heute stehen alle Schlüssel in der Liste; keiner ist geheim. Von `public_url`, `acme_directory_url` und `release_url` kommen nur Schema, Host, Port und Pfad hinein, nie Zugangsdaten (`user:pass@`), Query oder Fragment – auch dann nicht, wenn die Konfiguration den Wert nicht prüft (`acme_directory_url` mit `tls: "off"`). Ein Wert, der keine URL ist, erscheint als `"(not a valid URL)"`.
- **Module:** je Modul, das der Supervisor installiert hat, `id`, `version` und `digest` des Images (`""`, wenn der Supervisor ihn nicht kennt). Ohne `supervisor_socket` steht dort `null`: Der Kern weiß dann nicht, welche Module laufen.
- **Rollen:** die Definitionen mit `id`, `name`, `builtin` und den Rechten, nie die Zuweisungen an Konten.
- **Vereinsstruktur** (seit Format 2): die Abteilungen mit `key`, `name`, `parent` (Schlüssel der Abteilung darüber, `""` oben) und ihren Beitragsarten (`key`, `name`), die Gruppen mit `key`, `name`, `kind` (`manual` oder `rule`), der Regel (`rule`, je Zeile `department`, `subtree`, `fee_type` als Schlüssel; leer bei Gruppen von Hand) und den IDs der Rollen, die an die Gruppe gebunden sind (`roles`). Alles steht mit Schlüsseln da, nie mit internen IDs; wer in einer Abteilung oder Gruppe ist, steht nicht darin ([Vereinsstruktur](konzept-vereinsstruktur.md), E7).

Nicht enthalten sind Schlüssel, Token, Passwörter, Zugangsdaten der Module, Mitglieder, Konten, Rollenzuweisungen, Zugehörigkeiten zu Abteilungen und Mitglieder von Gruppen, also keine personenbezogenen Daten. Weitere Einstellungen aus der Datenbank (Verein, KI-Anbieter, externe Anmeldung, OIDC-Clients, Adressen der Module) gehören noch nicht dazu.

Neue Konfigurationsschlüssel muss der Kern bewusst aufnehmen oder weglassen: Die Liste steht in `core/cmd/vos-core/stand_wiring.go` (`standConfigKeys`), und ein Test schlägt fehl, solange ein Schlüssel dort fehlt. Aufgenommen wird nur, was weder geheim noch personenbezogen ist.

## Format

```json
{
  "format": "vereinos-stand/2",
  "core": {
    "version": "2026.11.1",
    "schema": 44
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
  ],
  "departments": [
    {
      "key": "fussball",
      "name": "Fußball",
      "parent": "",
      "fee_types": [
        {
          "key": "jugend",
          "name": "Jugend"
        }
      ]
    }
  ],
  "groups": [
    {
      "key": "jugend",
      "name": "Jugend",
      "kind": "rule",
      "rule": [
        {
          "department": "fussball",
          "subtree": false,
          "fee_type": "jugend"
        }
      ],
      "roles": [
        "trainer"
      ]
    }
  ]
}
```

(Gekürzt: `config` enthält alle Schlüssel der Positivliste.)

Die Datei ist deterministisch: Module und Rollen nach `id` sortiert, Abteilungen, Beitragsarten und Gruppen nach `key`, Regelzeilen nach Abteilung, Beitragsart und `subtree`, Rechte und gebundene Rollen sortiert, Schlüssel der Konfiguration sortiert, zwei Leerzeichen Einrückung, Zeilenumbruch am Ende. Sie enthält keinen Zeitstempel und keinen Rechnernamen; gleicher Zustand ergibt dieselben Bytes. Beim Lesen (`vos stand diff`, `vos stand plan`, der Kern bei Plan und Transport) lehnt `vos` Dateien ab, die ein anderes `format` haben, unbekannte Felder enthalten, größer als 1 MiB sind, eine ID doppelt oder ungültig enthalten oder nach dem JSON-Objekt weitergehen (Exit-Code 2); die Meldung nennt den ungültigen Schlüssel oder die ungültige ID.

Für die Vereinsstruktur gelten beim Lesen dieselben Regeln wie im Kern (Migrationen 0040, 0043, 0044): Schlüssel `^[a-z0-9-]{1,64}$`, keiner doppelt (Beitragsarten je Abteilung), `parent` nur ein Schlüssel der Datei, kein Zyklus, höchstens 200 Abteilungen und 5 Ebenen, höchstens 20 Beitragsarten je Abteilung, höchstens 200 Gruppen, `kind` nur `manual` (ohne Regel) oder `rule` (1 bis 20 Zeilen), jede Regelzeile nennt eine Abteilung der Datei und gegebenenfalls eine Beitragsart dieser Abteilung, nie eine Beitragsart zusammen mit `subtree`, keine Zeile doppelt, höchstens 10 gebundene Rollen je Gruppe mit gültigen, nicht doppelten IDs. Namen prüft erst der Kern beim Anwenden.

Eine Datei im alten Format `vereinos-stand/1` liest `vos` (und der Kern) weiter: Sie hat keine Vereinsstruktur, also keine Struktur-Schritte. Ein neues Feld in Format 1 wäre keine Hilfe gewesen, denn ein älteres `vos` lehnt unbekannte Felder ohnehin ab; geschrieben wird immer Format 2.

Steuer- und Formatzeichen ab U+007F (Unicode-Kategorien Cc und Cf, etwa C1-Steuerzeichen wie U+009B, `DEL` und Bidi-Zeichen wie U+202E) stehen in der Datei und in der Ausgabe von `vos stand diff` immer als `\uXXXX`. `encoding/json` maskiert nur U+0000 bis U+001F; ohne diesen Schritt könnte ein Rollenname aus einer fremden Datei im Terminal Zeilen ausblenden oder umdrehen und so eine Rechteerweiterung verbergen.

## Stand abrufen

```sh
vos login --url https://test.verein.example
vos stand show --out test.json
```

`vos stand show` braucht die Rechte `core.system.read`, `core.roles.read` **und** `core.groups.read` (der Stand enthält alle Rollen-Definitionen und die Gruppen mit ihren gebundenen Rollen, die `core.system.read` allein nicht zeigt) und dieselbe Anmeldung wie `vos members`. Ohne `--out` geht der Stand nach stdout. `--out` legt die Datei neu an (Rechte `0600`) und überschreibt nie; eine vorhandene Datei ergibt Exit-Code 1, ohne den Kern zu fragen. Fehlt ein Recht, nennt die Meldung (Exit-Code 1) die fehlenden Rechte aus der `403`-Antwort des Kerns, also etwa `core.groups.read`, `core.roles.read` und `core.system.read`.

Die API dahinter ist `GET /api/v1/stand`: ohne Anmeldung `401`, ohne eines der drei Rechte `403` mit allen fehlenden in `rights` ([Antwort bei fehlendem Recht](rollen.md#antwort-bei-fehlendem-recht)), sonst `200` mit `application/json` und `Cache-Control: no-store`. Ist `supervisor_socket` gesetzt und der Supervisor antwortet nicht (oder nicht wie erwartet), antwortet der Kern `503 {"error": "supervisor_unavailable"}`: Ein Stand ohne Module sähe aus, als liefe keines. Die API ändert nichts, und der Kern loggt den Inhalt nicht.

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

Pfade sind `core.version`, `core.schema`, `config.<schlüssel>`, `modules.<id>` (ganzes Modul nur auf einer Seite), `modules.<id>.version`, `modules.<id>.digest`, `roles.<id>` (ganze Rolle nur auf einer Seite), `roles.<id>.name`, `roles.<id>.builtin`, `roles.<id>.rights` (je hinzugekommenem oder weggefallenem Recht eine Zeile), `departments.<key>` (ganze Abteilung nur auf einer Seite), `departments.<key>.name`, `departments.<key>.parent`, `departments.<key>.fee_types.<key>` und `….fee_types.<key>.name`, `groups.<key>` (ganze Gruppe nur auf einer Seite), `groups.<key>.name`, `groups.<key>.kind`, `groups.<key>.rule` (die ganze Regel als ein Wert) und `groups.<key>.roles` (je gebundener oder nicht mehr gebundener Rolle eine Zeile). Hat nur eine Seite einen Supervisor, steht zusätzlich `~ modules: [...] -> null` (oder umgekehrt) da.

Exit-Code wie bei `diff`: `0` gleich (Ausgabe „no differences“), `1` verschieden, `2` falscher Aufruf oder ungültige Datei.

## Transport planen

**Transport** heißt: Die Produktion kommt auf die Programm-Versionen der Test-Installation, also auf dieselbe Version des Kern-Pakets und dieselben Modul-Versionen, und auf dieselben **eigenen Rollen** (Definitionen, nicht Zuweisungen). Modul-Versionen kommen nur aus dem [Katalog](supervisor-schnittstelle.md#katalog) des installierten Pakets, festgelegt auf Digests; gleiche Paketversion heißt gleicher Katalog. Eigene Rollen, die nur im Ziel stehen, legt der Transport an; bei eigenen Rollen auf beiden Seiten gleicht er Name und Rechte an. Rollen nur in der Produktion löscht er nie, eingebaute Rollen (`admin`) ändert er nie, und wer welche Rolle hat, bleibt, wie es ist. Von der Konfiguration kommen nur zwei Schlüssel mit, die weder geheim noch an die Installation gebunden sind (Positivliste `TransportableConfig`, Entscheidung 2026-11-11), und zwar als **Handschritt** `config_set`: `member_retention_years` (0–10) und `inbox_quota_mb` (1–1048576). Den Befehl dazu führt die Administration mit `sudo` aus, denn der Kern schreibt seine Konfigurationsdatei nie selbst (`ProtectSystem=strict`) und liest sie nur beim Start. Alle anderen Schlüssel sind Instanz-Werte (etwa `public_url`, `tls`, `log_level`) und erscheinen nur als Hinweis.

`vos stand plan` macht aus dem Stand der Test-Installation (Ziel) und dem der Produktion (Ist) einen Plan. Es arbeitet offline wie `vos stand diff`, ohne Anmeldung und ohne `--url`, liest dieselben Dateien mit derselben Prüfung und ändert nichts. Es ist ein Trockenlauf; die Modul-Updates eines Plans spielt `vos stand apply` ein (siehe [Transport anwenden](#transport-anwenden)).

```sh
vos stand plan test.json prod.json
```

```text
test.json -> prod.json
1. backup: back up the core and all modules
   sudo -u vereinos vos-core backup create
   sudo -u vereinos-supervisor vos-supervisor backup create --all
2. core_update: core 2026.10.3 -> 2026.11.1, with vos stand apply (rollback included) or by hand:
   1) download vereinos_2026.11.1_ARCH.deb (ARCH: amd64 or arm64), SHA256SUMS and SHA256SUMS.sig
   2) check them with ssh-keygen -Y verify and sha256sum -c
   3) install the package; it brings the module catalog:
   sudo apt-get install ./vereinos_2026.11.1_ARCH.deb
3. config_set: member_retention_years 3 -> 2, by hand; the core reads the file only at start
   sudo -u vereinos vos-core backup create &&
   sudo vos-core config set member_retention_years 2 &&
   sudo systemctl restart vos-core
   warning: after the restart the core at once erases members whose shorter period has ended
   warning: back up the core first with sudo -u vereinos vos-core backup create
4. module_update: imkerei 2026.10.0 -> 2026.11.0
   sudo -u vereinos-supervisor vos-supervisor update imkerei
5. module_install: chat 2026.11.0
   sudo -u vereinos-supervisor vos-supervisor install --catalog-id chat
6. role_create: jugend: name "Jugendwart"; rights +core.members.read
   no command by hand: vos stand apply TARGET.json, confirmed in the browser
7. role_update: kasse: name "Kasse" -> "Kassenwart"; rights -kasse.bookings.write +kasse.bookings.read
   no command by hand: vos stand apply TARGET.json, confirmed in the browser
8. verify: the new plan says "nothing to transport"; vos-supervisor list shows all modules running
   vos stand show --out NEW.json
   vos stand plan TARGET.json NEW.json
   sudo -u vereinos-supervisor vos-supervisor list
note: config.log_level: instance value; not transported
note: modules.kasse: only in the current stand; a transport never removes modules
note: roles.vorstand: only in the current stand; a transport never deletes roles
```

Die Schritte stehen immer in dieser Reihenfolge, unter jedem die Befehle aus [Backup](backup.md) und [Supervisor](supervisor.md):

| Schritt | Wann | Rückweg |
| --- | --- | --- |
| `backup` | sobald es einen Schritt für Kern, Konfiguration oder Module gibt: Kern und alle Module mit eigener Datenbank. Ein Plan nur mit Rollen-Schritten hat kein `backup` | – |
| `core_update` | Kern-Version im Ziel neuer; vor den Modulen, denn erst das Paket bringt den Katalog mit den neuen Modul-Versionen. `vos stand apply` erledigt den Schritt samt automatischem Rückweg ([Kern-Update](#kern-update)); von Hand: das signierte Paket der Ziel-Version laden und prüfen wie unter [Update](installation.md#update) (`ssh-keygen -Y verify`, `sha256sum -c`), dann `sudo apt-get install ./vereinos_<version>_ARCH.deb`. Die Architektur (`amd64` oder `arm64`) kennt der Stand nicht, darum steht im Befehl `ARCH` | automatisch: altes Paket und Kopie von `core.db` ([Kern-Update](#kern-update)); von Hand: Kern-Backup aus Schritt 1 ([Backup](backup.md)) und das alte Paket |
| `config_set` | je Schlüssel der Positivliste mit anderem Wert im Ziel, nach Schlüssel sortiert: `alt -> neu`, darunter `sudo vos-core config set <schlüssel> <wert>` und `sudo systemctl restart vos-core` (die Unit des Pakets heißt `vos-core.service`). Nach dem Kern-Update und vor den Modulen; wie Kern und Module löst er das `backup` aus. Ist `member_retention_years` im Ziel kleiner, steht davor als erster Befehl `sudo -u vereinos vos-core backup create`, denn der Kern lehnt einen Plan mit `config_set` ab (`config_by_hand`) und führt dessen `backup` nie aus, und `vos stand apply` sichert ohnehin nur die Module. Der Befehl bricht ohne Schlüssel für Backups mit Fehler ab; `systemctl start vos-core-backup` dagegen überspringt den Lauf dann still. Danach folgen zwei Zeilen `warning: …`: Nach dem Neustart löscht der Kern sofort alle Mitglieder, deren kürzere Frist abgelaufen ist (bei `0` alle Ausgetretenen, die Zeile sagt das), und zuerst ist der Kern zu sichern ([Mitglieder](mitglieder.md#löschfrist)). Alle Befehle eines `config_set` bilden eine Kette mit `&&` am Zeilenende: Eingefügt laufen sie als ein Befehl und brechen beim ersten Fehler ab, also kein `config set` und kein Neustart nach einem gescheiterten Backup, und `sudo` liest keine eingefügte Zeile als Passwort. Oberfläche und „Befehle kopieren“ nehmen dieselben Befehle. Wirkt eine Umgebungsvariable `VOS_*` auf den Schlüssel, warnt `vos-core config set` selbst | der alte Wert aus der Zeile mit `alt -> neu`, mit demselben Befehl und Neustart; gelöschte Mitglieder nur aus dem Kern-Backup des ersten Befehls dieses Schritts |
| `module_update` | je Modul in beiden Ständen mit neuerer Version im Ziel, nach ID sortiert | `vos-supervisor update` rollt bei einem Fehler selbst zurück, mit Datenbank samt den Daten aus dem Schnappschuss von vor dem Update; nur ohne brauchbaren Schnappschuss bleibt das Modul in „Restore ausstehend“ (`restore_pending`) bis zum Restore des Vorher-Backups ([Update](supervisor.md#update)) |
| `module_install` | je Modul nur im Ziel, nach ID sortiert | von Hand `vos-supervisor remove <id>`; der Plan selbst gibt nie `remove` aus |
| `role_create` | je eigene Rolle (`builtin: false`) nur im Ziel, nach ID sortiert: Name und alle Rechte (`+recht`). Kein Befehl von Hand: `vos stand apply` wendet Rollen-Schritte an | die Rolle unter **Verwaltung → Rollen** löschen; das Prüfprotokoll (`role.create`, `role.right_grant`) nennt, was dazukam |
| `role_update` | je eigene Rolle auf beiden Seiten mit anderem Namen oder anderen Rechten, nach ID sortiert: der neue Name (`name "alt" -> "neu"`) und die Rechte, die wegfallen (`-recht`, zuerst) und dazukommen (`+recht`) | Name und Rechte unter **Verwaltung → Rollen** zurücksetzen; das Prüfprotokoll nennt jedes Recht, das dazukam oder wegfiel (`role.right_grant`, `role.right_revoke`), den alten Namen nicht (`role.rename` ohne Namen) |
| `verify` | zuletzt drei Befehle: den Stand der Produktion in eine neue Datei holen, `vos stand plan` mit dieser Datei als Ist erneut aufrufen (er muss „nothing to transport“ melden), und `vos-supervisor list` muss alle Module als `running` zeigen. Die Dateinamen sind feste Platzhalter (`NEW.json`, `TARGET.json`), nie die Pfade aus dem Aufruf: Die Administration ersetzt sie selbst | – |

Module, die nur in der Produktion stehen, entfernt ein Transport nie; dafür gibt es nur einen Hinweis (`note:`), nie einen `remove`-Befehl. Hinweise ohne Schritt, je mit dem Pfad wie bei `diff`, aber ohne Werte:

| Hinweis | Bedeutung |
| --- | --- |
| `only_current` | ein Modul steht nur in der Produktion; ein Transport entfernt nie Module |
| `config` | ein Schlüssel außerhalb der Positivliste ist anders (`instance value; not transported`): ein Wert dieser Installation, den ein Transport nie überträgt, auch nicht `log_level` |
| `retention_shorter` | `config.member_retention_years` wird kürzer; erscheint als zwei Zeilen `warning:` unter dem Schritt `config_set` (ohne Schritt, etwa wenn ein Hindernis den Plan aufhält, als eigene Zeilen); die zweite nennt das Kern-Backup. Der Hinweis nennt keinen Wert |
| `role_only_current` | eine Rolle steht nur in der Produktion; ein Transport löscht nie Rollen |
| `role_builtin` | eine eingebaute Rolle (auch `admin`) ist anders, oder eine Rolle ist auf einer Seite eingebaut und auf der anderen nicht; eingebaute Rollen kommen mit der Version des Kerns |

### Vereinsstruktur im Plan

> **Anwenden mit Bestätigung je Schritt.** Struktur-Schritte (Abteilungen, Beitragsarten, Gruppen, Verbindungen von Rollen mit Gruppen) wendet ein Transport an, wenn die freigebende Person jeden Schritt mit Reichweite mit der Zahl vom Server bestätigt: auf der Seite *Verwaltung → Transport* oder bei `vos stand apply` im Browser neben dem Web-Terminal. Siehe [Vereinsstruktur anwenden](#vereinsstruktur-anwenden) und die Hilfe [Vereinsstruktur transportieren](hilfe/de/transport-struktur.md).

Nach den Rollen-Schritten plant `vos stand plan` die **Rollen, Gruppen und ihre Bindungen** der Vereinsstruktur (also das, was bestimmt, wer welche Rechte bekommt) nach SAP-Muster: Customizing statt Stammdaten, Abgleich **nur über `key`**, nie über Namen oder interne IDs. Gleicher Name mit anderem Schlüssel ist ein neuer Eintrag, gleicher Schlüssel mit anderem Namen ein `*_update`. Abteilungen und Beitragsarten plant es nur mit `--with-departments` (beim Kern `"with_departments": true`), denn viele Vereine pflegen den Baum direkt in der Produktion; Gruppen und Bindungen plant es immer. Ein Transport **löscht nie** etwas, verschiebt keine Abteilung, ändert nie die Art einer Gruppe und entfernt keine Bindung; Personen (Mitglieder, Konten, Zugehörigkeiten, Mitglieder von Gruppen von Hand, direkte Rollenzuweisungen, Einladungen) transportiert er nie.

| Schritt | Wann |
| --- | --- |
| `department_create` | nur mit `--with-departments`: Abteilung nur im Ziel, Eltern zuerst (nach Tiefe, dann Schlüssel); `name "…"; at the top` oder `below <schlüssel>` |
| `department_update` | nur mit `--with-departments`: Abteilung auf beiden Seiten mit anderem Namen (nur der Name) |
| `fee_type_create` | nur mit `--with-departments`: Beitragsart nur im Ziel, als `<abteilung>/<beitragsart>` |
| `fee_type_update` | nur mit `--with-departments`: Beitragsart mit anderem Namen (nur der Name) |
| `group_create` | Gruppe nur im Ziel, mit Art, Name und Regel |
| `group_update` | Gruppe auf beiden Seiten mit anderem Namen und/oder anderer Regel; die Regel kommt immer ganz |
| `role_group_bind` | Rolle im Ziel an die Gruppe gebunden, in der Produktion nicht; die Rolle gibt es in der Produktion oder der Plan legt sie an |

Es gibt keinen Befehl von Hand; Namen stehen nur als JSON-Zeichenkette in der Zeile, nie in einem Befehl. Unter jedem Struktur-Schritt steht stattdessen `not by vos stand apply yet (docs/stand.md): by hand in Administration → Structure` (bei `role_group_bind`: `Administration → Roles, section Groups`). Bindet ein `role_group_bind` eine Rolle mit sensiblem Recht (`core.roles.write`, `core.accounts.*`, wie die Rolle nach dem Plan ist), folgt `warning: everyone in group <key> gets the sensitive <recht>`; dieselbe Zeile zeigt `vos stand apply`. Dazu kommen Hinweise ohne Schritt; die Zeile nennt jeweils, was zu tun ist:

| Hinweis | Pfad | Bedeutung |
| --- | --- | --- |
| `department_moved` | `departments.<key>.parent` | die Abteilung hängt im Ziel woanders; verschieben geht nur von Hand (nur mit `--with-departments`) |
| `group_kind_differs` | `groups.<key>.kind` | die Gruppe hat im Ziel eine andere Art; die Art ändert sich nie, Gruppe und ihre Bindungen werden übersprungen |
| `key_missing` | `groups.<key>.rule.<abteilung>` oder `groups.<key>.rule.<abteilung>.<beitragsart>` | eine Regelzeile nennt eine Abteilung oder Beitragsart, die es in der Produktion nicht gibt und die der Plan nicht anlegt (ohne `--with-departments` also jede neue); ein Hinweis je fehlendem Schlüssel, der am Ende des Pfads steht. Die Zeile empfiehlt `--with-departments` oder das Anlegen unter *Verwaltung → Struktur*. Mit `--with-departments` kommt der Hinweis nicht vor, weil jede Regelzeile der Datei auf einen Schlüssel der Datei zeigt; die Zeile sagt dann, dass die Regel im Test zu korrigieren ist. Gruppe und Bindungen werden übersprungen, der Rest des Plans bleibt anwendbar |
| `binding_only_current` | `groups.<key>.roles.<rolle>` | die Bindung gibt es nur in der Produktion; sie bleibt. Soll sie weg: unter *Verwaltung → Rollen* trennen |
| `binding_admin` | `groups.<key>.roles.<rolle>` | `admin` oder eine eingebaute Rolle an einer Gruppe: übersprungen. `admin` kommt nie über eine Gruppe; das prüft zusätzlich der Trigger aus Migration 0044. Ist es gewollt, die Rolle den Konten unter *Verwaltung → Rollen* direkt geben |
| `binding_role_missing` | `groups.<key>.roles.<rolle>` | die Rolle gibt es weder in der Produktion noch in der Datei: übersprungen. Die Rolle im Test anlegen und den Stand neu holen |

Offline kennt `vos stand plan` keine Personen und nennt darum keine Reichweite; die nennt erst der Kern (siehe [Vereinsstruktur anwenden](#vereinsstruktur-anwenden)). Hat der Plan ein `role_group_bind` oder ein `group_update` mit neuer Regel, sagt das die letzte Zeile: `note: only the core knows how many people the bindings and rules above affect; vos stand apply shows it`.

**Hindernisse:** Manches lässt sich nicht als Plan transportieren. Dann gibt `vos stand plan` keine Schritte aus, sondern je Grund eine Zeile `blocked: <grund>: <kern oder modul>: …`, danach die Hinweise:

| Grund | Bedeutung |
| --- | --- |
| `downgrade` | Kern- oder Modul-Version im Ziel ist älter als in der Produktion; eine Rückstufung macht der Transport nicht |
| `digest_differs` | gleiche Modul-Version, aber beide Stände kennen den Digest des Images, und er ist verschieden |
| `schema_differs` | gleiche Kern-Version, aber anderes Schema der Datenbank |
| `not_a_release` | eine Version ist keine Kalenderversion `YYYY.M.N` (Jahr, Monat 1–12, Nummer, ohne führende Nullen), etwa ein Entwicklungsstand `dev+abc` |
| `modules_unknown` | ein Stand hat `"modules": null`; sein Kern lief ohne Supervisor und kennt die Module nicht |
| `invalid_config_value` | ein Schlüssel der Positivliste unterscheidet sich, aber ein Wert ist keine ganze Zahl im Bereich, ohne Vorzeichen und ohne führende Null (`"abc"`, `"011"`, `"11"` Jahre, `"0"` MB, `"2; rm -rf /"`), oder er fehlt auf einer Seite. Die Zeile nennt den Schlüssel und die Seite (`target` oder `current`), nie den Wert |
| `invalid_id` | eine Modul- oder Rollen-ID, ein Konfigurationsschlüssel oder die Vereinsstruktur ist ungültig (kommt aus gelesenen Dateien nicht vor, weil `vos` sie schon beim Lesen ablehnt), ein Recht eines Rollen-Schritts sieht nicht wie ein Recht aus (`bereich.wort`, Kleinbuchstaben), oder die ID einer neuen Rolle ist keine, die der Kern annimmt (2–32 Zeichen, Buchstabe zuerst, nicht `rights`) |

Exit-Codes wie bei `terraform plan -detailed-exitcode`, damit ein Skript sie auswerten kann: `0` nichts zu transportieren („nothing to transport“, auch wenn es Hinweise gibt), `1` Plan mit Schritten, `2` falscher Aufruf oder ungültige Datei, `3` Hindernisse.

Die Ausgabe ist zum Kopieren gedacht. Darum stehen in Befehlen nur Modul-IDs, die das Muster für IDs erfüllen, Versionen, die `vos` als `YYYY.M.N` gelesen hat, und feste Platzhalter. Eine Version mit anderen Zeichen (`2026.11.0; rm -rf /`) ist `not_a_release` und erscheint gar nicht. Werte der Konfiguration erscheinen nur von den Schlüsseln der Positivliste und nur als Zahl, die `vos` geprüft hat (ganze Zahl im Bereich, ohne Vorzeichen und führende Null); ein anderer Wert (`2; rm -rf /`) ist `invalid_config_value` und erscheint nicht. Von allen anderen Schlüsseln stehen nur die Pfade da. Rollennamen stehen nur in der Beschreibung eines Rollen-Schritts, immer als JSON-Zeichenkette mit derselben Maskierung wie bei `diff` (Steuer- und Formatzeichen als `\uXXXX`, etwa `"Kasse\u202e"`), und nie in einer Befehlszeile; für Rollen-Schritte gibt es keinen Befehl von Hand, nur den Verweis auf `vos stand apply`. Nur die Kopfzeile nennt die beiden Dateinamen so, wie sie übergeben wurden; in keinem Befehl steht ein Pfad aus dem Aufruf.

## Transport anwenden

`vos stand apply` spielt die **Modul-Updates** und **Rollen-Schritte** eines Plans in die Produktion ein, ohne dass jemand auf dem Server `vos-supervisor update` aufruft oder Rollen von Hand nachbaut. Der Kern rechnet den Plan selbst gegen seinen eigenen Stand; vom Aufruf kommt nur das Ziel. Freigeben darf ihn, wer das Recht `core.transport.apply` hat ([Rollen](rollen.md); die Rolle `admin` hat es), und zwar mit frischer Bestätigung im Browser. Rollen-Schritte laufen zusätzlich durch die [Regeln gegen Rechteausweitung](rollen.md#transport): Über einen Transport bekommt niemand mehr Rechte, als die freigebende Person selbst vergeben dürfte.

```sh
vos login --url https://test.verein.example
vos stand show --out test.json
vos login --url https://verein.example      # im Web-Terminal der Produktion schon angemeldet
vos stand apply test.json
```

```text
test.json -> production (plan of the core)
1. backup: the supervisor backs up every module first
2. module_update: imkerei 2026.10.0 -> 2026.11.0
3. role_update: kasse: name -> "Kassenwart"; rights -kasse.bookings.write +kasse.bookings.read (2 accounts hold this role; they lose the rights marked - unless another role gives them)
4. verify: the core plans again with its new stand; the plan must be empty
note: config.log_level: instance value; not transported
Please confirm the plan in the browser next to the terminal (until 14:32 UTC) …
Released; the role steps are applied, the supervisor backs up every module, then updates them one after the other …
imkerei 2026.10.0 -> 2026.11.0: updated
Transport done.
verified: production has the versions and roles of the target
```

Ein Plan nur mit Rollen-Schritten endet nach der Bestätigung mit „Role steps applied.“ und der Prüfung; einen Auftrag des Supervisors gibt es dann nicht.

Ein Plan mit `config_set` endet ohne Freigabe (Exit-Code 3):

```text
test.json -> production (plan of the core)
1. backup: the supervisor backs up every module first
2. config_set: member_retention_years 3 -> 2, by hand; the core reads the file only at start
   sudo -u vereinos vos-core backup create &&
   sudo vos-core config set member_retention_years 2 &&
   sudo systemctl restart vos-core
   warning: after the restart the core at once erases members whose shorter period has ended
   warning: back up the core first with sudo -u vereinos vos-core backup create
3. module_update: imkerei 2026.10.0 -> 2026.11.0
4. verify: the core plans again with its new stand; the plan must be empty
note: config.log_level: instance value; not transported
refused: the plan changes settings of the configuration file; the core never writes it and reads it only at start.
Run the commands of the config_set steps on the server, then run vos stand apply again.
```

**In der Oberfläche:** Dasselbe geht ohne Kommandozeile unter **Verwaltung → Transport** (`/verwaltung/transport`, Kachel „Transport“ mit dem Untertitel „System“, nur mit `core.transport.apply`; Hilfe: [Transport](hilfe/de/transport.md)). Ein Assistent in vier Schritten:

1. *Ziel-Stand:* Datei wählen (`.json`, höchstens 1 MiB; eine größere oder eine, die kein JSON-Objekt ist, lehnt die Seite ab, ohne den Kern zu fragen). Wer `core.system.read` und `core.roles.read` hat, lädt darunter den Stand der eigenen Installation herunter (`GET /api/v1/stand`, Datei `stand-<host>.json`, eingerückt wie `vos stand show`, Steuer- und Formatzeichen ab U+007F als `\uXXXX`); so kommt die Datei der Test-Installation ohne CLI zustande.
2. *Plan:* `POST /api/v1/transport/plan` mit dem Inhalt der Datei; die Seite zeigt „Modul: von → nach“ mit dem Hinweis auf das Backup aller Module, einen Abschnitt „Rollen“ (neue und geänderte Rollen, je mit den Rechten, die dazukommen, und getrennt davon in Warnfarbe den Rechten, die wegfallen, samt „Konten mit dieser Rolle verlieren diese Rechte, wenn keine andere Rolle sie gibt (N Konten)“; Namen mit Steuer- und Formatzeichen als `\uXXXX`), bei einem Schritt `core_update` den Abschnitt „Kern-Update“ (siehe unten, [Kern-Update in der Oberfläche](#kern-update-in-der-oberfläche)), einen Abschnitt „Konfiguration (von Hand)“ (je Schritt Schlüssel, „alt → neu“ und die Befehle als Codeblock mit „Befehle kopieren“; eine kürzere Frist als Warnung in Warnfarbe, die das Kern-Backup nennt, das dann als erster Befehl im Codeblock und im kopierten Text steht), Hindernisse und Hinweise (nur Pfade) mit einem Text je Code. Bei einer Ablehnung (auch mehr als 32 Updates, die der Kern erst bei `apply` ablehnt) gibt es kein Weiter; `install_by_hand` und `unknown_right` verlinken **Verwaltung → Module**, `config_by_hand` die Hilfe ([Konfiguration von Hand](hilfe/de/transport.md#konfiguration)), `nothing_to_transport` ist eine Erfolgsmeldung.
3. *Freigeben:* „Transport starten“ schickt `apply` mit der `plan_id` des angezeigten Plans; ohne frische Sitzung (`403 reauth_required`) fragt die Seite nach Passkey oder TOTP-Code und wiederholt `apply` genau einmal. `409 plan_changed` führt mit dem neu berechneten Plan und einer Meldung zurück zu Schritt 2, ebenso eine Antwort mit `roles_applied: true` (Rollen angepasst, Auftrag nicht gestartet; der neue Plan hat nur noch die Module); `409 busy`, `403 roles_forbidden`, `503 supervisor_off`/`supervisor_unavailable` und Ablehnungen stehen als Meldung im Schritt.
4. *Fortschritt:* „Rollen angepasst“ als eigener Schritt, dann alle 2 Sekunden `GET /api/v1/modules/jobs`, je Modul `pending`, `running`, `succeeded`, `failed` (mit Text zum Code, bei `restore_pending` mit Link auf die Hilfe der Module) oder `skipped`; eine Live-Region sagt nur Zustandswechsel an. Nach Erfolg (bei einem Plan nur mit Rollen sofort) fragt die Seite den Plan mit derselben Datei erneut ab: leer heißt „Transport bestätigt“, sonst „Nicht bestätigt“ mit dem Rest-Plan.

Läuft beim Öffnen der Seite schon ein Transport, zeigt sie direkt Schritt 4 (ohne die Bestätigung am Ende, wenn die Datei nicht mehr da ist). „Später“ legt Datei und Schritt nur in `sessionStorage` dieses Browser-Tabs ab („Mit der gewählten Datei weitermachen“ rechnet den Plan immer neu); „Jetzt nicht“ und der Start des Transports löschen beides. Der Kern speichert davon nichts, und es gibt keine Karte auf dem Schreibtisch. Ein laufendes oder noch nicht bestätigtes Kern-Update öffnet die Seite direkt in Schritt 4 (siehe unten). *Verwaltung → Module* überspringt Aufträge `transport` in seiner Liste.

**Ablauf:**

1. `vos` liest die Datei wie `vos stand plan` (Exit-Code 2 bei einer ungültigen Datei) und schickt sie an `POST /api/v1/transport/plan`. Der Kern rechnet `stand.Plan(Ziel, eigener Stand)` und antwortet mit `steps`, `blockers`, `notes`, `applicable`, `refusal` und `plan_id`, dem SHA-256 über die Schritte (Art, Modul, von, nach, Rolle, Name, Rechte dazu und weg, Schlüssel). Jeder Schritt hat `kind`, `module`, `from`, `to`, `role`, `name`, `add`, `remove` und `key` (der Schlüssel eines `config_set`, sonst leer); ein `role_update` mit `remove` hat zusätzlich `holders`, die Zahl der Kennungen mit dieser Rolle in der Produktion – nur die Zahl, keine Konten. Dieser Aufruf ändert nichts.
2. Kann der Kern den Plan nicht anwenden, nennt `vos` den Grund und den nächsten Schritt und endet mit Exit-Code 3 (siehe unten). Ist nichts zu tun, endet es mit 0.
3. Sonst schickt `vos` `POST /api/v1/transport/apply` mit `{"stand": …, "plan_id": …}`. Der Kern rechnet den Plan erneut; weicht die `plan_id` ab, weil sich der Stand der Produktion inzwischen geändert hat, antwortet er `409 plan_changed`, und nichts startet. Im Web-Terminal startet er nichts, sondern öffnet im Browser daneben die Bestätigung mit den Rollen-Schritten (wie im Assistenten, mit `holders`), der Liste „Modul X: von → nach“ und dem Hinweis, dass vorher alle Module gesichert werden. Erst „Bestätigen“ mit frischer Anmeldung wendet den Plan an; auch dabei rechnet der Kern den Plan noch einmal und vergleicht die `plan_id`. Aus einem Browser mit frischer Sitzung wendet `apply` ihn direkt an, ohne frische Sitzung kommt `403 reauth_required`.
4. Hat der Plan Modul-Updates, fragt der Kern zuerst den Supervisor: Antwortet er nicht, kommt `503 supervisor_unavailable`, läuft schon ein Auftrag, `409 busy` – beides, ohne etwas zu ändern. Ein Plan nur mit Rollen braucht keinen Supervisor.
5. Der Kern schreibt `transport.apply` ins Prüfprotokoll und wendet dann **alle Rollen-Schritte in einer Transaktion** an (`roles.Service.ApplyDefinitions`): dieselben Prüfungen wie beim Anlegen, Umbenennen und Ändern der Rechte unter *Verwaltung → Rollen* (Rechte aus dem Katalog, Regeln gegen Rechteausweitung mit der freigebenden Person als Handelnder, keine eingebaute Rolle) und dieselben Einträge `role.*` im Prüfprotokoll. Ist ein Schritt unzulässig, ändert sich keine Rolle: `403 roles_forbidden` (Rechteausweitung), `409 plan_changed` (eine Rolle wurde seit dem Plan angelegt, gelöscht, geändert oder ist jetzt eingebaut), `409 unknown_right` (ein Recht hat den Katalog inzwischen verlassen). Zuweisungen von Rollen an Konten fasst der Transport nie an; die Rolle `admin` und die Sicht `effective_admins` bleiben unverändert.
6. Ein Plan nur mit Rollen ist damit fertig: Der Kern rechnet den Plan gegen seinen neuen Stand und antwortet `200 {"roles_applied": true, "verified": …}`. Mit Modul-Updates startet er danach den Auftrag (`202 {"job": …, "roles_applied": …}`). Scheitert der Start (`409 busy`, `503 supervisor_unavailable`), bleiben die Rollen angewandt; die Antwort sagt das mit `"roles_applied": true` (im Web-Terminal mit dem Code `roles_applied_only`), und ein neuer Plan enthält nur noch die Modul-Updates.
7. Der Supervisor arbeitet den Plan als **einen Auftrag** `transport` ab ([Supervisor](supervisor-schnittstelle.md#auftrag-transport)): erst prüft er alle Updates, ohne etwas zu ändern, dann sichert er alle Module (`backup create --all`), dann aktualisiert er ein Modul nach dem anderen wie `vos-supervisor update`, jeweils mit der Prüfung, dass das Modul danach läuft. Beim ersten Fehler bricht er ab.
8. `vos` verfolgt den Auftrag über `GET /api/v1/modules/jobs` und schreibt eine Zeile je Schritt. Danach fragt es den Plan noch einmal ab: Ist er leer, ist der Transport bestätigt („verified“). Dasselbe prüft der Kern selbst und schreibt es ins Prüfprotokoll.

**Ablehnungen** (Exit-Code 3, `409` mit diesem Code bei `apply`):

| Code | Bedeutung, nächster Schritt |
| --- | --- |
| `blocked` | der Plan hat Hindernisse wie bei `vos stand plan`; sie stehen in der Ausgabe |
| `core_update_required` | der Plan braucht ein Kern-Update. Das Paket des Kerns bringt den Katalog mit den Modul-Versionen mit; erst den Kern aktualisieren: `vos stand apply` fragt nach und löst das [Kern-Update](#kern-update) aus (Exit-Codes dann wie dort), oder von Hand ([Update](installation.md#update)); dann `vos stand apply` erneut für den Rest |
| `config_by_hand` | der Plan hat Schritte `config_set`. Der Kern schreibt `/etc/vereinos/core.json` nie selbst und startet sich nicht neu; darum wendet er nichts an, auch nicht die Module oder Rollen des Plans. `vos stand apply` gibt die Befehle der Schritte aus und endet mit „then run vos stand apply again“; in der Oberfläche steht der Abschnitt „Konfiguration (von Hand)“ mit den Befehlen. Nach Befehl und Neustart erneut planen. Braucht der Plan auch ein Kern-Update, heißt die Ablehnung `core_update_required` |
| `install_by_hand` | ein Modul ist neu. Eine Installation braucht die Zustimmung zu seinen Rechten und Anmeldedaten im Kern: unter **Verwaltung → Module** installieren, dann erneut |
| `unknown_right` | eine Rolle bekäme ein Recht, das nicht im Rechte-Katalog der Produktion steht, etwa weil das Modul dort fehlt oder älter ist. Erst das Modul aktualisieren (**Verwaltung → Module**), dann erneut |
| `missing_requirement` | erst beim Anwenden: eine Rolle der Datei hätte ein Recht ohne eine seiner [Voraussetzungen](rollen.md#rechtemodell), etwa „Mitglieder ändern“ ohne „Mitglieder lesen“. Kein Rollen-Schritt wird angewendet; die Rolle in der anderen Installation ergänzen, den Stand neu holen, dann erneut |
| `too_many_updates` | mehr als 32 Modul-Updates; einige von Hand mit `vos-supervisor update` einspielen, dann erneut |
| `too_many_roles` | mehr als 64 Rollen-Schritte; einige Rollen unter **Verwaltung → Rollen** von Hand anpassen, dann erneut |

Dazu kommen beim Anwenden einer Vereinsstruktur `confirmation_required`, `structure_conflict` und `structure_invalid` (siehe [Vereinsstruktur anwenden](#vereinsstruktur-anwenden)).

`nothing_to_transport` ist keine Ablehnung, sondern Exit-Code 0. Kern-Updates (die haben ihren eigenen Weg, [Kern-Update](#kern-update)), Kern-Backup, Installieren und Entfernen von Modulen, das Löschen von Rollen, Rollen-Zuweisungen, eingebaute Rollen und das Ändern der Konfiguration macht `apply` nicht.

**Rückweg:** Vor Rollen-Schritten sichert der Kern nichts. Welche Rolle angelegt wurde und welche Rechte jede Rolle bekam oder verlor, steht im Prüfprotokoll (`role.create`, `role.right_grant`, `role.right_revoke`, `role.rename` ohne Namen); zurück geht es von Hand unter **Verwaltung → Rollen**. Den vollständigen Vorher-Stand mit den alten Namen hält fest, wer vorher den Stand der Produktion herunterlädt (`vos stand show --out vorher.json`). Schlägt ein Update fehl, rollt der Supervisor dieses Modul selbst zurück wie bei `vos-supervisor update` ([Update](supervisor.md#update)), ein Modul mit eigener Datenbank samt den Daten aus dem Schnappschuss von vor dem Update; nur ohne brauchbaren Schnappschuss bleibt es bis zum Restore des Vorher-Backups in „Restore ausstehend“ (`restore_pending`). Die weiteren Schritte werden übersprungen (`skipped`), schon erfolgreiche Updates bleiben auf der neuen Version. Das Backup aller Module vom Anfang des Auftrags liegt im Backup-Verzeichnis der Module (verschlüsselt mit age, Standard-Aufbewahrung). Scheitert schon die Vorprüfung oder das Backup, ändert der Auftrag nichts.

**Exit-Codes:** `0` erfolgreich und bestätigt, oder nichts zu tun; `1` der Auftrag ist fehlgeschlagen, der Stand hat sich geändert (`plan_changed`) oder der Plan ist danach nicht leer; `2` falscher Aufruf oder ungültige Datei; `3` abgelehnt; `130` Strg-C. Nach der Freigabe beendet Strg-C nur das Warten: Der Auftrag läuft auf dem Server weiter, `vos-supervisor list` zeigt die Module.

**Prüfprotokoll:** `transport.apply` beim Start (Person, `plan_id`, Schritte `id von→nach` und `role id`, Anzahl `updates` und `roles`, Ziel-Kernversion, Weg `web` oder `terminal`), dazwischen die Einträge `role.*` des Rollendienstes mit der Person, und `transport.finished` mit Zustand, Code, Zuständen der Schritte, `roles_applied` und `verified` ([Prüfprotokoll](datenschutz/pruefprotokoll.md)). Ein Plan nur mit Rollen, eine abgelehnte Rollen-Änderung und ein Auftrag, der nicht startet, bekommen `transport.finished` sofort. Den Auftrag verfolgt ein Beobachter im Kern (alle 5 Sekunden, höchstens bis zum Zeitlimit des Auftrags und eine Minute). Endet der Kern vorher, fehlt `transport.finished`; das Ergebnis steht dann nur im Log des Supervisors.

**Datenschutz:** Stand-Dateien, Plan und Protokolleinträge enthalten nur IDs, Schlüssel, Kalenderversionen, Codes, die `plan_id`, Rollennamen, Namen von Abteilungen, Beitragsarten und Gruppen (nie im Log), Regeln, Rechte-IDs, die Zahl der Inhaber einer Rolle, die Reichweite (`reach`) als Zahl und bei `config_set` den Schlüssel mit zwei Zahlen, keine Konten und keine anderen personenbezogenen Daten. `member_retention_years` ist eine Löschfrist im Sinne von Art. 5 Abs. 1 lit. e DSGVO: Eine kürzere Frist löscht nach dem Neustart sofort und endgültig; der Plan warnt davor (`retention_shorter`) und setzt das Kern-Backup `sudo -u vereinos vos-core backup create` als ersten Befehl vor `config set`, verkettet mit `&&`, sodass ohne Backup nichts weiter läuft; nur aus diesem Backup kommen gelöschte Mitglieder zurück. Wer die Befehle ohne dieses Backup ausführt, hat keinen Rückweg. Kein Wert der Konfiguration steht in einem Log. Rollennamen stehen in keinem Log; die Protokolleinträge `transport.*` nennen nur Rollen-IDs. In den Supervisor gelangen nur geprüfte Modul-IDs und Kalenderversionen; Images kommen nur über den Katalog, festgelegt auf einen Digest.

### Vereinsstruktur anwenden

Abteilungen, Beitragsarten, Gruppen und Bindungen wendet der Kern zusammen mit den Rollen-Schritten in **einer** Transaktion an. Dafür rufen `roles`, `departments` und `groups` dieselben Dienstfunktionen in dieser Transaktion auf wie unter *Verwaltung* (`ApplyDefinitionsTx`, `CreateTx`/`UpdateTx` von Abteilungen, Beitragsarten und Gruppen, `BindGroupTx`), mit ihren Prüfungen und den Guards aus Teil 3 ([Rollen über Gruppen](rollen.md#rollen-über-gruppen)) und der freigebenden Person als Handelnder. Scheitert ein Schritt, auch der letzte, ändert sich nichts: keine Rolle, keine Struktur, kein Eintrag `role.*`, `department.*`, `fee_type.*` oder `group.*`.

**Reichweite.** Der Plan des Kerns nennt bei jedem `role_group_bind`, bei jedem `group_update` an einer Gruppe mit gebundenen Rollen und bei jedem `role_update`, der einer an eine Regelgruppe gebundenen Rolle ein sensibles Recht (`core.roles.write`, `core.accounts.*`) gibt, `reach`: die Zahl der aktiven regulären Konten, deren Mitglied ab heute an irgendeinem Tag in der Gruppe ist, wie beim Binden im Rollen-Editor, **nach allen Schritten davor** im selben Plan. Dazu kommt `confirm`, der Schlüssel der Bestätigung: `<rolle>@<gruppe>`, `group:<key>` oder `role:<id>`. `vos stand apply` zeigt das als `(affects N people; confirm …)`, bei 1 als `affects 1 person`, bei 0 als `affects nobody yet`. Der Kern rechnet `reach` in einer lesenden Transaktion (`BEGIN DEFERRED`, ohne Schreibsperre: Struktur und Reichweite kommen aus einem Schnappschuss, und kein Schreibzugriff wartet auf den Plan; je Gruppe rechnet er die Reichweite nur einmal) und schreibt dabei nichts: Abteilungen und Beitragsarten, die der Plan neu anlegt, haben noch keine Mitglieder, eine Regel zählt also mit ihren Zeilen auf bestehende. `reach` und `confirm` gehen in die `plan_id` ein; eine Zahl, eine interne ID oder eine Person kommt nie aus der Datei.

**Bestätigen.** `POST /api/v1/transport/apply` bekommt dazu

```json
{"stand": {…}, "plan_id": "…", "with_departments": true,
 "confirm_structure": true, "confirm_reach": {"trainer@jugend": 3, "group:aktive": 12}}
```

`confirm_structure` ist Pflicht, sobald der Plan einen Struktur-Schritt hat, `confirm_reach` je Schritt mit `reach` mit genau dieser Zahl. Fehlt eines oder stimmt eine Zahl nicht, antwortet der Kern `409 {"error": "confirmation_required", "reach": {"<confirm>": N, …}}` und ändert nichts. Das frühere Verweigern des ganzen Plans bei einem sensiblen Recht an einer Regelgruppe entfällt: Mit `confirm_reach` unter `role:<id>` lässt es sich transportieren. In der Transaktion rechnet der Kern den Plan neu (Struktur aus der Transaktion); weicht die `plan_id` ab, etwa weil eine Zugehörigkeit dazukam und eine `reach` jetzt größer ist, kommt `409 plan_changed`. Nach jedem Schritt mit `reach` prüft er die Zahl noch einmal gegen die Datenbank der Transaktion.

**Rechte.** Neben `core.transport.apply` braucht die freigebende Person für Abteilungs- und Beitragsart-Schritte `core.departments.write`, für Gruppen-Schritte `core.groups.write`, und jede Bindung läuft unter den [Regeln gegen Rechteausweitung](rollen.md#schutz-vor-rechteausweitung): Sie muss die Rolle vergeben dürfen. Erreicht ein `group_update` einer gebundenen Gruppe neue Mitglieder, prüft der Guard dasselbe. Sonst `403 roles_forbidden`, ohne Änderung; fehlt `core.departments.write` oder `core.groups.write`, nennt die Antwort sie (`{"error": "roles_forbidden", "rights": ["core.groups.write"]}`) und `vos stand apply` schreibt „the structure steps need the right core.groups.write“; bei den Regeln gegen Rechteausweitung kommt kein Recht mit (wie bei `403 forbidden`, [Rollen](rollen.md#schutz-vor-rechteausweitung)).

**Lesen.** Ein Plan, der etwas über Abteilungen und Gruppen der Produktion verrät (ein Struktur-Schritt oder ein Hinweis mit Pfad `departments.…` oder `groups.…`, also Schlüssel, Arten, Bindungen und Reichweite), braucht bei `plan` und `apply` zusätzlich `core.groups.read`, wie `GET /api/v1/stand`; sonst `403 forbidden` mit `rights: ["core.groups.read"]`. Ein Plan nur aus Modulen, Konfiguration und Rollen braucht es nicht.

**Ablehnungen der Struktur** (`409`, Exit-Code 3):

| Code | Bedeutung |
| --- | --- |
| `confirmation_required` | `confirm_structure` oder ein `confirm_reach` fehlt oder passt nicht; mit `reach` je Bestätigung |
| `too_many_structure_steps` | nur aus dem Web-Terminal: mehr als 200 Struktur-Schritte, mehr als die Bestätigung im Browser zeigt; auf der Seite freigeben |
| `structure_conflict` | in der Produktion trägt schon eine Abteilung unter demselben Elternknoten, eine Beitragsart derselben Abteilung oder eine Gruppe diesen Namen mit anderem Schlüssel; einen der beiden umbenennen |
| `structure_invalid` | die Produktion nimmt einen Struktur-Schritt nicht an, etwa einen Namen mit unzulässigen Zeichen, eine Grenze (200 Abteilungen, 200 Gruppen, 10 Rollen je Gruppe) oder eine zu tiefe Abteilung |

Bei beiden nennt das Log des Kerns den Schritt mit Art und Schlüssel (`transport: role and structure steps refused … err="group tennis: …"`, nie Namen); `vos stand apply` und die Seite verweisen auf die Person, die den Server betreut.

**In der Oberfläche.** Die Seite *Verwaltung → Transport* zeigt im Plan-Schritt den Schalter „Abteilungen und Beitragsarten mitnehmen“ (`with_departments`, Standard aus, plant beim Umschalten neu) und den Abschnitt „Vereinsstruktur“ mit den Schritten in der Reihenfolge des Plans, Namen maskiert wie Rollennamen, Regeln als Schlüssel. Jeder Schritt mit `reach` (auch `role:<id>`) hat ein Kästchen „Wirkt für N Personen – bestätigt“, bei einer Verbindung mit sensiblem Recht mit Warnung; „Transport starten“ geht erst, wenn alle gesetzt sind. Die Seite sendet `confirm_structure` genau dann, wenn der Plan Struktur-Schritte hat, und in `confirm_reach` nur die Paare `confirm → reach` des zuletzt geladenen Plans; sie rechnet nie selbst. Antwortet der Kern `409 plan_changed` oder `409 confirmation_required` mit `reach`, lädt sie den Plan neu, leert alle Kästchen und sagt „Der Plan hat sich geändert“. Die Hinweise zur Struktur stehen mit Text und Vorschlag unter „Hinweise“. In sessionStorage („Später“) liegt neben der Datei nur der Schalter, nie eine Bestätigung.

**Im Web-Terminal.** `vos stand apply` fragt die Bestätigung im Browser neben dem Terminal an, auch für einen Plan mit Struktur-Schritten; die Nachricht hat dazu `"with_departments"` und `"structure"` (Schlüssel, Art und Regel einer Gruppe, Name aus der Datei, `reach`, `confirm`, die sensiblen Rechte einer Verbindung, nie Personen; höchstens 200 Schritte, mehr lehnt der Kern vorher mit `409 too_many_structure_steps` ab, dann bleibt die Seite). Der Dialog zeigt dieselbe Liste mit Kästchen (gemeinsame Komponente), „Bestätigen“ bleibt aus, bis alle gesetzt sind, und schickt `confirm_structure` und `confirm_reach` mit. Beim Bestätigen plant der Kern mit `with_departments` der Anfrage neu, prüft `plan_id` und Bestätigung (sonst `409 plan_changed` bzw. `409 confirmation_required`) und prüft beides noch einmal in der schreibenden Transaktion. `vos stand apply` nennt bei `confirmation_required` die Bestätigung im Browser, `vos stand plan` unter jedem Struktur-Schritt „by vos stand apply TARGET.json, confirmed step by step in the browser“ (bei Abteilungen mit `--with-departments`). Eine Bestätigung in der Shell (`--confirm`) gibt es nicht und kommt nicht.

**Prüfprotokoll.** Die Einträge der Dienste (`department.create`, `department.update`, `fee_type.create`, `fee_type.update`, `group.create`, `group.update`, `role.group_bind`, `role.*`) tragen `source=transport`. `transport.apply` zählt zusätzlich `departments`, `fee_types`, `groups` und `bindings` und nennt in `steps` nur Schlüssel und IDs (`department fussball`, `fee_type fussball/jugend`, `group jugend`, `bind trainer@jugend`), nie Namen.

## Kern-Update

Braucht der Plan ein neueres Kern-Paket (`core_update_required`), aktualisiert der Server seinen Kern selbst, sobald eine Person mit `core.transport.apply` es freigibt – mit Backup vorher und **automatischem Rückweg**, wenn der neue Kern nicht gesund wird (Vorbild: Home Assistant). Module kommen danach in einem zweiten Lauf (`vos stand apply` erneut), denn erst das neue Paket bringt ihren Katalog mit.

```text
test.json -> production (plan of the core)
1. backup: the supervisor backs up every module first
2. core_update: core 2026.11.1 -> 2026.11.2, first and on its own; back to 2026.11.1 if the new core does not start
3. module_update: imkerei 2026.10.0 -> 2026.11.0
4. verify: the core plans again with its new stand; the plan must be empty
the core must be updated first: its package brings the module catalog. vos stand apply updates it
(with a fresh vos login, not in the web terminal); then run vos stand apply again for the rest.
Update the core from 2026.11.1 to 2026.11.2 now? The core is unreachable for a few minutes;
if the new core does not start, the server goes back to 2026.11.1 by itself. [y/N] y
Released: the core downloads and checks the packages, then vos-upgrade backs up, installs and restarts it …
vos-upgrade backs up and installs …
The core restarts …
updated: the core runs 2026.11.2 now.
Run vos stand apply again to transport the modules.
```

**Ablauf:**

1. *Freigabe:* `POST /api/v1/transport/core-update` mit `{"stand": …, "plan_id": …}` wie bei `apply` (der Kern rechnet den Plan neu; abweichende `plan_id`: `409 plan_changed`; ein Plan ohne `core_update`: `409 no_core_update`). Nötig sind `core.transport.apply` und eine **frische Sitzung** (`403 reauth_required`); das Web-Terminal ist nie frisch, `vos stand apply` braucht dafür ein `vos login` auf dem eigenen Rechner. Das Ziel kommt allein aus dem Schritt `core_update` des neu berechneten Plans. Läuft schon ein Update: `409 core_update_running`. Ohne `vos-upgrade` (Entwicklung, Windows, nicht das Debian-Paket oder ein anderes `data_dir` als `/var/lib/vereinos`): `503 updater_missing`.
2. *Download ohne Rechte:* Der Kern lädt von `<release_url>/v<version>/` (Schlüssel `release_url`, nur `https`, Standard die Releases auf GitHub – bis 2026.12.4 war der Standard Codeberg –, siehe [Konfiguration](konfiguration.md#einstellungen)) für die Zielversion **und** die installierte Version (das Paket für den Rückweg) `SHA256SUMS` und `SHA256SUMS.sig` und prüft die Signatur gegen das installierte `/usr/share/vereinos/allowed_signers` (Namensraum `vereinos-release`, Principal `release@vereinos`) und die Zeile `vereinos_<version>_<arch>.deb`. Schlägt das fehl, antwortet er `422 signature_invalid` bzw. `422 release_unavailable`, ohne etwas zu speichern. Sonst schreibt er die Zeile in `core_updates` und `core_update.request` ins Prüfprotokoll, antwortet `202 {"id": …}` und lädt im Hintergrund beide Pakete (höchstens 256 MiB, 30 Minuten) nach `<data_dir>/core-update/<version>/`, prüft deren SHA-256 und legt zuletzt `core-update/request.json` an. Diese Prüfung dient nur der schnellen Rückmeldung; entscheidend ist die von `vos-upgrade`.
3. *`vos-upgrade` als root:* `vos-core-upgrade.path` startet `vos-core-upgrade.service`, sobald `request.json` erscheint. Was der Dienst prüft, installiert und wie er zurückgeht, steht unter [Installation, Update mit Rückweg](installation.md#automatisch-mit-rückweg): Kopie und Prüfung beider Releases, `systemctl stop vos-core`, Kopie der Datenbank (`vos-core update snapshot`), `apt-get install` des neuen Pakets (mit dem [Vorher-Backup](installation.md#update) durch `preinst`), Start und Gesundheitsprüfung (120 s bis `started.json` die neue Version nennt, dann 30 s ohne Neustart).
4. *Ergebnis:* `vos-upgrade` schreibt `result.json`. Der Kern übernimmt es beim Start und bei jeder Abfrage einmal in `core_updates` und schreibt `core_update.finished` ins Prüfprotokoll. `GET /api/v1/transport/core-update` liefert `phase` (`downloading`, `requested`, `running` mit `step` aus dem Zustand von `vos-upgrade`, `finished`), `update` (`id`, `from`, `to`, `outcome`, `code`, `step`, `replays`, Zeiten), den Protokolltext `log` von `vos-upgrade` (nach dem Ende), `available`, `no_backup_recipients` (ohne Schlüssel läuft das Update ohne Vorher-Backup) und `source` (`release_url`). `POST /api/v1/transport/core-update/ack` mit `{"id": …}` setzt `acknowledged_at` und schreibt beim ersten Mal `core_update.ack` ins Prüfprotokoll.

`vos stand apply` fragt nach (`[y/N]`, ohne Eingabe: nichts), löst das Update aus und wartet – auch über den Neustart hinweg: Antwortet der Kern nicht, fragt es bis zu 10 Minuten weiter („The core restarts …“). Danach gibt es Ergebnis, Code, Text und den Hinweis zu Löschungen aus, mit `--log` auch das Protokoll. `vos stand core-update status [--log]` zeigt das letzte Update.

| Ergebnis (`outcome`) | Bedeutung | Exit-Code |
| --- | --- | --- |
| `updated` | der neue Kern läuft; jetzt `vos stand apply` erneut für Module, Rollen und Prüfung | 0 |
| `refused` | nichts geändert, der alte Kern läuft (Codes `bad_request`, `version_mismatch`, `not_newer`, `files_missing`, `signature_invalid`, `checksum_mismatch`, `package_mismatch`, `no_space`, `snapshot_failed`, `backup_failed`; vom Kern selbst `release_unavailable`, `checksum_mismatch` beim Download und `interrupted` mit Schritt `download`, wenn Download oder Auftrag verloren gingen) | 2 |
| `rolled_back` | der neue Kern wurde nicht gesund (`install_failed`, `core_failed`, `health_timeout`, `interrupted` nach einem Neustart des Servers); der Server läuft wieder mit dem alten Paket und der Datenbank von vor dem Update | 1 |
| `rollback_failed` | auch der Rückweg scheiterte (`rollback_stop`, `rollback_install`, `rollback_restore`, `rollback_start`); `vos-core` bleibt gestoppt, die Befehle für die Handarbeit stehen im Protokoll (`sudo vos-upgrade status`) | 1 |

**Löschungen nach dem Rückweg:** Was die neue Version nach der Kopie geändert hat, ist mit dem Rückweg weg; die Datenbank der neuen Version bleibt 7 Tage in `<data_dir>/before-rollback-<zeit>/`, dann löscht der Kern sie. Gelöschte Mitglieder und Konten seit der Kopie stellt `vos-core update restore-snapshot` wie beim [Restore](backup.md#kern) in die Warteschlange (`erasure_replays`, Zahl in `replays`), der Kern löscht sie beim nächsten Start erneut. Seither gelöschte Dokumente sind von Hand erneut zu löschen.

### Kern-Update in der Oberfläche

Auf **Verwaltung → Transport** zeigt ein Plan mit `core_update` den Abschnitt „Kern-Update“: „Kern: von → nach“, die Quelle `<release_url>/v<version>/` (`source` aus `GET /api/v1/transport/core-update`), die Hinweise auf die kurze Ausfallzeit, das Vorher-Backup (bei `no_backup_recipients` als Warnung in Fehlerfarbe mit Link auf [Schlüssel anlegen](hilfe/de/backup.md#schluessel)), den automatischen Rückweg und den zweiten Lauf für die Module. „Kern aktualisieren“ gibt es nur bei der Ablehnung `core_update_required` und mit `available`; ohne `vos-upgrade` nennt der Abschnitt den Weg von Hand. Der Knopf schickt `POST /api/v1/transport/core-update` und fragt bei `403 reauth_required` wie beim Freigeben nach Passkey oder TOTP-Code; `plan_changed` zeigt den neuen Plan, `core_update_running` folgt dem laufenden Update, `422`/`503` stehen als Meldung im Schritt. „Später“ und „Jetzt nicht“ bleiben wie beim Transport; die gewählte Datei legt die Seite beim Start in `sessionStorage` ab, damit sie ein Neuladen während des Updates übersteht.

Schritt 4 zeigt den Fortschritt (Download, Prüfung, Sicherung, Installation, Neustart, Gesundheitsprüfung) aus `phase` und `step` und fragt alle 2 Sekunden. Antwortet der Kern nicht (er ist ab der Kopie der Datenbank gestoppt), steht dort „Kern startet neu …“, ohne Fehler; erst nach 10 Minuten ohne Antwort meldet die Seite, dass der Kern nicht antwortet (mit dem Hinweis auf `sudo vos-upgrade status` für die Person, die den Server betreut), fragt dann nur noch alle 30 Sekunden und bietet „Erneut prüfen“ an. Danach:
- `updated`: „Kern aktualisiert“ mit Link auf die Hilfe und „Weiter zum Transport der Module“: bestätigt das Update (`ack`, auch bei `404`), legt die Datei in den `sessionStorage` des Tabs (wie „Später“), setzt dort das Merkzeichen `vos-transport-replan` (Wert `1`, ohne Inhalt) und lädt die Seite neu, denn der neue Kern bringt ein neues Bündel (`index.html` mit `no-cache`, Dateien mit neuen Hash-Namen). Beim Laden löscht die Seite das Merkzeichen sofort; läuft weder ein Kern-Update noch ein Transport, rechnet sie mit der gespeicherten Datei den Plan wie bei „Weiter mit …“ und zeigt Schritt 2, scheitert das, Schritt 1 mit „Weiter mit …“ und der Meldung. Scheitert `ack`, bleibt die Karte mit der Meldung, und nichts wird neu geladen. Nach `refused`, `rolled_back` und `rollback_failed` lädt die Seite nicht neu: Das Bündel ist dasselbe.
- `refused`, `rolled_back`, `rollback_failed`: eine Karte mit Warnsymbol in Fehlerfarbe (bei `refused`, nach dem sich nichts geändert hat, ruhiger in `tertiary-container` mit Info-Symbol und dem Titel „Kern-Update abgelehnt, nichts geändert“) mit Ergebnis, Text je Code (bei `rollback_<schritt>` der übersetzte Schritt des Rückwegs) und Schritt, nach einem Rückweg die Zahl der erneut ausgeführten Löschungen mit Link auf **Verwaltung → Löschungen** und dem Hinweis auf Dokumente, dem Protokoll von `vos-upgrade` zum Aufklappen (`<pre>`) und „Protokoll herunterladen“ (`vos-upgrade-<id>.log`, im Browser erzeugt) und „Verstanden“ (`POST …/ack`, danach wie „Weiter“ der neue Plan mit derselben Datei, ohne Datei Schritt 1). Bis dahin zeigt die Startseite der Verwaltung jeder Person mit `core.transport.apply` eine Karte in denselben Farben und mit demselben Symbol mit Link auf den Transport.

**Prüfprotokoll:** `core_update.request` (Person, Ziel `core_update/<id>`, `from`, `to`), `core_update.rolled_back` (vom alten Programm nach dem Einsetzen der Kopie: Zeitpunkt der Kopie, Version, Zahl der erneuten Löschungen) mit `erasure.replay_queued`, einmal `core_update.finished` (`vos-upgrade` als Auslöser, `outcome`, `code`, `step`, `replays`, Versionen) und einmal `core_update.ack` (Person, die „Verstanden“ wählt, `outcome`).

**Datenschutz:** In `request.json`, `state.json`, `result.json`, dem Protokoll von `vos-upgrade`, `core_updates` und dem Prüfprotokoll stehen nur Versionen, IDs, Codes, Schritte, Zahlen und die Ausgabe von `apt`/`dpkg`, keine personenbezogenen Daten. Die Kopie von `core.db` liegt unverschlüsselt nur für die Dauer des Updates im Datenverzeichnis des Kerns ([Verzeichnis](datenschutz/verzeichnis.md), `core_update_snapshots`). Module sind nicht betroffen.

## Später

- Benannte Instanzen: `vos stand diff test prod` direkt gegen zwei Kerne.
- Ansicht unter *Verwaltung → System*, Vergleich grafisch (herunterladen lässt sich der Stand schon unter *Verwaltung → Transport*).
- Weitere Einstellungen ohne Geheimnisse und Kontaktdaten (Verein, KI-Anbieter, externe Anmeldung, Adressen der Module, OIDC-Clients).
- Eine Seite *Verwaltung → System* mit dem Transport als Unterpunkt, eine Karte für einen angefangenen Transport auf dem Schreibtisch und der laufende Transport in *Verwaltung → Module*; Installation neuer Module mit Zustimmung zu ihren Rechten; Kern-Backup vor dem Transport; Kern-Update und Module in einem Lauf; Abbrechen eines laufenden Auftrags; weitere Konfigurationsschlüssel ohne Geheimnisse und Instanzbezug und das Anwenden von `config_set` durch einen privilegierten Helfer (etwa mit dem Kern-Update mit Rückweg); Rollen löschen mit eigener Bestätigung und ein Kern-Backup vor Rollen-Schritten.
- Der Host-Teil vom Supervisor (eigene Version, Katalog) und Updates mit signierten Images.
