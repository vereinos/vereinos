# Imkerei 3c-i: Honig – Chargen, Glasarten, Abfüllung, Rückverfolgung (Backend)

## Ziel
Eine Imkerin kann heute ernten (3a-i) und Material lagern (3b), aber nicht festhalten, welcher Honig in welche Gläser ging. Danach legt sie aus abgeschlossenen Ernten eine Charge mit Losnummer an, bestätigt Wartezeit-Konflikte ausdrücklich, füllt in Glasarten ab (Material wird ab-, Fertigware `HONEY` je Los mit MHD zugebucht) und verfolgt jede Charge zurück: Ernten → Völker → Behandlungen. Nur Backend; Oberfläche folgt in 3c-ii.

## Umfang
- **Migration `0015_honey.sql`** (Konzept Abschnitt 4, `STRICT`): `honey_lots` (inkl. `closed`, `withdrawal_ack_at/_note/_by_sub`, `UNIQUE(owner_sub, lot_number)`), `jar_types` (`UNIQUE(owner_sub, name)`), `jar_type_parts` (`item_id → stock_items`, ohne `ON DELETE`), `honey_fillings` (`lot_id CASCADE`, `jar_type_id`, `product_item_id → stock_items`, `created_by_sub`); `harvests.honey_lot_id → honey_lots ON DELETE SET NULL`; `stock_items` + `honey_type`, `jar_type_id` (`UNIQUE(owner_sub, honey_type, jar_type_id)` wo gesetzt); `stock_movements` + `filling_id → honey_fillings ON DELETE CASCADE`, `created_by_sub`. Verkaufsspalten (`sale_price_cents`, `vat_rate`, `REVERSAL`, `sale_line_id`) kommen in 3e-i.
- **Store** `internal/store/honey.go` (+ `honey_test.go`), Regeln wie Stockkarte `honey-rules.ts`/`honey.service.ts`:
  - Losnummer: Vorschlag `YYYY-CODE-NN` (Jahr der Ernte in `VOS_TIMEZONE`, Sorten-Codes der Stockkarte-Vorgaben, sonst erste zwei Buchstaben, sonst `HO`; laufende Nummer je Jahr+Code); Format 1–40 Zeichen `^[\p{L}\p{N}][\p{L}\p{N}\-/._ ]*$`.
  - Charge: Ernten (≤ 50) müssen `COMPLETED`, am eigenen Stand (`apiaries.owner_sub`) und in keiner anderen Charge sein; Menge > 0 ≤ 100 000 kg; Wassergehalt 10–30 mit Ampel (`ok|aboveQualityMark|aboveLimit`, HonigV 20/23 %, DIB 18/21,4 %, Heide über Sortenname). Nach der ersten Abfüllung sind Losnummer und Sorte fest; Menge nicht unter abgefüllt/1,03. Löschen nur ohne Abfüllung (sonst 409, „schließen“).
  - Wartezeit: Konflikte der Charge = Vereinigung der Konflikte ihrer Ernten (`WithdrawalConflicts` aus 3a-i). Bestätigung mit Notiz (1–500 Zeichen, ohne Steuer-/Bidi-Zeichen) setzt `withdrawal_ack_*`; Ändern der Ernte-Liste löscht die Bestätigung. Abfüllen einer Charge mit Konflikt ohne Bestätigung: 409 `withdrawal_unconfirmed` (E1).
  - Glasart: Name 1–60, Füllgewicht 10–5000 g (fest, sobald benutzt; dann nur archivieren), ≤ 10 Teile aus eigenen, nicht archivierten Posten der Kategorien `PACKAGING`, `SUPPLIES`, `OTHER`, Menge je Glas > 0 ≤ 1000. Löschen nur unbenutzt (sonst 409).
  - Abfüllung: Charge offen, ≤ 10 Zeilen (je Glasart einmal, 1–10 000 Gläser), MHD > Datum (Vorgabe +2 Jahre liefert der Vorschlag), Honig gesamt ≤ Menge × 1,03 (E13). In einer Transaktion: je Zeile `honey_fillings`-Zeile, Fertigware-Posten `HONEY`/`pcs` je Sorte×Glasart anlegen bzw. entarchivieren, `PRODUCTION` +n mit `lot_number` und `expiry_date` = MHD, `CONSUMPTION` je Teil; fehlender Materialbestand ist nur Warnung in der Antwort. Löschen einer Abfüllung nur, solange alle ihre Gläser des Loses noch im Lager sind (sonst 409); Bewegungen gehen per CASCADE mit.
  - Lager (3b anpassen): `HONEY`-Posten entstehen nur durch Abfüllung (Anlegen weiter 400); von Hand nur `ADJUSTMENT`/`CONSUMPTION` mit Losnummer eines offenen Loses des Postens, kein `PURCHASE`; Kategorie wechselt nie von/zu `HONEY`; Posten in einer Glasart oder mit Abfüllung nicht löschbar (409).
  - Ernte (3a-i anpassen): Wiedereröffnen einer Ernte mit Charge 409 `harvest_in_lot`; Ernte-JSON und Export tragen `honeyLotId`.
- **Rückverfolgung** `Trace(lot)`: Charge → Ernten (Datum, Stand-Name) → Völker (Namenskopie, Waben, Menge) → Behandlungen dieser Völker in den 365 Tagen bis zum jeweiligen Erntetag (Mittel, Tag, Wartezeit, Konflikt ja/nein; gelöschte Völker als Kopie ohne Behandlungen) → Abfüllungen (Glasart, Anzahl, MHD, Restbestand). Kein Verkaufsteil.
- **API** (`internal/api/honey.go`, Pfade wie Stockkarte, alle mit `apiRight(RightWrite, …)`, auch `GET`): `GET|POST /api/honey/lots`, `GET|PATCH|DELETE /api/honey/lots/{id}`, `POST /api/honey/lots/{id}/withdrawal-ack`, `GET /api/honey/lots/{id}/trace`, `POST /api/honey/lots/{id}/fillings`, `DELETE /api/honey/fillings/{id}`, `GET /api/honey/lot-number?honeyType=&harvestDate=`, `GET|POST /api/honey/jar-types`, `PATCH|DELETE /api/honey/jar-types/{id}`. Lot-Liste filterbar `?lotNumber=` (für Rückverfolgung ab Fertigware-Los). Kein Eintrag in `helperRoutes`/`helperPrefixes`; nichts unter `/api/harvests`.
- **`/vos`**: Export (Chargen mit Bestätigung, Abfüllungen, Glasarten mit Teilen, neue Spalten an Posten/Bewegungen, `honeyLotId` an Ernten); Erase der Halterin löscht Abfüllungen, Chargen, Glasarten, dann Lager wie heute; `/vos/records` neu `honey_lots`, `honey_fillings`, `jar_types` (Zweck Bestandsführung und Rückverfolgung, Art. 6 Abs. 1 lit. b/f, Frist „durch die Halterin, mit `/vos/erase`“).
- **Offline:** keine Client-ID/Idempotenz für Abfüllung; nur online (Konzept Abschnitt 5).
- **Doku/Version:** `modules/imkerei/README.md` (Stand 3c-i, Abschnitt Honig mit Endpunkten), `docs/datenschutz/imkerei.md`; `module.json` → `2026.11.10`; `imkerei`-Eintrag aus `packaging/module-images.json` entfernen.

## Nicht im Umfang
Oberfläche, Etiketten-Druck, Rückverfolgungs-Druck/CSV, Abbuchungs-Vorschau-Endpunkt (3c-ii); Belege an Charge (3d); Preise, Verkauf, Recht `imkerei.verkauf`, Verkaufsteil der Rückverfolgung (3e-i); Sperre von Chargen bis Fristende (R4).

## Akzeptanzkriterien
1. Migration 0015 läuft auf einer 0014-Datenbank; `PRAGMA foreign_key_check` leer; Neustart idempotent.
2. Charge aus zwei eigenen `COMPLETED`-Ernten: Menge, `honeyLotId` gesetzt; Ernte im Entwurf, am fremden Stand oder schon in einer Charge → 400; doppelte Losnummer derselben Person 409, bei anderer Person erlaubt.
3. `GET /api/honey/lot-number` liefert `2026-FT-01`, nach Anlage `2026-FT-02`; unbekannte Sorte „Akazie“ → `AK`.
4. Charge mit Wartezeit-Konflikt: Abfüllen 409 `withdrawal_unconfirmed`; nach Bestätigung mit Notiz 201, Bestätigung trägt Zeitpunkt und Kennung; Ernte-Liste ändern setzt sie zurück.
5. Abfüllung 10 × 500 g: `PRODUCTION` +10 mit Los und MHD am neu angelegten `HONEY`-Posten, `CONSUMPTION` je Teil; `GET /api/inventory/items/{id}/lots` zeigt Los mit MHD; fehlender Deckel-Bestand → 201 mit Warnung.
6. Honig über Menge × 1,03 → 400; MHD ≤ Datum → 400; geschlossene Charge → 400.
7. Abfüllung löschen: entfernt Abfüllung und alle ihre Bewegungen; nach einer manuellen Abbuchung eines Glases desselben Loses → 409.
8. Nach Abfüllung: Losnummer/Sorte ändern 400, Charge löschen 409, Glasart-Füllgewicht ändern 400, Glasart löschen 409; Ernte der Charge wiedereröffnen 409.
9. `HONEY`-Posten per `POST /api/inventory/items` → 400; `PURCHASE` darauf → 400; `ADJUSTMENT` mit fremder Losnummer → 400.
10. `GET …/trace` liefert Ernten, Völker (auch gelöschtes als Namenskopie), Behandlungen im Zeitraum mit Konflikt-Kennzeichen und Abfüllungen.
11. Rollen-Tabellentest über alle neuen Routen: Halterin ok; Helfer EDITOR/VIEWER auf fremde Charge/Glasart/Abfüllung 404; Sitzung nur `staende.lesen` 403; Sitzung nur `imkerei.helfen` 403 (auch `GET`); fremde Origin bei Schreiben 403.
12. `/vos/export` enthält die neuen Daten; `/vos/erase` der Halterin entfernt sie vollständig (Bestandsbuch-Sperren bleiben), `foreign_key_check` leer; `/vos/records` nennt die drei Datenarten; `./scripts/check` grün.

## Sicherheit & Datenschutz
- Alles nur für `owner_sub` der Sitzung; fremde und unbekannte IDs geben dasselbe 404; Ernten nur über `apiaries.owner_sub`, nie über Freigaben.
- Gäste: Allowlist in `apiWith` bleibt unverändert; Test belegt 403 für helfen-only.
- Personenbezug: `withdrawal_ack_by_sub`, `created_by_sub` (immer die Halterin), Notizen als Freitext. Keine Losnummern, Sorten, Mengen oder Notizen in Logs.
- **R4 offen:** Chargen/Abfüllungen sind wie im Konzept durch die Halterin und mit `/vos/erase` löschbar; ein Stand-Löschen entfernt Ernten, die Charge bleibt ohne sie. Stelle in Store (Erase) und README mit `R4` markieren, damit eine spätere Sperre bis Fristende dort ansetzt.
- Rückverfolgung zeigt nur Behandlungen der eigenen Völker; Verkaufsdaten erst mit `imkerei.verkauf` (3e-i).

## Vorbild
Stockkarte `apps/backend/src/honey/` und `packages/shared-schemas/src/honey/`: Datenmodell, Losnummer-Regel, Sorten-Codes, Wassergehalt-Ampel, 3 % Toleranz, MHD +2 Jahre, Fertigware je Sorte×Glasart, Lösch-Regeln. Abweichend: Wartezeit-Bestätigung (E1), Rückverfolgungs-Endpunkt, Pflicht-Endpunkte `/vos`.

## Später
3c-ii Oberfläche (Assistent Charge/Abfüllung mit „Später“/„Jetzt nicht“), Abbuchungs-Vorschau, Etiketten, Rückverfolgung als Druck/CSV; 3d Belege an Charge; 3e-i Verkaufsteil der Rückverfolgung, Preise je Fertigware; R4-Sperre nach Klärung.
