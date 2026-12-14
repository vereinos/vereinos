# Code-Review Runde 1
Prüfungen: ./scripts/check – grün (gofmt, vet, Go-Tests inkl. `modules/imkerei/internal/webui` und `internal/api`, Modul-Manifeste, `pnpm -r typecheck`, `pnpm -r test`; `imkerei typecheck: Done`, `imkerei test: 6 Dateien, 104 Tests grün`).

## Befunde
1. [niedrig] `factory/jobs/imkerei-oberflaeche-geruest-f8dc/build.md:38` – Akzeptanzkriterium 10 (manueller Ablauf unter Docker Desktop mit laufendem Kern) ist nicht durchgeführt worden. Die Begründung (braucht laufenden Kern mit OIDC) ist nachvollziehbar und durch Go- und vitest-Tests indirekt abgedeckt (`TestSilentSignIn`, `renew.test.ts`, `session.test.tsx`); kein Showstopper, aber beim nächsten Job mit laufendem Kern nachholen oder im Backlog vermerken.
2. [niedrig] `web/imkerei/src/components/session-page.tsx:32-34` – „Anmelden“ ist ein einfaches `<a href="/login">`, kein `goTo` aus `lib/navigate.ts`. Das ist korrekt, weil `/login` ein Serverpfad ist und kein App-Route-Wechsel über den Router sein darf; der no-fixed-colors-Test erlaubt `location`-Verlassen nur in `navigate.ts`, ein `<a href>` fällt nicht darunter. Kein Fehler, nur zur Nachvollziehbarkeit vermerkt.

Stichproben zu den Akzeptanzkriterien:
- Kriterium 1 (Build, `.gitkeep`, `git status` sauber): `vite.config.ts` räumt `static/` bis auf `.gitkeep` ab (`cleanOutDir`), Bauausgabe laut Build-Bericht sauber.
- Kriterium 2: `./scripts/check` zeigt `imkerei test: Test Files 6 passed, Tests 104 passed` in der Ausgabe – bestätigt.
- Kriterium 3: `modules/imkerei/internal/webui/webui_test.go` prüft `/`, `/hives/abc`, `assets/*` (immutable), `/api/x`, `/oidc/x`, `/vos/x`, `/.gitkeep`, `POST /` → 404, `ui_not_built` ohne Build – vollständig wie gefordert.
- Kriterium 4: `TestShell` in `signin_test.go` prüft `GET /` ohne Sitzung → 200 ohne Redirect für `/`, `/apiaries`, `/hives/abc`; `TestSignIn` prüft `/api/me` 401 ohne, `core_url == issuer` mit Sitzung.
- Kriterium 5: `TestSilentSignIn` prüft `prompt=none` bei `silent=1`, keines ohne, `login_required` bei stiller Anmeldung → 302 `/login`, bei sichtbarer Anmeldung Fehlerseite ohne Redirect (keine Schleife) – deckungsgleich mit der Spec.
- Kriterium 6: `renew.ts` (`ROUTE`-Regex, `RESERVED`, `MAX_ROUTE`) und `renew.test.ts` prüfen die Allowlist inkl. `//evil.example`, `/\evil`, `https://…`, `/login`, `/api/x` → `null`.
- Kriterium 7: `triedRecently`/`unauthorized()` in `session.tsx` und `renew.test.ts`/`session.test.tsx` decken den zweiten 401 → `expired` und das Verhalten nach „Abmelden“ (auch tab-übergreifend über `storage`-Event) ab.
- Kriterium 8: `no-fixed-colors.test.ts` verbietet feste Farben und `innerHTML`/`dangerouslySetInnerHTML` etc.; `i18n.test.tsx` vorhanden; `de.json`/`en.json` haben identische Schlüsselstruktur.
- Kriterium 9: Dockerfile baut zweistufig (Node → Go → scratch), Build laut Baubericht erfolgreich, Container lief mit `--read-only`.

Keine Abweichungen von CLAUDE.md gefunden: Stdlib-first, `net/http` mit Zeitlimits (`tokenTimeout`), Fehler mit `%w` eingepackt (`fmt.Errorf("call: %w", err)`), keine neuen Abhängigkeiten außer den in der Spec erlaubten (gleiche Versionen wie Chat, ohne `lucide-react`), Texte durchgängig über i18next, keine festen Farben, Personendaten (Name/Rechte) bleiben im React-Zustand, Web-Storage nur Zeitstempel/Route/Flag. Die dokumentierten Abweichungen in `build.md` (`Config.UI` für Testbarkeit, Ort des Sitzungstests, reservierte Präfixe segmentweise geprüft) sind begründet und unkritisch; im Code durch `env_test.go` (`UI: webui.New(shellFiles)`) nachvollziehbar.

Urteil: OK
