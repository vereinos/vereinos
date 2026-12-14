# UI-Review Runde 2
Geprüft: Commit f111fcd4 (web/), Fotos unter WT/.cache/browsercheck/20261130T125619Z/vorjahr/screenshots/finanzen-vorjahr/freigaben/<variante>/freigaben-mit-zweiter-person/ (02 mobile-hell/-dunkel, 03 mobile-hell/desktop-dunkel, 05 mobile-dunkel, 07 mobile-hell, 08 mobile-hell/desktop-hell, 01 mobile-dunkel).

## Geprüft und in Ordnung
- Storno-Dialog 360 px (hell und dunkel): „Storno beantragen“ liegt ganz im Dialog, über dem unteren Rand, Höhe ca. 48 dp; Hinweis fünf Zeilen, nichts abgeschnitten, keine Scrollleiste nötig. Der E2E-Test prüft das zusätzlich per Bounding Box. `web/ui` unverändert.
- Zugängliche Namen: „Bestätigen/Ablehnen/Zurückziehen: Storno von <Nr>“ beginnen mit dem sichtbaren Text (WCAG 2.5.3 erfüllt); sichtbarer Text bleibt kurz („Zurückziehen“ auf Foto 08).
- Kassenbuch nach Antrag (03 desktop-dunkel): genau eine Leiste mit der Meldung und dem Link „Zu den Freigaben“; die Zählleiste erscheint erst nach Neuladen (07: „1 Freigabe wartet auf eine zweite Person.“ mit Link, Knopf ≥ 48 dp). Zeilenknopf „Zur Freigabe“ und Marke „Storno wartet auf Freigabe“ tragen Text, nicht nur Farbe.
- Bestätigen-Dialog (05 mobile-dunkel): Zeile „Gegenbuchung -41,00 €“ sauber ausgerichtet, lange Werte („Läuft ab am“) brechen rechtsbündig in die zweite Zeile, kein Überlauf; Kontrast von Text und Knopf „Storno buchen“ ausreichend.
- Einrichten-Karte (01 mobile-dunkel): mit den zusätzlichen Sätzen rund 10 Zeilen Text plus 8 Zeilen Warnung, passt in die Karte, keine horizontale Rolle, „Ausschalten“ sichtbar. Tokens, keine festen Farben oder Inline-Styles im Diff.
- Zurückziehen (08 mobile-hell/desktop-hell): Hinweis „Sag ihr Bescheid …“ lesbar, Knopf und Hilfelink im Fokusbereich; Desktop nutzt zwei Spalten, die Offen-Karte steht links allein (schmal, aber ok).

## Befunde
1. [niedrig] web/finanzen/src/pages/ledger.tsx (Storno-Dialog, Foto 02) – Zwischen dem Vier-Augen-Hinweis und dem Link „Wie storniere ich richtig?“ steht ein auffällig großer Leerraum (ca. 80 px), der Hinweis ist eingerückt, wodurch der Dialog mehr scrollt als nötig → Abstand der Hinweiszeile prüfen (Spaltenabstand statt zusätzlichem Rand).
2. [niedrig] Foto 02 – Das Datumsfeld zeigt „11/30/2026“ (Browser-Locale des Testbrowsers), nicht „30.11.2026“ → nur Testumgebung (Locale en-US); kein Befund am Code, bei Gelegenheit Locale de-DE im Browsercheck setzen.
3. [niedrig] Foto 03 mobile-hell – Der Ausschnitt zeigt die Karte „Zur Freigabe“, nicht die Meldungsleiste (liegt oberhalb des sichtbaren Bereichs) → Leiste vor der Aufnahme in den Blick scrollen, wie bei 07 gemacht.
4. [niedrig] Foto 03 desktop-dunkel / 08 desktop-hell – Die Vollseitenaufnahme zeigt die feste Kopfzeile und Seitenleiste mitten im Bild (Artefakt der Aufnahme, kein Layoutfehler) → keine Änderung nötig.

Keine Befunde „hoch“ oder „mittel“.
Urteil: OK
