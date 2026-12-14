# Finanzen F6-iv: Bewegungen-CSV einer Rücklage

## Ziel
Seit F6-iii gibt es den Verlauf einer Rücklage nur auf dem Bildschirm und im Druck. Kassenprüfer und Steuerberatung wollen die Bewegungen einer Rücklage als Datei weiterverarbeiten. Danach lädt man auf der Verlaufsseite eine CSV mit allen Bewegungen. Freitexte wie Fundstelle und Grund stehen nicht darin.

## Umfang
- **CSV** (neue Datei `modules/finanzen/internal/printout/reservemovescsv.go`, Muster `reservescsv.go`): BOM, `;`, CRLF, Dezimalkomma, `csvText`, immer deutsch. Kopf: `Jahr;Art;Betrag;Beschlossen am;Gremium;Nach Prüfvermerk eingetragen`. Eine Zeile je Bewegung in der Reihenfolge von `ReserveDetail.Moves`.
  - Art: „Zuführung“ oder „Auflösung“, ein Gegeneintrag „Gegeneintrag Zuführung“ oder „Gegeneintrag Auflösung“.
  - Betrag: `amount_cents` wie eingetragen, positiv (`csvAmount`).
  - Beschlossen am: `decided_on` als TT.MM.JJJJ. Gremium: deutscher Name des festen Werts (Mitgliederversammlung/Vorstand/Sonstiges). Beim Gegeneintrag sind beide Felder leer.
  - Nach Prüfvermerk eingetragen: „ja“ bei `after_audit`, sonst leer.
  - Letzte Zeile `;Stand;<balance_cents>;;;`, nur wenn es Bewegungen gibt. Ohne Bewegung enthält die Datei nur die Kopfzeile.
  - Name, Zweck, Fundstelle (`decided_ref`), Grund und `recorded_at` stehen nicht in der Datei.
- **Dateiname** `ReserveMovesCSVName(id)`: `ruecklage-<erste 8 Zeichen der ID>.csv`. Die ID kommt aus dem Store-Ergebnis, nicht aus dem Pfad. Zeichen außerhalb `[0-9a-f-]` werden zu `x`.
- **Route** `GET /api/reserves/{id}/moves.csv` in `api/server.go`, `api/reserves.go` `getReserveMovesCSV`. Sie nutzt `Store.Reserve` und `s.writeCSV`. Recht `RightRead` ohne `partial` wie `reserves.csv`. Eine unbekannte ID gibt 404 wie `GET /api/reserves/{id}`.
- **Oberfläche** `web/finanzen/src/pages/reserve.tsx`: Knopf „Bewegungen als CSV“ neben „Drucken“, nur bei `d.moves.length > 0`. Laden über `api.reserveMovesCSV(id)` und `saveFile`, danach eine Meldung wie in `reserves.tsx` (`overview.csvDone`).
- **Kleinkram aus F6-iii:** Chip-Text kürzen auf de „nach Prüfung eingetragen“, en „recorded after audit“ (`reserves.afterAudit`, `afterAuditHelp`). So bricht er bei 360 px nicht dreizeilig um. Den Wortlaut in `finanzen-ruecklagen-verlauf.md` (de/en) anpassen.
- **Hilfe/Doku/Version:** In `docs/hilfe/{de,en}/finanzen-ruecklagen-verlauf.md` unter `#verlauf` ein Satz zum Knopf und zu den fehlenden Spalten. Bleibt unter 60 Zeilen. `docs/finanzen-verfahren.md` Abschnitt 15: Routentabelle und eine Zeile im Änderungsverzeichnis. `modules/finanzen/module.json` und README-Kopf auf **2026.11.58**. Mit .56/.57 überschneidet sich nur das, Konflikte beim Mergen von Hand lösen.

## Nicht im Umfang
Migration, neues Recht, Änderungen an `reserves.csv`, `overview.csv`, am Druck oder Kassenbericht. Filter nach Jahr in der CSV. CSV für die Teilkasse. Fundstelle, Grund, Name oder Zweck in der Datei.

## Akzeptanzkriterien
1. `printout` (Tabellentest, Golden): Zuführung, Auflösung, Gegeneintrag und eine Bewegung mit `after_audit` erzeugen genau die erwarteten Bytes (BOM, `;`, CRLF, Kopf, Art-Texte, leere Felder beim Gegeneintrag, „ja“, Zeile „Stand“). Ohne Bewegung gibt es nur die Kopfzeile. Name, Zweck, Fundstelle und Grund der Beispieldaten kommen in der Ausgabe nicht vor.
2. Dateiname: `ReserveMovesCSVName` liefert für eine UUID `ruecklage-<8 Zeichen>.csv`. Für eine präparierte ID mit `/`, `"`, Leerzeichen oder Umlaut enthält er nur `[0-9a-fx-]` (Tabellentest). `Content-Disposition` der Route enthält nie den Namen der Rücklage.
3. Rechte (`TestReserveRights` um die Route erweitert, Routenzähler passt): `lesen` 200 mit `text/csv`, Teilkasse allein oder `lesen`+Teilkasse 403 wie bei `reserves.csv`, ohne Recht 403, ohne Sitzung 401, unbekannte ID 404. `TestReserveAuditAndLogs` zeigt: Lesen schreibt kein Prüfprotokoll, und Logs enthalten keinen Namen und keinen Betrag.
4. Oberfläche (Vitest in `reserve.test.tsx`): Der Knopf „Bewegungen als CSV“ erscheint mit Bewegungen und fehlt ohne. Er ruft `/api/reserves/{id}/moves.csv` und speichert unter dem Kürzel-Dateinamen. Der Chip zeigt „nach Prüfung eingetragen“. Texte de + en.
5. `./scripts/check` grün. `./scripts/browsercheck` für `/reserves/:id` (360 px/Desktop, hell/dunkel, CSP, Konsole, axe): Der Chip bricht bei 360 px höchstens zweizeilig um, die Knöpfe stehen untereinander ohne Überlauf. Hilfe de/en ≤ 60 Zeilen, `go test ./docs/hilfe/...` grün. Version 2026.11.58 in `module.json`, README und Änderungsverzeichnis.

## Sicherheit & Datenschutz
Kein neues Recht: `finanzen.lesen`, nicht für die Teilkasse. Keine neue Datenart, keine neue Frist. Datensparsamkeit, weil Dateien weitergegeben werden: Fundstelle, Grund, Name, Zweck, `recorded_at` und Subs fehlen. Gremium ist ein fester Wert, kein Freitext. Der Dateiname stammt nicht aus Freitext. Lesen schreibt nichts in Logs oder Prüfprotokoll. Die Antwort wird nicht im Browser gespeichert (`saveFile` direkt, kein `localStorage`). Nur `/api` des eigenen Moduls.

## Bedienung
Kein Assistent. Der Knopf steht als `outline` neben „Drucken“ (`print:hidden`) und ist am Handy volle Breite untereinander. Alle Texte über i18n (de + en), Material-3-Tokens.

## Vorbild
OpenJVerein: Export der Buchungen je Konto als CSV. Eigenes Muster: `reserves.csv` (F6-iii) für Format, Rechte und Tests.

## Entscheidungen (nachträglich prüfen)
- Der Betrag ist positiv wie eingetragen, die Richtung zeigt die Spalte Art. Die Zeile „Stand“ mit `balance_cents` macht die Datei nachrechenbar. Es gibt keine neue Summierung und daher keine neue Überlaufprüfung.
- „Tag“ ist der Beschlusstag (`decided_on`), nicht der Eintragstag. Der Eintragstag fehlt, die Spalte „Nach Prüfvermerk eingetragen“ deckt den Prüfzweck ab.
- Dateiname mit den ersten 8 Zeichen der UUID. Kollisionen sind für den Download harmlos.
- Die CSV enthält alle Jahre, ohne Jahresfilter: Sie entspricht der Verlaufsseite.
- Der Chip-Text wird gekürzt (passt in AK 4/5). Die Überschrift des Hilfe-Ankers `#nach-pruefung` bleibt, nur der zitierte Wortlaut ändert sich.

## Später
- Finanzen F6-v: Orientierungswert ⅓ des Überschusses der Vermögensverwaltung an `free_cap` (braucht Freigabe des Maintainers).
