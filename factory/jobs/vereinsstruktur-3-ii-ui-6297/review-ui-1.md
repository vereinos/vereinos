# UI-Review Runde 1
Geprüft: Diff main...HEAD (Code gelesen, nicht im Browser ausgeführt), Bericht des Builders: browsercheck --core 112/112 grün, axe ohne Verstöße.

Befunde
1. [niedrig] web/app/src/components/role-origins.tsx:~160 – „über Gruppe“ (`viaGroupPrefix`) und Gruppenname stehen als getrennte Teile im Satz; in Sprachen mit anderer Wortstellung (Finnisch: „ryhmän X kautta“) lässt sich das nicht richtig übersetzen → Satz mit `<Trans>` oder Platzhalter `{{group}}` und Link als Komponente.
2. [niedrig] web/app/src/pages/admin-group.tsx (GroupRolesSection) – Unbekannte Rolle zeigt die rohe ID (`names.get(id) ?? id`) → neutralen Text „Unbekannte Rolle“ aus i18n nutzen, analog `roles.groups.unknownGroup`.
3. [niedrig] web/app/src/pages/admin-group.tsx (Retry-Button in GroupRolesSection) – `type="button"` fehlt; heute ohne Folgen, da kein Formular → zur Sicherheit ergänzen.

Positiv: Alle Farben über Tokens (`bg-error-container`/`text-on-error-container`, `surface-container-low`, `outline-variant`), keine Inline-Styles oder festen Werte. Warnung nicht nur über Farbe (Icon `TriangleAlert`, Text, `alertdialog`, `aria-live`, Fokus auf „Abbrechen“). Ziele `min-h-12`, `wrapButtonClass` und `wrap-anywhere` für lange Wörter (Deutsch/Finnisch/Chinesisch). Aufklapper mit `aria-expanded`/`aria-controls`, sichtbarer Fokus (`outline-3`), Labels an der Auswahl, Lade-, Fehler- und Leerzustände mit `role=status`/`alert`. Dialoge per Portal und `stopPropagation` richtig gelöst. Keine externen Ressourcen, Offline-Fehler mit Wiederholen-Knopf. Sperrhinweis am Handy über das vorhandene `useDesktopOnly`; Umbenennen bleibt frei. Bestehende Komponenten (Dialog, KindChip, HelpLink, ConfirmDialog) wiederverwendet.

Urteil: OK
