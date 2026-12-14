# UI-Review Runde 1
## Befunde
1. [niedrig] web/spenden/src/app.tsx:50-55 – Ohne Modulrecht rendert Layout kein AppNav (`nav=false`). Das ist gewollt. Rahmen (TopBar mit Raster-Knopf, `main#main`, Skip-Link, max-w-6xl, p-4) bleibt gleich. Screenshots 360 px und Desktop, hell und dunkel: kein horizontaler Überlauf, Überschrift h1 „Meine Spenden“, Raster zeigt „Für mich“ mit aktivem Eintrag (aria-current im e2e geprüft). Keine Änderung nötig.
2. [niedrig] Fokus nach Navigation aus dem Raster – Das Raster schließt (e2e prüft `grid` hidden), `main` hat tabIndex=-1. Ob der Fokus nach dem Seitenwechsel auf h1 oder main gesetzt wird, ist im Diff nicht belegt. Das Verhalten entspricht den übrigen Seiten (Layout unverändert), daher kein neues Problem → bei Gelegenheit einen e2e-Check auf `document.activeElement` ergänzen.
3. [niedrig] Leerzustand (pages/mine.tsx:57) – `Empty` mit Titel `mine.empty` und Text `mine.emptyNext` (i18n, de+en) neben h1; neutral formuliert und ohne Sackgasse (Hinweis auf die Kasse). Das ist für Ohne-Recht-Nutzer ohne Menü ausreichend. Kein Screenshot des Leerzustands vorhanden (nur Ida mit Daten) – durch Unit-Test abgedeckt (h1, Text, kein „Kein Zugriff“, kein vos-nav).
4. [niedrig] Tokens/Barrierefreiheit – Der Diff enthält keine neuen Styles, Farben oder Komponenten; nur Routing. Landmarks (header, main, Skip-Link) unverändert. Offline-Banner bleibt im Layout erhalten.

Nicht betroffen: Hell/Dunkel-Kontrast, Sprachen, PWA (keine neuen UI-Elemente).
Urteil: OK
