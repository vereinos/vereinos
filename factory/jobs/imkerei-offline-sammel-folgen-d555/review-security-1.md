# Security-Review Runde 1
## Befunde
1. [niedrig] web/imkerei/src/api/hooks.ts:379 – `useKeepable` entscheidet anhand des gecachten `useApiary`-Ergebnisses (staleTime 10 s). Ändert sich die Rolle in diesem Zeitraum auf VIEWER, könnte ein Schnappschuss noch einmal geschrieben werden. Ein Datenabfluss entsteht dabei nicht: Der Server liefert Völker, Durchsichten und Futtersorten auch an Lesende aus, und der Server prüft die Rechte weiterhin selbst. Es geht nur darum, dass die Daten dann zusätzlich auf dem Gerät liegen. → Keine Änderung nötig. Optional `useKeepable` nur bei `apiary.isFetched && !apiary.isStale` auslösen.

## Ohne Befund geprüft
- Punkt 1: `useKeepHives` und `useKeepPlans` holen die Rolle jetzt selbst über `useKeepable` (`!offline && editHives(role)`). Alle Aufrufer laufen darüber: `batch-new.tsx:30`, `batch-inspect.tsx:55` und `apiary-detail.tsx:131-132`. Solange `useMe` noch lädt, ist `write=false`, es wird also nichts geschrieben; der Effekt hängt an `apiaryId` und läuft nach dem Laden erneut. Daten aus einem Offline-Schnappschuss (`offline`) lösen kein Schreiben aus.
- Der zweite Weg über `keepPlans` (`hooks.ts:776`) läuft nur nach einem übertragenen `plan.*`-Befehl. Einen solchen Befehl kann nur jemand mit Schreibrecht anlegen, und der Server prüft ihn. Kein neuer Weg für VIEWER.
- vitest `batch-offline.test.tsx` habe ich lokal ausgeführt, 21/21 grün. Geprüft wird: VIEWER öffnet `/apiaries/a1/batch/new` und `/batch-inspections/b1/inspect` per Direktlink, danach gibt es keine `hives|insp|plan|feed:`-Schlüssel. EDITOR bekommt `feed:a1`, `hives:a1` und `insp:a1`.
- Kreisimport `hooks.ts` ↔ `lib/permissions.ts`: `permissions.ts` nutzt `useMe` nur innerhalb von `usePermissions()`. Auf oberster Modulebene wird nichts verwendet, deshalb gibt es keinen TDZ- oder `undefined`-Fehler beim Laden.
- `/vos/records` `offline-queue` (`vos.go:815-816`): de und en beschreiben jetzt richtig, dass am fremden Stand die Futtersorten der Halterin oder des Halters gespeichert werden. Das fehlende „und“/„and“ ist ergänzt. `vos_test.go` prüft beide Wortlaute. Die Löschfrist (Retention) ist unverändert und passt weiter.
- `entriesOwner`: reines Refactoring, die Query-Keys bleiben gleich, die Trennung nach Konto bleibt erhalten.
- `/queue`: Ladehinweis, Chip und Texte sind reine Darstellung. Es werden keine neuen Daten angezeigt.
- Gesperrte Bearbeiten-Seite: Bei `foreign && unsent` führt der Link zum Volk statt zur Durchsicht eines fremden Kontos. Es werden keine Daten fremder Konten sichtbar. Die Ziel-IDs kommen aus vorhandenen Objekten, nicht aus Freitext.
- Keine neuen Abhängigkeiten, kein Backend-Code außer Text, keine Geheimnisse, keine personenbezogenen Daten in Logs.

Urteil: OK
