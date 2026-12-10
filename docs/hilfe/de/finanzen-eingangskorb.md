# Eingangskorb

Im **Eingangskorb** der [Vereinskasse](/hilfe/finanzen) landen Zahlungen aus anderen Modulen, etwa Spenden-Tagessummen oder Beitragseinzüge. Du prüfst sie und übernimmst sie in die Kasse. Die Kasse bucht nie selbst: Jeder Vorschlag wartet, bis ein Mensch ihn bucht oder ignoriert. Wie das geht, steht unter [Vorschläge entscheiden](/hilfe/finanzen-eingangskorb-entscheiden).

Ansehen kann den Eingangskorb, wer das Recht **Lesen** hat. Quellen anschließen, abholen und entscheiden darf nur, wer zusätzlich **Buchen** hat. Eine Teilkasse sieht den Eingangskorb nicht.

So kommst du hin: im Menü **Eingangskorb** tippen. Stehen im Menü mehr als fünf Ziele, findest du ihn unter **Mehr**. Warten Vorschläge oder offene Konflikte, steht auf der **Übersicht** und im **Kassenbuch** eine Zeile mit ihrer Zahl und dem Knopf **Zum Eingangskorb**.

## Quellen {#quellen}

Eine Quelle ist ein Modul, das Vorschläge anbietet, zum Beispiel **Spenden** oder **Beiträge**. Jede angeschlossene Quelle steht oben auf einer Karte mit:
- dem **Stichtag**,
- dem Zeitpunkt, zu dem zuletzt erfolgreich abgeholt wurde,
- der Zahl der **offenen Vorschläge** und der **offenen Konflikte**,
- einem Hinweis, wenn die Quelle gestört ist (unten unter Störungen).

Mit **Vorschläge ansehen** filterst du die Liste auf diese Quelle. Brauchst du eine Quelle nicht mehr, kannst du sie [trennen](/hilfe/finanzen-eingangskorb-trennen#trennen) und später wieder anschließen.

Ohne Quelle öffnet sich der Assistent **Quelle anschließen** von selbst. Er hat drei Schritte: Quelle wählen, Stichtag festlegen, prüfen und **Anschließen**.

- **Später** schließt den Assistenten und merkt sich auf diesem Gerät die gewählte Quelle und den Stichtag. Ein Hinweis mit **Weitermachen** bleibt stehen und öffnet den Assistenten dort, wo du aufgehört hast.
- **Jetzt nicht** schließt ihn und blendet den Hinweis aus. Über **Quelle anschließen** oben startest du den Assistenten jederzeit neu.

Gemerkt werden nur das Modul und das Datum, keine Daten von Personen. Eine Quelle, die gerade nicht erreichbar ist, lässt sich trotzdem anschließen. Abholen geht erst, wenn sie wieder erreichbar ist.

## Stichtag {#stichtag}

Der Stichtag trennt Altes von Neuem: Einträge **vor** dem Stichtag hast du meist schon von Hand gebucht. Die Kasse holt sie zwar ab, schlägt sie aber nicht vor. Du findest sie unter dem Filter **Ignoriert** mit dem Grund „vor dem Stichtag“. So zählt nichts doppelt.

Vorgeschlagen ist der 1. Januar des frühesten offenen Geschäftsjahres. Der Stichtag muss in einem offenen Jahr liegen. Bist du unsicher, wähle ihn lieber früher: Einen Vorschlag zu viel ignorierst du mit „schon von Hand gebucht“.

Der Stichtag lässt sich ändern, solange von der Quelle nichts gebucht oder verknüpft ist. Eine stornierte Buchung zählt weiter mit: Dann steht er fest. Steht er fest, sagt die Karte der Quelle, warum. Ist nur verknüpft und nichts gebucht, wird er wieder änderbar, sobald du die letzte [Verknüpfung löst](/hilfe/finanzen-eingangskorb-verknuepfen#loesen). Vor der ersten Buchung erinnert dich die Seite des Vorschlags daran.

Zum Ändern tippst du auf der Karte der Quelle **Stichtag ändern** und wählst den neuen Tag. **Folgen anzeigen** nennt, was sich in der Liste ändert, noch ohne etwas zu ändern. Erst mit **Stichtag ändern** gilt der neue Tag; was du selbst ignoriert hast, bleibt ignoriert.

- **Später:** Offene Vorschläge vor dem neuen Tag stehen danach unter **Ignoriert** mit „vor dem Stichtag“.
- **Früher:** Einträge ab dem neuen Tag kommen wieder als offene Vorschläge, außer die Quelle hat sie ersetzt oder storniert.

Vollständig ist die Liste nach dem nächsten Abholen: Dabei liest die Kasse alle Einträge der Quelle noch einmal, doppelt kommt nichts. Das geschieht einmal am Tag von selbst, mit **Jetzt abholen** sofort.

## Abholen {#abholen}

Die Kasse holt einmal täglich von selbst ab. Mit **Jetzt abholen** auf einer Karte holst du eine Quelle sofort ab, mit **Alle abholen** oben alle. Das dauert höchstens etwa 30 Sekunden. Solange es läuft, sind die Knöpfe gesperrt.

Danach steht je Quelle eine Zeile: wie viele Vorschläge **neu** sind, wie viele gleich **ignoriert** oder durch einen neueren Stand **ersetzt** wurden und wie viele **Konflikte** dazukamen. Steht dort „Es gibt noch mehr“, tippe **Erneut abholen**.

Es läuft immer nur ein Abholen. Nach einer Wiederherstellung der Kasse holt sie nichts ab, bis die Belegnummern im Kassenbuch bestätigt sind.

## Störungen {#stoerungen}

Klappt das Abholen nicht, nennt die Karte die Ursache, seit wann sie besteht und was zu tun ist:
- **nicht erreichbar:** Das Modul antwortet nicht. Hole später erneut ab. Hält es an, sag der Administration Bescheid; sie prüft, ob das Modul läuft.
- **liefert ungültige Daten:** Das Modul schickt Daten, die die Kasse nicht lesen kann. Hier kannst du nichts tun; die Administration sollte das Modul aktualisieren.
- **nicht mehr installiert oder abgeschaltet:** Die Administration kann das Modul wieder installieren oder einschalten.
- **Problem beim Speichern auf diesem Server:** Die Kasse selbst konnte die Vorschläge nicht speichern. Das ist kein Fehler der Quelle. Hole später erneut ab; hält es an, sag der Administration Bescheid.
- **System gerade nicht erreichbar:** Das betrifft nicht die Quelle. Die Karte zeigt den zuletzt gespeicherten Stand. Probier es in ein paar Minuten noch einmal.

Bis die Störung behoben ist, kommen keine neuen Vorschläge; die bisherigen bleiben. Ab dem dritten Fehlschlag in Folge bekommt die Funktion für Benachrichtigungen eine Nachricht, ohne Beträge. Der tägliche Lauf versucht es einmal am Tag weiter, **Jetzt abholen** geht jederzeit. Klappt ein Abholen wieder, verschwindet der Hinweis.
