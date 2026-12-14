## Runde 1
Status: FERTIG
Commits: b0a93216 beitraege: UI for the pre-notice list and the audit report
Geändert:
- `modules/beitraege/internal/store/prenotice.go`: `PrenoticeListFor(..., render, recollect ...string)` reicht die IDs an `selectCharges` weiter (additiv, ohne Feld wie bisher).
- `modules/beitraege/internal/api/prenotices.go`: optionales Feld `recollect_item_ids`; Fehler laufen über das bestehende `fail` (409 `recollect_invalid`, 400 `invalid` bei Duplikaten/mehr als `MaxRecollect`, Prüfung steckt schon in `selectReturns`). Log weiter nur `rows`.
- `modules/beitraege/internal/api/prenotices_test.go`: Tabellentest `TestPrenoticeListRecollect` (unbekannt, nicht zurückgebucht, doppelt, zu viele → keine LIST-Zeile; ohne Feld keine Zeile für den zurückgebuchten Posten; angehakt AM04 → Zeile VFL-1 mit 240,00 und LIST-Zeile 24000). Golden Files unverändert grün.
- `modules/beitraege/README.md`: Route mit `recollect_item_ids?` und Fehlerfällen.
- `modules/beitraege/module.json`: 2026.11.16.
- `web/beitraege/src/lib/api.ts`: `getBlob` (GET-Datei), `requestFile` (POST-Datei mit Namen), beide über dieselbe Fehlerbehandlung wie `requestBlob`; `dispositionName` liest `filename`/`filename*` ohne Pfadanteile; `api.prenoticeList`, `api.auditReport`, `api.auditReportCSV`.
- `web/beitraege/src/types.ts`: `AuditReport`, `AuditReportEntry`, `AUDIT_DETAILS`.
- `web/beitraege/src/api/hooks.ts`: `useAuditReport(since)` (nur der Bericht ohne Namen/IBAN wird im Query-Cache gehalten; Liste/CSV nie).
- `web/beitraege/src/pages/collection-new.tsx`: Abschnitt „Vorabankündigung“ (`PrenoticeList`) bei geladener, nicht leerer Vorschau; Sprachauswahl (Vorgabe UI-Sprache), „Liste drucken“ (`openPrintout`, Fenster vor dem await) und „CSV herunterladen“ (`saveFile`, Name vom Server, sonst `vorabankuendigung-<tag>.csv`/`prenotice-<date>.csv`); eigener `sending`-Ref; `recollect_item_ids` nur mit Häkchen; danach `preview.refetch()`; `recollect_invalid` leert die Häkchen. Tageswechsel leert die Häkchen.
- `web/beitraege/src/pages/audit.tsx` (neu), `app.tsx`, `lib/nav.ts` (`/audit` unter `/collections`), `pages/collections.tsx` (Link „Kassenprüfung“ für alle mit Lesen): Since-Text bzw. „Gesamtes Prüfprotokoll (2 Jahre)“, Zählung, Tabelle mit `<th scope>` bzw. Karten am Handy, Referenz-Link oder „gelöscht“, `detail` über `audit.detail.*` (unbekannt roh), `sub` auf 8 Zeichen gekürzt (null: „System“), Datumsfeld „Seit“ als lokale Mitternacht mit Offset (`lib/format.ts` `localMidnight`), „Zurücksetzen“, CSV mit Sprachauswahl.
- `web/beitraege/src/components/return-dialog.tsx`: Satz zur Unumkehrbarkeit, `<Loading>` bzw. Hinweis mit „Noch einmal versuchen“ an der Zahlerauswahl, „Buchen“ mit Gebühr gesperrt bis die Mandate da sind (Grund per `aria-describedby`), `sr-only` „Warnung:“ vor der MD01/AC04-Warnung.
- `web/beitraege/src/locales/{de,en}.json`: `collect.prenoticeList*`, `returns.irreversible|mandatesError|mandatesFirst|warning`, `audit.*`.
- Tests: `test/fake-server.ts` (`POST /api/prenotices/list` merkt Bodies und liefert HTML/CSV mit `Content-Disposition`, `GET /api/audit-report` und `/csv`), `collections.test.tsx` (Drucken, Popup, CSV/Doppelklick, Häkchen, 409s, leere Vorschau, Tageswechsel, B5-iii-Kleinkram), `rights.test.tsx` (`/audit` + Link mit Lesen, Abschnitt nur mit Einziehen, `/audit` ohne Lesen „Kein Zugriff“), `audit.test.tsx` (neu, inkl. `dispositionName`).
- `docs/hilfe/{de,en}/beitraege-einzug.md`: Absatz zur Liste in `#wiedereinzug`, neuer Abschnitt `#kassenpruefung`; „Als gebucht vermerken“ auf einen Absatz gestrafft, damit 60 Zeilen reichen. `docs/hilfe/hilfe_test.go`: `kassenpruefung` in `required`.
- `web/e2e/flows/beitraege/einzug.spec.ts`: öffnet nach der Zurückweisung `/audit` über den Link, setzt „Seit“ auf gestern und sieht die Zeile des neuen Mandats mit „angelegt“.

Prüfungen: ./scripts/check – grün (inkl. Web, keine übersprungenen Tests). ./scripts/browsercheck --module beitraege – Exit 0, 40/40 grün (erster Lauf fand Ziel < 48 px am Referenz-Link der Karten, behoben mit `min-w-12`).

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- Abweichung von der Spec: `api.prenoticeList` geht nicht über `requestBlob`, sondern über das neue Geschwister `requestFile`, weil `requestBlob` nur den Blob liefert und der CSV-Name aus `Content-Disposition` gebraucht wird. Fehlerbehandlung ist dieselbe (`send` + gemeinsames `fileOf`); `requestBlob` behält Signatur und Verhalten.
- Der Abschnitt „Vorabankündigung“ bleibt sichtbar, während die Vorschau mit neuen Häkchen lädt (Placeholder), die Knöpfe sind dann gesperrt und nennen den Grund – so gehen Sprache und Meldung nicht verloren und der Body passt immer zu den Häkchen.
- Häkchen werden in `choose` geleert, nicht per Effekt: so geht keine Vorschau mit altem Häkchen für den neuen Tag hinaus (Test prüft, dass kein `recollect=` für den neuen Tag gesendet wird).
- Die e2e-Prüfung nutzt „Seit gestern“, weil andere Läufe (parallele Slots) einen nicht zurückgewiesenen Einzug nach dem Mandat hinterlassen könnten.
- `modules/beitraege/internal/crypt` unberührt.
