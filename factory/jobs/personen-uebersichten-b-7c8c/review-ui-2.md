# UI-Review Runde 2

Statisch geprüft (Diff 2f6679918..b9bb374de, kein Browserlauf).

## Prüfung der Befunde aus Runde 1
1. Dialog-`step`: behoben. `copy-from-person.tsx:137` setzt `step={source ? 'plan' : 'choose'}`.
2. Fokus nach Ernennen/Entziehen: behoben. `department-lead-dialog.tsx:177-178` setzt den Fokus nach `onChanged()` auf die Überschrift „Aktuelle Leitung“ (`tabIndex={-1}`, Zeile 230, ohne Fokusrahmen). Der Fehlerpfad bleibt im Dialog, der Button bleibt dort erhalten.
3. `aria-disabled`-Optik: behoben. `aria-disabled:opacity-38` in beiden Dialogen (`department-lead-dialog.tsx:70`, `copy-from-person.tsx:259`). Die Klicks werden weiter in `run()` bzw. `apply()` blockiert.
4. Grund für gesperrte Funktionen: behoben. `admin-group.tsx` nennt über `missingOf` die fehlenden Rechte als Sätze (`RightSentenceList`). Ohne Daten bleibt der allgemeine Text. Es steht Text, nicht nur Farbe.
5. `text-start` im Link `personCopy.open`: ergänzt (`step-roles.tsx`).
6. Übereinanderliegende Dialoge: unverändert, nur im Browsercheck zu bestätigen.

## Befunde
1. [niedrig] Allgemein – Fokus nach Reauth-Dialog im Lead-Dialog und das Finnisch-Layout von `personCopy.open` sind nur im `./scripts/browsercheck` bestätigbar. → Bei Gelegenheit prüfen. Dazu die Kontraste der gesperrten Karten (`opacity-38` nur auf dem Namen, der Grund in normaler Farbe).

Neue Probleme durch die Fixes: keine gefunden. Es gibt weiter keine festen Farben und keine Inline-Styles.

Urteil: OK
