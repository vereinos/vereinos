# Code-Review Runde 1
Prüfungen: ./scripts/check – grün

## Befunde
Keine.

Geprüft: Diff `main...HEAD` vollständig gelesen (`types/records.ts`, `types/index.ts`, `lib/nav.ts`, `lib/permissions.ts`, `lib/api.ts`, `api/hooks.ts`, `pages/medicine-records.tsx`, `pages/keeper-profile.tsx`, `app.tsx`, `sw.test.ts`, `test/fake-server.ts`, `medicine-records.test.tsx`, `nav.test.ts`, `app-nav.test.tsx`, `modules/imkerei/README.md`).

- AK 1–9 sind jeweils durch einen eigenen Testfall abgedeckt (u. a. `recordYears`-Tabelle für AK 3/4, `without network`-Block für AK 8, `sw.test.ts`-Fall für AK 9). Die Tests prüfen beobachtbares Verhalten (Links, Formularwerte, gesendete Bodies, `localStorage`/IndexedDB-Inhalt), nicht Implementierungsdetails.
- Jahresberechnung (`recordYears`) ist korrekt in UTC, inklusive Silvester-Grenzfall (AK 4) und unterer Schranke 2000.
- Rechte- und Routenprüfung konsistent: `usePermissions().print` blendet Menü und beide Seiten aus; Server-`403` führt zu `ErrorView`/`ForbiddenPage`, kein Leak von Werten in Fehlertexten (durch Test belegt).
- Personenbezogene Daten: `useKeeperProfile` mit `gcTime: 0`, keine Warteschlange, kein Entwurf, durch Test `stored()` (IndexedDB + localStorage) nachgewiesen.
- `keeper-profile.tsx`-Validierung spiegelt serverseitige Regeln (Codepoints nach Trim, Steuerzeichen außer `\n` in der Anschrift) mit zod; Testfälle für 201/501/51 Zeichen und C0/C1/Tab vorhanden.
- Abweichungen von der Spec in `build.md` sind alle nachvollziehbar begründet; Abweichung 4 (Ausnahme „Behandlungsmittel“ beim 12-Zeichen-Labeltest) verweist korrekt auf einen bereits bestehenden Backlog-Eintrag (`factory/backlog.md` Zeile 306).
- Modulgrenzen eingehalten: nur `/api/...` des eigenen Moduls, keine Kern-Pakete, keine neue Abhängigkeit.
- README-Update vollständig (Überblick-Satz 2d-iii, Menü-Abschnitt, Tabelle, Übergangssatz bei Druckansicht ersetzt).

Urteil: OK
