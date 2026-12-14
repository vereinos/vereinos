# Security-Review Runde 1
## Befunde
Keine.

## Ohne Befund geprüft
- Manifest: nur `core.mail.send` neu, `provides.mail` genau eine Art `spenden.receipt-ready`. Die neue Berechtigung löst die Zustimmung beim Update aus. Version 2026.11.13.
- Empfänger: Der Worker liest das Pseudonym aus `donors.member` (Externe haben `NULL`, also gibt es keine Zeile; `queueMail` bricht bei `member == nil` ab) und schickt nur `to.member` an den Kern. Eine Adresse kommt im Modul nicht vor und wird nicht gespeichert. `AccountOf` ist fail-closed: Ist das Register nicht frisch zu bekommen, gibt es `ErrUnavailable`, die Zeile bleibt `PENDING` und es geht kein Aufruf raus. Fehlt das Mitglied oder sein Konto, folgt `SKIPPED/no_account`.
- Inhalt (`receiptmail/text.go`): Betreff und Text stehen fest im Code, ohne Betrag, Nummer, Namen, HTML oder Anhang. Der Link ist `VOS_MODULE_URL` + `/mine`. Das ist Betreiberkonfiguration (TrimRight "/"), keine Nutzereingabe, und der Vereinsname fließt nicht ein. Den Fuß setzt der Kern. Es wird JSON per `json.Marshal` gesendet, Header-Injection ist damit nicht möglich.
- Sender: Basic-Auth wie bei `notify`, 5 s Zeitlimit, Antwort auf 4 KiB begrenzt. Die `message_id` wird per Regex und zusätzlich per DB-CHECK geprüft, ein 2xx ohne gültige id gilt als vorübergehender Fehler.
- Idempotenz: `key = receipt-ready/<receipt-id>` ohne Personenbezug. Bei einem Absturz nach dem `202` bleibt die Zeile `PENDING`, der nächste Versuch nutzt denselben key und der Kern liefert dieselbe id (90 Tage, deutlich mehr als 10 Versuche mit höchstens 60 min). `MailQueued`/`MailDone`/`MailRetry` ändern nur `PENDING`-Zeilen. Test `TestCrashAfterAccept` ist grün.
- Ausschlüsse: `queueMail` steht in der Ausstell-Transaktion und greift nur bei `member_mail` = an, es gibt keine Rückwirkung (Migration legt keine Zeilen an). Der Widerruf setzt `PENDING` → `SKIPPED/revoked` in derselben Transaktion. Der Worker prüft zusätzlich `state = ISSUED`, das deckt auch Ersatz und andere Zustände ab. `QUEUED` bei Widerruf hat der Maintainer am 2026-11-26 freigegeben.
- Schalter: `PUT /api/settings` ist serverseitig nur mit `RightSetup` (`spenden.einrichten`) erlaubt, `SETTINGS_CHANGED` wird protokolliert. Ist `member_mail` `nil`, bleibt der gespeicherte Wert, alte Clients schalten also nicht versehentlich um. In der Oberfläche gibt es ohne das Recht nur Text, keine festen Farben.
- Kern-Ausfall: Jeder Fehler (Register, Netz, 429, 5xx) zählt als ein Versuch mit Backoff 1/5/15/60 min und beendet den Takt. Bei einem Ausfall geht also höchstens ein Aufruf pro Minute raus, kein Sturm. Nach 10 Versuchen folgt `FAILED/unavailable`. Je Takt gehen höchstens 50 Aufrufe raus, der Register-Lookup ist auf 10 s begrenzt.
- Logs: Der Worker loggt nur Anzahlen und Status. Netzfehler werden als `"network"` geloggt, ohne URL, Pseudonym, Receipt-ID oder key. Store-Fehler enthalten keine Parameterwerte. Der Log-Puffer-Test ist grün.
- `receipt_mails`: STRICT, nur Bezug auf die Bestätigung, Zustand, Code, message_id, Versuche und Zeiten, kein Pseudonym. Die Zeilen werden per CASCADE mit der Bestätigung gelöscht. `EraseMember` löscht sie zusätzlich sofort, auch bei gesperrtem Spender, sodass nach der Löschung keine Mail mehr rausgeht. `/vos/export` nennt `mail_state`, `/vos/records` hat den neuen Eintrag mit Zweck, Rechtsgrundlage, Empfänger Kern und Frist. `RECEIPT_MAIL_QUEUED` steht ohne sub und ohne detail im Protokoll.
- „Meine Spenden“: `MemberOfSub` antwortet über `fresh()` nur aus einem Register, das höchstens `FreshFor` alt ist. Sonst gibt es `ErrUnavailable` und damit `503 core_unavailable` (`memberOf` → `errCoreUnavailable`). `Members`/`MemberKnown` behalten `StaleFor`.
- Migration 0008: nur `ALTER TABLE ADD COLUMN` (Default 0, CHECK) sowie die neue Tabelle und der Index, 0001–0007 unverändert.
- fakecore: nur in Tests (Guard besteht weiter), lehnt unbekannte Felder ab wie der Kern.
- Lieferkette: keine neuen Abhängigkeiten (go.mod und package.json unverändert).
- `go test ./modules/spenden/...` ist grün.
Urteil: OK
