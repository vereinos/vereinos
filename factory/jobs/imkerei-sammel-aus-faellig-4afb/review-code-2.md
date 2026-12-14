# Code-Review Runde 2
Prüfungen: ./scripts/check – nicht ausgeführt (laut Auftrag); gezielter Test `pnpm --filter imkerei vitest run src/planning.test.tsx` – grün (18/18)

## Befunde

Geprüft: `git show HEAD` in WT entfernt `bucket !== 'upcoming'` aus der Bedingung für den Batch-Button in `Groups` (planning.tsx:613) und passt den Doc-Kommentar (planning.tsx:562-567) an.

Verhaltensgleichheit bestätigt: `batch` wird nur an `Groups` übergeben, wenn `buckets={['overdue', 'today']}` ist (Aufrufe in `ApiaryDue`, `DueInspections`, `OfflineDue`; planning.tsx:779-790, 821-831, 856-866). Die beiden Aufrufe mit `buckets` inkl. `'upcoming'` (`PlannedInspections` und `OfflinePlanned`) übergeben gar kein `batch`-Prop, sodass `batch` dort bereits `undefined` ist und der Button nie gerendert wurde/wird. Die entfernte Bedingung `bucket !== 'upcoming'` war somit tot: In jedem Fall, in dem `batch` wahr ist, kommt `'upcoming'` als Bucket nie vor. Entfernen ändert das Laufzeitverhalten nicht.

Der aktualisierte Doc-Kommentar beschreibt diese Invariante korrekt und verständlich (Englisch, passt zu den Konventionen).

Keine Befunde.

Urteil: OK
