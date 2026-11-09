# Modul-Menü (`nav.v1`)

Neben der [oberen Leiste](topbar.md) liefert der Kern ein zweites Web Component: `<vos-nav>`, ein leeres Menü, das ein Modul mit seinen eigenen Links füllt. Am Handy zeigt es die Links unten als Navigation Bar, ab 600 px Breite links als Navigation Rail (Material 3). So sieht die Navigation in allen Modulen gleich aus und ist auch am Handy groß genug. Das Element liest keine Daten und schickt nichts an den Kern.

## Einbinden

```html
<meta name="viewport" content="width=device-width, initial-scale=1, viewport-fit=cover">
<script src="https://verein.example/sdk/nav.v1.js" defer></script>

<vos-nav>
  <a href="/" icon="home" aria-current="page">Übersicht</a>
  <a href="/staende" icon="map">Stände</a>
</vos-nav>
```

```css
body { padding: 0 0 var(--vos-nav-inset-bottom, 0) var(--vos-nav-inset-left, 0); }
```

- `https://verein.example` ist die Adresse des Kerns (`public_url`), wie bei der Leiste.
- Die Kinder sind normale `<a href>`. Beschriftung ist ihr Text (Leerraum zusammengefasst und getrimmt), das Symbol steht im Attribut `icon` (Liste unten), den aktiven Eintrag markiert `aria-current="page"` am Kind. Andere Kinder (kein `<a>`, verschachtelte Links) ignoriert das Element, ebenso Links ohne Text oder mit einer Adresse, die nicht `http(s)` auf derselben Origin wie die Seite ist (aufgelöst gegen `document.baseURI`: `javascript:`, `data:`, fremde Hosts fallen weg).
- Das Element beobachtet seine Kinder (`MutationObserver`: Kinder, `href`, `icon`, `aria-current` an den Links selbst, Text auch in tieferen Elementen). Eine Single-Page-App ändert also nur ihr DOM, etwa `aria-current` nach einem Seitenwechsel, und das Menü zeichnet sich neu. `display` des Elements steht mit `!important` und hält so gegen Seiten-Resets; `hidden` am Element blendet es trotzdem aus.
- Die Kinder selbst bleiben unsichtbar im Light DOM; das Element zeichnet eigene Links in sein Shadow DOM. Markup der Kinder (Bilder, Attribute wie `onclick` oder `target`) übernimmt es nie.

Attribute am Element, beide freiwillig:

| Attribut | Wirkung |
| --- | --- |
| `label` | Zugänglicher Name des `<nav>`, etwa der Name der App. Ohne Attribut „Navigation der App“ (en: „App navigation“). |
| `lang` | Sprache der eigenen Texte (`de`, `en`). Ohne Attribut gilt `<html lang>`, sonst Deutsch. Die Beschriftungen der Links liefert das Modul in seiner Sprache. |

`v1` in der Adresse ist die Version des Vertrags. Eine inkompatible Änderung kommt als `nav.v2.js` daneben; `nav.v1.js` bleibt.

## Darstellung

- **Unter 600 px: Navigation Bar** unten, `position: fixed`, 80 px hoch plus `env(safe-area-inset-bottom)`. Jedes Ziel zeigt das Symbol mit dem Aktiv-Indikator (Pille) über der Beschriftung.
- **Ab 600 px: Navigation Rail** links, `position: fixed`, 80 px breit, ab 64 px von oben (unter der Leiste) bis unten. Die Leiste bleibt oben über die volle Breite (sie gleicht den linken Abstand des `body` selbst aus, auch gegen Resets wie Tailwinds Preflight); ihre Flächen (Raster, Profil) liegen über der Rail.
- **Höchstens 5 Ziele.** Bei mehr Links zeigt das Element die ersten 4 und „Mehr“. „Mehr“ öffnet die übrigen: am Handy als modale Fläche von unten (abgedunkelter Hintergrund, Tab bleibt in der Fläche, safe-area beachtet), am Desktop als Panel neben der Rail. Ist der aktive Eintrag unter „Mehr“, trägt „Mehr“ den Aktiv-Indikator. Die Fläche hat den Knopf „Schließen“, Escape schließt ebenfalls, ein Tipp daneben auch.
- **Ohne gültige Einträge** zeichnet das Element nichts und reserviert keinen Platz.
- Jedes Ziel ist mindestens 48 × 48 px groß und hat einen sichtbaren Fokusrahmen. Die Tab-Reihenfolge ist die der Kinder; das aktive Ziel trägt `aria-current="page"`, „Mehr“ ist ein `button` mit `aria-expanded`. Tastatur in „Mehr“: Enter oder Leertaste öffnet und setzt den Fokus auf den ersten Link, Pfeiltasten (sowie Pos1 und Ende) wandern, Escape schließt und gibt den Fokus an „Mehr“ zurück.
- Farben kommen aus den Material-3-Variablen `--md-sys-color-*`, wenn die Seite sie setzt; sonst nimmt das Element die Standardfarben von VereinOS (hell und dunkel nach `prefers-color-scheme`).

## Layout-Regel

Damit die Bar am Handy nichts verdeckt und der Inhalt am Desktop neben der Rail beginnt, setzt das Element auf `<html>` zwei CSS-Variablen und entfernt sie wieder, wenn es die Seite verlässt:

| Variable | unter 600 px | ab 600 px | ohne gültige Einträge |
| --- | --- | --- | --- |
| `--vos-nav-inset-bottom` | `calc(80px + env(safe-area-inset-bottom))` | `0px` | `0px` |
| `--vos-nav-inset-left` | `0px` | `80px` | `0px` |

Das Modul braucht genau eine Regel: `body { padding: 0 0 var(--vos-nav-inset-bottom, 0) var(--vos-nav-inset-left, 0); }`. Die [Leiste](topbar.md) gleicht den linken Abstand selbst aus und bleibt über der Rail volle Breite, auch gegen Resets wie Tailwinds Preflight (`* { margin: 0 }`); das Modul muss dafür nichts tun und setzt den Rand von `vos-topbar` nicht selbst. Damit die Bar am iPhone über der Home-Leiste sitzt, gehört `viewport-fit=cover` in das Viewport-Meta. Ein eigenes festes Element am unteren Rand (etwa ein Aktionsknopf) setzt das Modul um `var(--vos-nav-inset-bottom, 0)` nach oben.

## Navigation

Ein Klick ohne Zusatztaste (linke Maustaste, weder Strg/Cmd noch Shift noch Alt) löst am Element das abbrechbare Ereignis `vos-nav-navigate` aus, mit `detail: { href }` (absolute Adresse). Es steigt auf (`bubbles`, `composed`), lässt sich also auch am `document` hören.

- Bricht es niemand ab, folgt der Browser dem Link wie gewohnt.
- Eine Single-Page-App ruft `preventDefault()` auf, navigiert selbst und setzt danach `aria-current` am passenden Kind um; das Element tut das nicht selbst, ohne diesen Schritt bleibt der alte Eintrag aktiv:

```js
document.querySelector('vos-nav').addEventListener('vos-nav-navigate', (e) => {
  e.preventDefault();
  router.navigate(new URL(e.detail.href).pathname); // eigener Router des Moduls
});
```

Mittelklick, Strg- oder Cmd-Klick öffnen wie gewohnt einen neuen Tab; dafür kommt kein Ereignis.

## Symbole

Ein fester kleiner Satz im Element, aus Material Symbols (Apache 2.0):

`home`, `list`, `map`, `calendar`, `chart`, `people`, `chat`, `search`, `add`, `settings`, `inventory`, `drop`, `description`, `info`, `more`

Fehlt `icon` oder ist der Name unbekannt, zeigt das Element den Anfangsbuchstaben der Beschriftung, wie das Raster der Leiste. Eigene Symbole gibt es bewusst nicht: keine Schrift und kein CDN, keine `data:`-URIs (CSP), kein fremdes SVG-Markup im Shadow DOM (nichts zu bereinigen) und ein einheitliches Bild über alle Module.

## Content Security Policy

Wie die Leiste braucht das Menü nur `script-src` mit der Kern-Origin. Setzt das Modul **keine** eigene CSP, erlaubt der Ingress das bereits ([docs/ingress.md](../docs/ingress.md#antwort-an-den-browser)):

```
default-src 'self'; script-src 'self' https://verein.example; connect-src 'self' https://verein.example; frame-ancestors 'none'
```

Setzt das Modul eine **eigene** CSP, muss sie die Kern-Origin in `script-src` erlauben. `connect-src` braucht das Menü nicht, `'unsafe-inline'` auch nicht: Seine Stile kommen als Constructable Stylesheet ins Shadow DOM, die beiden Variablen setzt es per CSSOM (`style.setProperty`), was `style-src 'self'` erlaubt. Es lädt keine Schrift, kein Bild und keine `data:`-URI.

## Datenschutz und Sicherheit

- Außer dem Laden des Skripts gibt es keine Anfrage an den Kern. Das Element liest keine Daten, sendet nichts und speichert nichts (kein Storage, keine Cookies). Es verarbeitet keine personenbezogenen Daten, deshalb gibt es keinen Eintrag im Verarbeitungsverzeichnis.
- **Das Element ist keine Sicherheitsgrenze.** Rechte filtert das Modul selbst: Was es nicht als Kind setzt, erscheint nicht. Ein Link, den das Modul nicht zeigt, ist deshalb nicht geschützt; die Prüfung gehört auf den Server des Moduls.
- Nur `http(s)`-Links derselben Origin wie die Seite erscheinen. Das Element baut seine Links mit `createElement` und `textContent`, nie mit `innerHTML`, und klont kein Markup der Kinder.

## Prüfen

Die Browserprüfung (`./scripts/browsercheck`, [docs/browserpruefung.md](../docs/browserpruefung.md)) prüft das Menü in jedem Lauf mit dem Ablauf `sdk/nav` auf einer Prüfseite des Testkerns, einzeln mit `--flow sdk/nav`.
