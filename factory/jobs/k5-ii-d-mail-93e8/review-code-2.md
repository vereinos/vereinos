# Code-Review Runde 2
Prüfungen: ./scripts/check – grün
## Befunde
1. [niedrig] web/app/src/pages/admin-broadcast.tsx (`mandatoryUnavailable`) – Der Name sagt „nicht verfügbar“, die Variable heißt aber nur „Person hat das Recht irgendwo“; erst mit `reach === 'none'` wird daraus der Hinweis. Funktioniert, nur der Name führt in die Irre → optional `holdsMandatoryRight` o. ä.

Geprüft ohne Befund:
- `ComposeMandatory(lang, club, kind, …)`: Fuß hängt an der Zielart (`TargetDepartment`), `NoClub` wird angehängt; einziger Aufrufer ist der Worker, `r.kind` ist vorhanden. Schlüssel in Kern-de/en vorhanden, Tabellentest deckt club/group/department je mit/ohne Verein und de/en ab. Golden-Test unverändert, weil Ziel `club`.
- Vorschau-Fuß in der Oberfläche folgt derselben Regel wie der Kern. Bestätigung nennt die Abteilung (`textMandatory_*` de/en).
- Hinweis `mandatory.unavailable` nur bei `mandatory: "none"` und vorhandenem Recht; der Kern entscheidet weiter allein, keine Sicherheitswirkung. Text de/en da.
- `invitemail`: nur Kommentar geändert, Aussage stimmt (`finish` idempotent).
- Gesamtstand gegen main: Befunde aus Runde 1 (fail-closed, Ablauf, can_set/can_withdraw, Migration 0051, Rechteregel, Doku/Hilfe) unverändert in Ordnung; keine neue Abhängigkeit, kein toter Code.
Urteil: OK
