# Kern: Rollen nur an existierende Konten (Issue #40)

## Ziel
Die Rollen-API nimmt heute jede Kennung an, die zum Muster passt. Vergibt ein Admin `admin` an eine vertippte Kennung und entzieht sich dann selbst `admin`, hat kein Konto mehr `admin`; nur `vos-core recover` hilft dann noch. Danach lassen sich Rollen nur noch an existierende Konten vergeben, und die Prüfung auf die letzte Administration zählt nur echte Konten.

## Umfang
**Entscheidung: Prüfung über die Datenbank, nicht über ein Interface.** `roles_*` und `accounts` liegen in derselben SQLite-Datei (`core.db`). Dienst und Trigger prüfen in derselben Transaktion wie das Schreiben, also ohne Wettlauf zwischen Prüfen und Einfügen. Kein Go-Paket importiert ein anderes; `roles` hängt nur an der Spalte `accounts.id`, die laut Konvention in `store/doc.go` stabil bleibt (nur hinzufügen). Mit einem Interface würde außerhalb der Transaktion geprüft, und die Tests von `roles` bräuchten wegen des Triggers trotzdem Kontozeilen.

Annahme: Prinzipale in `role_assignments` sind Konto-IDs (UUID aus `auth`), kein Präfix `user/`. Module und `system` erhalten schon heute keine Rollen (docs/rollen.md). Die Regel gilt deshalb für **jede** neue Zuweisung. Das Format von `principalPattern` bleibt unverändert.

1. `core/internal/store/migrations/0007_role_accounts.sql` (nur hinzufügen, kein DROP):
   - `role_assignments_need_account` BEFORE INSERT ON role_assignments: Abbruch, wenn `NEW.principal_id` kein Konto ist. Der Trigger greift auch bei INSERT OR REPLACE und Upsert; UPDATE ist schon durch `role_assignments_no_update` gesperrt.
   - `role_assignments_keep_account_admin` BEFORE DELETE ON role_assignments: Abbruch, wenn `OLD` ein `admin` mit Konto ist und weniger als 2 Konten `admin` haben. Der alte Trigger `role_assignments_keep_admin` bleibt bestehen. REPLACE fügt dieselbe Zeile wieder ein und entfernt deshalb nichts.
   - `accounts_no_delete_with_roles` BEFORE DELETE ON accounts: Abbruch, solange das Konto Zuweisungen hat. Vorher muss `RemovePrincipal` laufen, damit jede Löschung im Prüfprotokoll steht. Eine Löschweitergabe gäbe es nur ohne Protokoll.
   - `accounts_id_fixed` BEFORE UPDATE OF id ON accounts (WHEN NEW.id IS NOT OLD.id): Abbruch, denn eine geänderte ID würde Zuweisungen verwaisen lassen. REPLACE INTO accounts löst keinen DELETE-Trigger aus, fügt aber dieselbe ID wieder ein und ist deshalb unkritisch. Das steht als Kommentar in der Migration.
   - Jede Datenart bzw. jeder Trigger bekommt einen Kommentar mit dem Warum, wie in 0004.
2. `core/internal/roles/roles.go`:
   - `assign` (für `Assign` und `AssignAs`): Prüft in der Transaktion, ob das Konto existiert (`SELECT EXISTS … FROM accounts`). Gibt es keins, kommt `&ValidationError{Fields: {"principal": CodeUnknownAccount}}` mit der neuen Konstante `CodeUnknownAccount = "unknown_account"`. Reihenfolge: Format (400) → Rolle (404) → Rechteausweitung (403) → Konto (400 `unknown_account`). Wer die Rolle nicht zuweisen darf, erfährt also nicht, welche Konten es gibt.
   - `keepAnAdmin(ctx, tx, principalID)`: `ErrLastAdmin`, wenn (a) `principalID` ein Konto ist und weniger als 2 Konten `admin` haben, oder (b) es insgesamt weniger als 2 `admin`-Zuweisungen gibt. (b) spiegelt den alten Trigger, damit nie ein roher Triggerfehler mit 500 durchkommt. Aufrufer: `UnassignAs`, `RemovePrincipal`.
   - `UnassignAs` und `RemovePrincipal` nehmen weiter jede formal gültige Kennung an. So lassen sich verwaiste Zuweisungen aus alten Datenbanken entfernen.
   - Paketkommentar anpassen.
3. `core/internal/roles/http.go` bleibt unverändert: `fail` bildet `ValidationError` schon generisch auf `400 invalid` mit `fields` ab.
4. Tests: tabellengetrieben in `roles_test.go`, `http_test.go` und `store/migrate_test.go`. Für Kontozeilen bekommen die roles-Tests einen kleinen Helfer per SQL-INSERT in `accounts`. Bestehende Tests, die Fantasie-Kennungen zuweisen, legen vorher Konten an.
5. Doku: In `docs/rollen.md` die Abschnitte „Personen“, „Letzte Administration“, die Fehlertabelle (`unknown_account`), die Reihenfolge der Prüfungen (Ausnahme Zuweisen) und „Schutz“ anpassen. Ebenso `docs/konfiguration.md` (Abschnitt „Zugang wiederherstellen“: `admin` nur bei einer Kennung ohne Konto gilt jetzt nur noch für Altbestände). Vorhandene Hinweise auf die Lücke aus #40 werden entfernt.
6. **Altbestand:** Die Migration löscht nichts, denn SQL kann keine Einträge ins Prüfprotokoll schreiben. Verwaiste Zuweisungen wirken nicht (Anmeldung liefert nur Konten), zählen nie für `last_admin`, erscheinen weiter in `GET …/principals` und lassen sich per `DELETE` entfernen.

## Nicht im Umfang
- `core/cmd/vos-core/main.go` wird nicht geändert. `adminMissing` zählt schon nur Konten, und die Hooks weisen erst nach dem Commit des Kontos zu.
- Konto-Löschung als Funktion, automatische Bereinigung verwaister Zuweisungen.
- Alles aus den Jobs `kern-mitglieder-audit-d957` (members, 0008) und `kern-aufraeumen-3634` (auth-Rate-Limit, `access.DenyAll`, webui).
- Oberfläche: Es gibt noch keine Rollen-Oberfläche in `web/`.

## Akzeptanzkriterien
1. `PUT /api/v1/roles/{id}/principals/{x}` mit formal gültiger Kennung ohne Konto ergibt `400` mit `error = invalid` und `fields.principal = "unknown_account"`. Es entsteht keine Zuweisung und kein Protokolleintrag. Mit Konto ergibt der Aufruf `204` wie bisher.
2. Ein Akteur ohne Recht auf die Rolle bekommt `403` und nicht `400`, auch bei einer Kennung ohne Konto (Test).
3. `Assign` (System) an eine Kennung ohne Konto schlägt mit `ValidationError` fehl. Ersteinrichtung und `recover` vergeben `admin` weiterhin (bestehende Tests in `core/cmd/vos-core` bleiben grün).
4. Szenario aus #40: Konto A hat `admin`, eine Kennung ohne Konto hat `admin` (Altbestand, per SQL eingefügt). Entzieht A sich selbst `admin`, kommt `409 last_admin`. Dasselbe gilt für `RemovePrincipal(A)`.
5. Zwei Konten mit `admin`: Eines darf `admin` verlieren. Eine verwaiste `admin`-Zuweisung lässt sich per `DELETE` entfernen, solange ein Konto `admin` behält.
6. Direkt per SQL (Migrationstest): INSERT, INSERT OR REPLACE und Upsert in `role_assignments` ohne Konto brechen ab. Ein DELETE der letzten `admin`-Zuweisung mit Konto bricht ab, auch wenn noch verwaiste `admin`-Zuweisungen da sind. `DELETE FROM accounts` bei einem Konto mit Zuweisungen bricht ab, ohne Zuweisungen gelingt es. `UPDATE accounts SET id` bricht ab.
7. Eine Datenbank mit Stand 0006 und verwaisten Zuweisungen migriert ohne Fehler auf 0007, und die verwaisten Zeilen bleiben erhalten.
8. `./scripts/check` ist grün, die Doku ist wie unter Umfang 5 angepasst.

## Sicherheit & Datenschutz
- Schließt eine Lücke, durch die man sich aussperren konnte. Die Kontoprüfung kommt erst nach der Rechteprüfung, damit nicht jeder herausfinden kann, welche Konten es gibt.
- Dienst und Datenbank prüfen beide (wie bei eingebauter Rolle und letzter Administration). Trigger decken auch REPLACE ab (Konvention `store/doc.go`).
- Keine neuen personenbezogenen Daten. Kennungen erscheinen nie in Logs oder Fehlertexten; `ValidationError` enthält keine Werte. Die Löschfrist der Zuweisungen bleibt, wie sie ist. Jede Konto-Löschung muss vorher über `RemovePrincipal` mit Protokolleintrag laufen.
- Modulgrenzen: Es entsteht kein Import zwischen `roles` und `auth`. Nur Kern-Tabellen, keine Moduldaten.

## Vorbild
hitobito: Rollen hängen immer an einer existierenden Person (Fremdschlüssel). Davon übernehmen wir die Regel. Statt eines Fremdschlüssels nutzen wir Trigger, weil Migrationen nur hinzufügen dürfen.

## Später
- Automatisches Aufräumen verwaister Zuweisungen mit Prüfprotokoll (`reason: no_account`), z. B. im täglichen Purge.
- Konto-Löschung (DSGVO Art. 17) als Ablauf: `RemovePrincipal`, dann Konto löschen, in einer Transaktion.
