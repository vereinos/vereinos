# UX-Review Runde 1
## Befunde
1. [niedrig] member-edit.tsx, Leseansicht im Bereich – Bei „nicht änderbar“ steht der Satz klein (`text-body-small`, gedämpft) unter der Liste; für ältere Mitglieder am Handy leicht zu übersehen → Satz in `text-body-medium` oder als Hinweisbox, direkt unter der Überschrift.
2. [niedrig] member-new.tsx – Ladet die Abteilungsliste nicht oder ist der Schreibbereich leer, erscheint ein Pflichtfeld ohne Auswahl, und der Fehler „Bitte wähle eine Abteilung“ lässt sich nicht beheben → eigener Hinweis „Für deinen Bereich gibt es gerade keine Abteilung zur Auswahl“ mit Neu-laden-Knopf.
3. [niedrig] members.tsx – Der Knopf heißt „Mitglied anlegen“, die Spezifikation nennt „Neues Mitglied“; Begriffe in Hilfe („Mitglied anlegen“) und Oberfläche stimmen aber überein → so lassen, nur die Spezifikation angleichen.
4. [niedrig] abteilungen.md – Die Hilfe nennt als Gründe „andere Abteilung“ und „eigenes Konto“ allgemein; das ist laut Spezifikation zulässig und nennt keinen Einzelfall. Kein Handlungsbedarf.
5. [niedrig] invite-dialog.tsx – Der Hinweis „Prüfe sie, bevor du den Link schickst“ sagt nicht, wo man die Adresse prüft; der Haken ist aus, der Link wird trotzdem angezeigt → optional „Du findest sie in den Angaben des Mitglieds“ ergänzen.

Positiv: ein Schritt, kein Assistent (laut Spezifikation); Abteilung als erstes Feld mit „(Pflicht)“, bei einer Abteilung vorausgewählt; keine doppelte Eingabe, eine Anfrage; Texte ohne Fehlercodes und ohne Grund; alle neuen Texte in de und en; HelpLinks vorhanden; Zustände (kein Recht, nicht änderbar, 403 im Wettlauf, Geburtsdatum-Recht) bedacht.
Urteil: OK
