# Export der Mitgliederliste

Vorstände und Admins brauchen die Mitgliederliste auch außerhalb von VereinOS: in der Tabellenkalkulation, im Adressbuch oder zur Übergabe an den Kassenwart. Der Export-Assistent unter **Verwaltung → Export** (`/verwaltung/export`) lädt sie als Datei herunter, mit möglichst wenigen Spalten. Er ist getrennt von der [Auskunft](datenschutz/auskunft.md), die alle Daten einer einzelnen Person sammelt.

Datenschutz (Zweck, Daten, Löschfrist des Assistenten-Stands): [Verarbeitungsverzeichnis: Export](datenschutz/export.md).

## Bedienung

Sichtbar mit dem Recht `core.members.read` („Mitglieder lesen“); dieselben Daten zeigt schon die Mitgliederliste. Der Assistent hat drei Schritte, jeder mit „Zurück“, „Weiter“, „Später“ und „Jetzt nicht“:

1. **Datenart:** vorerst nur „Mitgliederliste“.
2. **Spalten und Filter:** ein Kontrollkästchen je Spalte (mindestens eine), dazu der Status „Nur aktive Mitglieder“ (Standard), „Nur ausgetretene Mitglieder“ oder „Alle Mitglieder“. Vorausgewählt sind nur Vorname, Nachname und Status; die Mitglieds-ID nicht. Ein Hinweis erinnert daran, dass jede Spalte personenbezogen ist.
3. **Format:** CSV („für Tabellenkalkulation“), JSON („für andere Programme“) oder vCard („für Adressbücher, nur Namen“); bei CSV das Trennzeichen (Semikolon ist in deutscher Oberfläche vorgewählt, sonst Komma). Davor steht eine Zusammenfassung wie „3 Spalten, Status aktiv, Format CSV“.

**Herunterladen** fragt zuerst den Kern (`/members/check`). Ist die letzte Bestätigung zu alt, öffnet sich der Dialog „Bitte bestätigen“ (Passkey oder Code); wer abbricht, bleibt im Assistenten, nichts wird heruntergeladen. Danach lädt der Browser die Datei, und ein gespeicherter Stand des Assistenten wird gelöscht.

**Später** speichert Schritt und Auswahl für das eigene Konto. Der [Schreibtisch](schreibtisch.md#coreexport) zeigt dann unter „Offene Assistenten“ die Karte „Export fortsetzen“; „Weiter“ öffnet Schritt und Auswahl wieder. **Jetzt nicht** löscht den Stand: im Assistenten führt es zurück zur Verwaltung, auf der Karte des Schreibtischs verschwindet die Karte mit dem Hinweis, dass der Export jederzeit unter „Verwaltung → Export“ zu finden ist.

## Formate

Alle Formate werden mit der Go-Standardbibliothek geschrieben, seitenweise gelesen (höchstens 500 Mitglieder je Abfrage, `members.MaxLimit`) und direkt in die Antwort geschrieben; die ganze Liste liegt nie im Speicher, und auf dem Server bleibt keine Datei. Sortiert wird nach Nachname, Vorname und ID, wie in der Mitgliederliste.

| Spalte | Inhalt |
| --- | --- |
| `given_name` | Vorname |
| `family_name` | Nachname |
| `joined_on` | Eintrittsdatum (`YYYY-MM-DD`) |
| `left_on` | Austrittsdatum, leer (JSON: `null`) ohne Austritt |
| `status` | `active` oder `left` am Tag des Exports (ein Austritt in der Zukunft zählt noch als aktiv) |
| `id` | Mitglieds-ID (UUID) |

- **CSV** (`members-YYYY-MM-DD.csv`, `text/csv; charset=utf-8`): UTF-8 mit Byte Order Mark, damit Excel die Umlaute erkennt; Zeilenende CRLF; Kopfzeile mit den Spaltenschlüsseln in der gewählten Reihenfolge; Trennzeichen `,` oder `;`. Felder mit Trennzeichen, Anführungszeichen oder Zeilenumbruch werden nach RFC 4180 gequotet. **Schutz vor Formel-Injektion:** Beginnt eine Zelle mit `=`, `+`, `-`, `@`, Tab oder Wagenrücklauf, steht ein `'` davor (aus `=HYPERLINK(…)` wird `'=HYPERLINK(…)`).
- **JSON** (`members-YYYY-MM-DD.json`): `{"format":"vereinos.members-export.v1","exported_at":"<RFC 3339, UTC>","columns":[…],"members":[{…}]}`. Jedes Mitglied hat genau die gewählten Schlüssel in der Reihenfolge von `columns`.
- **vCard** (`members-YYYY-MM-DD.vcf`, `text/vcard; charset=utf-8`): vCard 4.0 nach RFC 6350, je Mitglied `BEGIN`, `VERSION:4.0`, `KIND:individual`, `FN`, `N`, `END`; Zeilenende CRLF, `\`, `,`, `;` und Zeilenumbrüche escapt, Zeilen über 75 Oktette gefaltet (ohne ein Zeichen zu teilen). Die Spaltenauswahl gilt hier nicht, die Karte enthält nur den Namen: Der Kern speichert keine Kontaktdaten. `UID:urn:uuid:<id>` nur, wenn die Spalte `id` gewählt ist.

Nicht gewählte Spalten erscheinen in keinem Format.

## API

Präfix `/api/v1/club-export`, jede Antwort `Cache-Control: no-store`. Alle Endpunkte brauchen `core.members.read` (ohne Anmeldung `401 unauthenticated`, ohne Recht `403 forbidden`).

| Endpunkt | Antwort |
| --- | --- |
| `GET /members?format=&columns=&status=&sep=` | Die Datei mit `Content-Disposition: attachment; filename="members-YYYY-MM-DD.<csv\|json\|vcf>"`, `X-Content-Type-Options: nosniff` und `Content-Security-Policy: sandbox`. Braucht eine frisch bestätigte Sitzung, sonst `403 reauth_required`. |
| `GET /members/check?…` | Dieselbe Prüfung ohne Daten: `204`. Die Seite fragt hier zuerst, damit der Bestätigungsdialog vor dem Download kommt. Ebenfalls nur in frischer Sitzung. |
| `GET /wizard` | Der gespeicherte Stand des eigenen Kontos oder `null` (`200`) |
| `PUT /wizard` | Stand speichern: `{"kind":"members","step":0–2,"columns":[…],"status":"active\|left\|all","format":"csv\|json\|vcard","sep":",\|;"}`, `200` mit dem Gespeicherten. Nur `application/json` (sonst `415`), höchstens 2 KB (sonst `400 too_large`), unbekannte Felder `400 invalid_body`, ungültige Werte `400 invalid` mit Feldcodes. `columns` darf leer sein. |
| `DELETE /wizard` | Stand löschen, `204` (auch ohne Stand) |

Parameter des Downloads: `format` (Pflicht: `csv`, `json`, `vcard`), `columns` (Pflicht, mit Komma getrennt, jede Spalte bekannt und nur einmal), `status` (`active` Standard, `left`, `all`), `sep` (`,` Standard, `;`; URL-kodiert als `%3B`). Jeder Parameter höchstens einmal. Fehler antworten `400 {"error":"invalid","fields":{"<parameter>":"required\|unknown\|empty\|duplicate\|repeated"}}`, nie mit den abgelehnten Werten; eine Query, die sich nicht lesen lässt (etwa ein unkodiertes `;`), mit `"query":"invalid"`, damit kein Parameter stillschweigend wegfällt.

## Prüfprotokoll und Logs

Jeder Download schreibt **vor** dem ersten Byte genau einen Eintrag `export.members` (Auslöser `user/<konto-id>`, kein Ziel, Details `format`, `columns`, `status` und `count` = Zahl der Mitglieder zu diesem Zeitpunkt). Ohne Eintrag kein Export. Namen und Mitglieds-IDs stehen nie in den Details; `check` schreibt nichts. Siehe [Prüfprotokoll](datenschutz/pruefprotokoll.md).

Logs nennen bei einem abgebrochenen Download nur Format, Stufe (`read` oder `write`) und ob die Verbindung abbrach, nie Namen, Mitglieds-IDs oder Dateiinhalte. Bricht das Lesen mitten im Export ab, bricht der Kern die Verbindung ab, damit der Browser einen Fehler zeigt statt einer scheinbar vollständigen Liste.

## Technik

Paket `core/internal/clubexport` (Prüfung, Schreiber, Assistenten-Stand, API, Schreibtisch-Quelle), Verdrahtung in `core/cmd/vos-core/clubexport_wiring.go`, Tabelle `export_wizard` (Migration `0032_export_wizard.sql`), Oberfläche `web/app/src/pages/admin-export.tsx` mit `lib/club-export.ts`. Kein neues Recht und keine neue Abhängigkeit.

## Später

XLSX, Rollen und Rollenzuordnungen, Kalender (iCalendar), Moduldaten über einen SDK-Vertrag, CLI `vos export members`, ein eigenes Recht zum Exportieren, Kontaktfelder in der vCard, sobald der Kern sie speichert.
