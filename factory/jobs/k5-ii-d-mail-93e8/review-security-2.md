# Security-Review Runde 2
## Befunde
Keine.

## Ohne Befund geprüft
- `ComposeMandatory(lang, club, kind, subject, text)` (worker.go): `kind` stammt aus der Spalte `target_kind` des Laufs, die nur der Server setzt (Select in worker.go:80–84). Daraus folgt nur die Wahl zwischen zwei festen i18n-Schlüsseln. Kein Eingabeweg von außen, keine Injektion in Kopfzeilen: Der Fuß steht im Text, `club` geht weiter durch `oneLine`. Ein unbekanntes `kind` fällt auf den Satzungs-Fuß zurück, das ist harmlos.
- Die vier Schlüssel `mandatoryFooter{,NoClub,Department,DepartmentNoClub}` gibt es in de und en. Der Schlüssel wird durch Anhängen von `NoClub` gebildet und trifft immer einen vorhandenen Schlüssel. Die Pflichtmail hat weiter keinen Abmelde-Link und keinen List-Unsubscribe-Kopf, der Golden-Test bleibt unverändert grün.
- Zugriff: Die Rechteprüfung ist unverändert (`MandatoryAllowed`, `mandatoryScope` fail-closed, frische Bestätigung). Der neue Hinweis `mandatory.unavailable` ist reiner Text auf Grundlage von `GET /api/v1/me/rights` (eigene Rechte). Er schaltet nichts frei, die Entscheidung bleibt bei `targets.mandatory` auf dem Server.
- Bestätigungstext `confirm.textMandatory` mit `{{target}}`: Es ist der Name der Abteilung, die die Person ohnehin als Ziel sieht. React gibt ihn als Text aus, es gibt kein `dangerouslySetInnerHTML`.
- Logs/DSGVO: keine neuen Logzeilen, keine neuen Daten und Felder. Die Grundlage steht weiter nicht im Fuß.
- `invitemail`: nur ein Kommentar, keine Änderung am Verhalten.
- Lieferkette: keine neue Abhängigkeit, Modulgrenzen unberührt.
- Tests: `go test` für broadcast, invitemail und i18n ist grün.

Urteil: OK
