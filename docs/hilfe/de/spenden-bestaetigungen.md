# Zuwendungsbestätigungen

Eine **Zuwendungsbestätigung** (kurz: Bestätigung, früher „Spendenquittung“) braucht der Spender für die Steuererklärung. Bestätigungen über Geld- und Sachspenden stellt aus, wer das Recht **Zuwendungsbestätigungen ausstellen** hat. Die Liste unter **Bestätigungen** sieht jeder, der die Spenden ansehen darf: Nummer, Art, Spender, Tag, Betrag, Zustand und woher die Anschrift kam. Mitglieder stehen dort mit Namen nur für die, die Spender erfassen dürfen, sonst als „Mitglied“. Wie du Spender und Zuwendungen erfasst, steht unter [Spenden](/hilfe/spenden).

Vorher braucht das Modul die Vereinsdaten, die Antwort auf die Frage, ob auf den Bestätigungen „kein Mitgliedsbeitrag“ stehen soll, die Bestätigung, dass der Server samt Schlüsseldatei `core.key` regelmäßig gesichert wird (ohne diese Datei lassen sich die gespeicherten Bestätigungen nicht mehr öffnen), und einen gültigen **Bescheid** – das Schreiben des Finanzamts, dass der Verein gemeinnützig ist. Darin steht auch der **Veranlagungszeitraum**: die Jahre, für die das Finanzamt den Verein geprüft hat (siehe [Einstellungen](/hilfe/spenden#einstellungen)). Fehlt etwas davon, sind die Knöpfe zum Ausstellen aus, und ein Hinweis führt zu den Einstellungen.

## Ausstellen {#ausstellen}

Eine **Einzelbestätigung** stellst du bei der Zuwendung aus: auf **Zuwendungen** oder beim Spender mit **Bestätigung ausstellen**. Die **Sammelbestätigung** nimmt alle offenen Zuwendungen eines Spenders in einem Jahr; du findest sie beim Spender unter **Bestätigungen** mit der Jahresauswahl. Eine Sachspende bekommt immer eine eigene **Bestätigung über Sachzuwendung**, nie eine Sammelbestätigung (siehe [Sachspende](/hilfe/spenden-sachspende#bestaetigung)).

Ausstellen geht in zwei Schritten:

1. **Vorschau öffnen**: Die Bestätigung öffnet sich in einem neuen Fenster, noch ohne Nummer. Prüfe Name, Anschrift, Betrag und Datum. Blockiert der Browser das Fenster, erlaube Pop-ups für diese Seite; es wird dann nichts ausgestellt.
2. **Ausstellen**: Hake den Hinweis zur Haftung (§ 10b Abs. 4 EStG) und „Ich habe die Vorschau geprüft“ ab. Dann vergibt das Modul die Nummer, und die Bestätigung öffnet sich zum Drucken. Die Zuwendung zeigt danach „Bestätigt Nr. …“.

Die Anschrift eines **Mitglieds** fragt das Modul beim Verein ab. Kennt der Verein sie nicht, erscheint ein Formular: Trag die Anschrift von Hand ein (Land vorgegeben DE), dann läuft die Vorschau noch einmal. Sie gilt nur für diese eine Bestätigung und wird nicht gespeichert. Ist sie im Verein doch hinterlegt, nimmt das Modul diese und sagt das. Bei **externen** Spendern kommt die Anschrift immer aus den Spenderdaten; fehlt sie, trag sie beim Spender unter **Ändern** ein.

## Druck und Zweitschrift {#zweitschrift}

Unter **Bestätigungen** druckst du eine gültige Bestätigung mit **Drucken** erneut, oder du wählst bis zu 50 aus und nimmst **Auswahl drucken**. Wurde eine schon gedruckt, steht auf ihr „Zweitschrift“: Das ist eine als Kopie gekennzeichnete Ausfertigung, denn das Original hat der Spender schon. Widerrufene lassen sich nicht drucken und nicht auswählen. Drucken geht auch, während nach einer Wiederherstellung die Nummern noch offen sind.

## Widerruf und Ersatz {#widerruf}

War eine Bestätigung falsch, nimm **Widerrufen**: Gib einen Grund an (bis 200 Zeichen; nur für eure Unterlagen, etwa die Kassenprüfung, er steht nicht auf der Bestätigung) und hake ab, dass sie ungültig wird. Die Nummer bleibt, die Zuwendungen sind wieder frei. Fordere das Original vom Spender zurück.

Danach steht bei der widerrufenen Bestätigung **Ersatz ausstellen**: Wähle eine offene Zuwendung desselben Spenders (Einzelbestätigung) oder ein Jahr (Sammelbestätigung); dann geht es weiter wie beim Ausstellen. Die neue Bestätigung nennt die alte. Eine schon ersetzte Bestätigung bekommt keinen zweiten Ersatz.

## Nach einer Wiederherstellung {#wiederherstellung}

Wurden die Daten aus einer Sicherung (Backup) zurückgespielt, kennt das Modul Bestätigungen nicht, die nach dem Backup ausgestellt wurden – auf Papier gibt es sie aber vielleicht. Damit keine Nummer doppelt vergeben wird, steht auf jeder Seite ein Hinweis, und Ausstellen und Widerrufen sind gesperrt.

Mit **Nummern bestätigen** trägst du je Jahr die **höchste Nummer auf Papier** ein, nur die laufende Nummer (aus 2026-0007 die 7), 0 wenn es keine gibt. Kleiner als die schon gespeicherten Bestätigungen geht nicht. Neue Bestätigungen bekommen danach die nächste Nummer; die Lücke steht in der [Nummernliste](#nummernliste). Ohne das Recht zum Ausstellen siehst du nur den Hinweis und bittest die Kasse.

## Jahreslauf {#jahreslauf}

Zum Jahresende stellt der **Jahreslauf** allen Spendern mit offenen Zuwendungen eines Jahres auf einmal ihre Bestätigung aus: bei einer Zuwendung eine Einzel-, bei mehreren eine Sammelbestätigung. Du startest ihn unter **Bestätigungen** mit **Jahreslauf**; vorgewählt ist das Vorjahr.

1. **Vorschau**: Sie stellt nichts aus und zeigt, wie viele Spender bereit sind, wem die Anschrift fehlt und wer übersprungen wird (etwa gelöschte Mitglieder). Fehlt bei einem Mitglied die Anschrift, klapp seinen Eintrag auf und trag sie ein; leer gelassen wird es übersprungen. Die Anschrift gilt nur für diesen Lauf und ist weg, sobald du die Seite verlässt.
2. **Ausstellen**: dieselben zwei Häkchen wie beim einzelnen Ausstellen. Bei vielen Spendern läuft es in Teilen; mit **Anhalten** hörst du nach dem laufenden Teil auf, mit **Fortsetzen** geht es weiter. Ausgestelltes bleibt immer.
3. **Ergebnis**: Drucke die Bestätigungen in Blöcken zu 50, je Knopf ein Fenster. Übersprungene stehen mit Grund darunter; du kannst sie später einzeln ausstellen.

## Vereinfachter Nachweis {#nachweis}

Für eine Zuwendung bis 300 € per Überweisung, Lastschrift oder Bareinzahlung bei der Bank genügt dem Finanzamt der Kontoauszug des Spenders mit einem Beleg des Vereins. Diesen **vereinfachten Nachweis** stellst du bei der Zuwendung aus, wie eine Bestätigung in zwei Schritten (Vorschau, dann Häkchen und **Ausstellen**). Er hat keine Nummer und keine Anschrift; die Zuwendung zeigt danach „vereinfachter Nachweis“ und bekommt keine Bestätigung mehr. **Zweitschrift** druckt ihn erneut. Unter **Bestätigungen** stehen die Nachweise des Jahres.

## Nummernliste {#nummernliste}

Die **Nummernliste** (unter **Bestätigungen**) zeigt für die Kassenprüfung jede Nummer eines Jahres mit Tag, Art, Zustand, Betrag und Ersatz, dazu Lücken – ohne Namen und Widerrufsgründe. Oben steht, ob die **Kette** vollständig ist: Jede Bestätigung trägt einen Prüfwert, der auf den vorigen aufbaut, so fällt eine fehlende oder geänderte auf. Ist die Kette unterbrochen, nenn der Administration die Nummer und leg die Unterlagen auf Papier daneben. Eine Lücke nach einer Wiederherstellung ist erklärt und in Ordnung. **Drucken** öffnet die Liste zum Drucken.

## E-Mail an Mitglieder {#mail}

Unter **Einstellungen** steht der Schalter **Mitglieder per E-Mail informieren, wenn eine Bestätigung ausgestellt ist**. Ab Werk ist er **aus**. Schaltest du ihn ein und speicherst, bekommt jedes Mitglied **mit Konto** kurz nach dem Ausstellen einer Bestätigung (einzeln oder im Jahreslauf) eine kurze E-Mail: „Deine Zuwendungsbestätigung liegt bereit“, mit Link auf [Meine Spenden](#meine-spenden). Die E-Mail nennt **keinen Betrag, keine Nummer und keinen Namen** und hat keinen Anhang; die Abschrift sieht das Mitglied erst nach der Anmeldung. Das unterschriebene Original gibt weiter die Kasse heraus. **Wer bekommt sie:** nur Mitglieder mit Konto bei VereinOS. Externe Spender und Mitglieder ohne Konto bekommen keine E-Mail. Die Adresse kennt nur VereinOS selbst, nicht das Modul. **Ab wann:** nur für Bestätigungen, die nach dem Einschalten ausgestellt werden; ältere bleiben ohne E-Mail. VereinOS verschickt im Takt des Vereinspostfachs, rechne mit Minuten, im Jahreslauf mit Stunden. **Widerruf:** Widerrufst du eine Bestätigung, bevor die E-Mail rausging, geht keine raus. Ist sie schon unterwegs, kommt sie noch an; der Link zeigt dann keine Abschrift mehr. **Widerspruch:** Die E-Mail ist eine Mitteilung zur Spende und hat keinen Abmeldelink. Möchte ein Mitglied sie nicht, wendet es sich an den Verein; der kann den Schalter ausschalten.

## Meine Spenden {#meine-spenden}

So findest du deine Zuwendungsbestätigung für die Steuererklärung: Unter **Meine Spenden** siehst du, was der Verein von dir als Spende erfasst hat – deine Zuwendungen (Tag, Betrag, Zweck, bei einer Sachspende ihre Bezeichnung, und ob es dafür eine Zuwendungsbestätigung oder einen vereinfachten Nachweis gibt) und deine Zuwendungsbestätigungen mit Nummer, Tag, Betrag und Stand. Nur du siehst hier deine Angaben. Steht dort nichts oder fehlt etwas, frag bei der Kasse deines Vereins nach.

**Abschrift ansehen** öffnet eine gültige Bestätigung so, wie sie ausgestellt wurde, mit der Fußzeile „Abschrift für deine Unterlagen – keine Zuwendungsbestätigung“. Das gilt auch für eine Bestätigung über eine Sachspende. Die Abschrift ist **keine Zuwendungsbestätigung** für das Finanzamt, denn sie trägt keine Unterschrift: Fürs Finanzamt zählt nur das unterschriebene Original, und das bekommst du von der Kasse deines Vereins (Kassenwartin oder Kassenwart). Eine Bestätigung, die als „ungültig“ markiert ist, wurde zurückgezogen und hat keine Abschrift; steht dort „ersetzt durch Nr. …“, verwende die neue. Jedes Ansehen einer Abschrift wird aus Sicherheitsgründen protokolliert; es zählt nicht als Druck, das Original der Kasse bleibt also das Original.

Für die Kasse: Die Seite braucht kein Recht im Modul. Das Modul erkennt ein Mitglied an seinem Konto; bisher ist sie ohne Recht nur über einen Link erreichbar (Adresse des Moduls mit `/mine`), mit Recht steht sie im Menü.
