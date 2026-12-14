# UX-Review Runde 2
Geprüft: Commit 36121e00 (Oberfläche, de+en, Hilfe de+en) und die sechs Fotos unter `mobile-hell`.

## Prüfung der Runde-1-Befunde
1. (hoch, Dialog nennt Folge) behoben. Foto `freigaben-mit-zweiter-person/01`: Dialog "Vier-Augen-Prinzip einschalten?" mit "Wichtig: Danach kann niemand es allein wieder ausschalten, auch du nicht ...", Link "Hilfe: Rollen", Häkchen "Ich habe verstanden: Allein kann ich das Vier-Augen-Prinzip nicht wieder ausschalten." und Knopf "Vier-Augen-Prinzip einschalten", ohne Scrollen erreichbar (E2E prüft Knopf vorher aus).
2. (hoch, Weg konkret) behoben. "Verwaltung → Rollen" und "Verwaltung → Konten" in Dialog, Karte (`fourEyes.how`), Hilfe `finanzen-einrichten.md#vier-augen` und `finanzen-freigaben.md#eine-person`; "im Kern"/"Modul kennt keinen Weg" ersetzt durch "Das ist Absicht: So kann niemand die Kontrolle allein umgehen"; Link `/hilfe/rollen`. de und en gleichwertig.
3. (mittel, Karte am Handy) behoben. Foto `10-einrichten-ausschalten-beantragt`: Zustand, dann Sanduhr-Wartemeldung mit Knopf "Zu den Freigaben", dann Warnung in 3 Sätzen; "Wer bestätigt was" folgt darunter (im Foto abgeschnitten, per Unit-Test und Locale belegt).
4. (mittel, richtige Rechte) behoben. Warnung: "Bestätigen" kann alles freigeben, "Buchen" allein nur Stornos; Liste: Storno Buchen/Bestätigen, Abschluss Abschließen/Bestätigen, Ausschalten Bestätigen/Einrichten.
5. (mittel, Sanduhr) behoben. Foto `abschluss-mit-freigabe/01`: Sanduhr statt Häkchen bei "Abschluss 2025 beantragt", auch bei "Ausschalten beantragt".
6. (mittel, zurückziehen/Bestätigt wird) behoben. "ziehe den Antrag zurück und stelle ihn neu" im Hinweis (Foto 01 sichtbar), Dialog und `mineText`; Karte mit "Bestätigt wird: ..."; Foto `03`: Bestätigen-Dialog nennt "genau diesen Kontoauszügen und Übertragskorrekturen" und "wird nichts abgeschlossen", wenn sich etwas geändert hat, plus Kontoauszug-Betrag.
7. (niedrig) behoben: `checklist_changed_approval` rät der zweiten Person zum Ablehnen und Bescheid-Sagen.
8. (niedrig) behoben: "Läuft ab: 07.12.2026, 15:17, noch 7 Tage". Auf 360 px bricht es in der Wertspalte nach "noch 7" um (Fotos 12 und 03), lesbar.
9. (niedrig) behoben: "Buchungen und Kontoänderungen sind davon noch nicht betroffen."

Weitere Fotos: `12-freigaben-ausschalten-bestatigen`: klarer Dialog, Folge in einem Satz, roter Knopf "Ausschalten", Abbrechen. `unbekannte-freigabe/01`: Karte "Unbekannte Freigabe" mit Sanduhr "Wartet", Handlungshinweis (Seite neu laden, sonst Administration fragen), "Bestätigen lässt sich diese Freigabe hier nicht", kein Bestätigen-Knopf.

## Befunde
1. [niedrig] Einschalten-Dialog (`onConsequence`) – "Vereinsverwaltung" und "Verwaltung" im selben Satz, dazu in der Hilfe "Administration"; mehrere Wörter für dieselbe Stelle. → Überall "Verwaltung" verwenden.
2. [niedrig] Einschalten-Dialog – Der "Wichtig"-Absatz ist am Handy etwa acht Zeilen lang und der Satz nach dem Doppelpunkt schachtelt. → Bei Gelegenheit zwei kurze Sätze; kein Blocker, da Häkchen und Hilfe-Link vorhanden sind.
3. [niedrig] Foto 12 – "Mit deiner Bestätigung ... Neue Stornos und Abschlüsse wirken dann ohne zweite Person" und direkt darunter "Danach wirken Stornos und Jahresabschlüsse wieder sofort, ohne zweite Person" sagen dasselbe doppelt. → Einen der beiden Sätze streichen.
4. [niedrig] Foto `unbekannte-freigabe/01` – Art "OPEN_CASH" ist ein technischer Wert; sinnvoll für die Fehlersuche, für Laien neutral. Kein Handlungsbedarf.

Nicht beanstandet: i18n de+en vollständig, Zustände (leer, Fehler, ohne Rechte, unbekannte Freigabe) bedacht, Sanduhr und Häkchen konsistent.

Urteil: OK
