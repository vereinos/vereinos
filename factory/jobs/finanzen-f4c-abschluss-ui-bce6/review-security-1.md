# Security-Review Runde 1
## Befunde
Keine.

## Ohne Befund geprüft
- Zugriff/Server: Die Routentabelle (`modules/finanzen/internal/api/server.go:295-299`) ist unverändert. `GET /api/years/{y}/closing` verlangt `finanzen.lesen` ohne Teilkassen-Zugang. Das ist fail-closed: Eine Teilkasse ohne `lesen` bekommt 403, die UI-Sperre `NotForSubCash` blendet nur zusätzlich aus. Der Antrag verlangt `abschliessen`. Bestätigen und Zurückziehen/Ablehnen verlangen `abschliessen` oder `bestaetigen`. Die Prüfung auf gleiche Person (`same_person`) bleibt auf dem Server. Die Oberfläche (`lib/rights.ts`, `confirm: read && finanzen.bestaetigen`) blendet nur aus.
- Teilkasse und neues Feld `opening_carried` (`store/accounts.go:190-206`): Das Feld kommt aus derselben Zeile wie `opening_locked`. Die Route `GET /api/accounts` bleibt `partialFiltered`, deshalb filtert der Server nach Konten, bevor er antwortet. `TestOpeningCarriedField` belegt, dass die Teilkasse nur K1 sieht. Der Test läuft lokal grün. SQL ist parametrisiert (`?1`, `?2`), es gibt keine neue Eingabe.
- Eingaben im Client: `year` aus der URL wird nur bei `^\d{4}$` übernommen. Konto- und Antrags-IDs in Pfaden und Links laufen über `id()` oder `encodeURIComponent`. Der Grund wird als React-Text gezeigt, es gibt kein `dangerouslySetInnerHTML`. Die Grenze von 1–140 Zeichen prüft zusätzlich der Server (F4a-ii). `ApiError` übernimmt `keys` und `accounts` nur als String-Arrays und zeigt eigene Texte, nie die Texte des Servers.
- DSGVO: Der Grund liegt nicht im Browser-Speicher (kein local- oder sessionStorage, `useClosing` mit `gcTime: 0`) und erscheint nicht in der Konsole (kein `console.*`). `sub` wird nicht angezeigt, nur `mine`. Am Feld steht der Hinweis „keine Namen“ mit Frist. Der gedruckte Abschlussnachweis (`data-print-closing`) enthält nur Zeitpunkt, Kettenkopf, Anzahlen und Bestände. Der Bereich Wiederöffnen mit dem Grund trägt `print:hidden`. Serverseitig gibt es kein neues Logging. Export und Löschung der Anträge sind unverändert (`TestClosingExportErase`).
- Lieferkette: Es gibt keine neuen Abhängigkeiten. `go.mod`, `package.json` und `pnpm-lock.yaml` sind unverändert.
- Härtung: Druck-CSS ohne Inline-Styles oder externe Ressourcen, also CSP-neutral. Es gibt keine neue Route und keine Änderung an Container oder Headern.
Urteil: OK
