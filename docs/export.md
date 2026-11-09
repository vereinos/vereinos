# Export von Mitgliederliste, Rollen und Rollenzuordnungen

Vorstände und Admins brauchen Vereinsdaten auch außerhalb von VereinOS: in Excel oder LibreOffice, im Adressbuch, zur Übergabe an den Kassenwart oder für eine Prüfung „wer hat welche Rolle“. Der Export-Assistent unter **Verwaltung → Export** (`/verwaltung/export`) lädt sie als Datei herunter, mit möglichst wenigen Spalten. Er ist getrennt von der [Auskunft](datenschutz/auskunft.md), die alle Daten einer einzelnen Person sammelt.

Datenschutz (Zweck, Daten, Löschfrist des Assistenten-Stands): [Verarbeitungsverzeichnis: Export](datenschutz/export.md).

## Datenarten und Rechte

Jede Datenart braucht das Recht, mit dem man dieselben Daten schon in der Oberfläche sieht. Rollenzuordnungen nennen Personen und brauchen deshalb beide Rechte.

| Datenart | Recht | Zeilen | Formate | Prüfprotokoll |
| --- | --- | --- | --- | --- |
| Mitgliederliste (`members`) | `core.members.read` | ein Mitglied je Zeile, nach Nachname, Vorname, ID; Filter `status` | XLSX, CSV, JSON, vCard | `export.members` |
| Rollen (`roles`) | `core.roles.read` | eine Rolle je Zeile, nach ID | XLSX, CSV, JSON | `export.roles` |
| Rollenzuordnungen (`role_assignments`) | `core.roles.read` **und** `core.members.read` | eine Zuordnung je Zeile, nach Rollen-ID, Nachname, Vorname, Konto-ID | XLSX, CSV, JSON | `export.role_assignments` |

## Bedienung

Der Eintrag „Export“ in der Verwaltung ist sichtbar mit `core.members.read` oder `core.roles.read`. Der Assistent hat drei Schritte, jeder mit „Zurück“, „Weiter“, „Später“ und „Jetzt nicht“:

1. **Datenart:** nur die Arten, die das Konto exportieren darf (Tabelle oben). Wer die Art wechselt, bekommt deren Vorauswahl an Spalten; ein Format, das die neue Art nicht hat (vCard), wird zu XLSX.
2. **Spalten und Filter:** ein Kontrollkästchen je Spalte der Art (mindestens eine). Vorausgewählt ist nur das Nötigste, nie eine ID. Nur bei der Mitgliederliste gibt es den Status „Nur aktive Mitglieder“ (Standard), „Nur ausgetretene Mitglieder“ oder „Alle Mitglieder“. Ein Hinweis nennt, was personenbezogen ist: bei Mitgliedern jede Spalte, bei Rollenzuordnungen die Zuordnung selbst (sie zeigt, wer welche Funktion hat); Rollen nennen keine Personen.
3. **Format:** XLSX („für Excel und LibreOffice“, an erster Stelle und vorgewählt), CSV, JSON und nur bei Mitgliedern vCard; bei CSV das Trennzeichen (Semikolon ist in deutscher Oberfläche vorgewählt, sonst Komma). Davor steht eine Zusammenfassung wie „Spalten: Rolle, Vorname und Nachname. Format XLSX“.

**Herunterladen** fragt zuerst den Kern (`/<art>/check`). Ist die letzte Bestätigung zu alt, öffnet sich der Dialog „Bitte bestätigen“ (Passkey oder Code); wer abbricht, bleibt im Assistenten, nichts wird heruntergeladen. Danach lädt der Browser die Datei, und ein gespeicherter Stand des Assistenten wird gelöscht.

**Später** speichert Datenart, Schritt und Auswahl für das eigene Konto. Der [Schreibtisch](schreibtisch.md#coreexport) zeigt dann unter „Offene Assistenten“ die Karte „Export fortsetzen“, solange das Konto die Rechte der gespeicherten Art hat; „Weiter“ öffnet Schritt und Auswahl wieder. Darf das Konto die gespeicherte Art nicht mehr exportieren, beginnt der Assistent von vorn. **Jetzt nicht** löscht den Stand: im Assistenten führt es zurück zur Verwaltung, auf der Karte des Schreibtischs verschwindet die Karte mit dem Hinweis, dass der Export jederzeit unter „Verwaltung → Export“ zu finden ist.

## Spalten

Vorausgewählte Spalten sind **fett**.

**Mitgliederliste**

| Spalte | Inhalt |
| --- | --- |
| **`given_name`** | Vorname |
| **`family_name`** | Nachname |
| `joined_on` | Eintrittsdatum (`YYYY-MM-DD`) |
| `left_on` | Austrittsdatum, leer (JSON: `null`) ohne Austritt |
| **`status`** | `active` oder `left` am Tag des Exports (ein Austritt in der Zukunft zählt noch als aktiv) |
| `id` | Mitglieds-ID (UUID) |

**Rollen** – wie die Rollen-API: nur die gespeicherten Rechte. Die eingebaute Rolle `admin` hat alle Rechte, ohne sie zu speichern; sie steht mit `builtin` = `true` und leeren `rights` in der Liste.

| Spalte | Inhalt |
| --- | --- |
| `id` | Rollen-ID |
| **`name`** | Name der Rolle |
| `builtin` | `true` für eingebaute Rollen, sonst `false` |
| **`rights`** | gespeicherte Rechte, sortiert; in XLSX und CSV mit Leerzeichen getrennt in einer Zelle, in JSON als Array |

**Rollenzuordnungen** – die Namen kommen über das Konto (`accounts.member_id` → Mitglied). Ein Konto ohne Mitglied (etwa ein Admin-Konto) hat leere Namen und eine leere Mitglieds-ID.

| Spalte | Inhalt |
| --- | --- |
| `role_id` | Rollen-ID |
| **`role_name`** | Name der Rolle |
| **`given_name`** | Vorname des Mitglieds hinter dem Konto |
| **`family_name`** | Nachname des Mitglieds hinter dem Konto |
| `member_id` | Mitglieds-ID |
| `account_id` | Konto-ID |

Nicht gewählte Spalten erscheinen in keinem Format.

## Formate

Alle Formate werden mit der Go-Standardbibliothek geschrieben, seitenweise gelesen (höchstens 500 Mitglieder bzw. Zuordnungen je Abfrage; Rollen auf einmal, es sind wenige) und direkt in die Antwort geschrieben; die ganze Liste liegt nie im Speicher, und auf dem Server bleibt keine Datei. Der Dateiname ist `<art>-YYYY-MM-DD.<endung>` mit `members`, `roles` oder `role-assignments`.

- **XLSX** (`.xlsx`, `application/vnd.openxmlformats-officedocument.spreadsheetml.sheet`): minimales SpreadsheetML (ECMA-376) mit genau fünf Einträgen in fester Reihenfolge: `[Content_Types].xml`, `_rels/.rels`, `xl/workbook.xml`, `xl/_rels/workbook.xml.rels`, `xl/worksheets/sheet1.xml`. Ein Blatt, benannt nach der Datenart; erste Zeile die Spaltenschlüssel in der gewählten Reihenfolge. Geschrieben nur mit `archive/zip` und `encoding/xml`; das Blatt geht Zeile für Zeile in den Zip-Eintrag.
  - **Schutz vor Formeln:** Jede Zelle ist ein Inline-Text (`t="inlineStr"`, `<is><t xml:space="preserve">…</t></is>`), nie eine Formel (`<f>`), Zahl oder ein Datum. `=HYPERLINK(…)`, `-1+1` oder `@SUM(A1)` stehen deshalb als Text in der Zelle, ohne vorangestelltes `'`. Zeichen, die XML nicht erlaubt (etwa U+0001), werden zu U+FFFD.
  - **Reproduzierbar:** Deflate, Änderungszeit aller Einträge 1980-01-01 00:00, kein Zeitstempel, keine Programmversion, keine Dokumenteigenschaften (`docProps`), keine Formatvorlagen, Makros oder externen Bezüge: Gleiche Daten ergeben byte-gleiche Dateien.
- **CSV** (`.csv`, `text/csv; charset=utf-8`): UTF-8 mit Byte Order Mark, damit Excel die Umlaute erkennt; Zeilenende CRLF; Kopfzeile mit den Spaltenschlüsseln in der gewählten Reihenfolge; Trennzeichen `,` oder `;`. Felder mit Trennzeichen, Anführungszeichen oder Zeilenumbruch werden nach RFC 4180 gequotet. **Schutz vor Formel-Injektion:** Beginnt eine Zelle mit `=`, `+`, `-`, `@`, Tab oder Wagenrücklauf, steht ein `'` davor (aus `=HYPERLINK(…)` wird `'=HYPERLINK(…)`). `builtin` als `true`/`false`.
- **JSON** (`.json`): `{"format":"<name>","exported_at":"<RFC 3339, UTC>","columns":[…],"<liste>":[{…}]}` mit `vereinos.members-export.v1` und `members`, `vereinos.roles-export.v1` und `roles` oder `vereinos.role-assignments-export.v1` und `assignments`. Jede Zeile hat genau die gewählten Schlüssel in der Reihenfolge von `columns`; `builtin` ist ein Wahrheitswert, `rights` ein Array.
- **vCard** (nur Mitglieder, `.vcf`, `text/vcard; charset=utf-8`): vCard 4.0 nach RFC 6350, je Mitglied `BEGIN`, `VERSION:4.0`, `KIND:individual`, `FN`, `N`, `END`; Zeilenende CRLF, `\`, `,`, `;` und Zeilenumbrüche escapt, Zeilen über 75 Oktette gefaltet (ohne ein Zeichen zu teilen). Die Spaltenauswahl gilt hier nicht, die Karte enthält nur den Namen: Der Kern speichert keine Kontaktdaten. `UID:urn:uuid:<id>` nur, wenn die Spalte `id` gewählt ist.

## API

Präfix `/api/v1/club-export`, jede Antwort `Cache-Control: no-store`. Ohne Anmeldung `401 unauthenticated`, ohne Recht `403 forbidden`.

| Endpunkt | Recht | Antwort |
| --- | --- | --- |
| `GET /members?format=&columns=&status=&sep=` | `core.members.read` | Die Datei mit `Content-Disposition: attachment; filename="members-YYYY-MM-DD.<xlsx\|csv\|json\|vcf>"`, `X-Content-Type-Options: nosniff` und `Content-Security-Policy: sandbox`. Braucht eine frisch bestätigte Sitzung, sonst `403 reauth_required`. |
| `GET /roles?format=&columns=&sep=` | `core.roles.read` | Ebenso, `roles-YYYY-MM-DD.<xlsx\|csv\|json>` |
| `GET /role-assignments?format=&columns=&sep=` | `core.roles.read` und `core.members.read` | Ebenso, `role-assignments-YYYY-MM-DD.<xlsx\|csv\|json>` |
| `GET /<art>/check?…` | wie die Art | Dieselbe Prüfung ohne Daten: `204`. Die Seite fragt hier zuerst, damit der Bestätigungsdialog vor dem Download kommt. Ebenfalls nur in frischer Sitzung. |
| `GET /wizard` | `core.members.read` oder `core.roles.read` | Der gespeicherte Stand des eigenen Kontos oder `null` (`200`) |
| `PUT /wizard` | ebenso | Stand speichern: `{"kind":"members\|roles\|role_assignments","step":0–2,"columns":[…],"status":"active\|left\|all","format":"xlsx\|csv\|json\|vcard","sep":",\|;"}`, `200` mit dem Gespeicherten. `columns` und `format` müssen zur Art passen; `status` und `sep` bleiben bei jeder Art gespeichert. Nur `application/json` (sonst `415`), höchstens 2 KB (sonst `400 too_large`), unbekannte Felder `400 invalid_body`, ungültige Werte `400 invalid` mit Feldcodes. `columns` darf leer sein. Stände aus der Zeit vor Rollen und XLSX bleiben gültig. |
| `DELETE /wizard` | ebenso | Stand löschen, `204` (auch ohne Stand) |

Parameter des Downloads: `format` (Pflicht, eines der Formate der Art), `columns` (Pflicht, mit Komma getrennt, jede Spalte der Art und nur einmal), `status` (nur bei `/members`: `active` Standard, `left`, `all`; bei den anderen Arten ist schon `status=` ein Fehler), `sep` (`,` Standard, `;`; URL-kodiert als `%3B`). Jeder Parameter höchstens einmal. Fehler antworten `400 {"error":"invalid","fields":{"<parameter>":"required\|unknown\|empty\|duplicate\|repeated"}}`, nie mit den abgelehnten Werten und nie mit `500`; eine Query, die sich nicht lesen lässt (etwa ein unkodiertes `;`), mit `"query":"invalid"`, damit kein Parameter stillschweigend wegfällt.

## Prüfprotokoll und Logs

Jeder Download schreibt **vor** dem ersten Byte genau einen Eintrag mit der Aktion der Art (Auslöser `user/<konto-id>`, kein Ziel, Details `format`, `columns` und `count` = Zahl der Zeilen zu diesem Zeitpunkt; bei Mitgliedern zusätzlich `status`). Ohne Eintrag kein Export. Namen, Mitglieds- und Konto-IDs stehen nie in den Details; `check` schreibt nichts. Siehe [Prüfprotokoll](datenschutz/pruefprotokoll.md).

Logs nennen bei einem abgebrochenen Download nur Art, Format, Stufe (`read` oder `write`) und ob die Verbindung abbrach, nie Namen, IDs oder Dateiinhalte. Bricht das Lesen mitten im Export ab, bricht der Kern die Verbindung ab, damit der Browser einen Fehler zeigt statt einer scheinbar vollständigen Liste.

## Technik

Paket `core/internal/clubexport` (Datenarten, Prüfung, Schreiber mit `xlsx.go`, Assistenten-Stand, API, Schreibtisch-Quelle). Rollen und Zuordnungen liest es über ein schmales Interface aus `roles.Service`: `ListRoles`, `ListAssignments(limit, offset)` (eine Abfrage mit Join auf Konten und Mitglieder, ohne `auth` oder `members` zu importieren) und `CountAssignments`. Verdrahtung in `core/cmd/vos-core/clubexport_wiring.go`, Tabelle `export_wizard` (Migration `0032_export_wizard.sql`; der Stand ist JSON, die neuen Arten brauchen keine Migration), Oberfläche `web/app/src/pages/admin-export.tsx` mit `lib/club-export.ts`. Kein neues Recht und keine neue Abhängigkeit.

## Später

Kalender (iCalendar, CSV/XLSX), CLI `vos export members|roles|role-assignments`, Moduldaten über einen SDK-Vertrag, ein eigenes Recht zum Exportieren, XLSX-Formatierung (fette, fixierte Kopfzeile, Spaltenbreiten), Kontaktfelder in der vCard, sobald der Kern sie speichert.
