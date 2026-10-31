# Browserprüfung

`./scripts/browsercheck` klickt die Abläufe einer Modul-Oberfläche in einem echten Browser durch, so wie es sonst ein Mensch von Hand tut („Handablauf bei 360 px, CSP-Konsole, axe“). Die Prüfung braucht nur Docker. Auf dem Rechner wird nichts installiert und nichts heruntergeladen, und `node_modules` des Rechners wird nicht benutzt. Die Fabrik-Stationen (builder, approver) können sie selbst aufrufen.

## Aufruf

```sh
./scripts/browsercheck                          # Imkerei: Selbsttest + alle Abläufe, Ergebnis in .cache/browsercheck/<zeit>/
./scripts/browsercheck --flow planung           # nur ein Ablauf (auch imkerei/planung)
./scripts/browsercheck --out /tmp/bc            # eigener Ergebnisordner
./scripts/browsercheck --selftest               # nur der Selbsttest: Exit 1 mit genau csp, console, axe, overflow
./scripts/browsercheck --break-secret           # Modul mit falschem Secret: prüft, dass der Aufbau mit Exit 2 scheitert
```

Läuft unter Linux und unter Windows (Git Bash mit Docker Desktop), wie `scripts/go-run`. Ein warmer Lauf (Images im Docker-Cache) dauert rund 2½ Minuten; der erste Lauf baut drei Images und lädt das Playwright-Image (etwa 3,5 GB).

**Exit-Code**

| Exit | Bedeutung |
| --- | --- |
| `0` | grün: alle Abläufe in allen Projekten ohne Befund |
| `1` | Befunde: die Oberfläche hat Fehler (oder ein Schritt ging nicht) |
| `2` | Die Prüfung lief nicht: Build, Start, `/vos/health`, falsches Secret oder ein kaputter Selbsttest |

So können Agenten „Oberfläche kaputt“ (1) von „Prüfung lief nicht“ (2) unterscheiden.

**Ergebnis** im Ausgabeordner:

- `report.md`: höchstens 40 Zeilen, deutsch, zuerst die Befunde. Derselbe Befund in mehreren Läufen ist eine Zeile („in 8 Läufen“).
- `report.json`: `result` (`ok`, `findings`, `setup_failed`), `duration_s`, `csp.module` (der CSP-Header, den die Modul-Seite wirklich bekam), `selftest`, und je Ablauf und Projekt `status`, `findings[]` (`kind`, `page`, `step`, `detail`, `screenshot`), `hints[]` und `screenshots[]`.
- `screenshots/<ablauf>/<projekt>/NN-<schritt>.png`, ein Bild je Prüfschritt, nach einem Fehler zusätzlich `NN-fehler.png`.
- `traces/<ablauf>/<projekt>/trace.zip` je rotem Lauf und `trace.zip` (der erste davon), anzusehen mit `npx playwright show-trace trace.zip` oder unter <https://trace.playwright.dev>.
- `build.log`, `testcore.log`, `module.log`: was beim Bauen und Starten passierte.

Berichte, Screenshots und Traces enthalten nur Testdaten. `.cache/` ist nicht in Git.

## Aufbau

```
Chromium (Runner) ──► 127.0.0.1:8399  vos-testcore ──► Ingress des Kerns ──► 127.0.0.1:8080  Modul-Image
                       localhost:8399           (core/internal/ingress)
                       imkerei-test2345.localhost:8399
```

Drei Container teilen sich einen Netz-Namensraum in einem internen Docker-Netz, also ohne Weg nach draußen:

1. **Testkern** `core/cmd/vos-testcore` (Go, nur Standardbibliothek und Kern-Pakete). Er lauscht nur auf `127.0.0.1:8399` und verweigert jede andere Adresse. `public_url` ist `http://localhost:8399`, das Modul liegt unter `http://<id>-test2345.localhost:8399` (Chromium löst `*.localhost` selbst auf Loopback auf). Davor sitzt der **echte** Ingress des Kerns: dieselbe Standard-CSP, dieselben Cookie- und Header-Regeln, `/vos/*` am Modul-Host ist `404`. Nachgebaut sind nur:
   - OIDC: Discovery, `/oidc/jwks` (Schlüssel bei jedem Start neu, nur im Speicher), `/oidc/authorize` (meldet die Testperson ohne Rückfrage an, prüft `redirect_uri`, PKCE S256 und `nonce`) und `/oidc/token` (Basic-Auth mit dem Secret aus der Datei, Code nur einmal). Die Claims folgen [Modul-Anmeldung](module-anmeldung.md#angaben-claims).
   - `/api/v1/module/members` mit drei erfundenen Mitgliedern.
   - `/sdk/topbar.v1.js` (gebaut aus `web/topbar`) und `/api/v1/topbar` (der Handler des Kerns mit festen Daten, also dieselben CORS-Regeln).
   - Testperson „Anna Imkerin“ mit den Rechten, die `scripts/browsercheck` je Modul nennt (Imkerei: `imkerei.staende.lesen`, `imkerei.staende.schreiben`).
2. **Modul**: das echte Image aus `modules/<id>/Dockerfile`, gestartet wie vom Supervisor: `--read-only`, `--cap-drop ALL`, `no-new-privileges`, Benutzer 65532, Speicher- und CPU-Grenzen aus `module.json`, das Secret als Datei, `/data` als tmpfs. Jeder Lauf beginnt also mit einer leeren Datenbank.
3. **Runner** `web/e2e/Dockerfile`: `mcr.microsoft.com/playwright` (per Digest gepinnt, Browser im Image) mit `@playwright/test` und `@axe-core/playwright` aus `pnpm-lock.yaml`.

Das Secret entsteht bei jedem Lauf neu in einer Temp-Datei, die am Ende gelöscht wird. Ein `trap` räumt Container und Netz auch bei Abbruch weg (`docker ps` ist danach leer).

Der Testkern ist ein Testwerkzeug. `scripts/release` baut ihn nicht, `packaging/build-deb` packt ihn nicht ein (ein Test in `packaging/packaging_test.go` hält das fest).

**Warum nicht der echte Kern?** Er braucht die Einrichtung mit Einmal-Code, einen Admin mit Passkey und TOTP, Rollen und Supervisor mit Docker-Socket, und seine Oberflächen ändern sich ständig. Die reine SPA gegen `fake-server.ts` prüft dagegen weder die echte CSP noch Auslieferung und Anmeldung. Der Testkern nimmt das echte Modul-Image und den echten Ingress, also genau die Stelle, an der die CSP entsteht.

## Was geprüft wird

Vier Projekte, nur Chromium: `mobile-hell`, `mobile-dunkel` (360 × 780), `desktop-hell`, `desktop-dunkel` (1280 × 800), Sprache Deutsch, Zeitzone Europe/Berlin, die Uhr läuft normal.

Nach jedem Schritt und bei jedem offenen Dialog ruft ein Ablauf `vos.check(name)` auf:

- **axe** mit den Tags `wcag2a`, `wcag2aa`, `wcag21a`, `wcag21aa`, `wcag22aa`: `serious` und `critical` sind Befunde, `moderate` und `minor` nur Hinweise (in `report.json` unter `hints`).
- **Waagrechtes Scrollen:** `scrollWidth` größer als die Breite des Viewports ist ein Befund.
- **Screenshot** `NN-<name>.png` der ganzen Seite.

Die ganze Zeit gesammelt und dem nächsten Schritt zugeordnet:

- **csp:** jedes `securitypolicyviolation`-Ereignis (per `addInitScript`). Chromiums eigene Konsolenzeile zur selben Verletzung zählt nicht doppelt.
- **console:** Konsolenmeldungen vom Typ `error`, auch „Failed to load resource“ für 4xx-Antworten.
- **pageerror:** nicht gefangene Fehler im Skript.
- **http:** Antworten ab 500 und fehlgeschlagene Anfragen. Nicht dazu zählen `ERR_ABORTED` (der Browser bricht eine Anfrage selbst ab, etwa bei einer Navigation) und `ERR_BLOCKED_BY_CSP` (steht schon unter csp).
- **step:** ein Schritt ging nicht (Element nicht gefunden, Zeitlimit), mit Fehlerbild und Trace.

Ausnahmen gibt es nur über die kommentierte Liste in `web/e2e/allow.ts` (anfangs leer): Art, Muster für den Text, optional die Seite, und ein Grund.

**Selbsttest.** Vor jedem Lauf öffnet der Runner eine Prüfseite des Testkerns, die wie ein Modul hinter dem Ingress liegt. Sie hat absichtlich ein Inline-Skript, ein `console.error`, ein Feld ohne Label und ein 500 px breites Element. Kommen dabei nicht genau die Befunde csp, console, axe und overflow heraus, je mit Screenshot, ist die Prüfung selbst kaputt, und der Lauf endet mit Exit 2.

## Was nicht geprüft wird

- Der echte Kern: Einrichtung, Passkey, TOTP, Rollen, Supervisor, die Kern-Sitzung in der Leiste. Die Leiste lädt aus dem Testkern und zeigt dessen feste Daten.
- Chromes „Installieren“-Angebot (headless nicht verlässlich), Offline-Neuladen und Service Worker.
- Firefox und WebKit, das Chat-Modul, die übrigen Imkerei-Abläufe, CI auf Codeberg.
- Inhaltliche Gestaltung (Material 3, Texte): Die Screenshots sind für Menschen und Reviewer da.

## Abläufe

| Ablauf | Inhalt |
| --- | --- |
| `imkerei/grundablauf` | anmelden → Leiste sichtbar → Stand → Volk → Durchsicht anlegen, ansehen, bearbeiten, löschen (Löschdialog: Fokus auf „Abbrechen“, Escape schließt, Fokus zurück) |
| `imkerei/planung` | Häufigkeit 3 → Durchsicht planen (Vorschlag „heute“) → am Stand unter „Heute“ → Verschieben → Absagen → neu planen und aus der Zeile erfassen |

## Neuen Ablauf anlegen

1. Datei `web/e2e/flows/<modul>/<ablauf>.spec.ts`. Der Ablaufname ist der Pfad ohne `.spec.ts`, also `<modul>/<ablauf>`.
2. `test` und `expect` aus `../../src/check.ts` nehmen. Das Fixture `vos` sammelt die Befunde, `vos.check('<Schritt>')` prüft und fotografiert.
3. Selektoren über Rolle und zugänglichen Namen (`getByRole`, `getByLabel`). Texte nie abschreiben, sondern aus der Locale-Datei holen: `texts('<paket>')` aus `src/i18n.ts` liest `web/<paket>/src/locales/de.json`. Für Namen mit Datum hilft `upToDate` in `flows/imkerei/steps.ts`. Aus `web/<modul>` wird sonst nichts importiert.
4. Daten legt der Ablauf selbst über die Oberfläche an, mit Namen, die Ablauf und Projekt enthalten: Alle Läufe teilen sich eine Datenbank und laufen parallel.
5. Ein neues Modul braucht in `scripts/browsercheck` die Rechte der Testperson, im Runner-Dockerfile seine Locale-Datei und einen Eintrag hier.
6. `cd web && pnpm --filter @vereinos/e2e typecheck` (macht auch `./scripts/check`), dann `./scripts/browsercheck --flow <ablauf>`.

`web/e2e` hat bewusst kein Skript `test`: `pnpm -r test` in `./scripts/check` startet Playwright nie. Die Logik des Berichts hat Unit-Tests ohne Browser (`pnpm --filter @vereinos/e2e unit`, läuft in `./scripts/check` mit).

**Versionen.** `@playwright/test` in `web/e2e/package.json` und der Tag des Runner-Images in `web/e2e/Dockerfile` müssen gleich sein. Zum Aktualisieren beide zusammen ändern, das Image per `docker pull` holen und den Digest mit `docker image inspect <image:tag> --format '{{index .RepoDigests 0}}'` eintragen.
