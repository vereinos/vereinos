# Anbieter-Schlüssel mit mehrteiligem Kommentar annehmen, Doku zum Rückbau angleichen

## Ziel
Wer unter Verwaltung → Module → „Anbieter hinzufügen“ die Schlüsselzeile eines Anbieters einfügt, scheitert heute, sobald der Kommentar Leerzeichen enthält (`ssh-keygen -C "testverein catalog (Wegwerf)"`), und bekommt die irreführende Meldung „Füge die ganze Zeile ein, die mit ssh-ed25519 beginnt“. Danach wird jede einzeilige `.pub`-Zeile angenommen, der Kommentar wie bisher verworfen. Außerdem behauptet `docs/supervisor-schnittstelle.md` noch, ein gelungenes Update lasse sich nicht zurücknehmen; das wird an den Rückbau (Job rueckbau-im-browser-10ed) angeglichen.

## Umfang
1. **Kern** `core/internal/modules/publishers.go`, `publisherKey`: Bedingung `len(f) > 3` entfällt; nötig bleiben mindestens 2 Felder, `f[0] == ssh-ed25519`, gültiges Base64 und ein ed25519-Blob. Kommentar = alle Felder nach dem zweiten, wird verworfen. Rückgabe bleibt `f[0] + " " + f[1]`, Fingerabdruck unverändert. `\r`/`\n` bleiben verboten (auch mitten im Kommentar). Die Längengrenze des Anfragekörpers (`maxPublisherBody`) bleibt die einzige Grenze für die Kommentarlänge.
2. **Oberfläche** `web/app/src/lib/publishers.ts`, `keyBlob`: dieselbe Regel (`f.length > 3` entfällt). Die Meldung `modules.publishers.wizard.problem.key` bleibt unverändert.
3. **Supervisor** unverändert: `publisherKeySigner` in `core/internal/supervisor/publisher_store.go` nimmt weiter nur genau `ssh-ed25519 <base64>`; der Kern schickt nie einen Kommentar.
4. **Tests**
   - Go (`core/internal/modules/publishers_test.go`): tabellengetriebener Test für `publisherKey` mit `key + " testverein catalog (Wegwerf-Testschluessel)"`, mit Tabulator zwischen den Kommentarwörtern und mit führenden/abschließenden Leerzeichen → angenommen, `line == "ssh-ed25519 <base64>"`, gleicher Fingerabdruck wie ohne Kommentar; abgelehnt bleiben: Zeilenumbruch im Kommentar (`key + " a\nb"`), zwei Zeilen, nur Typ, falscher Typ, kaputtes Base64. Zusätzlich im bestehenden Handler-Test ein `POST` mit mehrteiligem Kommentar → `201`, an den Supervisor geht der Schlüssel ohne Kommentar.
   - vitest (`web/app/src/lib/publishers.test.ts`): Fall `${KEY} a b` („more than a comment“) aus der Ablehnungsliste in die Annahmeliste verschieben, dazu `${KEY} testverein catalog (Wegwerf-Testschluessel)`; neuer Ablehnungsfall `${KEY} a\nb`.
5. **Doku**
   - `docs/supervisor-schnittstelle.md`, Absatz „Rückweg und Entfernen“: „**Es fehlt:** (a) … (b) …“ ersetzen. Neu: Nach einem gelungenen Update hält der Supervisor 7 Tage einen Rückbau offen; ein abgebrochenes Update lässt sich ebenfalls zurücknehmen. Beides meldet `GET /v1/modules` im Feld `rollback` (`completed`/`interrupted`), der Auftrag ist `rollback`, in der Oberfläche „Vorige Version“ auf der Seite des Moduls; am Server weiter `vos-supervisor update <id> --rollback`. Verweise auf [Rückbau](supervisor.md#rückbau) und den Abschnitt `### Rückbau` derselben Datei. Den Satz „der Supervisor geht nie auf eine ältere Version zurück“ nur für `update` stehen lassen.
   - `docs/installation.md` (Abschnitt „Erst den Kern, dann den Katalog“): die Klammer „ein Update geht nie auf eine ältere Version zurück“ um „den Rückbau nach einem Update ausgenommen“ ergänzen.
   - `docs/module-anbieten.md` Schritt 3 (Schlüsselzeile): ergänzen, dass der Kommentar auch aus mehreren Wörtern bestehen darf.
   - Geprüft, nicht zu ändern: `docs/konzept-finanzen.md` („Kein Rückbau“ betrifft das Sammel-Hinzufügen), `docs/supervisor.md`, `docs/datenschutz/backup.md` (bereits aktuell).

## Nicht im Umfang
- Andere Schlüsseltypen als ssh-ed25519, Optionen vor dem Schlüssel (`namespaces=…`, Format von `allowed_signers`).
- Den Kommentar speichern oder anzeigen.
- Neue oder geänderte Fehlermeldungen, Migrationen, Änderungen am Supervisor.

## Akzeptanzkriterien
1. Go-Test: `publisherKey` nimmt `ssh-ed25519 <base64> testverein catalog (Wegwerf-Testschluessel)` an, liefert genau `ssh-ed25519 <base64>` und denselben Fingerabdruck wie ohne Kommentar; ein Kommentar mit `\n` oder `\r` wird abgelehnt (`400 invalid_key` im Handler).
2. Go-Handler-Test: `POST /api/v1/modules/publishers` mit mehrteiligem Kommentar ergibt `201`, und der Supervisor-Stub erhält den Schlüssel ohne Kommentar.
3. vitest: `keyBlob` nimmt `${KEY} a b` und `${KEY} testverein catalog (Wegwerf-Testschluessel)` an (Fingerabdruck wie ohne Kommentar) und lehnt `${KEY} a\nb` sowie die übrigen bisherigen Ablehnungsfälle weiter ab.
4. Im Assistenten „Anbieter hinzufügen“ (`pnpm dev`) erscheint bei einer Schlüsselzeile mit mehrteiligem Kommentar keine Fehlermeldung am Schlüssel, und der angezeigte Fingerabdruck stimmt mit `ssh-keygen -lf <datei>.pub` überein.
5. `grep -rn "lässt sich nicht zurücknehmen\|Es fehlt:" docs/supervisor-schnittstelle.md` findet im Absatz „Rückweg und Entfernen“ nichts mehr; der Absatz verlinkt `supervisor.md#rückbau`; `./scripts/check` ist grün.

## Sicherheit & Datenschutz
- Der Kommentar kann einen Namen oder eine Mailadresse enthalten: Er wird weder gespeichert, noch ins Prüfprotokoll oder Log geschrieben, noch an den Supervisor geschickt (wie bisher).
- Die Strenge an der Vertrauensgrenze bleibt: Der Supervisor nimmt nur `ssh-ed25519 <base64>`; Zeilenumbrüche bleiben im Kern und in der Oberfläche verboten, damit keine zweite `allowed_signers`-Zeile entstehen kann.
- Rechte unverändert (`core.modules.manage`).

## Bedienung
Keine neuen Texte; nur die Prüfung im bestehenden Assistenten wird nachsichtiger.

## Vorbild
OpenSSH (`sshd` `authorized_keys`, `ssh-keygen -C`): Kommentar ist alles nach dem Base64-Feld und darf Leerzeichen enthalten.
