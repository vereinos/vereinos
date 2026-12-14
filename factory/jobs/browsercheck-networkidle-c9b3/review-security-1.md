# Security-Review Runde 1
## Befunde
1. [niedrig] web/e2e/src/check.ts:365 – Der `idle`-Hinweis nimmt `pathOf(r.url())`, also Pfad **und Query**. `clean`/`redact` schwärzen nur die Geheimnisse des Laufs (Einrichtungscode, Passkey-Schlüssel), keine Kennungen (UUIDs) und keine Query-Werte. Damit stehen etwa `GET /api/inventory/movements/<uuid>/attachments/<uuid>` oder `/api/reports/year/csv?basis=beeyear&year=…` im Klartext in `report.json`/`report.md`. Die bestehenden `http`-Befunde (check.ts:231, 243) machen es genauso, die Daten sind erfunden, und keine URL der Abläufe trägt ein Token in der Query. Der Gast-Token steht im Fragment und im POST-Body, nicht in der URL. Daher kein konkreter Fehlerfall, nur eine Härtung → bei Gelegenheit im Hinweis nur `u.pathname` ausgeben oder die Query als `?…` kürzen. Das gemeinsam für `http` und `idle` lösen, kein Muss für diesen Job.

## Ohne Befund geprüft
- Umfang: `git diff main...HEAD --name-only` ändert nur `web/e2e/**` und `docs/browserpruefung.md`. Kein Produktcode, keine `package.json` oder Lockfile, keine neue Abhängigkeit. `errors` kommt aus dem schon vorhandenen `@playwright/test`.
- Schwärzung des Hinweises: Methode und Pfad laufen durch `clean(…, runSecrets(), 120)`. Zusätzlich schwärzt der Reporter beim Schreiben ganz `report.json`/`report.md` (report.ts:706–714). Die Fundstellen-Zeile nutzt nur Ablauf, Projekt und Schritt (`plain`, 120 Zeichen). Bodys und Header-Werte werden nicht protokolliert. `pageFetch.text` geht nur an den Testcode zurück und wird nirgends in Details übernommen. Die Fehlerwege lesen ihren Body und verwerfen ihn.
- `pageFetch` schwächt keine Prüfung ab:
  - Status-Prüfungen (200/201) bleiben gleich.
  - `content-type` (text/csv), `content-disposition` (`^attachment;`) und die CSP des Belegs (`default-src 'none'; sandbox`) und der Shell werden weiter genau geprüft, nur über klein geschriebene Header-Namen.
  - `credentials: 'same-origin'` ist auch der Standard von `fetch`. Die Aufrufe ohne ausdrückliche Angabe hatten also dieselbe Sitzung.
  - `cache: 'no-store'` gilt jetzt für alle Aufrufe. Damit kommt jede Antwort sicher vom Server, das ist eher strenger.
  - Origin und CSRF ändern sich nicht: Der Aufruf läuft weiter aus der Seite, und POST/PATCH bekommen weiter `Content-Type: application/json`.
  - Der entfallene `Accept`-Header beim Gast-Link prüfte nichts. Auf `Cache-Control` oder 401/403 prüfte keine der umgestellten Stellen.
  - Die Logik der mehrstufigen Abläufe bleibt in der Seite, dazu kommt nur `await r.text()`.
- Kein Befund geht verloren: `settle` ersetzt nur das bisherige `.catch(() => {})`. Bei einem Timeout kommt ein Hinweis dazu, andere Fehler bleiben still wie vorher, und danach laufen Frame-Wartezeit, axe, Overflow und Screenshot unverändert weiter. CSP-, Konsolen-, `pageerror`- und Netz-Befunde (≥ 500, `requestfailed`) sammeln weiter die Listener. `this.open.delete` in `requestfailed` steht vor der bisherigen Auswertung und ändert sie nicht. Exit-Code, `result` und `SELFTEST_KINDS` hängen nicht an `hints`, das belegen die zwei neuen Tests in report.test.ts.
- Ressourcen: Im Set `open` bleibt höchstens eine Anfrage ohne Abschluss-Ereignis liegen, gebunden an die Lebensdauer eines Tests.
Urteil: OK
