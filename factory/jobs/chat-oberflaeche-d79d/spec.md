# Chat Teil 2a: Oberfläche (Liste, Verlauf, Senden, Namen) und Folgen aus Teil 1

## Ziel
Der Chat aus Teil 1 ist ein Server ohne Oberfläche, der nur Kennungen kennt; Gespräche zu zweit gehen nur mit Konten, die sich schon angemeldet haben. Danach öffnen Mitglieder den Chat als PWA über das Modul-Raster: auf dem Handy Gesprächsliste, dann Verlauf, auf dem Desktop beides nebeneinander. Sie schreiben und empfangen live, sehen Anzeigenamen, beginnen Gespräche mit jedem aktiven Konto, und die Sitzung erneuert sich still. Dazu werden die zwei niedrigen Befunde aus Runde 2 behoben.

## Umfang
**Entscheidung:** Das Frontend wird das Paket `web/chat` (`@vereinos/chat`) im pnpm-Workspace. Es baut nach `modules/chat/internal/webui/static/` und wird per `//go:embed all:static` eingebettet, wie `web/app` → `core/internal/webui`. Gründe: `@vereinos/ui` wird als TS-Quelle über `workspace:*` eingebunden, außerhalb von `web/` bräuchte es ein eigenes Lockfile. `./scripts/check` prüft es über `pnpm -r` ohne Änderung mit. Das Image bleibt ein statisches Go-Programm, und Imkerei Etappe 2 kann dasselbe Muster nutzen. In Git liegt nur `.gitkeep` (`.gitignore` wie beim Kern); ohne Build kompiliert Go, und `GET /` antwortet `404 {"error":"ui_not_built"}`.

**Frontend `web/chat`:**
- **Technik:** React 19, react-router, i18next und lucide in **denselben gepinnten Versionen wie `web/app`**, also keine neue Bibliothek. `vite.config.ts` mit `cleanOutDir` und `assetsInlineLimit: 0` wie `web/app`. `web/package.json` → `build` baut zusätzlich `@vereinos/chat`.
- **Routen:** `/` Liste, `/c/:id` Verlauf, `/neu` Person wählen. Ab 840 px (M3 „expanded“) List-Detail nebeneinander, Liste 360 px; darunter nur eines von beiden, im Verlauf mit Zurück-Knopf.
- **Leiste:** `<vos-topbar core=… current="chat" app-name=…>`. Das Skript `<core_url>/sdk/topbar.v1.js` wird dynamisch eingefügt, nur bei absoluter `http(s)`-URL. Keine eigene CSP, die Standard-CSP des Ingress erlaubt den Kern.
- **Theme und Sprache:** `applyTheme(DEFAULT_SEED, prefers-color-scheme)`. Sprache per `detectLanguage(navigator.languages)`, gesetzt in `<html lang>`.
- **PWA:** `public/manifest.webmanifest` und `icon.svg`. **Kein Service Worker:** kein Cache von Nachrichten, Push kommt mit 3b über den Kern.
- **Liste:** Gruppenname bzw. Name der anderen Person, Zeit der letzten Nachricht (`Intl`), `unread`-Abzeichen, sortiert nach letzter Nachricht. Leer: Knopf „Neues Gespräch“ und ein Satz zu „keine Ende-zu-Ende-Verschlüsselung, Löschfrist 12 Monate“.
- **Verlauf:** die neuesten 50 Nachrichten, ältere beim Hochscrollen (`before=`). Eigene rechts, Autor in Gruppen, Tagestrenner, „(bearbeitet)“, Platzhalter „Nachricht gelöscht“. Text nur als Textknoten; nur `http(s)`-URLs werden zu `<a target="_blank" rel="noopener noreferrer">`. Die Liste hat `role="log"`.
- **Senden:** Textfeld mit Label. Desktop: Enter sendet, Umschalt+Enter bricht um; auf Touch-Geräten sendet nur der Knopf. Zähler ab 3800 Zeichen, gesperrt über 4000. Bei einem Fehler bleibt der Text, dazu ein Hinweis (Code → i18n).
- **Gelesen:** `POST …/read`, wenn der Tab sichtbar ist und die neueste Nachricht im Blick, höchstens 1× je Sekunde und Gespräch.
- **Empfang:** `EventSource('/api/v1/events')` pflegt `message.*`, `conversation.updated|removed` und `read` ein; `reset` lädt Liste und offenen Verlauf neu. Ist der Stream CLOSED, folgt `GET /api/v1/me`: bei `401` die Erneuerung, sonst neuer Stream mit Backoff (2 s, verdoppelt bis 60 s).
- **Stille Erneuerung:** Die Sitzung gilt absolut 1 h; ein iframe scheidet aus wegen `frame-ancestors 'none'`. Bei `401` speichert der Client Route und Entwurf des offenen Gesprächs in `sessionStorage` und ruft `location.assign('/login?silent=1')` auf, nur bei sichtbarem Tab, sonst erst bei `visibilitychange`. Nach der Rückkehr stellt er beides wieder her und löscht die Einträge sofort. Schleifenschutz: höchstens 1 Versuch je 2 min und Tab, danach die Seite „Sitzung abgelaufen“ mit „Anmelden“ (`/login`). `login_required` fängt der Server schon ab.
- **Abmelden** im Menü (⋮) über der Liste: Stream schließen, `POST /logout`, `localStorage` `chat.signedOut` setzen. Damit gibt es in keinem Tab eine stille Erneuerung, bis `/me` wieder erfolgreich ist. Die Seite sagt „Abgemeldet aus dem Chat. Im Verein bist du weiter angemeldet.“ mit „Wieder anmelden“.
- **Namen:** `GET /api/v1/people` lädt beim Start, beim Öffnen von `/neu` und bei einem unbekannten Subject in `conversation.updated` (höchstens 1× je 60 s), nur in den Speicher. Ein unbekanntes Subject und `author: null` zeigen „Ehemaliges Mitglied“. Bei `503` erscheint stattdessen „Name nicht verfügbar“ mit einem Hinweis-Banner. `/neu` filtert lokal (`Intl.Collator`) ohne die eigene Person. Ein Klick löst `POST …/direct` aus und öffnet das Gespräch.

**Server `modules/chat`:**
- **`internal/webui`** (nach `core/internal/webui`) ersetzt `GET /{$}` aus `login`: Dateien aus `static/`, `assets/*` `immutable`, `.webmanifest` als `application/manifest+json`. `index.html` mit `no-store` für `/` und SPA-Pfade, **auch ohne Sitzung** (die Hülle enthält keine Daten). Nie für `/api`, `/vos`, `/login`, `/callback`, `/logout` und Punkt-Dateien.
- **`POST /logout`** (`login`): nur mit `Origin` = `VOS_MODULE_URL`, sonst `403`. Löscht die Sitzung zum Cookie, setzt das Cookie mit `Max-Age=0` und antwortet immer `204`, auch ohne oder mit ungültigem Cookie.
- **`GET /api/v1/me`** liefert `{subject, name, core_url}`. `name` ist `null` ohne Verzeichnis-Treffer, `core_url` ist `VOS_OIDC_ISSUER`.
- **`internal/directory`** (Regeln aus `sdk/kern-erreichen.md`, nachgebaut wie in Imkerei 1b, kein Import): Abruf von `<VOS_CORE_URL>/api/v1/module/members` mit Basic Auth und `If-None-Match`/`ETag`. Nur bei Bedarf und höchstens alle 5 min; ein unbekanntes Subject beim Hinzufügen erzwingt höchstens 1× je 30 s einen Abruf. Parallele Abrufe werden zusammengefasst, 5 s Zeitlimit, Body höchstens 4 MiB. Die Daten (`sub` → `name`) liegen **nur im Speicher**. Ist der letzte Erfolg älter als 15 min, gilt das Verzeichnis als nicht verfügbar.
- **`GET /api/v1/people`** liefert `{"people":[{"subject","name"}]}`, sonst `503 {"error":"directory_unavailable"}`.
- **Hinzufügen** (`POST …/direct`, `…/groups` `members[]`, `…/{id}/members`): Mit verfügbarem Verzeichnis muss das Subject dort stehen. Fehlt die Zeile in `accounts`, wird sie angelegt (`first_seen` = `last_seen` = jetzt; nötig für den Fremdschlüssel). Ohne Verzeichnis gilt die Regel aus Teil 1 (nur `accounts`), sonst `400 unknown_subject`.
- **Manifest:** `permissions: ["core.members.read"]`, `version` `2026.10.1`.
- **Folge 1:** `Store.Erase` gibt die `Erasure` nach dem Commit auch zurück, wenn der Checkpoint scheitert, zusammen mit dem Fehler. `vos.erase` ruft `Disconnect`, `Forget` und `Publish` danach immer auf und meldet erst dann `500`.
- **Folge 2:** `Hub.drop` leert `st.ch` nicht blockierend.
- **Dockerfile:** Neue Stage `node:22-alpine@sha256:…` (Digest gepinnt): `corepack`, `pnpm install --frozen-lockfile --filter @vereinos/chat...`, Build. Die Go-Stage kopiert danach `static/`. Neu `modules/chat/Dockerfile.dockerignore` als Allowlist wie bei der Imkerei: `go.mod`, `go.sum`, `modules/chat`, Workspace-Dateien, `web/*/package.json`, `web/ui/src`, `web/chat`, ohne `node_modules` und Tests.
- **Doku:** `modules/chat/README.md`: Oberfläche, `/people`, `/logout`, Bauen, Entwicklung. Hinweis, dass `core.members.read` erst nach erneuter Installation gilt. `docs/datenschutz/chat.md`, `/vos/records` und der Satz zum Stand in `docs/konzept-chat.md`.

## Nicht im Umfang
- **Oberfläche:** Gruppen anlegen und verwalten (die API kann es), Bearbeiten und Löschen, Antworten mit Zitat, „neu ab hier“, Hervorhebung, Vorschau der letzten Nachricht.
- **Funktionen:** Dateien, Suche, Zähler in der Leiste, Push, Vereinsfarbe, offline, Assistenten.
- **Nicht angefasst:** `core/`, `modules/imkerei`, `core/internal/supervisor`, `docs/architektur.md`.

## Akzeptanzkriterien
1. `./scripts/check` ist grün und prüft `web/chat`. `pnpm-lock.yaml` enthält kein Paket, das vorher fehlte, `go.mod` bleibt unverändert, `git status` ist nach `pnpm build` sauber.
2. **vitest:** `de.json` und `en.json` haben dieselben Schlüssel. Ein Test wie `web/app/src/no-fixed-colors.test.ts` findet in `web/chat/src` keine festen Farben.
3. **vitest Layout:** Bei 375 px zeigt `/` nur die Liste und `/c/1` nur den Verlauf mit Zurück-Knopf; bei 1024 px stehen beide nebeneinander. `<vos-topbar current="chat">` ist da. Ein `core_url` wie `javascript:…` fügt kein Skript ein.
4. **vitest Namen:** Der Partner heißt wie in `/people`. Ein unbekanntes Subject und `author: null` ergeben „Ehemaliges Mitglied“/„Former member“. Bei `/people` → `503` erscheint „Name nicht verfügbar“, nie „Ehemaliges Mitglied“. In `/neu` fehlt die eigene Person.
5. **vitest Verlauf:** `<b>x</b>` erscheint als Text. `https://a.example` wird zum Link mit `rel="noopener noreferrer"`, `javascript:alert(1)` nicht. 4001 Zeichen sperren Senden; ein gescheitertes Senden lässt den Text im Feld.
6. **vitest SSE** (Fake-`EventSource`): `message.created` erscheint im offenen Verlauf bzw. erhöht `unread` eines anderen Gesprächs. `conversation.removed` entfernt das Gespräch, `reset` lädt neu. CLOSED mit `/me` → `401` startet die Erneuerung, mit `200` den Backoff.
7. **vitest Erneuerung:** `401` führt bei sichtbarem Tab zu `/login?silent=1`, sonst erst nach `visibilitychange`. Route und Entwurf kommen zurück, `sessionStorage` ist danach leer. Eine zweite `401` innerhalb von 2 min zeigt „Sitzung abgelaufen“. Mit `chat.signedOut` gibt es keine Weiterleitung. Web Storage enthält sonst nie einen Nachrichtentext oder Namen.
8. **Go webui:** `/` und `/c/5` liefern ohne Sitzung `index.html` mit `no-store`, `/assets/x.js` ist `immutable`. `/api/unknown`, `/vos/x` und `/.gitkeep` liefern nie `index.html`. Ohne Build gibt `/` die Antwort `404 ui_not_built`.
9. **Go logout:** Danach ergibt `/api/v1/me` mit dem alten Cookie `401`, und die Sitzungszeile ist weg. Mit falschem `Origin` gibt es `403`, und die Sitzung bleibt. Ohne Cookie gibt es `204`.
10. **Go Verzeichnis** gegen `fakecore` (erweitert um `members` mit ETag und Basic Auth, eingespeiste Uhr): Ein zweiter Abruf innerhalb von 5 min geht nicht zum Kern; danach mit `If-None-Match`, und `304` behält die Daten. 10 parallele `/people` ergeben 1 Abruf; 15 min ohne Erfolg ergeben `503`. Secret und Namen stehen nicht in den Logs.
11. **Go Hinzufügen:** Ein Subject nur im Verzeichnis ergibt beim Direktgespräch `201` und eine Zeile in `accounts`. Ein Subject nur in `accounts` bei verfügbarem Verzeichnis ergibt `400 unknown_subject`; ohne Verzeichnis gilt die Regel aus Teil 1. Für `groups` und `members` gilt dasselbe.
12. **Go Folgen:** Ein eingespeister Checkpoint-Fehler ergibt `500`. Trotzdem sind die Streams der Person beendet, `Last-Event-ID` ergibt `reset`, und die anderen haben `message.deleted` bekommen. Nach dem Überlauf eines nicht lesenden Streams ist dessen Warteschlange sofort leer. Beides läuft mit `-race`.
13. **Image** (`VOS_CHAT_IMAGE_TEST=1`, sonst manuell): Der Build gelingt, das Image ist unter 25 MB, und `/` liefert die Oberfläche. Über Kern und Ingress (Handy- und Desktop-Ansicht): ein Gespräch mit einem Konto beginnen, das nie im Chat war; eine Nachricht im zweiten Browser live sehen. Nach Löschen der Sitzungszeile erneuert sich die Sitzung ohne Eingabe.

## Sicherheit & Datenschutz
- **Neue Datenart „Anzeigenamen aktiver Konten“:** Zweck: Namen zeigen und Partner auswählen. Nur im Arbeitsspeicher von Server (höchstens 15 min ohne Abgleich) und Browser, nie in DB, Logs oder Web Storage. Neu angelegte `accounts`-Zeilen fallen unter die bestehende Frist (12 Monate ohne Gespräch). Eintrag in `docs/datenschutz/chat.md` und `/vos/records`.
- **Bewusst in Kauf genommen:** Jedes angemeldete Konto sieht die Namen aller aktiven Konten. Das folgt aus „Direktgespräche mit allen Konten“ (Entscheidung 2026-10-26) und wird dokumentiert.
- **Rechte:** Neu ist nur `core.members.read`, erteilt bei der Installation. Ohne sie (`403` vom Kern) läuft der Chat wie in Teil 1.
- **Browser:** Kein `dangerouslySetInnerHTML`, Links nur `http(s)`. Skript nur von der Kern-Origin, die Standard-CSP des Ingress bleibt. `/logout` mit Origin-Prüfung. Die Hülle ohne Sitzung gibt nichts preis.
- **Modulgrenzen:** weiter kein Import aus `core/` (Test aus Teil 1), das Verzeichnis nur über `VOS_CORE_URL`.

## Bedienung
- Alle Texte über i18n (de, en), nur Tokens aus `web/ui`.
- Zielgrößen mindestens 48 px, alles per Tastatur; nach Liste → Verlauf liegt der Fokus im Textfeld. WCAG 2.2 AA.
- Kein Assistent in 2a: Der Chat braucht keine Einrichtung, der leere Zustand erklärt den ersten Schritt. Ein späterer Assistent bekommt „Später“ und „Jetzt nicht“.

## Vorbild
- `web/app` und `core/internal/webui`: Einbettung, Cache-Regeln, i18n, Test auf feste Farben.
- Material 3 „List-detail“.
- Zulip: bei `reset` neu laden.
- Imkerei 1b: Verzeichnis-Client.

## Später
- [ ] Chat Teil 2b: Gruppen anlegen und verwalten, eigene Nachrichten bearbeiten und löschen, Antworten mit Zitat, „neu ab hier“, Hervorhebung (fett, kursiv, Code), Vorschau der letzten Nachricht (Server-Feld)
- [ ] Chat: Vereinsfarbe als Theme-Quelle (braucht die Farbe in `topbar.v1` oder einen Modul-Endpunkt des Kerns)
- [ ] SDK: Verzeichnis-Client und OIDC für Go-Module gemeinsam nach `sdk/` (heute doppelt in Chat und Imkerei)
