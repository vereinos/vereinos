# Security-Review Runde 1
## Befunde
Keine.

## Ohne Befund geprüft
- Zugriff: Die Knöpfe „Als gebucht vermerken“ und „Von der Bank zurückgewiesen“ werden nur ausgeblendet. Entscheiden tut der Server: Die Route `POST /api/collections/{id}/state` verlangt `RightCollect` (`modules/beitraege/internal/api/server.go:241`). Die Restore-Sperre (`restore_unconfirmed`, server.go:443), die Fälligkeit (`not_due`, server.go:449) und das Pflicht-Häkchen (`invalid("statement_checked")`, `internal/store/collections.go:775`) prüft ebenfalls der Server. Die Vergleiche `due` und `locked` in `collection.tsx` sind reine Bedienhilfen.
- IDOR: Die Lauf-ID kommt aus `?id=` und geht mit `encodeURIComponent` in den Pfad (`lib/api.ts`). Die Zuordnung liegt unverändert beim Server, und die Go-Routen sind nicht geändert.
- Schreibende Anfragen laufen über `lib/api.ts` (`request`). Kein eigener fetch, und es kommt kein neuer Endpunkt dazu. `rejectCollection` sendet einen festen Body `{to:"REJECTED", statement_checked:true}` ohne Benutzereingabe.
- Doppeltes Senden: derselbe `sending`-Ref wie in B5-i. Der Zurückweisen-Knopf ist zusätzlich an `checked`, `busy` und `online` gebunden.
- Eingaben und Injection: keine freien Eingaben. Die Hilfe-Links sind feste Pfade hinter `coreOrigin(me.coreUrl)` mit `rel="noopener noreferrer"`. Die neuen i18n-Texte werden als React-Text gerendert, nicht als HTML.
- Fehlermeldungen: Die neuen Codes `not_due` und `invalid`/`statement_checked` werden auf eigene Texte abgebildet, es erscheinen keine Interna.
- Datenschutz: keine neue Datenart und kein neuer Speicher. Die IBAN bleibt verdeckt (`creditor_iban` wie bisher), und die URLs enthalten nur die Lauf-ID. `askSetup` nennt nur Rolle und Recht und schlägt keine Personen nach. Die Spalte „Unterschrieben“ ist nur ausgeblendet, es kommen keine neuen Daten dazu.
- Hilfe: `hilfe_test.go` setzt `maxLines` auf 60 und ergänzt die neue Seite. `TestContent` prüft weiter auf rohes HTML, Bilder und erlaubte Linkziele.
- Lieferkette: keine neue Abhängigkeit (`package.json` und Lockfile unverändert, `cn` kommt aus dem vorhandenen `@vereinos/ui`).
- Härtung und Container: keine Änderung an Kern, Go-Routen, Manifest-Rechten oder Containern. In `module.json` hat sich nur die Version geändert.

Urteil: OK
