## Runde 1
Status: FERTIG
Commits: 86010e0 browsercheck: check core pages against the real vos-core
Geändert:
- `core/cmd/vos-core/Dockerfile.browsercheck` (+ `.dockerignore`): neues Test-Image. Baut `web/app` und `web/topbar` (gepinnte Node/Go-Images aus vos-testcore), `vos-core` mit den Release-Flags, `FROM scratch`, Benutzer 65532. `zoneinfo.zip` liegt über `ZONEINFO` daneben, denn scratch hat keine tzdata und der Kalender braucht Europe/Berlin. `docs/hilfe` und `sdk` sind Teil des Build-Kontexts.
- `scripts/browsercheck`: `--core` (schließt `--module`, `--selftest`, `--break-secret` und Modul-Abläufe aus). Der Kern läuft read-only, `--cap-drop ALL`, mit tmpfs `/data`, im internen Netz, ohne Supervisor. Das Skript wartet höchstens 60 s auf „vos-core listening“, liest den Einmal-Code und gibt ihn per Umgebung weiter (nicht über argv). `core.log` ist geschwärzt, das Roh-Log liegt nur im Temp-Ordner. Danach legt das Skript per CLI eine Modul-Route ohne Modul an (siehe Hinweise). Der Modul-Pfad ist unverändert, er ist nur in einen if/else-Zweig eingerückt.
- `web/e2e/flows/core/setup.ts`, das Projekt `core-setup`: echte Einrichtung mit virtuellem Authenticator, danach Testdaten über die API (3 Mitglieder, Rolle `kassenpruefung`, offener Löschantrag über Einladung, angenommen in einem zweiten Kontext, und Löschung auf Antrag). Läuft ohne Trace und ohne Screenshots.
- `web/e2e/flows/core/{anmelden,schreibtisch,mitglieder,meine-daten,loeschungen,rollen}.spec.ts`: die sechs Abläufe. `anmelden` läuft ohne Trace, weil der Passkey über CDP hineinkommt.
- `web/e2e/src/core.ts` (+ `core.test.ts`): Authenticator, Passkey speichern/einspielen, `request`/`api`/`reauth`, `acceptInvite`, `withLock` und `pace()` (Token-Eimer wie im `ratelimit.go` des Kerns).
- `web/e2e/src/redact.ts`: schwärzt Code (mit und ohne Bindestriche) und private Schlüssel. Der Reporter wendet es auf `report.json` und `report.md` an.
- `env.ts` (Modus `core`, `coreURL`, `setupCode`, `baseURL()`), `report.ts` (Modus core ohne Selbsttest, Einrichtung gescheitert → Exit 2 mit Meldung, „CSP des Kerns“), `findings.ts`/`allow.ts` (optionales Feld `module`), `check.ts` (baseURL, Allowance je Modul), `flow.ts` (`.ts` für setup), `playwright.config.ts` (Projekte `core-setup` + 4 Darstellungen mit storageState und Abhängigkeit), Runner-Dockerfile (Locales von `web/app`).
- `packaging/packaging_test.go`: `TestBrowsercheckCoreImageNotReleased` (AK 6, mit Positivfällen).
- `core/cmd/vos-testcore/browsercheck_test.go`: Skript-Tests mit Docker-Stub für `--core`. Geprüft wird: Code nie auf einer Kommandozeile, core.log geschwärzt, Exit 2 bei fehlendem Code, beendetem Kern und fehlendem Bericht, Aufräumen, Ausschluss der Optionen.
- `docs/browserpruefung.md`: neuer Abschnitt „Kern-Seiten“ mit Aufbau, Testdaten, Takt, „virtueller Authenticator statt Testmodus“, Geheimnissen, Gegenprobe und Exit 2. Angepasst sind auch Aufruf, „Warum nicht der echte Kern?“, „Was nicht geprüft wird“, „Bekannte Befunde“ und die Ablauf-Tabelle. In `CLAUDE.md` steht eine neue Zeile für `--core`.

Prüfungen:
- `./scripts/check`: grün.
- `./scripts/browsercheck --core`: Exit 0, 24/24 grün (6 Abläufe × 4 Darstellungen), etwa 52 s warm. 2 bekannte Befunde sind ausgenommen (siehe unten). Ergebnis in `.cache/browsercheck/run-final/`.
- `./scripts/browsercheck --core --flow core/mitglieder`: Exit 0, nur `core-setup` und 4 × mitglieder (AK 2).
- AK 3 lokal geprüft, nicht committet: Inline-Style über `setAttribute('style')` und `console.error` in `my-data.tsx` ergeben Exit 1 mit den Befunden CSP (`style-src-attr`) und Konsole in allen 4 Projekten. Die Änderung ist zurückgenommen, der Ablauf steht in der Doku.
- AK 4: Skript-Tests mit Stub (fehlender Code, Kern beendet, Runner ohne Bericht). Dazu kommt ein echter Fehllauf (Einrichtung gescheitert → Exit 2 mit Meldung). Nach jedem Lauf sind `docker ps` (nur die fremden vos-test-*) und die vos-bc-Netze leer.
- AK 5: `git diff main -- core/internal core/cmd/vos-core/*.go` ist leer.
- AK 7: Im Ausgabeordner, Traces entpackt, steht weder ein Code-Muster noch ein PKCS8-Schlüsselpräfix. `core.log` enthält `code=<geschwärzt>`.
- AK 8: `./scripts/browsercheck` (Imkerei): Exit 0, 80/80 grün, der Selbsttest erkennt axe, console, csp und overflow.

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- **Bekannter Befund in `allow.ts` (bitte Backlog-Eintrag anlegen, ich darf `factory/backlog.md` nicht ändern):** `GET /api/v1/data-export` und `/members/<id>` antworten mit 404, solange keine Auskunft angefordert ist. Chromium meldet jeden 4xx-Fetch als Konsolenfehler, das betrifft `/konto/meine-daten` und die Mitgliedsseite. Das ist ein echter Produktbefund. Die Behebung braucht eine Änderung der Kern-API (`core/internal/dataexport`), die nach AK 5 verboten ist. Den Eintrag habe ich eng gefasst (`module: 'core'`, verankertes Muster, nur diese zwei Seiten, Test in `allow.test.ts`). Vorschlag für den Backlog: „Folgejob Datenauskunft ohne 404, solange keine Auskunft da ist“: 200/204 mit leerem Zustand statt 404, danach den Eintrag in `allow.ts` und in der Doku entfernen. Ohne diesen Eintrag endet `--core` mit Exit 1 statt 0 (AK 1).
- **Annahmen der Spec geklärt, ohne Produktivcode:**
  - Kern ohne Supervisor: läuft mit leerer Modulliste. Nötig war nur `ZONEINFO`, sonst bricht er mit „unknown time zone Europe/Berlin“ ab.
  - „Meine Daten“: Die Auskunft gilt dem Konto, ein verknüpftes Mitglied ist nicht nötig. Eine API zum Verknüpfen gibt es auch nicht.
- **Offener Löschantrag:** Eine Löschung eines Mitglieds hat nur den Teil „core“ und ist sofort erledigt. Offen bleibt nur die Löschung eines Kontos mit einem Modulteil. Deshalb legt das Skript per Betreiber-CLI (`vos-core oidc-client set` / `ingress set imkerei --upstream http://127.0.0.1:9`, Secret nach /dev/null) eine Route ohne Modul an, nach dem Start und vor dem Runner. Der Kern liest Routen nur beim Start, also zeigt keine Seite ein Modul. Der Modulteil scheitert mit „nicht erreichbar“ und bleibt offen. Der Kern loggt dazu „erasure: part failed, retrying later“, das ist harmlos.
- **Zwei Kern-Grenzen bestimmen den Takt in `core.ts`:**
  - Signaturzähler: Ein Klon-Check im Kern lässt einen geteilten Passkey bei parallelen Anmeldungen scheitern. Die 4 Anmeldungen laufen deshalb seriell unter `withLock`, der Zähler wird zurückgeschrieben.
  - Ratenbegrenzung: 5 sofort, dann 10/min auf POST `/api/v1/auth` je IP, und alles kommt von 127.0.0.1. `pace()` modelliert diesen Eimer mit 10 % Puffer. Ohne `pace()` gab es 429, und Chromium meldet sie als Konsolenfehler.
- **Kein Selbsttest mit `--core`:** Die Prüfseite gehört zum Testkern, `report.md` sagt das. Die Gegenprobe (AK 3) ist dokumentiert.
- **Hinweise aus dem grünen Lauf (keine Befunde):** 3 Ziele < 48 px mobil (Link „Zu den Konten“, Skip-Link, Radio im Einstellungsmenü) und 1 axe „ungeprüft“ (Kontrast eines Navigationslabels im Dunkelmodus). Das sind Kandidaten für spätere UI-Jobs.

## Runde 2
Status: FERTIG
Commits: 14a1591 browsercheck: cap memory and CPU of the core container
Geändert: `scripts/browsercheck` – der vos-core-Container im Modus `--core` bekommt `--memory 512m --memory-swap 512m --cpus 2` (wie die Modul-Container begrenzt, mit mehr Spielraum, da er alle Seiten ausliefert); Kommentar darüber nennt die Grenzen.
Prüfungen: ./scripts/check – grün. `./scripts/browsercheck --core` – grün (exit 0, 24/24, 52 s, Bericht `.cache/browsercheck/20261104T134922Z`); Protokolle in `WT/.cache/check-r2.log` und `WT/.cache/browsercheck-core-r2.log`.
Review-Punkte:
- review-security-1, niedrig (Kern-Container ohne Speicher-/CPU-Grenze): behoben.
- review-code-1, Hinweise Polling im Lock und `sleep 1`: auf Anweisung unverändert.
Hinweise für Reviewer: Nur eine Zeile im `--core`-Pfad geändert; der Testkern-Pfad (ohne `--core`) ist unberührt. 512 MiB reichten im Lauf ohne OOM.
