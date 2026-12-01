# Vorschläge entscheiden

Jeder Vorschlag im [Eingangskorb](/hilfe/finanzen-eingangskorb) wartet auf einen Menschen. Entscheiden darf, wer die Rechte **Lesen** und **Buchen** hat. Wer nur **Lesen** hat, sieht alles, aber keine Knöpfe zum Entscheiden.

Die Liste zeigt zuerst die **offenen** Vorschläge. Oben filterst du nach Quelle, Zustand, Jahr und „nur offene Konflikte“. Die Filter stehen in der Adresse, ein Neuladen behält sie. **Mehr laden** holt die nächsten Vorschläge. Tippe einen Vorschlag an, um ihn zu öffnen.

Die Seite eines Vorschlags zeigt, was die Quelle geliefert hat: Art, Tag, Betrag, Text, Anzahl, den Beleg der Quelle und bei Bankbuchungen nur den Schlüssel der Bankzeile. Unter **Vorschlag der Quelle** steht, was das Modul für die Buchung empfiehlt: Konto, Bereich und Kategorie. Kennt die Kasse die Kategorie nicht, steht das dabei.

## Buchen {#buchen}

Das Formular ist mit dem Vorschlag der Quelle schon ausgefüllt: Konto, Buchungstag, Text, Kategorie und Bereich. Prüfe sie und ändere, was nicht passt. Gebucht wird immer eine Position über den ganzen Betrag. Der Buchungstag darf nicht vor dem Tag des Eintrags und nicht in der Zukunft liegen.

Mit **Buchen** entsteht eine ganz normale Buchung im Kassenbuch. Danach zeigt der Eingangskorb ihre Belegnummer.

- **Jahr abgeschlossen:** Liegt der Tag in einem abgeschlossenen Jahr, ist der Buchungstag leer. Wähle einen Tag in einem offenen Jahr.
- **Tag in der Zukunft:** Buchen geht erst ab diesem Tag.

Manches bucht der Eingangskorb nicht. Die Seite sagt dann, warum und was zu tun ist:
- Die Bankzeile oder die Zahlung ist schon gebucht: [Verknüpfen](/hilfe/finanzen-eingangskorb-verknuepfen#verknuepfen) unter **Schon gebucht?**, die Buchung auch [suchen](/hilfe/finanzen-eingangskorb-verknuepfen#suche).
- Ein früherer Stand desselben Eintrags ist schon gebucht: Die Seite führt durch Storno und Neubuchung ([geänderter Eintrag](/hilfe/finanzen-eingangskorb-verknuepfen#geaendert)).
- Der Vorschlag ist ein Storno der Quelle: Die Seite führt durch Storno und Verknüpfen ([Storno der Quelle](/hilfe/finanzen-eingangskorb-verknuepfen#storno)).

## Doppelbuchung {#doppelbuchung}

Gibt es schon eine Buchung mit gleichem Betrag und gleicher Richtung bis drei Tage um den Tag des Eintrags, fragt die Kasse vor dem Buchen nach. Der Dialog nennt je Buchung Belegnummer, Konto, Tag, Betrag und Text und verlinkt sie im Kassenbuch. Ist es wirklich etwas anderes, tippe **Trotzdem buchen**. Ist es dieselbe Zahlung, tippe **Abbrechen** und verknüpfe den Vorschlag darüber unter **Schon gebucht?** mit der Buchung ([Verknüpfen](/hilfe/finanzen-eingangskorb-verknuepfen#verknuepfen)).

## Ignorieren {#ignorieren}

Mit **Ignorieren** legst du einen offenen Vorschlag ab. Dafür wählst du einen von vier festen Gründen; vorgewählt ist keiner, der Knopf geht erst nach der Wahl:
- **schon von Hand gebucht**,
- **gehört nicht in diese Kasse**,
- **ändert nichts**,
- **Fehler der Quelle**.

Freitext gibt es nicht. Ignorierte Vorschläge findest du mit dem Filter **Ignoriert**, dort auch alle Einträge vor dem Stichtag. Ignorieren lässt sich zurücknehmen (unten).

## Zurücknehmen {#zuruecknehmen}

Hast du einen Vorschlag versehentlich ignoriert, öffne ihn unter **Ignoriert** und tippe **Ignorieren zurücknehmen**. Nach einer Rückfrage steht er wieder unter **Offen**, und du kannst ihn buchen. Das geht ein Jahr lang, so lange bleibt ein ignorierter Vorschlag stehen. Bei einem ignorierten Konflikt ist danach auch der Konflikt wieder offen.

Die Seite sagt dir, wenn es nicht geht: Die Quelle hat einen neueren Stand geliefert, den Eintrag storniert, oder sein Tag liegt vor dem Stichtag. Einträge „vor dem Stichtag“ holst du über [Stichtag ändern](/hilfe/finanzen-eingangskorb#stichtag) zurück, solange von der Quelle nichts gebucht oder verknüpft ist.

## Konflikt {#konflikt}

Liefert die Quelle einen Eintrag noch einmal mit anderem Inhalt, ohne ihn als neuen Stand zu kennzeichnen, entsteht ein **Konflikt**. Die Seite zeigt nur die Felder, die sich unterscheiden, je Feld den gespeicherten und den neu gelieferten Inhalt. Bis du entscheidest, ist der Vorschlag gesperrt.

- **Gespeicherten Stand behalten:** Es gilt, was gespeichert ist; danach kannst du den Vorschlag buchen oder ignorieren. Das geht auch bei schon gebuchten Vorschlägen. Die Buchung bleibt.
- **Ignorieren:** Nur bei offenen Vorschlägen. Der Vorschlag wird nicht gebucht und steht mit dem Grund „Konflikt ignoriert“ unter **Ignoriert**.

Der abweichende Inhalt wird nie gebucht und bleibt als Nachweis. Ändert die Quelle wirklich etwas, liefert sie einen neuen Stand.

Hat sich ein Vorschlag geändert, während du ihn angesehen hast, entscheidet die Kasse nicht. Sie lädt die Seite neu und sagt dir das. Prüfe dann den neuen Stand und entscheide noch einmal.

## Vor dem Jahresabschluss {#jahresabschluss}

Ein Jahr lässt sich erst [abschließen](/hilfe/finanzen-abschluss#pruefliste), wenn kein Vorschlag und kein Konflikt mit einem Tag im Jahr mehr offen ist. Die Links am Prüfpunkt öffnen die Liste auf das Jahr gefiltert: einmal die offenen Vorschläge, einmal die offenen Konflikte, auch an schon gebuchten Vorschlägen. Ein Eintrag kann in beiden Listen stehen. Lässt sich ein Vorschlag nicht buchen oder beurteilen, ignoriere ihn mit dem passenden Grund. Das ist erlaubt, bleibt nachvollziehbar und lässt sich ein Jahr lang [zurücknehmen](#zuruecknehmen). Einen offenen [Konflikt](#konflikt) entscheidest du zuerst. Der Punkt prüft nur, was schon im Eingangskorb liegt. Ist eine Quelle gestört, steht am Prüfpunkt ein Hinweis; er sperrt den Abschluss nicht. Hole dann vor dem Abschluss erst ab (siehe [Störungen](/hilfe/finanzen-eingangskorb#stoerungen)), sonst können Einträge aus dem Jahr fehlen.
