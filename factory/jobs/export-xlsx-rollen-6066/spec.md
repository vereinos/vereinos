# Export-Assistent Teil b-i: XLSX sowie Rollen und Rollenzuordnungen

## Ziel
Vorstände bekommen die Mitgliederliste heute als CSV, JSON oder vCard; viele Vereine arbeiten aber in Excel/LibreOffice, wo CSV mit Umlauten und Trennzeichen stolpert, und sie brauchen für Übergaben und Prüfungen auch „wer hat welche Rolle“. Danach bietet der Assistent XLSX als Format und Rollen sowie Rollenzuordnungen als weitere Datenarten, mit denselben Schutzregeln wie Teil a.

## Umfang
- **Paket `core/internal/clubexport`** wird erweitert (kein neues Paket, keine Migration: der Assistenten-Stand ist JSON in `export_wizard.state`).
- **Datenarten** (jede mit eigenen Spalten, Vorauswahl, Recht, Audit-Aktion):
  - `members` (wie bisher, `core.members.read`, `export.members`).
  - `roles`: eine Zeile je Rolle, sortiert nach ID. Spalten `id`, `name`, `builtin`, `rights`; Vorauswahl `name`, `rights`. `rights` wie die Rollen-API (nur gespeicherte Rechte; die eingebaute Rolle `admin` steht mit `builtin=true` und leerem `rights`). Recht `core.roles.read`, Aktion `export.roles`. Kein Filter.
  - `role_assignments`: eine Zeile je Zuordnung, sortiert nach Rollen-ID, Nachname, Vorname, Konto-ID. Spalten `role_id`, `role_name`, `given_name`, `family_name`, `member_id`, `account_id`; Vorauswahl `role_name`, `given_name`, `family_name`. Namen über `accounts.member_id` → `members`; Konto ohne Mitglied ergibt leere Namen. Rechte `core.roles.read` **und** `core.members.read` (Namen), Aktion `export.role_assignments`. Kein Filter.
  - Gelesen wird seitenweise; dafür bekommt `roles.Service` eine Lesemethode `ListAssignments(ctx, limit, offset)` (eine SQL-Abfrage mit Join, wie `roles` schon `accounts`/`members` liest, ohne `auth`/`members` zu importieren). `clubexport` spricht Rollen über ein schmales Interface an, wie heute `MemberSource`.
- **Format `xlsx`** für alle Datenarten, eigener Schreiber `xlsx.go`, nur `archive/zip` + `encoding/xml`:
  - Minimales SpreadsheetML: `[Content_Types].xml`, `_rels/.rels`, `xl/workbook.xml`, `xl/_rels/workbook.xml.rels`, `xl/worksheets/sheet1.xml`; ein Blatt, Name = Datenart; Kopfzeile mit den Spaltenschlüsseln.
  - **Formelschutz:** jede Zelle ist `t="inlineStr"` (`<is><t xml:space="preserve">…</t></is>`), nie `<f>`, nie Zahlen-/Datumstypen; dadurch wird `=…` nie als Formel gelesen und braucht kein `'`. In XML unzulässige Steuerzeichen werden durch U+FFFD ersetzt (Escaping über `encoding/xml`).
  - **Reproduzierbar:** feste Dateireihenfolge, Deflate, Änderungszeit aller Einträge fest 1980-01-01 00:00 (`zip.FileHeader.Modified`), kein Zeitstempel und keine Programmversion im Inhalt: gleiche Daten ergeben gleiche Bytes.
  - Gestreamt: `sheet1.xml` wird zeilenweise in den Zip-Eintrag geschrieben, nie die ganze Liste im Speicher. `Content-Type: application/vnd.openxmlformats-officedocument.spreadsheetml.sheet`, Endung `.xlsx`.
- **Weitere Formate je Datenart:** `csv` (mit `defuse` wie bisher) und `json` für alle; `vcard` nur für `members`. JSON: `vereinos.roles-export.v1` mit Schlüssel `roles`, `vereinos.role-assignments-export.v1` mit `assignments`; `rights` dort als Array, in CSV/XLSX mit Leerzeichen getrennt in einer Zelle; `builtin` als `true`/`false`.
- **API** (Präfix unverändert): `GET /roles`, `/roles/check`, `/role-assignments`, `/role-assignments/check` mit `format`, `columns` (bei CSV `sep`); `status` nur bei `/members`, sonst 400. Dateiname `<art>-YYYY-MM-DD.<ext>` (`roles`, `role-assignments`). Prüfung je Datenart (Spaltenmenge, erlaubte Formate). Audit-Details wie Teil a: `format`, `columns`, `count` (bei Mitgliedern zusätzlich `status`).
- **Assistent-Stand:** `kind` erlaubt `members` | `roles` | `role_assignments`; `columns` wird gegen die Spalten der Art geprüft, `format` gegen deren Formate. Gespeicherte Stände aus Teil a bleiben gültig. Die Schreibtisch-Karte erscheint, wenn das Konto das Recht der gespeicherten Art hat.
- **Oberfläche** `web/app/src/pages/admin-export.tsx`, `lib/club-export.ts`: Eintrag in der Verwaltung sichtbar mit `core.members.read` oder `core.roles.read`. Schritt 1 zeigt nur Arten, die das Konto exportieren darf; Schritt 2 Spalten der Art (Statusfilter nur bei Mitgliedern); Schritt 3 bietet XLSX an erster Stelle („für Excel und LibreOffice“), vCard nur bei Mitgliedern. Texte de + en.
- **Doku:** `docs/export.md` (Arten, XLSX, API), `docs/datenschutz/export.md` (Rollenzuordnungen sind personenbezogen).

## Nicht im Umfang
Kalender, CLI `vos export`, eigenes Recht `core.data.export`, Moduldaten, XLSX-Formatierung (fette Kopfzeile, Spaltenbreiten, fixierte Zeile), mehrere Blätter je Datei, Import.

## Akzeptanzkriterien
1. Rechte tabellengetrieben: `/roles` ohne `core.roles.read` 403; `/role-assignments` mit nur einem der beiden Rechte 403; ohne frische Sitzung `reauth_required` – jeweils auch für `/check`.
2. XLSX-Test: Datei mit `archive/zip` öffnen, alle fünf Einträge vorhanden, jede XML-Datei mit `encoding/xml` parsebar; Kopfzeile und Zeilen enthalten genau die gewählten Spalten in Reihenfolge.
3. Ein Name `=HYPERLINK("x")`, `-1+1`, `@SUM(A1)` steht unverändert als `inlineStr`; `sheet1.xml` enthält kein `<f` und kein `t="n"` bzw. Zelle ohne `t`. Name mit `<`, `&`, `"` und Steuerzeichen U+0001 ergibt gültiges XML.
4. Reproduzierbar: zwei Exporte derselben Daten zu verschiedenen Zeitpunkten liefern byte-gleiche XLSX (Test); alle Zip-Einträge tragen 1980-01-01.
5. Rollen-Export (CSV/JSON/XLSX) gegen festen Erwartungstext: `admin` mit `builtin=true`, eigene Rolle mit sortierten Rechten.
6. Zuordnungen: Namen erscheinen über das Konto; Konto ohne Mitglied mit leeren Namen; nicht gewählte Spalten (`account_id`, `member_id`) kommen in keinem Format vor. Seitenweises Lesen mit kleiner `PageSize` vollständig (Test).
7. Ungültig → 400, nie 500: `format=vcard` bei Rollen, `status=` bei Rollen, Spalte `given_name` bei `/roles`, Spalte `rights` bei `/members`.
8. Je erfolgreichem Download genau ein Audit-Eintrag mit passender Aktion, ohne Namen, Konto- oder Mitglieds-IDs; Logs ohne Namen/IDs (Log-Puffer-Test wie Teil a).
9. Wizard: `PUT` mit `kind=roles` und Mitglieder-Spalten 400; alter Stand `kind=members` wird weiter gelesen; Schreibtisch-Karte nur mit Recht der gespeicherten Art (Test).
10. vitest: Schritt 1 zeigt nur erlaubte Arten; Formatwahl blendet vCard außer bei Mitgliedern aus; „Später“/„Jetzt nicht“ wie Teil a.
11. Manuell: erzeugte `members-….xlsx` öffnet sich ohne Reparaturhinweis in LibreOffice Calc (und, wenn verfügbar, Excel); Umlaute korrekt.
12. `./scripts/check` grün; `./scripts/browsercheck --core` für `/verwaltung/export` ohne Befund.

## Sicherheit & Datenschutz
- Je Art das Recht, mit dem man dieselben Daten schon in der Oberfläche sieht; Zuordnungen mit Namen brauchen beide Rechte. Jeder Download frisch bestätigt, `no-store`, `nosniff`, `sandbox`-CSP wie Teil a.
- Rollenzuordnungen verraten Funktionen von Personen: im Hinweis von Schritt 2 als personenbezogen benennen; Vorauswahl ohne IDs.
- Nichts auf dem Server abgelegt; Assistenten-Stand weiter nur Schlüssel, 90 Tage. `records`-Eintrag des Kerns um die neuen Datenarten ergänzen.
- XLSX ohne Formeln, Makros, externe Bezüge oder Metadaten (kein `docProps`), damit keine Kontodaten in Dateieigenschaften landen.
- Modulgrenzen unberührt: nur Kerndaten.

## Bedienung
Assistent wie Teil a mit „Zurück“, „Weiter“, „Später“, „Jetzt nicht“; Material-3-Tokens aus `web/ui`; jeder Text über i18n (de + en), inklusive Spaltenbezeichnungen der neuen Arten und Formaterklärung XLSX.

## Vorbild
OpenJVerein und hitobito exportieren Listen nach Excel; hitobito zusätzlich Rollen je Gruppe. Übernommen: XLSX als Hauptformat für Tabellen, Rollenliste mit Personen. Bei der Formelsicherheit gehen wir weiter (nur Inline-Text).

## Später
- **Teil b-ii:** Kalender (persönlich/Verein) als iCalendar und CSV/XLSX; CLI `vos export members|roles|role-assignments` mit denselben Optionen, Datei nach `--out` oder stdout, frische Bestätigung über den bestehenden TOTP-Ablauf der CLI (`reauth_required` wie bei `vos roles assign`).
- Eigenes Recht `core.data.export`, sobald ein Verein Lesen und Exportieren trennen will (heute keine klare Begründung).
- XLSX-Formatierung (Kopfzeile fett/fixiert, Spaltenbreiten), Moduldaten (Teil c).
