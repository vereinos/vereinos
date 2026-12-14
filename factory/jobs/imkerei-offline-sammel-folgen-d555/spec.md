# Imkerei: Sammeljob kleine Offline-Folgen

## Ziel
Kleine, niedrig eingestufte Befunde aus den Offline-Jobs gesammelt beheben. Kein neues Feature.

## Umfang
1. **Rolle in `useKeepHives` (Datenschutz, wichtigster Punkt):** `useKeepHives` prüft die Rolle selbst (Schreibrecht/`editHives` wie in `pages/apiary-detail.tsx`), bevor Schnappschüsse (`hives:`, `insp:` mit Notizen, `plan:`, `feed:`) geschrieben werden. Heute läuft es in `pages/batch/batch-new.tsx` und `batch/batch-inspect.tsx` vor der Prüfung `editHives`; ein VIEWER bekäme über einen Direktlink Notizen aufs Gerät. vitest: VIEWER ruft `/apiaries/<id>/batch/new` auf → keine Schnappschüsse geschrieben.
2. **`/vos/records` `offline-queue`** (`modules/imkerei/internal/api/vos.go`): „die eigenen Futtersorten“ korrigieren (am fremden Stand die Futtersorten der Halterin bzw. des Halters), fehlendes „und“/„and“ in der Aufzählung; de und en; `vos_test.go` prüft den Wortlaut.
3. **`/queue`:** Ladehinweis (`role="status"`) während `EditConflict.load()`, bevor der Vergleichsdialog erscheint; Chip mit wartenden Einträgen nicht auf `/queue` selbst anzeigen; Text `queue.discardGroupText` in zwei kurze Sätze teilen (de/en).
4. **Bearbeiten-Seite gesperrt** (`inspection.offline.locked`/`lockedNew`/`foreign`): zusätzlich Link zurück zur Durchsicht (bzw. zum Volk, wenn die Durchsicht nicht da ist).
5. **Kleinigkeiten Code:** Kontozustand-Kennung `wrongAccount ? '!' : (boundAccount() ?? '-')` aus `editState` und `useQueuedCreate` in eine Hilfsfunktion ziehen; Kommentar zum Ternary in `web/imkerei/src/test/helpers.tsx` (`go`), warum beide Zweige gleich sind.
6. **Texte prüfen:** `inspection.prefilled` und Marke „wartet“ in der Detailansicht kurz und verständlich (de/en), nur anpassen, wenn klar besser.

## Nicht im Umfang
Neue Offline-Funktionen (c-ii-b-ii, c-ii-b-iii), Karte, Backend außer dem Text in `vos.go`.

## Akzeptanzkriterien
1. Punkt 1 mit vitest belegt (VIEWER schreibt keine Schnappschüsse, EDITOR weiterhin schon).
2. Punkte 2–6 umgesetzt; Tests angepasst/ergänzt, wo Verhalten sich ändert (Chip auf /queue, Ladehinweis, Link).
3. `./scripts/check` Exit 0; `./scripts/browsercheck --flow imkerei/offline` und `--flow imkerei/bearbeiten-offline` grün.
4. build.md listet je Punkt, was geändert wurde.
