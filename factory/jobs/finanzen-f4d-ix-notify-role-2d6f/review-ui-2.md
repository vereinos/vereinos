# UI-Review Runde 2
Geprüft: `git diff 430c1cd6..HEAD -- web/`, `web/finanzen/src/components/yes-no.tsx`, `web/app/src/index.css`, Fotos 01, 02 und 07 (mobile-hell und mobile-dunkel) aus Lauf `20261201T181437Z`, Foto 01 mobile-hell aus Lauf `20261201T180612Z`.

## Befunde
1. [niedrig] `web/e2e/flows/finanzen-vorjahr/freigaben.spec.ts` (Foto 01) – Das axe-Ergebnis `target-size` des ersten Laufs ist ein Messartefakt, kein Mangel der Seite. Das Ja/Nein-Radio liegt in `yes-no.tsx` in einem `<label class="min-h-12 min-w-24 …">`. Das Touch-Ziel ist die ganze Beschriftung, mindestens 48 px hoch und 96 px breit, unabhängig von der Rollposition. Das Rund (`size-5`, 20 px) selbst hat zur Nachbaroption einen Abstand von deutlich über 24 px. Im alten Foto 01 verdeckt die klebende Kopfleiste das Ja/Nein fast ganz; axe misst dann nur den sichtbaren Rest des Kreises (unter 24 px). Das Verdecken beim Rollen von Hand ist kein Bedienproblem, die Person rollt weiter. Bei Tastaturfokus bleibt das Feld frei: `index.css` setzt `scroll-padding-top: 16` (64 px, Höhe der Kopfleiste) und `scroll-padding-bottom: 20` (80 px, Navigationsleiste). Der Fokus wird also nie unter die Leiste gerollt (WCAG 2.4.11 erfüllt). Das Umstellen der Aufnahme auf den Hinweis ist deshalb vertretbar, und das neue Foto 01 zeigt Ja/Nein vollständig. → Backlog (optional): Der Browsercheck kann bei halb verdeckten Elementen unter klebenden Leisten falsch melden; der Aufnahme-Schritt `show()` sollte Elemente immer unter die Kopfleiste rollen (Abstand = scroll-padding).
2. [niedrig] Fehlt weiterhin, wie schon in Runde 1: Finnisch, Chinesisch, Griechisch und Bulgarisch sind in dieser Änderung nicht belegt (nur de/en). Die Komponenten wachsen mit dem Text. Kein Handeln.

Keine Befunde hoch oder mittel.

Beleg Runde 2:
- Neuer Hinweis: Foto 01 hell und dunkel zeigt den Hinweis in sechs Zeilen bei 360 px. Hinweis, Feld und Knopf „Speichern und Rolle beantragen“ stehen im selben Bild, zusätzlich Ja/Nein, Titel und Hilfe. Der Knopf ist etwa 48 px hoch. Keine Seitenrolle, Symbol und Text (nicht nur Farbe). Der Kontrast im Dunkel ist gut (heller Text auf dunklem Grün, dunkle Schrift auf hellem Knopf). Das Feld hat einen deutlichen Fokusrahmen.
- Wartemeldung: Foto 02 (hell) zeigt Sanduhr-Symbol, Text und „Zu den Freigaben“ (≥ 48 px). Die Meldung trägt einen deutlich sichtbaren Fokusrahmen (Primärfarbe, mehrere Pixel stark, gut abgesetzt von Fläche und Hintergrund), liegt unter der Kopfleiste und ist vollständig im Bild. Bemerkung: Das Foto zeigt die Meldung auf der Einrichten-Seite; so ist der Ablauf dort gewollt (Meldung nimmt den Fokus), siehe `settings.tsx` `focus={link}`.
- Foto 07 (Assistent): hell und dunkel zeigen auf der Zusammenfassung die Wartemeldung mit zwei Absätzen und „Zu den Freigaben“, lesbar, ohne Seitenrolle, mit ausreichendem Kontrast. Der Zeilenumbruch „Kasse / einrichten“ steht in den Anführungszeichen getrennt, das ist rein kosmetisch.
- Tokens: Der Diff enthält keine festen Farben und keine Inline-Styles. Es werden `Message`, `Button` und `YesNo` wiederverwendet. Es gibt keine externen Schriften oder CDNs.

Urteil: OK
