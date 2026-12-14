# Security-Review Runde 1
## Befunde
Keine.
## Ohne Befund geprüft
- Verarbeitungsverzeichnis `core/internal/records/records.go` (Wort-Diff aller `De`-Änderungen und der einen `En`-Stelle): Zwecke, Datenkategorien, Betroffene, Empfänger, Rechtsgrundlagen (Art. 6 Abs. 1 lit. b/f, Art. 9, Art. 32 DSGVO) und Fristen (2 h/12 h, 90/180 Tage, 30 Tage, 7 Tage, „sofort/längstens mit dem Zugang“, 500 bzw. 10 je Zugang) unverändert. Nur Konto→Zugang, Rolle→Funktion und zusammengesetzte Wörter wurden ersetzt.
- „das Konto“ → „die Person“ nur dort, wo eine Person handelt (Wahl ändern, aufheben, widerrufen, anordnen, „Später“ wählen, Modul öffnen, KI-Anwendung verbinden). Fristen und Empfänger bleiben am Zugang („Nur der Zugang selbst“, „längstens mit dem Zugang“). „Bis die Person sie aufhebt oder der Zugang gelöscht wird“ sagt dasselbe wie vorher, ebenso „denen er zugestimmt hat“ (bezogen auf den Zugang).
- `helpers.recipients` (de+en): „Funktion Administration“ bzw. „administration role“ und „Person mit Administration als Gastgeber“ beschreiben dieselbe eingebaute Funktion mit jedem Modulrecht. Die Aussage über die Weitergabe an Module mit core.helpers.read bleibt gleich.
- „Vorstand“ beim Postfach (inbox_deliveries/inbox_consents) und „Vorstandsmitglieder (§ 26 BGB)“ (controller.data_subjects) sind unverändert und als Ausnahmen mit Grund freigestellt. `ropa.representation`, `dataexport.contactText` und `dataexport.sstatus.error` sind unverändert.
- Auskunftsbericht und Einladungsmail (de.json, goldene Dateien): Der Inhalt bleibt gleich, Hinweise zu Gültigkeit und Einmaligkeit des Links sind unverändert. TOM „Funktionen und Rechte“: Die Aussage zur Rechteprüfung bei jeder Anfrage und zu pseudonymen Kennungen je Modul bleibt.
- Push-Text und `guestHint` ändern nur den Menüpfad. Keine neuen Platzhalter, keine personenbezogenen Daten in Logs (der Diff enthält keine neuen slog-Aufrufe).
- Neue Vokabeltests (`core/internal/vocabulary`, `i18n/vocabulary_test.go`, `records/vocabulary_test.go`, `web/app/src/vocabulary.test.ts` mit topbar): Sie gelten nur für Tests bzw. Testdaten, lesen nur eingebettete Texte, verarbeiten keine Eingaben von außen und enthalten keine personenbezogenen Daten. Die Regexe sind fest kodiert (RE2, kein ReDoS). Es gibt Ausnahmen ohne Grund oder veraltete Ausnahmen, die den Test scheitern lassen.
- Zugriff, Modulgrenzen, Rechte, Routen und Datenhaltung: nicht berührt, es ändern sich nur Texte. Keine Datei unter `modules/` geändert.
- Lieferkette: keine neue Abhängigkeit (go.mod/go.sum und package.json unverändert).
- Die betroffenen Go-Tests (vocabulary, i18n, records, ropa, dataexport, invitemail, cmd/vos-core) sind grün.
Urteil: OK
