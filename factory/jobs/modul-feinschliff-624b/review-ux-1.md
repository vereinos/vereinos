# UX-Review Runde 1

## Befunde
1. [niedrig] `web/app/src/pages/admin-modules.tsx`, `ModuleActions` – Bei gesperrter Karte (`reason`) liegt der Sperrgrund-Absatz zwischen Knopfzeile und Fehlerregion statt direkt darunter; „unter der Knopfzeile“ ist damit nur im weiteren Sinn erfüllt (Fehler kommt trotzdem vor dem Kartenende und bleibt an fester Stelle). → Falls gewünscht, Reihenfolge so lassen (Sperrgrund ist Kontext, Fehler die Reaktion auf den letzten Klick) oder in Runde 2 kurz im Bericht begründen, warum diese Reihenfolge und nicht Fehler direkt unter den Knöpfen gewählt wurde.
2. [niedrig] Terminal-Hilfetext `admin.terminal.confirm.problem.expired` wurde entfernt, weil `expired` jetzt nur noch die Seite meldet (`admin.terminal.end`-ähnlicher Text an anderer Stelle). Kurz geprüft: Die Seite hat tatsächlich einen eigenen „abgelaufen“-Text (laut Akzeptanzkriterium 5), der entfernte Schlüssel wird nirgends mehr referenziert – kein Textverlust für Nutzer, nur Aufräumen. Kein Handlungsbedarf, nur zur Dokumentation hier vermerkt.

Ansonsten überzeugt die Umsetzung:
- Wartezustand: Geklickter Knopf zeigt `<Checking />` (gleicher Text wie bei Passkey-Prüfung, kein neuer Fachbegriff), ganze Zeile `aria-disabled`, nur der gesperrte Knopf bleibt gedimmt – Vorstände sehen sofort „das kam an“, ohne dass ein zufällig gesperrter Knopf mit dem wartenden verwechselt wird.
- Fehlerort: Nach Rückfrage schließt der Dialog und der Fehler erscheint konsequent unter der Knopfzeile der Karte (bzw. unter „Alle Module sichern“), mit Fokus zurück auf den auslösenden Knopf – entspricht dem Home-Assistant-Vorbild und vermeidet die alte Verwechslung „Fehler im schon geschlossenen Dialog“. Ein neuer Klick irgendwo Sinnvolles (Aktion, Alle sichern, Hinzufügen, Aktualisieren) leert die alte Meldung, kein Nachrichten-Müll beim Weiterarbeiten.
- Abgebrochene Passkey-Bestätigung: Dialog bleibt offen, keine irritierende Fehlermeldung – richtig, das war kein Fehler, sondern eine bewusste Pause.
- Terminal: Klare Regel „nur eine Stelle redet gleichzeitig“ (Dialog offen → Dialog meldet; Dialog zu → Status-Region meldet), dazu wird die Region vor jeder neuen Anfrage geleert, damit Vorleser dasselbe Ergebnis zweimal vorlesen, wenn zweimal dasselbe passiert – genau das verlangte „Ergebnis einmal vorgelesen“ ohne stilles Verschlucken bei Wiederholung.
- Hilfe `module.md` (de/en): Der Abschnitt „Starten, anhalten und sichern“ ist jetzt eine klar überfliegbare Liste (Starten/Anhalten, Sichern, Alle Module sichern, Gesperrt, Fehler) statt Fließtextblock, für Laien am Handy deutlich leichter zu scannen; kein Fakt und kein Link fehlt (Schlüssel-Link, `vos-supervisor start <id>`, Backup-Anker), de/en inhaltsgleich strukturiert.
- Texte durchgehend über i18n, keine neuen Fachbegriffe; die e2e-Schritte (`Wartet`, `Fehler nach Rückfrage`, `Hilfe`, `Ergebnis`) spiegeln genau die beschriebenen Nutzerpfade.

Urteil: OK
