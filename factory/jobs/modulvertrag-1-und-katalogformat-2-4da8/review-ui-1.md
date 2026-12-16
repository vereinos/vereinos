# UI-Review Runde 1

Geprüft: `TooNewList` in `module-catalog.tsx`, Anbindung in `admin-modules.tsx`, Texte de/en (nur am Code; kein Browsercheck in diesem Review). Nur Tokens und vorhandene Klassen, keine Inline-Styles oder festen Farben, keine neuen Bedienelemente, lange Texte und IDs brechen um (`wrap-anywhere`), Information steht als Text da (nicht nur Farbe), Texte über i18n, keine externen Quellen.

`build.md`: `./scripts/browsercheck --core` ist nicht gelaufen; Akzeptanzkriterium 8 verlangt ihn und ist damit noch offen.

## Befunde
1. [niedrig] web/app/src/components/module-catalog.tsx:111 – Sind alle nutzbaren Module installiert und gibt es `too_new`-Einträge, steht „Alle Module aus dem Katalog sind schon installiert.“ direkt über „… Braucht eine neuere Version von VereinOS.“; das widerspricht sich. → Den Leertext nur ohne `too_new` zeigen (oder neutraler formulieren).
2. [niedrig] web/app/src/components/module-catalog.tsx:146 – Die Liste folgt dem Herkunftsfilter nicht (bei gewähltem Anbieter erscheinen auch Zeilen anderer) und nennt den Anbieter nicht. → Nach `chosen` filtern; den Anbieter nur ergänzen, wenn die Spec den Zeilentext dafür öffnet.

Urteil: OK
