# Erklärt, warum

Wo VereinOS bewusst etwas nicht kann oder eng regelt, steht die Begründung an Ort und Stelle. Wer an eine Grenze stößt, soll verstehen, warum sie da ist, und nicht nach einem Umweg suchen müssen.

## Die Regel

- **Kurz am Info-Symbol:** ein bis zwei Sätze direkt an der Stelle in der Oberfläche, an der die Grenze greift.
- **Ausführlich in der Hilfe:** die Seite unter `docs/hilfe/` nennt den Grund, die Quelle (Gesetz, Norm, Urteil, Regel der Bank) und was man stattdessen tun kann.
- **Gründe und Quellen, keine Rechtsberatung:** Wir sagen, warum VereinOS so gebaut ist und worauf das beruht. Ob etwas im einzelnen Verein erlaubt ist, entscheidet der Verein, im Zweifel mit Beratung.
- **Für wen:** Pflicht für Kern und SDK (Stufe 1) und den offiziellen Katalog (Stufe 2), Empfehlung für fremde Module (Stufe 3), siehe [Projektführung, Wer verantwortet was](projektfuehrung.md#wer-verantwortet-was).

Ein Info-Symbol in der Oberfläche gibt es noch nicht; bis dahin steht der Kurztext neben dem Feld oder im Dialog.

## Zwei Beispiele aus dem Bestand

**Rücklastschriftgebühr in Beiträge.** Bei einer zurückgebuchten Lastschrift trägt die Kassenwartin nur die Gebühr ein, die die Bank laut Kontoauszug belastet hat, und bestätigt das mit einem Häkchen. Warum: Eine Pauschale oder Bearbeitungsgebühr darf der Verein nur verlangen, wenn Satzung oder Beitragsordnung sie vorsehen; ohne diese Grundlage gibt er nur weiter, was die Bank ihm tatsächlich belastet hat. Kurztext und Hilfe: [Lastschrift-Einzug](hilfe/de/beitraege-einzug.md), Prüfpunkt R8 im [Verarbeitungsverzeichnis Beiträge](datenschutz/beitraege.md#prüfpunkt-r8).

**Keine Tracker.** VereinOS bindet keine Statistik- oder Werbedienste ein und liefert Schriften selbst aus. Warum: Jeder fremde Aufruf aus dem Browser gibt die IP-Adresse des Geräts an Dritte weiter. Das verlangt eine Rechtsgrundlage, oft eine Einwilligung, und der Verein müsste es im Verarbeitungsverzeichnis führen (Art. 25 DSGVO, Datenschutz durch Voreinstellungen). Grundlage: [Architektur](architektur.md), Tabelle der Vorgaben.

## Für Module

Ein Modul erklärt seine eigenen Grenzen genauso: Kurztext an der Stelle, ausführlich in seiner Hilfe oder README. Die [Modul-Vorlage](../templates/module/README.md) zeigt im Abschnitt „Warum die Vorlage so ist“, wie das für Manifest und Endpunkte aussieht.
