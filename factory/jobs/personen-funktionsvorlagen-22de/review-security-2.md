# Security-Review Runde 2
## Befunde
Keine.

## Ohne Befund geprüft
- Befund 1 aus Runde 1 ist behoben (core/internal/roles/templates_http.go:145-184). Beim Ergänzen geht `confirm_reach` nach `Change.ConfirmReach`. Fehlt das Feld, setzt der Handler -1. Damit kommt `updateIn` in den Zweig `confirmReach` und antwortet mit `ConfirmationError`, nicht mit `ValidationError`. `h.fail` macht daraus 409 `confirmation_required` mit `reach` und `rights`. Weil `len(reached)` nie negativ ist, passt -1 nie, auch wenn ein Client selbst -1 schickt. Eine falsche Zahl ergibt wieder 409 mit dem aktuellen Stand. Die Prüfung läuft in derselben Schreibtransaktion wie die Änderung, Rechte und Prüfprotokoll bleiben also unverändert. Die Tests decken den Fall ab: `TestAPITemplateExtendConfirmsReach` prüft ohne Zahl, mit falscher Zahl (5) und mit richtiger Zahl (1), samt Rechten und Protokolleinträgen.
- Anlegen mit `confirm_reach` ergibt 400 `invalid_body` (Test „confirm_reach creating“). Eine neue Rolle hat keine Gruppenbindung, also gibt es nichts zu bestätigen.
- Die Reihenfolge der Tore bleibt: zuerst `core.roles.write` und frische Bestätigung, dann Body. Vergleich-und-Tausch auf `from_name`/`from_rights` und der Eskalationsschutz (`mayManage` alt/neu) laufen vor der Reichweitenprüfung. Eine Bestätigung umgeht also weder 409 `changed` noch 403.
- Die 409-Antwort verrät nichts Neues. Sie nennt nur eine Zahl und die sensiblen Kern-Rechte, wie bei `PUT /roles/{id}/rights`. Die Person hat dafür schon `roles.write` und eine frische Bestätigung.
- Oberfläche: `withReach` schickt die Zahl, die der Kern genannt hat, keine eigene. `ReachCancelled` bricht still ab. Die Vorlagen laden jetzt für sich, und 401/403 dort zeigt keine Interna.
- Befund 2 aus Runde 1 ist behoben: sdk/pflicht-endpunkte.md:151 beschreibt Vorauswahl, Hervorhebung und Zahl der Betroffenen jetzt richtig.
- `moneyKind` ist nur ein Hinweistext in der Oberfläche und kein Rechte-Entscheid. Der Link zu den Modulen ist ein interner Pfad.
- Keine neuen Abhängigkeiten, keine Logs mit personenbezogenen Daten, keine Änderung an Modulgrenzen.
- `go test ./core/internal/roles/` ist bis auf `TestTemplateSentencesUseNewWords` grün. Der Test ist bis zum Merge von W1a absichtlich rot (Begriffe in de.json), das ist kein Sicherheitsthema.

Urteil: OK
