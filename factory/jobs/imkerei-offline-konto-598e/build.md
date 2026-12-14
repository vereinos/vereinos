## Runde 1
Status: FERTIG
Commits: d16666f imkerei: refuse offline entries sent under another account
Geändert:
- `modules/imkerei/internal/api/server.go`: `apiWith` prüft nach Sitzung (401) und Origin (403), vor Recht (403) und Content-Type (415) den Header `X-Imkerei-Account` (`accountMatches`, `subtle.ConstantTimeCompare` gegen `offlineAccount(sess.Sub)`); Abweichung, leerer Wert oder mehrere Werte → `412 offline_account_mismatch`, bevor der Handler läuft; ohne Header unverändert. Konstante `HeaderAccount` exportiert, damit der Test sie nutzt.
- `modules/imkerei/internal/api/account_test.go` (neu): Tabelle Routen (`POST /api/inspections`, `PATCH /api/inspections/{id}`, `POST /api/quick-checks`, `GET /api/apiaries`) × Header (keiner, eigenes Konto, fremdes, leer, doppelt eigenes, eigenes+fremdes, das Subject selbst); bei 412 Code geprüft und dass keine Durchsicht/Schnellkontrolle entsteht. Zweite Tabelle für die Reihenfolge (401, fremder Origin 403, fremdes Konto ohne Schreibrecht 412, eigenes ohne Schreibrecht 403, 412 vor 415, 415). Am Ende: weder Hash noch Subject im Log.
- `web/imkerei/src/lib/api.ts`: `request` nimmt `headers` zusätzlich zu den bisherigen.
- `web/imkerei/src/lib/save.ts`: `submit(cmd, { signIn, account })` setzt `X-Imkerei-Account` nur mit `account`; Konstante `ACCOUNT_HEADER`.
- `web/imkerei/src/lib/sync.ts`: Standard-Sender schickt das gebundene Konto; `outcome(412)` = `'account'` → Eintrag bleibt `waiting` mit unveränderten `attempts`/`nextTryAt`, Lauf bricht ab, `paused` + `wrongAccount`; `accountBound` setzt beides zurück; neu `accountUnbound()` (`account = null`). Der Lauf liest das Konto je Eintrag neu, ein `accountUnbound` während eines Laufs stoppt ihn also auch. `SyncOptions.send` bekommt das Konto als zweites Argument (bestehende Test-Sender bleiben gültig).
- `web/imkerei/src/lib/queue.ts`: `QueueState.wrongAccount` (Start `false`).
- `web/imkerei/src/api/hooks.ts`: `useMe` ruft `accountUnbound()`, wenn `bindAccount` `false` liefert.
- `web/imkerei/src/pages/queue.tsx`: bei `wrongAccount` `queue.wrongAccount` statt `queue.paused`.
- `web/imkerei/src/locales/de.json`, `en.json`: `queue.wrongAccount` mit den Texten der Spec.
- `web/imkerei/src/test/fake-server.ts`: prüft den Header wie `apiWith` (412 bei Abweichung von `server.me.account`), `accounts()` liefert den Header je Schreibaufruf.
- `web/imkerei/src/offline.test.tsx`: Tabelle `outcome` um 412; neuer Block „the account of the session“ für Kriterien 5–8 (Header im Abgleich, `submit` ohne Konto ohne Header; 412 über die App auf `/queue` mit Text, `attempts`/`nextTryAt` unverändert, spätere Einträge nicht gesendet, auch nicht mit `force`; danach `accountBound` mit gleichem Konto → alles geht, `wrongAccount` false; Tab hat A gebunden, `/api/me` liefert B, `clearAll` wirft → weder `syncNow()` noch `syncNow({force:true})` sendet; `accountUnbound` allein).
- `modules/imkerei/README.md`: „Ohne Netz“ – Abgleich (412 hält an wie 401), Zwei Tabs (Header, Prüfung, Reihenfolge, kein Log, `accountUnbound`), Restrisiko (alter Tab sendet nichts mehr unter fremder Sitzung, Datenbank wird wie bisher geleert, ohne Web Locks bleibt die Serverprüfung); außerdem ein Satz unter „CSRF“ der API-Regeln.

Prüfungen:
- `./scripts/check` – grün.
- `./scripts/browsercheck --flow imkerei/offline` – grün (Exit 0, 4 Projekte, 0 Befunde; Hinweise wie bisher: axe ungeprüft 1, Ziele < 48 px 2). Wie in sdk-modul-menue-65b6: Shim `docker` mit `DOCKER_BUILDKIT=0` nur im Scratchpad vorn im `PATH`, kein Eingriff ins System oder Repo; `vos-test-core`/`vos-test-imkerei` nicht angefasst, kein Prune.
- Gegenprobe: Ohne `else accountUnbound()` in `useMe` scheitert der Test zu Kriterium 8.

Review-Punkte: – (Runde 1)

Abweichungen von der Spec: keine. Zusätze: Die 412-Prüfung gilt (wie verlangt für jede Route) auch für GET; getestet mit `GET /api/apiaries`. Die Fake-API der vitest-Tests erzwingt den Header jetzt wie der Server.

Hinweise für Reviewer:
- Die 412-Antwort und `logged` enthalten den Header-Wert nicht (Test prüft Log auf Hash und Subject).
- Ein Trigger während eines laufenden Abgleichs wird wie bisher verworfen (`running`); nach `accountBound` startet `syncNow` daher erst, wenn ein noch laufender Lauf fertig ist – unverändertes Verhalten, deckt der 30-s-Takt.
- Bei 412 bleibt `status` des Eintrags unverändert (wie bei 401), damit `/queue` keinen falschen Grund zeigt.
