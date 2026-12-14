# Code-Review Runde 2
Prüfungen: ./scripts/check – nicht ausgeführt (laut Auftrag); build.md meldet grün.

## Befunde

Keine. Die sechs Korrekturen aus Runde 1 wurden geprüft und sind jeweils korrekt umgesetzt und getestet:

- `releasedLine`/`corePlan.roles` (`core/cmd/vos/stand_apply.go`): Die Meldung unterscheidet jetzt danach, ob `p.Steps` einen `role_create`/`role_update`-Schritt enthält. `TestStandApply` deckt beide Fälle ab: „started at once …“ (nur Module, Text ohne „role steps“, `without` prüft das explizit) und der neue Fall „modules and roles“ (gemischter Plan, Text mit „the role steps are applied“). Verhalten statt Implementierung geprüft (stderr-Text).
- `introKey`/`introRoles`/`introRolesOnly` (`web/app/src/pages/admin-transport.tsx`): saubere, kleine Fallunterscheidung (`key !== 'progress'`, `rolesApplied`, `hasJob`); passt zum in `build.md` vermerkten Vorbehalt, dass die Auswahl an der Antwort von `apply` hängt, nicht am Plan. Neuer Test für den gemischten Plan (`introRoles`) ergänzt die bestehenden für `intro` und `introRolesOnly`; alle drei Texte de/en vorhanden.
- `cmdRoles`-Text + Golden (`core/cmd/vos/stand.go`, `testdata/stand-plan.golden`, `docs/stand.md`): „no command by hand: vos stand apply TARGET.json, confirmed in the browser“ konsistent in Code, Golden-Test und Doku aktualisiert; die betroffene Golden-Zeile ist über 100 Zeichen, fällt aber unter die bestehende Ausnahme für `role_`-Zeilen im Golden-Test (`stand_test.go:226`), geprüft.
- `refusedMessage` `invalid_stand` (`core/cmd/vos/supervisor_actions.go`): nennt jetzt den nächsten Schritt („check the role names and rights in the stand file and try again“), passend zu den anderen Codes in derselben Funktion.
- `docs/datenschutz/pruefprotokoll.md`: Die Reihenfolge „`transport.apply` geschrieben, bevor Rollen angewandt werden und bevor der Supervisor einen Auftrag bekommt“ stimmt mit der tatsächlichen Reihenfolge in `core/internal/transport/http.go` überein (Audit-Append vor `ApplyDefinitions` vor `StartJob`, Zeilen 389/396/416 geprüft).
- `roleName` U+2028/U+2029 (`web/app/src/lib/transport.ts`): `CONTROL`-Regex erweitert um `\p{Zl}\p{Zp}`, Test mit `A B C` ergänzt. Zur Gegenprobe geprüft, dass die CLI-Seite (`stand.Quote`/`escapeControls`) dieselben Zeichen bereits unabhängig maskiert – empirisch verifiziert (`enc.SetEscapeHTML(false)` deaktiviert in Go nur die HTML-spezifischen Escapes, nicht die eingebaute U+2028/U+2029-Maskierung von `encoding/json`); kein Auseinanderlaufen zwischen Web und CLI.

Sonst: keine neuen Abhängigkeiten, Diff klein und auf die sechs genannten Punkte beschränkt, Konventionen (Englisch im Code, Doku auf Deutsch, Tabellentests) eingehalten.

Urteil: OK
