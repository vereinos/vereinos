# UX-Review Runde 2
Geprüft: Commit 96bdf35 gegen die Befunde aus review-ux-1.md (Verlaufstexte, Zeichenfarbe vs. Farbe des Jahrgangs, Datum, i18n de/en).

## Stand der Befunde aus Runde 1
1. REMOVED nur „Entfernt“ – erledigt. Verlauf zeigt „Aus dem Volk genommen – tot“ bzw. „– Verbleib unbekannt“, sonst „Aus dem Volk genommen“.
2. SPLIT_UNDO/TRANSFER – erledigt. „Zurück ins Volk (Ableger rückgängig)“; Umsetzen mit Richtung und Zielname („In das Volk „X“ gesetzt“, „Aus dem Volk „X“ hierher gesetzt“) und Rückfall ohne Namen.
3. Zeichenfarbe bei „Gezeichnet: Nein“ – erledigt. Beschriftung „Farbe des Jahrgangs“ bzw. „Zeichenfarbe“ in Liveanzeige, Zusammenfassung und Kartenansicht.
4. Entfernen als Rückfrage – bewusst offen, kein Blocker.
5. Datum in der Zukunft – erledigt. `max` am Datumsfeld, Prüfung im Schema, verständliche Meldung („Bitte heute oder früher“).
6. Anrede – kein Handlungsbedarf.

## Befunde
1. [niedrig] `queen.form.dayError` (en.json) – „Please a date.“ ist kein richtiger Satz (nicht Teil dieser Änderung). → „Please enter a date.“
2. [niedrig] Verlauf, Ereignis REMOVED – Der Rückfall „Aus dem Volk genommen“ ohne Grund erscheint, wenn die Königin später wieder in einem Volk ist; das ist sachlich korrekt, kein Handlungsbedarf.

## Positiv
- Alle neuen Texte über i18n, de und en gleichwertig; Texte bleiben freundlich und ohne Jargon; `break-words` verhindert Überlauf bei langen Volksnamen am Handy.
- Datum: Browser-Datumswähler sperrt die Zukunft, die Fehlermeldung sagt, was zu tun ist.

Urteil: OK
