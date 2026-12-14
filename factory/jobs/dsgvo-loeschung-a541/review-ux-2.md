# UX-Review Runde 2

## Befunde

1. [niedrig→behoben] `web/app/src/components/account-actions.tsx` (`accounts.delete.modules`) – Satz steht jetzt als letzter `<li>` in derselben Liste unter „Gelöscht werden:“, grammatisch passend zu den übrigen Punkten („alle Passkeys“, „die Authenticator-App“, …, „die Daten des Kontos in den Modulen, außer was gesetzlich aufbewahrt werden muss“). Test `accounts.test.tsx` prüft den letzten `li`. Befund 1 aus Runde 1 ist erledigt.

2. [mittel→behoben] `core/cmd/vos-core/erasure_wiring.go` (`core.erasure`, Eintrag `stuck`) – Titel jetzt „Eine Löschung ist nicht abgeschlossen“ / „N Löschungen sind nicht abgeschlossen“ statt des salopperen „hängt“. Der Handlungsvorschlag unterscheidet jetzt klar zwischen „Modul läuft nicht/antwortet nicht“ (Standardfall, der Kern probiert es weiter) und dem Fall, dass das Modul läuft und die Meldung trotzdem bleibt – dann wird ausdrücklich gesagt, dass ein Fehler im Modul vorliegt und der Anbieter informiert werden sollte. Das schließt die vorher fehlende Fehlerklasse (`status_4xx`/`5xx`/`invalid_response`) sinnvoll ein, ohne dass die Nutzerin die internen Fehlercodes kennen muss. de/en sind sprachlich parallel und in Alltagssprache. Befund 2 und 3 aus Runde 1 sind damit erledigt.

3. Neuer Eintrag `waiting` – „Löschung wartet auf ein entferntes Modul“ / „N Löschungen warten auf entfernte Module“: benennt das Problem (Modul entfernt, Daten aber behalten) und gibt eine konkrete, machbare Handlungsanweisung („Installiere es unter Module wieder. Brauchst du es nicht mehr, entferne es danach mit seinen Daten.“) – passend für Vorstände, die selten im System sind und das Modul-Menü kennen (Link führt direkt dorthin). Die Reihenfolge der Sätze (erst Ursache, dann Handlung, dann Ausweg für den Fall, dass das Modul endgültig weg soll) ist gut nachvollziehbar. Text ist auf Längen (`maxNamesLen`/`desk.MaxTextLen`) getestet (`TestErasureItemsFit`), keine Abschneide-Gefahr bei vielen/langen Modulnamen.

4. `docs/datenschutz/loeschung.md` – beschreibt den neuen Ablauf (Modul ohne Route wartet, `removed` nur nach erfolgreichem Purge, Circuit-Breaker, beide Schreibtisch-Hinweise) klar und konsistent mit den UI-Texten; Grenzen (Backup, Browser-Daten, vor dieser Version entfernte Module, Neustart während eines Purge-Auftrags, CLI-`remove --purge`) sind offen benannt. Für ehrenamtliche Admins ohne Technikhintergrund ist das zwar eher Nachschlagewerk als Alltagstext, aber als Doku zum Prüfprotokoll angemessen; keine Einwände.

5. Zustände: leer/ohne Rechte weiterhin wie in Runde 1 abgedeckt; der neue `waiting`-Zustand hat eigene Tests (`TestErasureDeskHint`, `TestPartNames`, `TestErasureItemsFit`). Kein Assistent nötig, konsistent mit Spec.

Keine neuen Befunde mit Einstufung hoch/mittel.

Urteil: OK
