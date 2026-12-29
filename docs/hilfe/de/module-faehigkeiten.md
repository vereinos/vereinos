# Was ein Modul zusätzlich darf

## Erlauben {#erlauben}

Manche Module brauchen mehr, als VereinOS ihnen von sich aus erlaubt. Zurzeit gibt es zwei solche Erlaubnisse:

- **Offline-Betrieb:** Das Modul arbeitet auch ohne Internet weiter, etwa die Imkerei am Bienenstand.
- **WebAssembly:** schnelle Programmteile, zum Beispiel zum Anzeigen von PDF-Dateien oder Karten.

Beides hat dasselbe Risiko: Dein Browser führt dann Teile des Moduls aus. VereinOS kann diese Teile beim Laden nicht prüfen. Deshalb fragt dich VereinOS vorher, wenn du ein Modul hinzufügst oder aktualisierst.

Stammt das Modul nicht aus dem Katalog von VereinOS, warnt der Dialog deutlich. **Erlauben** geht dann erst, wenn du das Häkchen setzt. Der Dialog nennt den Grund:

- **Anderer Herausgeber:** Er steht mit Namen da. Erlaube es nur, wenn du ihm vertraust.
- **Von Hand am Server installiert:** VereinOS kann nicht prüfen, wer das Modul gebaut hat. Frag die Person, die den Server betreut, woher es kommt.
- **Herkunft nicht prüfbar:** VereinOS weiß nicht, woher diese Version stammt. Das kommt bei Modulen vor, die schon länger installiert sind. Nach dem nächsten Update des Moduls aus dem Katalog von VereinOS ist die Herkunft bekannt.

Mit **Nicht erlauben** läuft das Modul trotzdem. Es darf dann nur nicht mehr als andere Module.

## Ausschalten {#ausschalten}

In der Modulansicht steht unter **Was das Modul zusätzlich darf**, was das Modul möchte und was du erlaubt hast. Dort schaltest du eine Erlaubnis jederzeit aus (**Ausschalten**, mit Rückfrage). Oder du erlaubst sie nachträglich (**Erlauben**).

Schaltest du den Offline-Betrieb aus, startet das Modul nur noch mit Internet. Eingaben, die auf einem Gerät ohne Internet erfasst wurden, bleiben dort liegen. Sie werden gesendet, sobald das Modul dort wieder mit Internet geöffnet wird.

Hast du etwas für ein Modul aus dem Katalog von VereinOS erlaubt, gilt das nur, solange es von dort stammt. Wird es später von Hand am Server ersetzt, nimmt VereinOS die Erlaubnis zurück. Dasselbe passiert, wenn du es auf eine Version zurücksetzt, die von Hand installiert war. Du kannst sie dann neu erlauben, mit der Warnung.

Du bestätigst mit deinem Passkey. Jede Änderung steht im Prüfprotokoll.

## Nach dem Kern-Update {#uebernahme}

**Der Normalfall:** [Beiträge](/hilfe/beitraege), [Vereinskasse](/hilfe/finanzen), [Imkerei](/hilfe/imkerei) und [Spenden](/hilfe/spenden) aus dem Katalog von VereinOS behalten ihren Offline-Betrieb. VereinOS fragt dich dazu nichts. Im Ergebnis des Updates steht, für welche Module das gilt.

**Wenn die Prüfung nicht klappt:** VereinOS prüft nach dem Update, woher diese Module stammen. Klappt das nicht sofort, läuft der Offline-Betrieb noch bis zu 24 Stunden weiter. Oben in der Modulliste steht, bis wann. Klappt die Prüfung bis dahin nicht, schaltet VereinOS den Offline-Betrieb aus und sagt es dir. Du kannst ihn dann in der Modulansicht erlauben, wenn du dem Modul vertraust.

**Von Hand installiert:** Wurde eines dieser Module nicht aus dem Katalog von VereinOS installiert, sondern von Hand am Server, ist der Offline-Betrieb aus. Er bleibt aus, bis du ihn erlaubst. Dasselbe gilt, wenn VereinOS nicht prüfen kann, woher das Modul stammt. Erlaube ihn nur, wenn du weißt, woher das Modul kommt.

**Zu neue Version:** Braucht ein Modul eine neuere Version von VereinOS, steht das auf seiner Karte. Der Link dort führt zur Anleitung zum [Update von VereinOS](/hilfe/kern-update#einzelner-server).

## Mitglieder beim Einlesen {#einlesen}

Nimmt ein Modul [Listen aus einer Tabelle](/hilfe/import#listen) an, in denen Mitglieder vorkommen, steht auf seiner Seite der Abschnitt **Mitglieder beim Einlesen**. Dort erlaubst du je Liste, dass das Modul eine Kennung für diese Mitglieder bekommt, oder nimmst das zurück. **Erlaubnis zurücknehmen** wirkt sofort für das nächste Einlesen; was schon eingelesen ist, bleibt im Modul. Steht dort „Nicht erlaubt“, obwohl du es erlaubt hast, kann VereinOS gerade nicht prüfen, woher das Modul kommt: Sieh in ein paar Minuten noch einmal nach. Nach dem Zurückspielen eines Backups gelten die Erlaubnisse von damals wieder.
