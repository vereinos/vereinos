# Security-Review Runde 1
## Befunde
Keine.

## Ohne Befund geprüft
- Zugriff `GET /members/{id}`: `editable` wird erst nach der bisherigen Leseprüfung (Sichtbarkeit im Lesebereich) berechnet. Es erscheint nur bei `core.members.write` mit Bereich ≠ All, sonst fehlt es (`ErrForbidden` und `sc.All` ergeben `nil`). `Editable` nutzt dieselbe Prüfung `changeable` wie `UpdateIn`. Bei Mitgliedern außerhalb des Schreibbereichs, mit Zugehörigkeit außerhalb oder mit Konto ergibt sie ohne Grund `false`. Das verrät nichts, was ein `PATCH` mit 403/404 nicht auch verrät. Die Oberfläche nennt keinen Grund.
- Schreibpfade: Die Durchsetzung bleibt im Kern (`UpdateIn`/`CreateIn` aus 4-iii, unverändert bis auf die Markierung). Was die Oberfläche ausblendet (Gruppen, Austritt, Zugang, Auskunft, `next-number`), ist nur Bequemlichkeit. Die Route `/mitglieder/neu` braucht jetzt richtig `members.write`.
- `GET …/invites/mail`: Der Endpunkt verlangt weiter `core.accounts.invite` (`rightFor`). Die Antwort enthält nur ein bool, keine Adresse und keine Akteurs-ID. `member_id` wird als UUID geprüft. Interne Fehler gehen ohne Details als 500 hinaus.
- `AddressFromScope`: liest nur über `audit.Log.List` (Ziel `member`, `seq DESC`, Seiten zu `MaxLimit`), ohne Tabellenzugriff außerhalb von `audit`. Import-Einträge (`create` ohne `fields`, `update` mit `fields`, ohne Markierung) und vereinsweite Änderungen ergeben korrekt `false`. Gelöschte Einträge ergeben `false`, so wie in der Spec. Andere Pfade, die die Adresse ändern und keine `member.update` schreiben, lassen den Wert schlimmstenfalls auf `true` stehen. Das ist die vorsichtige Richtung.
- Markierung: `CreateIn`/`UpdateIn` markieren nur bei `!sc.All`, `CreateSelf` nie. Die Markierung ist keine neue Datenart, für sie gilt die Frist des Prüfprotokolls. Es kommen keine personenbezogenen Daten in Logs oder Fehlertexte.
- Einladungsdialog: Bei `address_from_scope` ist der Haken „per E-Mail senden“ vorab aus und ein Hinweis erscheint. Ein älterer Kern ohne das Feld ergibt `false`.
- `createMember` schickt `department_id`/`fee_type_id` im selben `POST` (eine Transaktion, Prüfung von Bereich und Beitragsart im Kern).
- Oberfläche: kein `innerHTML`/`eval`, keine festen Farben, keine neuen Abhängigkeiten (`go.mod`, `package.json` und Lockfiles unverändert).
- Go-Tests von `members`, `auth` und `vos-core` grün.

Urteil: OK
