# UX-Review Runde 2

## Befunde
1. [niedrig] `web/app/src/pages/member-edit.tsx` (`AccessSection`/`hasAccount`) – Solange die Konten-/Einladungs-Abfrage in `AccessSection` noch lädt (kurzer Moment nach dem Öffnen der Seite), steht `hasAccount` noch auf `false`. Öffnet jemand in diesem kurzen Fenster bereits die Rückfrage „Austritt zurücknehmen?“, erscheint der Text ohne Konto, obwohl eines existiert – kein falscher Inhalt (der neutrale Text ist für beide Fälle wahr), aber der Rollen-Satz fehlt dann unnötig. Deckt sich mit der im Build dokumentierten Einschränkung („ohne `core.accounts.read` bleibt es `false`“), betrifft hier aber auch Rechteinhaber während des Ladens. Sehr seltener Grenzfall ohne Fehlinformation. → Falls gewünscht: Rückfrage/Knopf erst nach `access.state !== 'loading'` anbieten, oder ignorieren.

## Prüfung der Runde-1-Befunde (Commit 8e14aa4)
1. Rückfragetext ohne Konto (mittel) – behoben: zwei Texte (`cancelText` ohne Konto „Die Person bleibt Mitglied.“, `cancelTextAccount` mit Konto inkl. Rollen-Satz), gesteuert über `hasAccount`, das `AccessSection` an die Seite meldet (nur mit `core.accounts.read` `true`). Mit Tests für beide Varianten (`de.json`-Text exakt geprüft, „Konto“ im Text ohne Konto ausgeschlossen).
2. recover-Hinweis bei vergangenem Datum (niedrig) – behoben: neuer `leftHint` ohne „undo the leaving“-Vorschlag, ausgelöst wenn `MemberLeftOn <= heute` (gleiche Grenze wie `CancelLeave`/`Status`). Test deckt künftig/heute/vergangen ab und prüft gezielt, ob der Undo-Hinweis (nicht) vorkommt.
3. Fokus nach 409 (niedrig) – behoben: `cancel()` wartet jetzt per `await`/`try…catch` auf das Nachladen des Mitglieds, bevor die Promise zurückkehrt; der Refocus-Effekt in `LeaveSection` sieht dadurch den aktuellen Status. Regressionstest mit verzögerter (`release()`-gesteuerter) Nachlade-Antwort bestätigt, dass der Fokus auf der Abschnittsüberschrift landet statt auf `<body>`.

Alle drei Befunde sind sauber und mit passenden Tests behoben. Zusätzlich wurden zwei eigenständig entdeckte Punkte (recover-Datum-Vergleich, Hinweis nur neben dem Knopf) sowie ein Datenschutz-Punkt (`member_left_on` bei lock/unlock nur mit Leserecht) sinnvoll mitgezogen.

Urteil: OK
