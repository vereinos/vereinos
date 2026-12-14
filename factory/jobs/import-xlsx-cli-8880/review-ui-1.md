# UI-Review Runde 1

## Befunde
1. [niedrig] web/app/src/pages/admin-import.tsx:468 – Beim Wechsel auf eine XLSX-Datei verschwindet das Trennzeichen-Fieldset ersatzlos; der zuvor fokussierte Radio-Button (falls die Eingabe darauf lag) verliert damit kommentarlos den Fokus, es gibt keine Live-Region, die den Wegfall ankündigt → unkritisch, da der Nutzer gerade die Datei-Auswahl bedient hat und der nächste Tab-Stopp (Weiter/Später/Jetzt nicht) weiterhin erreichbar ist; keine Änderung nötig.
2. [niedrig] web/app/src/locales/de.json/en.json – Die neuen Fehlertexte `invalid_xlsx`/`xlsx_too_large` sind deutlich länger als die bisherigen CSV-Texte; bei 360 px und Finnisch/Deutsch mit noch längeren Übersetzungen könnte die Fehlermeldung mehrzeilig werden, was aber laut Browsercheck (360 px, grün) keine Scroll- oder Überlauf-Probleme verursacht.

## Prüfung
- Keine neuen Farbwerte, Inline-Styles oder Komponenten; es werden ausschließlich vorhandene Tokens/Klassen (`legendClass`, `optionClass`, `text-error`, `text-on-surface-variant`) und bestehende Material-3-Komponenten weiterverwendet.
- Responsiv: Browsercheck-Bericht (`.cache/browsercheck/20261109T152929Z/report.md`) zeigt core/import 44/44 grün für mobile-hell/-dunkel und desktop-hell/-dunkel; die Bedienelemente-Größen sind unverändert (gleiche Radios/Datei-Eingabe wie vorher), kein horizontales Scrollen gemeldet.
- Hell/Dunkel: keine neuen Farbwerte eingeführt, bestehende Tokens decken beide Themen ab; Bericht bestätigt beide Themen grün.
- Barrierefreiheit: `aria-describedby`/`aria-invalid` am Datei-Input unverändert übernommen; die Live-Region (`role="status"`, `data-import-file`) bleibt für die Dateiauswahl bestehen; das Ausblenden der Trennzeichen-Auswahl ist kein reiner Farbhinweis, sondern echtes Entfernen der Bedienelemente aus dem DOM (kein verstecktes, aber fokussierbares Element).
- PWA: keine externen Schriften/CDNs hinzugefügt; `accept`-Attribut rein clientseitig, kein Offline-Bezug.
- Sprachen: neue, längere Texte (de/en) im Rahmen der Vorlage; keine neuen festbreiten Container, die bei DE/FI/ZH/EL/BG umbrechen könnten – Layout bleibt flex/Spaltenanordnung wie zuvor.

Urteil: OK
