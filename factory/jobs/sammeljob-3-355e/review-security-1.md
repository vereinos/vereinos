# Security-Review Runde 1
## Befunde
Keine.

## Ohne Befund geprüft
- `docs/architektur.md:139` (Signaturkette): Die Zeile stimmt mit `docs/installation.md` überein. Signiert ist `SHA256SUMS` (`SHA256SUMS.sig`, `ssh-keygen -Y verify`, Namensraum `vereinos-release`), nicht das `.deb`; danach prüft man die Prüfsumme von `install.sh` und dem `.deb` je über ihre Zeile in `SHA256SUMS`. Die Zeile verspricht nicht mehr, als die Anleitung leistet: Sie nennt kein signiertes Paket und keine Signaturprüfung durch `install.sh`. Das Update über ein geprüftes `.deb` entspricht `installation.md#update`. Die Aussage, dass es kein apt-Repository gibt, stimmt (installation.md:243).
- `sdk/calendar.md`: Ich habe jede Zeile gegen `core/internal/calendar/module.go` geprüft: `200 {}` (Zeile 207), `204` bei DELETE (127), `405` mit `Allow: PUT, DELETE` (83 f.), `409 too_many` (195). `403` liefert `forbidden` mit `rights`. „Immer gleich, ob die Zielgruppe jemanden trifft“ steht weiter da, die Doku verrät also keine Empfänger.
- `sdk/inbox.md`: geprüft gegen `core/internal/inbox/board_http.go`: `invalid_body` mit `fields.meta=required` (154), `not_pdf` (222), `507 quota_exceeded` (226), `409 key_conflict` (228). Die Erfolgszeile `202` enthält weiter keine Zahlen über Empfänger. In den Beispielen stehen keine Personendaten.
- Test mit Fake-Timern: Die Prüfung der 1-s-Sperre wird nicht schwächer, sondern strenger. Die Komponente hält „Bestätigen“ über `setTimeout`/`clearTimeout` (`terminal-confirm-dialog.tsx:77 f.`), und genau diese beiden Funktionen werden gefälscht. Der Test prüft jetzt, dass „Bestätigen“ nach `CONFIRM_HOLD_MS - 1` ms noch gesperrt ist und ein Klick nichts sendet. Er prüft auch, dass die Sperre nach dem Tausch der Anfrage neu startet. Vorher galt nur „gesperrt bei 0 ms, frei nach 1020 ms“. Alle bisherigen `expect`s bleiben. Der Bericht belegt mit der Gegenprobe, dass der Test bei Haltezeit 0, ohne Timer und bei einer um 1 ms zu kurzen Haltezeit fehlschlägt. Die Komponente ist unverändert.
- `flush()` in `web/app/src/test/render.tsx`: Ohne Fake-Timer läuft unverändert der alte Zweig. `afterEach` stellt die echten Timer wieder her, die Fake-Timer reichen also nicht in andere Tests.
- Lieferkette: keine neuen Abhängigkeiten. Kein Code des Kerns und keine Rechte, Endpunkte oder Daten wurden geändert.

Urteil: OK
