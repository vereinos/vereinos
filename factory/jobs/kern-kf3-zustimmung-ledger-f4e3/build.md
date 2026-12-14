## Runde 1
Status: FERTIG
Commits: f970efb7 Show provides.ledger in the module consent dialogs
Geändert:
- `core/internal/manifest/ledger.go`: Prüfung je Art aus `validateLedger` in `validateLedgerKinds` herausgezogen; neues `ValidLedgerKinds` nutzt sie (gemeinsamer Code, keine Kopie), dazu höchstens 10; leere Liste = kein `provides.ledger`.
- `core/internal/manifest/ledger_test.go`: `TestValidLedgerKinds` läuft über dieselbe Tabelle `ledgerCases` wie `TestLedger` und belegt gleiche Urteile.
- `core/internal/supervisor/catalog.go`: `CatalogLedgerKind`, `CatalogModule.Ledger`, `CatalogPrevious.Ledger` (nie `null`, bei unlesbarer `module.json` `[]`).
- `core/internal/supervisor/*_test.go`: `TestCatalogLedger` (Reihenfolge, previous, unlesbar, nicht installiert, consent `provides`), `TestConsentChanges` + `TestUpdateConsent` (Art hinzu / `personal` false→true ohne Zustimmung → `consent_required`, mit Zustimmung läuft).
- `core/internal/modules/jobs.go`, `manage.go`: Felder `ledger`/`previous.ledger` lesen (als `manifest.LedgerKind`), mit `ValidLedgerKinds` prüfen, ungültig → `problem=ledger` und Eintrag weg; in `GET /api/v1/modules/catalog` weitergeben; fehlendes Feld → `[]`.
- `core/internal/modules/jobs_test.go`, `manage_test.go`: tabellengetriebener `TestClientCatalogLedger` (gültig, 10 Arten, älterer Supervisor, leer, installiert, zu viele, doppelt, Muster, ohne de/en, ohne personal, ungültig unter previous); JSON-Erwartung des Katalogs ergänzt.
- `web/app/src/lib/modules.ts`: Typ `LedgerKind`, Parser `toLedger`, `ledgerChanges(e)`.
- `web/app/src/components/module-ledger.tsx` (neu): `LedgerSection` (nach „Gäste“ im Hinzufügen-Dialog) und `LedgerKindList` (Name in UI-Sprache, Kennung, bei `personal` Hinweis mit Icon).
- `web/app/src/components/module-dialogs.tsx`, `module-update-dialog.tsx`: Einbindung; im Update unter `provides` wie die Gast-Rechte.
- `web/app/src/locales/{de,en}.json`: `modules.ledger.{title,intro,personal}`, `modules.update.ledger`, `modules.update.provides` nennt „Buchungsvorschläge für die Kasse“.
- `web/app/src/pages/admin-modules-ledger.test.tsx` (neu): vitest für Hinzufügen (de/en, ohne Abschnitt bei fehlendem `ledger`), Update (nur neue/neu personenbezogene Arten), Parser, Texte.
- `web/e2e/flows/core/modul-kasse.spec.ts` (neu): Katalog, Übersicht, Aufträge per `page.route`; bestehende Abläufe unverändert.
- `docs/supervisor-schnittstelle.md`: Felder `ledger`, `previous.ledger` mit Beispiel-JSON; `docs/hilfe/{de,en}/module.md`: je ein Satz in Hinzufügen- und Aktualisieren-Absatz, weiter 60 Zeilen.
- `scripts/check`: gofmt auch über `sdk`; `sdk/vosconform/conformtest/conformtest_test.go` nur gofmt.
- `core/internal/ledgerfwd/ledgerfwd.go`: Paketkommentar neu umbrochen (Tabelle zweizeilig je Endpunkt), keine Zeile über 80 Zeichen; `ledgerfwd_test.go`: HEAD auf Liste und Seite ohne Rückweg → `404 not_found`, kein Aufruf, kein Prüfprotokoll.
Prüfungen: ./scripts/check – grün („✓ all checks passed“, „# skipped 0“). ./scripts/browsercheck --core – Exit 0, 160/160 grün (40 Abläufe × 4 Projekte, 260 Tests), inkl. core/modul-kasse; Ordner `.cache/browsercheck/20261130T103838Z` im WT.
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- Problem `ledger` gilt auch für ein ungültiges `previous.ledger` (nicht `previous`), damit das Log die Ursache nennt.
- Der Kern dekodiert die Arten als `manifest.LedgerKind` (`personal *bool`), so greift auch die Regel „personal gesetzt“; `personal` als Text macht den Eintrag `malformed`.
- Einleitungstext nennt das Modul per Name („Spenden bietet der Vereinskasse …, etwa als Tagessummen …“) und gilt in Hinzufügen und Update gleich.
- Keine Migration, keine neue Zustimmungsart, kein Audit-Detail (Festlegungen der Spec); keine Feed-Sperre im Kern (Maintainer-Entscheidung nach Empfehlung).
