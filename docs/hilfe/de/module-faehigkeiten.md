# Was ein Modul zusätzlich darf

## Erlauben {#erlauben}

Manche Module brauchen mehr, als VereinOS ihnen von sich aus erlaubt. Zurzeit gibt es zwei solche Fähigkeiten: **Offline-Betrieb** (das Modul arbeitet auch ohne Internet weiter, etwa die Imkerei am Bienenstand) und **WebAssembly** (schnelle Programmteile, zum Beispiel zum Anzeigen von PDF-Dateien oder Karten). Beide haben denselben Haken: Dein Browser führt dann Teile des Moduls aus, ohne dass VereinOS sie beim Laden prüfen kann. Deshalb fragt dich VereinOS beim Hinzufügen oder Aktualisieren, bevor es eine Fähigkeit erlaubt. Stammt das Modul nicht vom VereinOS-Projekt, warnt der Dialog deutlich, und **Erlauben** geht erst, wenn du das Häkchen setzt. Mit **Nicht erlauben** läuft das Modul trotzdem, nur ohne diese Fähigkeit.

## Ausschalten {#ausschalten}

Auf der Detailseite des Moduls steht unter **Was das Modul zusätzlich darf**, was es anfordert und ob es erlaubt ist. Dort schaltest du eine Fähigkeit jederzeit aus (**Ausschalten**, mit Rückfrage) oder erlaubst sie nachträglich (**Erlauben**). Schaltest du den Offline-Betrieb aus, startet das Modul nur noch mit Internet. Eingaben, die auf einem Gerät ohne Internet erfasst wurden, bleiben dort liegen und gehen hinaus, sobald das Modul dort wieder mit Internet geöffnet wird. Du bestätigst mit deinem Passkey; jede Änderung steht im Prüfprotokoll.

## Nach dem Kern-Update {#uebernahme}

Beiträge, Vereinskasse, Imkerei und Spenden aus dem Katalog des Projekts behalten ihren Offline-Betrieb beim Kern-Update ohne Rückfrage. Nach dem Update steht im Ergebnis, für welche Module das gilt. Kann VereinOS kurz nach dem Update nicht prüfen, woher sie stammen, läuft der Offline-Betrieb noch bis zu 24 Stunden weiter, und oben in der Modulliste steht, bis wann. Klappt die Prüfung bis dahin nicht, schaltet VereinOS den Offline-Betrieb aus und sagt es dir; du kannst ihn auf der Detailseite erlauben, wenn du dem Modul vertraust. Wurde eines dieser Module nicht aus dem Katalog installiert, sondern von Hand am Server, ist der Offline-Betrieb aus, bis du ihn erlaubst. Braucht ein Modul eine neuere Version von VereinOS, steht das auf seiner Karte mit einem Link zur Anleitung für das [Kern-Update](/hilfe/kern-update).
