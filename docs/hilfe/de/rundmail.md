# Rundmail

Unter **Verwaltung → Rundmail** schreibst du allen Mitgliedern einer Abteilung (mit ihren Unterabteilungen), einer Gruppe oder – als Pflichtmitteilung – allen Mitgliedern. Dafür brauchst du das Recht **Rundmail senden**. Hast du es nur für eine Abteilung, kannst du nur an sie und ihre Unterabteilungen schreiben. Gruppen gehen nur mit dem Recht für den ganzen Verein.

## Schreiben {#schreiben}

So geht es:

1. Wähle die Abteilung oder Gruppe.
2. Schreib Betreff und Text. Nur Text, keine Bilder oder Anhänge.
3. Sieh dir die Vorschau an: wie viele Mitglieder die Rundmail bekommen, wie vielen eine Adresse fehlt und wie viele Rundmails abbestellt haben. Erst **Senden** verschickt etwas. VereinOS fragt dann noch einmal nach deinem Passkey oder Code.

Jedes Mitglied bekommt eine eigene E-Mail, niemand sieht die Adressen der anderen. Ausgetretene Mitglieder bekommen nichts. VereinOS schickt so schnell, wie es unter [Wie schnell VereinOS sendet](/hilfe/e-mail#drosselung) eingestellt ist (sonst 20 E-Mails pro Minute); bei vielen Empfängern dauert es also eine Weile. Ist der Server kurz gestört, versucht VereinOS es später noch einmal; die Liste zeigt dann, ab wann. Unten auf der Seite siehst du, wie weit der Versand ist, und kannst ihn anhalten oder abbrechen. Bricht der Versand ab, zählen alle noch nicht verschickten E-Mails als fehlgeschlagen; die Zahlen können dann zusammen mehr ergeben als die Empfänger beim Anlegen. Betreff und Text löscht VereinOS, sobald der Versand vorbei ist.

## Anhalten und Fortsetzen {#anhalten}

Fällt dir nach dem Senden ein Fehler auf, drück beim Lauf **Anhalten**. Die E-Mail, die in dem Moment rausgeht, geht noch zu Ende, danach wartet die Rundmail und trägt das Kennzeichen **Angehalten**. Mit **Fortsetzen** geht sie weiter, wo sie war; niemand bekommt sie doppelt. Willst du sie gar nicht mehr senden, drück **Abbrechen**, das geht auch bei einer angehaltenen Rundmail. Anhalten und Fortsetzen darf, wer die Rundmail auch abbrechen darf: wer sie gesendet hat oder das Recht **Rundmail senden** für den ganzen Verein hat. Eine angehaltene Rundmail zählt bei den höchstens 3 wartenden mit. Bleibt sie 30 Tage angehalten, bricht VereinOS sie ab und löscht Betreff und Text.

## Abmelden {#abmelden}

Unter jeder Rundmail steht ein Link **Keine Rundmails mehr bekommen**. Wer ihn öffnet und auf den Knopf drückt, bekommt keine Rundmails mehr. Mitglieder mit Zugang schalten Rundmails auch selbst unter **Mein Zugang → Meine Daten** ab und wieder an; nur so lässt sich die Abbestellung zurücknehmen. Am Mitglied siehst du, seit wann es Rundmails abbestellt hat.

Ruft ein Mitglied an oder sagt es im Training, dass es keine Rundmails mehr will, trägst du das mit dem Recht **Mitglieder ändern** am Mitglied ein: **Rundmails abbestellen (auf Wunsch des Mitglieds)**. Hast du das Recht nur für eine Abteilung, geht das für alle Mitglieder dieser Abteilung, auch für Mitglieder mit Zugang; die können es selbst unter **Meine Daten** wieder aufheben. Danach bekommt das Mitglied nur noch Pflichtmitteilungen. Die Abbestellung gilt für alle Rundmails des Vereins, auch für die Rundmails anderer Abteilungen. Eine solche Abbestellung der Verwaltung hebt nur jemand mit dem Recht **Mitglieder ändern** für den ganzen Verein wieder auf (**Abbestellung aufheben**, mit erneuter Bestätigung), etwa wenn sie versehentlich eingetragen wurde. Hat das Mitglied selbst abbestellt (Link oder Meine Daten), kann nur das Mitglied das zurücknehmen.

## Pflichtmitteilung {#pflicht}

Einladungen zur Mitgliederversammlung und andere Mitteilungen, die die Satzung vorschreibt, müssen alle Mitglieder erreichen. Hast du das Recht **Rundmail senden** für den ganzen Verein, schaltest du dafür **Pflichtmitteilung** ein und wählst **Alle Mitglieder**. Dann bekommen auch Mitglieder die E-Mail, die Rundmails abbestellt haben; unter der E-Mail steht, warum. (Rechtsgrundlage ist die Mitgliedschaft nach Art. 6 Abs. 1 lit. b DSGVO, deshalb gilt die Abbestellung hier nicht.) Nutze das nur für solche Mitteilungen: Wer es sendet, steht im Prüfprotokoll. Mitgliedern ohne Adresse schickst du die Einladung bitte auf dem Weg, den die Satzung vorsieht. Vor dem Senden sagt VereinOS dir, wie viele Mitglieder abbestellt haben und die Mitteilung trotzdem bekommen.

**Pflichtmitteilung an eine Abteilung.** Verlangt die Satzung oder die Abteilungsordnung eine Mitteilung an eine Abteilung, etwa die Einladung zur Abteilungsversammlung, geht das auch ohne das Recht für den ganzen Verein: Nur mit dem Recht **Pflichtmitteilungen senden** und nur an deine Abteilungen, für die du auch **Rundmail senden** hast. Der Verein vergibt dieses Recht bewusst, keine Funktion hat es von selbst. Dann erscheint der Schalter **Pflichtmitteilung**, und als Ziel gibt es nur diese Abteilungen, keine Gruppen und nicht **Alle Mitglieder**. Im zweiten Schritt trägst du die **Grundlage** ein, etwa „§ 9 Abteilungsordnung“. Sie steht im Prüfprotokoll; schreib deshalb keine Namen oder anderen Angaben zu Personen hinein. Unter der E-Mail steht dann, dass die Mitteilung nach Satzung oder Abteilungsordnung kommt. Hast du **Pflichtmitteilungen senden**, aber für keine Abteilung zusammen mit **Rundmail senden**, fehlt der Schalter; die Seite sagt dir dann, warum.

## Auf der Kommandozeile {#kommandozeile}

Wer lieber im Terminal arbeitet, etwa im Web-Terminal, sendet Rundmails mit `vos mail broadcast`. Den Text liest `vos` aus einer Datei (oder mit `-` von der Eingabe), nie aus der Befehlszeile. Der Betreff steht dagegen in der Befehlszeile und bleibt im Verlauf des Terminals: Schreib deshalb keine Namen oder anderen Angaben zu Personen hinein. Zuerst zeigt `vos` dieselben Zahlen wie die Vorschau. Gesendet wird erst mit `--yes`; ohne `--yes` sendet `vos` nichts und endet mit dem Exit-Code 2, `--dry-run` zeigt nur die Zahlen. Mit `--yes` fragt VereinOS wie im Browser noch einmal nach deinem Code. Nimm für den Text dann lieber eine Datei statt `-`: Ist die Eingabe schon vom Text belegt, kann `vos` den Code nicht mehr lesen. `vos mail broadcasts` zeigt die Läufe, `vos mail pause`, `resume` und `cancel` halten an, setzen fort oder brechen ab. Es gelten dieselben Rechte und Grenzen wie im Browser.

## Grenzen {#grenzen}

Pro Tag kannst du höchstens 5 Rundmails senden, an höchstens 2 000 Mitglieder je Rundmail, und es warten höchstens 3 gleichzeitig.

Ein Postfach des Vereins braucht es dafür, siehe [E-Mail-Postfach](/hilfe/e-mail).
