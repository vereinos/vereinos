# Kern K-F3: Vertrag vos-ledger.v1 und Weiterleitung der Buchungsvorschläge

## Ziel
Die Kasse (`finanzen`) soll Buchungsvorschläge der Nebenbücher (`beitraege`, `spenden`, `ehrenamt`) abholen können, ohne dass Module direkt miteinander sprechen (Entscheidung E1 in `docs/konzept-finanzen.md` 3.3: Pull über den Kern, Kern speichert nichts). Dieser Job liefert Vertrag, Manifest-Angaben, den Rückweg im Kern mit Prüfungen und Prüfprotokoll und eine Konformitätsprüfung für Quellen. Damit können B9/S7/EA7 und F8/F9 danach unabhängig gebaut werden.

## Umfang
- **Verträge** `sdk/contracts/`: `vos-ledger.v1.json` (Seite des Feeds), `vos-ledger-ids.v1.json` (IDs eines Jahres), `vos-ledger-sources.v1.json` (Quellenliste des Kerns); Beispiele gültig/ungültig unter `sdk/testdata/vos-ledger/`.
- **SDK** `sdk/vosconform/ledger.go`: `ValidateLedger(body, module, kinds, after, limit)` und `ValidateLedgerIDs(body, module, year, after, limit)`; Konstanten `Ledger`, `LedgerIDs`, `MaxLedgerAnswer = 256 KiB`, `MaxLedgerPage = 200`, `MaxLedgerIDsPage = 2000`. Zusätzlich zum Schema: Größe, `module` wie verlangt, `seq` streng steigend, `after < seq ≤ head`, höchstens `limit` Einträge, `kind` aus den gemeldeten Arten, `text` ohne Steuer- und Formatzeichen (Unicode Cc/Cf; Go-`regexp` kennt kein `\u`, daher nicht im Schema), `date` ein echtes Kalenderdatum (bei IDs nicht nötig), `reverses ≠ id`, `(id, rev)` eindeutig. Fehler nennen Stelle und Regel, nie Werte.
- **SDK** `sdk/vosconform/conformtest/ledger.go`: `conformtest.Ledger(t, call, LedgerOptions{ModuleID, Kinds, Year, Raw, Issuer, Kid, Now})` und `LedgerTarget(after, limit)`, `LedgerIDsTarget(year, after, limit)`.
- **Schema** `sdk/module.schema.json` (eigener, kleiner Commit, getrennt von K-F1s `provides.group`): Recht `core.ledger.read` in `permissions`; `provides.ledger: {"kinds": [{"kind", "name": {"de","en"}, "personal"}]}` mit 1–10 Arten. `core/internal/manifest/ledger.go` prüft Eindeutigkeit der Arten und Namen ohne Formatzeichen (wie `right_names`). Eine Quelle braucht kein Kern-Recht; `provides` ändert sich nur mit Zustimmung (bestehende Regel `consentKinds`).
- **Kern** neues Paket `core/internal/ledgerfwd` (Vorbild `addressdir`/`helperdir` + `modcall`), nur über den Rückkanal (`moduledir.Authorize` mit `core.ledger.read`):
  - `GET /api/v1/module/ledger` → `vos-ledger-sources.v1`: alle Module mit `provides.ledger` im **gespeicherten** Manifest, sortiert nach ID; `reachable` = aktiv mit Upstream und Circuit-Breaker nicht offen (`Disturbed`, wie `modsetup`). Ruft kein Modul auf.
  - `GET /api/v1/module/ledger/{module}?after=&limit=` → `GET /vos/ledger?after=N&limit=M` der Quelle; `GET /api/v1/module/ledger/{module}/ids?year=&after=&limit=` → `GET /vos/ledger/ids?year=Y&after=N&limit=M`. Je Aufruf frisches Aufruf-Token (`aud` = Quelle, `vos_path` bindet die normalisierte Query), Zeitlimit **8 s**, höchstens **256 KiB**, dann Prüfung mit `vosconform`; bei Erfolg geht der Körper unverändert mit `200`, `application/json`, `Cache-Control: no-store` zurück.
  - Defaults: `after=0`, `limit=200` (Feed) bzw. `2000` (IDs). `after` 0…2^53−1, `limit` ≥ 1, `year` 2000–2100; sonst oder bei unbekannten Parametern `400 invalid_request`.
  - Fehlerbilder: unbekanntes Modul oder keine `provides.ledger` → `404 not_found`; nicht aktiv, Breaker offen, Zeitlimit, Verbindungsfehler → `503 source_unavailable`; Status ≠ 200, zu groß, Schema- oder Go-Prüfung verletzt → `502 invalid_source_response`; mehr als 4 gleichzeitige Weiterleitungen im Kern → `429 busy` mit `Retry-After: 1`.
  - Prüfprotokoll: Aktion `module.ledger_read`, Akteur das abrufende Modul, Ziel die Quelle (`module`), Details nur `endpoint` (`feed`/`ids`), `outcome` (`ok`/`invalid`/`unavailable`) und `count`. Geschrieben bei `count > 0` oder Fehler; leere erfolgreiche Abrufe (Polling) nur als Debug-Log ohne Inhalt.
- **Annahme:** Die ID-Abfrage ist abweichend vom Konzept seitenweise (`after`, `limit ≤ 2000`), weil 256 KiB sonst bei Vereinen mit vielen B8-Zeilen nicht für ein Jahr reichen. Keine Kern-Migration nötig (zustandslos, Prüfprotokoll vorhanden) – 0055 bleibt frei.
- **Doku/i18n:** `sdk/pflicht-endpunkte.md` neuer Abschnitt „Buchungsvorschläge (optional)“ und Konformitätsprüfung; `sdk/kern-erreichen.md` Abschnitt „Buchungsvorschläge“; `docs/architektur.md` Abschnitt 4 (eine Zeile) und 5 (`vos-ledger.v1` als erster Vertrag zwischen Modulen); Text für `core.ledger.read` in `web/app/src/locales/{de,en}.json`.

## Nicht im Umfang
Quellen-Endpunkte in `beitraege`/`spenden`/`ehrenamt` (B9/S7/EA7), Abholen und Eingangskorb in `finanzen` (F8/F9), Anzeige von `provides.ledger`/`personal` im Zustimmungsdialog, Retry/Benachrichtigung bei Fehlern (macht die Kasse), Speichern oder Zwischenspeichern von Einträgen im Kern, Gruppen (K-F1).

## Akzeptanzkriterien
1. `vosconform.Validate` akzeptiert die gültigen Beispiele der drei Verträge und lehnt ab: unbekanntes Feld, `text` mit 141 Zeichen, `amount_cents` 0, `direction` `in`, fehlendes `epoch` (Tabellentest).
2. `ValidateLedger` lehnt (Tabellentest) ab: 256 KiB + 1, falsches `module`, fallende oder doppelte `seq`, `seq ≤ after`, `seq > head`, mehr Einträge als `limit`, unbekannte `kind`, Steuer- oder Bidi-Zeichen in `text`, `2026-02-30`, `reverses = id`, doppeltes `(id, rev)`; `ValidateLedgerIDs` analog. Keine Fehlermeldung enthält einen Wert aus dem Körper.
3. `vos module validate` akzeptiert ein Manifest mit `provides.ledger` und `core.ledger.read` und lehnt doppelte Arten, 11 Arten, fehlendes `personal` und Formatzeichen im Namen ab (Testdaten unter `sdk/testdata/`).
4. `GET /api/v1/module/ledger`: ohne Rückkanal `404`, ohne `core.ledger.read` im gespeicherten Manifest `403`; sonst nur Module mit `provides.ledger`, gültig gegen `vos-ledger-sources.v1`, `reachable=false` bei offenem Breaker oder inaktivem Modul, ohne einen Aufruf an Module (Test mit Zähl-Fake).
5. Feed-Weiterleitung mit Fake-Quelle (httptest, prüft das Token mit `sdk/vosauth`): die Quelle sieht genau `/vos/ledger?after=5&limit=200` mit `aud` = Quelle und passendem `vos_path`; das Ergebnis kommt byte-gleich zurück.
6. ID-Weiterleitung analog mit `year`, `after`, `limit`; `year=1999`, `limit=0`, `limit=201` (Feed), `limit=2001` (IDs), `after=-1` und ein unbekannter Parameter ergeben `400 invalid_request` ohne Aufruf der Quelle.
7. Quelle antwortet nicht binnen 8 s (Test mit verkürztem Limit), ist inaktiv oder hat offenen Breaker → `503 source_unavailable`; Quelle liefert 257 KiB, `500`, ungültiges JSON oder Schema-Verstoß → `502 invalid_source_response`; Körper der Quelle erscheint weder in der Antwort noch im Log.
8. Unbekanntes Modul und Modul ohne `provides.ledger` → `404 not_found`; der fünfte gleichzeitige Aufruf → `429 busy`.
9. Prüfprotokoll: ein erfolgreicher Abruf mit 3 Einträgen ergibt genau einen Eintrag `module.ledger_read` mit `endpoint=feed`, `outcome=ok`, `count=3`; ein leerer erfolgreicher Abruf ergibt keinen; ein `502` ergibt `outcome=invalid`. Details enthalten keine IDs, Beträge oder Texte.
10. `conformtest.Ledger` besteht mit einer konformen Fake-Quelle in `sdk/vosconform/conformtest` und schlägt fehl bei Fakes, die (a) `limit` übergehen, (b) `epoch` zwischen Seiten wechseln, (c) in `/ids` eine `(id, rev)` des Feeds im Jahr auslassen, (d) ohne Token `200` liefern. Geprüft werden außerdem: Durchblättern bis `head`, `after=head` liefert leer, `POST` → `405`, ungültige Parameter → `400 invalid`. Der Lauf ändert nichts.
11. `sdk/vosconform` und `conformtest` importieren nichts aus `core/internal` oder `modules/` (bestehender Import-Test deckt die neuen Dateien ab).
12. Doku-Abschnitte und i18n-Schlüssel (de + en) liegen vor; `./scripts/check` ist grün.

## Sicherheit & Datenschutz
- Rechte beider Seiten: Abrufer braucht `core.ledger.read` im gespeicherten, bestätigten Manifest; Quelle muss `provides.ledger` im gespeicherten Manifest haben und aktiv sein. Das Aufruf-Token bindet Methode, Pfad und Query, die Quelle prüft es wie jeden `/vos/*`-Aufruf.
- Der Vertrag enthält keine direkten Identifikatoren (keine Namen, IBAN, Mitgliedsnummern, Mandatsreferenzen, freien Texte); Einzelposten sind pseudonyme personenbezogene Daten und tragen `personal: true` an der Art. Der Kern speichert nichts, loggt weder Query noch Körper (nur Modul, Status, Dauer, Anzahl); das Prüfprotokoll hält nur die Zählung (Aufbewahrung wie das Prüfprotokoll, 1 Jahr).
- Eine kompromittierte Quelle kann Vorschläge fälschen, aber nicht buchen (Mensch bestätigt in der Kasse); Größen-, Zeit- und Parallelitätsgrenzen schützen den Kern.

## Vorbild
Intern: `vos-club-export.v1` (Cursor, Weiterleitung über `modcall`), `addressdir` (Rückkanal, Zählung im Prüfprotokoll), `conformtest.Setup`/`ClubExport`. Extern das Feed-Muster mit Epoche und Sequenz, wie es Event-Feeds (z. B. Atom-Archive, CouchDB `_changes` mit `since`) nutzen.

## Schnittstelle für F8/F9/S7/EA7
Quelle: `GET /vos/ledger?after=<seq>&limit=<1..200>` und `GET /vos/ledger/ids?year=YYYY&after=<seq>&limit=<1..2000>`, nur `GET` (sonst `405`), falsche Parameter `400 invalid`. Kasse: die Kern-Pfade oben. `vos-ledger.v1.json` wörtlich:
```json
{"$schema": "https://json-schema.org/draft/2020-12/schema",
 "$id": "https://codeberg.org/oerm/vereinos/sdk/contracts/vos-ledger.v1.json",
 "title": "VereinOS booking suggestions of a sub-ledger (vos-ledger.v1)",
 "description": "Answer 200 of GET <module>/vos/ledger?after=&limit= of a module with provides.ledger, forwarded by the core. Entries with seq > after, ascending, at most limit. Entries never change: corrections are a new rev or reverses. No direct identifiers. At most 256 KiB; text has no control or format characters and date is a real date (vosconform.ValidateLedger).",
 "type": "object", "additionalProperties": false,
 "required": ["contract", "module", "epoch", "head", "entries"],
 "properties": {
  "contract": {"const": "vos-ledger.v1"},
  "module": {"type": "string", "pattern": "^[a-z][a-z0-9-]{1,31}$"},
  "epoch": {"type": "string", "pattern": "^[A-Za-z0-9_-]{16,64}$", "description": "Random at creation of the feed, new after a confirmed restore of the source."},
  "head": {"type": "integer", "minimum": 0, "maximum": 9007199254740991, "description": "Highest seq of the feed."},
  "entries": {"type": "array", "maxItems": 200, "items": {"$ref": "#/$defs/entry"}}
 },
 "$defs": {
  "entry": {"type": "object", "additionalProperties": false,
   "required": ["seq", "id", "rev", "kind", "date", "direction", "amount_cents", "account_hint", "text", "count"],
   "properties": {
    "seq": {"type": "integer", "minimum": 1, "maximum": 9007199254740991},
    "id": {"$ref": "#/$defs/uuid"},
    "rev": {"type": "integer", "minimum": 1, "maximum": 1000},
    "kind": {"type": "string", "maxLength": 64, "pattern": "^[a-z][a-z0-9-]*(\\.[a-z][a-z0-9-]*)*$", "description": "A kind of provides.ledger."},
    "date": {"type": "string", "pattern": "^[0-9]{4}-[0-9]{2}-[0-9]{2}$"},
    "direction": {"enum": ["IN", "OUT"]},
    "amount_cents": {"type": "integer", "minimum": 1, "maximum": 100000000000},
    "account_hint": {"enum": ["BANK", "CASH"]},
    "area_hint": {"enum": ["IDEELL", "VV", "ZB", "WGB"]},
    "category_hint": {"type": "string", "pattern": "^[a-z][a-z0-9_]{0,63}$", "description": "Key of the category template."},
    "text": {"type": "string", "minLength": 1, "maxLength": 140, "description": "From fixed templates of the source, never free text."},
    "count": {"type": "integer", "minimum": 1, "maximum": 1000000},
    "bank_ref": {"type": "object", "additionalProperties": false, "minProperties": 1, "properties": {
      "msg_id": {"$ref": "#/$defs/sepa"}, "pmt_inf_id": {"$ref": "#/$defs/sepa"}, "end_to_end_id": {"$ref": "#/$defs/sepa"},
      "line_key": {"type": "string", "pattern": "^[A-Za-z0-9_-]{1,64}$", "description": "voscamt.LineKey of the bank line."}}},
    "reverses": {"$ref": "#/$defs/uuid"},
    "doc_ref": {"type": "string", "pattern": "^[A-Za-z0-9._-]{1,32}$", "description": "Reference of the source such as EA-2026-0012."}
   }},
  "uuid": {"type": "string", "pattern": "^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$"},
  "sepa": {"type": "string", "pattern": "^[A-Za-z0-9/?:().,'+ -]{1,35}$"}
 }}
```
`vos-ledger-ids.v1`: `{"contract": "vos-ledger-ids.v1", "module", "epoch", "year": 2000–2100, "ids": [{"seq", "id", "rev"}]}` (≤ 2000, alle Einträge mit `date` im Jahr, aufsteigend nach `seq`; letzte Seite kürzer als `limit`). `vos-ledger-sources.v1`: `{"sources": [{"module", "name": {"de","en"}, "reachable", "kinds": [{"kind", "name": {"de","en"}, "personal"}]}]}`. Beide ohne Zusatzfelder, gleiche Muster wie oben.

## Später
- Anzeige von `provides.ledger` mit `personal` im Zustimmungsdialog und in der Modulübersicht.
- Quellen B9/S7/EA7, Abnehmer F8/F9; `waiver.v1` (Spenden K-C) über dieselbe Weiterleitung.
- Drosselung je Abrufer-Quelle-Paar, falls die globale Grenze nicht reicht.
