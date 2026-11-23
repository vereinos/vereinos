# Abteilungen

Mehrspartenvereine bilden ihre Abteilungen als Baum ab (z. B. „Fußball“ → „Jugend“ → „U17“), je Abteilung mit Beitragsarten („Erwachsene“, „Kinder“). Mitglieder gehören mit Beginn und Ende einer oder mehreren Abteilungen an. Konzept und spätere Teile (Gruppen, Abteilungsleitungen, Modul Beiträge): [Konzept Vereinsstruktur](konzept-vereinsstruktur.md). Datenschutz, Frist und Prüfprotokoll: [Verarbeitungsverzeichnis: Abteilungen](datenschutz/abteilungen.md).

Bedienung für Vereine: [Hilfe „Abteilungen“](hilfe/de/abteilungen.md) (in der App unter `/hilfe/abteilungen`).

## Oberfläche

- **Seite `/verwaltung/abteilungen`** (Ziel „Abteilungen“ in der Navigation der Verwaltung direkt nach „Mitglieder“ und Kachel auf ihrer Startseite, mit `core.members.read` oder `core.departments.write`; unter 600 px steht es als drittes Ziel in der Leiste): der Baum als eingerückte Liste, je Ebene eine Überschrift (`h2` oben bis `h6`), die Beitragsarten als Chips und mit `core.members.read` die Zahl der heute direkt zugeordneten Mitglieder als Link auf die gefilterte Mitgliederliste (`?abteilung=<id>&unter=0`). Mit `core.departments.write` hat jede Abteilung ein Menü (drei Punkte, Pfeiltasten, Escape): „Unterabteilung anlegen“ (auf Ebene 5 deaktiviert), „Beitragsart anlegen“, „Umbenennen“, „Verschieben“ (Dialog mit allen Zielen; der jetzige Platz, der eigene Zweig und Ziele, unter denen der Zweig tiefer als Ebene 5 läge, sind deaktiviert und nennen den Grund) und „Löschen“ (mit Unterabteilungen, Beitragsarten oder heutigen Mitgliedern deaktiviert, mit Grund; beendete Zugehörigkeiten meldet erst der Kern mit `409 in_use`). Ein Chip öffnet „Umbenennen“ und „Beitragsart löschen“. Jedes Löschen fragt in einem eigenen Dialog nach, „Abbrechen“ hat den Fokus. Das Menü der Seite startet den Assistenten.
- **Assistent „Abteilungen einrichten“** (`/verwaltung/abteilungen/einrichten`, `core.departments.write`): (1) „Hat euer Verein Abteilungen?“ mit „Ja, einrichten“, (2) Namen der Abteilungen auf oberster Ebene, mit dem Vorschlag „Gesamtverein“ für einen Grundbeitrag, (3) Beitragsarten je Abteilung, mit Komma getrennt, überspringbar, (4) Zusammenfassung → „Anlegen“. Jeder Schritt hat „Später“ (Stand `later`) und „Jetzt nicht“ (`dismissed`). Er legt nacheinander an und hält bei einem Fehler an: Die Meldung nennt, was schon angelegt ist, und der nächste Versuch legt nur den Rest an. Am Ende Stand `done`. Die Startseite der Verwaltung zeigt einen Hinweis mit „Abteilungen einrichten“ und „Jetzt nicht“, solange der Stand `open` oder `later` ist und es keine Abteilung gibt.
- **Mitgliedsseite**, Abschnitt „Abteilungen“: heutige und künftige Zugehörigkeiten vor beendeten, je mit Pfad, Beitragsart, Zeitraum und Status. Mit `core.members.write`: „Abteilung hinzufügen“ (Beginn heute bzw. Eintritt, wenn er später liegt; die Beitragsart ist vorausgewählt, wenn die Abteilung genau eine hat), „Beitragsart wechseln“ (`fee-change`), „Beenden“ (Ende setzen), „Korrigieren“ (Beitragsart, Beginn, Ende) und „Löschen“ (Fehleintrag, mit Rückfrage). Ohne Abteilungen im Verein fehlt der Abschnitt. Die Fehlercodes erscheinen als Sätze.
- **Mitgliederliste**: Auswahl „Abteilung“ in Baumreihenfolge und „Mit Unterabteilungen“; die Oberfläche fragt `GET /api/v1/members?department=…&subtree=1` nach den Kennungen und filtert die geladene Liste.
- **Mitglied anlegen**: optional Abteilung und Beitragsart; nach dem Anlegen ein zweiter Aufruf `POST /api/v1/members/{id}/departments` ab dem Eintrittsdatum.

Export und Import: [Export](export.md) (Arten `departments` und `department_memberships`, Spalte `departments` der Mitgliederliste) und [Import](import.md#abteilungen) (Felder `department` und `fee_type`).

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
| `GET /api/v1/departments` | `core.members.read` oder `core.departments.write` (`403` mit `"any": true`) | `{"departments": [{"id", "key", "parent_id", "name", "fee_types": [{"id", "key", "name"}]}]}`, flach, sortiert nach Name; mit `core.members.read` zusätzlich `current_members` (heute wirksame Zugehörigkeiten direkt in der Abteilung). Mit `core.members.read` nur im [Geltungsbereich](rollen.md#rollen-mit-geltungsbereich) nur die Abteilungen des Bereichs, die obersten mit `parent_id: null` |
| `POST /api/v1/departments` `{"name", "key"?, "parent_id"?}` | `core.departments.write` | `201` mit der Abteilung |
| `PATCH /api/v1/departments/{id}` `{"name"?, "key"?, "parent_id"?}` | `core.departments.write` | geänderte Abteilung; `parent_id: null` verschiebt nach oben |
| `DELETE /api/v1/departments/{id}` | `core.departments.write` | `204`; sonst `409 {"error":"in_use","reason":"sub_departments\|fee_types\|memberships\|group_rules\|scoped_roles"}` (`group_rules`: eine [Regelgruppe](rollen.md#gruppen) nennt sie; `scoped_roles`: eine Rolle ist [mit Geltungsbereich](rollen.md#rollen-mit-geltungsbereich) für sie zugewiesen) |
| `POST /api/v1/departments/{id}/fee-types` `{"name", "key"?}` | `core.departments.write` | `201` mit der Beitragsart |
| `PATCH /api/v1/fee-types/{id}` `{"name"?, "key"?}` | `core.departments.write` | geänderte Beitragsart |
| `DELETE /api/v1/fee-types/{id}` | `core.departments.write` | `204`; sonst `409 in_use` mit `reason=memberships` oder `group_rules` |
| `GET\|PUT /api/v1/departments/wizard` `{"state"}` | `core.departments.write` | Stand des Assistenten „Abteilungen einrichten“: `open`, `later`, `dismissed` oder `done` (nicht im Prüfprotokoll) |
| `GET /api/v1/members/{id}/departments` | `core.members.read` | `{"memberships": [{"id", "department_id", "fee_type_id", "started_on", "ended_on", "status"}]}`, nach Beginn; im Geltungsbereich nur die Zugehörigkeiten des Bereichs, ein Mitglied außerhalb `404` |
| `POST /api/v1/members/{id}/departments` `{"department_id", "fee_type_id"?, "started_on"}` | `core.members.write` | `201` mit der Zugehörigkeit |
| `PATCH /api/v1/members/{id}/departments/{mid}` `{"fee_type_id"?, "started_on"?, "ended_on"?}` | `core.members.write` | Korrektur oder Ende; `null` entfernt Beitragsart bzw. Ende |
| `DELETE /api/v1/members/{id}/departments/{mid}` | `core.members.write` | `204`: Fehleintrag gelöscht |
| `POST /api/v1/members/{id}/departments/{mid}/fee-change` `{"fee_type_id", "on"}` | `core.members.write` | `201` mit der neuen Zugehörigkeit |

`{mid}` gehört immer zu `{id}`: Der Kern liest eine Zugehörigkeit nur mit `WHERE id = ? AND member_id = ?`; eine Zugehörigkeit eines anderen Mitglieds ist `404`.

**Mit Geltungsbereich:** Die vier schreibenden Aufrufe unter `/api/v1/members/{id}/departments` gehen auch mit `core.members.write` nur für eine Abteilung samt Unterabteilungen. Die Dienstfunktionen (`Add`, `UpdateMembership`, `RemoveMembership`, `ChangeFee`) bekommen den Bereich und prüfen in der schreibenden Transaktion: Das Mitglied ist schon im Bereich (sonst `404`), die Abteilung liegt im Bereich (sonst `400`, `fields.department_id = unknown`, ebenso für eine Beitragsart einer Abteilung außerhalb: `fields.fee_type_id = unknown`), und `{mid}` liegt im Bereich (sonst `404`). Zugehörigkeiten außerhalb tauchen weder in Antworten noch in Fehlerfeldern auf. Ein neues Mitglied legt man mit `POST /api/v1/members` und `department_id` an ([Mitglieder – API](mitglieder.md#api)); dafür gibt es `AddNewTx`, dieselbe Schreibfunktion wie `AddTx` beim Import. Einzelheiten: [Schreiben mit Geltungsbereich](rollen.md#schreiben-mit-geltungsbereich). Eine Beitragsart lässt sich löschen, auch wenn ihre Abteilung eine Zuweisung mit Geltungsbereich hat: Zuweisungen hängen an Abteilungen, nicht an Beitragsarten. Mitglieder einer Abteilung listet `GET /api/v1/members?department=<id>&subtree=1` (siehe [Mitglieder – API](mitglieder.md#api)).

| Status | Antwort | Bedeutung |
|--------|---------|-----------|
| 400 | `{"error":"invalid","fields":{…}}` | Codes `required`, `too_long`, `invalid_chars`, `unknown`, `cycle`, `too_deep`, `too_many` (Felder `departments`, `fee_types`, `memberships`), `other_department`, `before_joined`, `after_left`, `before_start`, `after_end`, `overlap`, `invalid_date`, `invalid` |
| 404 | `{"error":"not_found"}` | keine Abteilung, Beitragsart, kein Mitglied oder keine Zugehörigkeit dieses Mitglieds |
| 409 | `{"error":"exists","fields":{"name"\|"key":"exists"}}` | Name unter Geschwistern bzw. Kurzschlüssel schon vergeben |
| 409 | `{"error":"in_use","reason":…}` | Löschen nicht möglich, siehe oben |

## Für spätere Teile

Jeder Schreibweg geht durch genau eine Dienstfunktion je Art (Zugehörigkeiten, Struktur). Beide rufen in der schreibenden Transaktion einen Guard auf, der in Teil 1 nicht gesetzt ist (`SetMembershipGuard`, `SetStructureGuard`; Vertrag in [Konzept Vereinsstruktur, Abschnitt 6](konzept-vereinsstruktur.md#6-schnittstellen-und-pflichten-kern-intern)). Der Import der Mitgliederliste schreibt über `AddTx`, eine Variante von `Add` in seiner Transaktion, die ebenfalls durch `changeMemberships` läuft. Die tägliche Löschung abgelaufener Zugehörigkeiten ruft keinen Guard auf: Ein beendeter Zeitraum gewährt nichts. Für andere Kernpakete gibt es `Subtree`, `MembersIn` und `DepartmentsOf`.
