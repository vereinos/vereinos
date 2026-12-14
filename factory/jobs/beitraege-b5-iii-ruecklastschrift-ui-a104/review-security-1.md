# Security-Review Runde 1
## Befunde
Keine.
## Ohne Befund geprüft
- Zugriff: Der Diff ändert nur die Oberfläche. Die Route `POST /api/collection-items/{id}/return` ist serverseitig an `RightCollect` gebunden (`modules/beitraege/internal/api/server.go:246`). Die Prüfungen auf `BOOKED`, die Frist von 13 Monaten, MD01 ohne Gebühr, `MaxReturnFeeCents`, `fee_actual`, `fee_member` (das Mitglied muss Posten im Einzugsposten haben) und `recollect` (nur AM04/MS02/SL01, aktives Mandat, offener Schlüssel, höchstens `MaxRecollect`) liegen im Store (`internal/store/returns.go`). Die UI-Sperren (Knopf nur mit `may.collect`, `BOOKED` und ohne `returned`) dienen nur der Bedienung.
- IDOR/Pfade: IDs gehen per `encodeURIComponent` in Pfad und Link (`returnItem`, `/mandate?id=`). `recollect=` wird über `URLSearchParams.append` gebaut, also ohne Query-Injection.
- Doppelte Sendung: `sending`-Ref im `ReturnDialog`, und `payments_return_once` verhindert serverseitig eine Doppelbuchung.
- Eingaben: Tag und Betrag werden am Feld begrenzt (`returnBounds`, `RETURN_FEE` = 1..5000 Cent, gleich `store.MaxReturnFeeCents`). Der Server entscheidet trotzdem selbst. Ohne Betrag oder bei MD01 geht kein `fee_*` hinaus.
- Ausgabe: Alle Texte laufen über React und i18next (escaped), ohne `dangerouslySetInnerHTML`. Unbekannte Grundcodes vom Server werden nur als Text gezeigt.
- DSGVO: keine neue Datenart und kein neuer Speicher. Die Gebühr hat keine Vorgabe (R8). Die Texte `returns.feeHint` und `returns.feeActual` stimmen mit R8 überein. Die IBAN kommt nur in der schon vorhandenen Form des Einzugspostens vor, und keine Route öffnet sie. Namen kommen aus dem Register-Cache und landen nicht in URLs oder Logs, denn URLs enthalten nur IDs. Es gibt keine neuen `console`-Ausgaben.
- Grundcode: wird nur auf den Lauf-, Vorschau- und Postenseiten gezeigt, also hinter `beitraege.lesen`.
- Lieferkette: keine neue Abhängigkeit. `lucide-react` ist schon vorhanden. `package.json` und Lockfile sind unverändert.
- Härtung/Module: keine Go-Routen, keine Container- oder Manifeständerung außer der Version in `module.json`. Fehlertexte kommen über `errorKey` aus i18n-Schlüsseln, ohne Interna.
Urteil: OK
