# Vereinskasse auswerten

Unter **Übersicht** im Menü der [Vereinskasse](/hilfe/finanzen) siehst du, was im Geschäftsjahr zusammengekommen ist: Ampeln zu steuerlichen Grenzen, Einnahmen und Ausgaben nach Bereichen, Kostenstellen und die Bestände der Konten. Dazu genügt das Recht **Kassenbuch ansehen**; geändert wird hier nichts.

## Übersicht {#uebersicht}

Oben wählst du das **Jahr**; vorgewählt ist das laufende. Darunter stehen der Zustand des Jahres (offen oder abgeschlossen), der Stand (heute) und die **Buchungskette**: Jede Buchung ist mit der vorigen verkettet. „Alle unverändert (Kette intakt)“ heißt, dass keine Buchung nachträglich verändert wurde.

Steht dort rot „Buchungskette unterbrochen ab Buchung …“, stimmt ab dieser Buchung etwas nicht. Dann gilt: **nichts ändern**, den **Vorstand informieren** und die **Kasse prüfen lassen**. Den Kassenbericht kannst du weiter öffnen, gib ihn aber erst nach der Prüfung weiter.

Die Abschnitte:

- **Ampeln** zu steuerlichen Grenzen (siehe unten).
- **Einnahmen und Ausgaben nach Bereichen**: immer die vier Bereiche in derselben Reihenfolge, je Bereich Einnahmen, Ausgaben und Überschuss. Mit einem Tipp klappst du die Kategorien des Bereichs auf. Darunter Gesamt und die **Umbuchungen** zwischen den Konten, die nicht als Einnahme oder Ausgabe zählen.
- **Kostenstellen**, die Buchungen ohne Kostenstelle zuletzt.
- **Konten** mit Anfangs- und Endbestand. Fehlt der Anfangsbestand, rechnet die Kasse mit 0,00 € und sagt das am Konto.
- **Hinweise**, was die Übersicht nicht leistet.

Gerechnet wird nach dem Tag der Zahlung (Zuflussprinzip). Ein Storno nimmt seine Buchung zurück.

## Ampeln {#ampeln}

Jede Ampel steht als Karte mit ihrem Zustand als Wort – **Grün**, **Gelb**, **Rot**, **Grau** oder **greift nicht** –, dazu die Grundlage, die Grenze, den Anteil (abgerundet), die Rechtsgrundlage und das Jahr der Grenzwerte. Die **Grundlage** ist der Betrag, der mit der Grenze verglichen wird; die Karte nennt ihn: die Einnahmen im wirtschaftlichen Geschäftsbetrieb mit Umsatzsteuer, die Einnahmen aus sportlichen Veranstaltungen, der steuerbare Umsatz im Vorjahr oder in diesem Jahr oder alle Einnahmen des Jahres. Die Ampeln betreffen den wirtschaftlichen Geschäftsbetrieb, sportliche Veranstaltungen, die Kleinunternehmerregelung (Vorjahr und laufendes Jahr) und die zeitnahe Mittelverwendung.

- **Gelb** ab 80 % der Grenze ist eine Wahl des Moduls, keine Rechtsvorschrift: Es soll früh warnen.
- **Rot** heißt, die Grenze ist überschritten. Was dann zu tun ist, steht an der Karte, meist: Steuerberatung hinzuziehen.
- **Grau** heißt, es fehlt etwas zum Rechnen, etwa die Grenzwerte des Jahres oder das Vorjahr in der Kasse. Grenze und Anteil bleiben dann leer.
- **greift nicht** heißt, die Ampel betrifft den Verein nicht, etwa ohne Kleinunternehmerregelung.

Die Ampeln sind **keine Steuerberatung** und ersetzen keine Steuererklärung. Sie helfen, rechtzeitig nachzufragen.

## Kassenbericht und Arbeitsstand {#bericht}

**Kassenbericht (Entwurf)** öffnet den Bericht für die Mitgliederversammlung in einem neuen Fenster zum Drucken oder Speichern als PDF: Konten mit Anfangs- und Endbestand, Einnahmen und Ausgaben nach Bereich und Kategorie, das Vorjahr und der Kopf der Buchungskette. Bis zum **Prüfvermerk der Kassenprüfung** trägt er den Vermerk „Entwurf“, auch für ein abgeschlossenes Jahr. Haben alle Kassenprüfer unterschrieben, steht statt „Entwurf“ der Prüfvermerk mit Prüfungstag und Ergebnis im Bericht, und die Schaltfläche heißt nur noch **Kassenbericht**. Der Prüfvermerk gilt für die Buchungen (Ist); das Soll aus dem Haushaltsplan ist nicht Gegenstand der Prüfung.

**Arbeitsstand drucken** öffnet die Übersicht mit den Ampeln als Seite zum Drucken – für Kassenwart und Vorstand, nicht für die Versammlung. **CSV herunterladen** speichert die Übersicht als Datei `finanzen-<Jahr>.csv` für eine Tabellenkalkulation. Ist für das Jahr ein Haushaltsplan beschlossen, stehen Soll und Ist auch im Kassenbericht und im Arbeitsstand, und **Soll und Ist als CSV** speichert den Vergleich als `finanzen-soll-ist-<Jahr>.csv` ([Soll und Ist](/hilfe/finanzen-haushalt#soll-ist)).

Blockiert der Browser das neue Fenster, sagt die Kasse das. Erlaube dann Pop-ups für diese Seite und versuch es noch einmal. Bericht, Seite und Datei enthalten keine Buchungstexte und keine Namen. Auf schmalen Bildschirmen lässt der Kassenbericht die Spalte **Art** (Bankkonto oder Kasse) weg, damit mehr Platz bleibt; den Endbestand siehst du trotzdem erst, wenn du die Tabelle seitlich scrollst oder wischst. Auf dem Ausdruck steht die Spalte.

## Bestand im Kassenbuch {#bestand}

Im [Kassenbuch](/hilfe/finanzen#kassenbuch) steht unter dem Anfangsbestand der **Endbestand** des Kontos mit dem Stand von heute. Er gilt für das ganze Jahr, auch für Buchungen, die noch nicht geladen sind. Jede Buchung zeigt dazu **Bestand danach**: den Anfangsbestand plus alle Buchungen bis zu dieser, in der **Reihenfolge der Belegnummern**. Einnahmen, Tageslosungen und Umbuchungen herein zählen dazu, Ausgaben und Umbuchungen hinaus ab.

Wurde eine Buchung später nachgetragen, trägt sie eine höhere Belegnummer als Buchungen späterer Tage. „Bestand danach“ ist deshalb **kein Tagesbestand** und kann vom gezählten Bargeld an einem Tag abweichen. Das ist kein Fehler: Wer die Barkasse für einen Tag nachrechnet, nimmt den Buchungstag. Fehlt der Anfangsbestand, beginnt die Rechnung bei 0,00 €; trag ihn unter [Einrichten](/hilfe/finanzen-einrichten#konten) nach.

Nach dem letzten „Weitere laden“ ist der letzte „Bestand danach“ gleich dem Endbestand.
