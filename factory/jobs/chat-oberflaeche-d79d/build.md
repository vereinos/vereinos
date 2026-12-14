# Build: Chat Teil 2a – Oberfläche

## Runde 1
Status: FERTIG
Commits: 0b0c75a chat: web UI, member directory, sign-out and part-1 fixes
(vorher `git merge main --no-edit`: bereits aktuell)

Geändert:
- `web/chat/**` (neu, `@vereinos/chat`): PWA mit React 19, react-router, i18next, lucide in den Versionen von `web/app`; `vite.config.ts` mit `cleanOutDir`, `assetsInlineLimit: 0`, Ausgabe nach `modules/chat/internal/webui/static/`.
  - `src/lib/chat.ts`: Zustand nur im Speicher (Gespräche, Verläufe, Namen), SSE mit Backoff 2 s → 60 s, Lesezeiger höchstens 1×/s und Gespräch, `reset` lädt neu, stille Erneuerung mit Schleifenschutz, Abmelden.
  - `src/lib/renew.ts`: einzige Web-Storage-Nutzung (Route/Entwurf nur während der Erneuerung, Zeit des Versuchs, `chat.signedOut`), nur App-Routen werden zurückgenommen.
  - `src/lib/linkify.ts`, `src/lib/topbar.ts`: Links nur `http(s)`, Leisten-Skript nur von absoluter `http(s)`-Kern-Adresse.
  - `src/components/*`, `src/app.tsx`: Liste, Verlauf (`role="log"`), Composer (Enter/Umschalt+Enter, Touch nur Knopf, Zähler ab 3800, Sperre über 4000, Text bleibt bei Fehler), `/neu` (Intl.Collator, ohne sich selbst), Menü ⋮ mit Abmelden, Seiten „Sitzung abgelaufen“/„Abgemeldet“; List-Detail ab 840 px.
  - Tests (101): Locales gleich, keine festen Farben/kein innerHTML, Layout 375/1024, Leiste und `javascript:`-core_url, Namen inkl. 503, Verlauf/XSS/Links/Zähler/Fehler, SSE (Fake-EventSource), Backoff (Fake-Timer), Erneuerung, Web Storage ohne Text/Namen.
- `web/pnpm-workspace.yaml`, `web/pnpm-lock.yaml`: nur der Importer `chat` (52 Zeilen, kein neues Paket, `pnpm install --offline`); `web/package.json` `build` baut zusätzlich `@vereinos/chat`.
- `.gitignore`: Build-Ausgabe des Chats wie beim Kern (nur `.gitkeep` in Git).
- `modules/chat/internal/webui` (neu): Hülle `no-store` auch ohne Sitzung, `assets/*` immutable, `.webmanifest` als `application/manifest+json`, nie für `/api`, `/vos`, `/login`, `/callback`, `/logout`, Punkt-Dateien; ohne Build `404 ui_not_built`; nur GET/HEAD.
- `modules/chat/internal/directory` (neu): Verzeichnis-Client (Basic Auth, ETag/304, höchstens alle 5 min, erzwungen höchstens alle 30 s, zusammengefasste Abrufe, 5 s, 4 MiB, nur Speicher, nach 15 min ohne Erfolg nicht verfügbar und verworfen); Logs nur Status/Fehlertyp.
- `modules/chat/internal/api`: `GET /people`, `/me` mit `name`/`core_url`, `admit()` für direct/groups/members (Verzeichnis-Prüfung außerhalb von `InOrder`), `self` vor der Prüfung.
- `modules/chat/internal/store`: `Accounts`-Modus (`KnownOnly`/`CreateMissing`) für CreateDirect/CreateGroup/AddMember; `DeleteSession`; `Erase` gibt die Erasure auch bei Checkpoint-Fehler zurück (Test-Haken `checkpointErr`).
- `modules/chat/internal/login`: `GET /{$}` entfernt, `POST /logout` mit Origin-Prüfung, Cookie `Max-Age=0`, immer `204`.
- `modules/chat/internal/vos`: `Store`-Interface (für den Fehlertest); `erase` ruft Disconnect/Forget/Publish immer, dann `500`; `/vos/records` mit der Datenart „Anzeigenamen“.
- `modules/chat/internal/events`: `drop` leert `st.ch` nicht blockierend.
- `modules/chat/internal/fakecore`: `members` mit ETag, Basic Auth, Status/Verzögerung einspeisbar, Zähler, `If-None-Match`-Protokoll.
- `modules/chat/cmd/vos-chat`: Verdrahtung Verzeichnis + Oberfläche (`options.ui` als Test-Naht); neuer Ende-zu-Ende-Test (Hülle ohne Sitzung, Namen, Direktgespräch mit nie angemeldetem Konto, Logout, keine Namen/Secret in Logs); Image-Test startet mit Anmelde-Konfiguration und prüft `/`, Asset, `/api`.
- `modules/chat/Dockerfile` (+ `Dockerfile.dockerignore` neu): Stage `node:22-alpine@sha256:0a7108bf…` (Digest aus dem lokal vorhandenen Image), Corepack, `pnpm install --frozen-lockfile --filter "@vereinos/chat..."`, Build; Go-Stage verwirft lokale `static/` und kopiert den frischen Build.
- `modules/chat/module.json`: `version` 2026.10.1, `permissions: ["core.members.read"]`.
- Doku: `modules/chat/README.md` (Oberfläche, `/people`, `/logout`, Verzeichnis, Bauen, Entwicklung, Hinweis Neuinstallation für `core.members.read`), `docs/datenschutz/chat.md` (neue Datenart, Sichtbarkeit der Namen, Browser-Speicher), `docs/konzept-chat.md` (Stand).

Prüfungen:
- `./scripts/check` – grün (gofmt, vet, Go-Tests, Manifeste, shellcheck, web typecheck + test: chat 101, app 857, topbar 69, ui 33).
- `go test -race -count=1 ./modules/chat/...` im Image `golang:1` (CGO_ENABLED=1, --rm) – grün.
- `cd web && pnpm build` – baut; `git status` danach sauber (Ausgabe ignoriert).
- Image manuell (kein lokales Go für `VOS_CHAT_IMAGE_TEST=1`; dieselben Schritte wie der Test): Bau grün, 5,46 MB, User 65532:65532, `/` → 200 `no-store` mit `<div id="root">`, `/assets/*.js` immutable, `/c/5` → 200, `/api/v1/me` → 401, `/.gitkeep` → 404, Manifest-Typ korrekt, ~6 MiB RAM im Leerlauf. Container, Image und meine Zwischen-Images danach entfernt.
- Sichtprüfung im Browser mit Mock-API (Vite-Dev, Desktop und 375 px): List-Detail, Zurück-Knopf, `/neu`, Autor „Ehemaliges Mitglied“, `<b>` als Text.

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- **Nicht ausgeführt:** Akzeptanz 13, zweiter Teil (über echten Kern + Ingress, zwei Browser, Sitzungszeile löschen). Braucht Kern/Supervisor auf Port 8300 und Daten in `~/vereinos-daten`, beides für diesen Job gesperrt. Abgedeckt nur durch Go-Ende-zu-Ende-Test (fakecore) und vitest; bitte manuell nachholen.
- **Image-Test (`TestImage`)** ist angepasst und kompiliert (vet), lief aber mangels lokalem Go nicht als Go-Test, sondern als gleichwertige Docker-Befehle. Der Docker-Daemon hier nutzt den Legacy-Builder, der `Dockerfile.dockerignore` ignoriert; deshalb kopiert das Dockerfile `web/chat` Datei für Datei und verwirft eine lokale `static/` (gleiches Ergebnis mit BuildKit).
- **`sessionStorage` nach der Rückkehr:** Route und Entwurf werden sofort gelöscht; die Zeit des letzten Versuchs (`chat.renew.at`, nur eine Zahl) bleibt bis 2 min danach stehen, sonst wäre der Schleifenschutz „höchstens 1 Versuch je 2 min und Tab“ über die Seitennavigation hinweg nicht möglich. Der Test prüft, dass außer dieser Zahl nichts übrig ist, und dass ein älterer Eintrag beim Start entfernt wird.
- **Abmelden:** `chat.signedOut` wird **vor** `POST /logout` gesetzt (Spec nennt die umgekehrte Reihenfolge), damit kein anderer Tab zwischen Logout und Markierung eine 401 still erneuert. Andere Tabs wechseln über das `storage`-Ereignis sofort auf „Abgemeldet“.
- **Ohne Anmelde-Konfiguration** bleibt `/` bei `503 sign_in_not_configured` (Teil-1-Verhalten, Test unverändert); die Oberfläche wird nur mit Anmeldung ausgeliefert.
- **Neue Gespräche aus Ereignissen** (`conversation.updated` für ein unbekanntes Gespräch, auch nach `POST …/direct`) laden die Liste neu, damit `unread`/`last_message` stimmen (man kann einer Gruppe mit Verlauf beitreten).
- `/neu` lädt `/people` beim Öffnen; läuft der Start-Abruf noch, wird er mitbenutzt (kein Doppelabruf).
- `admit()` fragt das Verzeichnis vor der Leitungsprüfung von `…/members`; dadurch kann ein Nicht-Leiter höchstens einen (auf 30 s gedrosselten) Abruf auslösen. Da `/people` allen offen ist, verrät die `400` nichts Neues.
- Bundle: 463 kB JS (140 kB gzip), CSS 20 kB.

Status: OK
