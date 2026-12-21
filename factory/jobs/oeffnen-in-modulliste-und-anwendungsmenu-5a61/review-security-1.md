# Security-Review Runde 1
## Befunde
(keine)

## Ohne Befund geprüft
- Umfang: Der Diff ändert nur die Oberfläche (`web/app`), die e2e und die Doku. Kern, SDK, Topbar und Rechte bleiben unverändert. Das eingeschränkte Ergebnis (ohne Anwendungsmenü) bringt also keinen neuen Server-Endpunkt und kein neues Feld in `GET /api/v1/topbar`.
- Zugriff: `GET /api/v1/modules/{id}/address` bleibt auf dem Server hinter `core.modules.manage`. Die Karte fragt nur, wenn der Katalog geladen ist (`canManage`) und das Modul frisch ist. 403 und 404 geben frei und lösen keine Wiederholung aus. Die Sperre ist reine Bedienführung und keine Zugriffskontrolle; ein Umgehen öffnet nur die Seite, die das Konto ohnehin sieht.
- IDOR/Injection: Die Modul-ID geht über `encodeURIComponent` in den Pfad (`getModuleAddress`). Die Antwort wird gegen `ADDRESS_STATES` geprüft. `href`-Werte (`m.url`, `setup.url`) sind unverändert wie bisher. `sameOrigin` nutzt `new URL` mit try/catch und sperrt bei ungültigen Adressen nicht. Der Domain-Link ist die feste Konstante `DOMAIN_PATH`.
- Last/DoS: Es wird nur im 15-min-Fenster abgefragt, alle 5 s, höchstens 10 min, mit Abbruch über `AbortController` beim Unmount. Alte Module lösen keine Abfrage aus (Test mit 5 Modulen). Die Timer-Verzögerung ist auf 2^31−1 ms begrenzt.
- Fehlermeldungen: Es werden keine Interna angezeigt, nur vorhandene i18n-Texte. Host, Grund und Zeiten bleiben hinter `core.system.read`.
- Geheimnisse: keine Schlüssel oder Tokens im Diff, auch nicht in den e2e-Stubs.
- DSGVO: Es gibt keine personenbezogenen Daten, keine Speicherung und keine Logs. `/vos/export` und `/vos/erase` sind nicht betroffen.
- Lieferkette: keine neue Abhängigkeit, `package.json` und Lockfile sind unverändert.
- Härtung/CSP: Es gibt kein Inline-Script und kein `dangerouslySetInnerHTML`. Der Browsercheck mit CSP ist laut build.md grün. `target="_blank"` behält `rel="noopener noreferrer"`.
- Modulgrenzen: Module erhalten keine neue Schnittstelle.

Urteil: OK
