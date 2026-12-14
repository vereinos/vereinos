# UI-Review Runde 1

Geprüft wurde ausschließlich `git -C WT diff main...HEAD -- web/` (gemäß Hinweis zu Teil 1a).

Die Änderungen betreffen nur:
- `web/app/src/lib/admin.ts` – Ergänzung von `core.departments.write` in der Liste der Admin-Rechte
- `web/app/src/lib/roles.ts` – dieselbe Ergänzung in `CORE_RIGHTS`
- `web/app/src/locales/de.json` / `en.json` – Übersetzungstexte für das neue Recht
- `web/app/src/test/render.tsx` – Test-Helper `RIGHTS_ADMIN` um das neue Recht ergänzt

Es werden keine HTML-Strukturen, Komponenten, Styles oder Layouts geändert. Es handelt sich um reine Rechte-/Übersetzungsdaten ohne eigene Oberflächenwirkung.

## Befunde

Keine. Nicht betroffen (keine Oberflächenänderung in diesem Diff).

Urteil: OK
