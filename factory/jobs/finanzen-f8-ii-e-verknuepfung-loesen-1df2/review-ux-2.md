# UX-Review Runde 2

Gesehen: die vier Fotos (mobile-hell) sowie Diff 32a18c66..d685ee1e (de.json, en.json, Hilfe de/en, Verfahrensdoku). Hilfe `finanzen-abschluss#wiederoeffnen` gegengelesen.

## Zu Runde 1
1. Behoben (mittel 1). Foto `gefuhrtes-storno/01`: Grund „Die Quelle hat diesen Eintrag inzwischen geändert“, dann „Der neue Eintrag steht unter „Offen“. Auf seiner Seite führen zwei Schritte durch Storno und Neubuchung.“, darunter der Link „Zum neuen Eintrag“ und „Hilfe: Geänderter Eintrag“. Der Link führt über `unlink_next` auf `/inbox/<n>` der höchsten Revision, also wirklich hin. Der Fall „schon entschieden“ hat eigene Texte (`newer_revDone`, `reversedDone`: „Seine Seite zeigt, wie.“). Abgeschlossenes Jahr: Korrektur von Hand im laufenden Jahr, Wiederöffnen vor der Kassenprüfung mit zweiter Person, Link „Hilfe zum Wiederöffnen“ auf `finanzen-abschluss#wiederoeffnen`. Das stimmt mit der Abschluss-Hilfe überein (zwei Personen, nur vor der Kassenprüfung, danach im offenen Jahr korrigieren). „Geschäftsjahr des Eintrags oder der Buchung“ ist jetzt genannt (niedrig 6 erledigt).
2. Behoben (mittel 2). Hilfe de/en: „wie weiter unten unter [Geänderter Eintrag](#geaendert) und [Storno der Quelle](#storno) beschrieben“ (en: „below“), die Anker existieren. Zeile 9 vereinfacht („… erinnert sie daran, dass sich ihr Stichtag nur bis dahin ändern lässt“). Beide Dateien haben 50 Zeilen. Der Absatz zum geschlossenen Jahr steht eigenständig und ist gut verständlich.
3. Behoben (mittel 3). Regel und Ausnahme lauten an allen Stellen gleich (Assistent `fixed`, `check.intro`, `cutoff.intro`, `source_booked`, `beforeCutoff`, Hilfe de/en). An knappen Stellen (`link.cutoff`) steht nur die Regel. Das „Solange … Solange“ ist weg. Foto 03/04 liest sich flüssig. Die Quellenkarte unterscheidet „gebucht“ (Foto 22: „… weil von dieser Quelle etwas gebucht ist. Auch eine stornierte Buchung zählt dabei mit.“) und „nur verknüpft“ (`fixedLinked`: „Löst du die letzte Verknüpfung, lässt er sich wieder ändern, außer die Quelle hat einen verknüpften Eintrag storniert.“). Das ist verständlich und richtig.
4. Niedrige erledigt: Der Knopf ist nur noch beim Laden/offline grau, dann steht „Ohne Netz …“ da. Die Rückfrage ohne Belegnummer (`hintPlain`/`askPlain`) ist verständlich. Der Hilfelink erscheint nicht doppelt. Weg zur Seite (niedrig 4) bleibt offen, ist kein Blocker.

## Fotos
- `gefuhrtes-storno/01`: Grund, nächster Schritt, Link „Zum neuen Eintrag“ und Hilfelink sind im Bild (360 px, lesbar).
- `22-quelle-mit-festem-stichtag`: Karte „Spenden“ mit Hinweis zum festen Stichtag; ohne „Stichtag ändern“, nur „Jetzt abholen“, „Vorschläge ansehen“.
- `03` und `04`: Hinweis (Regel plus Ausnahme, Hilfe-Symbol) UND Knöpfe „Zurück“, „Weiter“, „Später“, „Jetzt nicht“ sind im Bild. In 04 beginnt darunter die Erklärung zu „Später“.

## Befunde
1. [niedrig] Hilfe `finanzen-eingangskorb` (de/en), Satz „Ist nur verknüpft und nichts gebucht, wird er wieder änderbar, sobald du die letzte Verknüpfung löst“ – nennt nicht, dass ein Storno an einem verknüpften Eintrag das verhindert, anders als die Quellenkarte (`fixedLinked`). → Optional „(außer die Quelle hat einen verknüpften Eintrag storniert)“ ergänzen; der Satz davor sagt es sinngemäß schon.

Urteil: OK
