# Code-Review Runde 2
Prüfungen: ./scripts/check – grün (gofmt, vet, Go-Tests, imkerei vitest 479 Tests, app test, e2e-unit, Typecheck)

## Befunde
– keine

## Prüfung der Nacharbeit (Runde 1 → 2)
- UX 1 (Fehler beim Laden der Sammel-Durchsichten) behoben: `batch-section.tsx` zeigt bei `batches.isError` einen `Alert role="alert"` mit festem Text (`batch.loadError`/`batch.loadOffline` je nach `statusOf(error) === 0`), keine Servertext-Durchreichung, dazu „Noch einmal versuchen“ (`refetch`). Kommentar erklärt bewusst den Verzicht auf `ErrorView` (würde die ganze Seite ersetzen, hier nur ein Abschnitt). Test `a failed load says so with a retry instead of looking like none is open` deckt 500 (deutscher Text, kein Servertext, kein „Fortsetzen“-Knopf, nach Retry wieder Liste) und 0/offline auf Englisch (`Try again`) ab – beides Verhalten, nicht Implementierung.
- UX 2 (Ladezustand) behoben: `batches.isPending` zeigt eine `role="status"`-Zeile (`batch.loading`). Test `shows a loading line while the list is on its way` hält den Fetch per Promise zurück, prüft die Ladezeile und danach deren Verschwinden plus den fertigen Inhalt – prüft wirklich den Übergang, nicht nur den isolierten Zustand.
- Beide neuen Texte sind in `locales/de.json` und `en.json` vorhanden (`batch.loading`, `batch.loadError`, `batch.loadOffline`); der vorhandene Schlüsseltest „have no missing keys“ deckt das zusätzlich ab.
- Backlog-Änderung zurückgenommen: `git diff main...HEAD -- factory/backlog.md` ist leer, die Datei ist wie von main unverändert – entspricht der Vorgabe des Orchestrators.
- Code 1 (doppelte Prüfung in `batchReplay`) bewusst unverändert gelassen, wie in Runde 1 als „keine Änderung nötig“ bewertet – nachvollziehbar, bleibt niedrig und ändert nichts an Korrektheit oder Sicherheit.
- Hooks-Reihenfolge in `batch-section.tsx` bleibt korrekt: alle Hooks (`useTranslation`, `useNavigate`, `useOfflineReason`, `useBatches`, `useStartBatch`, `useDeleteBatch`, `useState`) stehen vor den frühen Rückgaben für `isPending`/`isError`; kein Verstoß gegen die React-Hook-Regeln.
- Keine neue Abhängigkeit, keine neue Abstraktion; `Alert`/`AlertDescription` kommen aus `web/ui`, keine festen Farben, Texte über i18n wie gefordert.

Urteil: OK
