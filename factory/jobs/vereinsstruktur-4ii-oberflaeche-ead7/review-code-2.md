# Code-Review Runde 2
Prüfungen: ./scripts/check – grün laut build.md (nicht erneut ausgeführt). Selbst ausgeführt: `go test -count=1 ./core/internal/topbar/ ./core/internal/access/ ./core/cmd/vos-core/` grün; vitest (web/app) für roles/members/home mit --testTimeout=60000: 10 Dateien, 248 Tests grün. Geprüft: Merge d22fcb8 (konfliktfrei, nur Main-Inhalte) und b09f997.

## Befunde
1. [niedrig] core/internal/topbar/topbar.go:426 – `admin()` fragt für jedes Konto ohne Verwaltungsrecht pro Topbar-Antwort noch einmal `Scope` ab. Das ruft intern `HasRight` erneut auf und danach eine rekursive SQL-Abfrage. Betroffen sind alle normalen Mitglieder bei jedem Seitenaufruf mit Leiste. → Kein Handlungsbedarf, solange die Abfrage klein bleibt (indizierte Tabelle, eine Zeile je Konto). Bei Lastproblemen den Scope je Konto kurz zwischenspeichern.
2. [niedrig] core/cmd/vos-core/main.go:1083 – `var _ topbar.Scoper = c.roles` steht in der Funktion und wird bei `Rights: c.roles` wirksam, weil beide dasselbe Objekt sind. Das stimmt heute. → Optional: Zusicherung neben `Scoper` oder in `roles` ablegen, damit sie nicht an der Verdrahtung hängt.

Geprüft, ohne Befund:
- Korrektheit: `ScopedAdminRights` ist die Teilmenge von `AdminRights` und `Scopable`. `TestAdminRightsMatchWebUI` gleicht jetzt auch `SCOPED_ADMIN_RIGHTS` aus admin.ts ab, tabellengetrieben mit Fehler bei fehlendem Namen. `Scope`-Fehler ergeben keine Kachel, die Antwort bleibt 200, das Log enthält keine IDs. `TestAdminEntryScoped` deckt Bereich, nur Schreibrecht im Bereich, kein Bereich, Vereinsrecht, `Scope`-Fehler und Rights ohne `Scoper` ab, prüft auf Leaks von Rechten und Abteilungs-IDs und validiert den Vertrag.
- Sicherheit: Die Kachel ist reine Anzeige (ein Bit wie bisher). Die Seiten prüfen weiter selbst.
- `scopeRuleText` nutzt `rightShortKey` und damit dieselben Namen wie der Editor. de und en haben `scopeRule`, `writeLater` und `scope.more`.
- `shortList` in members.tsx: bis 4 Namen alle, ab 5 drei plus „N weitere“, nie „1 weitere“. Test mit 4 und 5 Abteilungen vorhanden.
- home.tsx: `Notices` fragt nur bei `core.accounts.read` oder bei Fehlerzustand der Rechte. Während des Ladens (`loading`) fragt es nicht, danach folgt `ask`. Das ist korrekt und das Effect-Abhängigkeitsarray stimmt. `home.test.tsx` deckt das ab.
- Kein toter Code, keine neue Abhängigkeit.

Urteil: OK
