# UI-Review Runde 1
Geprüft: member-erase-section.tsx, data-export-panel.tsx, data-export.ts, Rechte-Texte (module-dialogs.tsx, module-update-dialog.tsx), de.json/en.json. Die Änderung ist rein inhaltlich: keine neuen Farben, Inline-Styles oder Komponenten. Bedienelemente, Fokus (Abbrechen fokussiert) und Rollen bleiben unverändert.

## Befunde
1. [niedrig] web/app/src/components/module-dialogs.tsx:255 und module-update-dialog.tsx:326 – Die Rechte-Listeneinträge (`<li>`) haben kein `wrap-anywhere`, die neuen Texte sind aber lang (core_memberships_read, core_register_read). Bei 360 px und langen Wörtern (Finnisch) könnte ein Wort überlaufen. Normaler Umbruch an Leerzeichen funktioniert; nur sehr lange Einzelwörter sind betroffen → `className="wrap-anywhere"` am `<li>`.
2. [niedrig] web/app/src/components/data-export-panel.tsx:199 – Der Mitglieds-Teil wird nur über den Text „(Daten zum Mitglied)“ unterschieden, nicht über Farbe. Das ist barrierefrei. Der Schlüssel `module/member` ist eindeutig. Kein Handlungsbedarf.
3. [niedrig] de/en.json – Die neuen Texte sind über i18n in de und en vorhanden. Die Pflicht-Parität ist erfüllt. `wrap-anywhere` ist in der Lösch- und Export-Liste bereits gesetzt.

PWA und offline: nicht berührt, keine externen Ressourcen. Hell/Dunkel: unverändert, nur Token-Klassen.
Urteil: OK
