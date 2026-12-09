# Funktionen und Rechte

Eine Funktion ist eine Aufgabe im Verein, zum Beispiel Kassenwart. In VereinOS bekommt niemand Rechte direkt: Eine **Funktion** wie „Kassenwart“ bündelt Rechte, und Personen mit Zugang bekommen Funktionen. Wer keine Funktion hat, kann nichts sehen oder ändern. Du findest die Funktionen unter **Verwaltung → Funktionen**. Zum Anlegen, Ändern und Löschen brauchst du das Recht „Funktionen vergeben, entziehen und verwalten“; ohne es ist die Seite nur zu lesen. Vergeben und entziehen kannst du Funktionen bei den **Zugängen**.

## Fertige Funktionen {#vorlagen}

Oben auf der Seite **Funktionen** stehen fertige Funktionen. Jede Karte sagt, für wen sie gedacht ist und was sie kann. **Funktion anlegen** legt sie mit einem Klick an; vergeben kannst du sie danach bei den **Zugängen**. Installierte Module ergänzen eine fertige Funktion von selbst um ihre Rechte, etwa das Kassenbuch beim Kassenwart.

| Funktion | Für wen | Kann |
|---|---|---|
| Vorsitz | Vorsitzende und Stellvertretung | Mitglieder sehen und ändern, Funktionen und Zugänge vergeben, Gruppen und Abteilungen verwalten, Rundmails und Pflichtmitteilungen senden, Termine pflegen; mit Finanzen das Kassenbuch ansehen und Freigaben als zweite Person bestätigen |
| Kassenwart | Kasse, Beiträge und Spenden | nur mit den Modulen Finanzen, Beiträge oder Spenden: Kassenbuch führen, Beiträge einziehen, Spenden bestätigen; Mitglieder nur über das Beitragsmodul. Freigaben bestätigt nicht der Kassenwart, sondern eine zweite Person, etwa der Vorsitz |
| Schriftführung | Ein- und Austritte, Listen, Rundmails | Mitglieder sehen, anlegen und ändern, Gruppen verwalten, Rundmails senden |
| Abteilungsleitung | Leitung einer einzelnen Abteilung | Mitglieder sehen und ändern und Rundmails senden, nur für ihre Abteilung |
| Abteilungskassierer | Kasse einer Abteilung | nur mit Finanzen: die zugeordneten Teilkassen |
| Kassenprüfung | prüft die Kasse | nur mit Finanzen, Beiträgen oder Spenden: Kassenbuch und Belege ansehen, Prüfvermerk unterschreiben |

Kassenwart, Abteilungskassierer und Kassenprüfung bekommen ihre Rechte nur aus Modulen. Ist keines installiert, ist **Funktion anlegen** gesperrt; die Karte sagt, welcher Baustein fehlt, und **Zu den Modulen** führt dorthin, wo du ihn hinzufügst. Gibt es eine Funktion schon, aber ihr fehlen Rechte, heißt der Knopf **Funktion ergänzen**: Die Karte zählt auf, was dazukommt, und für wie viele Personen es sofort wirkt; rückgängig machst du es nur von Hand unter **Funktion anpassen**. Ist die Funktion mit einer Gruppe nach Regel verbunden und kommt ein Recht für Funktionen oder Zugänge dazu, fragt VereinOS wie beim [Verbinden mit Gruppen](#gruppen) nach, für wie viele Personen es gilt. Die Abteilungsleitung vergibst du bei den Zugängen mit **Nur für eine Abteilung**. Technik wie Domain, Module, Datenschutzanfragen oder KI ist in keiner fertigen Funktion; dafür gibt es die Administration oder eine eigene Funktion. Auch hier gilt: Du kannst nur anlegen oder ergänzen, was du selbst darfst (siehe [Niemand vergibt mehr, als er selbst hat](#ausweitung)).

**Geld.** Karten von Funktionen, die buchen, Beiträge einziehen oder Teilkassen führen, sagen: Hier geht es um Geld. Vergib sie nur an Personen, die der Verein dafür bestimmt hat. Ist in der Kasse das [Vier-Augen-Prinzip](/hilfe/finanzen-vier-augen) an, bestätigt eine zweite Person Freigaben; unter den fertigen Funktionen darf das nur der Vorsitz („Freigaben als zweite Person bestätigen“), nicht der Kassenwart.

**Chat** steht in keiner Liste „Kann“: Er braucht keine Funktion und ist für alle mit Zugang da, nur nicht für Gäste.

## Funktion anpassen {#anpassen}

Unter den fertigen Funktionen stehen die **Funktionen des Vereins**. Jede Karte sagt in Alltagssprache, was die Funktion kann; die technischen Kennungen stehen nur unter **Details**. **Wer hat diese Funktion?** zeigt, wer sie direkt, nur für eine Abteilung oder über eine Gruppe hat, mit Links zum Mitglied und zur Gruppe; Namen siehst du nur, wenn du Zugänge ansehen darfst, sonst nur die Zahl. **Funktion anpassen** öffnet die Seite mit den drei Schritten unten; danach zeigt die Karte gleich die neue Liste.

## Eigene Funktion anlegen {#anlegen}

**Eigene Funktion anlegen** öffnet eine eigene Seite mit drei Schritten: **Name**, **Rechte** und **Zusammenfassung**. Mit **Weiter** und **Zurück** wechselst du zwischen den Schritten; erst **Speichern** im letzten Schritt legt die Funktion an. **Abbrechen** fragt nach, wenn du schon etwas geändert hast. Im ersten Schritt gibst du einen Namen ein. Den Namen siehst du überall, du kannst ihn später ändern. Unter **Details** steht die Kennung, mit der VereinOS die Funktion intern führt. Sie wird aus dem Namen vorgeschlagen, etwa `uebungsleitung-jugend` für „Übungsleitung Jugend“; meist musst du sie nicht anfassen. Du kannst sie bis zum Speichern ändern, danach ist sie fest. Sie hat 2 bis 32 Zeichen: Kleinbuchstaben, Ziffern und Bindestriche, am Anfang ein Buchstabe. Ist sie schon vergeben, öffnet VereinOS die Details und sagt es am Feld.

## Rechte wählen {#rechte}

Die Rechte stehen in Bereichen: zuerst **Verein (Kern)**, dann je installiertem Modul ein Bereich mit dem Namen des Moduls. Die Bereiche sind zu Beginn zugeklappt; im Kopf steht, wie viele Rechte schon ausgewählt sind. Je Recht steht ein kurzer Titel und darunter, was es erlaubt. Wähle nur, was für die Aufgabe nötig ist. **Rechte bearbeiten** öffnet dieselbe Seite für eine bestehende Funktion; dort kannst du auch den Namen ändern, die Kennung bleibt. Wer die Funktion hat, bekommt die neuen Rechte sofort nach dem Speichern. Hat ein Modul für ein Recht keinen Namen, steht dort „Ein weiteres Recht (unter „Details“)“. Die technischen Kennungen der Rechte stehen am Ende jedes Bereichs unter **Details**, für den, der sie braucht. Rechte eines Moduls, das nicht mehr installiert ist, stehen unter **Rechte entfernter Module**. Sie bleiben gespeichert und wirken wieder, wenn das Modul zurückkommt.

Die eingebaute Funktion **Administration** hat alle Rechte, auch die künftig installierter Module, außer „KI-Anwendungen verbinden“. Sie lässt sich weder ändern noch löschen.

## Rechte, die andere brauchen {#voraussetzungen}

Manche Rechte ergeben nur mit einem anderen Sinn: Wer Mitglieder ändern darf, muss sie auch lesen können. Unter so einem Recht steht „Benötigt: …“. Kreuzt du es an, wählt VereinOS die benötigten Rechte gleich mit aus; in der Zusammenfassung sind sie als „automatisch ergänzt“ markiert. Willst du ein Recht abwählen, das andere ausgewählte Rechte brauchen, fragt VereinOS nach und nennt sie: Du kannst sie mit abwählen oder abbrechen. Ein Recht bringt dabei nichts Verstecktes mit; die Funktion hat genau die Rechte, die du siehst. Module legen selbst fest, welche ihrer Rechte zusammengehören.

Ältere Funktionen können ein Recht ohne das benötigte haben. Sie funktionieren weiter wie bisher. Öffnest du so eine Funktion, ergänzt VereinOS die fehlenden Rechte und sagt es dir; mit **Speichern** werden sie übernommen. Eine neue Lücke lässt VereinOS nicht zu, auch nicht beim [Transport](/hilfe/transport).

## Niemand vergibt mehr, als er selbst hat {#ausweitung}

Damit sich niemand selbst mehr Rechte verschaffen kann, gilt: Du kannst einer Funktion nur Rechte geben oder nehmen, die du selbst hast. Andere Rechte sind ausgegraut, daneben steht „Du hast dieses Recht selbst nicht“. Eine Funktion mit Rechten, die du nicht hast, kannst du weder ändern noch umbenennen oder löschen; die Knöpfe sind aus und nennen den Grund. Wer die Administration hat, darf alles. Jede Änderung musst du mit Passkey oder Code bestätigen, wenn deine letzte Anmeldung länger als zehn Minuten her ist. Entscheidend ist immer die Prüfung im Kern; die Seite erklärt sie nur.

## Vorgeschlagene Funktionen {#vorgeschlagene-rollen}

Module können beim Hinzufügen oder Aktualisieren Funktionen vorschlagen (siehe [Vorgeschlagene Funktionen](/hilfe/module#vorgeschlagene-rollen)). Was du dort auswählst, legt VereinOS hier an oder ergänzt eine bestehende Funktion um die Rechte des Moduls; danach sind es ganz normale Funktionen, die du umbenennen, ändern und löschen kannst. Es gelten dieselben Regeln wie von Hand, und niemand bekommt eine Funktion dabei zugewiesen. Das Prüfprotokoll vermerkt solche Funktionen mit dem Modul, das sie vorgeschlagen hat. Entfernst du das Modul, bleiben die Funktionen.

## Funktionen über Gruppen {#gruppen}

Eine Funktion lässt sich mit einer [Gruppe](/hilfe/gruppen) verbinden, etwa „Übungsleitung“ mit der Gruppe „Übungsleiter Fußball“. Dann hat jedes Mitglied mit Zugang, das heute in der Gruppe ist, die Funktion, ohne dass du sie einzeln vergibst. Kommt jemand in die Gruppe, bekommt er die Funktion; geht er, verliert er sie. Mit dem Austrittstag endet sie, wie jede andere Funktion.

**Verbinden und trennen.** Öffne die Funktion mit **Rechte bearbeiten** und klappe im Schritt **Rechte** den Bereich **Gruppen** auf. Dort stehen die verbundenen Gruppen mit ihrer Art und „wirkt für N Personen“: So viele Personen erreicht die Funktion über diese Gruppe heute oder später. **Gruppe hinzufügen** mit **Verbinden** verbindet eine weitere Gruppe, **Trennen** nimmt die Verbindung wieder weg. Beides gilt sofort, ohne **Speichern**, und braucht wie jede Änderung an Funktionen eine frische Bestätigung. Neue Funktionen bekommen Gruppen erst nach dem ersten Speichern. Die Administration lässt sich mit keiner Gruppe verbinden, sie wird immer direkt vergeben. Ohne das Recht „Gruppen ansehen“ siehst du nur, mit wie vielen Gruppen die Funktion verbunden ist, und kannst keine verbinden. Es gelten dieselben Regeln wie beim Vergeben: Verbinden und trennen kann nur, wer alle Rechte der Funktion selbst hat.

**Bestätigung der Reichweite.** Hat die Funktion das Recht „Funktionen verwalten“ oder ein Recht für Zugänge, und ist die Gruppe eine Gruppe nach Regel, fragt VereinOS in einem rot hervorgehobenen Dialog nach: „Diese Funktion wirkt dann für N Personen“, mit den Rechten, um die es geht. Erst **Für N Personen freigeben** verbindet die Funktion. Dasselbe gilt, wenn so ein Recht neu an eine Funktion kommt, die schon mit einer Gruppe nach Regel verbunden ist. Grund: Eine Regel wächst, ohne dass jemand eine Person auswählt. Ändert sich die Zahl, während der Dialog offen ist, zeigt er die neue Zahl. **Abbrechen** ändert nichts. Ein [Transport](/hilfe/transport) kann das nicht bestätigen und lehnt ab; ergänze das Recht dann hier.

**Herkunft.** Bei den **Zugängen** klappt **Warum hat … diese Funktionen?** alle Funktionen einer Person auf, mit „direkt“, „über Gruppe …“ oder beidem. Auf der Seite eines Mitglieds steht dasselbe unter **Zugang**. Ohne das Recht „Gruppen ansehen“ steht dort nur „über eine Gruppe“. Die Chips der Funktionen bei den Zugängen zeigen weiter nur die direkt vergebenen Funktionen. Entziehst du eine direkte Funktion, die die Person auch über eine Gruppe hat, sagt dir die Rückfrage, dass sie über die Gruppe bleibt.

## Funktion für eine Abteilung {#abteilung}

Eine Funktion lässt sich auch **nur für eine Abteilung** vergeben, etwa „Abteilungsleitung“ nur für „Fußball“. Sie gilt dann für die Abteilung samt ihren Unterabteilungen („Fußball / Jugend“).

**Was sie darf.** Mit dem Recht „Mitglieder lesen“ sieht die Person unter **Mitglieder** nur die Mitglieder dieser Abteilungen, oben steht „Du siehst die Mitglieder von: …“. Den Weg dorthin zeigt das App-Raster oben: **Apps → Verwaltung → Mitglieder**. Mitglieder anderer Abteilungen, ehemalige Mitglieder, Gruppen und Geburtsdaten sieht sie nicht. Mit „Mitglieder ändern“ legt sie Mitglieder ihrer Abteilungen an und ändert sie, aber keine Mitglieder mit Zugang oder mit weiterer Abteilung, siehe [Als Abteilungsleitung](/hilfe/abteilungen#abteilungsleitung).

**Was nur vereinsweit geht.** Nur Funktionen, die nichts anderes enthalten als „Mitglieder lesen“, „Mitglieder ändern“, „Rundmail senden“ und „Pflichtmitteilungen senden“, lassen sich für eine Abteilung vergeben. „Pflichtmitteilungen senden“ erlaubt zusammen mit „Rundmail senden“ für dieselbe Abteilung Mitteilungen nach Satzung oder Abteilungsordnung, die auch Mitglieder bekommen, die Rundmails abbestellt haben (siehe [Rundmail](/hilfe/rundmail#pflicht)). VereinOS gibt dieses Recht keiner Funktion von selbst; vergib es bewusst. Eine Abbestellung von Rundmails gilt für alle Rundmails des Vereins, auch für die Rundmails anderer Abteilungen. Jedes andere Recht – etwa Funktionen verwalten, Gruppen ansehen, Zugänge oder Rechte von Modulen – wirkt immer für den ganzen Verein. Die Administration wird nie nur für eine Abteilung vergeben. Ist eine Funktion schon für eine Abteilung vergeben, kann sie kein solches Recht dazubekommen; entziehe sie dort vorher.

**So vergibst du sie.** Bei den **Zugängen** wählst du **Funktion vergeben**, dann die Funktion und **Nur für eine Abteilung (mit Unterabteilungen)** und die Abteilung. Nach der Bestätigung mit Passkey oder Code steht bei der Person „Abteilungsleitung · Fußball“; das Kreuz daneben entzieht sie wieder, nach einer Rückfrage. Im Editor der Funktion siehst du unter **Für Abteilungen vergeben**, wem die Funktion für welche Abteilung gegeben ist.

**Wer vergeben darf.** Wer Funktionen verwalten darf und **alle Rechte der Funktion für den ganzen Verein** selbst hat. Sonst könnte sich eine Abteilungsleitung selbst weitere Abteilungen geben. Darfst du Abteilungen nicht sehen, fehlt die Wahl, und vergebene Einträge zeigen „Abteilung (nicht sichtbar)“.

## Funktion löschen {#loeschen}

Vor dem Löschen fragt VereinOS nach und nennt, wie viele Personen die Funktion haben. Diese Personen verlieren die Funktion und damit alle Rechte, die keine andere ihrer Funktionen gibt. Hast du die Funktion selbst, warnt ein zusätzlicher Hinweis; nach dem Löschen werden deine Rechte neu geladen. Das Prüfprotokoll hält das Löschen und jedes Entziehen fest. Rückgängig machen geht nicht: Lege die Funktion bei Bedarf neu an und vergib sie wieder.
