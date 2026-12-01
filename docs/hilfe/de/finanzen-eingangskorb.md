# Eingangskorb

Im **Eingangskorb** der [Vereinskasse](/hilfe/finanzen) landen Buchungsvorschläge aus anderen Modulen, etwa Spenden-Tagessummen oder Beitragseinzüge. Die Kasse bucht nie selbst: Jeder Vorschlag wartet, bis ein Mensch ihn bucht oder ignoriert. Wie das geht, steht unter [Vorschläge entscheiden](/hilfe/finanzen-eingangskorb-entscheiden).

Ansehen kann den Eingangskorb, wer das Recht **Lesen** hat. Quellen anschließen, abholen und entscheiden darf nur, wer zusätzlich **Buchen** hat. Eine Teilkasse sieht den Eingangskorb nicht.

So kommst du hin: im Menü **Eingangskorb** tippen. Stehen im Menü mehr als fünf Ziele, findest du ihn unter **Mehr**.

## Quellen {#quellen}

Eine Quelle ist ein Modul, das Vorschläge anbietet, zum Beispiel **Spenden** oder **Beiträge**. Jede angeschlossene Quelle steht oben auf einer Karte mit:
- dem **Stichtag**,
- dem Zeitpunkt, zu dem zuletzt erfolgreich abgeholt wurde,
- der Zahl der **offenen Vorschläge** und der **offenen Konflikte**,
- einem Hinweis, wenn die Quelle gestört ist (unten unter Störungen).

Mit **Vorschläge ansehen** filterst du die Liste auf diese Quelle.

Ohne Quelle öffnet sich der Assistent **Quelle anschließen** von selbst. Später erreichst du ihn über **Quelle anschließen** oben, solange der Kern noch eine Quelle anbietet. Der Assistent hat drei Schritte: Quelle wählen, Stichtag festlegen, prüfen und **Anschließen**.

- **Später** schließt den Assistenten. Der Hinweis „Noch keine Quelle angeschlossen“ bleibt groß stehen.
- **Jetzt nicht** schließt ihn auch. Der Hinweis wird dann zu einer Zeile mit dem Knopf **Quelle anschließen**. Das merkt sich nur dieser Browser.

Eine Quelle, die der Kern gerade nicht erreicht, lässt sich trotzdem anschließen. Abholen geht erst, wenn sie wieder erreichbar ist.

## Stichtag {#stichtag}

Der Stichtag trennt Altes von Neuem: Einträge **vor** dem Stichtag hast du schon von Hand gebucht. Die Kasse holt sie zwar ab, legt sie aber sofort als **ignoriert** mit dem Grund „vor dem Stichtag“ ab. So zählt nichts doppelt.

Vorgeschlagen ist der 1. Januar des frühesten offenen Geschäftsjahres. Der Stichtag muss in einem offenen Jahr liegen. Nach dem Anschließen ist er fest.

## Abholen {#abholen}

Die Kasse holt einmal täglich von selbst ab. Mit **Jetzt abholen** auf einer Karte holst du eine Quelle sofort ab, mit **Alle abholen** oben alle. Das dauert höchstens etwa 30 Sekunden. Solange es läuft, sind die Knöpfe gesperrt.

Danach steht je Quelle eine Zeile: wie viele Vorschläge **neu** sind, wie viele gleich **ignoriert** oder durch eine neuere Fassung **ersetzt** wurden und wie viele **Konflikte** dazukamen. Steht dort „Es gibt noch mehr“, tippe **Erneut abholen**.

Es läuft immer nur ein Abholen. Nach einer Wiederherstellung der Kasse holt sie nichts ab, bis die Belegnummern im Kassenbuch bestätigt sind.

## Störungen {#stoerungen}

Klappt das Abholen nicht, nennt die Karte die Ursache und seit wann sie besteht:
- **liefert ungültige Daten:** Die Quelle schickt etwas, das nicht zum Vertrag passt. Das muss die Quelle beheben.
- **nicht erreichbar:** Das Modul antwortet nicht. Oft hilft Warten.
- **nicht mehr installiert oder ohne Vorschläge:** Das Modul fehlt oder bietet nichts mehr an.
- **vorübergehendes Problem beim Speichern auf diesem Server:** Die Kasse selbst konnte die Vorschläge nicht speichern. Das ist kein Fehler der Quelle. Hält es an, sag der Person Bescheid, die den Server betreut.
- **vom Kern als nicht erreichbar gemeldet:** Der Kern erreicht das Modul gerade nicht.
- **vom Kern nicht mehr gemeldet:** Der Kern kennt die Quelle nicht mehr.
- **Kern gerade nicht erreichbar:** Das betrifft nicht die Quelle. Die Karte zeigt den zuletzt gespeicherten Stand.

Ab dem dritten Fehlschlag in Folge bekommt die Rolle für Benachrichtigungen eine Nachricht, ohne Beträge. Der tägliche Lauf versucht es dann einmal am Tag weiter, **Jetzt abholen** geht jederzeit. Klappt ein Abholen wieder, verschwindet der Hinweis.
