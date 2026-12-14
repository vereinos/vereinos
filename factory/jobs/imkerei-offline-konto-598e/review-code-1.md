# Code-Review Runde 1
Prüfungen: ./scripts/check – grün
## Befunde
Keine.

Geprüft gegen die Akzeptanzkriterien der Spec:
- Reihenfolge der Prüfungen in `apiWith` (401 → Origin 403 → Konto 412 → Recht 403 → Content-Type 415) entspricht genau Punkt 8 der Spec; `account_test.go` deckt sie mit einer eigenen Tabelle ab (Kriterium 4).
- `accountMatches` behandelt fehlenden Header als Treffer, leeren oder mehrfachen Header als Fehlschlag, Vergleich über `subtle.ConstantTimeCompare` (Kriterien 1–3).
- Go-Tests: Tabelle über `POST /api/inspections`, `PATCH /api/inspections/{id}`, `POST /api/quick-checks` und zusätzlich `GET /api/apiaries` (über die Spec hinaus, sinnvoll); prüft 412-Code, dass keine Durchsicht/Schnellkontrolle entsteht, und dass weder Hash noch Subject im Log auftauchen.
- Client: `request`/`submit` reichen `headers`/`account` optional durch, ohne `account` kein Header (Kriterium 5). `sync.ts` liest das gebundene Konto je Eintrag neu (`const bound = account` in der Schleife), so dass ein `accountUnbound()` während eines Laufs ihn sofort stoppt; `outcome(412)` = `'account'` lässt `attempts`/`nextTryAt` unverändert und setzt `paused`+`wrongAccount` (Kriterium 6). `accountBound` setzt beides zurück (Kriterium 7). `useMe` ruft bei fehlgeschlagenem `bindAccount` `accountUnbound()` auf; der Test mit erzwungenem `clearAll`-Fehler zeigt, dass danach weder `syncNow()` noch `syncNow({force:true})` sendet (Kriterium 8).
- `queue.tsx` zeigt bei `wrongAccount` den neuen Text statt `queue.paused`; de/en-Texte stimmen wortgleich mit der Spec überein (Kriterium 9).
- README („Ohne Netz“, „Zwei Tabs“, „Restrisiko“, CSRF-Absatz) wie in der Spec verlangt ergänzt.
- Modulgrenzen gewahrt (nur `modules/imkerei`, `web/imkerei`), keine neue Abhängigkeit, keine neue Datenart, `/vos/records` unverändert.
- Keine Polling-Zusätze, keine neuen Zeitlimits nötig; Header-Vergleich ist O(1) pro Anfrage, keine Schleifen über die Warteschlange im Server.

Urteil: OK
