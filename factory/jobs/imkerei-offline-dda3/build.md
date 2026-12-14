## Runde 1
Status: FERTIG (ERFOLGREICH)
Commits: d97e816 imkerei: round and quick check without network (2g-i)

Geändert:
- `modules/imkerei/internal/api/apiaries.go`: `GET /api/me` liefert `account` = base64url (RawURL, 22 Zeichen) der ersten 16 Byte von SHA-256("imkerei-offline\x00"+sub); `signin_test.go` `TestMeAccount` (stabil je sub, Formel, unterscheidet zwei subs, enthält sub nicht).
- `modules/imkerei/internal/api/vos.go`: neuer Eintrag `offline-queue`, Storage `browser`, de+en.
- `web/imkerei/src/lib/queue.ts` (neu): kleiner IndexedDB-Wrapper ohne Bibliothek, DB `imkerei-offline` v1, Stores `meta`/`commands`/`snapshots`, max. 200 (QueueFullError), `prune` (14 d / 7 d), `initQueue`, UI-Zustand per `useSyncExternalStore` (`useQueue`).
- `web/imkerei/src/lib/sync.ts` (neu): Abgleich nach `createdAt`, Web Locks `imkerei-sync` (ifAvailable), Auslöser Start (nach Konto-Bindung), `online` (force), `visibilitychange`, 30-s-Intervall; 2xx löschen + `invalidateSaved`; 0/5xx/429 Backoff 30 s→10 min mit Abbruch des Laufs (Reihenfolge); 401 pausiert (ohne Umleitung, `submit(cmd,{signIn:false})`); sonst Konflikt, hält spätere Einträge desselben Volks zurück. `sendAgain`, `discard`.
- `web/imkerei/src/lib/offline.ts` (neu): `bindAccount` (anderes Konto → ganze DB leeren, vor Datenanzeige, da in `useMe` awaited), `offlineMe`, Schnappschüsse Stände `{id,name,role}` und Runde (Whitelist-Kopie), `refreshRounds` (≤20 Stände ab EDITOR mit Schreibrecht, ≤ alle 15 min), `offlineRound` (anderer Gerätetag → `doneInspectionId` null).
- `web/imkerei/src/api/hooks.ts`: `useMe`/`useApiaries`/`useApiary`/`useRound` mit Fallback bei Status 0 (erst Geladenes, dann Schnappschuss), staleTime 0 für Store-Daten; `useSubmit` mit optionalem Offline-Ziel → Warteschlange ohne Netz oder bei Status 0, Ergebnis `{id, queued:true}`; `refetchOnReconnect: true` und `onlineManager.setOnline(navigator.onLine)` (sonst lädt React Query bei `networkMode:'always'` nach „online“ nichts nach).
- `lib/api.ts`, `lib/save.ts`: Option `signIn:false`, `recordId()`; `save.ts` bleibt einzige Schreibstelle (`save-only.test.ts` unverändert grün).
- Oberfläche: `components/queue-status.tsx` (Chip, aria-live), `pages/queue.tsx` (Seite `/queue`, Verwerfen mit Bestätigung, Jetzt senden, Neu erfassen als Button ohne href → keine IDs im DOM), `components/offline-apiaries.tsx` (Stand-Liste/-Seite aus Schnappschuss mit „Ohne Netz – Stand vom …“), `offline-reason.tsx` (`{queue:true}`), Runde/Schnellkontrolle (Ansage „Ohne Netz gespeichert: …“), Schnellkontrollen-Liste „Ohne Netz nicht verfügbar“, `app-nav.tsx` ohne Menü bei Store-`me`, `states.tsx` „Warteschlange voll – bitte erst übertragen“, `app.tsx` (Route, initQueue, startSync), Locales de+en.
- `public/sw.js`: nur Kommentar; cacht weiter keine API (`sw.test.ts` unverändert grün).
- Tests: `src/offline.test.tsx` (33 Tests, AK 1–10), `round.test.tsx` (alte Fehlerpfade jetzt explizit „ohne IndexedDB“, Runde-starten offline), `no-fixed-colors.test.ts` (queue.ts als erlaubte Speicherstelle), `test/setup.ts` (fake-indexeddb, Reset), `test/helpers.tsx` (renderApp flusht 3×, weil `/api/me` jetzt IndexedDB bindet), `fake-server.ts` (`account` in ME).
- `web/imkerei/package.json`/`pnpm-lock.yaml`: devDependency `fake-indexeddb` 6.2.7 (keine eigenen Abhängigkeiten; jsdom hat kein IndexedDB; nur Tests). Begründung im Commit.
- `web/e2e/flows/imkerei/offline.spec.ts` (neu) und `web/e2e/src/check.ts`: `vos.offline(on)`; nach bewusstem Abschalten zählen `net::ERR_INTERNET_DISCONNECTED`-Anfragen/Konsolenzeilen nicht als Befund (nur in diesem Ablauf).
- Doku: `modules/imkerei/README.md` (Einleitung, `/api/me`, Route `/queue`, Speichern, neuer Abschnitt „Ohne Netz“ inkl. Verschlüsselungsentscheidung und Restrisiko, PWA, Datenarten-Zeile Browser, `/vos/records` storage), `docs/browserpruefung.md` (Ablauf `imkerei/offline`, http-Regel, Offline-Neuladen jetzt geprüft).

Prüfungen:
- `./scripts/check` – grün (imkerei 527 Tests, Go-Tests grün).
- `./scripts/browsercheck` komplett – grün (Exit 0, 21/21 inkl. `imkerei/offline` in allen 4 Projekten, `sdk/nav`, Selbsttest). Bericht: `[geschwärzt]` (Einzellauf offline: `…/dda3/bc-offline/report.md`). Hinweise (keine Befunde) wie vorher: axe-ungeprüft Kontrast im Schnellkontroll-Dialog, Ziele < 48 px „Zum Inhalt springen“/Brotkrume.
- Umgebung: docker buildx fehlt → Shim `docker` mit `DOCKER_BUILDKIT=0` nur im Scratchpad (`…/scratchpad/dda3/bin`) vorn im PATH, wie in sdk-modul-menue-65b6. Keine Änderung an System/Repo, Testcontainer nicht angefasst, kein Prune, kein Push.

Review-Punkte: – (Runde 1)

Abweichungen / Entscheidungen:
- `useMe` offline liefert keinen Namen: `meta` hält laut Spec nur `account`, Rechte, Zeitstempel; der Name wird in der Oberfläche nirgends gebraucht (Datensparsamkeit). Die Spec nennt in Klammern „Name, Rechte aus meta“ – bewusst nur Rechte.
- Einträge haben zusätzlich `hiveId` (für „spätere Einträge desselben Volks warten mit“ und „Neu erfassen“; `inspection.update` hat sonst keine Volk-Kennung). Wird nie angezeigt.
- Offline-Speichern ist nur in der Runde und ihrer Schnellkontrolle aktiv (Schnellkontrolle am Volk, Formular, Planen bleiben wie bisher).
- Transiente Fehler (0/5xx/429) beenden den ganzen Lauf, damit die Reihenfolge streng bleibt; Konflikte halten nur das eigene Volk an.
- „Runde starten“ in der Offline-Stand-Liste nur, wenn die Runde dieses Standes im Schnappschuss liegt; sonst Hinweis „… auf diesem Gerät nicht gespeichert“. Auf der Online-Standseite ist „Runde starten“ offline aktiv (mit IndexedDB), „Sammel-Durchsicht“ bleibt aus.
- Neuladen ohne Netz über den Service Worker ging im Runner verlässlich (alle 4 Projekte) und ist im Ablauf geprüft.

Hinweise für Reviewer:
- Konto-Bindung passiert in `useMe` vor dem ersten Rendern der Routen; der Abgleich startet erst nach `accountBound()` (Test „sends nothing until the account is bound“, „another account empties … before any page loads“).
- Ein Befehl mit gleichem `createdAt` wird nach `id` sortiert; in der Praxis liegen POST und PATCH desselben Volks nie in derselben Millisekunde.
- Schnappschuss-Schreiben in `useApiaries`/`useRound` läuft bewusst nebenher (nicht awaited), damit Seiten nicht auf IndexedDB warten.

## Runde 2
Status: FERTIG
Commits: 9070538 imkerei: keep offline entries to the account that made them

Geändert:
- `web/imkerei/src/api/hooks.ts`: `useMe` gibt den Abgleich nur frei, wenn `bindAccount` `true` liefert (`accountBound(me.account)`).
- `web/imkerei/src/lib/queue.ts`: `SYNC_LOCK`/`withSyncLock` (eine Sperre für Abgleich und Kontowechsel, wartend oder `ifAvailable`); `updateCommand` liest und schreibt in einer Transaktion und schreibt nur, wenn der Eintrag noch existiert; `initQueue` nutzt es.
- `web/imkerei/src/lib/offline.ts`: `bindAccount` liest Meta, leert und schreibt Meta unter `withSyncLock` (wartend); `offlineApiaries`/`offlineApiary`/`offlineRound` liefern keine Schnappschüsse über 7 Tage (auch die Markierung „Runde gespeichert“ prüft das Alter).
- `web/imkerei/src/lib/sync.ts`: merkt sich das Konto des Tabs (`accountBound(account)`, vorher `bound`); vor jedem Senden `getMeta().account` gegen dieses Konto, bei Abweichung Abbruch ohne Senden; alle Zustandswechsel und `sendAgain` über `updateCommand`; ein Eintrag, der beim Setzen auf `sending` schon fehlt, wird übersprungen.
- `modules/imkerei/internal/api/vos.go`: `/vos/records` `offline-queue` Retention de/en ehrlich: 14 Tage nach Eingabe bzw. 7 Tage nach Speichern, gelöscht beim nächsten Öffnen des Moduls oder vor einem Abgleich danach, bis dahin im Browserprofil, abgelaufene Schnappschüsse werden nicht mehr gezeigt. `vos_test.go` `TestVosRecords` prüft den Wortlaut (de/en, kein „höchstens 14“). Es gibt keine Golden-Datei für `/vos/records`.
- `modules/imkerei/README.md`: Abschnitt „Fristen“ und „Zwei Tabs“ ergänzt.
- `web/imkerei/src/offline.test.tsx`: neuer Block „two accounts on one device“ mit 4 Tests: `clearAll` scheitert → `bindAccount` false, kein POST, auch nicht bei erzwungenem Lauf; Kontowechsel wartet mit Fake-`navigator.locks` auf den laufenden Abgleich eines anderen Tabs und leert danach; Meta eines anderen Kontos → nichts gesendet; ein Eintrag, der während des Sendens verschwindet, wird nicht zurückgeschrieben. Dazu ein Test für das Alter der Schnappschüsse. Die bisherigen Aufrufe von `accountBound()` übergeben jetzt `ME.account`.

Prüfungen: ./scripts/check – grün. Browserprüfung `--flow imkerei/offline`: grün (Exit 0, 4/4 Projekte plus Selbsttest; Hinweise wie zuvor: axe ungeprüft 1, Ziele < 48 px mobil 2). Bericht: `[geschwärzt]`. Docker-Shim mit `DOCKER_BUILDKIT=0` wie in Runde 1, Testcontainer nicht angefasst, kein Prune, kein Push.

Review-Punkte:
- Security 1 (Abgleich trotz gescheitertem `bindAccount`): behoben. Gegenprobe: Ohne die Hook-Änderung bleibt der Test grün, weil zusätzlich die neue Meta-Prüfung in `run()` das Senden verhindert (Meta hält noch das fremde Konto). Darum prüft der Test auch direkt, dass `bindAccount` `false` liefert. Beides zusammen ist doppelte Absicherung.
- Security 2 (zwei Tabs): behoben (Sperre wartend, Meta-Vergleich vor jedem Senden, Zurückschreiben nur bei vorhandenem Eintrag). Gegenprobe: Ohne den Meta-Vergleich schlägt „a tab sends nothing once another tab bound another account“ fehl.
- Security 3 (Fristtext): behoben, dazu die optionale Altersprüfung beim Lesen der Schnappschüsse.
- Code 1/2, UX 1/2 (niedrig, ohne Handlungsbedarf laut Review): nicht geändert.

Hinweise für Reviewer:
- Ein Restfenster bleibt: Zwischen „Cookie des neuen Kontos gesetzt“ und dem `bindAccount` im anderen Tab hält Meta noch das alte Konto. Ein Lauf des ersten Tabs könnte dann einen Eintrag unter der neuen Sitzung senden. Schließen ließe sich das nur mit einem `/api/me` vor jedem Lauf (zusätzlicher Abruf, eigene 401-Behandlung). Das ist nicht umgesetzt, das Review verlangt es nicht.
- `bindAccount` wartet jetzt auf einen laufenden Abgleich eines anderen Tabs. `useMe` kann dadurch so lange warten, wie ein Senden dauert (Zeitlimit von `request`).
