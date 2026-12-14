# UI-Review Runde 1

Geprüft: Diff `web/finanzen` (audit-reconciliation.tsx, audit.tsx, de.json), `printout/audit.go` samt Vorlage und Golden `audit_draft_reconciled.html`, Fotos.

Gesehene Fotos (Vorjahr, `.cache/browsercheck/20261201T190450Z/vorjahr/screenshots/finanzen-vorjahr/pruefung/<projekt>/abstimmung-festhalten-y-2/`):
- mobile-hell: 01, 02, 03, 04, 05, 06, 07, 08 (alle acht)
- mobile-dunkel: 01, 02, 03, 04, 05, 06, 07, 08 (alle acht)
- desktop-hell: 03 (Dialog), 05 (festgehalten), 08 (Bericht)
- offenes Jahr: `.cache/browsercheck/20261201T190450Z/screenshots/finanzen/pruefung/mobile-hell/kassenprufung/05-abstimmung-festhalten-erst-nach-dem-abschluss.png`

## Befunde
1. [niedrig] `web/finanzen/src/pages/audit-reconciliation.tsx` (RecordPart) – Tokens in Ordnung: nur `text-primary`, `text-error`, `border-outline-variant`, `rounded-medium`, `text-on-surface-variant`, `text-body-medium`, keine festen Farben, keine Inline-Styles; `Button`, `ConfirmDialog`, `Message`, `HelpLink` wiederverwendet. Knopf „Stand festhalten“ und „Festhalten“ sind `default`/`tone="default"`, also nicht rot (Fotos 02/03, hell und dunkel bestätigen). Kein Handlungsbedarf.
2. [niedrig] Fotos 07/08 (Druckfenster) – Der Abschnitt „Abstimmung mit den Quellen“ ist nur mit dem Zustand „keine Quelle angeschlossen“ fotografiert. Die neue Quellentabelle (Gruppen, Beträge wie „2 · +50,00 € / -10,00 €“, rechtsbündig, bei 360 px umbrechend) ist nicht im Bild. Sie nutzt dieselbe Klasse `facts`/`val` wie die „Prüfseite“, die auf denselben Fotos bei 360 px sauber umbricht und rechtsbündig steht (Foto 07, auch Desktop 08). Das Risiko ist gering → bei Gelegenheit einen Ablauf mit angeschlossener Quelle fotografieren, kein Blocker. Der Bericht verwendet keine neuen Farben und Regeln (Schwarz auf Weiß, hell und dunkel identisch, wie bisher).
3. [niedrig] Foto 03 hell/dunkel, Desktop 03 – Der Fokus nach dem Dialog ist im Bild nicht zu sehen. Im Code setzt Abbrechen den Fokus auf den Knopf zurück (`button.current?.focus()`); nach „Festhalten“ kümmert sich `ConfirmDialog` selbst um die Rückgabe (Kopfkommentar), der Knopf bleibt erhalten. Ausreichend, Beleg per vitest/e2e wäre schöner.
4. [niedrig] Foto 05 – Nach dem Festhalten stehen „Festgehalten: …“, „Festgehalten am …“ und die Bestätigungsmeldung („… ist festgehalten“) untereinander; dreifache Wiederholung des Wortes, aber verständlich und nicht nur über Farbe/Symbol vermittelt (Symbole mit Text, `aria-hidden`).

## Prüfpunkte
- 360 px: keine Seitenrolle in allen Fotos; Sätze brechen um (`break-words`, `min-w-0`); Kopfzeilen mit `flex-wrap`. Dialog passt mit Titel, drei Punkten und beiden Knöpfen ins Bild (03).
- Touch-Ziele: „Stand festhalten“ und „Festhalten“ ≈ 48 px hoch (96 px im 2×-Foto), `HelpLink` und Link „Erneut abgleichen“ mit `min-h-12` bzw. ausreichend.
- Hell/Dunkel: Fotos in beiden Themen lesbar; Text auf Hintergrund und Knopf (dunkle Schrift auf hellgrünem Knopf im Dunkeln) kontrastreich; Fehlerzeile (04) hat Rot/Rosa plus Symbol plus Text, `role="alert"`.
- „Hilfe“: immer Symbol plus Text („Hilfe zum Festhalten“, „Hilfe zur Abstimmung“).
- Hinweis UND Knöpfe im Bild: Hinweis „Die Seite merkt sich das Ergebnis nur kurz …“ und Knopf „Stand festhalten“ zusammen auf hell 02 und dunkel 02 sichtbar (dunkel 01 schneidet den Knopf an der unteren Leiste ab, dort aber mit Hinweis). Dialog: Frage, Hinweise und beide Knöpfe in 03 (hell, dunkel, Desktop). 409-Meldung zusammen mit dem Knopf in 04. Hinweis (01) und Knopf (02) in zwei Fotos geteilt: zusammen ausreichend belegt, da 02 beides trägt und 01 den Hinweis ohne Verdeckung zeigt.
- Zustände: festgehalten mit „Festgehalten am“ und Frist („Ersetzen könnt ihr … bis ihr den Prüfentwurf anlegt“) in 05; eingefroren mit Satz statt Knopf in 06; offenes Jahr mit Satz statt Knopf im Foto „erst nach dem Abschluss“.
- PWA/Offline: keine neuen Schriften, CDNs; Fehlerfall `failed` über `errorKey`. Sprachen: Texte brechen, keine festen Breiten.
- Desktop: Inhalt füllt die Spalte, Dialog zentriert, Absätze laufen einzeilig; sinnvoll.

Keine Befunde „hoch“ oder „mittel“.

Urteil: OK
