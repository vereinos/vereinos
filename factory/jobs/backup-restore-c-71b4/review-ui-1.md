# UI-Review Runde 1
## Befunde
Geprüft per Diff und Code, ohne Browser. Alle Änderungen nutzen die vorhandene Komponente `HelpLink` (Token-Klassen, Mindesthöhe 48 px, sichtbarer Fokusring, Hinweis „neuer Tab“ für Screenreader, Icon `aria-hidden`). Es gibt keine festen Farben und keine Inline-Styles. Alle Texte laufen über i18n (de und en). Die Hilfeseite `docs/hilfe/de/backup-wiederherstellen.md` hat die Anker `#identitaet` und `#probleme`. `HELP_PAGES` enthält die neue Seite.
1. [niedrig] web/app/src/components/backup-restore-section.tsx:~185 – Der Link steht direkt unter dem Beschreibungstext. Das ist unkritisch, weil `HelpLink` als eigener Absatz umbricht, auch bei langen Übersetzungen (Finnisch). → Kein Handlungsbedarf.
2. [niedrig] web/app/src/locales/de.json, en.json (`replaceText`) – Der Text ist länger geworden. Er steht in einem Fließtext, der umbricht, also gibt es kein Layoutrisiko. → Kein Handlungsbedarf.
3. [niedrig] Fehlerlinks `schema_too_new` und `other_installation` zeigen jetzt beide auf `#probleme`. Das ist inhaltlich gewollt und mit dem Test abgedeckt. Das Linklabel ("schemaHelp" bzw. "otherHelp") bleibt unterscheidbar. → Kein Handlungsbedarf.
Urteil: OK
