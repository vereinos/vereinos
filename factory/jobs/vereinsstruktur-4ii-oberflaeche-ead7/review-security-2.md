# Security-Review Runde 2
## Befunde
Keine.

## Ohne Befund geprüft
- Kachel „Verwaltung“ (`core/internal/topbar/topbar.go`, `admin`): Sie zeigt nur den Weg. Jede Seite der Verwaltung und jede Kern-API prüft ihr Recht weiter selbst (Mitglieder lesen über `AuthorizeScope`, alles andere vereinsweit mit `HasRight`). Die Kachel gibt also keinen Zugriff.
- Fail-closed: Schlägt `Scope` fehl, fehlt `admin`, die Leiste antwortet trotzdem mit 200 (Test „scope fails“). Implementiert `Rights` kein `Scoper`, gibt es keine Kachel. Im Kern wird `c.roles` direkt übergeben, und die Zusicherung `var _ topbar.Scoper = c.roles` prüft das schon beim Übersetzen.
- `roles.Service.Scope`: liefert nur bei einer wirksamen Bereichszuweisung (`eligibleScoped`, also ohne Ausgetretene, Gesperrte und Gäste, mit Stichtag) eine nicht leere Menge. Die Abfrage ist parametrisiert. Gäste erreichen `admin()` gar nicht (`if !p.Guest`, `topbar.go:329`). `ScopedAdminRights` enthält nur `core.members.read`. Ein Test stellt sicher, dass jedes Recht darin ein bereichsfähiges Verwaltungsrecht ist und dass die Liste mit `SCOPED_ADMIN_RIGHTS` in der Oberfläche übereinstimmt.
- Preisgabe: In der Antwort steht nur `{"url": ".../verwaltung"}`. Rechte und Abteilungs-IDs bleiben im Kern (Test prüft auf `core.` und `d-fussball`, Vertrag `topbar.v1.json` wird validiert). Über die Modul-Origins (CORS) erfährt eine Moduloberfläche damit nur das, was das Feld schon vorher aussagte, nämlich „hat irgendein Verwaltungsrecht“. Welches Recht und welche Abteilung, erfährt sie nicht. Antwort weiter `no-store`, Anfrage nur mit eigener Sitzung, ohne Parameter für fremde Konten.
- Log: `WarnContext(... "err", err)` enthält nur den eingepackten SQL-Fehler, keine Konto- oder Abteilungs-IDs.
- `web/app/src/pages/home.tsx` (Hinweise): Mit bekannten Rechten ohne `core.accounts.read` gibt es keine Anfrage. Können die Rechte nicht geladen werden, fragt die Seite wie bisher, und der Kern antwortet mit 403. Durchgesetzt wird weiter im Kern, die Oberfläche spart nur eine Anfrage. Es entsteht kein Zugriffsgewinn. Fehlt das Recht, setzt `ask=false` die Liste auf leer zurück, es bleiben also keine alten Hinweise stehen.
- Übrige Änderungen (Texte in `account-roles.tsx`, `role-editor.tsx`, `role-scoped.tsx`, `members.tsx`, `role-edit.tsx`, Locales, E2E-Ablauf): Sie betreffen nur Anzeige und Hilfetexte und bringen keine neuen Endpunkte oder Schreibwege. Abteilungsnamen erscheinen nur aus der schon geladenen, rechtegeprüften Liste und werden von React escaped.
- Lieferkette: keine neue Abhängigkeit. Keine Migration und keine neue Datenart. `/vos/export` und `/vos/erase` sind nicht betroffen.
- `go test ./core/internal/topbar/ ./core/internal/access/` ist grün.

Urteil: OK
