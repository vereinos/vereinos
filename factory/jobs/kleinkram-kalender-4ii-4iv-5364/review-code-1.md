# Code-Review Runde 1
Prüfungen: ./scripts/check – grün
## Befunde
1. [niedrig] web/app/src/components/department-dialogs.tsx:ChoiceList – Abweichung von der Spec (Hinweis außerhalb des `<label>`): Der Hinweis bleibt im Label, der Name kommt per `aria-labelledby`. Das ist in build.md begründet (Zielgröße 48 px bei 360 px) und erfüllt den Zweck (Name ohne Hinweis, Beschreibung über `aria-describedby`) → so lassen.
2. [niedrig] AK 3: `toHaveAccessibleDescription` fehlt (jest-dom nicht im Projekt, keine neue Abhängigkeit). Der Test prüft Name und Beschreibung direkt am DOM → akzeptiert.
3. [niedrig] core/internal/calendar/manage_test.go – AK 2 (eine SQL-Anweisung) ist nur strukturell erfüllt (`CoreEventByID` ruft nur `s.query`), kein Zähltest → akzeptabel, der Code ist eindeutig.
4. [niedrig] core/internal/topbar/topbar.go (Options.AdminURL-Kommentar) – Zeilenumbruch mitten im Satz wirkt zufällig → neu umbrechen.
5. [niedrig] core/internal/topbar/topbar.go:scopedTile – Gleichzeitige Anfragen desselben Kontos mit leerem Eintrag fragen beide `Scope`. Nur Anzeige, begrenzt → kein Handlungsbedarf.

Geprüft ohne Befund: `editable` nur mit `core.accounts.read` bei Zielgruppe Konto (Recht höchstens einmal je Anfrage, nur bei solchem Termin); `To` landet nicht in `eventJSON` (Test vorhanden); Speicher begrenzt auf 1000 (abgelaufene zuerst, sonst leeren); Fehler werden nicht gespeichert; `access.Scoper` mit Zusicherung in `roles`; `member-new` zeigt den Hinweis nicht beim Laden; Doku und Locales (de/en) angepasst.
Urteil: OK
