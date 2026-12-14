# UX-Review Runde 1

Geprüft: spec.md, build.md, ux-vorschlag.md, Diff `main...HEAD` (Oberfläche, Locales, Hilfe), Screenshots `.cache/browsercheck/20261207T102554Z` (module-aktionen, module-update, backup; Desktop und 360 px).

Gesamteindruck: Die Seite löst die Kritik des Maintainers. Drei Reiter trennen „Installiert“, „Hinzufügen“ und „Updates“. Die Karten sind am Handy kurz (etwa 4 bis 7 Zeilen statt eines ganzen Bildschirms). Speicher, Rechenzeit und Datenbank stehen nur noch zugeklappt unter „Technische Angaben“. „Supervisor“, Docker, Digest und Befehle sind aus dem Vordergrund verschwunden und stehen nur unter „Für die Person, die den Server betreut“. Die Kurzbeschreibungen sind alltagssprachlich und nützlich. Gesperrte Aktionen werden am Ort mit einem Satz erklärt („Sichern geht am Computer.“, „Ändern geht am Computer.“). Die Hilfe `module.md` (de/en, je 59 Zeilen) ist neu gegliedert, die Anker bleiben erhalten. `backup.md` erklärt den neuen Ort von „Alle Module sichern“. Einen Assistenten braucht dieser Job laut Spec nicht (eigener Folgejob). Der Update-Dialog behält „Später“ und „Jetzt nicht“, und „Zurückgestellt (n)“ macht „Jetzt nicht“ nachvollziehbar.

## Befunde
1. [niedrig] Karte (Reiter „Installiert“) – Die Detailseite ist nur über das Menü ⋮ → „Details“ erreichbar. Der Name auf der Karte ist kein Link. Wer selten im System ist, sucht dort nicht. → Den Namen (die Überschrift der Karte) zusätzlich als Link auf die Detailseite machen. Das ist spec-konform und kann im Assistenten-Job mitlaufen.
2. [niedrig] Vorgangsleiste `module-job-bar.tsx` – Ein sehr alter oder hängender Vorgang zeigt „seit 625:30:19“ (Screenshot 04-fortschritt, Testdaten). Für Menschen ist das schwer lesbar und wirkt wie ein Fehler. → Ab einer Stunde „seit über einer Stunde“ zeigen. Den im Vorschlag geplanten Hinweis ab 5 Minuten („Das dauert länger als üblich …“) bringt der Assistenten-Job.
3. [niedrig] Detailseite – Unten steht allein ein Symbolknopf „Aktualisieren“ ohne sichtbare Beschriftung, losgelöst vom Kopf (Screenshot 06-detailseite). → Den Knopf wie auf der Übersicht rechts neben den Namen in den Kopf setzen.
4. [niedrig] Karten am Desktop – In einer Zeile wird die kürzere Karte auf die Höhe der Nachbarkarte gestreckt. Dadurch entsteht viel leere Fläche (Imkerei neben Vereinskasse). → Im Raster `items-start` setzen.
5. [niedrig] Begriffe – `modules.setUpHelp` heißt noch „Hilfe: Nach dem Installieren“ (en „Help: After installing“), die Hilfe-Überschrift aber „Nach dem Hinzufügen“. → Text an die Überschrift angleichen.
6. [niedrig] Detailseite „Was das Modul darf“ – Unter der Überschrift steht noch einmal „Darf in VereinOS:“. Das ist doppelt. → Die Zeile auf der Detailseite weglassen.
7. [niedrig] Hilfe `backup.md`/`module.md` – Einzelne Fachwörter stehen im Fließtext („PostgreSQL-Datenbank“, „SQLite-Datenbank“). → Wo es geht, „Module mit eigener Datenbank-Software“ bzw. „mit Datenbank-Datei“ schreiben. Optional.

Urteil: OK
