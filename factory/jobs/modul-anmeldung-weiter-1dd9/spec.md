# Modul-Anmeldung folgt `weiter` auch mit bestehender Sitzung (#53)

## Problem
Modul `chat-<id>.localhost:8300` → `/login` → Kern `/oidc/authorize`. Das Sitzungs-Cookie des Kerns ist `SameSite=Strict`; bei einer Navigation, die von einer anderen Site ausgeht (`*.localhost` ≠ `localhost`), fehlt es. Der Kern leitet nach `/anmelden?weiter=/oidc/authorize?...`. `web/app/src/components/auth-gate.tsx` sieht über `/api/v1/auth/status` (same-origin fetch, Cookie dabei) eine gültige Sitzung und navigiert für `SIGN_IN_PATH` nach `/` – `weiter` geht verloren, man landet auf der Startseite.

## Lösung
- In `auth-gate.tsx`: Ist die Person angemeldet, steht sie auf `SIGN_IN_PATH`, und liefert `continuePath(params.get('weiter'))` (aus `pages/sign-in.tsx`) ein Ziel, dann **volle Navigation** dorthin (dieselbe Hilfsfunktion wie nach dem Anmelden, `goTo`), nicht `Navigate to="/"`. Die Navigation geht von der Seite des Kerns aus (gleiche Site), das Strict-Cookie wird mitgeschickt, `/oidc/authorize` sieht die Sitzung.
- Nur die bestehende Positivliste `continuePath` (`/oidc/authorize?`, `/mcp/oauth/authorize?`) – kein offener Redirect. Ungültiges oder fehlendes `weiter` → wie bisher `/`.
- Schleifenschutz: Kommt dieselbe Seite innerhalb kurzer Zeit erneut mit demselben `weiter` (z. B. weil der Browser das Cookie gar nicht sendet), nicht endlos springen: höchstens einmal je Seitenaufruf (z. B. Merker in `sessionStorage` mit Zeitstempel, try/catch), sonst Hinweis mit Knopf „Weiter zum Modul“ (i18n de/en).
- `status.account.secondFactor.enforced` bleibt vorrangig: Wer den zweiten Faktor noch einrichten muss, wird nicht weitergeleitet.
- Hilfe/Doku: `docs/hilfe/*` bzw. `docs/ingress.md` oder `docs/installation.md` (Lokale VM über Tunnel): ein Satz, dass die Modul-Anmeldung über `*.localhost` funktioniert.

## Akzeptanzkriterien
1. vitest: angemeldet + `/anmelden?weiter=/oidc/authorize?client_id=x…` → `goTo` mit genau diesem Ziel; `weiter=https://evil.example` oder `/verwaltung` → `/`.
2. vitest: zweiter Aufruf mit demselben `weiter` kurz danach → kein zweites `goTo`, Hinweis mit Knopf sichtbar; Knopf ruft `goTo`.
3. vitest: `secondFactor.enforced` → keine Weiterleitung.
4. Nicht angemeldet: Verhalten unverändert (Anmeldeseite, nach Passkey `goTo(next)`).
5. `./scripts/check` grün (# skipped 0); `./scripts/browsercheck --core` grün.
6. Handprüfung in der VM (Maintainer): Chat über `chat-<id>.localhost:8300` → Anmelden → im Chat angemeldet.

## Nicht im Umfang
SameSite des Sitzungs-Cookies ändern (bleibt Strict).
