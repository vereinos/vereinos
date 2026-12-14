# UX-Review Runde 1

Geprüft: Diff (run.tsx, numbers.tsx, proof-dialog/-list, restore-banner, de/en-Texte, Hilfe de). Keine Browserprüfung selbst, nur Code und Texte gelesen.

## Befunde
1. [niedrig] run.tsx Schritt 1 – Nach der Vorschau stehen „Weiter“ und ein zweiter Knopf „Vorschau erstellen“ nebeneinander. Der zweite wirkt wie eine Wiederholung und lässt eingetragene Anschriften unklar (gehen sie verloren?). → Beschriftung „Vorschau neu erstellen“ und kurzer Hinweis, dass nachgetragene Anschriften bleiben bzw. verworfen werden (je nach Verhalten).
2. [niedrig] run.tsx „Abbrechen“ – Verwirft Vorschau und alle von Hand eingetragenen Anschriften ohne Rückfrage. Bei vielen Nachträgen ärgerlich. → Mindestens Hinweis am Nachtragsabschnitt, oder Abbrechen nur ohne Nachträge sofort, sonst Bestätigung. Kein Blocker, weil die Anschrift bewusst nur im Speicher liegt (Datenschutz).
3. [niedrig] Texte de/en – Fachwörter „Prüfwert“, „Kette“, „Administration“ (numbers.broken, proofs.check) erklärt nur die Hilfe. Für den Kassenwart verständlich, für Kassenprüfer eher auch. → In `numbers.complete`/`broken` einen halben Satz „Prüfwert = Kennzahl, die auf der vorigen Bestätigung aufbaut“ oder Hilfelink auch bei `complete`; „Administration“ durch „die Person, die das System betreut“ ersetzen.
4. [niedrig] run.halted – „Spender sind noch nicht geprüft“ klingt nach Fehler. → „Noch {{remaining}} Spender offen. Mit „Fortsetzen“ geht es weiter; Ausgestelltes bleibt.“
5. [niedrig] Externe in der Nachtragsliste – Der Weg (Spender öffnen, „Ändern“, zurück, Vorschau neu) ist drei Schritte länger als bei Mitgliedern; als Hinweis mit Link aber klar und ehrlich begründet. → Kein Handlungsbedarf, ggf. später direkter Rücksprung mit `year` im Link.

Positiv: dreistufiger Ablauf mit Schrittzeile, Fokus auf Überschrift, aria-live-Fortschritt, Anhalten/Fortsetzen mit Klartext der Sperrgründe, Ausgestelltes bleibt. Vorschau ist ein bewusster Knopf (kein Auto-Laden) und stellt nichts aus. Nachweis-Dialog erklärt in einem Satz, was das Finanzamt akzeptiert, und sagt vorab, dass danach keine Bestätigung mehr möglich ist; Zweitschrift ist nie gesperrt. Nummernliste: ruhiger Hinweis bei `complete`, Alert mit Nummer und Hilfelink bei `broken`, eigener Hinweis bei ungeprüften Doppeln, Lückenzeilen mit Erklärung. Restore-Felder starten leer, Fehler am Feld mit Fokus. Hilfe-Anker #jahreslauf/#nachweis/#nummernliste vorhanden und von den Seiten verlinkt; de/en-Texte parallel und im Ton freundlich. Zustände leer/Rechte (NoAccessPage, nur lesen ohne Aktion)/gesperrt/offline bedacht.

Urteil: OK
