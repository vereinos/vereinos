# UX-Review Runde 2

## Befunde aus Runde 1 – Status

1. [mittel] `invalid_chars` – **behoben, inhaltlich und sprachlich stimmig.** Der neue Text („Der Name braucht mindestens einen Buchstaben. Hast du ihn aus anderem Text kopiert? Dann leere das Feld und tippe den Namen neu ein, damit keine unsichtbaren Zeichen mitkommen.“) vermeidet Fachjargon wie „Steuerzeichen“ vollständig und nennt beide tatsächlichen Ursachen aus `checkName`/`forbiddenRune` (core/internal/members/members.go:376-394: kein Buchstabe vorhanden *oder* Kontroll-/Format-/Trennzeichen enthalten) in Alltagssprache, jeweils mit konkreter Handlungsanweisung. Dass der ursprüngliche Vorschlag des Reviewers eine Zeichen-Positivliste (Ziffern wären fälschlich ausgeschlossen) genannt hätte, ist ein berechtigter fachlicher Einwand des Builders – der jetzige Text ist korrekt. Sprachlich passt die Du-Form und die Rückfrage-Konstruktion „Hast du …? Dann …“ zum Rest der Mitglieder-Texte (z. B. die ebenfalls erklärenden, aber knapperen Hinweise in `members.leave.hint`, `members.list.empty`). Der Text ist etwas länger als die übrigen Feldfehler (die meisten sind ein kurzer Satz), das ist hier aber durch die zwei getrennten Ursachen gerechtfertigt und bleibt auf einem Mobilgerät als Fließtext unter dem Feld gut lesbar. En-Fassung sinngemäß identisch und ebenfalls jargonfrei.
2. [niedrig] doppeltes „gespeichert“ – **behoben.** Neuer Schlüssel `members.notice.leftUntil` vermeidet die Wiederholung, die Zusammenfassungskarte (`members.detail.erase`) bleibt unverändert und für sich klar.
3. [niedrig] 403 in Fehlerfarbe – **behoben.** Liste und Bearbeiten-Seite nutzen jetzt `bg-surface-container-high text-on-surface` statt `bg-error-container`, `role="alert"` bleibt sinnvoll erhalten, da der Zustand den Ladehinweis ersetzt und angesagt werden muss.

## Zusätzlich in dieser Runde geprüft

- **bfcache-Reload (`app-shell.tsx`, `lib/reload.ts`):** Kein für den Menschen sichtbarer Text, aber UX-relevant als Zustand „Zurück“ nach Abmelden. Der Kommentar im Code erklärt die Motivation nachvollziehbar; der Nutzer sieht im schlimmsten Fall einen kurzen Ladevorgang statt veralteter Mitgliederdaten – unauffällig und richtig gelöst. Kein eigener Text nötig, da es sich technisch wie ein normaler Seitenaufruf verhält.
- **Neue i18n-Schlüssel (`nav.members`, `members.notice.leftUntil`):** In de und en symmetrisch vorhanden, Du-Form konsistent, keine Hartkodierung gefunden.
- Keine neuen Assistent-, Ablauf- oder CLI-Aspekte in dieser Runde; die übrigen in Runde 1 positiv geprüften Punkte sind durch den Diff unberührt.

Urteil: OK
