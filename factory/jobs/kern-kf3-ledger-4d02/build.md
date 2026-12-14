## Runde 1
Status: FERTIG
Commits: d1881c96 sdk: core.ledger.read and provides.ledger in the module schema · a674666d sdk: vos-ledger.v1 contracts, ValidateLedger and conformtest.Ledger · 151e00d5 core: forward booking suggestions of sub-ledgers (K-F3)
Geändert:
- `sdk/module.schema.json` – eigener Commit, nur `core.ledger.read` im Enum und `provides.ledger` (zwischen `exports` und `tools`; K-F1s `provides.group` nicht berührt).
- `core/internal/manifest/ledger.go` (+ `manifest.go`) – `LedgerRead` in `CorePermissions`, `Provides.Ledger` (`*Ledger`, `Personal *bool`, damit fehlendes `personal` erkennbar ist), Prüfung 1–10 Arten, eindeutig, Muster wie im Vertrag, Namen per `validLabel`; `KindNames()`.
- `core/internal/manifest/ledger_test.go`, `notifications_test.go` – Tabellentest Kern vs. Editor-Schema, Testdaten; Zähler der `$defs/label`-Verweise 4 → 6.
- `sdk/testdata/ledger/{ok,refused}` + `scripts/check` – `vos module validate` akzeptiert Quelle und Abrufer, lehnt doppelte Art, 11 Arten, fehlendes `personal`, Bidi-Zeichen im Namen ab (AK3).
- `sdk/contracts/vos-ledger.v1.json` (wörtlich aus der Spec), `vos-ledger-ids.v1.json`, `vos-ledger-sources.v1.json`; Beispiele unter `sdk/testdata/vos-ledger/{valid,invalid}` (AK1).
- `sdk/vosconform/ledger.go` – `ValidateLedger`, `ValidateLedgerIDs`, Konstanten; Zahlen als float64 gelesen, damit kein Decoder-Fehler einen Wert zitiert (AK2).
- `sdk/vosconform/validate_test.go` – `TestImports` prüft jetzt auch `conformtest/*.go` (AK11; vorher nur das Paketverzeichnis).
- `sdk/vosconform/conformtest/ledger.go` – `Ledger`, `LedgerOptions`, `LedgerTarget`, `LedgerIDsTarget`; Tests mit Referenzquelle und vier kaputten Fakes (AK10).
- `core/internal/ledgerfwd/` – neuer Handler (Liste, Feed, IDs) über `moduledir.Authorize`, Semaphore 4, `modcall` mit 8 s, Prüfung, Prüfprotokoll (AK4–9).
- `core/cmd/vos-core/ledgerfwd_wiring.go`, `backchannel.go`, `main.go` – nur Rückkanal; Quellen aus gespeicherten Manifesten + Ingress-Routen, `Disturbed` des Ingress; Wiring-Test über Socket und TCP.
- `sdk/pflicht-endpunkte.md`, `sdk/kern-erreichen.md`, `docs/architektur.md` (Abschnitt 4 und 5) – Doku; `web/app/src/locales/{de,en}.json`, `web/app/src/lib/modules.ts` (+Test) – Text und Eintrag in `MODULE_PERMISSIONS` für `core.ledger.read` (AK12).
Prüfungen: ./scripts/check – grün (inkl. Web: `pnpm install --offline` im Worktree, damit typecheck/vitest nicht übersprungen werden)
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- Keine Kern-Migration, keine Module, nichts unter `packaging/` geändert.
- `HEAD` ist wegen `moduledir.Authorize` erlaubt und wird als `GET` an die Quelle weitergeleitet (Body entfällt). Die Liste nutzt `moduledir.WriteJSON` (ETag, `private, no-cache`) wie die anderen Verzeichnisse; nur die weitergeleiteten Seiten haben `no-store`.
- Reihenfolge der Prüfungen bei Seiten: Rückkanal (404) → Methode → Client → Recht (403) → unbekannte/doppelte Parameter (400) → Werte (400) → Quelle bekannt (404) → aktiv/Breaker (503) → Slot (429) → Aufruf. Ein ungültiger Modulname im Pfad ist sofort 404, noch vor der Anmeldung.
- Prüfprotokoll: `ok` nur bei `count > 0`; schlägt das Schreiben fehl, geht kein Vorschlag hinaus (500, wie `addressdir`). Bei Fehlern (502/503) wird `count=0` protokolliert; ein Fehler beim Protokollieren ändert dann nur das Log. 400/403/404/429 sind Fehler der Anfrage, nicht der Quelle, und stehen nicht im Prüfprotokoll.
- „aktiv“ = Ingress-Route mit Upstream (wie `clubexport`/`modsetup`), „gestört“ = `ingress.Proxy.Disturbed`.
- `conformtest.Ledger` blättert mit `limit=2`, vergleicht `(id, rev, seq)` von Feed und IDs des Jahres in beide Richtungen und liest am Ende die erste Seite erneut (byte-gleich), um „ändert nichts“ zu prüfen. Unbekannte Parameter prüft es bei der Quelle nicht (der Kern schickt nie welche).
- `sdk/vosconform/conformtest/conformtest_test.go` ist schon vorher nicht gofmt-sauber (sdk liegt außerhalb von `scripts/check`s gofmt); nicht angefasst.

## Runde 2
Status: FERTIG
Commits: b9e98078 ledger: GET-only pages, honest consent text (K-F3 review)
Geändert:
- `web/app/src/locales/{de,en}.json` – `core_ledger_read` neu: nennt Datum, Betrag und Art, sagt das Wozu („damit sie in der Kasse verbucht werden können“), ohne „über den Kern“, mit „Die Einträge können sich trotzdem auf einzelne Personen beziehen.“ / „The entries can still relate to individual people.“
- `core/internal/moduledir/moduledir.go` (+Test `TestAuthorizeGet`) – `AuthorizeGet`: wie `Authorize`, aber nur GET (405 mit `Allow: GET`); gemeinsame interne `authorize`, `Authorize` unverändert im Verhalten. Nötig, weil eine Methodenprüfung vor `Authorize` im Handler einem Aufruf außerhalb des Rückwegs 405 statt 404 geben würde.
- `core/internal/ledgerfwd/ledgerfwd.go` (+Test `TestForwardHead`) – Feed und IDs über `AuthorizeGet`; HEAD → 405 vor jedem Slot, Aufruf und Prüfprotokoll; die Quellenliste beantwortet HEAD weiter (wie die anderen Verzeichnisse); toter HEAD-Zweig beim Schreiben entfernt; Paketkommentar ergänzt.
- `sdk/kern-erreichen.md` – 405-Zeile: `Allow: GET, HEAD` für Quellen, `Allow: GET` für Feed/IDs, mit Grund.
- `sdk/vosconform/conformtest/ledger.go` (+Fake `repeat` in `ledger_test.go`) – `(id, rev)` über alle Seiten des Feeds eindeutig; Doc-Kommentar ergänzt.
Prüfungen: ./scripts/check – grün (✓ all checks passed, # skipped 0); neue Tests einzeln mit `-v` gelaufen.
Review-Punkte:
- UX 1 (mittel, Text klingt nach „keine Personendaten“) – behoben.
- UX 2 („über den Kern“) – behoben, gestrichen.
- UX 3 (Wozu fehlt) – behoben.
- UX 4 – nur zur Kenntnis, nichts zu tun.
- Security 1 (HEAD ruft Quelle und protokolliert) – behoben: 405 mit `Allow: GET`. Gewählt statt „200 ohne Abruf“, weil das zu `addressdir` passt (nur die Methode, die wirklich etwas tut, sonst 405) und eine HEAD-Antwort ohne Abruf keine echten Header (Länge) hätte.
- Code 1 (Doc-Kommentar zu Cache-Control der Liste) – war schon im Paketkommentar/build.md dokumentiert; nicht weiter geändert (Auftrag: sonst nichts ändern).
- Code 2 (gofmt für sdk in scripts/check) – Folgearbeit, nicht Teil dieses Jobs; die geänderten SDK-Dateien sind gofmt-sauber.
- Code 3 ((id, rev) über Seiten) – behoben.
- Code 4 (Konflikt mit K-F1) – kein Codepunkt; Merge-Reihenfolge legt der Orchestrator fest.
Hinweise für Reviewer:
- Der neue Text ist ca. 300 Zeichen (de), etwas länger als `core_register_address`; keine langen unteilbaren Wörter. `./scripts/browsercheck` habe ich nicht laufen lassen.
- Nicht mit main gemergt.
