# Was ein Modul zusätzlich darf

## Erlauben {#erlauben}

Manche Module brauchen mehr, als VereinOS ihnen von sich aus erlaubt. Zurzeit gibt es zwei solche Erlaubnisse:

- **Offline-Betrieb:** Das Modul arbeitet auch ohne Internet weiter, etwa die Imkerei am Bienenstand.
- **WebAssembly:** schnelle Programmteile, zum Beispiel zum Anzeigen von PDF-Dateien oder Karten.

Beides hat dasselbe Risiko: Dein Browser führt dann Teile des Moduls aus. VereinOS kann diese Teile beim Laden nicht prüfen. Deshalb fragt dich VereinOS vorher, wenn du ein Modul hinzufügst oder aktualisierst.

Stammt das Modul nicht vom VereinOS-Projekt, warnt der Dialog deutlich. **Erlauben** geht dann erst, wenn du das Häkchen setzt.

Mit **Nicht erlauben** läuft das Modul trotzdem. Es darf dann nur nicht mehr als andere Module.

## Ausschalten {#ausschalten}

In der Modulansicht steht unter **Was das Modul zusätzlich darf**, was das Modul möchte und was du erlaubt hast. Dort schaltest du eine Erlaubnis jederzeit aus (**Ausschalten**, mit Rückfrage). Oder du erlaubst sie nachträglich (**Erlauben**).

Schaltest du den Offline-Betrieb aus, startet das Modul nur noch mit Internet. Eingaben, die auf einem Gerät ohne Internet erfasst wurden, bleiben dort liegen. Sie werden gesendet, sobald das Modul dort wieder mit Internet geöffnet wird.

Du bestätigst mit deinem Passkey. Jede Änderung steht im Prüfprotokoll.

## Nach dem Kern-Update {#uebernahme}

**Der Normalfall:** [Beiträge](/hilfe/beitraege), [Vereinskasse](/hilfe/finanzen), [Imkerei](/hilfe/imkerei) und [Spenden](/hilfe/spenden) aus dem Projektkatalog behalten ihren Offline-Betrieb. VereinOS fragt dich dazu nichts. Im Ergebnis des Updates steht, für welche Module das gilt.

**Wenn die Prüfung nicht klappt:** VereinOS prüft nach dem Update, woher diese Module stammen. Klappt das nicht sofort, läuft der Offline-Betrieb noch bis zu 24 Stunden weiter. Oben in der Modulliste steht, bis wann. Klappt die Prüfung bis dahin nicht, schaltet VereinOS den Offline-Betrieb aus und sagt es dir. Du kannst ihn dann in der Modulansicht erlauben, wenn du dem Modul vertraust.

**Von Hand installiert:** Wurde eines dieser Module nicht aus dem Projektkatalog installiert, sondern von Hand am Server, ist der Offline-Betrieb aus. Er bleibt aus, bis du ihn erlaubst. Erlaube ihn nur, wenn du dem Herausgeber vertraust.

**Zu neue Version:** Braucht ein Modul eine neuere Version von VereinOS, steht das auf seiner Karte. Der Link dort führt zur Anleitung für das [Kern-Update](/hilfe/kern-update).
