# Export-Assistent Teil c-iii (#28): Bestandsbuch der Imkerei und Assistent mit Modulrecht

## Ziel
Imkerinnen und Imker mit dem Recht `imkerei.nachweise.drucken` bekommen ihr Bestandsbuch heute nur jahresweise als Druck oder feste CSV aus dem Modul. Danach liefert die Imkerei das Bestandsbuch als zweite Art im Export-Assistenten (XLSX/CSV/JSON, frei gewählte Spalten). Außerdem erreicht ein Konto, das **nur** ein Modulrecht einer Exportart hat (z. B. eine Halterin ohne Kern-Rechte), den Assistenten unter `/verwaltung/export`. Bisher sah es ihn nicht.

## Umfang
- **Manifest** `modules/imkerei/module.json`: zweite Art `medicine_records` in `provides.exports`, Name „Bestandsbuch (Tierarzneimittel)“/„Veterinary medicine record“, Recht `imkerei.nachweise.drucken`. Spalten (de/en): `entry_type` (Art; Code `PURCHASE`/`ADJUSTMENT`/`TREATMENT`, sprachneutral wie `status` der Völkerliste), `date`, `product` (Mittel), `quantity` (Zahl, ungerundet, oder `null`), `unit`, `supplier` (Lieferant, `personal`), `lot_number`, `expiry_date`, `apiary`, `hive`, `duration`, `withdrawal_days`, `withdrawal_until`, `administered_by` (angewendet von, `personal`), `held` (aufbewahrt, bool). Vorausgewählt: `entry_type`, `date`, `product`, `quantity`, `unit`, `lot_number`, `apiary`, `hive`. Notizen und Betriebsdaten sind **nicht** dabei (wie Druck und CSV). Versionsstand der Imkerei auf die nächste Kalenderversion setzen.
- **Store** `modules/imkerei/internal/store/medicineexport.go` (`MedicineExport(ctx, actor, columns, cursor, limit)`): gleiche Datenbasis wie `MedicineRecords`, aber ohne Zeitraum: Erwerb und Korrekturen der eigenen `TREATMENT`-Posten, Behandlungen an Völkern **eigener** Stände (`role = 'OWNER'`, keine Freigaben), dazu die eigenen gesperrten Einträge (`held = true`). Daten `YYYY-MM-DD` in der Zeitzone des Vereins (Ablaufdatum wie gespeichert). Felder ohne Bezug zur Zeile sind `null` (z. B. `supplier` bei Behandlungen, `apiary` bei Erwerb).
  - Annahme: Reihenfolge nach Zeitpunkt (UTC, wie gespeichert), dann Erwerb/Korrektur vor Behandlung, dann Quell-ID. Keyset-Cursor über genau diesen Schlüssel (base64url, ≤ 256 Zeichen, `^[A-Za-z0-9_.~-]{1,256}$`). 500 Zeilen je Seite, `total` = alle Einträge. Das Buch einer Person ist durch die Aufbewahrungsfrist begrenzt. Es darf deshalb je Seite ganz gelesen und im Speicher sortiert werden, wenn das einfacher ist als eine UNION-Abfrage.
  - `administered_by`: Anzeigename aus dem aktuellen Verzeichnis-Schnappschuss, sonst `null`, nie die Kennung. Gesperrte Behandlungen haben keinen Verfasser (`null`).
- **Endpunkt** `modules/imkerei/internal/api/clubexport.go`: `GET /vos/club-export/medicine_records` neben `hives`, mit denselben Fehlern nach `vos-club-export.v1` (unbekannte/doppelte Spalte, kaputter Cursor ⇒ 400 `invalid`; andere Art ⇒ 404).
- **Zeitraum:** Der Vertrag bekommt **keinen** Filter. Exportiert wird das ganze vorhandene Buch, nach Datum filtert man in der Tabelle. Das amtliche Jahresbuch bleiben Druckansicht und CSV des Moduls.
- **Kern** `core/internal/clubexport/http.go`: `anyRight`/`WizardRights` wird durch eine abgeleitete Prüfung ersetzt. Den Assistenten (`GET/PUT/DELETE /wizard`) öffnet, wer **alle Rechte mindestens einer Art mit Recht** hat, also einer Kern-Art mit `Rights` oder einer aktiven Modulart (ohne `upstream` zählt sie nicht). Der Kalender (ohne Recht) öffnet ihn allein nicht, wie heute. `GET /kinds` liefert zusätzlich `"wizard": true|false` nach derselben Regel. Antwort sonst unverändert.
- **Oberfläche** `web/app`:
  - Neuer Hook `useExportAccess()` (in `lib/club-export.ts` oder `components/`): `true` bei `EXPORT_RIGHTS`/Admin ohne Netzaufruf. Hat das Konto mindestens ein Recht außerhalb von `core.*`, lädt er einmal `/kinds` und nimmt `wizard`. Bei Fehler gilt `false` (fail closed). Ergebnis im Kontext, damit nicht jede Komponente neu lädt.
  - `app.tsx`: Route `/verwaltung/export` hinter `RequireExport` statt `RequireRight anyOf={EXPORT_RIGHTS}`. Route `/verwaltung` (Übersicht) offen bei `ADMIN_RIGHTS` **oder** Exportzugang.
  - `settings-menu.tsx`: Eintrag „Verwaltung“ auch bei Exportzugang. `destinations.ts`/Übersicht: Kachel Export nach Exportzugang statt `EXPORT_RIGHTS`. Ein Konto nur mit Modulrecht sieht in der Verwaltung nur Übersicht und die Kachel Export.
  - `ADMIN_RIGHTS` und `access.AdminRights` bleiben unverändert, keine Modulrechte darin. Der Kommentar „Module rights never count“ nennt die Ausnahme Export.
  - Hinweis im Assistenten bei personenbezogenen Spalten wie in c-ii, mit Text für Lieferant/angewendet von über i18n.
- **Browsercheck** `web/e2e/flows/core/export.spec.ts`: Die Art Bestandsbuch erscheint in der Liste (Manifest kommt wie in c-ii über die Route ohne Container), mit Vorauswahl und Zusatz „personenbezogen“ an Lieferant und angewendet von. Kein Download, kein Konto nur mit Modulrecht im Browser.
- **Doku**: `docs/export.md` (Bestandsbuch, kein Zeitraum, Zugang mit Modulrecht), `modules/imkerei/README.md` (Abschnitt „Export für den Verein“), `docs/datenschutz/imkerei.md` (Zweck Export, keine neue Speicherung).

## Nicht im Umfang
Zeitraum- oder sonstige Filter im Vertrag; Tierärztin/Tierarzt-Spalte (wird nicht erfasst); übersetzte Codes; vereinsweites Bestandsbuch mit Admin-Recht; Verwaltungslink in der Kern-Topbar der Modulseiten (`core/internal/topbar`) für Konten nur mit Modulrecht; echter Imkerei-Container im `browsercheck --core`; Kern-Migration.

## Akzeptanzkriterien
1. `vos module validate modules/imkerei/module.json` und `./scripts/check` grün.
2. `conformtest.ClubExport` läuft für `medicine_records` (alle Spalten, umgekehrte Reihenfolge, eine Spalte, unbekanntes Subject ⇒ `total` 0, ohne Token abgewiesen). Der bestehende Lauf für `hives` bleibt grün.
3. Store-Test (tabellengetrieben): Erwerb, Korrektur, Behandlung und gesperrte Einträge erscheinen mit richtigen Zellen. Behandlungen an **geteilten** oder fremden Ständen erscheinen nie. Eine Helferin mit Freigabe bekommt das Buch der Halterin nicht. Notizen werden nie geliefert. `withdrawal_until` = Datum + Tage, ohne Wartezeit `null`. Ein Eintrag 00:30 am 1. Januar Ortszeit hat das neue Datum.
4. Paging: 1 201 Einträge (gemischt) ergeben drei Seiten ohne Lücke oder Doppel in stabiler Reihenfolge, `total` = 1 201. Kaputter Cursor ⇒ 400 `invalid`.
5. `administered_by` ist der Anzeigename aus dem Verzeichnis oder `null`, nie eine Kennung (Test mit unbekanntem Subject).
6. Kern-Test: Ein Konto nur mit `imkerei.nachweise.drucken` (aktive Imkerei) bekommt `GET /wizard` 200 und `/kinds` mit `wizard: true` und nur `imkerei.medicine_records` plus Kalender. Ein Konto ohne Recht bekommt 403 und `wizard: false`. Mit `core.members.read` verhält sich alles wie bisher. Ist das Modul inaktiv, gilt sein Recht nicht.
7. vitest: `useExportAccess` ruft `/kinds` nicht auf bei Konten nur mit `core.*`-Rechten. Mit Modulrecht und `wizard: true` öffnen Route, Menüeintrag und Kachel. Bei `wizard: false` oder Fehler bleibt alles zu (Seite „Kein Zugriff“).
8. `./scripts/browsercheck --core --flow core/export` grün (360 px/Desktop, hell/dunkel, axe, CSP) mit Bestandsbuch in der Artenliste. i18ncheck grün (de + en).

## Sicherheit & Datenschutz
- Recht `imkerei.nachweise.drucken` und frische Bestätigung prüft der Kern (c-i). Das Modul begrenzt per `subject` auf die **eigenen** Bestände (Halterin, `owner_sub` bzw. Rolle OWNER), wie das Bestandsbuch in der Oberfläche. Freigaben zählen nicht.
- Personenbezug: `supplier` (kann eine Person sein) und `administered_by` (Name eines Vereinsmitglieds) sind `personal`, nicht vorausgewählt, mit Hinweis im Assistenten. Keine Notizen, keine Betriebsdaten (Anschrift, Registriernummer).
- Gesperrte Einträge (Art. 108 Abs. 4) dürfen heraus: Das ist dieselbe Person, und `/vos/export` gibt sie auch heraus. Es gibt keine neue Speicherung und keine neue Löschfrist, `/vos/records` bleibt unverändert. Der Wizard-Stand enthält weiter nur Schlüssel.
- Subject, Cursor und Zellen nie in Logs. Der Zugang zum Assistenten über ein Modulrecht öffnet nur Übersicht und Export, keine Kern-API. Jede API prüft weiter ihr eigenes Recht.
- Modulgrenzen: Die Imkerei nutzt nur `sdk/`. Kern und Oberfläche kennen keine Bestandsbuch-Spalten fest.

## Bedienung
Der Assistent bleibt dreistufig mit „Später“ und „Jetzt nicht“. Das Bestandsbuch ist eine weitere Option mit Modulname als Untertitel. Neue Texte (Hinweis zu Lieferant/angewendet von, ggf. Untertitel der Übersicht für Konten nur mit Export) über i18n de + en, Material-3-Tokens, 360 px ohne horizontales Scrollen.

## Vorbild
Stockkarte (Inhalt und Spalten des Bestandsbuchs), Home Assistant (Zugang und Oberfläche aus deklarierten Fähigkeiten statt fester Listen).

## Später
- Kleiner generischer Zeitraumfilter im Vertrag (z. B. `year`, im Manifest je Art deklariert) für Bestandsbuch und andere datierte Arten.
- Verwaltungslink in der Kern-Topbar (`topbar.admin`) für Konten nur mit Export-Modulrecht.
- `browsercheck --core` mit laufendem Imkerei-Container, echtem Download und einem zweiten Konto nur mit Modulrecht.
- Übersetzte Codes (`entry_type`, `status`), Tierärztin/Tierarzt-Spalte, sobald erfasst.
