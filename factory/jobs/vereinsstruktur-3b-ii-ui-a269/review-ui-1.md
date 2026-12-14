# UI-Review Runde 1
## Befunde
1. [niedrig] web/app/src/components/transport-structure.tsx:139 – Kästchen und Schalter haben keinen sichtbaren Fokusring über Token-Klassen (nur Browser-Standard, `accent-primary`); Bedienelement 20 px, Trefferfläche aber durch Label `min-h-12` ≥ 48 px → bei Gelegenheit `focus-visible:outline-*` wie in member-groups.tsx ergänzen.
2. [niedrig] web/app/src/pages/admin-transport.tsx (Schalter „Abteilungen mitnehmen“) – `role="switch"` auf Checkbox mit Label und Hinweis (aria-describedby) ist korrekt; nur bei `busy` ist er nicht gesperrt, `run` fängt das aber ab → kein Handlungsbedarf.
3. [niedrig] web/app/src/components/transport-structure.tsx:101 – Nach der Übertragung (ohne `structure`) erscheinen Kästchen deaktiviert und leer; deaktivierter Zustand ist nur über Browser-Standard erkennbar → optional kurzer Hinweistext oder `opacity-38`.

Geprüft ohne Beanstandung: nur Token-Klassen, keine festen Farben/Inline-Styles; Komponente `transport-structure.tsx` wird von Seite und Terminal-Dialog gemeinsam genutzt; lange Schlüssel brechen über `wrap-anywhere`, 360 px ohne Seitenrolle zu erwarten; Warnbox in error-container/on-error-container (Kontrast in beiden Themen über Tokens), Warnung zusätzlich mit Icon und Text und per aria-describedby am Kästchen; Liste `ol` mit aria-labelledby; Kästchen-Label ≥ 48 px; Bestätigen-Button mit `aria-disabled` plus Hinweistext statt nur Farbe; alle Texte über i18n (de/en), keine externen Ressourcen; lange Texte (Finnisch) umbrechen, da Flex-Spalten ohne feste Breiten.
Urteil: OK
