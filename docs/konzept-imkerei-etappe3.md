# Konzept: Imkerei Etappe 3 – Ernte, Honig, Lager, Belege, Verkauf

**Entschieden 2026-11-16 (Maintainer):** alle Empfehlungen E1–E15 angenommen. Rechtsfragen R1–R12 bleiben vor den betroffenen Jobs zu klären.

Stand 2026-11-16 (überarbeitet nach Security- und Code-Review). Grundlage: `modules/imkerei/README.md` („Etappen“ Punkt 3), `factory/backlog.md` („Konzept Imkerei Etappe 3“), Stockkarte unter `~/stockkarte` (nur gelesen). Bindend (Maintainer 2026-11-16): Verkauf **anonym und/oder mit Kundendaten**; **Rechnungen und Kasse gehören zum Modul Imkerei**, nicht zu „Beiträge und Abrechnung“. Der Rest von Etappe 3 (Bestandsregister, Wanderschild, Stockkarte je Volk, Kalender, Königinnen) ist nicht Teil dieses Konzepts.

## 1. Ziel

Eine Imkerin führt den Weg ihres Honigs vollständig im Modul: Ernte je Volk und Stand mit Prüfung der Wartezeit, Abfüllung in eine Charge mit Losnummer und MHD, Etiketten, Lagerbestand von Gläsern, Deckeln, Etiketten, Futter und Material, Verkauf am Hoftor oder Markt (anonym) und an Wiederverkäufer (mit Kunde und Rechnung), Kassenbericht und Belege als Anhänge. Jedes Glas lässt sich zurückverfolgen: Glas → Charge → Ernten → Völker → Behandlungen. Stockkarte liefert Datenmodell und Abläufe; wie bisher wird entschlackt, in Go neu gebaut und an Kern-Dienste angebunden.

## 2. Begriffe

| Begriff | Bedeutung |
|---|---|
| **Ernte** (`Harvest`) | Honigentnahme an einem Stand an einem Tag, mit beteiligten Völkern (Waben je Volk), Gesamtgewicht, Verteilung auf die Völker. Status `DRAFT` → `IN_PROGRESS` (Gewicht gesetzt) → `COMPLETED` (abgeschlossen; erzeugt `HARVEST`-Aktionen je Volk). |
| **Wartezeit-Konflikt** | Ein Volk der Ernte wurde mit einem Mittel behandelt, dessen Wartezeit am Erntetag noch lief. |
| **Honigcharge / Los** (`HoneyLot`) | Honig gleicher Sorte und Herkunft aus einer oder mehreren abgeschlossenen Ernten, mit Losnummer (Vorschlag `2026-FT-01`), Menge, Wassergehalt, Lagerbehälter. |
| **Gebinde** (`JarType`, im Modul seit 2026.11.14; vorher „Glasart“) | Gebindeart (Glas, Eimer, Hobbock, Kunststoffflasche, Sonstiges) mit Füllmenge (10 g bis 40 kg) und Stückliste aus Lagerposten (Glas, Deckel, Etikett, Gewährverschluss). |
| **Abfüllung** (`HoneyFilling`) | n Stück eines Gebindes aus einer Charge mit MHD; bucht Material ab und Fertigware (Kategorie `HONEY`, je Los mit MHD) zu. |
| **Lagerposten / Bewegung** | wie heute (`stock_items`, `stock_movements`), neu für alle Kategorien; Bewegungen `PURCHASE`, `CONSUMPTION`, `ADJUSTMENT`, neu `PRODUCTION`, `SALE`, `REVERSAL`. |
| **Beleg / Anhang** | Datei (PDF, JPEG, PNG, WebP) an einer Bewegung, einem Verkauf, einer Rechnung, einem Kassenbericht oder einer Charge. |
| **Verkauf** (`Sale`) | abgeschlossener Vorgang mit Positionen, Zahlart, Kanal; **anonym** (ohne Kunde) oder **mit Kunde**. Unveränderbar; Korrektur nur per **Storno**. |
| **Kunde** | Stammsatz der Halterin (Wiederverkäufer, Stammkundin) mit Kontaktwegen. Optional, jederzeit löschbar. |
| **Käufer-Kopie** | beim Abschluss eines Verkaufs mit Kunde in den Verkauf kopiert: Name, Anschrift, ggf. USt-IdNr. – keine E-Mail, kein Telefon, keine Notiz. Bleibt mit dem Verkauf, auch wenn der Kunde gelöscht wird. |
| **Rechnung** | zu einem Verkauf ausgestellter, unveränderbarer Beleg mit Nummer aus dem Nummernkreis der Halterin; Kopie der Verkäufer- und Käuferdaten. Storno-Rechnung statt Löschen. |
| **Kassenbericht** | Tagesabschluss der offenen Ladenkasse (Anfangsbestand, Bareinnahmen, Einlagen, Entnahmen, gezählter Endbestand, Differenz). |
| **Prüfkette** | je Halterin und Art (Verkäufe, Rechnungen, Kassenberichte, geschützte Belege) fortlaufend nummerierte Einträge; jeder trägt die Prüfsumme seines Vorgängers. |
| **Verkäuferin** | die Halterin als Unternehmerin (Kleinunternehmerin, Pauschallandwirtin oder Regelbesteuerung). Nicht der Verein (E10). |

## 3. Was aus Stockkarte kommt und was abweicht

| Teil | Aus Stockkarte | Abweichung in VereinOS |
|---|---|---|
| Ernte | `Harvest`, `HarvestHive`, `HarvestAction`, Status, `PUT …/weight` mit Verteilung nach Waben, `finalize`/`reopen`, Pfade `/api/harvests` | Ernte trägt optional Sorte/Tracht und Wassergehalt; `withdrawalConflicts` schon an der Ernte (Stockkarte erst an der Charge); Wartezeit zählt den Behandlungstag mit; Volk-Name wird kopiert, damit Rückverfolgung ein gelöschtes Volk überlebt; Einheiten nur `kg`/`g`. |
| Charge, Gebinde, Abfüllung | `HoneyLot`, `JarType`, `JarTypeComponent`, `HoneyFilling`, Losnummer-Regel `YYYY-CODE-NN`, Sorten-Codes, Wassergehalt-Ampel (HonigV 20 %/23 %, DIB 18 %/21,4 %), Füll-Toleranz 3 %, MHD-Vorgabe +2 Jahre, Fertigware je Sorte×Gebinde, Abfüllung löschen nur solange alle Stück im Lager | Rückverfolgungs-Endpunkt; Charge mit Wartezeit-Konflikt nur nach ausdrücklicher Bestätigung abfüllbar/verkaufbar (E1); Herkunftsland und Betriebsdaten für Etiketten aus `keeper_profiles`. |
| Lager | `StockItem`, `StockMovement`, Kategorien `FEED`, `TREATMENT`, `SUPPLIES`, `PACKAGING`, `HONEY`, `OTHER`; Futter-Abbuchung bei Fütterung | heute nur `TREATMENT` – Etappe 3 öffnet die übrigen; manueller Verbrauch für Material; Mindestbestand als Hinweis (später Kern-Benachrichtigung). Kein Verfasser an Bewegungen wie bisher, außer bei Verkauf/Abfüllung. |
| Belege | `Document`/`Photo` mit `storageKey`, PDF/JPEG/PNG bis 20 MB, S3 oder lokal | an Bewegung/Verkauf/Rechnung/Kassenbericht/Charge statt an Stand/Volk; Speicher im Modul-Volume nach SHA-256 mit Referenzzählung (Muster `modules/chat/internal/files`); Sniffing statt Client-MIME; Belege zu Buchungen und Arzneimittel-Erwerb nicht löschbar; Export über `files` in `vos-export.v1`. |
| Verkauf | `Sale`, `SaleLine`, Kanäle, USt-Schemata (`SMALL_BUSINESS`, `FLAT_RATE`, `STANDARD`), USt-Vorschläge DE/AT, FIFO nach MHD, Schnellverkauf-Kacheln, Auswertung, Preiskalkulator | Stockkarte **löscht** Verkäufe und nummeriert Rechnungen mit Lücken-Risiko: hier unveränderbar mit Storno, Belegnummer je Verkauf, Zahlart, Verfasser, Käufer-Kopie. Anonym ist Standard; Kunde nur wo nötig (Pflicht bei Kanal `RESELLER` wegen Art. 18 VO 178/2002). |
| Kunden, Rechnungen | `Customer`, `invoiceNumber` am `Sale` (`YYYY-NNN`), Druckansicht | eigene Tabelle `invoices` mit Kopie aller Pflichtangaben, Prüfkette, Storno-Rechnung, Sperre an Ort und Stelle bei Austritt, Kundenauskunft/-löschung in der Oberfläche, Löschfrist für Kundenstamm. |
| Kasse | – (Stockkarte hat keine) | neu: offene Ladenkasse mit Kassenbericht und Kassenbuch (Einlage/Entnahme), keine TSE (E4). |
| Helfer, Gäste | Helfer mit Schreibrecht ernten am fremden Stand | Ernte wie Stockkarte ab `EDITOR`; Charge, Lager, Verkauf, Kunden, Rechnungen nur die Halterin selbst; Gäste (`imkerei.helfen`) nur Ernte an freigegebenen Ständen. |

## 4. Datenmodell (SQLite, Migrationen ab der nächsten freien Nummer)

Alle Tabellen `STRICT`, UUIDs als `TEXT`, Datum als `TEXT` (ISO), Beträge in **Cent als INTEGER** (Summen `int64` mit Überlaufprüfung), Mengen `REAL`. Eigentum über `apiaries.owner_sub` (Ernte) bzw. `owner_sub` (alles andere). **Unveränderbare Tabellen** (`sales`, `sale_lines`, `invoices`, `cash_reports`, geschützte `attachments`) haben **keine Fremdschlüssel auf löschbare Tabellen**: Kunde, Lagerposten, Charge stehen dort nur als Kopie (Text) oder als Kennung ohne FK. Verweise zwischen unveränderbaren Tabellen (Storno, Rechnung → Verkauf) ebenfalls ohne FK, im Code beim Schreiben geprüft.

```
harvests          id, apiary_id → apiaries CASCADE, date, status (DRAFT|IN_PROGRESS|COMPLETED),
                  total_weight, total_weight_unit (kg|g), honey_type?, water_content?, notes?,
                  honey_lot_id → honey_lots SET NULL (ab 3c-i), created_at, updated_at
harvest_hives     id, harvest_id CASCADE, hive_id → hives SET NULL, hive_name (Kopie), frames_taken,
                  honey_amount?, honey_amount_unit, honey_percentage?; UNIQUE(harvest_id, hive_id)
actions.harvest_id → harvests SET NULL;  harvest_actions  action_id PK CASCADE, amount, unit
honey_lots        id, owner_sub, lot_number (UNIQUE je owner), honey_type, harvest_date, quantity_kg,
                  container?, water_content?, notes?, closed, withdrawal_ack_at?, withdrawal_ack_note?,
                  withdrawal_ack_by_sub?, Zeitstempel
jar_types         id, owner_sub, name (UNIQUE je owner), fill_weight_g, archived, Zeitstempel
jar_type_parts    jar_type_id CASCADE, item_id → stock_items, quantity; UNIQUE(jar_type_id,item_id)
honey_fillings    id, lot_id CASCADE, jar_type_id, product_item_id, date, jar_count, honey_kg, best_before,
                  note?, created_by_sub?, created_at
stock_items       + feed_type_id, honey_type, jar_type_id, sale_price_cents, vat_rate
stock_movements   + type PRODUCTION|SALE|REVERSAL, filling_id, sale_line_id → sale_lines SET NULL,
                  created_by_sub (nur neue Arten)        (veränderbar; FK auf unveränderbar ist erlaubt)
attachments       id, owner_sub, sha256, name, type, size, target_kind (movement|lot|sale|invoice|cash_report),
                  target_id (ohne FK), protected (0|1), retain_until?, seq?, row_sha256?, prev_sha256?,
                  created_by_sub?, created_at;  Dateien unter <IMKEREI_DATA>/files/<sha256>
sales_settings    owner_sub PK, country, vat_scheme, honey_vat_rate, standard_vat_rate, flat_rate,
                  tax_number?, vat_id?, invoice_prefix, invoice_note?, receipt_footer?, Zeitstempel
customers         id, owner_sub, name, contact_name?, street?, postal_code?, city?, country?, email?, phone?,
                  vat_id?, notes?, archived, last_sale_at?, Zeitstempel
sale_customers    sale_id PK → sales CASCADE, customer_id → customers CASCADE  (veränderbare Verknüpfung)
sales             id, owner_sub, seq, receipt_no (UNIQUE je owner+Jahr), date, cash_day?, channel,
                  payment (CASH|CARD|TRANSFER|OTHER|OPEN), buyer JSON? (Käufer-Kopie), vat_scheme,
                  totals JSON, note? (≤ 500), reverses_sale_id?, client_id?, retain_until,
                  canon_version, row_sha256, prev_sha256, created_by_sub, created_at
                  UNIQUE(owner_sub, client_id); UNIQUE(reverses_sale_id) WHERE reverses_sale_id IS NOT NULL
sale_lines        id, sale_id, position, item_id (ohne FK), description, quantity, unit_price_cents,
                  vat_rate, lot_number?   (Teil der Prüfsumme des Verkaufs)
invoices          id, owner_sub, seq, number (UNIQUE je owner), sale_id UNIQUE, kind (INVOICE|CANCELLATION|SMALL),
                  issued_at, service_date, seller JSON, buyer JSON?, lines JSON, totals JSON, notes? (≤ 500),
                  template_version, cancels_invoice_id?, retain_until, canon_version, row_sha256,
                  prev_sha256, created_by_sub;  UNIQUE(cancels_invoice_id) WHERE cancels_invoice_id IS NOT NULL
number_ranges     owner_sub, kind (receipt|invoice), year, next; PK(owner_sub,kind,year)
cash_reports      id, owner_sub, seq, date, opening_cents, cash_sales_cents, deposits_cents, withdrawals_cents,
                  counted_cents, difference_cents, items JSON (IDs+Beträge der einbezogenen Verkäufe und
                  Einträge), note? (≤ 500), closed_at, retain_until, canon_version, row_sha256, prev_sha256
cash_entries      id, owner_sub, date, kind (DEPOSIT|WITHDRAWAL), amount_cents, reason (≤ 500), report_id?
chain_anchors     owner_sub, chain (sales|invoices|cash_reports|attachments), seq, row_sha256; PK(owner_sub,chain)
retention_holds   owner_sub PK, held_until, created_at        (nur Sichtbarkeit, keine Kopien)
purge_clock       eine Zeile `now` – nur während des Fristlaufs vorhanden
```

**Unveränderbarkeit (Trigger):** `UPDATE` auf `sales`, `sale_lines`, `invoices`, `cash_reports`, `cash_entries` mit `report_id IS NOT NULL` und `attachments` mit `protected = 1` immer verboten – es gibt keine Spalten-Ausnahme (das frühere `reversed_by_sale_id` entfällt; „storniert durch“ wird aus `reverses_sale_id` abgeleitet). `DELETE` nur, wenn die Zeile selbst abgelaufen ist: `OLD.retain_until < (SELECT now FROM purge_clock)`. Der Fristlauf legt die Uhr-Zeile in seiner Transaktion an und löscht sie darin wieder; der Start prüft, dass `purge_clock` leer ist (sonst leeren und Warnung ins Log). Ein hängengebliebenes Flag gibt so nie mehr frei als abgelaufene Zeilen. `cash_entries` ohne Bericht, deren Datum ≤ dem letzten abgeschlossenen Kassentag liegt, sind ebenfalls gesperrt.

**Aufbewahrung:** `retain_until` wird beim Schreiben gesetzt (Ende des Kalenderjahres + 8 Jahre für Rechnungen und Buchungsbelege, + 10 Jahre für Verkäufe und Kassenberichte, R8; geschützte Belege erben die Frist ihres Ziels, Arzneimittel-Erwerb die des Bestandsbuchs). Der Fristlauf löscht je Kette nur ein **Anfangsstück**, dessen Zeilen alle abgelaufen sind; Storno-Paare (Verkauf/Storno, Rechnung/Storno-Rechnung) gehen gemeinsam nach der späteren Frist. Vor dem Löschen schreibt er Laufnummer und Prüfsumme des letzten gelöschten Glieds nach `chain_anchors`.

**Prüfkette:** `row_sha256` = SHA-256 über die kanonische Form; `prev_sha256` = `row_sha256` des Vorgängers derselben Kette und Halterin, `seq` lückenlos. **Kanonische Form `canon.v1`:** JSON ohne Leerraum, Schlüssel in der in `canon.v1` festgelegten, versionierten Reihenfolge (Spaltenreihenfolge oben, Positionen nach `position`), Beträge als Ganzzahl in Cent, Mengen als Dezimaltext mit höchstens 3 Nachkommastellen, Datum als Text (`YYYY-MM-DD`, Zeitpunkte RFC 3339 UTC), `null` für leere Felder; eingeschlossen sind `seq`, `prev_sha256`, `template_version`, Positionen, Käufer-Kopie und bei Belegen die Datei-Prüfsumme. `GET /api/sales/verify` prüft alle Ketten der Halterin ab `chain_anchors` (oder vom Anfang). **Zusage, die wir machen:** „erkennt Fehler und Änderungen an einzelnen Datensätzen“ – nicht „Manipulation ausgeschlossen“: wer die Datei ändern kann, kann die Kette neu berechnen. Deshalb **Verankerung nach außen:** jeder Kassenbericht (Druck/CSV) und jede Rechnungs-Druckansicht zeigt Laufnummer und Kopf-Prüfsumme der Kette; ausgedruckte oder weitergegebene Stände lassen sich später gegen die Datenbank prüfen.

## 5. Abläufe in der Oberfläche

Neue Menüpunkte: **Ernten** (am Stand und gesamt), **Honig** (Chargen, Gebinde, Etiketten), **Lager** (alle Kategorien), **Verkauf** (Schnellverkauf, Verkäufe, Kunden, Rechnungen, Kasse, Auswertung, Einstellungen). Alle Texte über i18n (de, en), Material-3-Tokens aus `web/ui`. Druckvorlagen der Oberfläche ohne `dangerouslySetInnerHTML`.

1. **Ernte (Assistent am Stand):** Völker wählen (Vorbelegung: Völker mit Honigraum) → Waben je Volk → Datum, Sorte/Tracht → *Später* (Entwurf bleibt `DRAFT`) oder Gewicht eintragen (Verteilung nach Waben, je Volk änderbar) → Wassergehalt (Ampel) → Abschließen. Wartezeit-Konflikte stehen rot über dem Abschluss mit Volk, Mittel, Behandlungstag, „Wartezeit bis“. „Wiedereröffnen“ solange keine Charge.
2. **Charge anlegen:** aus abgeschlossenen Ernten ohne Charge („Als Charge einlagern“), Losnummer vorgeschlagen, Menge = Summe, Lagerbehälter. Konflikte der Ernten erscheinen an der Charge; Abfüllen/Verkaufen erst nach „Ich habe geprüft: Rückstandsanalyse liegt vor / Honig stammt nicht aus behandelten Waben“ mit Notiz, Verfasser und Zeitpunkt (E1).
3. **Abfüllen:** Charge → Gebinde × Anzahl → MHD (Vorgabe +2 Jahre) → Vorschau der Abbuchungen (Gläser, Deckel, Etiketten; fehlender Bestand als Warnung, nicht als Sperre) → Buchen → **Etiketten drucken** (Bogenformate aus Stockkarte; Bezeichnung, Nettofüllmenge, MHD, Los, Herkunftsland, Name/Anschrift aus Betriebsdaten).
4. **Lager:** Liste nach Kategorie mit Bestand und Mindestbestand-Hinweis; Zugang (mit Beleg-Foto), Verbrauch (manuell für Material), Korrektur; Verlauf je Posten; Futter-Posten an eigene Futtersorte gekoppelt (Fütterung bucht ab).
5. **Rückverfolgung:** an Charge und an jedem Fertigware-Los: Ernten → Völker (mit Stand) → Behandlungen im Zeitraum; Abfüllungen (Recht `imkerei.staende.schreiben`). Der Teil **Verkäufe mit Käufer** erscheint nur mit `imkerei.verkauf` (aus der Käufer-Kopie, überlebt das Löschen des Kunden). Druck/CSV.
6. **Schnellverkauf (Handy, Markt):** Kacheln je Fertigware mit Preis, Zahlart Bar/Karte, Summe, „Verkaufen“. Anonym, ohne Netz möglich (Warteschlange, Belegnummer beim Abgleich, E11). Optional Bon-Ansicht zum Zeigen.
7. **Verkauf erfassen (vollständig):** Kanal, Kunde optional (Pflicht bei `RESELLER`), Positionen (FIFO nach MHD oder Los wählen), Zahlart, „Rechnung erstellen“. Abgeschlossen ist abgeschlossen: „Stornieren“ legt Gegenbuchung an und gibt Ware zurück; hat der Verkauf eine Rechnung, entsteht die Storno-Rechnung in derselben Transaktion. Ein Storno lässt sich nicht stornieren (`409`), ein Verkauf nur einmal (`409`). Freitextfelder weisen darauf hin, keine Personen zu nennen; Berichtigung nur über Storno und Neubuchung.
8. **Rechnung:** aus Verkauf; Kleinbetragsrechnung bis 250 € ohne Empfänger möglich; Nummer beim Ausstellen; Druckansicht A4 (PDF über Browser-Druck) mit Laufnummer und Kopf-Prüfsumme, optional XRechnung (später). Storno-Rechnung verweist auf Original.
9. **Kasse:** Tagesansicht der Barverkäufe; Einlage/Entnahme; „Kasse zählen“ (Münz-/Scheinzählung optional) → Kassenbericht abschließen. Der Abschluss warnt, solange das eigene Gerät noch Verkäufe in der Warteschlange hat. Barverkäufe, die nach dem Abschluss für einen geschlossenen Tag eintreffen (offline), bucht der Server in den **nächsten offenen Kassentag** (`cash_day`), das Belegdatum bleibt; Einlagen/Entnahmen für geschlossene Tage `409`. Liste der Berichte, CSV-Export für Steuerberatung.
10. **Einrichtung Verkauf (Assistent mit „Später“/„Jetzt nicht“):** Land, Steuerform (§ 19 / § 24 / Regel) mit Hinweistext, Steuersätze (Vorschlag, prüfen), Steuernummer/USt-IdNr., Anschrift aus Betriebsdaten, Nummernkreis-Präfix, Rechnungs- und Bon-Fußtext, **„Nächste Nummer setzen“ (nur höher, z. B. nach einem Restore)**. Ohne Einrichtung: anonyme Verkäufe ja, Rechnungen nein.
11. **Kunden:** Liste, anlegen beim Verkauf, „Daten dieses Kunden exportieren“ (Stammsatz **und** alle Käufer-Kopien in Verkäufen und Rechnungen) und „Kunden löschen“. Der Löschdialog sagt: „Name und Anschrift bleiben in X Verkäufen und Y Rechnungen bis <Datum> erhalten, weil Steuer- und Lebensmittelrecht das verlangen (Art. 17 Abs. 3 lit. b DSGVO). Kontaktdaten und Notizen werden gelöscht.“

**Offline:** Ernte-Entwurf (Völker, Waben) und anonymer Schnellverkauf über die bestehende Warteschlange mit Client-`id` (Fristen wie Durchsichten: 14 Tage, Kontobindung). Rechnungen, Kassenbericht, Abfüllung und Kunden nur online (Nummernkreise und Bestand brauchen den Server).

## 6. Rechte

Manifest: neues Recht **`imkerei.verkauf`** („Honig verkaufen, Kunden, Rechnungen, Kasse“, E3); bestehende Rechte bleiben. `imkerei.verkauf` steht **nie** in `provides.guest_rights` (Gastkonten-Konzept Abschnitt 7). Alle Verkaufs-Routen, auch `GET`, laufen über `apiRight(imkerei.verkauf, …)`. Lager, Charge, Abfüllung brauchen `imkerei.staende.schreiben`; die Nachweise `imkerei.nachweise.drucken`.

**Belege ohne generischen Endpunkt:** weil `apiWith` genau ein Recht je Route prüft, hängen Anhänge an der Route ihres Ziels: `…/sales/{id}/attachments`, `…/invoices/{id}/attachments`, `…/cash-reports/{id}/attachments` (`imkerei.verkauf`), `…/inventory/movements/{id}/attachments`, `…/lots/{id}/attachments` (`imkerei.staende.schreiben`); Lesen und Herunterladen mit demselben Recht. Das Ziel wird in derselben Transaktion über `owner_sub` der Sitzung geprüft; fremd und unbekannt geben dasselbe `404`.

| Aktion | Halterin (OWNER) | Helfer EDITOR | Helfer VIEWER | Gast (`imkerei.helfen`) |
|---|---|---|---|---|
| Ernten am Stand lesen (inkl. Wartezeit-Konflikte) | ja | ja | ja | nach Freigabe-Rolle |
| Ernte anlegen, ändern, Gewicht, abschließen, wiedereröffnen, Entwurf löschen | ja | ja | 403 | nach Freigabe-Rolle |
| Charge, Gebinde, Abfüllung, Etiketten, Rückverfolgung (ohne Verkäufe) | ja (eigen) | 404 | 404 | 403 |
| Lager (alle Kategorien) | ja (eigen) | nur Abbuchung durch Fütterung/Behandlung | – | 403 |
| Verkauf, Kunden, Rechnungen, Kasse, Verkaufsteil der Rückverfolgung (`imkerei.verkauf`) | ja (eigen) | 404 | 404 | 403 |
| Belege | an eigenen Einträgen, Recht des Ziels | – | – | 403 |

Helfer verkaufen nicht im Auftrag der Halterin (E2). Gäste folgen Abschnitt 11 des Gastkonten-Konzepts: ohne Freigabe kein Zugriff, eigene Stände/Lager/Verkauf `403`. **Rollen-Tabellentest** je Route (inkl. jeder Beleg-Art) mit Sitzungen „nur `staende.*`“, „nur `verkauf`“, „nur `helfen`“.

## 7. Rechtsrahmen (fachlich, nicht geprüft) – Mensch-Prüfpunkte R1…R12

| # | Thema | Fachliche Annahme im Konzept | Mensch prüft |
|---|---|---|---|
| R1 | Honigverordnung | Verkehrsbezeichnung „Honig“ bzw. Sorte nur bei überwiegender Herkunft; Wassergehalt ≤ 20 % (Heide ≤ 23 %); Ursprungsland auf dem Etikett; Ampel nur Hinweis. | Sortenangaben, Pflichtangaben, Grenzwerte |
| R2 | LMIV (VO (EU) 1169/2011) | Etikett: Bezeichnung, Nettofüllmenge, MHD, Name/Anschrift, Los; Nährwerte entfallen bei kleinen Mengen direkt an Verbraucher (Anh. V Nr. 19). | Etikett-Vorlage, Mindestschriftgröße, Ausnahme |
| R3 | Los-Kennzeichnung (LKV) | Losnummer immer drucken (auch wenn MHD mit Tag angegeben). | Form „L …“ |
| R4 | Rückverfolgbarkeit Art. 18 VO 178/2002 | eine Stufe zurück (Ernte/Völker), eine vor (gewerbliche Abnehmer über die Käufer-Kopie im Verkauf, 10 Jahre); Endverbraucher anonym. | Frist, ob Daten nach Austritt zu halten sind |
| R5 | Wartezeit | Konflikt, wenn Behandlungstag ≤ Erntetag < Behandlungstag + Wartezeit (Kalendertage, Zeitzone des Vereins); Behandlungsdauer (Streifen) nicht berücksichtigt. | Beginn der Wartezeit bei Langzeitmitteln |
| R6 | Kassensicherungsverordnung / § 146a AO | Das Modul ist **keine** Kasse mit TSE; Barverkäufe als offene Ladenkasse mit Kassenbericht; Einzelerfassung im Schnellverkauf dient Bestand und Auswertung. | Ob Schnellverkauf mit Zahlart „Bar“ ein „elektronisches Aufzeichnungssystem“ ist (dann TSE-, Beleg- und Meldepflicht) |
| R7 | § 146 Abs. 1 S. 3 AO, GoBD | Einzelaufzeichnung bei offener Ladenkasse entbehrlich; wenn erfasst, unveränderbar aufbewahren; Datenzugriff per CSV; Verfahrensdokumentation als Vorlage im Wiki mit der begrenzten Zusage der Prüfkette (Abschnitt 4). | GoBD-Konformität, Verfahrensdoku |
| R8 | Aufbewahrung § 147 AO, § 14b UStG, BEG IV | Rechnungen und Buchungsbelege 8 Jahre (seit 2025), Kassenberichte/Aufzeichnungen 10 Jahre, jeweils ab Ende des Kalenderjahres. | Fristen, Fristbeginn |
| R9 | Umsatzsteuer | § 19 UStG (Hinweistext, Grenzen 25 000/100 000 €), § 24 UStG (Durchschnittssatz, Hinweis), Honig 7 %; Vorschläge mit „bitte prüfen“. | Hinweistexte, Sätze |
| R10 | Rechnungspflichtangaben § 14 Abs. 4 UStG, § 33 UStDV | Pflichtangaben im Snapshot; Kleinbetragsrechnung ≤ 250 €; Nummer „einmalig“ auch nach Restore (Hinweis + „nächste Nummer setzen“). | Vorlage |
| R11 | E-Rechnung (§ 14 UStG ab 2025) | Empfang Pflicht ab 2025 (betrifft Belege-Upload; XML nur als Download, nie inline); Ausstellung B2B ab 2027/2028; Kleinunternehmer und Kleinbetragsrechnungen ausgenommen. XRechnung als spätere Option. | Übergangsfristen, Betroffenheit Pauschallandwirte |
| R12 | Rolle nach DSGVO | Verein betreibt das Modul; die Imkerin ist für ihre Kundendaten Verantwortliche, der Verein Auftragsverarbeiter (AVV als Teil der Nutzungsbedingungen). | Rollenverteilung, AVV-Vorlage |

Zusätzlich als Hinweis (kein Bau): Registrierung als Lebensmittelunternehmer (Art. 6 VO 852/2004), Preisangabenverordnung (Grundpreis je kg im Angebot).

## 8. DSGVO

| Datenart | Zweck, Rechtsgrundlage | Frist |
|---|---|---|
| Ernten, Chargen, Abfüllungen | Bestandsführung, Rückverfolgung; Art. 6 Abs. 1 lit. b, f (für die Halterin lit. c) | durch die Halterin; mit Stand/`/vos/erase` (R4 offen: bis Ende Rückverfolgungsfrist sperren?) |
| Lager, Bewegungen | wie heute | wie heute; Erwerb von Tierarzneimitteln weiter mit Bestandsbuch-Sperre |
| Belege (Dateien) | Nachweis von Erwerb, Verkauf; können Personen enthalten (Lieferant) | geschützte Belege (Verkauf, Rechnung, Kassenbericht, Arzneimittel-Erwerb) wie ihr Ziel, nicht vorher löschbar; übrige mit ihrem Eintrag |
| Kundenstamm (Kontaktwege, Notizen) | Rechnung, Lieferung, Kontakt; lit. b, f | durch die Halterin jederzeit; automatisch 3 Jahre nach dem letzten Verkauf (E9), Hinweis 30 Tage vorher |
| Käufer-Kopie im Verkauf/in der Rechnung (Name, Anschrift, USt-IdNr.) | Rückverfolgung Art. 18 VO 178/2002, Buchungs-/Rechnungsbeleg; lit. c | mit dem Verkauf bzw. der Rechnung: 10 bzw. 8 Jahre ab Jahresende; nicht vorher löschbar (Art. 17 Abs. 3 lit. b) |
| Verkäufe anonym | Bestand, Auswertung, Kasse; lit. c, f | 10 Jahre ab Jahresende (R8), danach gelöscht |
| Rechnungen, Storno, Kassenberichte, Kassenbuch | lit. c (AO, UStG) | 8 bzw. 10 Jahre ab Jahresende (R8) |
| Verkaufseinstellungen | Rechnungsangaben; lit. c | durch die Halterin, `/vos/erase` |

**`/vos/erase` der Halterin – Reihenfolge in einer Transaktion:**
1. Verfasser-Kennungen eines Helfers wie heute (`NULL` bzw. 30-Tage-Regel).
2. `sale_customers` und `customers` löschen (Verkäufe bleiben unberührt: keine FK, Käufer-Kopie im Verkauf).
3. Ernten, Chargen, Gebinde, Abfüllungen, Lager, `sales_settings`, offene `cash_entries` (ohne Bericht, nach dem letzten geschlossenen Tag) löschen; Arzneimittel-Bewegungen wie heute in `medicine_record_holds` kopieren. Deren geschützte Anhänge bleiben mit unverändertem `target_id` stehen: die Sperr-Zeile trägt als `source_id` die Bewegungs-ID, der Anhang wird darüber aufgelöst (umgehängt ohne `UPDATE`).
4. Ungeschützte Anhänge löschen; Dateien erst nach dem Commit über Referenzzählung (alle Halterinnen, inkl. geschützter Anhänge) entfernen – Keep/Collect unter einem Lock wie `modules/chat/internal/files`, `Sweep` verwaister Temp-Dateien beim Start.
5. Verkäufe, Rechnungen, Kassenberichte, geschlossene Kassenbuch-Einträge, geschützte Anhänge bleiben **an Ort und Stelle**; `retention_holds` bekommt `owner_sub` und `held_until` = spätestes `retain_until` (beim Fristlauf neu berechnet wie beim Bestandsbuch) und schaltet die Sichtbarkeit ab. Keine Kopie, Kette und `verify` bleiben intakt.

Vorher weist die Oberfläche auf den Export hin. **Akzeptanzkriterium für 3e-i, 3f und 3g:** Test „Erase mit Kundenverkauf, Rechnung, Storno, Kassenbericht, Beleg“ läuft ohne Fehler, `PRAGMA foreign_key_check` leer, `verify` grün; danach Fristlauf mit vorgestellter Uhr löscht alles, `verify` beginnt am Anker und bleibt grün.

- **`/vos/export`:** alle neuen Tabellen der Person, Belege als `files` (`/vos/export/files/{id}` nur für Anhänge des angefragten `subject`, sonst `404`), gesperrte Einträge gekennzeichnet.
- **Kundinnen ohne Konto:** Auskunft und Löschung leistet die Halterin über die Kundenansicht (JSON/CSV-Export mit Käufer-Kopien, Löschen mit Erklärung, Abschnitt 5 Nr. 11). `/vos/records` und `docs/datenschutz/imkerei.md` nennen Kundenstamm und Käufer-Kopie getrennt mit Zweck und Frist.
- **Freitext in unveränderbaren Einträgen** (`sales.note`, `cash_entries.reason`, `invoices.notes`): ≤ 500 Zeichen, ohne Steuer-/Bidi-Zeichen, Hinweis am Feld „keine Personen nennen“.
- **Logs:** keine Namen, Beträge, Losnummern, Rechnungsnummern, Dateinamen.

## 9. Sicherheit

- **Unveränderbarkeit:** Trigger, Prüfkette, Storno statt Löschen (Abschnitt 4); Nummernkreise in derselben Transaktion vergeben (lückenlos; `_txlock=immediate`, `UNIQUE` als Netz). Jahr der Nummer = Belegdatum in `VOS_TIMEZONE` (ein am 31.12. offline erfasster Verkauf bekommt eine Nummer des alten Jahres).
- **Idempotenz:** `UNIQUE(owner_sub, client_id)`, nie global; gleicher `client_id` mit anderem Inhalt `409`.
- **Beträge und Grenzen:** Summen, Steuersätze und `vat_scheme` rechnet der Server aus `sales_settings`/Lagerposten, nie aus dem Client. Höchstens 100 Positionen, Menge > 0 bis 10 000, Einzelpreis 0 bis 10⁷ Cent, Überlaufprüfung, Datum nicht in der Zukunft und höchstens 14 Tage zurück; negative Mengen nur über Storno.
- **Dateien:** Upload gestreamt mit `http.MaxBytesReader` in eine Temp-Datei im Volume (64 MB RAM), SHA-256 beim Schreiben, Typ per Sniffing (`%PDF-`, JPEG, PNG, WebP), alles andere `415`; der Upload (`multipart/form-data`, kein JSON) behält die Origin-Prüfung von `apiWith`. JPEG: der Server entfernt `APP1`-Segmente (Exif/XMP, u. a. GPS) selbst mit der Standardbibliothek; HEIC lehnt er ab (E14). Kontingent (10 MB/Datei, 250 MB/Person, 5 GB/Modul, E8) in der Commit-Transaktion prüfen, höchstens 2 gleichzeitige Uploads je Person, Mindest-Freiplatz im Volume (sonst `507`). Dateiname 1–200 Zeichen ohne Steuer-/Bidi-Zeichen. **Auslieferung** wie `chat/internal/files.Serve`: Typ beim Ausliefern erneut aus dem Inhalt erkennen, `Content-Disposition` nur über `mime.FormatMediaType` (`attachment`, Bilder `inline`), `Content-Security-Policy: default-src 'none'; sandbox`, `Cross-Origin-Resource-Policy: same-origin`, `X-Content-Type-Options: nosniff`, `Cache-Control: no-store`. XML (E-Rechnung) nur als `attachment`. Kein Virenscanner (E7).
- **Druck und CSV:** serverseitige Seiten (Etiketten, Rückverfolgung, Rechnung, Kassenbericht) nur mit `html/template`, CSP `default-src 'none'; style-src 'sha256-…'`, `no-store`, `nosniff` wie das Bestandsbuch; CSV über den vorhandenen Formel-Schutz (`csvText` in `internal/ui`).
- **Zugriff:** jede Abfrage mit `owner_sub`; fremde IDs `404`; Origin-Prüfung für alle schreibenden Aufrufe wie heute.
- **Backup/Restore:** alles im Volume (`imkerei.db` + `files/`), vom nächtlichen verschlüsselten Backup erfasst (`docs/backup.md`); Restore stellt gesperrte Einträge mit wieder her; Fristlauf beim Start. Ein Restore setzt Nummernkreise zurück: `docs/backup.md` und Modul-README bekommen den Hinweis „Rechnungen seit dem Backup prüfen, Nummernkreis mit ‚Nächste Nummer setzen‘ vorstellen“; die Kopf-Prüfsumme auf ausgegebenen Rechnungen macht einen Rücksprung erkennbar.

## 10. Aufteilung in Jobs (Reihenfolge)

| Job | Inhalt | Voraussetzung |
|---|---|---|
| **3a-i** | **Ernte – Backend:** Tabellen, `/api/harvests` wie Stockkarte, `HARVEST`-Aktionen, Wartezeit-Konflikte, Export/Erase/Records | – (Spec `spec.md`) |
| 3a-ii | Ernte – Oberfläche: Liste am Stand, Assistent, Konflikt-Anzeige, Stockkarte zeigt HARVEST; Entwurf offline | 3a-i |
| 3b | Lager für Arbeitsmaterial: Kategorien `FEED`/`SUPPLIES`/`PACKAGING`/`OTHER`, Futter-Kopplung, manueller Verbrauch, Mindestbestand; Backend + Oberfläche | – (parallel zu 3a möglich) |
| 3c-i | Honig – Backend: Chargen, Gebinde, Abfüllung (Abbuchung/Zubuchung), Losnummer, Wartezeit-Bestätigung, Rückverfolgung (ohne Verkaufsteil) | 3a-i, 3b |
| 3c-ii | Honig – Oberfläche, Etiketten-Druck, Rückverfolgungs-Druck/CSV | 3c-i |
| 3d | Belege: Dateispeicher mit Referenzzählung, Anhänge an Bewegungen (Arzneimittel-Erwerb geschützt) und Charge, Exif-Entfernung; Export `files` | 3b |
| 3e-i | Verkauf – Backend (schlank, siehe unten): Schalter „gewerblich“, Verkauf anonym/mit Kunde und Käufer-Kopie, Storno, Belegnummern, Trigger, Fristlauf, Recht `imkerei.verkauf`, Sperre an Ort und Stelle, Verkaufsteil der Rückverfolgung, CSV; Erase-Test (Abschnitt 8) | 3c-i |
| 3e-ii | Verkauf – Oberfläche: Schnellverkauf am Handy (offline als `sale.create` mit `clientId`, Waren als Schnappschuss), Verkaufsliste mit Storno, Kunden mit Export/Löschen (Löschdialog mit Fristtext), Preise, Einrichtungsassistent, Schalter „gewerblich“ mit Erklärung der Fristen, Auswertung (`GET /api/sales/summary`, drei Tabellen), Verkaufsteil an der Charge; `GET /api/me` auch mit dem Verkaufsrecht allein, Liste höchstens 1000/365 Tage, CSV höchstens 366 Tage. Verkaufsteil in Druck und CSV der Rückverfolgung erst später | 3e-i |
| 3e-iii | DATEV-Buchungsstapel (EXTF, CP1252 ohne neue Abhängigkeit), Kontenrahmen SKR03/SKR04 mit Vorbelegung „bitte prüfen“, kleine Einstellungen (Konten, Berater-/Mandantennummer), Formatprüfung | 3e-i |
| 3f | Rechnungen: Nummernkreis, Snapshot, Druckansicht mit Kopf-Prüfsumme, Kleinbetrags- und Storno-Rechnung, „Nächste Nummer setzen“, Belege an Verkauf/Rechnung, Restore-Hinweis; Erase-Test | 3e-i, 3d |
| 3g | Kasse: Kassenbuch mit Sperre geschlossener Tage, Kassenbericht mit Kopf-Prüfsumme, Offline-Nachzügler, CSV-Export (Datenzugriff), Verfahrensdoku-Vorlage im Wiki; Erase-Test | 3e-i |
| 3h (optional) | XRechnung (UBL) aus dem Snapshot; Preiskalkulator aus Stockkarte | 3f |
| – | Gäste in der Imkerei: Job 4 des Gastkonten-Konzepts (deckt Ernte über Freigaben ab) | Gäste 3 |

**Vereinfachung vom 2026-11-19 (Entscheidung Maintainer):** Über 98 % der Imkerinnen und Imker verkaufen als Hobby; Gewerbliche nutzen eine eigene Buchhaltung. Der Verkauf bleibt deshalb schlank: keine Prüfkette mit Anker und `verify`, keine Kasse, keine Rechnungen, keine Steuerform-Einstellungen in 3e-i. Einzige Einstellung ist der Schalter **„gewerblich“** (`sales_settings.commercial`, Vorgabe aus): Verkäufe werden 3 Jahre ab Ende des Belegjahres aufbewahrt, bei eingeschaltetem Schalter 10 Jahre (R8). Die Frist steht beim Schreiben fest, ein späteres Umschalten ändert nichts, ein Storno hat mindestens die Frist seines Verkaufs. Abweichend von Abschnitt 8 gilt die 10-Jahres-Frist für anonyme Verkäufe und Käufer-Kopien damit nur noch bei gewerblichen Halterinnen und Haltern. Neue Jobfolge: 3e-i (Backend), 3e-ii (Oberfläche), 3e-iii (DATEV); Kasse (3g), Rechnungen (3f), Prüfkette und Steuerform-Einstellungen nur bei Bedarf gewerblicher Nutzer – R6/R7 sind für Hobbyimker nicht nötig.

Mensch-Prüfpunkte R1–R12 vor dem Merge von 3c-ii (R1–R5), 3e-i (R6–R9, R12) und 3f (R10–R11).

**Später (nicht eingeplant):** Kopf der Prüfketten je Tag als Ereignis ins Prüfprotokoll des Kerns (eigene Berechtigung, keine Beträge), sobald der Kern Modul-Ereignisse annimmt.

## 11. Entscheidungen (mit Empfehlung)

| # | Frage | Empfehlung |
|---|---|---|
| E1 | Sperrt ein Wartezeit-Konflikt? | Ernte: nein, nur Warnung (wie Stockkarte). Abfüllen und Verkaufen einer Charge mit Konflikt erst nach ausdrücklicher Bestätigung mit Notiz, Verfasser und Zeitpunkt (`withdrawal_ack_*`). |
| E2 | Dürfen Helfer im Auftrag verkaufen? | Nein in Etappe 3; später eigene Freigabe „Verkauf“ mit Verfasser je Verkauf. |
| E3 | Eigenes Recht für Verkauf? | Ja, `imkerei.verkauf`; Rollenvorschlag „Imker“; nie Gast-Recht; gilt auch für alle `GET`. |
| E4 | Kasse mit TSE? | Nein: offene Ladenkasse + Kassenbericht, deutlicher Hinweis; Cloud-TSE (mit `egress`) nur, falls R6 es verlangt. |
| E5 | Steuerdaten nach Austritt? | Sperre **an Ort und Stelle** bis Fristende: Verkäufe, Rechnungen, Kassenberichte und Belege bleiben unverändert stehen, nur unsichtbar (`retention_holds` mit `held_until`); keine Kopie, keine Fremdschlüssel auf Kunde/Lager; Export-Hinweis vor Austritt. |
| E6 | Rechnung als PDF? | Kein serverseitiges PDF: unveränderlicher Snapshot + versionierte Druckvorlage, PDF über Browser-Druck; Druck mit `html/template` und strenger CSP. |
| E7 | Virenscanner? | Nein (ClamAV braucht ~1 GB RAM); Typ-Whitelist, Sniffing, Download-Header; Belege sieht nur die eigene Person. Später optional Kern-Dienst; bei Weitergabe an Dritte neu bewerten. |
| E8 | Dateigrenzen? | 10 MB je Datei, 250 MB je Person, 5 GB je Modul, per Umgebung änderbar; Prüfung in der Commit-Transaktion, 2 Uploads gleichzeitig je Person. |
| E9 | Löschfrist Kundenstamm? | Kundenstamm (Kontaktwege, Notizen) 3 Jahre nach dem letzten Verkauf (Verjährung § 195 BGB), Hinweis 30 Tage vorher. Name, Anschrift, USt-IdNr. stehen als **Käufer-Kopie** im Verkauf und bleiben mit ihm 10 Jahre (Rückverfolgung, Buchungsbeleg). |
| E10 | Verein als Verkäufer (Vereinshonig)? | Nicht in Etappe 3. |
| E11 | Offline verkaufen? | Ja, nur anonymer Schnellverkauf; Belegnummer beim Abgleich; Rechnungen nur online. Nachzügler für geschlossene Kassentage gehen in den nächsten offenen Tag; Abschluss warnt bei offener Warteschlange. |
| E12 | Nummernformat? | `<Präfix><Jahr>-<NNNN>` je Halterin, lückenlos, Präfix einstellbar (Standard `RE`); Belege `B<Jahr>-<NNNNN>`; Jahr = Belegdatum in Vereinszeitzone; „Nächste Nummer setzen“ nur nach oben. |
| E13 | Verkauf ohne Bestand? | Erlaubt mit Warnung (Ware ist real weg); Abfüllung prüft Honigmenge mit 3 % Toleranz. |
| E14 | HEIC/Fotos? | Server nimmt kein HEIC und entfernt Exif/GPS aus JPEG selbst. Keine HEIC-Bibliothek: Browser, die HEIC lesen können (Safari), wandeln per Canvas in JPEG; sonst Hinweis „Kamera auf JPEG/‚Maximale Kompatibilität‘ stellen“. |
| E15 | Wem gehört die Ernte? | Dem Stand (Halterin); Helfer ab `EDITOR` dürfen anlegen und abschließen (wie Stockkarte, `accessCTE`). |

Review 2026-11-16: eingearbeitet
