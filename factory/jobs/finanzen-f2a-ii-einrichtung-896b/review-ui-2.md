# UI-Review Runde 2
Geprüft: Commit c8b194b0 (opening-dialog, setup.ts, money.ts, accounts.tsx, settings.tsx), Browsercheck-Lauf 20261126T092852Z (20/20 grün, Exit 0), Screenshots 04 (mobil dunkel) und 08 (mobil hell). Screenshot 01 (/settings) nicht angesehen; die Bewertung dort stützt sich auf den Code.

## Befunde
1. [niedrig] web/finanzen/src/pages/settings.tsx (SetupCard) – „erledigt“ steht als Text mit Häkchen, nicht nur als Farbe oder Symbol; das Symbol ist `aria-hidden`, der Text wird vorgelesen → kein Handlungsbedarf. Kategorien zählen nur Kategorien, nicht Kostenstellen (die sind optional); passt.
2. [niedrig] pages/accounts.tsx – Aktionsknöpfe in der Tabelle (Befund 3 aus Runde 1) und die dreifache Karten-Kopie (Befund 4) bleiben offen; bewusst zurückgestellt, kein Blocker.

## Behobene Punkte aus Runde 1
- Befund 1: Bankkonten bekommen `inputMode="text"`, `autoCapitalize="off"`, `spellCheck={false}`, Barkasse bleibt `decimal` (`amountKeyboard`). Der Parser nimmt „-“ und „−“.
- Befund 2: „−12,50 € (überzogen)“ mit U+2212 und Text. Der Screenshot zeigt es zweizeilig, gut lesbar, in beiden Themen kontrastreich. Die Meldung im Dialog nutzt dasselbe Minus.
- Reihenfolge auf /settings: Geschäftsjahr zuerst, dann Konten und Kategorien, dann Einstellungen; die Nummern stehen in den Überschriften.
- Keine festen Farben und keine Inline-Styles im Diff; nur Token-Klassen. Browsercheck meldet keinen Überlauf und keine zu kleinen Ziele auf 360 px (Konten und Kategorien).

Urteil: OK
