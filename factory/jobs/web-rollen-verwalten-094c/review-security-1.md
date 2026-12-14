# Security-Review Runde 1
## Befunde
Keine.

## Ohne Befund geprüft
- **Keine Sicherheitsentscheidung in der Oberfläche:** `mayManage`, `canWrite` und der Sperrstatus blenden nur aus bzw. setzen `aria-disabled`. Jede Änderung geht als `PUT`/`DELETE` an den Kern. Dort prüft `grants.mayManage` (`core/internal/roles/roles.go:627`) die Regeln, `last_admin` wird ebenfalls im Kern entschieden. Der Client-Spiegel stimmt mit dem Kern überein (admin alles; sonst `core.roles.write`, nie builtin/`admin`, alle Rechte der Rolle). Die lokale Ergänzung eigener Rollen nach dem Vergeben (`account-roles.tsx:142`) ändert nur die Anzeige. Laut build.md hat der Kern im Browsertest den direkten API-Aufruf mit `403` abgelehnt.
- **Pfad-Kodierung:** `principalPath` und `principalsOf` kodieren `roleId` und `principal` mit `encodeURIComponent`, `rolesOf` kodiert den Query-Wert. Rollenkennungen sind im Kern auf `^[a-z][a-z0-9-]{1,31}$` beschränkt. Schreibaufrufe verwenden nur `account.id` aus der Kontenliste, und die Kontenkennungen sind serverseitig erzeugte UUIDs (`auth.newID`). Deshalb ist kein `.`/`..`-Segment und keine Pfadumlenkung möglich. Der Test in `lib/roles.test.ts` prüft die Kodierung.
- **XSS/CSP:** Rollennamen, Kennungen, Rechte-Kennungen und Anzeigenamen werden nur als React-Textknoten bzw. als Attribute gerendert (`aria-label`). Es gibt kein `dangerouslySetInnerHTML`, kein `<Trans>`, kein `href` aus Daten und kein Inline-`style`. `escapeValue: false` ist unbedenklich, weil i18n-Ergebnisse nur als Text ausgegeben werden. Die CSP des Kerns (`default-src 'self'`) wird nicht berührt.
- **Antwortprüfung:** `toRole`/`toRoles`/`toStrings` prüfen Typen und werfen sonst `invalid_response`. Unbekannte Rechte erscheinen nur als `<code>`-Text.
- **Datenpreisgabe:** Angezeigt werden nur Rollennamen, Kennungen und Anzeigenamen, die schon auf `/konten` stehen. Es gibt kein `localStorage`/`sessionStorage` und kein `console.*`. Fehlertexte wiederholen keine Eingaben oder Kennungen. Principals ohne Konto (Altbestand) bleiben nur im Speicher und werden nicht angezeigt. Ohne `core.roles.read` (403) wird nichts geladen oder angezeigt.
- **Reauth:** Alle schreibenden Aufrufe laufen über `withReauth`. Abbrechen (`ReauthCancelled`) ändert nichts. Bei `401` greift `useApiError` (Session neu lesen).
- **Doppelaktionen:** Die Sperre `inFlight` verhindert parallele Schreibaufrufe. Nach dem Entziehen einer eigenen Rolle wird die Seite neu geladen, danach gilt wieder, was der Kern erlaubt.
- **Abgrenzung:** Kein Go-Code geändert (`git diff --stat main -- core` leer), keine neue Abhängigkeit (kein Lockfile-Diff), kein neuer Endpunkt. `api.ts` ist nur um `'PUT'` erweitert, Zeitlimit und Fehlerbehandlung bleiben unverändert.
- Tests: `vitest run` für `lib/roles.test.ts`, `components/account-roles.test.tsx` und `pages/roles.test.tsx`: 50/50 grün. Worktree danach bereinigt (`node_modules` entfernt).

Urteil: OK
