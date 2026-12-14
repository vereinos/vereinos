# UI-Review Runde 1

## Befunde
Keine.

Geprüft: `web/app/src/components/{destinations.ts,structure-tabs.tsx,group-dialogs.tsx,group-rule-editor.tsx,member-groups.tsx,member-picker.tsx}`, `web/app/src/pages/{admin-groups.tsx,admin-group.tsx,groups-wizard.tsx,members.tsx,admin-departments.tsx}`.

- **Material 3 / Tokens:** Keine Inline-Styles, keine festen Farbwerte (`#`, `rgb(`) gefunden. Durchgehend Tailwind-Klassen mit M3-Tokens (`bg-surface-container-low`, `text-on-surface-variant`, `rounded-medium` usw.) und vorhandene Komponenten (`Button`, `TextField`, `ActionMenu`, `ConfirmDialog` aus `department-dialogs.tsx`, `SelectField`). Dialoge und Fehlertexte folgen erkennbar dem Vorbild `department-dialogs.tsx`/`lib/departments.ts`.
- **Navigation „Struktur“:** `STRUCTURE_SECTIONS` in `destinations.ts` fasst Abteilungen/Gruppen zu einem Ziel zusammen, `StructureTabs` rendert die Reiter nur mit ≥2 erlaubten Abschnitten, mit `aria-current="page"`, `nav aria-label`, Mindesthöhe 48 px (`min-h-12`) und sichtbarem Fokusring. Die begründete Abweichung von der Spec (ein Ziel statt zwei, wegen der Sieben-Grenze der Navigation Rail) ist im `build.md` dokumentiert und wirkt UI-seitig stimmig.
- **Responsiv/48 px:** Buttons, Links und Listenelemente durchgängig mit `min-h-12`; `wrapButtonClass` sorgt für Umbruch bei 360 px; lange Namen/Übersetzungen über `wrap-anywhere`.
- **Barrierefreiheit:** Regel-Editor nutzt `fieldset`/`legend`, `label`/`htmlFor`, `aria-describedby` für Fehler- und Deaktivierungs-Begründungen, `aria-live="polite"` für die Vorschauzeile und Mitgliedersuche, Fokus-Rückführung bei Zeile hinzufügen/entfernen. Löschdialog nutzt den vorhandenen `ConfirmDialog` (Fokus auf „Abbrechen“ laut Spec/Vorbild). Checkbox/Select statt Eigenbau, daher Tastatur- und Screenreader-tauglich.
- **Datenschutz-UI-Aspekt:** Gruppenname kommt laut Code-Kommentar nicht in die URL (Name per Router-State), `PageHeading` der Detailseite setzt „Gruppe“ statt Gruppenname als Dokumenttitel – passt zur Spec-Vorgabe zu Art. 9.
- **i18n/PWA:** Alle sichtbaren Texte über `t(...)`, keine externen Schriften/CDNs in den geänderten Dateien. `build.md` vermerkt `i18ncheck` und `no-fixed-colors.test.ts` grün sowie `browsercheck --core` grün (360 px/Desktop, hell/dunkel, CSP, Konsole, axe) für `core/gruppen`.

Keine Befunde mit Schweregrad hoch oder mittel.

Urteil: OK
