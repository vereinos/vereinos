# UX-Review Runde 1
## Befunde
1. [niedrig] `returns.intro` / `ReturnDialog` – Der Dialog sagt nicht, dass die Rücklastschrift nach dem Buchen nicht zurückgenommen werden kann. Der RejectDialog nennt das, nur die MD01/AC04-Warnung tut es für das Mandat. → Einen Satz „Das lässt sich nicht rückgängig machen“ in `returns.intro` aufnehmen (de und en), falls der Server kein Storno kennt.
2. [niedrig] `returns.option` – Im Auswahlfeld ist jede Option „AM04 – Konto nicht gedeckt (Wiedereinzug möglich)“. Das wird bei 360 px abgeschnitten, die Folge geht verloren. Der Folgetext steht aber nach der Wahl darunter. → Die Folge in der Option kürzen oder den Kurztext vorn lassen. Kein Blocker.
3. [niedrig] Zahler ohne Namen – Bei genau einem Zahler steht „Die Gebühr trägt <Name>“, ohne Auswahl. Das passt. Die Kandidaten sind aber die aktuellen Zahler des Mandats, nicht die Mitglieder des Postens (bekannte Lücke, steht in „Später“). → Nur zur Kenntnis. Der Fehlertext `invalidFeeMember` führt das Mitglied schon sinnvoll.
4. [niedrig] Tag und Gebühr – Fehler am Feld erscheinen erst beim Absenden, die Spanne steht schon als Hinweis am Feld. Das ist vertretbar. → Nichts nötig.
5. [niedrig] Erfolgsmeldungen – `returns.done` und `returns.doneFee` sind klar und benennen die Folge (Posten wieder offen, Gebühr als Posten). Vorabankündigung und Wiedereinzug haben den Hinweis „sperrt das Anlegen nicht“ mit Symbol, Text und Link. → Kein Handlungsbedarf.

## Geprüft
- Assistent: Es gibt keinen Assistenten (laut Spec). „Später“ und „Jetzt nicht“ sind hier nicht nötig.
- Ablauf: Tag steht auf heute, der Zahler ist bei einem Kandidaten vorbelegt, die Gebühr hat keine Vorgabe (R8). Das Pflicht-Häkchen ist gesetzt. „Abbrechen“ ist vorhanden. Der gesperrte Knopf nennt den Grund sichtbar und per `aria-describedby`. Das gilt auch offline.
- Texte: Sie sind freundlich und ohne Jargon. Die Bankcodes stehen mit Klartext daneben. Fehlermeldungen sagen, was zu tun ist (`returnTooLate`, `feeNotConfirmed`, `feeNotAllowed`, `recollectInvalid`). Alles geht über i18n. Die Hilfe-Anker `#ruecklastschrift` und `#wiedereinzug` sind verlinkt und stehen mit je 56 Zeilen unter dem Limit.
- Zustände: leer (Abschnitt Wiedereinzug und Warnungen fehlen ohne Daten), lädt (Platzhalter in der Vorschau, „Anlegen“ gesperrt), Fehler (409 lädt neu, Dialog bleibt offen), ohne Recht (Knopf fehlt, Angabe „Zurückgebucht am“ bleibt sichtbar) und offline sind bedacht. Die Warnung bei MD01/AC04 hat Symbol und Text. Bei MD01 ist der Gebührenteil ausgeblendet und der Grund genannt.
- Ohne KI: nicht betroffen. CLI: nicht betroffen.

Urteil: OK
