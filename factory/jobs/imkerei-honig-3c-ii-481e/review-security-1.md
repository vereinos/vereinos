# Security-Review Runde 1
## Befunde
Keine.

## Ohne Befund geprüft
- Rechte der neuen Routen: `server.go` hängt `…/labels`, `…/trace/print` und `…/trace/csv` an `apiRight(RightWrite, …)`. Die Daten kommen aus `Store.HoneyLot` bzw. `Store.Trace` mit `s.actor(r, sess)`. Damit gelten `owner_sub`, 404 für fremde Chargen und 403 für Sitzungen nur mit „lesen“ oder nur „helfen“ und für Gäste. Abgedeckt durch die Rollentests in `honey_test.go`. Eine Abfüllung einer anderen Charge findet der Server nicht in `l.Fillings` und antwortet mit 404 (kein IDOR). Die Betriebsdaten liest er nur über `KeeperProfile(sess.Sub)`, also immer die eigenen.
- Losnummer an der Ernte (`harvests.go` `harvestLot`): ID und Nummer gibt es nur bei `Role == OWNER`, sonst `null`. `inLot` verrät keine Kennung. Die schreibenden Pfade (Create/Update/SetWeight/Finalize/Reopen) geben `s.Harvest(ctx, actor, id)` zurück, die Rolle kommt also aus dem `accessCTE` und ist kein leerer String. Der Export (`ownHarvests`) enthält nur Ernten an eigenen Ständen.
- Druckseiten: `html/template` mit kontextabhängigem Escaping für Sorte, Losnummer, Notizen, Stand- und Volksnamen, Betriebsdaten, Ursprungsland und Zusatzzeile, auch in `<title>` und `aria-label`. Das CSS ist Teil der Vorlage und kein Datenwert. Die Kopfzeilen kommen aus `renderStyled`/`SetHTMLHeaders`: `default-src 'none'; style-src 'sha256-…'`, `no-store`, `nosniff`. Kein Skript, keine externen Quellen. `<script>` in der Sorte ist getestet (AK 3).
- Eingaben der Etiketten: `format` nur aus der festen Liste, `filling` als UUID, `count` und `skip` streng numerisch mit Obergrenzen (1000 bzw. Felder je Bogen − 1). `origin` (60) und `extra` (80) laufen über `keeperValue` mit Längenprüfung und Abweisung von Steuer- und Bidi-Zeichen. Die Seitengröße ist begrenzt (höchstens 1000 + 7 Felder).
- CSV: BOM, CRLF, `encoding/csv` setzt die Anführungszeichen. Alle Freitextzellen (Art, Losnummer, Sorte, Stand, Volk, Einheit, Mittel, Glasart, Bestätigungs- und Abfüllnotiz) laufen durch `csvText`, Zahlen und Daten erzeugt der Server selbst. Der Dateiname wird über `fileSafe` und `mime.FormatMediaType` gebildet, damit ist keine Header-Injection möglich. Die Antwort hat `nosniff`, `no-store` und `default-src 'none'`.
- Logs: In `honeyprint.go`, `honeylabels.go` und `honeytrace.go` gibt es keinen eigenen Logaufruf. Fehler laufen über das bestehende `s.fail`. Der Log-Test steht in `honey_test.go`.
- Oberfläche: kein `dangerouslySetInnerHTML`. URLs baut sie mit `URLSearchParams`/`encodeURIComponent`. `localStorage` hält nur `imkerei.honey-label-format` (geprüft gegen die Formatliste) und `imkerei.honey-intro` (`dismissed`), ohne Personenbezug und ohne Serverdaten. Ursprungsland und Zusatzzeile stehen nur in der URL. Das Abfüllen geht direkt an die API, nicht über `lib/save.ts` oder die Warteschlange (Quelltext-Test `honey-online.test.ts`). „Als Charge einlagern“ erscheint nur bei `role === 'OWNER'` und Schreibrecht, der Server prüft die Rolle zusätzlich.
- DSGVO: keine neue Datenart und keine neue Frist. Name und Anschrift werden nur gerendert, nicht kopiert oder gespeichert. Die Datenschutz-Doku ist zur Losnummer an der Ernte angepasst.
- Lieferkette: keine neue Go- oder npm-Abhängigkeit.
- Tests: `go test ./modules/imkerei/...` grün.

Urteil: OK
