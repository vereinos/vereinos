# Security-Review Runde 1
## Befunde
Keine.

## Ohne Befund geprüft
- Umfang: `git diff main...HEAD` (29 Dateien) berührt nur `web/`, `docs/` und Doku/Version in `modules/finanzen` (README, `module.json` nur `version` 2026.11.47 → 2026.11.48). Kein Go-Code unter `modules/finanzen/internal` oder `core/`, keine Migration, keine neue Route, kein neues Recht. Der Manifest-Diff ändert keine Rechte und keinen Ingress.
- Server-Rechte: Die fünf genutzten Routen bestehen seit F6-i in `modules/finanzen/internal/api/server.go:366-371` (GET mit `RightRead`, POST/DELETE mit `RightClose`). Die Oberfläche blendet nur aus. Keine Prüfung findet allein im Client statt.
- `/reserves` liegt in `app.tsx` hinter `NotForSubCash`. `sub-cash.test.tsx` prüft, dass eine reine Teilkasse auf `/reserves` „Kein Zugriff“ sieht und keinen Aufruf an `/api/(reserves|reserve-moves)` oder `/api/years/…` sendet. `teilkasse.spec.ts` prüft dasselbe als E2E.
- Leser: Die Knöpfe für Anlegen, Löschen, Zuführung/Auflösung und Gegeneintrag sowie die Aktionsspalte hängen an `may.close` (`pages/reserves.tsx:220,230,443,499,516,535,553`). „Drucken“ ist ohne Schreibrecht sichtbar. Der E2E-Schritt in `teilkasse-lesen.spec.ts` prüft das.
- Ausgabe der Freitexte: In der Seite, in `lib/reserves.ts` und in den drei Dialogen gibt es kein `dangerouslySetInnerHTML`, `innerHTML`, `<Trans>` und kein `eval`. Name, Zweck, Fundstelle und Grund werden als React-Text ausgegeben, auch in der Druckansicht, denn das ist dasselbe DOM mit `print:`-Klassen.
- Pfade: Die IDs in `lib/api.ts` laufen durch das vorhandene `id()`, das Jahr ist `number`. Ein Pfad-Trick in den Routen ist so nicht möglich.
- Freitexte im Speicher: Der Hook nutzt `gcTime: 0` und `staleTime: 0`. Es gibt keine Ablage in `localStorage` oder `sessionStorage` und keine Ausgabe über `console`. Fehler laufen über `errorKey` und zeigen Texte nach Code, keine Antwort-Interna.
- `vite.config.ts`: Die Erweiterung steht nur in `server.fs.allow`. Das gilt nur für den Dev-Server (`pnpm dev`, Port 5178) und für Vitest, nicht für `build`. Das gebaute Modul ändert sich dadurch nicht. Freigegeben ist nur `docs/hilfe`: Hilfeseiten (`de/`, `en/`, öffentlich ausgeliefert) und drei Go-Dateien, die ohnehin im Repo stehen. Geheimnisse liegen dort keine. Gebraucht wird die Freigabe nur für `?raw`-Importe in `reserves.test.tsx`. Andere Teile von `docs/` werden nicht freigegeben.
- Druck-CSS (`index.css`): Es enthält nur Darstellungsregeln unter `@media print` mit `:has([data-print-reserves])`. Es gibt keine externen Ressourcen, kein `url()` und keine Wirkung auf die CSP.
- E2E-Leerzustand: `page.route`/`page.unroute` bleiben in `web/e2e/flows/finanzen/ruecklagen.spec.ts:63-75`. `page.evaluate` liest dort die echte Antwort, die Route liefert sie geleert aus. Im Produktcode gibt es kein Gegenstück.
- CSP und Härtung: Es gibt kein neues Inline-Skript und keinen fremden Ursprung. `window.print()` ist unkritisch. Die CSP selbst ändert sich nicht.
- Lieferkette: Es gibt keine Änderung an `package.json`, `pnpm-lock.yaml` oder `go.mod`, also keine neuen Abhängigkeiten.
- DSGVO: Es gibt keine neue Datenart und keine neue Löschfrist. Die Dialoge weisen bei Zweck und Fundstelle auf „keine Namen“ hin. Export und Löschung der Rücklagen sind Backend-Sache (F6-i), hier unverändert.

Urteil: OK
