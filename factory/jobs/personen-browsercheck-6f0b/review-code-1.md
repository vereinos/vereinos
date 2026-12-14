# Code-Review Runde 1
Prüfungen: ./scripts/check – grün

## Befunde
1. [niedrig] web/app/src/pages/admin-departments.tsx:80 – Zwischen `listRoles` und `scopedOfRole` bleibt ein Zeitfenster; das 404-Abfangen bleibt deshalb zu Recht (im Kommentar/Build erwähnt). Die Abfrage ist durch `showLeads` (roles.read + accounts.read) abgesichert, kein 403-Risiko. → keine Änderung nötig.
2. [niedrig] web/app/src/pages/admin-departments.tsx:79 – Ein Request mehr pro Laden der Seite (Rollenliste, klein, nicht in Schleife); dafür kein 404 in der Konsole. Vertretbar. → keine Änderung.
3. [niedrig] web/e2e/flows/core/person-einrichten.spec.ts, abkuerzungen.spec.ts – Mitgliedsnummer per `fill('')` leeren ist ein Workaround für die Kopplung der Projekte auf einem Kern; nachvollziehbar kommentiert. → ok.
4. [niedrig] Zeitbudget des Kernlaufs (600 s) reicht nicht mehr (Exit 2). Außerhalb dieses Auftrags, vom Builder als Entscheidung gemeldet. → eigener Job/Entscheidung, nicht hier blockierend.

Produktänderungen: `type="button"` an beiden Knöpfen von `DesktopOnlyNotice` behebt den Form-Submit im Assistenten korrekt; Tests in person-change und person-wizard prüfen Verhalten (bleibt auf Schritt 3, Dialog offen, keine Schreibzugriffe) und schlugen laut Build ohne Fix fehl. Die Rollenlisten-Vorabfrage ist durch den angepassten Test (kein `GET …/scoped` ohne Rolle) abgedeckt. E2E-Specs und gemeinsame Hilfen in core.ts (`withPasskey` mit Zähler-Sicherung auch im Fehlerfall, `exact: true`, `hasRole` über Liste) zeigen keine offensichtlichen Fehler oder Flakiness.

Urteil: OK
