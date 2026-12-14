# Security-Review Runde 1
## Befunde
Keine.

## Ohne Befund geprüft
- Testkern-Selbsttest: Die Änderung liegt nur in `core/cmd/vos-testcore/selftest.go` (+ Test). Sie enthält statisches HTML/CSS und weder neue Routen noch Rechte. `packaging/packaging_test.go:575-598` stellt weiter sicher, dass `vos-testcore` in keiner Paketdatei vorkommt. Kein Kern-Paket unter `core/internal` wurde geändert.
- CSP: Weder Ingress noch Kern noch `index.html`/Vite-Konfiguration wurden geändert. `TestSelftestPage` vergleicht weiter mit `wantCSP`. Das Inline-Skript der Prüfseite ist wie bisher ein absichtlicher Fehler und wird durch die CSP blockiert.
- Kein `dangerouslySetInnerHTML`, kein `innerHTML`, kein neues `fetch` im Diff. Die neuen Texte kommen über i18n (`admin.terminal.skip` de/en).
- Terminal-Sprunglink (`web/app/src/pages/admin-terminal.tsx`): `href="#"` mit `preventDefault`, er verschiebt nur den Fokus und schickt nichts an die Shell oder den WebSocket. Das bestätigt auch der Ablauf `core/terminal.spec.ts`.
- Modul-Dialoge (`module-dialogs.tsx`): Nur DOM-Reihenfolge und ARIA haben sich geändert. Die Fehlertexte kommen weiter aus `useManageErrorText`, ohne Interna vom Server. Die Rechte- und Re-Auth-Logik ist unverändert.
- HelpLink: `target="_blank"` mit `rel="noopener noreferrer"` bleibt erhalten.
- Imkerei: Nur Klassen der eigenen Oberfläche, keine Änderung an den Modulgrenzen.
- Browserprüfung (`web/e2e/src/check.ts`): Die Ausnahme für `opacity: 0` ohne Label betrifft nur die Messung der Zielflächen und berührt keine Sicherheitsprüfung (csp, console, axe bleiben unverändert).
- Keine neuen Abhängigkeiten, keine neuen Daten, keine Logs mit personenbezogenen Daten.

Urteil: OK
