# Code-Review Runde 1
Prüfungen: ./scripts/check – grün (`# fail 0`, `# skipped 0`, all checks passed)

## Befunde
1. [niedrig] modules/spenden/README.md:3 – Der Kopf nennt weiter „Stand: S4b-iii“, obwohl S5-i bis S5-iii dazugekommen sind. Das war schon vorher so und gehört nicht zu diesem Job. → Bei Gelegenheit nachziehen.
2. [niedrig] web/e2e/flows/spenden/mine.spec.ts:~85 – Das Raster-Dialogelement wird nach dem Klick auf den Eintrag mit `toBeHidden` geprüft. Das gilt nur, wenn der Kern das Raster bei Navigation schließt. Der Builder meldet 44/44 grün, es ist also bisher stabil. → Keine Änderung nötig; bei Flackern die Zeile entfernen.

Geprüft, ohne Befund:
- Routing app.tsx, alle Kombinationen:
  - Ohne Recht, mit self: `/mine` zeigt die Seite, jeder andere Pfad leitet auf `/mine`. Das ist keine Schleife, weil `/mine` vorher greift.
  - Ohne Recht, ohne self: `/mine` zeigt den Leerzustand, jeder andere Pfad zeigt „Kein Zugriff“. Es gibt keine Umleitung.
  - Mit Recht: `/mine` ist für alle erreichbar, das Menü bleibt an `needs: 'self'` gebunden. Der Rest verhält sich wie bisher.
  - `GET /api/my` wird ohne Recht nur auf `/mine` aufgerufen.
  - Der Fall, in dem der Kern `self` nicht sagen kann, ergibt `503` und die ErrorView, wie bisher.
- Tests: mine.test.tsx deckt AK 3 ab (`/mine` und `/` ohne Recht und ohne self, mit Recht ohne self, Menü ohne Eintrag). Die Prüfung mit `toEqual` auf die Menüeinträge ist verhaltensnah. selfservice.test.ts deckt AK 2 ab, Name, Pfad und Route sind gekoppelt.
- Browserablauf: Ida ist durch die Nummer und den Betrag je Projekt isoliert, die neuen Schritte lesen nur. Auf die gemeinsame Datenbank wirkt sich der Schritt nicht aus. Die Prüfung auf `aria-current` entspricht der Kernregel.
- `ERR_CONTENT_LENGTH_MISMATCH` bei `POST /api/receipts/print`: Im Diff gibt es keine Ursache, denn weder Go-Code noch der Ablauf spenden/bestaetigung wurden geändert. Das ist kein Befund.
- Manifest: Version 2026.11.14, `self_service` genau wie in der Spec, Berechtigungen und Rechte unverändert.
- Paketierung: `spenden` steht nicht in `unreleased-modules` (seit b8963704) und hat keinen Eintrag in `module-images.json`. Der Versionssprung ohne Pin ist korrekt, weil das Release das Image und den Pin erst erzeugt. `check` ist grün, also auch die packaging-Tests.
- README/Hilfe: Beide Hilfe-Seiten haben genau 60 Zeilen. Der ersetzte Absatz „Für die Kasse“ behält seine Aussagen (kein Recht im Modul nötig, Erkennung am Konto) und ergänzt „Für mich“, Version und Zustimmung. Es geht kein Inhalt verloren. Der README-Abschnitt und der Release-Satz stimmen wörtlich mit `build.md` überein.

Urteil: OK
