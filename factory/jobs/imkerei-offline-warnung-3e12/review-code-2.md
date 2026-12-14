# Code-Review Runde 2
Prüfungen: ./scripts/check – grün (dritter Lauf bestätigt: vitest imkerei 607/607, app 858/858, topbar 121/121, chat 146/146, ui 42/42; gofmt, vet, Go-Tests, Modul-Manifeste, Typecheck, i18n, no-fixed-colors). Ein Zwischenlauf zeigte zwei rote Tests in `batch-offline.test.tsx` (`no label "Notizen"`, `condition not met`); isoliert mit `pnpm test -- batch-offline.test.tsx` lief die Datei sofort grün, und zwei weitere volle `./scripts/check`-Läufe waren ebenfalls grün – ein Timing-Flake unter Last (80 `until`-Runden mit `flush()` bei paralleler Workspace-Last), keine reale Rot-Prüfung.

## Befunde
Keine.

Stichproben zur Nacharbeit aus Runde 1 (Security 1, mittel):
- `web/imkerei/src/lib/sync.ts`: `boundAccount()` exportiert nur das intern gehaltene Konto, keine neue Datenart.
- `web/imkerei/src/lib/offline.ts`: `ownStore()` prüft vor jedem `save*` (Apiaries, Round, Hives, Batches, Batch) und vor dem Schreiben von `roundsAt` in `refreshRounds`, dass der Tab ein Konto gebunden hat und `meta.account` genau dieses ist – schließt den Fall „Tab B ungebunden“ und „Tab an B gebunden, Store gehört A“.
- `web/imkerei/src/lib/api.ts`/`hooks.ts`: Die fünf Abrufe, aus denen Schnappschüsse werden, tragen zusätzlich `X-Imkerei-Account` mit dem gebundenen Konto (`readAs`/`keepAs`); das schließt die Lücke, die die reine Store-Prüfung offen ließ (Antwort mit dem Cookie der neuen Person, bevor `/api/me` den Wechsel im selben Tab bemerkt) – der Server beantwortet das mit `412` vor dem Handler, unverändertes Backend.
- `foreign-entries.test.tsx` deckt alle drei genannten Fälle verhaltensbasiert ab, inklusive der Wettlauf-Situation (Fokus-Refetch vor der Antwort von `/api/me`, `focusManager`, Server antwortet erst nach `meLater`-Promise): kein Schnappschuss landet im falschen Store, `boundAccount()` wird `null`, sobald die Entscheidungsseite erscheint. Gegenprobe im Build-Bericht genannt (ohne Header/`ownStore` schlagen die Tests fehl) – stimmt mit dem Code überein.
- Security 2 (Restrisiko-Satz zu `/queue`/Chip ohne Netz nach der Entscheidungsseite) und UX-Punkte sind im README bzw. unverändert dokumentiert, konsistent mit Code und Spec.
- Keine neue Abhängigkeit, kein toter Code; `ACCOUNT_HEADER` sinnvoll von `save.ts` nach `api.ts` verschoben (vermeidet Importkreis), `save.ts` importiert ihn jetzt nur.
- `refreshRounds` prüft `meta.account !== boundAccount()` zusätzlich zur inneren `ownStore()`-Prüfung in `saveRound`/`saveHives` – redundant, aber als Verteidigung in der Tiefe unschädlich und verhindert unnötig verbrauchte `roundsAt`-Fenster beim falschen Konto.

Urteil: OK
