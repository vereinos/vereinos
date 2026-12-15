VereinOS besteht aus drei Teilen:

- **Der Kern:** ein kleines, stabiles Programm. Es verwaltet Personen, Zugänge, Funktionen und Sicherungen.
- **Die Module:** Jedes Modul läuft in einem eigenen Container, also in einem abgeschlossenen Bereich auf dem Server. Ein fehlerhaftes Modul stört den Kern und die anderen Module nicht.
- **Die Oberfläche:** Du bedienst alles im Browser. Auf dem Handy lässt sich VereinOS auch wie eine App installieren.

Module sprechen nur mit dem Kern. Sie lesen keine fremden Daten direkt. Der Kern prüft jedes Mal, ob das Modul das darf.

Alle Daten bleiben auf dem eigenen Server des Vereins. Es gibt keine Werbe- oder Analysedienste und keine zentrale Cloud.

## Mehr dazu

- [Die Architektur im Detail](https://github.com/vereinos/vereinos/blob/main/docs/architektur.md)
