# SDK: gemeinsames Modul-Menü `<vos-nav>` (`nav.v1`)

## Ziel
Jedes Modul baut heute seine Navigation selbst (Imkerei: eigene Tabs, Chat: eigene Leiste), auf dem Handy oft zu klein und uneinheitlich. Danach liefert der Kern neben der Leiste ein zweites Web Component `<vos-nav>`: ein leeres Menü, das das Modul mit seinen eigenen Links füllt. Es zeigt die Links am Handy unten als Navigation Bar und am Desktop links als Navigation Rail nach Material 3. Module binden es mit einem Skript, einer CSS-Zeile und ihren `<a>`-Elementen ein, ohne Daten an den Kern zu schicken.

## Umfang
- **Paket `web/topbar`** (neben der Leiste, gemeinsame `fallback-colors.ts`, `i18n.ts`, `TARGET_SIZE`, `SHEET_BELOW = 600`): neue Dateien `src/nav.ts`, `src/nav-styles.ts`, `src/nav-icons.ts`, Einstieg `src/nav-index.ts`. Zweiter IIFE-Build als `core/internal/webui/static/sdk/nav.v1.js` (zweite Vite-Konfiguration oder Lib-Build-Schleife; `emptyOutDir: false`, `assetsInlineLimit: 0` wie bei der Leiste). `web/package.json` baut beides. Der Kern liefert die Datei über den vorhandenen `/sdk/`-Pfad (`core/internal/webui`, Test wie für `topbar.v1.js`: 200, `text/javascript`, `no-cache`).
- **Einbinden** (Vertrag `sdk/nav.md`, Aufbau wie `sdk/topbar.md` inkl. CSP-Abschnitt und Versionierung `v1`):
  ```html
  <script src="https://verein.example/sdk/nav.v1.js" defer></script>
  <vos-nav>
    <a href="/" icon="home" aria-current="page">Übersicht</a>
    <a href="/staende" icon="map">Stände</a>
  </vos-nav>
  ```
  Kinder sind normale `<a href>`. Beschriftung = `textContent` (getrimmt), Symbol = Attribut `icon`, aktiver Eintrag = `aria-current="page"` am Kind. Andere Kinder ignoriert das Element. Ein `MutationObserver` (childList, Attribute `href`/`icon`/`aria-current`, Text) zeichnet neu, so dass eine SPA nur ihr DOM ändert. Attribut `label` am Element setzt den `aria-label` des `<nav>` (sonst i18n „Navigation der App“), `lang` wie bei der Leiste.
- **Darstellung im eigenen Shadow DOM:** Das Element baut eigene `<a>` per `createElement`/`textContent` (nie `innerHTML`); die Kinder bleiben unsichtbar im Light DOM (kein `<slot>`).
  - unter 600 px: **Navigation Bar** unten, `position: fixed`, 80 px + `env(safe-area-inset-bottom)`, Symbol mit Aktiv-Indikator (Pille) über der Beschriftung.
  - ab 600 px: **Navigation Rail** links, `position: fixed`, `top: 64px` (unter der sticky Leiste), Breite 80 px, bis unten.
  - Höchstens 5 Ziele; bei mehr zeigt es die ersten 4 und „Mehr“. „Mehr“ öffnet die übrigen wie das Raster der Leiste: am Handy als modale Fläche von unten (Fokus bleibt drin, Escape schließt, safe-area), am Desktop als Panel neben der Rail. Ist der aktive Eintrag in „Mehr“, trägt „Mehr“ den Aktiv-Indikator.
  - Ohne gültige Einträge rendert es nichts und reserviert keinen Platz.
- **Layout-Vertrag mit der Leiste:** Das Element setzt per CSSOM auf `<html>` zwei Variablen und entfernt sie in `disconnectedCallback`: `--vos-nav-inset-left` (80px ab 600 px, sonst 0px) und `--vos-nav-inset-bottom` (`calc(80px + env(safe-area-inset-bottom))` unter 600 px, sonst 0px). Das Modul braucht genau eine Regel: `body { padding: 0 0 var(--vos-nav-inset-bottom, 0) var(--vos-nav-inset-left, 0); }` und für die Bar über der Home-Leiste `viewport-fit=cover` im Viewport-Meta. Die Leiste bleibt oben volle Breite, die Rail beginnt darunter (z-index unter dem der Leiste und ihrer Flächen).
- **Navigation:** Klick ohne Zusatztaste (nicht Strg/Cmd/Shift/Alt, nur linke Taste) löst am Host das abbrechbare Ereignis `vos-nav-navigate` mit `detail: { href }` (absolut) aus. Bricht es niemand ab, folgt der Browser dem Link normal; mit `preventDefault()` navigiert die SPA selbst und setzt danach `aria-current` um. Mittelklick/Strg-Klick öffnen wie gewohnt einen neuen Tab.
- **Symbole: fester kleiner Satz im Element** (`nav-icons.ts`, SVG-Pfade per `createElementNS`, aus Material Symbols, Apache 2.0, Hinweis in der Lizenzdatei des Pakets): `home`, `list`, `map`, `calendar`, `chart`, `people`, `chat`, `search`, `add`, `settings`, `inventory`, `description`, `info`, `more`. Unbekannter/fehlender Name: Anfangsbuchstabe der Beschriftung wie im Raster der Leiste. Begründung: keine Schrift/CDN und keine data:-URIs (CSP), kein Übernehmen fremden SVG-Markups ins Shadow DOM (kein Bereinigen nötig), einheitliches Bild über alle Module, wenige KB.
- **Farben/Typo:** Rollen `--md-sys-color-*` mit Rückfall `--vos-nav-*` aus `FALLBACK_COLORS` (hell/dunkel nach `prefers-color-scheme`), Constructable Stylesheet, kein `'unsafe-inline'`.
- **i18n** de/en in `web/topbar/src/locales`: `navLabel`, `navMore`, `navClose`.
- **Testkern:** Flag `-nav` (Standard `/sdk/nav.v1.js`), Route `GET /sdk/nav.v1.js` wie `topbarScript`; `Dockerfile` kopiert die Datei. Die Selbsttest-Seite bekommt eine zweite, **fehlerfreie** Prüfseite `GET /nav/{rest...}` am Host `selftest-test2345.localhost:8399` mit `<vos-topbar>`, `<vos-nav>` mit 6 Einträgen (4 + „Mehr“), langem Inhalt und Skript ohne Inline-Code (`/nav.js` bricht `vos-nav-navigate` für einen Eintrag ab und setzt `aria-current` selbst).
- **Browserprüfung:** Ablauf `web/e2e/flows/sdk/nav.spec.ts` in allen 4 Projekten gegen diese Seite, Teil jedes Laufs, einzeln über `--flow sdk/nav`; `docs/browserpruefung.md` ergänzt.

## Nicht im Umfang
Umstellung der Imkerei (Folgejob „Imkerei Etappe 2b-nav“) und des Chats; Nutzung in der Kern-Oberfläche; Navigation Drawer ab 840 px; Abzeichen/Zähler je Eintrag; eigene SVG-Symbole der Module; Links auf andere Origins; Untermenüs/Gruppen; RTL.

## Akzeptanzkriterien
1. `pnpm build` in `web/` erzeugt `core/internal/webui/static/sdk/nav.v1.js` als klassisches Skript neben `topbar.v1.js`; `GET /sdk/nav.v1.js` am Kern liefert 200, `text/javascript`, `Cache-Control: no-cache` (Go-Test in `core/internal/webui`).
2. vitest: Einträge aus Kindern (Text, `href`, `icon`, `aria-current`); Neuzeichnen nach Hinzufügen/Entfernen eines Kinds und nach Umsetzen von `aria-current`.
3. vitest: Kind mit `href="javascript:…"`, `data:…`, fremder Origin oder ohne `href` erscheint nicht; Beschriftung `<img onerror>` erscheint als Text, kein Element entsteht (kein `innerHTML`).
4. vitest: 5 Einträge → 5 Ziele, kein „Mehr“; 6 → 4 Ziele + „Mehr“ mit 2 Einträgen; aktiver Eintrag in „Mehr“ markiert „Mehr“ (`aria-current` bzw. Indikator).
5. vitest: Klick feuert `vos-nav-navigate` mit absolutem `href`; `preventDefault()` verhindert die Navigation; Strg-Klick und Mittelklick feuern es nicht.
6. vitest: Unter/ab 600 px stehen `--vos-nav-inset-bottom`/`--vos-nav-inset-left` auf `<html>`; nach Entfernen des Elements sind beide weg; ohne gültige Einträge sind sie `0px`.
7. vitest: „Mehr“ öffnet mit Enter/Leertaste, Pfeiltasten wandern, Escape schließt und gibt den Fokus an „Mehr“ zurück; am Handy bleibt Tab in der Fläche.
8. Bestehende Tests `no-fixed-colors`, `fallback-colors` und i18n-Vollständigkeit (de/en gleiche Schlüssel) decken die neuen Dateien mit ab und sind grün.
9. Testkern-Go-Test: `GET /sdk/nav.v1.js` → 200 `text/javascript`; `GET http://selftest-test2345.localhost:8399/nav/` → 200 durch den Ingress mit Standard-CSP.
10. `scripts/browsercheck --flow sdk/nav`: in allen 4 Projekten 0 Befunde (axe, CSP, Konsole, Überlauf), keine Ziel-Hinweise unter 48 px aus `<vos-nav>`; am Handy überdeckt die Bar den letzten Inhalt nicht (letzter Absatz nach Scrollen ganz sichtbar), am Desktop beginnt die Rail unter der Leiste; der abgebrochene Eintrag wechselt ohne Neuladen.
11. `sdk/nav.md` beschreibt Einbinden, Attribute, Ereignis, Layout-Regel, Symbolliste, CSP, Datenschutz, Versionierung; `./scripts/check` ist grün.

## Sicherheit & Datenschutz
- Keine Anfrage an den Kern außer dem Laden des Skripts; das Element liest keine Daten, sendet nichts, speichert nichts (kein Storage, keine Cookies). Keine personenbezogenen Daten, also kein Eintrag im Verarbeitungsverzeichnis.
- Rechte filtert das Modul selbst: was es nicht als Kind setzt, erscheint nicht. Das Element ist keine Sicherheitsgrenze (steht so in `sdk/nav.md`).
- Nur `http(s)`-Links derselben Origin wie die Seite (Auflösen gegen `document.baseURI`); alles andere wird verworfen. Kein `innerHTML`, kein Klonen von Kinder-Markup ins Shadow DOM.
- CSP: wie die Leiste nur `script-src <kern>`; kein `connect-src`, kein `'unsafe-inline'`, keine data:-URIs. Setzen der Variablen per CSSOM ist mit `style-src 'self'` erlaubt.
- Modulgrenze: reines Browser-Element, keine Kern-API, kein neuer Endpunkt, keine Migration.

## Bedienung
- Ziele mindestens 48 × 48 px, sichtbarer Fokusring, Tab-Reihenfolge = Reihenfolge der Kinder; `<nav aria-label>`; aktives Ziel mit `aria-current="page"`; „Mehr“ als `button` mit `aria-expanded`.
- Eigene Texte nur „Navigation der App“, „Mehr“, „Schließen“ über i18n de/en; Beschriftungen liefert das Modul in seiner Sprache.
- Kein Assistent, daher kein „Später“/„Jetzt nicht“.

## Vorbild
Die eigene Leiste `<vos-topbar>` (Paket, Build, Tests, Vertrag, Testkern) – übernommen bis auf den Datenabruf. Material 3 Navigation Bar/Rail und Fensterklassen (compact < 600 px). Muster „abbrechbares Ereignis statt Callback“ wie `vos-topbar-profile`.

## Später
Navigation Drawer ab 840 px (ausklappbare Rail); Abzeichen/Zähler je Eintrag (Attribut `badge`); eigene Symbole per `<svg>`-Kind mit Bereinigung; Nutzung im Verwaltungsbereich des Kerns; Umstellung Imkerei (2b-nav) und Chat; Ziel-Hinweise unter 48 px in der Browserprüfung zu Befunden machen.
