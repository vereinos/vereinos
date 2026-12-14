# Code-Review Runde 1
Prüfungen: ./scripts/check – grün
## Befunde
1. [niedrig] core/internal/members/scope.go (Kommentar zu `changeable`) – Der Satz bricht nach „club-wide always. With a scope the member must be“ unregelmäßig um (Rest des Umbruchs vom Umbenennen) → Kommentar neu umbrechen.
2. [niedrig] web/app/src/pages/member-new.tsx – Ist ein Konto im Bereich, aber `listDepartments` schlägt fehl oder liefert nichts aus dem Schreibbereich, steht ein Pflichtfeld ohne Auswahl und das Speichern bleibt gesperrt (Feldfehler „required“). Das ist sicher, aber ohne Erklärung → optional einen Hinweis „Keine Abteilung verfügbar“ zeigen.
3. [niedrig] core/internal/members/scope.go `AddressFromScope` – Blättert bei jedem Aufruf durch alle `member.*`-Einträge des Mitglieds, bis `email` gefunden ist. Bei Einladungsdialog-Nutzung (selten, ein Mitglied) vertretbar und durch Frist begrenzt; kein Handlungsbedarf.
## Bewertung
- Akzeptanzkriterien 1–12 sind durch Go-Tests (Handler-Ebene, `scoped_ui_wiring_test.go`, `scope_test.go`, `invitemail_test.go`) und vitest (`members-scoped-write.test.tsx` inkl. Anfrage-Liste, Dialog-, Zugehörigkeits- und Rollentests) abgedeckt; Browserprüfungen laut build.md grün. Die Abweichung im e2e (gespielte Antworten für Anlegen/Ändern und `editable:false`) ist begründet und durch Go-Tests ersetzt.
- `editable` und das 403 nennen keinen Grund; `address_from_scope` enthält weder Adresse noch Akteur; Zugriff auf Audit nur über `audit.Log.List`; `CreateSelf` und Import tragen keine Markierung. Fehlerpfade (Callback-Fehler → 500, ältere Kerne ohne Feld) behandelt.
- Einfachheit: `mayChange` und `Editable` teilen `changeable`; keine neue Abhängigkeit.
Urteil: OK
