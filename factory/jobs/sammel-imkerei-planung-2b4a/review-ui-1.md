# UI-Review Runde 1

Geprüft: `git diff main...HEAD`, Browserbericht `.cache/browsercheck/20261103T212221Z` (80/80 grün, Exit 0, `report.json`/`report.md`), Screenshots unter `screenshots/`.

Betroffene Oberfläche: `day-form.tsx` (neu, zusammengeführt aus `planning.tsx`/`plan-next.tsx`), `plan-next.tsx`, `planning.tsx` (Knopf „Sammel-Durchsicht“, `fromDevice`), `lib/layout.ts` (Lageplan-Raster, `hive-layout.tsx` unverändert).

## Befunde

1. [niedrig] `web/imkerei/src/components/hive-layout.tsx` (unverändert) / `report.json` (mobile-hell, mobile-dunkel, mehrere Abläufe inkl. `sdk/nav`, `grundablauf`) – Ziele unter 48 px (Checkbox `input.accent-primary.size-5` 20×20 px, Skip-Link 32×24 px, „Stände“-Link 45×48 px) sind vorbestehende Treffer, die quer über unveränderte Abläufe erscheinen (auch `sdk/nav`, `imkerei/grundablauf`). Keine Regression dieser Runde, aber nicht in dieser Runde behoben → separat nachziehen, nicht Teil dieser Spec.
2. [niedrig] `report.json`, Flow `imkerei/planung`, `imkerei/sammel-offline`, `imkerei/verlauf` u. a. – axe meldet `color-contrast (ungeprüft)` als Hinweis (nicht automatisch messbar, z. B. SVG-Diagrammtext, Dialog-Text). Betrifft bestehende Komponenten, nicht die geänderten Dateien dieser Runde → keine Maßnahme nötig, nur zur Kenntnis.

Beide Punkte sind vorbestehende Hinweise (kein Fehler, Exit 0) und tauchen auch in von dieser Runde unberührten Abläufen auf; sie sind nicht durch `day-form.tsx`, `plan-next.tsx`, die Lageplan-Grenze oder die Vorbelegung verursacht.

## Bewertung der geänderten Oberfläche

- **Material 3 / Tokens:** `DayForm` nutzt ausschließlich `@vereinos/ui`-Komponenten (`Button`, `Input`, `Textarea`, `Field`), keine festen Farben, keine Inline-Styles; `cn()` für die layoutabhängige Button-Reihenfolge. `plan-next.tsx` und `planning.tsx` bauen kein eigenes Formular mehr, echte Wiederverwendung wie gefordert.
- **Knopf-Reihenfolge:** `layout="dialog"` → `[close, submit]` mit `justify-end` (Abbrechen zuerst, rechtsbündig, wie bisher in `planning.tsx`). `layout="card"` → `[submit, close]` linksbündig (Planen vor „Jetzt nicht“, wie bisher in `plan-next.tsx`). Entspricht Spec Punkt 2 und ist durch `day-form.test.tsx` abgedeckt.
- **Fokus/Tastatur:** Fokus auf der Überschrift nach dem Speichern bleibt in `plan-next.tsx` erhalten (`heading.current?.focus()`), unverändert. `aria-describedby` für den Offline-Grund bleibt am Submit-Button.
- **Responsiv:** `flex flex-wrap gap-2` für die Knöpfe, keine neuen festen Breiten; Browserbericht zeigt für `imkerei/planung`, `imkerei/planung-offline`, `imkerei/lageplan` auf 360 px (mobile-hell/-dunkel) keine Überlauf-Funde.
- **Lageplan-Raster (`lib/layout.ts`):** `MAX_CELLS = 400` baut `cells` bei großen Rastern direkt aus den belegten Plätzen (keine Schleife über bis zu 1000×1000), `gridRow`/`gridColumn` bleiben eindeutige Indizes der (ggf. kompakten) Achsen; `hive-layout.tsx` unverändert, das CSS-Raster bekommt weiterhin nur die realen Indizes. Browserbericht für `imkerei/lageplan` ist auf allen vier Kombinationen (Desktop/Mobil × Hell/Dunkel) fehlerfrei.
- **Hell/Dunkel:** Alle 20 Abläufe × 4 Projekte (Desktop/Mobil, Hell/Dunkel) im Bericht grün, keine kontrastspezifischen neuen Funde in den geänderten Komponenten.
- **PWA/CSP:** CSP unverändert restriktiv (`'self'` + lokaler Dev-Host), keine externen Schriften/CDNs in den geänderten Dateien.
- **Sprachen:** Keine neuen i18n-Schlüssel (spec-konform), bestehende Strings laufen weiter über `t(...)`; Browserbericht deckt de/en ab, kein Layoutbruch gemeldet.

Urteil: OK
