# UI-Review Runde 1

## Befunde
Der Diff betrifft die Oberfläche nur in `web/app/src/lib/admin.ts`, `web/app/src/lib/roles.ts`, den Locales (`de.json`, `en.json`) sowie zugehörigen Testdaten (`test/render.tsx`, `test/roles.ts`, `pages/role-edit.test.tsx`). Es werden ausschließlich zwei neue Rechte (`core.groups.read`, `core.groups.write`) in bestehende Listen und Übersetzungstabellen eingetragen; die Rollen-Seite selbst (Komponenten, Markup, Styles) wird nicht verändert – sie rendert die Rechte bereits generisch aus dem Katalog.

- Keine neuen oder geänderten Komponenten, kein CSS, keine Inline-Styles, keine neuen Farbwerte → Material-3-Tokens nicht betroffen.
- Keine Änderung an Layout/Breakpoints/Bedienelementgrößen → Responsiv-Verhalten unverändert.
- Keine Änderung an Theming/Kontrast-relevantem Markup.
- Keine Änderung an Fokus, ARIA-Rollen oder Tastaturbedienung; die bestehenden Tests (`role-edit.test.tsx`) prüfen weiterhin `aria-expanded`/`aria-controls` und Live-Ankündigungen, jetzt mit „20 von 20“ statt „18“.
- Keine externen Schriften/CDNs eingeführt.
- Die neuen deutschen und englischen Texte (`core_groups_read`, `core_groups_write`, Kurzformen „Gruppen ansehen“/„Gruppen verwalten“) sind in Länge und Stil vergleichbar mit den bestehenden Rechte-Beschreibungen (z. B. `core_departments_write`, `core_guests_invite`); die Liste der Rechte ist bereits auf beliebige Anzahl/Länge ausgelegt (scrollbare, umbrechende Zeilen), ein Layoutbruch durch zwei zusätzliche Einträge ist nicht zu erwarten. Finnische/chinesische/griechische/bulgarische Übersetzungen sind hier nicht Teil des Diffs (nur de/en als Quelle, wie vorgesehen) und werden entsprechend `i18ncheck` separat abgedeckt.
- Die Gruppen-Seiten selbst (Liste, Regel-Editor, Mitgliederseite) sind laut Spec/Build explizit „Nicht im Umfang“ dieses Jobs (2a) und folgen in 2b – hier zu Recht nicht geprüft.

Keine Befunde mit „hoch“ oder „mittel“.

Urteil: OK
