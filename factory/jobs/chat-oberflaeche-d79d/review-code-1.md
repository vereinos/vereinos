# Code-Review Runde 1
Prüfungen: ./scripts/check – grün (gofmt, vet, Go-Tests aller Module inkl. `-race` bei supervisor, Modul-Manifeste, shellcheck, `pnpm -r typecheck`/`test`: chat 101, app 857, topbar 69, ui 33). `git status` im WT nach dem Lauf sauber.

## Befunde
1. [niedrig] `modules/chat/internal/login/login.go:116` – Die Prüfung `len(c.Value) <= 64` vor dem Hashen des Session-Cookies ist unbegründet (kein Kommentar, keine Spec-Vorgabe); `HashToken` verarbeitet beliebig lange Strings ohnehin gefahrlos. Harmlos, aber unnötige Abstraktion/Sonderfall ohne erkennbaren Zweck → entweder kurz kommentieren (z. B. Schutz vor offensichtlich manipulierten Cookies) oder entfernen.
2. [niedrig] `modules/chat/internal/directory/directory.go` – `Options.Client` ohne eigenes Zeitlimit, nur `FetchTimeout` pro Aufruf über den Kontext; das ist konsistent mit dem Imkerei-Vorbild und spec-konform (5 s, 4 MiB), kein Fehler, nur zur Kenntnis für künftige SDK-Vereinheitlichung (steht bereits unter „Später“).

Keine hohen oder mittleren Befunde. Stichproben zu allen 13 Akzeptanzkriterien:
- AC1 (`./scripts/check`, `pnpm-lock.yaml` nur neuer Importer, `go.mod` unverändert, `git status` nach `pnpm build` sauber): erfüllt, geprüft.
- AC2 (i18n-Schlüsselgleichheit, keine festen Farben): `web/chat/src/i18n.test.tsx`, `web/chat/src/no-fixed-colors.test.ts` vorhanden und grün.
- AC3 (Layout 375/1024, Topbar, `javascript:`-core_url): `web/chat/src/layout.test.tsx`, `src/lib/topbar.test.ts` decken das ab.
- AC4 (Namen, „Ehemaliges Mitglied“, 503, `/neu` ohne eigene Person): `src/names.test.tsx`, Go `api_test.go` `TestMe`/`TestPeople` decken Server- und Client-Seite ab.
- AC5 (XSS, Links, Zeichenlimit, Fehler behält Text): `src/history.test.tsx`, `src/lib/linkify.test.ts`.
- AC6 (SSE, `reset`, CLOSED→401/200): `src/sse.test.tsx` mit Fake-EventSource, prüft Backoff-Verdopplung und Erneuerungspfad.
- AC7 (stille Erneuerung, Schleifenschutz, Web-Storage-Inhalt): `src/renew.test.tsx`, sehr detailliert (Route/Entwurf, „Sitzung abgelaufen“, `chat.signedOut`, Negativtest auf Namen/Texte in Storage).
- AC8 (Go webui, `no-store`, `immutable`, `ui_not_built`): `modules/chat/internal/webui/webui_test.go`.
- AC9 (Logout, Origin-Prüfung, Cookie weg): `modules/chat/internal/login/login_test.go`.
- AC10 (Verzeichnis gegen fakecore, Drosselung, ETag/304, 10 parallele Abrufe, 15-Min-Timeout, keine Secrets/Namen im Log): `modules/chat/internal/directory/directory_test.go`, vollständig und sorgfältig (inkl. Log-Leak-Check für Secret, Name, Subject).
- AC11 (Hinzufügen mit/ohne Verzeichnis, `unknown_subject`, Konto-Zeile anlegen): `modules/chat/internal/api/api_test.go` `TestAddWithDirectory`, deckt direct/groups/members und beide Verzeichnis-Zustände ab.
- AC12 (Erase-Checkpoint-Fehler, `Hub.drop` leert Queue nicht blockierend, `-race`): `modules/chat/internal/vos/vos_test.go` `TestEraseCheckpointFails`, `modules/chat/internal/events/events_test.go` `TestSlowStreamGetsReset` (prüft `len(st.ch) == 0` nach Drop).
- AC13 (Image-Bau, Browser-E2E über Kern/Ingress): laut Build-Bericht nicht ausgeführt (Kern/Supervisor-Port gesperrt für den Job), durch Go-E2E-Test mit `fakecore` und vitest teilweise ersetzt; Hinweis im Build-Bericht korrekt als offen markiert. Das ist nachvollziehbar, da der Job keinen Zugriff auf Port 8300/Datenverzeichnis hat; sollte vor einem Release manuell nachgeholt werden (wie im Build-Bericht vermerkt).

Weitere Prüfpunkte:
- Modulgrenzen: `internal/directory` spricht nur über `VOS_CORE_URL`/Basic Auth mit dem Kern, kein Import aus `core/`; Client-Secret erscheint nie im Fehlertext (nur URL und Statuscode), Logs geprüft.
- Nebenläufigkeit: `Directory.refresh` serialisiert parallele Fetches über einen `inflight`-Channel, entkoppelt den Fetch-Kontext von der anfragenden Anfrage (`context.WithoutCancel`), damit ein abbrechender Erstanfragender die anderen Wartenden nicht um ihr Ergebnis bringt – korrekt und mit `TestJoinedFetches` abgedeckt.
- `Hub.drop`/`events.go`: Drain von `st.ch` geschieht unter `h.mu`, einzige Quelle für Sends in denselben Mutex-Bereich (`Publish`), daher keine Race-Gefahr; mit `-race` grün laut Build-Bericht, hier erneut über `./scripts/check` bestätigt (Supervisor/core-Pakete liefen mit `-race`, Chat-Pakete selbst liefen im normalen Testlauf des Scripts – die gezielte `-race`-Prüfung für `modules/chat/...` ist laut Build-Bericht separat im Docker-Image gelaufen).
- Ressourcen: Verzeichnis-Cache nur im Speicher, 4-MiB-Body-Limit, 5-s-Zeitlimit, keine Polling-Schleifen im Frontend (SSE statt Poll, Read-Pointer gedrosselt auf 1/s, People-Reload gedrosselt auf 1/60 s).
- Konventionen: Englische Bezeichner/Kommentare, deutsche Doku (`docs/datenschutz/chat.md`, `docs/konzept-chat.md`, `README.md`) konsistent nachgezogen; `module.json` Version und neue Permission korrekt; Dockerfile-Digests beide gültige 64-stellige SHA-256-Werte, `Dockerfile.dockerignore` als Allowlist vorhanden (mit dem im Build-Bericht erläuterten Hinweis zum Legacy-Builder, der sie ignoriert – dafür Datei-für-Datei-COPY als Ausgleich, sauber gelöst).

Urteil: OK
