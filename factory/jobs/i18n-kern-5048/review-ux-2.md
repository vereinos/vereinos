# UX-Review Runde 2

## Befunde

Keine. Beide Befunde aus Runde 1 sind behoben:

- UX 1 [mittel, Runde 1]: `leave()` wartet jetzt auf `storeLanguage(action)`, bevor `storeWizard`/`navigate` laufen. Schlägt das Speichern fehl, bleibt der Assistent auf Schritt „Sprache wählen“, der Hinweis ist sichtbar, und erst ein zweiter Klick auf dieselbe Aktion („Später“/„Jetzt nicht“) geht ohne Konto weiter. Damit erreicht die Fehlermeldung die ungeduldigen Erstnutzer, die diesen Pfad nehmen, statt ins Leere zu laufen. Tests per `it.each` für Weiter/Später/Jetzt nicht decken den ersten und zweiten Klick ab.
- UX 2 [niedrig, Runde 1]: Auch „Weiter“ wartet jetzt (`submit()` ruft `storeLanguage(...).then((ok) => ok && goTo(1))`); der Hinweis erscheint auf dem Sprach-Schritt selbst, nicht mehr verspätet auf „Dein Verein“. Der Text benennt mit `{{action}}` ausdrücklich die zu wiederholende Aktion.

Die Lösung bleibt im Sinne der Spec nicht dauerhaft blockierend: ein zweiter Klick auf dieselbe Aktion geht immer weiter, wie beim bestehenden Muster für den ungespeicherten Vereinsnamen. Während des Wartens ist das Formular über `aria-disabled`/`busy` gesperrt und zeigt „wird gespeichert“ (`clubWizard.saving`) – für Mobilnutzer auf langsamer Verbindung keine stille Wartezeit ohne Rückmeldung.

Texte: neuer Schlüssel `clubWizard.language.saveFailed` mit `{{action}}` ist klar, nennt die zu wiederholende Schaltfläche beim Namen, ohne Fachjargon, über i18n in de/en gepflegt und sprachlich konsistent mit den Button-Beschriftungen (`clubWizard.next/later/notNow`). Eine neue Sprachwahl löscht Hinweis und Fehlerzustand (`chooseLanguage`), sodass kein veralteter Fehler nach einer Korrektur stehen bleibt.

## Nicht betroffen
- Oberfläche außerhalb des Einrichtungsassistenten, CLI, Go-Fehlermeldungen des Kerns, `docs/hilfe` – von diesem Commit nicht berührt.

## Positives
- `aria-disabled`-Sperre und `clubWizard.saving`-Text während des Wartens verhindern Doppelklicks und geben Rückmeldung ohne Rückfrage.
- Rückgängig-ähnliches Verhalten erhalten: zweiter Klick auf dieselbe Aktion geht ohne erneute Rückfrage weiter.

Urteil: OK
