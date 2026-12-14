# UX-Review Runde 1

## Befunde

1. [niedrig] `pages/inspection-detail.tsx` „Nicht löschen“-Knopf – Der Knopf ist mit `variant="outline"` klein/neutral gestaltet wie jeder andere Outline-Button; auf dem Screenshot (08-ohne-netz…) wirkt er leicht verloren unter dem Hinweistext „Wird gelöscht, sobald Netz da ist.“ Funktional einwandfrei (löst `undoDelete`, Ziel ≥ 48 px laut Spec), nur als Hinweis für später: ein Icon (z. B. Rückgängig-Pfeil) würde die Funktion schneller erkennbar machen. Kein Grund zur Änderung in dieser Runde.
2. [niedrig] `pages/queue.tsx` `DeleteConflict` – „Trotzdem löschen“ lädt erst den aktuellen Stand (`loadingCurrent`-Text), bevor der eigentliche Bestätigungsdialog erscheint. Das ist für ehrenamtliche Nutzer am Handy ein zusätzlicher Zwischenschritt, aber sachlich richtig begründet (kein stilles Überschreiben, aktueller Stand muss bekannt sein, bevor „trotzdem“ zugesagt wird) und mit `role="status"` angesagt. Keine Änderung nötig.

## Würdigung
- **Assistent:** Kein Assistent betroffen (laut Spec „Bedienung“ bewusst ohne „Später“/„Jetzt nicht“, da kein Assistentenfluss). Der Bestätigungsdialog hat Fokus auf „Abbrechen“ (ConfirmDialog), wie gefordert.
- **Ablauf:** Löschen läuft im selben, vertrauten Bestätigungsdialog wie mit Netz; kein doppeltes Eingeben. Eine wartende eigene Durchsicht wird ohne Rückfrage sofort verworfen (Rückgängig durch „Nicht löschen“ danach nicht mehr nötig, da nichts mehr da ist – konsistent). Eine bestehende Durchsicht bekommt „Wird gelöscht, sobald Netz da ist.“ mit sofortigem „Nicht löschen“ als echtes Rückgängig statt Rückfrage. Der Dialog nennt zusätzlich, wenn eine wartende Änderung dabei verworfen wird (`deleteDropsEdit`) – gute Transparenz vor der Aktion.
- **Texte:** Alle neuen Strings sind in de/en, klar formuliert, ohne Fachjargon (z. B. „Durchsichten mit Behandlung lassen sich nur mit Netz löschen, weil sich dabei das Bestandsbuch ändert.“ erklärt das Warum). Die 409-Meldung „Die Durchsicht wurde inzwischen anderswo geändert“ mit zwei klaren Wegen („Server-Stand übernehmen“ / „Trotzdem löschen“) entspricht dem Vorbild aus `EditConflict`. 404 „gibt es nicht mehr (inzwischen anderswo gelöscht)“ ist eindeutig.
- **Gesperrtes Löschen:** Alle vier Gründe (Behandlung, geplant, Eintrag in Warteschlange wird gesendet/abgelehnt, keine Basis/`updatedAt`) sind als Text sichtbar (`aria-describedby`), bei „Eintrag in Warteschlange“ zusätzlich mit Link zu `/queue`. Der Knopf ist dabei korrekt deaktiviert, kein stiller Fehlschlag.
- **Zustände:** Marke „wird gelöscht“ als Text-Badge (nicht nur Farbe) sowohl im Detail als auch in den Listen (Volk-Seite), Konflikt verlinkt auf `/queue`. Leerzustand nach erfolgreichem Löschen geprüft per Screenshot (10-wieder-mit-netz…). Ladezustand beim Laden des aktuellen Serverstands im Konfliktfall ist angesagt (`role="status"`), Fehlerfall (`failed`) mit `role="alert"`. Rechte: laut Spec/Build vor jeder Vorbedingung geprüft, Konflikt statt stillem Erfolg bei Rechteentzug.
- **CLI:** Keine CLI-Ausgaben betroffen.
- Screenshots (`07-ohne-netz-loschdialog.png`, `08-ohne-netz-durchsicht-wird-geloscht.png`, `09-…volk-mit-durchsicht-die-geloscht-wird.png`, `10-wieder-mit-netz-durchsicht-geloscht.png`) bestätigen einen stimmigen, verständlichen Ablauf auch am Handy-Maßstab (Browserprüfung lief laut `build.md` auf 8/8 Projekten grün).

Urteil: OK
