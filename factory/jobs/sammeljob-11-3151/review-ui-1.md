# UI-Review Runde 1
Geprüft: Diff main...HEAD gegen spec.md und build.md (Oberflächen-Teil: role-origins, admin-group, groups-wizard, reach-confirm-dialog, role-groups, Locales de/en). Statisch gelesen, kein Browserlauf durch den Reviewer; build.md nennt browsercheck-Läufe mit Exit 0.

Bestätigt:
- Bestätigungsdialog: Rechte kommen aus der 409-Antwort (`rightsToConfirm`), `isSensitiveRight` ist weg, neue Reichweite zeigt die Rechte der letzten Antwort, Abbrechen hat den Anfangsfokus, `alertdialog`, Warnung mit Icon plus Text (nicht nur Farbe), Farben nur über Tokens (`bg-error-container`).
- „über Gruppe X“: ein i18n-Satz `roles.origins.viaGroup` mit `<a>` per `<Trans>` in de und en, Link bleibt ein echter Router-Link, `viaGroupPrefix` entfernt.
- Gruppenseite: unbekannte Rolle als „Unbekannte Rolle“ (de/en vorhanden) ohne Link; Retry mit `type="button"`, Zielgröße über bestehende Button-/`wrapButtonClass`-Klassen; Zeilen `min-h-12`.
- Wörter verbinden/trennen in de und en einheitlich.
- Keine festen Farben, keine Inline-Styles, keine externen Ressourcen.

## Befunde
1. [niedrig] web/app/src/pages/admin-group.tsx (Zweig `name === undefined`) – der Text „Unbekannte Rolle“ hat nicht die Klasse `wrap-anywhere` wie der Link-Zweig → bei langen Übersetzungen auf 360 px ergänzen (Text ist kurz, daher kein Layoutbruch zu erwarten).
2. [niedrig] web/app/src/components/reach-confirm-dialog.tsx – die Rechteliste ist ein Fließtext mit Komma; bei vielen Rechten schwer lesbar → optional als Liste. Nicht Teil der Spec.
3. [niedrig] Die Unbekannte-Rolle-Zeile ist nicht fokussierbar und trägt `data-group-role` ohne Rolle; für Screenreader reicht der Text, kein Handlungsbedarf.

Urteil: OK
