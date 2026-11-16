# Abteilungen

Mehrspartenvereine bilden ihre Abteilungen als Baum ab (z. B. „Fußball“ → „Jugend“ → „U17“), je Abteilung mit Beitragsarten („Erwachsene“, „Kinder“). Mitglieder gehören mit Beginn und Ende einer oder mehreren Abteilungen an. Konzept und spätere Teile (Gruppen, Abteilungsleitungen, Modul Beiträge): [Konzept Vereinsstruktur](konzept-vereinsstruktur.md). Datenschutz, Frist und Prüfprotokoll: [Verarbeitungsverzeichnis: Abteilungen](datenschutz/abteilungen.md).

Dieser Stand (Teil 1a) enthält Datenbank, Dienst und API im Kern. Oberfläche, Assistent, Export und Import folgen mit Teil 1b.

## Regeln

- **Namen** von Abteilungen und Beitragsarten: 1–64 Zeichen, dieselben Regeln wie Rollennamen (keine Steuer- und unsichtbaren Formatzeichen). Abteilungen heißen unter derselben übergeordneten Abteilung verschieden, Beitragsarten innerhalb einer Abteilung; verglichen wird ohne Groß-/Kleinschreibung.
- **Kurzschlüssel** (`key`, `a-z`, `0-9`, `-`, höchstens 64 Zeichen): eindeutig im Verein bzw. je Abteilung. Fehlt er beim Anlegen, schlägt der Kern ihn aus dem Namen vor („Fußball“ → `fussball`, bei Gleichheit `-2`, `-3` …). Er dient dem späteren Transport zwischen Test und Produktion.
- **Grenzen:** 200 Abteilungen, Tiefe 5, 20 Beitragsarten je Abteilung, 50 Zugehörigkeiten je Mitglied.
- **Verschieben** unter sich selbst oder eine eigene Unterabteilung ist ein Zyklus (`cycle`); der tiefste Teil des verschobenen Zweigs darf nicht unter Ebene 5 rutschen (`too_deep`).
- **Löschen** geht nur ohne Unterabteilungen, Beitragsarten und Zugehörigkeiten (`409 in_use`); eine Beitragsart nur, wenn keine Zugehörigkeit sie nennt.
- **Zugehörigkeiten** beginnen frühestens am Eintrittstag des Mitglieds (`before_joined`) und vor einem eingetragenen Austritt (`after_left`); zwei Zeiträume eines Mitglieds in derselben Abteilung überschneiden sich nicht (`overlap`); die Beitragsart gehört zur Abteilung (`other_department`). Umgekehrt rückt der Eintritt eines Mitglieds nicht hinter den Beginn einer Zugehörigkeit (`PATCH /api/v1/members/{id}`: `joined_on = after_department_start`). Die Datenbank sichert diese Regeln zusätzlich mit Triggern ab.

### Wirksamkeit

Eine Zugehörigkeit ist am Tag d wirksam, wenn `started_on ≤ d`, `ended_on` leer oder `d ≤ ended_on` und das Mitglied an d noch Mitglied ist (`left_on` leer oder `d < left_on`), Zeitzone des Servers. Daraus berechnet der Kern den Status: `current` (heute wirksam), `future` (beginnt später, vor einem Austritt) oder `past`. Ein Austritt ändert keine Zeile: Ab dem Austrittstag sind die Zugehörigkeiten `past`, „Austritt zurücknehmen“ macht sie wieder `current`.

### Beitragsart wechseln

`fee-change` mit Stichtag `on` beendet die Zugehörigkeit am Vortag und legt ab `on` eine neue mit der neuen Beitragsart und dem alten Ende an – in einer Transaktion mit einem Eintrag `member.department_fee_change` im Prüfprotokoll. `on` muss nach dem Beginn (`before_start`), spätestens am Ende (`after_end`) und vor einem Austritt (`after_left`) liegen. Korrekturen (falscher Beginn, falsche Beitragsart) gehen über `PATCH`, Fehleinträge über `DELETE`.

## API

Alle Anfragen und Antworten als JSON, höchstens 16 KiB, `Cache-Control: no-store`, Fehlerform wie bei den [Mitgliedern](mitglieder.md#fehler). Der Kern prüft zuerst die Anmeldung (`401`), dann das Recht (`403` mit `rights`), erst dann die Kennungen (`404`).

| Aufruf | Recht | Ergebnis |
|--------|-------|----------|
| `GET /api/v1/departments` | `core.members.read` oder `core.departments.write` (`403` mit `"any": true`) | `{"departments": [{"id", "key", "parent_id", "name", "fee_types": [{"id", "key", "name"}]}]}`, flach, sortiert nach Name; mit `core.members.read` zusätzlich `current_members` (heute wirksame Zugehörigkeiten direkt in der Abteilung) |
| `POST /api/v1/departments` `{"name", "key"?, "parent_id"?}` | `core.departments.write` | `201` mit der Abteilung |
| `PATCH /api/v1/departments/{id}` `{"name"?, "key"?, "parent_id"?}` | `core.departments.write` | geänderte Abteilung; `parent_id: null` verschiebt nach oben |
| `DELETE /api/v1/departments/{id}` | `core.departments.write` | `204`; sonst `409 {"error":"in_use","reason":"sub_departments\|fee_types\|memberships"}` |
| `POST /api/v1/departments/{id}/fee-types` `{"name", "key"?}` | `core.departments.write` | `201` mit der Beitragsart |
| `PATCH /api/v1/fee-types/{id}` `{"name"?, "key"?}` | `core.departments.write` | geänderte Beitragsart |
| `DELETE /api/v1/fee-types/{id}` | `core.departments.write` | `204`; sonst `409 in_use` mit `reason=memberships` |
| `GET\|PUT /api/v1/departments/wizard` `{"state"}` | `core.departments.write` | Stand des Assistenten „Abteilungen einrichten“: `open`, `later`, `dismissed` oder `done` (nicht im Prüfprotokoll) |
| `GET /api/v1/members/{id}/departments` | `core.members.read` | `{"memberships": [{"id", "department_id", "fee_type_id", "started_on", "ended_on", "status"}]}`, nach Beginn |
| `POST /api/v1/members/{id}/departments` `{"department_id", "fee_type_id"?, "started_on"}` | `core.members.write` | `201` mit der Zugehörigkeit |
| `PATCH /api/v1/members/{id}/departments/{mid}` `{"fee_type_id"?, "started_on"?, "ended_on"?}` | `core.members.write` | Korrektur oder Ende; `null` entfernt Beitragsart bzw. Ende |
| `DELETE /api/v1/members/{id}/departments/{mid}` | `core.members.write` | `204`: Fehleintrag gelöscht |
| `POST /api/v1/members/{id}/departments/{mid}/fee-change` `{"fee_type_id", "on"}` | `core.members.write` | `201` mit der neuen Zugehörigkeit |

`{mid}` gehört immer zu `{id}`: Der Kern liest eine Zugehörigkeit nur mit `WHERE id = ? AND member_id = ?`; eine Zugehörigkeit eines anderen Mitglieds ist `404`. Mitglieder einer Abteilung listet `GET /api/v1/members?department=<id>&subtree=1` (siehe [Mitglieder – API](mitglieder.md#api)).

| Status | Antwort | Bedeutung |
|--------|---------|-----------|
| 400 | `{"error":"invalid","fields":{…}}` | Codes `required`, `too_long`, `invalid_chars`, `unknown`, `cycle`, `too_deep`, `too_many` (Felder `departments`, `fee_types`, `memberships`), `other_department`, `before_joined`, `after_left`, `before_start`, `after_end`, `overlap`, `invalid_date`, `invalid` |
| 404 | `{"error":"not_found"}` | keine Abteilung, Beitragsart, kein Mitglied oder keine Zugehörigkeit dieses Mitglieds |
| 409 | `{"error":"exists","fields":{"name"\|"key":"exists"}}` | Name unter Geschwistern bzw. Kurzschlüssel schon vergeben |
| 409 | `{"error":"in_use","reason":…}` | Löschen nicht möglich, siehe oben |

## Für spätere Teile

Jeder Schreibweg geht durch genau eine Dienstfunktion je Art (Zugehörigkeiten, Struktur). Beide rufen in der schreibenden Transaktion einen Guard auf, der in Teil 1 nicht gesetzt ist (`SetMembershipGuard`, `SetStructureGuard`; Vertrag in [Konzept Vereinsstruktur, Abschnitt 6](konzept-vereinsstruktur.md#6-schnittstellen-und-pflichten-kern-intern)). Die tägliche Löschung abgelaufener Zugehörigkeiten ruft keinen Guard auf: Ein beendeter Zeitraum gewährt nichts. Für andere Kernpakete gibt es `Subtree`, `MembersIn` und `DepartmentsOf`.
