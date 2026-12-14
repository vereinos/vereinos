# UI-Review Runde 1

## Befunde
Die Änderung betrifft ausschließlich i18n-Infrastruktur (`web/ui/src/lib/languages.ts`, `src/i18n.ts` in `web/app`/`chat`/`imkerei`/`topbar`, `scripts/i18ncheck`, Tests) sowie Platzhalter-Lokalisierungsdateien (`{}` für 23 Sprachen). Es gibt keine neuen oder geänderten HTML-Templates, CSS-Dateien oder React-/Web-Komponenten. Die sichtbaren deutschen und englischen Texte bleiben inhaltlich unverändert – nur die Platzhalter-Syntax wechselt von `{x}` zu `{{x}}` (Topbar), ohne Auswirkung auf Layout oder Darstellung. Echte Übersetzungen für die 23 weiteren Sprachen sind noch nicht enthalten (nur `{}`), daher entstehen aktuell keine Lauftext-/Breiten-Risiken durch lange Übersetzungen oder andere Schriftsysteme.

Die im Diff sichtbare Rückfalllogik der Topbar (`translate`/`plural`) rendert Text weiterhin nur über `fill`/String-Ersetzung, keine Nutzung von `innerHTML`; das deckt sich mit der Spec-Vorgabe „nie über innerHTML“. Service-Worker-Vorab-Cache für Imkerei war laut Build-Bericht bereits vollständig und brauchte keine Anpassung.

Nicht betroffen.

Urteil: OK
