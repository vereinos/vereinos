# Security-Review Runde 2
## Befunde
Keine.

## Ohne Befund geprüft
- **review-security-1 [niedrig] leeres `typ`:** Behoben in sdk/vosauth/jose.go:47-49. Ist `typ` vorhanden, aber leer oder kein String, wird das Token jetzt abgelehnt. Fehlt `typ`, bleibt das beim ID-Token weiter erlaubt (`checkHeader("JWT", "")`, idtoken.go:47). Damit verhält sich die Prüfung wieder wie das alte `vostoken`. Die Testfälle „empty typ“ und „typ not a string“ decken das ab, beide werden abgelehnt.
- **Aufruf-Token:** `checkHeader(CallTokenType)` (call.go:60) hat `""` nicht in der Liste. Ein leeres oder fehlendes `typ` wurde dort schon vorher abgelehnt, und die neue Bedingung lockert nichts. Für Aufruf-Token ändert sich also nichts.
- **Fehlermeldung:** Der neue Text „typ is not a non-empty string“ ist intern. Nach außen gehen Fehler weiter nur als einheitliche 401-Antwort, ohne Grund und ohne Token im Log.
- **README:** Die Änderung betrifft nur die Doku, die Paketübersicht stimmt jetzt mit dem Code überein (Prüfung der Aufruf-Token in `internal/vos`). Sie hat keine Auswirkung auf die Sicherheit.
- **Lieferkette:** Es gibt keine neue Abhängigkeit, `go.mod`, `go.sum` und `core/` sind gegenüber `main` unverändert.
- **Tests:** `go test -count=1 ./sdk/... ./modules/chat/... ./modules/imkerei/...` ist grün.

Urteil: OK
