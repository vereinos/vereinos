# UI-Review Runde 2
Geprüft: Diff `32a18c66..d685ee1e` (`web/finanzen/src` ohne Locales: inbox-entry.tsx, inbox-sources.tsx) und Fotos in `.cache/browsercheck/20261201T181853Z/screenshots/finanzen/`:
- `eingangskorb-verknuepfen/{mobile-hell,mobile-dunkel,desktop-hell}/gefuhrtes-storno/01-verknupfung-losen-nicht-moglich-grund-mit-nachst.png`
- `eingangskorb/{mobile-hell,mobile-dunkel}/eingangskorb/22-quelle-mit-festem-stichtag.png`
- `eingangskorb/mobile-hell/eingangskorb/03-assistent-schritt-stichtag.png`, `eingangskorb/mobile-dunkel/eingangskorb/04-assistent-schritt-stichtag-mit-knopfen.png`

## Befunde
1. [niedrig] inbox-entry.tsx (`UnlinkWhyNote`, Link „Zum neuen Eintrag“) – Die Fotos zeigen den Link mit ca. 48 px Zeilenabstand zur Hilfe darunter, `min-h-12` ist gesetzt; Touch-Ziel passt. Der Link ist kein Knopf, aber als Textlink mit Unterstreichung ohne Farbe allein erkennbar. Kein Handlungsbedarf.
2. [niedrig] Offline-Satz „Ohne Netz …“ (`data-inbox-unlink-offline`) und der Dialog mit Absatz-Hinweis (Hinweis UND Knöpfe „Abbrechen“/„Lösen“) liegen in diesem Lauf nicht als Foto vor; nur vitest belegt sie. Der Hinweis-Absatz wurde in Runde 1 (Foto 08, mobil hell/dunkel) mit Knöpfen im Bild belegt; die Änderung ist nur Alert → Absatz (`text-body-large`). → Nicht blockierend; bei Gelegenheit Foto `verknupfen/08` und einen Offline-Zustand mit aufnehmen.
3. [niedrig] Assistent Stichtag (03/04): Das „?“-Hilfesymbol steht rechts neben dem Regelabsatz ohne sichtbaren Text, aber mit Rolle/Abstand wie in den übrigen Assistentenschritten (bestehendes Muster, nicht neu in dieser Runde). → Prüfen, dass `aria-label` gesetzt ist („Hilfe“ nie nur als Symbol ohne Namen).

Positiv:
- Tokens: keine festen Farben, keine Inline-Styles; `text-primary`, `text-label-large`, `text-body-large`, `text-on-surface-variant`, vorhandene `Alert`/`HelpLink`/`Button`. Link-Klassen entsprechen dem bestehenden Textlink-Stil.
- 360 px (mobile-hell/dunkel, `gefuhrtes-storno/01`): Grund, nächster Schritt („Der neue Eintrag steht unter „Offen“. Auf seiner Seite führen zwei Schritte …“), Link „Zum neuen Eintrag“ und „Hilfe: Geänderter Eintrag“ (Symbol mit Text, nicht allein) stehen im Bild; keine Seitenrolle, Zeilen brechen sauber um. Desktop-hell nutzt die Breite, Text läuft in zwei Zeilen, Link und Hilfe linksbündig mit dem Text.
- Hell und dunkel: Link (grün unterstrichen), Hilfe, Info-Symbole und Fließtext gut lesbar, Kontrast augenscheinlich ≥ AA; Information nie nur über Farbe (Symbol plus Text).
- Quellenkarte (22) hell/dunkel: neuer Text „Der Stichtag steht fest, weil von dieser Quelle etwas gebucht ist. Auch eine stornierte Buchung zählt dabei mit.“ in `text-body-small`, bricht in der schmalen Spalte auf fünf Zeilen, ohne das Layout zu sprengen; Knöpfe „Jetzt abholen“/„Stichtag ändern“ ca. 48 px hoch. Zweite Variante („nur verknüpft“) nur per vitest belegt, im Layout gleich gebaut.
- Assistent Stichtag (03 hell, 04 dunkel): einheitlicher Satz zu Regel und Ausnahme, Feld, „Zurück“/„Weiter“, „Später“/„Jetzt nicht“ komplett im Bild; Knöpfe ≥ 48 px; Eingabefeld mit sichtbarem Rahmen.
- Hilfelink einmal: im Code `!asking && help` plus `extra` im Dialog; nie doppelt.
- Offline: Knopf deaktiviert plus erklärender Satz (kein stummer grauer Knopf).

Urteil: OK
