# Systemzustand

## Die Ampel {#ampel}

Unter **Verwaltung → System** steht, wie es dem Server geht. VereinOS prüft alle 15 Minuten fünf Dinge: **Backup**, **Zertifikate**, **Speicherplatz**, **Module** und **Kern-Update**. Jede Prüfung zeigt ein Symbol und ein Wort:
- **in Ordnung** (Haken): nichts zu tun.
- **Warnung** (Dreieck): bald handeln, etwa ein Backup, das älter als zwei Tage ist.
- **Störung** (Kreuz): jetzt handeln, etwa ein Modul, das nicht läuft.
- **unbekannt** (Fragezeichen): VereinOS kann es gerade nicht prüfen. Das macht die Ampel nicht gelb.

Unter jeder Zeile steht, seit wann der Zustand so ist, und ein Link dorthin, wo du ihn behebst. **Jetzt prüfen** prüft sofort, höchstens einmal pro Minute.

## Benachrichtigungen {#benachrichtigungen}

Steht eine Prüfung auf Warnung oder Störung, bekommen alle Konten mit der Rolle `admin` eine Benachrichtigung (Glocke oben rechts). Derselbe Zustand meldet sich höchstens einmal pro Woche, auch über einen Neustart hinweg. Wird aus einer Warnung eine Störung, kommt sofort eine neue. Ist alles wieder in Ordnung, kommt keine Nachricht. Die Nachrichten nennen nur die Prüfung und bei Modulen den Modulnamen, nie Server-Namen, Pfade oder Personen.

## Backup {#backup}

Gibt es noch kein Backup, zeigt die Seite einen Hinweis mit **Backup einrichten**, **Später** (erinnert auf der Startseite der Verwaltung) und **Jetzt nicht** (blendet ihn auf diesem Gerät aus). Wie du den Schlüssel anlegst, steht unter [Backups](/hilfe/backup#schluessel). Warnung ab 48 Stunden ohne Backup, Störung ab 7 Tagen oder wenn das letzte Backup fehlgeschlagen ist.

## Zertifikate {#zertifikate}

Läuft ein Zertifikat in weniger als 14 Tagen ab, gibt es eine Warnung, unter 3 Tagen eine Störung. Pausiert VereinOS das Bestellen, ist das immer eine Störung: siehe [Domain und Zertifikate](/hilfe/domain#pausiert). Betreibst du einen eigenen Reverse-Proxy, prüft VereinOS keine Zertifikate; kümmere dich dort um die Erneuerung.

## Speicherplatz {#speicher}

Geprüft werden der Datenordner von VereinOS und der von Docker. Warnung ab 85 % belegt oder unter 2 GiB frei, Störung ab 95 % oder unter 500 MiB frei. Dann hilft: alte Dateien vom Server löschen, die Festplatte beim Anbieter vergrößern oder Module entfernen, die niemand nutzt. Backups liegen in `/var/backups/vereinos`; die 3 neuesten bleiben immer.

## Module {#module}

Läuft ein Modul nicht, ist das eine Störung. Unter [Module](/hilfe/module#zustaende) steht, was die Zustände bedeuten. Erreicht VereinOS den Supervisor nicht, siehe [Supervisor verbinden](/hilfe/supervisor#pruefen). Gibt es für ein Modul ein Update, ist das eine Warnung; aktualisiere es unter **Verwaltung → Module**.

## Fehlerliste {#fehlerliste}

Darunter stehen die letzten 100 Ereignisse: wann, welcher Bereich und was passiert ist, etwa ein abgelehnter [Transport der Vereinsstruktur](/hilfe/transport-struktur#hinweise). Die Liste liegt nur im Speicher und ist nach einem Neustart von VereinOS leer. Sie enthält keine Namen, Pfade oder Server-Namen.
