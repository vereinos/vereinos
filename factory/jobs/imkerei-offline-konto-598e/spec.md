# Imkerei 2g-Konto: Offline-Abgleich gegen falsches Konto absichern

## Ziel
Auf einem geteilten Gerät kann ein alter Tab nach einem Kontowechsel im Kern die Offline-Einträge von Person A noch unter der Sitzung von Person B senden. Das passiert, weil `visibilitychange` den Abgleich startet, bevor `/api/me` das neue Konto gebunden hat (review-security-2 von imkerei-offline-dda3, Befunde 1 und 2). Danach prüft der Server bei jedem Befehl aus der Warteschlange, ob er zum Konto der Sitzung gehört. Bei Abweichung hält der Abgleich an, ohne etwas zu löschen, und die Nutzerin bekommt einen Hinweis.

## Umfang
- **Server, `modules/imkerei/internal/api/server.go` (`apiWith`):** Liegt der Header `X-Imkerei-Account` vor (`r.Header.Values` nicht leer), vergleicht der Server ihn mit `offlineAccount(sess.Sub)` (apiaries.go). Weicht er ab, antwortet der Server `412` mit `writeError(w, 412, "offline_account_mismatch")`, bevor der Handler läuft. Das gilt auch für einen leeren Wert und für mehrere Header-Werte.
  - Reihenfolge: zuerst Sitzung (`401`), dann Origin (`403`), dann **Konto (`412`)**, dann Recht (`403`), dann Content-Type (`415`). Ein fremdes Konto ohne Schreibrecht bekommt also `412` und keinen Konflikt `403`.
  - Die Prüfung sitzt in `apiWith` und gilt damit für jede Route unter `/api`. 2g-ii muss für die batch-Endpunkte nichts anhängen.
  - Fehlt der Header, ändert sich nichts (Formulare im Online-Betrieb).
  - Annahme: Ein Vergleich mit konstanter Laufzeit ist nicht nötig. Der Hash ist kein Geheimnis gegenüber der eigenen Sitzung. Trotzdem `subtle.ConstantTimeCompare`, weil er nichts kostet.
- **CORS/CSRF:** Alle Anfragen gehen an denselben Ursprung (Modul-Subdomain, `credentials: 'same-origin'`), deshalb gibt es keinen Preflight und keine CORS-Antwort, die angepasst werden müsste. Die Origin-Prüfung `SameOrigin` bleibt unverändert und läuft vor der Kontoprüfung. Der Service Worker cacht keine API, Header gehen unverändert durch.
- **Client, `web/imkerei/src/lib/api.ts`:** `request` bekommt die Option `headers?: Record<string, string>`, die zu den bisherigen Headern hinzukommt.
- **Client, `lib/save.ts`:** `submit(cmd, { signIn, account })` setzt `X-Imkerei-Account: <account>`, wenn `account` angegeben ist.
- **Client, `lib/sync.ts`:**
  - Der Standard-Sender schickt `account` mit, also das Konto, das der Tab gebunden hat (Modulvariable `account`).
  - `outcome(412)` liefert ein neues Ergebnis `'account'`. Der Eintrag bleibt `waiting`, `attempts` und `nextTryAt` bleiben unverändert, und der Lauf bricht ab.
  - Gesetzt wird `setQueueState({ paused: true, wrongAccount: true })`. `accountBound` setzt beides zurück.
  - Neu ist `accountUnbound()`, das `account = null` setzt. `syncNow` sendet danach nichts mehr, bis wieder gebunden ist.
- **`lib/queue.ts`:** `QueueState` bekommt `wrongAccount: boolean` (Startwert `false`).
- **`src/api/hooks.ts` (`useMe`):** Liefert `bindAccount` `false`, ruft der Hook `accountUnbound()` auf (Befund 2).
- **`src/pages/queue.tsx`:** Bei `wrongAccount` steht statt `queue.paused` der Text `queue.wrongAccount`.
  - de: „Diese Einträge gehören zu einem anderen Konto. Bitte melde dich mit dem Konto an, mit dem du sie erfasst hast. Bis dahin wird nichts übertragen und nichts gelöscht.“
  - en: „These entries belong to another account. Please sign in with the account you recorded them with. Until then nothing is sent and nothing is deleted.“
- **`modules/imkerei/README.md`, Abschnitt „Ohne Netz“:**
  - „Abgleich“ ergänzen: `412` hält an wie `401`.
  - „Zwei Tabs/Konto“ ergänzen: den Header und seine Prüfung.
  - „Restrisiko“ ergänzen: Ein alter Tab sendet nach einem Kontowechsel nichts mehr unter fremder Sitzung. Bindet `/api/me` danach das neue Konto, leert die App wie bisher die Datenbank, und die Einträge der vorigen Person gehen verloren. Ohne Web Locks entfällt nur die Sperre, nicht die Serverprüfung.
- **Tests:** Go tabellengetrieben in `api_test.go` oder neu `account_test.go`, vitest in `src/offline.test.tsx` oder `lib/sync`-Tests.

## Nicht im Umfang
- Einträge von A beim Kontowechsel aufheben statt löschen (das Verhalten von `bindAccount` bleibt).
- Offline-Erfassung der Sammeldurchsicht (`batch.inspect`, 2g-ii).
- Eigener Abmelden-Knopf im Modul, Kern-Änderungen, Migrationen.

## Akzeptanzkriterien
1. Go: `POST /api/inspections` mit dem passenden `X-Imkerei-Account` legt die Durchsicht an (`201`).
2. Go: Derselbe Aufruf mit falschem, leerem oder doppeltem Header liefert `412` mit dem Code `offline_account_mismatch`. Die Durchsicht wird nicht angelegt.
3. Go: Ohne Header verhalten sich die Endpunkte wie heute. Tabelle mindestens über `POST /api/inspections`, `PATCH /api/inspections/{id}` und `POST /api/quick-checks`.
4. Go: Ein falsches Konto ohne Schreibrecht bekommt `412` und nicht `403`. Ohne Sitzung bleibt es `401`, bei fremdem Origin `403`.
5. vitest: Der Abgleich schickt bei jedem Befehl `X-Imkerei-Account` mit dem gebundenen Konto. Normale Speicheraufrufe über `submit` ohne `account` schicken keinen solchen Header.
6. vitest: Bei `412` bleibt der Eintrag mit unveränderten `attempts` in der Warteschlange. Spätere Einträge werden nicht gesendet, `paused` und `wrongAccount` sind `true`, und `/queue` zeigt den Text `queue.wrongAccount`.
7. vitest: Nach `accountBound` mit dem passenden Konto laufen der Abgleich und die Einträge wieder (`wrongAccount` ist `false`).
8. vitest: Tab hat A gebunden, ein späteres `/api/me` liefert B, `bindAccount` scheitert (`clearAll` wirft). Danach sendet weder `syncNow()` noch `syncNow({ force: true })` etwas.
9. `de.json` und `en.json` enthalten `queue.wrongAccount`, die README ist wie oben ergänzt, und `./scripts/check` ist grün.

## Sicherheit & Datenschutz
- Der Header enthält nur den Hash aus `/api/me`, der ohnehin schon in IndexedDB steht, nie `sub`. Er erscheint in keinem Log, auch nicht in der Fehlerantwort oder im Zugriffslog (`logged` prüfen).
- Keine neue Datenart, keine Frist, `/vos/records` bleibt unverändert.
- Rechte prüft weiter nur der Server. Die Kontoprüfung kommt zusätzlich hinzu und ersetzt nichts.
- Modulgrenzen bleiben gewahrt: nur `modules/imkerei` und `web/imkerei`, kein Kern-Paket.

## Bedienung
Kein Assistent. Der Hinweis auf `/queue` steht an der Stelle von `queue.paused`. Der Chip unter der Leiste bleibt („n warten auf Übertragung“). Beide Texte laufen über i18n (de, en). Eine Browserprüfung ist nicht nötig, die Tests decken den Ablauf ab.

## Vorbild
Das Muster entspricht dem bedingten Schreiben mit `412 Precondition Failed` (wie bei `If-Match`): Der Client nennt seine Annahme, und der Server lehnt ab, wenn sie nicht mehr gilt.
