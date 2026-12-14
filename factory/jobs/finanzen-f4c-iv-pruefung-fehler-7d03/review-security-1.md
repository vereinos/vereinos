# Security-Review Runde 1
## Befunde
Keine.

## Ohne Befund geprüft
- Druckvorlagen (audit.go, overview.go, report.go): weiter `html/template`. Der Satz zum Prüfumfang steht jetzt in der Vorlage; die Werte (Datum, Jahr, Kettenkopf, Anzahlen) landen nur im Textkontext und werden kontextabhängig escaped. Neue Klassen `head`, `facts` und `val` sind feste Literale, kein Wert steht in einem Attribut oder einer Klasse. Der Anzeigename mit `<` wird laut audit_test escaped.
- `plural`/`germanList`: erzeugen reinen Text aus festen Wörtern und Ganzzahlen und laufen danach durch das Escaping der Vorlage. Kein `template.HTML`.
- CSP: `StyleSource` wird weiter zur Laufzeit als sha256 aus report.css errechnet, die Policy bleibt `default-src 'none'; style-src 'sha256-…'` ohne unsafe-inline. printout_test prüft Hash und Policy und schließt ` style=`, `<script` und `<form` im Markup aus. Die Tests laufen grün.
- Rechte-Namen: Die Zuordnung `rightNames` ist fest. `store.heldRights` filtert vorher auf `AuditorRights`, deshalb kommt ein unbekanntes Recht gar nicht in die Zuordnung. TestAuditRightNames erzwingt, dass `rightNames`, `AuditorRights` und `audit.right` in de.json deckungsgleich sind. Ein gehaltenes Recht kann im Bericht also nicht verschwinden. Selbst bei einer Lücke würde der Name nur leer, die Aufzählung bliebe erhalten (so war es schon vorher). Die Rechte erscheinen im Bericht weiter nur dann als „keine“, wenn die Liste wirklich leer ist.
- /closing: `reopen_blocked` stand schon vorher in der Antwort. Der neue Text `closing.audit.textAudited` steht im `AuditLink`, und der rendert ohne `may.audit` (finanzen.pruefen) weiterhin nichts. Wer das Prüfrecht nicht hat, erfährt dadurch nichts Neues. Die Rechte prüft weiter der Server, das UI blendet nur aus.
- audit.tsx: Es ändert sich nur die Fokus-Steuerung (`focus`-Flag, `focusFirstError`, Fokus ins Namensfeld). Es gibt keine neuen API-Aufrufe und kein `dangerouslySetInnerHTML`, und die Signier- und Verwerfen-Aufrufe sind dieselben wie vorher.
- Keine neuen Routen, keine Logs, keine neuen Abhängigkeiten. module.json ändert nur die Version.

Urteil: OK
