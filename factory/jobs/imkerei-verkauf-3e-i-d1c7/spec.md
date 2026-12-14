# Imkerei 3e-i: Verkauf im Backend (anonym oder mit Kunde, Storno, Kunden)

## Ziel
Hobbyimkerinnen und -imker verkaufen Honig am Hoftor, auf dem Markt oder an einen Laden und wissen heute nicht, welches Los an wen ging und was noch im Lager ist. Danach erfasst das Modul jeden Verkauf unveränderbar mit Belegnummer: anonym oder mit Kunde. Der Verkauf bucht die Fertigware je Los ab und macht die Rückverfolgung vollständig (Art. 18 VO 178/2002: Abnehmer mit Käufer-Kopie). Bewusst schlank: Laut Maintainer (2026-11-19) sind über 98 % Hobbyimker, Gewerbliche nutzen eigene Buchhaltung. Deshalb gibt es keine Prüfkette, keine Kasse und keine Rechnungen in diesem Job.

## Umfang
- **Migration** `modules/imkerei/internal/store/migrations/0018_sales.sql` (0016 Gebinde, 0017 Belege laufen parallel; alle Tabellen `STRICT`, Beträge in Cent als INTEGER):
  - `stock_items` + `sale_price_cents INTEGER CHECK (0..10000000)`, `vat_rate_bp INTEGER CHECK (0..2700)` (Basispunkte, 700 = 7 %).
  - `customers` (id, owner_sub, name, street?, postal_code?, city?, country?, email?, phone?, notes?, created_at, updated_at, last_sale_at?).
  - `sales` (id, owner_sub, receipt_year, receipt_seq, date, channel, payment, buyer JSON?, note?, reverses_sale_id?, client_id?, retain_until, created_at). Dazu `UNIQUE(owner_sub, receipt_year, receipt_seq)`, `UNIQUE(owner_sub, client_id)` und `UNIQUE(reverses_sale_id)` für Zeilen mit `reverses_sale_id IS NOT NULL`.
  - `sale_lines` (id, sale_id, position, item_id ohne FK, description (Kopie), quantity, unit_price_cents, vat_rate_bp, lot_number?).
  - `sales_settings` (owner_sub PK, commercial INTEGER 0|1 DEFAULT 0, updated_at): eine Zeile je Halterin, ohne Zeile gilt „nicht gewerblich“.
  - `sale_customers` (sale_id PK → sales CASCADE, customer_id → customers CASCADE): veränderbare Verknüpfung.
  - `stock_movements` + `sale_line_id → sale_lines ON DELETE SET NULL`.
  - `sales` und `sale_lines` haben keine FK auf löschbare Tabellen. Trigger: Jedes `UPDATE` ist verboten. `DELETE` ist nur erlaubt, wenn `OLD.retain_until < date('now')` ist (bei `sale_lines` gilt das `retain_until` des Verkaufs).
- **Store** `internal/store/sales.go`, `customers.go`: alles mit `owner_sub` der Sitzung, Schreiben mit `_txlock=immediate`.
  - **Belegnummer** `B<Jahr>-<NNNNN>`: lückenlos je Halterin und Jahr (MAX+1 in derselben Transaktion). Das Jahr ist das Jahr des Belegdatums in `VOS_TIMEZONE`.
  - **Aufbewahrung** (Entscheidung Maintainer 2026-11-19): `retain_until` = 31.12. des Belegjahres + **3 Jahre** (Hobby, Vorgabe) bzw. + **10 Jahre**, wenn beim Schreiben `commercial` an ist (R8). Der Wert wird beim Schreiben festgelegt und nie neu berechnet: Ein späteres Ein- oder Ausschalten ändert keine geschriebenen Verkäufe. Ein Storno bekommt die Frist nach der Einstellung zu seinem Zeitpunkt, aber mindestens die des Originals.
- **Verkaufen** (Vorbild Stockkarte `sales.service.ts` `createSale`/`allocateLots`):
  - Positionen 1–100. Jede Position ist ein eigener, nicht archivierter Posten der Kategorie `HONEY` oder `OTHER`.
  - Menge über 0 bis 10 000, bei `pcs` ganzzahlig. Der Bruttopreis kommt aus der Anfrage oder sonst aus `sale_price_cents`; ohne Preis gibt es `400`.
  - Ohne `lotNumber` verteilt der Server die Menge nach FIFO (frühestes MHD zuerst) auf die Lose mit Bestand. Dabei entsteht **eine `sale_line` je Los**. Was fehlt, landet auf dem zuletzt verwendeten Los oder, wenn es keins gibt, ohne Los, und die Antwort nennt es in `stockWarnings` (E13).
  - Bewegungen vom Typ `SALE` mit negativer Menge, Los und `sale_line_id`. Den Steuersatz kopiert der Server aus dem Posten. Summen (brutto, darin USt je Satz) rechnet er mit Überlaufprüfung beim Lesen aus den Positionen.
  - `channel`: `FARM_GATE|MARKET|RESELLER|ONLINE|GIFT|OWN_USE|OTHER` (wie Stockkarte). `RESELLER` braucht einen Kunden.
  - `payment`: `CASH|CARD|TRANSFER|NONE`. `NONE` gilt genau bei `GIFT`/`OWN_USE`.
  - `date`: höchstens 14 Tage zurück, nicht in der Zukunft. `note`: bis 500 Zeichen, einzeilig, ohne Steuer- und Bidi-Zeichen.
  - `clientId` ist optional (UUID). Gleicher Inhalt liefert `200` mit demselben Verkauf, anderer Inhalt `409` (Vorbereitung für den Offline-Schnellverkauf in 3e-ii).
- **Storno**: `POST /api/sales/{id}/reverse` legt einen neuen Verkauf mit eigener Nummer, negierten Positionen, Käufer-Kopie und Kundenverknüpfung an und bucht die Ware je Los zurück (`SALE` positiv). Ein zweites Storno und das Storno eines Stornos ergeben `409`. Es gibt keine Routen `PATCH`/`DELETE` für Verkäufe.
- **Kunden**:
  - Felder mit Längengrenzen (Name 1–120 Pflicht). Ein Verkauf mit `customerId` speichert die **Käufer-Kopie** `{name, street, postalCode, city, country}` (ohne E-Mail, Telefon, Notizen) und setzt `last_sale_at`.
  - `DELETE` löscht Stammsatz und Verknüpfungen. Die Antwort nennt `{salesWithBuyerCopy, retainedUntil}`.
  - Automatische Löschung 3 Jahre nach dem letzten Verkauf bzw. nach dem Anlegen (E9). Die API zeigt `deleteAfter`.
- **Fristlauf** beim Start und täglich (wie `medicine_record_holds`): löscht abgelaufene Verkäufe samt Positionen und fällige Kunden.
- **Routen** (`internal/api/sales.go`, alle über `apiRight(RightSales, …)`, auch `GET`, nicht in `helperRoutes`):
  - `GET /api/sales/products`: verkaufbare Posten mit Bestand je Los/MHD, Preis und Satz.
  - `PUT /api/sales/products/{itemId}`: Preis und Satz setzen. Vorgabe ohne Eintrag: 700 bp bei `HONEY`, 1900 bp bei `OTHER`, mit Hinweis „bitte prüfen“ in der Doku.
  - `GET|PUT /api/sales/settings`: `{commercial: bool}`; ohne Zeile `false`.
  - `GET|POST /api/sales`: Liste mit `from`/`to`.
  - `GET /api/sales/{id}`, `POST /api/sales/{id}/reverse`.
  - `GET /api/sales/trace?lot=`: Verkaufsteil der Rückverfolgung. Je Position Datum, Belegnummer, Menge, Käufer-Kopie oder `anonymous`, Storno-Bezug.
  - `GET /api/sales/csv?from=&to=`: eine Zeile je Position mit Belegnummer, Datum, Kanal, Zahlart, Käufer, Artikel, Los, Menge, Einzelpreis, Satz, Brutto, USt, „storniert durch/Storno von“. Format wie die Rückverfolgungs-CSV (BOM, CRLF, `csvText`, de `;`/Komma, en `,`/Punkt).
  - `GET|POST /api/customers`, `GET|PATCH|DELETE /api/customers/{id}`.
  - `GET /api/customers/{id}/export`: JSON mit Stammsatz und allen Käufer-Kopien in Verkäufen.
- **Recht** `imkerei.verkauf` im Manifest: `right_names` de „Honig verkaufen und Kunden pflegen“, en „Sell honey and manage customers“. Kommt in den Rollenvorschlag `imker`, **nie** in `guest_rights`.
- **Pflicht-Endpunkte** (`internal/api/vos.go`):
  - `/vos/export` mit `salesSettings`, `sales` (inkl. Positionen, Käufer-Kopie, `retainUntil`) und `customers`.
  - `/vos/erase`: löscht in einer Transaktion Kunden, Verknüpfungen, `sales_settings`, Preise (mit den Posten). Verkäufe bleiben bis `retain_until` an Ort und Stelle; die Antwort nennt sie unter `retained` als `"sales"`.
  - `/vos/records` mit vier Datenarten: anonyme Verkäufe, Käufer-Kopie, Kundenstamm, Verkaufseinstellung. Bei Verkäufen und Käufer-Kopie stehen Zweck und Frist für beide Fälle: Hobby 3 Jahre ab Jahresende, gewerblich 10 Jahre (R8).
- **Doku**: README-Abschnitt „Verkauf“, `docs/datenschutz/imkerei.md`, `docs/konzept-imkerei-etappe3.md` (Abschnitt 10: Vereinfachung vom 2026-11-19 und neue Jobfolge).
- **Version**: `module.json` auf `2026.11.16`, Versions-Pin in `internal/api/mcptool_test.go` nachziehen. Einen `imkerei`-Eintrag in `packaging/module-images.json` entfernen, falls einer da ist. Die endgültige Nummer setzt der Orchestrator beim Merge.

## Nicht im Umfang
Oberfläche (3e-ii). Prüfkette/`verify`/Anker, weitere Einstellungen (Steuerform, Steuernummer), Kasse und Kassenbericht, Rechnungen, Belege an Verkäufen, DATEV, Helfer verkaufen im Auftrag (E2), Vereinshonig (E10), freie Positionen ohne Lagerposten.

## Akzeptanzkriterien
1. Migrationstest: Eine Datenbank auf Stand 0017 (bzw. 0015 + 0018, falls der Merge ansteht) migriert. `UPDATE` auf `sales`/`sale_lines` scheitert immer. `DELETE` scheitert vor `retain_until` und gelingt bei einer mit vergangenem `retain_until` eingefügten Zeile. `PRAGMA foreign_key_check` ist leer.
2. Ein anonymer Verkauf mit zwei Positionen ergibt `201` und `B2026-00001`. Der Bestand je Los sinkt (`SALE`-Bewegungen mit Los), der Preis kommt ohne Angabe vom Posten, und die Summen (brutto, USt 7 %) stimmen. Der nächste Verkauf ist `B2026-00002`, ein Verkauf mit Belegdatum im Vorjahr zählt im Vorjahr weiter.
3. FIFO: Ohne Los entstehen Positionen je Los nach MHD. Bei zu wenig Bestand gibt es `201` mit `stockWarnings` (Tabellentest mit 0, 1 und 2 Losen sowie einem explizitem Los).
4. Validierung (tabellengetrieben, jeweils `400`): 0 oder 101 Positionen, Menge ≤ 0, Bruchteil bei `pcs`, Posten `TREATMENT`/archiviert, Datum in der Zukunft bzw. älter als 14 Tage, `RESELLER` ohne Kunde, `NONE` bei `MARKET`, Notiz mit Bidi-Zeichen. Ein fremder Posten oder Kunde ergibt `404`. Gleiche `clientId` mit gleichem Inhalt gibt `200` mit gleicher ID, mit anderem Inhalt `409`.
5. Storno: Es entsteht ein neuer Beleg mit negierten Positionen, und der Bestand ist wieder wie vorher. Ein zweites Storno und das Storno eines Stornos ergeben `409`. `PATCH`/`DELETE /api/sales/{id}` gibt es nicht (`405`).
6. Kunden: Anlegen, ändern und löschen funktionieren. Ein Verkauf an einen Kunden zeigt nach dem Löschen des Kunden weiter die Käufer-Kopie (ohne E-Mail, Telefon, Notizen). Die Löschantwort nennt Anzahl und `retainedUntil`. `GET /api/customers/{id}/export` enthält Stammsatz und Kopien. Einstellung (tabellengetrieben, Belegdatum 2026): ohne Zeile ist `retain_until` 2029-12-31, mit `commercial` 2036-12-31; nach dem Umschalten in beide Richtungen bleiben geschriebene Verkäufe unverändert; ein Storno eines gewerblichen Verkaufs nach dem Ausschalten behält 2036-12-31.
7. Fristlauf (Test mit Uhr): Kunden mit `deleteAfter` in der Vergangenheit und Verkäufe mit abgelaufenem `retain_until` verschwinden, alles andere bleibt.
8. `GET /api/sales/trace?lot=` zeigt Verkäufe mit Käufer-Kopie, anonyme und Stornos dieses Loses. Ein fremdes oder unbekanntes Los liefert eine leere Liste.
9. Rollen-Tabellentest über **alle** neuen Routen (auch `GET`) mit den Sitzungen „nur `staende.*`“ (`403`), „nur `verkauf`“ (erlaubt), „nur `helfen`“ (`403`). Fremde IDs ergeben `404`. Manifest-Test: `imkerei.verkauf` steht nicht in `guest_rights`, steht im Rollenvorschlag `imker`, `vos module validate` läuft grün.
10. CSV: Spalten und Trennzeichen für de/en stimmen. Eine Zelle `=SUM()` im Käufernamen wird geschützt. `from`/`to` filtern.
11. `/vos/export` enthält Einstellung, Verkäufe und Kunden. `/vos/erase` mit Kundenverkauf und Storno läuft durch: Kunden und Einstellung sind weg, Verkäufe mit Käufer-Kopie bleiben, `retained` enthält `"sales"`, `foreign_key_check` ist leer. `/vos/records` hat die vier Datenarten mit beiden Fristen. `sdk/vosconform` läuft grün.
12. In den Logs stehen keine Namen, Beträge, Belegnummern und Losnummern (Log-Test wie `log_test.go`). README, Datenschutzdoku und Konzept sind ergänzt. `./scripts/check` ist grün.

## Sicherheit & Datenschutz
- Nur die Halterin selbst darf verkaufen (E2): kein Zugriff über Freigaben, Helfer bekommen `404`, Gäste `403`. Das Recht `imkerei.verkauf` gilt auch für alle `GET`. Schreibende Aufrufe laufen über die Origin-Prüfung von `apiWith`.
- Summen und Steuersätze rechnet der Server, nicht der Client. Grenzen wie oben, Überlaufprüfung bei `int64`.
- **Kundenstamm** (Kontakt, Notizen): Zweck Lieferung und Kontakt. Löschen durch die Halterin jederzeit, automatisch nach 3 Jahren ohne Verkauf, bei `/vos/erase` sofort.
- **Käufer-Kopie** (Name, Anschrift): Zweck Rückverfolgung (R4), bei gewerblichen Halterinnen auch Buchungsbeleg (Art. 6 Abs. 1 lit. c). Sie bleibt mit dem Verkauf bis `retain_until`, also 3 Jahre ab Jahresende (Hobby) bzw. 10 Jahre (gewerblich, Art. 17 Abs. 3 lit. b), auch nach Löschen des Kunden oder `/vos/erase`.
- **Verkaufseinstellung** (`commercial`): Zweck Fristberechnung; gelöscht mit `/vos/erase`. Entscheidung Maintainer 2026-11-19: Hobby ist Vorgabe, weil über 98 % der Imker nicht gewerblich sind.
- **Anonyme Verkäufe**: enthalten nur `owner_sub`. Frist wie Verkäufe (3 bzw. 10 Jahre).
- Die Halterin ist Verantwortliche für ihre Kunden, der Verein Auftragsverarbeiter (R12, freigegeben). Das kommt ins Verzeichnis und in `docs/datenschutz/imkerei.md`.
- Keine Personennamen, Beträge, Beleg- oder Losnummern in Logs. Freitext ist begrenzt, und die Doku weist darauf hin, keine Personen zu nennen. Modulgrenze: nur eigene Datenbank, keine neuen Kern-Rechte.

## Vorbild
Stockkarte `apps/backend/src/sales` (Kanäle, Kunden, Verteilung auf Lose, Posten-Preis). Übernommen werden Kanäle, Felder der Kunden und die Losverteilung. Anders als dort: Verkäufe sind unveränderbar (Storno statt `deleteSale`), es gibt eine Position je Los (Rückverfolgung überlebt das Löschen von Posten), und Honig ohne Bestand ist mit Warnung erlaubt (E13).

## Später
- **3e-ii** Oberfläche: Schnellverkauf (offline, `clientId`), Verkaufsliste, Kunden mit Export/Löschen (Löschdialog mit Fristtext), Preise, Schalter „gewerblich“ mit Erklärung der Fristen, Rückverfolgung mit Verkaufsteil in Druck/CSV.
- **3e-iii** DATEV-Buchungsstapel (EXTF, CP1252 ohne neue Abhängigkeit). Kontenrahmen SKR03/SKR04 wählbar, vorbelegt mit Erlöse 7 % 8300/4300, Kasse 1000/1600, Bank 1200/1800, Gegenkonto nach Zahlart, alles mit „bitte prüfen“. Braucht kleine Einstellungen (Kontenrahmen, Konten, Berater-/Mandantennummer) und eine Formatprüfung gegen die DATEV-Beschreibung. Zu groß, um ihn hier mitzunehmen.
- Prüfkette mit Anker/`verify`, Kassenbuch und -bericht (3g), Rechnungen (3f), Steuerform-Einstellungen: nur bei Bedarf gewerblicher Nutzer, R6/R7 sind für Hobbyimker nicht nötig.
