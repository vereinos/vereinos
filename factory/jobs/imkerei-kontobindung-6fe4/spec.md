# Imkerei: Kontobindung der Offline-Warteschlange zentral erzwingen

## Ziel
Bisher prüft jede schreibende Funktion der Warteschlange (`web/imkerei/src/lib/queue.ts`, `lib/sync.ts`) einzeln, ob die Einträge diesem Tab gehören (`ownEntries()`); in fünf Jobs fehlte die Prüfung jeweils in einer neuen Funktion, und heute fehlt sie z. B. in `replaceOrAdd`, `enqueue`, `sendAgain`, `sendOver`, `discard`. Danach gibt es genau einen Schreibzugang, der Sperre und Kontobindung immer prüft, und ein Quelltext-Test verhindert neue Umgehungen. Fremde Einträge markieren oder sperren in der Oberfläche nichts mehr.

## Umfang
- `lib/queue.ts`: neuer Schreibzugang `withOwnQueue<T>(fn: (q: OwnQueue) => Promise<T>, { ifAvailable? }): Promise<T | 'foreign'>`. Er nimmt `withSyncLock`, prüft darunter `ownEntries()` und gibt nur dann einen Schreiber `q` an `fn` (sonst `'foreign'`, nichts geändert). `OwnQueue` bündelt alle Schreibvorgänge auf den Store `commands`: `add` (bisheriges `enqueue`-Innenleben samt `base`-Snapshot und `QueueFullError`), `update`, `remove`, `removeMany`, `removeInto`, `removeGroup`. Die bisherigen Exporte `putCommand`, `updateCommand`, `removeCommand`, `removeCommandInto`, `removeGroup` entfallen; `removeCommands` bleibt privat. `putCommand` ohne Aufrufer fällt weg.
- Annahme: Web Locks sind nicht wiedereintrittsfähig. Deshalb ruft nichts innerhalb von `fn` erneut `withSyncLock`/`withOwnQueue`, und `refreshQueue()`/`syncNow()` laufen erst nach Freigabe der Sperre.
- Alle schreibenden Funktionen nutzen `withOwnQueue`: `enqueue`, `replaceOrAdd`, `replaceCreate`, `queueDelete`, `undoDelete` (`queue.ts`); `run` (über `withOwnQueue(…, { ifAvailable: true })` statt `withSyncLock`), `sendAgain`, `sendOver`, `discard` (`sync.ts`). Bestehende Rückgabewerte bleiben gleich. `replaceOrAdd` liefert zusätzlich `'foreign'`. `enqueue` wirft in fremder Lage den neuen `ForeignQueueError`, und `queued()` in `api/hooks.ts` wirft ihn auch bei `replaceOrAdd` → `'foreign'`.
- Ausnahmen ohne Kontoprüfung, weil sie die Bindung selbst herstellen oder nur aufräumen: `clearAll`, `putMeta` (nur aus `bindAccount`/`discardForeign`), `prune` und die Normalisierung in `initQueue` (14-Tage-Frist gilt auch für fremde Einträge). Sie bleiben in `queue.ts` und werden im Test namentlich erlaubt.
- `QueueState` bekommt `own: boolean`. `refreshQueue()` berechnet es per `ownEntries()`. `setBoundAccount` und jedes Setzen von `wrongAccount` lösen `refreshQueue()` aus. Neuer Hook `useOwnEntries()`: `entries`, falls `own` gilt, sonst `[]`.
- `api/hooks.ts` `useDeleteMarks` und `pages/inspection-form.tsx` (`lockedDelete`, ebenso `lockedNew`, `lockedPlan` und die Konfliktsperre) lesen nur noch `useOwnEntries()`. Sonst werden in `hooks.ts` nur `queued`, `useDeleteMarks` und die Imports angefasst.
- `components/states.tsx`: `MutationError`/`SaveError` zeigen bei `ForeignQueueError` den vorhandenen Text `inspection.offline.foreign`. Neue i18n-Schlüssel gibt es nicht.
- Neuer Quelltext-Test `web/imkerei/src/queue-own.test.ts` (Vorbild `save-only.test.ts`, gleicher `import.meta.glob` ohne Tests und `test/**`):
  - Außerhalb von `lib/queue.ts` gibt es kein `objectStore('commands')`, kein `transaction(` mit `'commands'` und kein `indexedDB.open`.
  - In `lib/queue.ts` stehen `'readwrite'`-Transaktionen auf `commands` nur im `OwnQueue`-Schreiber und in den erlaubten Ausnahmen.
  - Das Modul `lib/queue.ts` exportiert keine der entfallenen Rohschreiber (`not.toHaveProperty`).
  - Ein Selbsttest zeigt, dass die Muster die gesuchten Formen erkennen.
- Testhilfe `web/imkerei/src/test/queue-store.ts` (z. B. `seedCommand`, `patchCommand`, `dropCommand`) schreibt für den Testaufbau direkt in IndexedDB. Die bestehenden Tests (`offline`, `edit-offline`, `delete-offline`, `unsent-offline`, `record-offline`, `plan-offline`, `batch-offline`, `lib/plan-local`) importieren die Rohschreiber von dort statt aus `lib/queue.ts`.

## Nicht im Umfang
- Snapshots (`putSnapshot`, `updateSnapshot`, `removeSnapshot`): Sie haben ihr eigenes Tor (`ownStore` in `lib/offline.ts`) und bleiben unverändert.
- Verhalten beim Kontowechsel (Maintainer-Entscheidung 2026-11-03): Die Einträge der vorigen Person bleiben, bis sie entscheidet. Die neue Person sieht nur die Anzahl. `bindAccount`/`discardForeign` bleiben unverändert.
- Keine Migration, kein neues `DB_VERSION`. Freigaben-Tab, Startseite und Stand-Formular/Nominatim/CSP bleiben unberührt.

## Akzeptanzkriterien
1. `queue-own.test.ts` ist grün. Ein probeweise eingefügtes `db.transaction('commands', 'readwrite')` in `lib/sync.ts` oder ein exportiertes `updateCommand` lässt ihn rot werden (Selbsttest im Test).
2. Vitest: Ist `ownEntries()` falsch (Tab nicht gebunden, `meta.account` fremd oder `wrongAccount`), dann
   - liefern `replaceOrAdd`, `replaceCreate`, `queueDelete` und `undoDelete` `'foreign'`,
   - wirft `enqueue` `ForeignQueueError`,
   - lassen `sendAgain`, `sendOver` und `discard` die Einträge unverändert, und `run` sendet nichts.
   Store-Inhalt vorher und nachher ist jeweils gleich.
3. Vitest: Bei eigenen Einträgen verhalten sich alle genannten Funktionen wie bisher. Die bestehenden Tests bleiben ohne inhaltliche Änderung grün (nur die Imports ändern sich).
4. Vitest (UI): Ein wartendes `inspection.delete` mit fremdem `meta.account`, ohne 412, zeigt auf der Durchsicht keine Marke „wird gelöscht“. Das Formular ist nicht gesperrt (kein `inspection.offline.lockedDelete`). Mit eigenem Konto erscheinen Marke und Sperre wie bisher.
5. Vitest: Wird `enqueue` in fremder Lage aus dem Rundgang aufgerufen, erscheint `inspection.offline.foreign` (de/en), und der Store bleibt unverändert.
6. Vitest: Ein Aufruf von `syncNow()` aus einem `sendAgain` heraus blockiert nicht; die Sperre ist vorher freigegeben.

## Sicherheit & Datenschutz
- Personenbezogene Daten der vorigen Person (Namen in `label`, Inhalte) werden in fremder Lage weder gezeigt noch verändert, noch im Namen der neuen Person gesendet. Gerade die bisher ungeprüften Wege `sendAgain`, `sendOver`, `discard` und `replaceOrAdd` werden damit geschlossen.
- Löschfristen bleiben unverändert: Einträge 14 Tage, Snapshots 7 Tage, `prune` auch für fremde Einträge.
- Nichts davon landet in Logs. Modulgrenzen bleiben: Die Änderungen liegen nur im Front-End des Moduls.

## Bedienung
Keine neue Oberfläche. Bekannte Texte werden wiederverwendet. Sichtbar ändert sich nur, dass fremde Einträge keine Marken und Sperren mehr erzeugen.

## Vorbild
Das eigene `save-only.test.ts`: Ein Weg zum Schreiben, ein Quelltext-Test, der alle anderen verbietet. Das Muster „Zugriff nur über einen Handle, den eine Prüfung ausgibt“ entspricht der Capability-Idee der Kern-API.

## Später
- Snapshots-Schreibzugang ebenso über einen zentralen Zugang (`ownStore`) erzwingen und in den Quelltext-Test aufnehmen.
