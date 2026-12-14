# Imkerei 1d-ii: Bestandsbuch drucken, CSV je Jahr und Betriebsdaten

## Ziel
Seit 1d-i speichert das Modul Erwerb und Anwendung von Tierarzneimitteln (Art. 108 VO (EU) 2019/6), gibt sie aber nur als JSON aus. Bei einer Kontrolle braucht die Halterin oder der Halter das Buch auf Papier oder als Tabelle, mit Name, Anschrift und Registriernummer im Kopf. Nach diesem Job gibt es je Kalenderjahr eine druckbare, serverseitig gerenderte Seite und eine CSV. Die Betriebsdaten pflegt die Person selbst im Modul. Was fehlt, steht im Druck als Linie zum Ausfüllen von Hand.

## Umfang
- **Betriebsdaten** `GET`/`PUT /api/holding/profile` (Recht `imkerei.nachweise.drucken`, auch für `PUT`; `PUT` mit Same-Origin-Prüfung wie alle Schreibzugriffe). Es gibt genau einen Datensatz je Person (`owner_sub` = Sitzung), ohne `apiaryId` und ohne Zugriff für Helfer.
  - **Form** wie `beekeeperProfileSchema`/`beekeeperProfileResponseSchema` von Stockkarte (11 Felder, unbekannte Felder `400`).
  - **Gespeichert und gedruckt** werden nur `holderName` (200), `street` (200), `postalCode` (20), `city` (100) und `registrationNumber` (50). Die Werte werden getrimmt, leer wird `null`. `PUT` ersetzt alle Felder, ein fehlendes Feld wird `null`.
  - **Datensparsam:** `phone`, `email`, `diseaseFundName`, `diseaseFundNumber`, `veterinaryOffice` und `association` braucht das Bestandsbuch nicht. Die Antwort enthält sie immer als `null`. Ein nicht leerer Wert ergibt `400` („<field> is not supported yet“), wie `ingredients` in 1d-i.
  - `GET` ohne Datensatz liefert alle Felder als `null` (kein `404`).
- **Migration** `0010_holding_profiles.sql` (`STRICT`): `holding_profiles(owner_sub PRIMARY KEY, holder_name, street, postal_code, city, registration_number, updated_at)`. 0001–0009 bleiben unverändert.
- **Jahr in der Vereinszone:** Neu ist `Store.Location()`. Jahr Y umfasst `[1.1.Y 00:00, 1.1.Y+1 00:00)` in `VOS_TIMEZONE` und wird über `MedicineRecords` mit `to` = Ende minus 1 ns abgefragt. Alle Tagesangaben in HTML und CSV (Datum, `withdrawalUntil`, Ablaufdatum, „Erstellt am“) werden in dieser Zone zu Kalendertagen.
- **Ausgabe** `GET /api/inventory/medicine-records/{file}` (Recht `imkerei.nachweise.drucken`).
  - **Pfad:** `{file}` muss zu `^([0-9]{4})\.(html|csv)$` passen, sonst `404`. Ein Jahr außerhalb 2000 … aktuelles Jahr + 1 ergibt `400`.
  - **Inhalt:** wie die JSON-Ausgabe, einschließlich der eigenen gesperrten Einträge (`held:true`), ohne eigene Markierung. Sie gehören ins Buch der Halterin, und die Angaben nach Art. 108 sind dieselben.
- **HTML** (neues Paket `internal/report`, `html/template`, Texte de/en, Sprache aus `ui.Lang`, keine Skripte). Aufbau wie `MedicineRecordsPrint` von Stockkarte:
  - **Kopf:** Titel „Bestandsbuch Tierarzneimittel“, „Kalenderjahr Y“ und „Erstellt am“. Darunter Name, Anschrift (Straße, PLZ Ort) und Registriernummer. Fehlt ein Wert, steht dort eine gepunktete Linie (`<span class="fill" aria-label="von Hand ausfüllen">`).
  - **Tabelle „Anwendungen“:** Datum, Bienenstand / Volk, Präparat, Menge mit Einheit, Charge (fehlt: „fehlt“), Wartezeit bis (fehlt: „unbekannt“), Anwender (fehlt: „—“).
  - **Tabelle „Erwerb und Korrekturen“:** Datum, Art (Kauf/Korrektur), Präparat, Menge, Charge, Lieferant, Verfallsdatum.
  - Leere Tabellen zeigen den Leertext von Stockkarte.
  - **Fuß:** der Rechtshinweis (Art. 108, fünf Jahre aufbewahren) und Linien für „Ort, Datum“ und „Unterschrift Tierhalter“.
  - **Print-CSS** als konstanter `<style>`-Block: A4 hochkant, `thead` wiederholt sich auf jeder Seite, keine Zeile wird umbrochen. Nur am Bildschirm erscheint der Hinweis „Mit Strg+P drucken oder als PDF speichern“.
  - Zahlen erscheinen im Format der Sprache (de: Komma), Tage als `02.01.2026` (de) bzw. `2026-01-02` (en).
- **CSV** (`internal/report`): 13 Spalten und Reihenfolge wie `buildMedicineRecordsCsv`.
  - **Spalten:** Art, Datum, Präparat, Menge, Einheit, Charge, Lieferant, Verfallsdatum, Bienenstand, Volk, Wartezeit bis, Anwender, Bemerkung. Kopfzeile in der Sprache der Anfrage.
  - **Format:** UTF-8 mit BOM, `;` als Trenner, CRLF. Felder mit `;`, `"`, CR oder LF stehen in Anführungszeichen. Sortiert nach Datum, Tage als ISO-Datum in der Vereinszone. Mengen stehen ungerundet mit Punkt, wie Stockkarte.
  - **Formel-Schutz:** Beginnt ein Textfeld mit `=`, `+`, `-`, `@`, Tab oder CR, kommt ein `'` davor. Das gilt nicht für die Zahlen, die das Modul selbst formatiert, etwa negative Korrekturen.
- **Header:**
  - **HTML:** `text/html; charset=utf-8`, `Content-Security-Policy: default-src 'none'; style-src 'sha256-<Hash des CSS>'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'`. Dazu `X-Content-Type-Options: nosniff`, `Cache-Control: no-store` und `Referrer-Policy: no-referrer`.
  - **CSV:** `text/csv; charset=utf-8` und `Content-Disposition: attachment; filename="bestandsbuch-tierarzneimittel-Y.csv"` (en: `medicine-records-Y.csv`), dieselben Schutz-Header.
- **Pflicht-Endpunkte:**
  - `/vos/export` bekommt `holdingProfile` (Objekt mit den 5 Feldern und `updatedAt`, sonst `null`).
  - `/vos/erase` löscht den Datensatz in derselben Transaktion. Er wird nicht gesperrt, denn die Sperren brauchen ihn nicht.
  - `/vos/records` bekommt den Eintrag `holding_profiles`.
- **Dateien:**
  - Neu: `internal/store/holding.go`, `internal/api/holding.go`, `internal/api/records.go`, `internal/report/` (HTML, CSV, Texte), alle mit Tests und Golden-Dateien.
  - Angepasst: `store/store.go` (`Location`), `store/members.go` (Export/Erase), `api/server.go`, `api/vos.go`, `README.md` (Stand, API, Bestandsbuch, Betriebsdaten, Rollen, Datenarten).

## Nicht im Umfang
React-Oberfläche, Assistent für die Betriebsdaten, die übrigen Betriebsdaten-Felder, Völkermeldung und andere Dokumente, Markierung „entfällt“, Tierärztin oder Tierarzt (Art. 108 Abs. 2 lit. g), Wirkstoffe, PDF-Erzeugung im Server, Kern-Code (`core/`, `sdk/`), neue Abhängigkeiten.

## Akzeptanzkriterien
1. `./scripts/check` ist grün, `TestImports` gilt weiter. `TestMigration0010`: Eine 0009-DB behält alle Zeilen, `user_version` ist 10.
2. Betriebsdaten (tabellengetrieben):
   - `PUT` mit `"  Erika  "` speichert `Erika`, `""` wird `null`. Ein zu langer Wert, ein unbekanntes Feld oder ein nicht leeres `phone` ergeben `400`.
   - `GET` ohne Datensatz liefert 11 × `null`.
   - Person B sieht nach `PUT` von A weiterhin nur `null`.
   - Ohne `drucken` kommt `403`, ein `PUT` von fremder Herkunft ebenfalls `403`.
3. Golden-Tests für `2026.html` (de, mit vollständigen Betriebsdaten) und `2026.html` (en, ohne Betriebsdaten: drei Linien `class="fill"`). Dazu `2026.csv` (de) mit Erwerb, negativer Korrektur, Behandlung ohne Charge und Wartezeit und einem gesperrten Eintrag.
4. Vereinszone: Eine Behandlung am `2025-12-31T23:30:00Z` steht mit `Europe/Berlin` in `2026.csv` als `2026-01-01` und fehlt in `2025.csv`. Mit `UTC` ist es umgekehrt.
5. Escaping und Formel-Schutz:
   - Ein Mittelname `<script>alert(1)</script>` erscheint im HTML nur maskiert.
   - Der Lieferant `=HYPERLINK("x")` steht in der CSV als `"'=HYPERLINK(""x"")"`.
   - Die Korrektur `-5` bleibt `-5`.
6. Header:
   - Die CSP des HTML enthält den SHA-256 genau des ausgelieferten `<style>`-Inhalts (Test rechnet nach), und die Seite enthält kein `<script`.
   - Die CSV hat `Content-Disposition: attachment` mit dem Dateinamen der Sprache.
7. Pfad: `2026.pdf` und `26.csv` ergeben `404`, `1999.csv` `400`. Ohne `drucken` kommt `403`. Ein Helfer sieht in Druck und CSV nichts von fremden Ständen.
8. `/vos/export` enthält `holdingProfile`. Nach `/vos/erase` ist die Zeile weg, und `GET` liefert `null`-Felder. `/vos/records` führt `holding_profiles`, der Manifest-/Records-Test ist grün.
9. Log-Test mit Markern in Name, Straße und Registriernummer: Keiner steht im Log, Fehlertexte nennen keinen Wert.

## Sicherheit & Datenschutz
- **Neue Datenart `holding_profiles`:** Name, Anschrift und Registriernummer des Halters, wie die Person sie einträgt.
  - **Zweck:** Kopf von Nachweisen der eigenen Bienenhaltung (Bestandsbuch nach Art. 108 VO (EU) 2019/6).
  - **Rechtsgrundlage:** wie `recordDuty`.
  - **Empfänger:** nur die Person selbst. Den Ausdruck gibt sie selbst an die Behörde weiter.
  - **Löschfrist:** bis die Person die Werte leert oder `/vos/erase` sie löscht.
- **Keine Kern-Schnittstelle für Anschriften:** Der Kern gibt keine Mitglieder-Anschrift heraus. Maßgeblich ist der beim Veterinäramt registrierte Halter.
- **Zugriff:** Profil und Ausgaben nur mit `imkerei.nachweise.drucken` und nur auf eigene Daten (`owner_sub`, `accessCTE` wie in 1d-i). Gesperrte Einträge sieht nur die Person selbst.
- **Ausgabe:**
  - HTML nur über `html/template` mit strenger CSP, ohne Skripte und ohne fremde Ressourcen, mit `no-store`. Das Druckbild enthält Name und Anschrift.
  - CSV mit Formel-Schutz.
  - `administeredBy` bleibt ein Anzeigename, nie die Kennung.
- **Logs:** keine Profilwerte, Mittelnamen, Chargen oder Lieferanten. **Modulgrenzen:** keine Kern-Importe, kein Netzzugriff.

## Bedienung
Es gibt noch keine React-Oberfläche (Etappe 2), also auch keinen Assistenten. Die Druckseite ist eine einfache, serverseitig gerenderte Seite ohne Navigation. Alle Texte stehen in `internal/report` auf de und en; die Sprache kommt aus `Accept-Language`. Fehlertexte der API bleiben englisch in NestJS-Form.

## Vorbild
Aus Stockkarte (nur gelesen):
- `shared-schemas/holding/holding.schema.ts` und `holding.controller.ts` (Betriebsdaten)
- `compliance/print/medicine-records-print.tsx`, `print-sheet.tsx` und `placeholder.tsx` (`DocValue`: Linie zum Ausfüllen)
- `inventory/medicine-records-csv.ts` und die Texte in `locales/*/compliance.json` und `inventory.json`

Wir übernehmen Spalten, Texte und das CSV-Format. Neu sind die Vereinszone statt UTC-Tagen, der Formel-Schutz, das serverseitige Rendern und die verkleinerten Betriebsdaten.

## Später
- [ ] Oberfläche (Etappe 2): Betriebsdaten-Assistent mit „Später“/„Jetzt nicht“, Jahresauswahl und Links auf Druck und CSV.
- [ ] Weitere Betriebsdaten (Tierseuchenkasse, Veterinäramt, Telefon) für Völkermeldung und Wanderschild, „entfällt“ je Angabe.
- [ ] Spalte Tierärztin oder Tierarzt (Art. 108 Abs. 2 lit. g); Korrekturen als Storno.
- [ ] Backlog: Die Zeile „enger Endpunkt für Name und Anschrift des Halters“ (Folgen aus modul-mitglieder-api-b8d8) entfällt für die Imkerei.
