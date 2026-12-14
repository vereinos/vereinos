# Code-Review Runde 2
Prüfungen: ./scripts/check – grün (Exit 0, "all checks passed")
## Befunde
1. [niedrig] web/app/src/components/person-wizard/copy-from-person.tsx:77 – `useEffect(() => setUndone(false), [changes])` läuft auch beim Einhängen und gibt den Rückgabewert von `setUndone` zurück (undefined, daher korrekt). Harmlos, aber knapp lesbar. → Optional mit Klammern schreiben: `useEffect(() => { setUndone(false); }, [changes]);`.
2. [niedrig] web/app/src/components/person-wizard/copy-from-person.tsx (Statuszeile) – Die fokussierte Zeile hat `role="status"`. Screenreader können den Text doppelt ansagen (steht schon in build.md). → Im Browsercheck beobachten, kein Blocker.

Geprüft ohne Befund:
- Fokus nach Rückgängig: `undone` wird true, der Effekt setzt den Fokus auf `data-copy-undone` (`tabIndex={-1}`, `focus:outline-hidden`). Das Element ist immer gerendert, `ref` ist also gesetzt. Der Test prüft `document.activeElement`. Review-UI 1 und Code 2 sind erledigt.
- `handChanges`: Er zählt nur in den beiden `onChange`-Pfaden von Schritt 2 und 3. `onApply` und `onUndo` zählen nicht, deshalb löscht der Rückgängig-Klick die Zeile nicht selbst. `onApply` und Öffnen setzen `undone` ohnehin zurück. Beim Schrittwechsel wird die Komponente ausgehängt, der Zustand ist dann weg. Der Test deckt das Löschen bei der nächsten Änderung ab (UI 3).
- Texte: `personCopy.undo`, `scopeMismatch` und `loadFailed` stehen in de und en. Die Vokabel- und i18n-Tests laufen in der grünen Prüfung. Test und Knopftext stimmen überein.
- `tpl`-Bedingung: `creates && template.state === 'ready' ? template.template : null` – gleichwertig zur alten, die Typverengung bleibt (Code 1 erledigt).
- Nicht übernommene Punkte (UI 2, UX 5) sind in build.md begründet und vertretbar. Keine neuen Abhängigkeiten, keine festen Farben, keine zusätzlichen Abfragen.
- `factory/ideen.md` (Code 3) streicht der Orchestrator beim Merge.

Urteil: OK
