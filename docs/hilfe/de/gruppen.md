# Gruppen

**Gruppen** fassen Mitglieder zusammen, quer zu den Abteilungen. Es gibt zwei Arten, die sich nicht ineinander umwandeln lassen:

- **Von Hand:** Du nimmst Mitglieder einzeln auf und entfernst sie wieder, etwa die Übungsleiter oder den Vorstand.
- **Nach Regel:** Wer dazugehört, ergibt sich aus den [Abteilungen](/hilfe/abteilungen) und ihren Beitragsarten, etwa „Jugend Fußball“. Ändert sich eine Zugehörigkeit, ändert sich die Gruppe mit.

Du findest sie unter **Verwaltung → Struktur → Gruppen**. Zum Ansehen brauchst du das Recht „Gruppen ansehen“, zum Ändern „Gruppen verwalten“.

## Einrichten {#einrichten}

Hat der Verein noch keine Gruppen, schlägt die Seite **Gruppen** den Assistenten **Gruppen einrichten** vor. Er fragt, wofür ihr die Gruppe braucht (von Hand oder nach Regel), nach dem Namen und dann nach den Mitgliedern oder der Regel, und legt die Gruppe an. „Später“ fragt beim nächsten Besuch wieder, „Jetzt nicht“ fragt in diesem Browser nicht mehr. Neu starten kannst du den Assistenten über das Menü (drei Punkte) der Seite. Eine Gruppe nach Regel geht erst, wenn der Verein Abteilungen hat.

Den **Schlüssel** schlägt VereinOS aus dem Namen vor, etwa `jugend-fussball`. Du brauchst ihn selten; ändern kannst du ihn unter **Mehr**.

## Gruppen von Hand {#von-hand}

Auf der Seite einer Gruppe fügst du mit **Mitglied hinzufügen** ein aktives Mitglied hinzu; die Suche findet es über Vor- oder Nachnamen. **Entfernen** nimmt es wieder heraus, ohne Verlauf. Auf der Seite eines Mitglieds geht dasselbe im Abschnitt **Gruppen** mit **Zu Gruppe hinzufügen**. Tritt ein Mitglied aus dem Verein aus, zählt es nicht mehr mit.

## Gruppen nach Regel {#regel}

Eine Regel hat bis zu 20 Zeilen. Jede Zeile nennt eine Abteilung, auf Wunsch **mit Unterabteilungen** oder mit genau einer **Beitragsart** (beides zusammen geht nicht). Ein Mitglied gehört dazu, wenn eine der Zeilen heute zutrifft. Unter der Regel steht, für wie viele Mitglieder sie heute wirkt, schon bevor du sie speicherst. Von Hand lässt sich in eine Gruppe nach Regel niemand aufnehmen; auf der Seite des Mitglieds steht sie mit „aus Regel“.

Eine Abteilung oder Beitragsart, die eine Regel nennt, lässt sich nicht löschen. Ändere vorher die Regel.

## Liste der Personen {#filter}

Die Zahl neben einer Gruppe öffnet die Liste der [Personen](/hilfe/personen#filter) mit dem Filter **Gruppe**. Der Filter lässt sich mit allen anderen Filtern kombinieren.

## Drucken und exportieren {#drucken}

Im Menü (drei Punkte) einer Gruppe öffnet **Drucken** eine Druckansicht: Name der Gruppe, das heutige Datum und alle Mitglieder nach Nachnamen, mit einer leeren Spalte „Unterschrift/Notiz“, etwa als Anwesenheitsliste für den Übungsabend. **Drucken** öffnet den Druckdialog des Browsers; dort kannst du auch als PDF speichern. Navigation und Knöpfe erscheinen nicht auf dem Papier.

Unter **Verwaltung → Export** gibt es die Datenarten **Gruppen** (Name, Art, Regel, Zahl der Mitglieder heute) und **Gruppenmitglieder** (eine Zeile je Gruppe und Mitglied, Stand heute) als XLSX, CSV oder JSON, etwa für den Verband. Die Mitgliederliste hat dort die Spalte **Gruppen**. Dafür brauchst du „Gruppen ansehen“ und „Mitglieder lesen“; der Export steht im Prüfprotokoll.

Auf der Kommandozeile zeigt `vos groups list` alle Gruppen mit Schlüssel, Name, Art und Zahl, `vos groups members <schlüssel>` die Mitglieder einer Gruppe; `vos export groups` und `vos export group-members` laden dieselben Dateien wie der Browser.

## Funktionen der Gruppe {#rollen}

Mit einer Gruppe lassen sich Funktionen verbinden: Dann hat jedes Mitglied der Gruppe, das Zugang hat, diese Funktionen (siehe [Funktionen über Gruppen](/hilfe/rollen#gruppen)). Auf der Seite einer Gruppe stehen sie unter **Funktionen dieser Gruppe**, mit dem Recht „Funktionen sehen“ mit Namen und Link, sonst nur als Zahl. Mit dem Recht, Funktionen zu vergeben, verbindest du hier mit **Funktion verbinden** eine weitere Funktion (nie die Administration) oder trennst eine mit **Trennen**; der Dialog nennt, wie viele Mitglieder das betrifft, bei einer Gruppe nach Regel auch alle künftigen. Sonst geht das auf der Seite der Funktion.

Weil eine solche Gruppe Rechte verteilt, ist auf dem Handy bei ihr gesperrt, was Rechte bewegt: die Regel ändern, Mitglieder hinzufügen oder entfernen und die Gruppe löschen (siehe [Nur am Computer](/hilfe/am-computer)). Umbenennen und den Schlüssel ändern bleiben frei. Gruppen ohne Funktion sind auf dem Handy nicht gesperrt.

## Datenschutz {#datenschutz}

Die Zugehörigkeit zu einer Gruppe ist eine personenbezogene Angabe. Manche Namen lassen auf Gesundheit schließen, etwa „Herzsport“; wähle Namen und Rechte mit Bedacht. In Adressen steht nur die Kennung einer Gruppe, nie ihr Name. Das Prüfprotokoll nennt nur Kennungen. Ausdrucke und Exportdateien enthalten Namen: Bewahre sie geschützt auf und vernichte oder lösche sie, wenn sie nicht mehr gebraucht werden. Die Vorschau einer Regel liefert nur eine Zahl und braucht das Recht „Gruppen verwalten“. Mehr steht im [Verarbeitungsverzeichnis](/hilfe/verarbeitungsverzeichnis).
