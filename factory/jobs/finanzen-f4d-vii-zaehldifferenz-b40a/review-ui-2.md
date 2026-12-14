# UI-Review Runde 2
Gesehen (Pfad `WT/.cache/browsercheck/20261201T151322Z/vorjahr/screenshots/finanzen-vorjahr/freigaben/<projekt>/zahlung-mit-differenz-mit-freigabe/`): 01, 02, 05, 06 in mobile-hell und mobile-dunkel, 06 in desktop-hell. Diff b7aa19b1 (web/finanzen, web/e2e): nur Tokens und vorhandene Komponenten (`HelpLink`), keine festen Farben, keine Inline-Styles.

## Zu Runde 1
- Befund 2 (Hilfe ohne Text): behoben. 05/06 zeigen „Hilfe zur Zählung“ mit Symbol und Text links neben „Abbrechen“, hell und dunkel gut lesbar, ohne Überlauf.
- Befund 3 (Foto 01): behoben. Hinweis und Knopf „Zählung beantragen“ stehen zusammen im Bild, über der Navigationsleiste, nicht verdeckt; Knopf nicht rot (hell dunkelgrün, dunkel hellgrün).
- Befund 4 (Kategorie-Zeile): behoben. In 05/06 steht der Wert „Kassendifferenz“ rechtsbündig auf eigener Zeile in der Spalte der übrigen Werte (Ende bei x≈634); auf Desktop (06) einzeilig.
- Befund 5: unverändert Hinweis (Dialog scrollt; 06 zeigt beide Knöpfe im Bild, 05 den Anfang). Kein Mangel.
- Befund 1 (roter „Differenz buchen“): vom Orchestrator bewusst nicht geändert, hier nicht erneut bewertet. Hinweis fürs Backlog: Die einheitliche Regel „Bestätigen = destructive“ färbt auch unkritische Bestätigungen (Zählung, Konto wieder aktivieren) rot; sinnvoller wäre Rot nur für Unumkehrbares mit Verlust (Storno), alles andere primär. Ob die Regel für alle Freigaben bleibt, ist eine Backlog-Entscheidung.

## Befunde
1. [niedrig] Foto 02 (mobile) – längere Wartemeldung läuft ohne Überlauf, ohne Seitenrolle, Sanduhr plus Text (nicht nur Farbe), „Zu den Freigaben“ als Knopf ca. 48 px hoch, hell/dunkel lesbar. Die Meldung ist mit fünf Absätzen lang, aber gegliedert → kein Handlungsbedarf.
2. [niedrig] Foto 05/06 – „Läuft ab … noch 7 Tage“ bricht mit „Tage“ allein in die zweite Zeile; lesbar, nur unschön → optional Zusatz „noch 7 Tage“ als eigene Zeile oder `text-end` mit Umbruch vor „noch“.
3. [niedrig] Foto 05/06 – Größe der Zielfläche von „Hilfe zur Zählung“ lässt sich am Bild nicht messen (Zeile wirkt ≈ 40–48 px hoch); `HelpLink` ist die vorhandene Komponente, daher nur zur Kenntnis.

Kontrast: Text und Knöpfe in beiden Themen ausreichend (weiße Schrift auf Rot hell, dunkles Rot auf Rosa dunkel; Links grün/hellgrün auf Dialogfläche). Hilfe-Text-Sprachen: Texte laufen über i18n, Umbrüche mit deutscher Länge unauffällig.

Urteil: OK
