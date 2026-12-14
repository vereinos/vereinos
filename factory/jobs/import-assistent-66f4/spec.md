# Import-Assistent: Mitgliederliste aus CSV (Teil a, ohne KI)

## Ziel
Vereine, die von Excel, OpenJVerein o. Ä. umsteigen, müssen ihre Mitglieder heute einzeln anlegen. Danach lädt ein Admin eine CSV-Datei hoch, ordnet die Spalten zu (mit Vorschlag nach Spaltennamen), sieht eine Vorschau mit allen Fehlern und Duplikaten und bestätigt den Import, der ganz oder gar nicht erfolgt. Die Datei wird nirgends gespeichert.

## Umfang
- **Paket `core/internal/clubimport`** (Gegenstück zu `clubexport`, gleicher Aufbau: `clubimport.go`, `csv.go`, `http.go`, `wizard.go`, `desk.go`, Tests daneben), verdrahtet in `core/cmd/vos-core/clubimport_wiring.go`.
- **CSV-Leser** (nur Standardbibliothek, `encoding/csv`): Trennzeichen `;`, `,` oder Tab, automatisch aus der Kopfzeile erkannt oder vorgegeben; Kodierung UTF-8 (BOM wird entfernt), ungültiges UTF-8 wird als Windows-1252 gelesen (kleine Tabelle im Paket, Excel-Standard in DE). Erste Zeile ist immer die Kopfzeile.
- **Grenzen** (Konstanten): Datei höchstens 2 MiB (`http.MaxBytesReader`), höchstens 5000 Datenzeilen, 50 Spalten, 200 Zeichen je Zelle. Überschreitung: 413 bzw. 422 mit Code, ohne Inhalt.
- **Zielfelder:** `given_name`, `family_name`, `joined_on` (Pflicht), `left_on`, `status` (optional). Datumsformate `YYYY-MM-DD` und `TT.MM.JJJJ`. `status` (`active`/`left`, `aktiv`/`ausgetreten`) wird nur geprüft: `left` ohne Austrittsdatum oder Widerspruch zum Datum ist ein Fehler, denn der Status ergibt sich aus `left_on`. Eine Spalte `id` wird nie übernommen (neue IDs). Damit lässt sich eine Export-CSV von `/verwaltung/export` unverändert wieder importieren.
- **Vorschlag der Zuordnung:** deterministisch über eine Synonymliste je Feld (normalisiert: klein, ohne Leer-/Sonderzeichen), z. B. `vorname|firstname|given_name`, `nachname|name|familienname|lastname`, `eintritt|eintrittsdatum|mitgliedseit|joined_on`, `austritt|left_on`, `status`. Jedes Feld höchstens einer Spalte; nicht zugeordnete Spalten werden ignoriert.
- **Prüfung je Zeile** mit den Regeln von `members` (Namen, Datum, `left_on` ≥ `joined_on`), zusätzlich `retention_expired`, wenn die Löschfrist nach Austritt schon abgelaufen ist (solche Daten dürfen wir nicht mehr anlegen).
- **Duplikate:** Schlüssel = Vorname + Nachname (Unicode-gefaltet, Leerraum zusammengefasst) + Eintritt. Doppelt in der Datei → Fehler `duplicate_in_file`. Schon im Register → Zeile wird als „bereits vorhanden“ übersprungen, kein Fehler.
- **`members.Service.Import(ctx, by, []ImportMember) (created, skipped int, err error)`**: eine Transaktion; prüft Duplikate gegen das Register innerhalb der Transaktion, legt an (inkl. `left_on`), schreibt je Mitglied `member.create` mit Detail `source=import`. Ein Fehler → Rollback, nichts angelegt.
- **API unter `/api/v1/club-import`**, Recht `core.members.write`, `Cache-Control: no-store`:
  - `POST /members/preview` (multipart: `file`, optional `mapping` als JSON, `sep`) → Kopfzeile, Zuordnung (vorgeschlagen oder übergeben), Anzahl Zeilen/gültig/Fehler/Duplikate, Fehlerliste (Zeilennummer, Feld, Code, Originalzellen; höchstens 100 Einträge), erste 5 Zeilen als Muster, `digest` (SHA-256 über Zuordnung + normalisierte Zeilen).
  - `POST /members` (dasselbe + `digest`) → nur mit frisch bestätigter Sitzung (403 `reauth_required`); prüft neu, `409 digest_mismatch` wenn Datei/Zuordnung abweichen, `422` wenn noch Fehler; sonst Import und `200 {created, skipped}`.
  - `GET/PUT/DELETE /wizard` wie beim Export.
- **Prüfprotokoll:** `import.members` mit `count_created`, `count_skipped`, `columns` (Zielfelder), `rows`; in derselben Transaktion wie der Import. Keine Namen, keine Dateinamen.
- **Assistenten-Stand** (Migration `0034_import_wizard.sql`, wie `export_wizard`: je Konto, ≤ 2 KB, 90 Tage, Bereinigung beim Start): nur Schritt, Trennzeichen und Zuordnung (Zielfeld → Spaltenüberschrift, je ≤ 100 Zeichen). Die Datei nicht – nach „Später“ muss sie erneut gewählt werden.
- **Oberfläche** `web/app`: Seite `/verwaltung/import` (Eintrag in der Verwaltung neben Export), Schreibtisch-Quelle `core.import` („Import fortsetzen“). i18n `de` + `en`.
- **Doku:** `docs/import.md`, `docs/datenschutz/import.md` (Zweck, Daten, Löschfrist), Verweis in `docs/mitglieder.md` und `docs/schreibtisch.md`.

## Nicht im Umfang
XLSX (Export-Teil b liefert nur einen Schreiber, keinen Leser); KI-Vorschlag; Aktualisieren vorhandener Mitglieder; Import anderer Datenarten (Rollen, Kontakte, Kalender); CLI `vos import`; gespeicherte Zuordnungsdateien.

## Akzeptanzkriterien
1. Tabellentests für den CSV-Leser: `;`/`,`/Tab-Erkennung, BOM, Windows-1252 (`Müller` aus Byte `0xFC`), Anführungszeichen mit Zeilenumbruch, leere Zeilen werden übersprungen.
2. Tabellentests für den Vorschlag: `Vorname;Nachname;Eintritt` und die Kopfzeile des eigenen CSV-Exports werden vollständig zugeordnet; unbekannte Spalten bleiben frei.
3. Eine mit `/api/v1/club-export/members?format=csv` erzeugte Datei importiert in ein leeres Register alle Mitglieder mit gleichen Namen, Daten und Status (Rundlauf-Test).
4. Datei mit einer fehlerhaften Zeile (z. B. `31.02.2024`): Vorschau nennt Zeile, Feld, Code; `POST /members` antwortet 422; das Register ist unverändert.
5. Fehler in der Mitte des Imports (Test-Hook im Store) → Rollback, 0 Mitglieder, kein `import.members`-Eintrag.
6. Zeile, die schon im Register ist, wird übersprungen und in `skipped` gezählt; doppelte Zeile in der Datei ist ein Fehler.
7. Grenzen: 2 MiB + 1 Byte → 413; 5001 Zeilen → 422 `too_many_rows`; Zelle > 200 Zeichen → Fehler der Zeile.
8. Ohne `core.members.write` → 403; ohne frische Sitzung `POST /members` → 403 `reauth_required`; abweichender `digest` → 409.
9. Prüfprotokoll und Logs enthalten nach einem Import keinen Namen und kein Datum aus der Datei (Test mit Log-Puffer, wie in `members/log_test.go`).
10. Kein Schreibzugriff auf das Dateisystem beim Upload: multipart wird mit `MultipartReader` gelesen, nicht mit `ParseMultipartForm` (kein Temp-File), per Test/Review geprüft.
11. Assistent: „Später“ speichert Stand, Schreibtisch zeigt „Import fortsetzen“; „Jetzt nicht“ löscht ihn (Wiring-Test wie `clubexport_wiring_test.go`).
12. vitest für die Seite (Schritte, Fehlerliste, Bestätigungsdialog); `./scripts/check` und `./scripts/browsercheck --core` grün (360 px, hell/dunkel, axe).

## Sicherheit & Datenschutz
- Recht `core.members.write`; Import nur mit frisch bestätigter Sitzung (zweiter Faktor), wie der Export.
- Die Datei lebt nur im Speicher der Anfrage und im Browser; kein Temp-File, kein Cache, keine Speicherung. Die Vorschau-Antwort enthält Zellen nur fehlerhafter Zeilen und 5 Musterzeilen, `no-store`.
- Logs und Prüfprotokoll: nur Zahlen, Feldnamen, Fehlercodes. Fehler von `members` nie mit Wert einpacken.
- Assistenten-Stand: keine personenbezogenen Daten, Löschfrist 90 Tage bzw. mit dem Konto.
- Bereits über die Löschfrist hinaus ausgetretene Personen werden abgewiesen (Datensparsamkeit).
- Nur Kern-intern; Module sind nicht beteiligt. CSV-Injektion ist beim Import kein Thema (Werte werden als Text gespeichert), die Namensregeln von `members` gelten.

## Bedienung
Drei Schritte, je „Zurück“, „Weiter“, „Später“, „Jetzt nicht“:
1. **Datei:** Datei wählen (nur `.csv`), Hinweis auf Grenzen und dass die Datei nicht gespeichert wird; Trennzeichen „automatisch“ (änderbar).
2. **Zuordnung:** je Zielfeld eine Auswahl der Spaltenüberschriften, vorbelegt aus dem Vorschlag, Pflichtfelder markiert, darunter die 5 Musterzeilen.
3. **Vorschau:** Zusammenfassung („120 Zeilen: 115 neu, 3 bereits vorhanden, 2 Fehler“), Fehlertabelle mit Zeilennummer und verständlichem Text je Code. „Importieren“ nur ohne Fehler; davor ggf. Dialog „Bitte bestätigen“. Danach Ergebnis mit Link zur Mitgliederliste; der gespeicherte Stand wird gelöscht.
Alle Texte über i18n (de + en), Material-3-Tokens, keine festen Farben.

## Vorbild
OpenJVerein-Import (Spaltenzuordnung per Auswahlliste, Vorschau) und unser eigener Export-Assistent (`clubexport`: Stand, Schreibtisch, frische Bestätigung, Prüfprotokoll ohne Namen). Der `digest` setzt Architektur Abschnitt 5 um: der Mensch bestätigt genau das, was deterministisch läuft.

## Später
- XLSX-Leser (eigener Job; nur Standardbibliothek `archive/zip` + `encoding/xml`).
- KI-Vorschlag der Zuordnung über das KI-Gateway (#26), Aufgabe `import.mapping`, nur Kopfzeile + pseudonymisierte Muster, gekennzeichnet.
- Zuordnung als Datei speichern und wiederverwenden; CLI `vos import members`.
- Aktualisieren vorhandener Mitglieder statt Überspringen; weitere Datenarten.
