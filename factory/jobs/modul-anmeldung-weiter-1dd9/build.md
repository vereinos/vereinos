## Runde 1
Status: FERTIG
Commits: e1f7921 Follow weiter from the sign-in page when already signed in
Geändert:
- `web/app/src/components/auth-gate.tsx` – angemeldet auf `/anmelden` mit gültigem `weiter` (`continuePath`) → `ContinueToModule` statt `Navigate to="/"`; `secondFactor.enforced` wird vorher geprüft und leitet nie weiter.
- `web/app/src/components/continue-to-module.tsx` (neu) – volle Navigation per `goTo` von der Kern-Seite aus (einmal je Seitenaufruf, Ref-Schutz gegen StrictMode); bei erkannter Schleife Hinweis mit „Weiter zum Modul“ (`goTo`) und „Zur Startseite“.
- `web/app/src/lib/continue-guard.ts` (neu) – `claimContinue`: Merker `vereinos.continueModule` in `sessionStorage` (Ziel + Zeitstempel, 30 s Fenster), alles in try/catch; ohne `sessionStorage` kein automatischer Sprung, sondern gleich der Hinweis.
- `web/app/src/locales/de.json`, `en.json` – Texte `auth.continue.*`.
- `web/app/src/pages/sign-in.test.tsx` – Tests für AK 1–3 (goTo mit genau dem Ziel; evil/`//…`/`/verwaltung` → Startseite; zweiter Aufruf → kein zweites goTo, Hinweis, Knopf ruft goTo; enforced → keine Weiterleitung) und für `claimContinue` (Fenster, kaputter Merker, gesperrter Storage). AK 4 decken die bestehenden Tests „sign-in for a module“ ab (unverändert grün).
- `web/app/src/test/setup.ts` – `sessionStorage` nach jedem Test leeren (nach `restoreAllMocks`, weil ein Test den Getter ersetzt).
- `web/e2e/flows/core/modul-weiter.spec.ts` (neu) – Browserprüfung der Hinweisseite (Merker per `addInitScript`), dazu Zeile in `docs/browserpruefung.md`.
- `docs/module-anmeldung.md`, `docs/ingress.md` – Satz, dass die Modul-Anmeldung auch lokal über `*.localhost` klappt, und wie die Schleifensperre wirkt.
Prüfungen: ./scripts/check – grün (`# skipped 0`, app 1693+ Tests); ./scripts/browsercheck --core – grün, 80/80 (20 Abläufe × 4 Projekte, 112 Tests).
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- Kein offener Redirect: Ziel ausschließlich aus `continuePath` (Positivliste `/oidc/authorize?`, `/mcp/oauth/authorize?`), auch für den Knopf.
- Der Merker enthält nur den Authorize-Pfad (Client-ID, state, PKCE-Challenge – keine personenbezogenen Daten), nur im Tab (`sessionStorage`).
- Der Weg „nach Passkey `goTo(next)`“ ist unverändert; der neue Zweig greift nur, wenn `/api/v1/auth/status` schon eine Sitzung meldet.
- Der eigentliche Sprung zu `/oidc/authorize` ist in der Browserprüfung nicht geklickt (kein OIDC-Client im Testkern); das deckt AK 6 (Handprüfung in der VM) ab.

## Runde 2
Status: FERTIG
Commits: 7322e83 docs: describe Lax-like session at authorize endpoints
Geändert: docs/module-anmeldung.md – Absatz zu Modulen auf fremden Domains neu: Umweg über die Anmeldeseite statt „jedes Mal von vorn“; für `/oidc/authorize` und `/mcp/oauth/authorize` wirkt die Sitzung praktisch wie `SameSite=Lax`; Schutz durch feste Client-Liste mit exakter `redirect_uri`, PKCE S256, an den Browser gebundenen `state` im Modul und bei MCP die Einwilligungsseite; `prompt=none` bleibt `login_required`.
Prüfungen: ./scripts/check – grün
Review-Punkte: review-security-1 Befund 1 [niedrig] (Doku zu Strict veraltet) – behoben.
Hinweise für Reviewer: Nur Doku, kein Code geändert.
