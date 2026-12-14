# Browser-Bestätigung Personen: Druck quer, 360 px, Fokus nach Passkey, axe „ungeprüft“

## Ziel
Aus den Reviews W3a/W3b (personen-uebersichten-b-7c8c) sind fünf Punkte offen, die nur im Browser zu bestätigen sind. Vor dem Final Release sollen sie mit `./scripts/browsercheck --core` belegt sein, nicht nur durch Lesen des Codes. Danach zeigt der Bericht auch, warum axe etwas „ungeprüft“ lässt, und billige Ursachen sind behoben.

## Umfang
Nur `web/e2e/` (Abläufe, Prüfwerkzeug), kleine Korrekturen in `web/app`/`web/topbar`/`web/ui` und `docs/browserpruefung.md`. Pro Punkt:

1. **Druck quer, ohne leere erste Seite** (`flows/core/wer-darf-was.spec.ts`, Helfer in `flows/core/print.ts`): Nach `expectPaper` erzeugt `page.pdf({ preferCSSPageSize: true })` ein PDF. Nur Desktop-Projekte (hell und dunkel), weil `page.pdf` den Viewport nicht beachtet. Ein neuer Helfer `pdfPages(buf)` liest ohne neue Abhängigkeit die Seitenobjekte und `/MediaBox` aus dem Skia-PDF. Erwartet wird genau 1 Seite (zwei Zeilen Tabelle), und die Breite ist größer als die Höhe. Gelingt das Auslesen nicht zuverlässig, dann ersatzweise unter `emulateMedia print` den Abstand von `[data-print-head]` zum Dokumentanfang prüfen (< 1 Seite) und kein `break-before` an Vorfahren.
2. **360 px** (derselbe Ablauf, Zweig `onPhone()`): Zusätzlich prüfen, dass nicht seitlich gerollt wird (`documentElement.scrollWidth <= clientWidth`). Die Liste, der Knopf „Drucken“ und das geöffnete Panel liegen ganz im Viewport, und der Knopf „Drucken“ ist mindestens 48 px hoch. Die Screenshots `01-…auf-dem-handy` (hell/dunkel) werden gesichtet. Das Ergebnis steht im Bericht des Jobs.
3. **Fokus nach Passkey im Abteilungsleitungs-Dialog** (`flows/core/abkuerzungen.spec.ts`, dort läuft `department-lead-dialog.tsx`): Nach `withFreshConfirmation` beim Ernennen gilt: `document.activeElement` ist nicht `body` und liegt im Dialog. Erwartet ist die Überschrift „Aktuelle Leitung“ (`h3` mit `tabIndex=-1`, `currentHeading`). Ist das Abberufen mit den schon gespielten Routen (DELETE auf `…/scoped/*/*`) ohne neue Daten möglich, wird es ebenso geprüft.
4. **`personCopy.open` „Finnisch“**: Befund vorab: `web/app/src/locales/fi.json` ist leer (`{}`), wie alle Sprachen außer de/en. `OFFERED` ist `['de','en']`. Finnisch ist also nicht wählbar und fällt auf en zurück. Dem Release fehlt hier nichts, und es wird keine Übersetzung angelegt. Bestätigt wird stattdessen der Umbruch: In `abkuerzungen.spec.ts` wird vor dem Klick auf `personCopy.open` im Projekt mobile-hell der Text des Knopfs per `evaluate` durch eine lange finnische Zusammensetzung ersetzt (ein Satz mit Wörtern über 25 Zeichen). Dann gilt: Der Knopf bricht um, liegt im Viewport, hat `text-align: start`, und es wird nicht seitlich gerollt. Danach wird der Text zurückgesetzt. Der Befund steht im Bericht des Jobs.
5. **axe „ungeprüft“** (`web/e2e/src/check.ts`, `report.ts`): Befund vorab aus dem Lauf 20261209T181542Z: Das sind keine Seiten ohne axe-Aufruf, sondern `axe.incomplete`. Es gab 289 Treffer (121 eindeutige, der Bericht zählt 109): 269 `color-contrast`, 16 `aria-valid-attr-value` (`button[aria-controls]` auf eine nicht vorhandene ID) und 4 `label-content-name-mismatch` (`vos-topbar .profile-btn`). Umsetzung:
   - a) Der Hinweis nennt den Grund aus `node.any/none[].data.messageKey` bzw. `message`, z. B. `color-contrast (ungeprüft, bgOverlap): …`. `report.md` zählt „axe ungeprüft“ zusätzlich je Grund.
   - b) Vor `axe` laufende Animationen und Übergänge abwarten (`document.getAnimations()`, höchstens 1 s). Ein halb eingeblendeter Dialog ergibt sonst „ungeprüft“.
   - c) `aria-controls` nur setzen, wenn das gesteuerte Element im DOM ist (Menü/Aufklapper zu), als kleine Korrektur in der betroffenen Komponente.
   - d) Der Profil-Knopf der Kopfleiste: Der sichtbare Text (Initialen) ist Teil des zugänglichen Namens, oder die Initialen sind `aria-hidden`.
   - e) Was danach bleibt (z. B. Kontrast über `::backdrop`, Verlauf, Pseudo-Inhalt), kommt je Grund mit Erklärung in `docs/browserpruefung.md`. Es bleibt ein Hinweis und wird nicht unterdrückt.

**Fehlschlag:** Ein kleiner Produktfehler (CSS-Regel, Fokusziel, Attribut, höchstens etwa 30 Zeilen in `web/`) wird im Job behoben und mit dem neuen Test belegt. Größere Fehler (Umbau einer Seite, Kern/Modul nötig, Druckpfad grundsätzlich falsch) werden nicht gebaut. Sie kommen als `test.fixme` mit Verweis und als Eintrag in `factory/backlog.md`, die Meldung steht im Bericht des Jobs.

**Zeitbudget:** Jede Erweiterung kostet höchstens 60 s je Projekt. Gemessen wird die Dauer des Ablaufs vorher/nachher im Bericht. Der volle Lauf `--core` bleibt unter 20 min (zuletzt 658 s). Die Animations-Wartezeit aus 5b ist gedeckelt, und ihr Gesamtzuschlag steht im Bericht.

## Nicht im Umfang
Kern- und Modulcode, Migrationen, neue npm-/Go-Abhängigkeiten. Übersetzungen ins Finnische oder andere Sprachen. Das Unterdrücken von axe-Hinweisen über `allow.ts`. Die Kontraste der gesperrten Karten (Review-Nebenbemerkung) nur, wenn 5a sie als eigenen Grund zeigt.

## Akzeptanzkriterien
1. `wer-darf-was` (desktop-hell/-dunkel): Das PDF hat genau 1 Seite im Querformat (Breite > Höhe). Ein Gegentest mit absichtlich entferntem `page: wide` (lokal, nicht committet) macht den Test rot.
2. `wer-darf-was` (mobile-hell/-dunkel): Es wird nicht seitlich gerollt, Liste/Panel/Druckknopf liegen im Viewport, und der Druckknopf ist mindestens 48 px hoch.
3. `abkuerzungen`: Nach der Passkey-Bestätigung hat die Überschrift der aktuellen Leitung im Dialog den Fokus, nicht `body`. Das gilt in allen vier Projekten.
4. `abkuerzungen` (mobile-hell): Der Knopf `personCopy.open` mit langem Text bricht um und bleibt im Viewport. Der Bericht des Jobs hält fest, dass fi leer und nicht angeboten ist.
5. Die Hinweise „axe ungeprüft“ in `report.json` nennen einen Grund, und `report.md` zählt je Grund. Ein neuer Test in `report.test.ts` deckt das ab.
6. Im vollen Lauf `--core` sind `aria-valid-attr-value` und `label-content-name-mismatch` als „ungeprüft“ bei 0. Die Zahl der `color-contrast`-Treffer „ungeprüft“ ist kleiner als 269, oder der Bericht begründet, warum nicht. `docs/browserpruefung.md` erklärt die verbleibenden Gründe.
7. `./scripts/check` ist grün. `./scripts/browsercheck --core` endet mit Exit 0 in unter 20 min, und jeder geänderte Ablauf wird je Projekt höchstens 60 s länger.

## Sicherheit & Datenschutz
Es werden nur die gespielten Testpersonen (`e2e-wdw-*`, Personen aus dem Setup) verwendet. Das PDF wird nur im Speicher ausgewertet und nicht abgelegt. Der Grund in den axe-Hinweisen enthält Selektoren, aber keine Inhalte. Personennamen kommen weiter nicht ins Log. Es gibt keine neuen Rechte und keine Datenarten.

## Vorbild
Die Playwright-Abläufe der Stockkarte (`page.pdf` für Druckprüfungen) und der vorhandene Helfer `printout.ts`/`printWidth`.

## Später
- Echte Übersetzungen (fi u. a.) über `scripts/i18ncheck`, sobald 90 % erreicht sind. Dann den Umbruch mit echtem Text prüfen.
- Kontrast über `::backdrop` selbst messen (Pixel aus dem Screenshot), falls axe dauerhaft „ungeprüft“ bleibt.
