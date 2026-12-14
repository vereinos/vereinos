# Imkerei 3e-iii: DATEV-Export der Verkäufe (EXTF-Buchungsstapel)

## Ziel
Gewerbliche Imkerinnen und Imker buchen in eigenen Programmen bzw. beim Steuerbüro; VereinOS schreibt keine Rechnungen (Entscheidung 2026-11-19). Bisher müssen sie die Verkäufe aus der CSV von Hand übertragen. Danach laden sie für einen Zeitraum einen DATEV-Buchungsstapel (EXTF) herunter, den DATEV und kompatible Programme direkt einlesen, mit vorbelegten, prüfbaren Konten aus SKR03 oder SKR04.

## Umfang
- **Migration `0024_datev_settings.sql`** (Modul imkerei): Tabelle `datev_settings` (`owner_sub` PK, `chart` `SKR03|SKR04`, Konten `cash`, `bank`, `revenue_0`, `revenue_7`, `revenue_19` als TEXT mit 4 Ziffern, `advisor_number` NULL oder 1001–9999999, `client_number` NULL oder 1–99999, `confirmed` 0/1, `updated_at`), STRICT. Ohne Zeile gelten die Vorgaben des gewählten Rahmens (Standard SKR03), `confirmed=0`.
- **Vorgaben** (Konstanten mit Quelle im Kommentar, „bitte prüfen“): SKR03 Kasse 1000, Bank 1200, Erlöse 7 % 8300, 19 % 8400, 0 % (Kleinunternehmer § 19 UStG) 8195; SKR04 Kasse 1600, Bank 1800, 4300, 4400, 4185. Erlöskonten sind Automatikkonten, daher kein BU-Schlüssel. Kontenwechsel SKR03↔SKR04 setzt alle Konten auf die Vorgaben des neuen Rahmens zurück.
- **Store** `store/datev.go`: `DatevSettings`/`PutDatevSettings`; in `/vos/export` (neben `SalesSettings`) und `/vos/erase` (Liste in `members.go:757`) aufnehmen.
- **Schreiber** `internal/datev/` (neues Paket, nur Standardbibliothek): CP1252-Kodierer mit eigener Tabelle (ASCII, Latin-1 0xA0–0xFF, 0x80–0x9F u. a. €, „ “ ‚ ‘ – —); nicht abbildbare Zeichen werden `_`. Zeile 1 Header Version 700, Kategorie 21, „Buchungsstapel“, Formatversion 13, erzeugt am, Berater-/Mandantennummer (leer, wenn nicht gesetzt), WJ-Beginn = 1.1. des Jahres (Annahme: Wirtschaftsjahr = Kalenderjahr), Sachkontenlänge 4, Datum von/bis, Bezeichnung „VereinOS Imkerei“, Buchungstyp 1, Festschreibung 0, WKZ EUR; volle Feldzahl des Headers. Zeile 2 alle Spaltenüberschriften des Buchungsstapels in DATEV-Reihenfolge; jede Datenzeile hat dieselbe Feldzahl. Trenner `;`, Text in `"` (verdoppelt), Dezimalkomma ohne Tausenderpunkt, CRLF.
- **Buchungen**: je Verkauf und Steuersatz eine Zeile aus den vorhandenen `VatTotal`s: Umsatz = Brutto (positiv), Soll/Haben `S`, Konto = Geldkonto (CASH → Kasse, CARD/TRANSFER → Bank), Gegenkonto = Erlöskonto des Satzes, Belegdatum TTMM (Ortszeit `VOS_TIMEZONE`), Belegfeld 1 = Belegnummer (`B2026-00012`), Buchungstext „Verkauf <Beleg>“ bzw. „Storno <Beleg> zu <Original>“ (max. 60 Zeichen, nie Käufername). **Storno** = Gegenbuchung am Storno-Datum: dieselben Konten mit `H`, Betrag positiv. **Zahlart NONE** (Geschenk/Eigenverbrauch) wird nicht exportiert: Bewertung (Teilwert/Selbstkosten, § 6 Abs. 1 Nr. 4 EStG, § 10 Abs. 4 UStG) und Abgrenzung Entnahme vs. Geschenk an Kunden lassen sich aus den Daten nicht ableiten; die Antwort nennt ihre Anzahl. Steuersätze außer 0/7/19 % → 400 mit den Belegnummern.
- **API** (Recht `imkerei.verkauf`): `GET/PUT /api/sales/datev/settings` (Antwort mit `defaults` des Rahmens und `confirmed`); `GET /api/sales/datev?from=&to=` → `text/csv; charset=windows-1252`, Dateiname `EXTF_Buchungsstapel_<von>_<bis>.csv`, Kopf `X-Imkerei-Skipped: <n>`. Zeitraum höchstens innerhalb eines Kalenderjahres (DATEV: ein Stapel je Wirtschaftsjahr), Routen vor `/api/sales/{id}` registrieren.
- **Oberfläche** `web/imkerei`: auf `/sales` neben „CSV herunterladen“ der Link „DATEV-Export“ (nur wenn `commercial`), ohne Netz aus mit Grund wie die CSV; in `pages/sales/settings.tsx` Abschnitt „DATEV“ (Kontenrahmen, fünf Konten, Berater-/Mandantennummer, Hinweis „Vorbelegt – bitte mit dem Steuerbüro prüfen“ bis `confirmed`, Knopf „Konten geprüft, speichern“). i18n de+en.
- **Doku**: README Abschnitt „DATEV-Export“ (Konten, Storno, NONE, Quellen), Hilfe-Text; `module.json` Version `2026.11.18`; imkerei-Eintrag aus `packaging/module-images.json` entfernen (`packaging/pins_test.go` anpassen, falls es ihn erwartet).

## Nicht im Umfang
Rechnungen, Debitorenkonten/OPOS, Geldtransitkonto für Karte, Entnahme-/Geschenkbuchungen, Wirtschaftsjahr ≠ Kalenderjahr, Belegbilder, DATEV-Schnittstelle online (Buchungsdatenservice), golang.org/x/text.

## Akzeptanzkriterien
1. Golden-Test: fester Datensatz (bar 7 %, Karte 19 %, Überweisung gemischt 7+19 %, Storno, NONE) ergibt byte-genau eine erwartete Datei in `testdata/`; Header beginnt `"EXTF";700;21;"Buchungsstapel";13;`, Header- und Spaltenzahl entsprechen den Konstanten mit Quellenangabe, alle Datenzeilen haben die Spaltenzahl der Überschrift.
2. Tabellentest CP1252: `ä ö ü ß € „ “ –` ergeben die richtigen Bytes, `✓` und Emoji `_`; die Datei ist nie gültiges UTF-8 mit BOM.
3. Storno erscheint als `H`-Zeile mit gleichem Betrag und gleichen Konten am Storno-Datum; Summe Soll − Haben je Konto über Original+Storno ist 0.
4. NONE-Verkäufe fehlen in der Datei, `X-Imkerei-Skipped` zählt sie; die Oberfläche zeigt den Hinweis.
5. SKR04 gewählt → Konten 1600/1800/4300/4400/4185 in der Datei; Rahmenwechsel setzt die Konten zurück; eigene Konten (4 Ziffern) werden übernommen, andere Werte → 400.
6. Berater-/Mandantennummer leer → Header-Felder leer; gesetzt und außerhalb der Bereiche → 400.
7. Zeitraum über einen Jahreswechsel oder `from > to` → 400; ohne Recht 403, fremde Verkäufe tauchen nie auf (Test mit zwei Personen).
8. `/vos/export` enthält die DATEV-Einstellungen, `/vos/erase` löscht sie (Test).
9. vitest: Link nur bei `commercial`, ohne Netz deaktiviert mit Grund; Einstellungen speichern und Hinweis „bitte prüfen“ verschwindet nach Bestätigung.
10. `./scripts/check` grün; `./scripts/browsercheck` für `/sales` und Einstellungen ohne Befunde (360 px, hell/dunkel, axe).

## Sicherheit & Datenschutz
Nur Recht `imkerei.verkauf`, nur eigene Verkäufe (`owner_sub`). Die Datei enthält keine Käuferdaten, nur Belegnummer, Datum, Betrag, Konten. Berater-/Mandantennummer sind Einstellungen der Person, gehen in Export/Löschen mit, nie in Logs. Keine neue Abhängigkeit. Löschfrist: Einstellungen leben, solange die Person das Modul nutzt (erase).

## Bedienung
Kein Assistent; Einstellungsabschnitt mit klarer Vorbelegung und „bitte prüfen“, Export als gewöhnlicher Download-Link mit Zeitraum der Verkaufsliste. Alle Texte über i18n (de, en), Material-3-Tokens.

## Vorbild
Header/Feldfolge nach DATEV-Formatbeschreibung (developer.datev.de, „DATEV-Format – Header“ und Schnittstellenvorgaben dtvf); Konten nach DATEV-Kontenrahmen SKR03/SKR04 (Kasse/Bank/Erlöse 19 % bestätigt über taxfix.de, selbststaendigkeit.de, Lexware-Hilfe; Erlöse 7 % 8300/4300 und Kleinunternehmer 8195/4185 aus den DATEV-Kontenrahmen-PDFs beim Bau nochmals gegenprüfen). Formatversion 13 (Beispiel im DATEV-Portal); manche Programme nennen noch 12.

## Später
Entnahme/Geschenk buchen (SKR03 1880 an 8915/8910, SKR04 2130 an 4610/4620) mit Wertangabe; Geldtransitkonto für Karte; abweichendes Wirtschaftsjahr; Kostenstellen; Export über die Kern-Exporte (`provides.exports`).
