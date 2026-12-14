# Code-Review Runde 1
Prüfungen: ./scripts/check – grün (gofmt, vet, alle Go-Tests inkl. `roles`, `store`, `cmd/vos-core`; `web` übersprungen, da im Worktree kein `node_modules` – unverändert, da `web/` nicht angefasst wurde)

## Befunde
Keine.

## Anmerkungen (ohne Einfluss auf das Urteil)
- Die Prüfreihenfolge in `assign` (Format → Rolle → Rechteausweitung → Konto) entspricht genau Spec-Punkt 2 und ist durch `TestEscalationRules`/`TestAPIErrors` ("no account, escalate to admin" etc.) abgedeckt, sodass ein Akteur ohne Zuweisungsrecht nicht erfährt, welche Konten existieren (AK 2).
- `keepAnAdmin(ctx, tx, principalID)` bildet beide Regeln aus der Spec sauber ab ((a) Konto und <2 Konten, (b) <2 Zuweisungen insgesamt) und ist mit `TestLastAdminCountsAccounts` tabellengetrieben für alle sieben Fälle × zwei Aufrufer (`UnassignAs`, `RemovePrincipal`) getestet (AK 4, 5).
- Die vier neuen Trigger in `0007_role_accounts.sql` sind je mit Warum-Kommentar versehen (Konvention aus 0004/`store/doc.go`), rein additiv, und `TestMigration0007RoleAccounts` deckt INSERT, INSERT OR REPLACE, REPLACE, INSERT OR IGNORE, Upsert, die beiden DELETE-Fälle (letztes Admin-Konto trotz Altbestand, letzte Zuweisung überhaupt), `DELETE FROM accounts` mit/ohne Zuweisungen sowie `UPDATE … SET id` (auch `OR REPLACE`) ab (AK 6). `TestMigration0007RoleAccounts/orphans kept` bestätigt AK 7 (Migration von 0006 mit Altbestand, verwaiste Zeilen bleiben).
- `isAccount` nutzt das bestehende `querier`-Interface (wie `getRole`, `listRoles`, `principalsOf`) – keine neue Abstraktion. Kein Import von `auth`, nur die Spalte `accounts.id` wird gelesen (Paketkommentar, `docs/rollen.md` „Technik“).
- `roles/http.go` und `cmd/vos-core/main.go` sind unverändert, wie im Umfang vorgesehen; `assign` liefert `ValidationError`, die `fail` in `http.go` bereits generisch auf `400 invalid` mit `fields` abbildet (AK 1, 3).
- Testhelfer `orphan()`/`addOrphanAdmin` erzeugen Altbestand nur, indem sie den Trigger innerhalb derselben Transaktion kurz entfernen und sofort wieder anlegen; Produktionscode ist unberührt, keine dauerhafte Schwächung der Datenbank.
- Keine neue Abhängigkeit, keine Endlosschleifen/Polling, keine unbegrenzten Ressourcen; alle Prüfungen laufen in der ohnehin vorhandenen Transaktion, kein zusätzlicher Query-Overhead außerhalb bestehender Muster.
- Dokumentation (`docs/rollen.md`, `docs/konfiguration.md`) ist konsistent zum Code angepasst: Fehlertabelle, Prüfreihenfolge, „Letzte Administration“, „Altbestand“, „Schutz“, „Technik“; alte Hinweise auf die Lücke aus #40 sind entfernt.

Worktree nach der Prüfung aufgeräumt (`.cache` von `./scripts/check` mit `chmod -R u+w` entfernt; `git status` zeigt keine offenen Änderungen).

Urteil: OK
