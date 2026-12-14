# Security-Review Runde 1
## Befunde
Keine.

## Ohne Befund geprüft
- Rechte nur serverseitig: Die Oberfläche blendet nur aus (`manageApiary`, Verlassen bei `isShared`); Backend unverändert: `POST …/members` prüft `RoleOwner` (`modules/imkerei/internal/api/members.go:94`), `DELETE …/members/me` mit `RightRead` (`server.go:262`). Kein Backend-Code und keine Migration im Diff.
- Mitgliederverzeichnis und Freigaben nur im Speicher: `useMembers`/`useDirectory` mit `gcTime: 0`, keine Query-Persistenz im Modul (`hooks.ts` ohne Persister), kein `putSnapshot` und kein `localStorage` für `ApiaryMember`/`DirectoryEntry`. `useDirectory` hängt in `AddForm`, das `Modal` nur bei `open` einhängt (`modal.tsx`: `{open && children}`). Nach dem Schließen fällt das Verzeichnis also aus dem Cache. vitest AK 8 (`snapshotKeys()` unverändert) ist grün.
- Keine Logs: kein `console.*` in `apiary-sharing.tsx`, `hooks.ts`, `offline.ts`. Fehlermeldungen kommen nur aus i18n-Schlüsseln nach Status (`MutationError`, `statusOf`), ohne Server-Text und ohne Namen.
- `forgetApiary` (`web/imkerei/src/lib/offline.ts:172`) löscht vollständig: Es entfernt den Stand aus `apiaries` und löscht `round:`/`hives:`/`plan:`/`insp:`/`feed:` per exaktem Schlüssel mit der ID. Das sind alle Schlüsselarten je Stand, die `offline.ts` schreibt. `batch:`-Grundlagen löscht es nur, wenn `data.apiaryId === apiaryId` gilt und ihre Gruppe nicht wartet (gleiche Regel wie `saveApiaries`, `batchKey === batchGroup`). Fremde Stände und die Warteschlange fasst es nicht an. Ohne `ownStore()` schreibt es nichts, damit bleiben Daten eines anderen Kontos unberührt. Die Lokal-Entwürfe (`imkerei.split-draft.*`) enthalten nur eigene Eingaben ohne Personenbezug, verfallen nach 7 Tagen und werden bei 401 gelöscht. Dass sie bleiben, ist hier kein Befund.
- 404-Pfad: `forgetGone` reagiert nur auf `ApiError` mit Status 404 und wirft den Fehler weiter, Netzfehler (Status 0) laufen wie bisher über `orOffline`. Eine manipulierte ID in der URL kann höchstens die eigene Kopie dieses Stands löschen.
- `useLeaveApiary`: Nach Erfolg laufen `forgetApiary`, das Entfernen der Stand-Queries (inkl. `apiary-members`) und das Invalidieren der Liste. Danach räumt auch `saveApiaries` auf.
- Injection: Namen gehen nur als JSX-Text oder Attribut (`aria-label`) und über i18n-Interpolation in JSX-Text (`escapeValue: false`, React escapt). Kein `dangerouslySetInnerHTML`, kein `<Trans>` mit Namen, `ConfirmDialog` rendert `title`/`text` als Text. Pfad-IDs laufen in `api.ts` über `id(...)`, `memberId` ebenso.
- Datensparsamkeit: Gesendet wird nur `{userId, role}` bzw. `{role}`. `userId` ist pseudonym, und neue Datenarten landen nicht auf dem Gerät.
- Lieferkette: keine neue Abhängigkeit (keine Änderung an `package.json` oder Lockfile).
- Geheimnisse: keine Schlüssel oder Passwörter in Code, Tests oder dem e2e-Ablauf.
- vitest `src/sharing.test.tsx`: 22/22 grün.

Urteil: OK
