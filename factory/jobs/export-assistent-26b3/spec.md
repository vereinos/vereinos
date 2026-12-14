# Export-Assistent Teil a: Mitgliederliste als CSV, JSON und vCard

## Ziel
Vorstände und Admins brauchen die Mitgliederliste außerhalb von VereinOS (Tabellenkalkulation, Adressbuch, Übergabe an den Kassenwart), haben heute aber nur die DSGVO-Auskunft für eine einzelne Person. Danach führt ein kleiner Assistent durch Datenart, Spalten, Filter und Format und lädt die Liste herunter, mit möglichst wenigen Spalten, frischer Bestätigung und einem Eintrag im Prüfprotokoll.

## Umfang
- **Neues Kern-Paket `core/internal/clubexport`** (getrennt von `dataexport`, das bleibt die Auskunft für eine Person), verdrahtet in `core/cmd/vos-core` wie `dataexport_wiring.go`.
- **Datenart `members`** aus `members.Service`. Spalten: `given_name`, `family_name`, `joined_on`, `left_on`, `status`, `id`. Vorauswahl: `given_name`, `family_name`, `status`. Filter `status` = `active` (Standard) | `left` | `all`. Sortierung Nachname, Vorname, ID. Gelesen wird seitenweise (`ListOptions`, `MaxLimit`) und direkt in die Antwort geschrieben, nie die ganze Liste im Speicher.
- **Formate** (nur Standardbibliothek):
  - `csv`: `encoding/csv`, UTF-8 mit BOM (Excel), Trennzeichen `sep` = `,` | `;` (Oberfläche: `;` bei `de`, sonst `,`), Kopfzeile mit den Spaltenschlüsseln. Schutz vor Formel-Injektion: Zellen, die mit `=`, `+`, `-`, `@`, Tab oder CR beginnen, bekommen ein vorangestelltes `'`.
  - `json`: `{"format":"vereinos.members-export.v1","exported_at":…,"columns":[…],"members":[{…}]}`, nur die gewählten Schlüssel.
  - `vcard`: vCard 4.0 (RFC 6350), je Mitglied `BEGIN/VERSION/KIND:individual/FN/N/END`, CRLF, Escaping nach RFC 6350, Zeilenfaltung bei 75 Oktetten. Spaltenauswahl gilt hier nicht (nur Name; der Kern speichert keine Kontaktdaten). `UID` nur, wenn `id` gewählt ist.
- **API** (Präfix `/api/v1/club-export`, `Cache-Control: no-store`):
  - `GET /members?format=&columns=&status=&sep=`: Download mit `Content-Disposition: attachment; filename="members-YYYY-MM-DD.<csv|json|vcf>"`, passendem `Content-Type`, `X-Content-Type-Options: nosniff`. Unbekanntes Format, unbekannte oder leere Spalten, doppelte Spalten: 400 mit Fehlercode.
  - `GET /members/check?…`: gleiche Prüfung ohne Daten, 204. Die Seite fragt zuerst hier, bestätigt bei Bedarf neu (Reauth-Dialog wie `data-export-panel.tsx`) und lässt dann den Browser herunterladen (Muster von `dataexport`).
  - `GET|PUT|DELETE /wizard`: Stand des Assistenten je Konto für „Später“ (nur Datenart, Format, Spalten, Filter, Schritt; höchstens 2 KB, streng validiert).
- **Migration nötig** (nächste freie Nummer, vom Orchestrator vergeben, voraussichtlich 0032): Tabelle `export_wizard(account_id PRIMARY KEY REFERENCES accounts ON DELETE CASCADE, state TEXT NOT NULL, updated_at)`.
- **Schreibtisch-Quelle `core.export`**: Karte im Abschnitt Assistenten, wenn ein gespeicherter Stand existiert und das Konto `core.members.read` hat; URL `/verwaltung/export`, „Weiter“ und „Jetzt nicht“.
- **Oberfläche**: Seite `/verwaltung/export` (Eintrag in der Verwaltung, sichtbar mit `core.members.read`), Assistent in 3 Schritten: 1. Datenart (vorerst nur „Mitgliederliste“), 2. Spalten und Filter, 3. Format und Herunterladen. Texte de + en in `web/app/src/locales`.
- **Doku**: `docs/export.md` (Bedienung, API, Formate) und `docs/datenschutz/export.md` (Zweck, Daten, Löschfrist des Assistenten-Stands); Verweis in `docs/schreibtisch.md`.

## Nicht im Umfang
XLSX, Rollen/Zuordnungen, Kalender (iCalendar), Moduldaten, CLI-Befehl, KI-Unterstützung, Import, geplante oder wiederkehrende Exporte, Ablage der Datei auf dem Server.

## Akzeptanzkriterien
1. Ohne Anmeldung 401; ohne `core.members.read` 403; mit Recht, aber ohne frische Sitzung lehnen `/members` und `/members/check` ab wie `dataexport` (`member(true, …)`) – Tests tabellengetrieben.
2. CSV mit `columns=family_name,given_name&status=active&sep=;` enthält BOM, Kopfzeile in genau dieser Reihenfolge und nur aktive Mitglieder in der festgelegten Sortierung; ausgetretene erscheinen nur bei `left`/`all`.
3. Ein Name `=HYPERLINK(…)` bzw. `-1+1` steht in der CSV als `'=HYPERLINK(…)` bzw. `'-1+1`; Name mit `;`, `"` und Zeilenumbruch wird korrekt gequotet (Test).
4. JSON enthält nur die gewählten Schlüssel; nicht gewählte Spalten (z. B. `id`) kommen in keinem Format vor.
5. vCard: gültiges 4.0 je Mitglied, `N`/`FN` richtig escapt (`,` `;` `\`), Zeilen über 75 Oktette gefaltet, CRLF; `UID` nur mit `id` (Test gegen festen Erwartungstext).
6. Ungültige Parameter (Format `xlsx`, Spalte `email`, leere oder doppelte Spalten, `sep=|`) liefern 400, nie 500.
7. Jeder erfolgreiche Download schreibt genau einen Prüfprotokoll-Eintrag `export.members` mit Akteur und Details `format`, `columns`, `status`, `count` – ohne Namen oder Mitglieds-IDs. `check` schreibt keinen.
8. Logs enthalten bei Erfolg und Fehler keine Namen, keine Mitglieds-IDs und keine Dateiinhalte (Test mit Log-Puffer wie `members/log_test.go`).
9. Export von 10 000 Mitgliedern läuft seitenweise; Test zeigt, dass mehr als eine Seite gelesen wird und das Ergebnis vollständig ist.
10. Assistent: „Später“ speichert den Stand (PUT), der Schreibtisch zeigt die Karte, „Weiter“ öffnet Schritt und Auswahl wieder; „Jetzt nicht“ löscht den Stand (DELETE), die Karte verschwindet und ein Hinweis sagt, wo der Export zu finden ist; nach erfolgreichem Download wird der Stand gelöscht (vitest).
11. `PUT /wizard` mit unbekannten Feldern, Spalten oder > 2 KB: 400. Stände älter als 90 Tage werden beim Lesen und beim Start des Kerns gelöscht; Konto löschen entfernt den Stand (Test).
12. `./scripts/check` grün; `./scripts/browsercheck --core` für `/verwaltung/export` ohne Befund (360 px/Desktop, hell/dunkel, axe).

## Sicherheit & Datenschutz
- Recht `core.members.read` (zeigt dieselben Daten schon in der Liste) plus frisch bestätigte Sitzung für jeden Download, weil ein Massenexport personenbezogener Daten das Haus verlässt. Kein neues Recht in Teil a.
- Datensparsamkeit: kleinste sinnvolle Vorauswahl, Hinweis im Schritt 2, dass jede Spalte personenbezogen ist; `id` nicht vorausgewählt.
- Nichts wird auf dem Server abgelegt; Antwort `no-store`. Der Assistenten-Stand enthält keine personenbezogenen Daten (nur Schlüssel), Zweck „Assistent fortsetzen“, Löschfrist 90 Tage, bei Abschluss, „Jetzt nicht“ oder Kontolöschung sofort. Eintrag im Verarbeitungsverzeichnis des Kerns (`records`).
- Prüfprotokoll nach `docs/datenschutz/pruefprotokoll.md`; Details nur Feldnamen und Zahlen.
- Modulgrenzen unberührt: nur Kerndaten, kein Modulaufruf.

## Bedienung
- Assistent mit „Zurück“, „Weiter“, „Später“ und „Jetzt nicht“ auf jedem Schritt; Material-3-Tokens aus `web/ui`, keine festen Farben; jeder Text über i18n (de + en).
- Schritt 2: Kontrollkästchen je Spalte mit Klartext-Bezeichnung, Status als Auswahl; mindestens eine Spalte nötig. Schritt 3: Formate als Radiogruppe mit kurzer Erklärung („für Tabellenkalkulation“, „für andere Programme“, „für Adressbücher, nur Namen“); bei CSV Trennzeichen wählbar.
- Vor dem Download Zusammenfassung („N Spalten, Status aktiv, Format CSV“); bei fehlender Bestätigung Reauth-Dialog, Abbruch lässt den Assistenten stehen.

## Vorbild
OpenJVerein: Mitgliederauswertung mit frei wählbaren Spalten und Export nach CSV – übernommen werden Spaltenauswahl und Statusfilter. hitobito: Export der Personenliste als CSV/vCard aus der Listenansicht.

## Später
- **Teil b:** XLSX (eigener Schreiber mit `archive/zip` + `encoding/xml`, kein Fremdpaket), Rollen und Rollenzuordnungen, Kalender als iCalendar/CSV.
- **Teil c:** Moduldaten über einen SDK-Vertrag (`/vos/bulk-export` o. ä. mit Datenarten im Manifest), Auswahl im Schritt 1.
- CLI `vos export members …` mit gleicher API; eigenes Recht `core.data.export`, falls Vereine Lesen und Exportieren trennen wollen; KI-Hilfe beim Spaltenzuschnitt; Kontaktfelder in vCard, sobald der Kern sie speichert.
