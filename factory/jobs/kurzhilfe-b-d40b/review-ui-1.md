# UI-Review Runde 1
## Befunde
1. [niedrig] web/app/src/pages/security.tsx:283 – `opacity-38` dämpft bei fokussiertem, gesperrtem Knopf auch den Fokusring (outline gehört zum Element), der Ring kann unter 3:1 fallen. Gleiches Muster steht schon in member-form.tsx → bei Gelegenheit `focus-visible:` mit voller Deckkraft lösen (z. B. Gesperrt-Stil nur auf Inhalt) oder als bekanntes Muster akzeptieren.
2. [niedrig] web/app/src/pages/security.tsx:283 – Gesperrt-Optik ist nur Deckkraft (Token `opacity-38`, gleich wie natives `disabled` im Button). Die Information steckt zusätzlich im sichtbaren Grundtext darunter und in `aria-describedby`/`aria-disabled`, also nicht nur über Optik. Kein Handlungsbedarf.

## Geprüft (ohne Befund)
- Hint-Hüllen: `Tooltip` klont das Kind (`cloneElement`), kein Zusatz-Wrapper. Das Kurzhilfe-Element ist ein `hidden`-Geschwister (display:none, im Top-Layer als `popover` beim Öffnen). Dadurch keine Layout-Verschiebung in `flex gap-2`-Reihen, kein neuer Fokusstopp (nichts Fokussierbares in der Kurzhilfe).
- Tastatur: Öffnen bei `:focus-visible`, Esc schließt; E2E prüft Shift+Tab auf „Überall abmelden“ samt `toHaveAccessibleDescription` und Esc.
- Touch: Kurzhilfe nur bei Maus/Stift, auf Touch bleibt der Knopf mit sichtbarem Text bedienbar; keine Information nur in der Kurzhilfe (Knöpfe mit Text, Dialoge für Folgen).
- aria-describedby: Im Modus `description` wird die ID an ein vorhandenes `aria-describedby` angehängt (Abteilungs-/Gruppenname, Tests vorhanden). Im Modus `label` (gesperrter Passkey-Knopf) ist die Kurzhilfe `aria-hidden` und ohne Verweis; der Grund erreicht den Screenreader einmal über `aria-describedby="last-passkey-reason"`. Kein doppeltes Vorlesen.
- Gesperrter Passkey-Knopf: `disabled` ersetzt durch `aria-disabled`, fokussierbar, `onClick` tut bei `last` nichts (Test: kein Dialog, kein DELETE). Grund sichtbar im Text darunter und per Hover/Fokus als Kurzhilfe erreichbar. Optik über Token (`opacity-38`, kein fester Wert).
- Keine festen Farben, keine Inline-Styles im Diff; Texte über i18n (de + en); Kurzhilfebreite begrenzt `min(20rem, 100vw-1rem)` und bricht um, damit auch bei Finnisch und CJK ohne Überlauf.
- PWA: keine externen Ressourcen, keine neue Abhängigkeit.
- Knopfgrößen unverändert (Hüllen ändern keine Maße).

Urteil: OK
