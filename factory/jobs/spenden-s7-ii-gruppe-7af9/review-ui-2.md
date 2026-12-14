# UI-Review Runde 2

Geprüft: Diff `web/spenden` (app-nav.tsx, nav.ts, group.test.tsx), Fotos des Laufs 20261130T151811Z. Angesehen: mobile-hell 02 und 03, mobile-dunkel 04 und 05, desktop-hell 03 und 05, desktop-dunkel 02 und 04. Nicht einzeln angesehen: die übrigen Kombinationen (z. B. desktop-hell 02, mobile-hell 05); dort gilt dieselbe Menülogik des Kerns, axe lief laut build.md grün.

## Befunde
1. [niedrig] web/spenden/src/components/app-nav.tsx:66 – Die Änderung ist minimal und sauber: nur Attribut `group` und Konstante, keine festen Farben, keine Inline-Styles, kein neuer Baustein, Symbol `drop` kommt aus dem Menü des Kerns. Kein Handlungsbedarf.
2. [niedrig] Aktiv-Markierung – In Ordnung. Auf `/` ist „Spenden“ (Tropfen) als einziges Ziel markiert (mobile-hell 03, desktop-hell, desktop-dunkel). Auf `/donors` ist „Mehr“ markiert (mobile-dunkel 05, desktop-hell 05), „Spenden“ nicht. Vitest sichert genau ein `aria-current`. Hinweis: Auf den Fotos ist die Markierung „Mehr“ nur ein heller Kapselhintergrund; neben dem Fokusrahmen (Tastatur, aus dem Ablauf) ist sie unauffällig, aber vorhanden und Sache des Kerns.
3. [niedrig] Symbol `drop` – Gut unterscheidbar von Liste (Kassenbuch), Dokument (Kassenbericht, in „Mehr“ auch Bestätigungen), Personen (Gruppentest, Spender). Doppelte Symbole `description` (Kassenbericht und Bestätigungen) und `people` (Gruppentest und Spender) kommen aus den Fremdseiten und dem Testkern, nicht aus diesem Job; in Gruppe und „Mehr“ stehen sie nicht nebeneinander.
4. [niedrig] Erreichbarkeit unter „Mehr“ – Alle eigenen Seiten sind erreichbar: Spender, Bestätigungen, Import, Einstellungen, Einrichtung (mobile-hell 02, desktop-dunkel 02, je 5 Zeilen, Zeilenhöhe etwa 56 px mobil, Symbol plus Text). „Zuwendungen“ fehlt dort absichtlich (ersetzt durch „Spenden“). Mit den Testvorlagen gibt es 4 Gruppenseiten plus Mehr = 5 Ziele; höchstens fünf eingehalten.
5. [niedrig] Raster – Nur die Kachel „Finanzen“ (hervorgehoben als aktuelle App), keine Kachel „Spenden“; daneben „Verein“ sowie „Mein Bereich“ und „Meine Spenden“ unter „Für mich“ (mobile-dunkel 04, desktop-dunkel 04). Wie in der Spec.
6. [niedrig] Hell/Dunkel – Bar, Rail, Mehr-Fenster und Raster sind in beiden Themen gut lesbar; Aktiv-Kapsel, Symbole und Text haben erkennbar ausreichenden Kontrast (nach Sicht, nicht gemessen; axe grün). Die Seiteninhalte (Warnkarte, Tabellen) sind nicht Teil der Änderung.
7. [niedrig] Seiten ohne Menü (`/mine`, „Kein Zugriff“) – Kein Foto; durch Vitest (`nav` ist null ohne `spenden.lesen`) und `mine.spec.ts` (prüft `vos-nav`) gedeckt. Wie in der Spec gewollt.
8. [niedrig] Hinweis Kern (`<vos-nav>`, nicht dieser Job, Backlog-Zeile aus dem Beiträge-Job besteht): Das Ziel „Kassenbericht“ wird in der mobilen Leiste auf 360 px zu „Kassenbe…“ gekürzt (mobile-hell 03, mobile-dunkel 05), in der Rail auf Desktop füllt „Kassenbericht“ die 80 px Breite fast ganz aus; bei Finnisch/Chinesisch ist Ähnliches zu erwarten. Der Rail-Titel „Finanzen“ ist sehr klein. Die Leistenziele sind etwa 144 px breit und gut größer als 48 px Höhe. Das Kürzen ist ein Kernthema, nicht von Spenden zu lösen; „Spenden“ und „Mehr“ sind kurz genug.
9. [niedrig] PWA/Sprachen – Keine neuen Schriften, CDNs oder Texte; Beschriftung „Spenden“/„Donations“ kommt aus `app.name`, kurz in allen Sprachen. Offline-Verhalten unverändert.

Keine Befunde der Stufe hoch oder mittel.

Urteil: OK
