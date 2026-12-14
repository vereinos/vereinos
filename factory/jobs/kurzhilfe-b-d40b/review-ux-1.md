# UX-Review Runde 1
Geprüft: 20 neue `hint.*`-Texte (de/en) und ihre Zuordnung zu den Knöpfen, gegen build.md und Diff. Texte sind kurz (höchstens 12 Wörter), sagen die Folge statt den Knopftext, nennen bei Folgen den Rückweg und halten Funktion, Zugang und Person ein. Die Abweichungen von der Spec (members.leave, notifications.signOff, broadcast.send, inbox.enterConsent, groups.removeMember, calendar.deleteEvent) sind begründet und verbessern die Wahrheit der Aussage. Die Zuordnung ist stimmig: kein Hinweis an selbsterklärenden Knöpfen, der gesperrte Passkey-Knopf zeigt den vorhandenen Grund, und „Überall abmelden“ im Menü bleibt ohne Doppelung.

## Befunde
1. [niedrig] `hint.inbox.enterConsent` – „Mit Zugang kommen Dokumente ins Postfach statt per Post“ ist verschachtelt. Es sagt nicht, dass man die Einwilligung später widerrufen kann. en lässt „statt per Post“ weg und sagt „With an account“, de sagt „Zugang“. → de: „Nur mit Unterschrift. Hat die Person einen Zugang, kommen Dokumente ins Postfach.“ en entsprechend, mit „access“ statt „account“.
2. [niedrig] `hint.security.signOutDevice` – „Auf dem Gerät“ ist in einer Zeilenliste leicht mehrdeutig. Die Wahl von „dem“ statt „diesem“ ist nachvollziehbar. → Falls der Gerätename im Knopf-Label steht, genügt das. Sonst „Auf diesem Gerät musst du dich neu anmelden“ nur für die eigene Zeile.
3. [niedrig] `hint.security.removePasskey` und `hint.dataExport.delete` – kein Rückweg genannt. Ein neuer Passkey bzw. eine neue Datei geht jederzeit. → Optional ergänzen, solange es im Limit bleibt (z. B. „Einen neuen Passkey kannst du jederzeit anlegen.“).
4. [niedrig] `hint.broadcast.send` – „Unverschicktes“ ist etwas sperrig. → „Noch nicht verschickte Mails lassen sich abbrechen.“
5. [niedrig] `hint.calendar.deleteEvent` – „Nicht rückgängig.“ ist als Satz knapp. → „Das geht nicht rückgängig.“ (de, 11 Wörter). en entsprechend „This cannot be undone.“
6. [niedrig] `hint.members.leave` – zwei Folgen in einem Satz (Zugang endet, Fristen laufen). Das ist inhaltlich korrekt und wichtig, aber dicht. → Kann bleiben. Bei Platznot den Zugang zuerst nennen, wie jetzt.

Urteil: OK
