# Systemzustand

## Die Ampel {#ampel}

Unter **Verwaltung → System** steht, wie es dem Server geht. VereinOS prüft alle 15 Minuten fünf Dinge: **Backup**, **Zertifikate**, **Speicherplatz**, **Module** und **VereinOS-Update** (gibt es eine neue Version von VereinOS?). Jede Prüfung zeigt ein Symbol und ein Wort:
- **in Ordnung** (Haken): nichts zu tun.
- **Warnung** (Dreieck): bald handeln, etwa ein Backup, das älter als zwei Tage ist.
- **Störung** (Kreuz): jetzt handeln, etwa ein Modul, das nicht läuft.
- **unbekannt** (Fragezeichen): VereinOS kann es gerade nicht prüfen. Das macht die Ampel nicht gelb.

Unter jeder Zeile steht, seit wann der Zustand so ist, und ein Link dorthin, wo du ihn behebst. **Jetzt prüfen** prüft sofort, höchstens einmal pro Minute; drückst du öfter, steht dort „Gerade erst geprüft“.

## Benachrichtigungen {#benachrichtigungen}

Steht eine Prüfung auf Warnung oder Störung, bekommen alle Personen mit der Administration eine Benachrichtigung (Glocke oben rechts). Derselbe Zustand meldet sich höchstens einmal pro Woche, auch über einen Neustart hinweg. Wird aus einer Warnung eine Störung, kommt sofort eine neue. Ist alles wieder in Ordnung, kommt keine Nachricht. Die Nachrichten nennen nur die Prüfung und bei Modulen den Modulnamen, nie Server-Namen, Pfade oder Personen.

## Backup {#backup}

Gibt es noch kein Backup, zeigt die Seite einen Hinweis mit **Backup einrichten** (öffnet den Assistenten unter Verwaltung → Backup), **Später** (die Erinnerung auf der Startseite der Verwaltung bleibt) und **Jetzt nicht** (blendet Hinweis und Erinnerung auf diesem Gerät aus). Mehr zum Schlüssel steht unter [Backups](/hilfe/backup#schluessel). Warnung ab 48 Stunden ohne Backup, Störung ab 7 Tagen oder wenn das letzte Backup fehlgeschlagen ist.

## Zertifikate {#zertifikate}

Läuft ein Zertifikat in weniger als 14 Tagen ab, gibt es eine Warnung, unter 3 Tagen eine Störung. Pausiert VereinOS das Bestellen, ist das immer eine Störung: siehe [Domain und Zertifikate](/hilfe/domain#pausiert). Verwaltet ein anderes Programm auf deinem Server die Zertifikate (ein eigener Reverse-Proxy), prüft VereinOS sie nicht; kümmere dich dort um die Erneuerung.

## Speicherplatz {#speicher}

Geprüft werden der Datenordner von VereinOS und der von Docker. Warnung ab 85 % belegt oder unter 2 GiB frei, Störung ab 95 % oder unter 500 MiB frei. Dann hilft: alte Dateien vom Server löschen, die Festplatte beim Anbieter vergrößern oder Module entfernen, die niemand nutzt. Backups liegen in `/var/backups/vereinos`; die 3 neuesten bleiben immer.

## Module {#module}

Läuft ein Modul nicht, ist das eine Störung. Ein Modul, das gerade startet, zählt noch nicht; bleibt es lange beim Starten, siehst du das unter **Verwaltung → Module**. Unter [Module](/hilfe/module#zustaende) steht, was die Zustände bedeuten. Erreicht VereinOS den Dienst nicht, der die Module startet (den Supervisor), siehe [Supervisor verbinden](/hilfe/supervisor#pruefen). Gibt es für ein Modul ein Update, ist das eine Warnung; aktualisiere es unter **Verwaltung → Module**.

## Fehlerliste {#fehlerliste}

Darunter stehen die letzten 100 Ereignisse: wann, welcher Bereich und was passiert ist, etwa ein abgelehnter [Transport der Vereinsstruktur](/hilfe/transport-struktur#hinweise). Die Liste liegt nur im Speicher und ist nach einem Neustart von VereinOS leer. Sie enthält keine Namen, Pfade oder Server-Namen. Wie es jetzt aussieht, zeigen die Prüfungen darüber.

## Auf der Kommandozeile {#kommandozeile}

Auf dem Server zeigt `vos system health` dasselbe als Tabelle, wenn du mit `vos login` angemeldet bist. `--refresh` prüft sofort neu (höchstens einmal pro Minute), `--json` gibt die Antwort des Kerns unverändert aus, etwa für eigene Überwachung. Der Befehl endet mit 0, wenn alles in Ordnung oder unbekannt ist, und mit 1 bei einer Warnung oder Störung.
