# UI-Review Runde 1

## Befunde

Geprüft: `web/imkerei/src/components/place-search.tsx` (neuer Online-Knopf, Hinweis, Trefferliste, Namensnennung), zugehörige i18n-Texte (`locales/de.json`, `en.json`), sowie der Browserbericht `WT/.cache/browsercheck/20261103T154433Z`.

- Knopf „Adresse online suchen“ als `variant="outline"`, wiederverwendete `Button`/`Input`/`Label`-Komponenten aus `web/ui`, keine festen Farbwerte oder Inline-Styles im Diff (geprüft per Suche nach Hex-Farben/`style={{`/`rgb(` – kein Treffer).
- `aria-disabled` statt `disabled` während der Drossel, mit JS-Guard im `search()` (`if (!geocoder || blocked) return;`) – Fokus bleibt erhalten, Tab/Enter funktionieren weiter, Aktivierung wird aber korrekt unterdrückt.
- Eigene `aria-live="polite"`-Zeile für die Online-Suche (getrennt von der Index-Suche), Hinweistext per `aria-describedby` am Knopf verankert, Host sichtbar vor jedem Klick (`apiary.map.online.hint`).
- Treffer als `<button>`-Liste, `display_name` nur als React-Text (kein `dangerouslySetInnerHTML`), Mindestgröße der Trefferzeilen `min-h-12` (≥ 48 px).
- Namensnennung „Suchdaten © OpenStreetMap-Mitwirkende (ODbL), Nominatim“ mit Link, `rel="noopener noreferrer"`, `target="_blank"`.
- i18n-Texte für de und en vollständig (`apiary.map.online.*`, `search.tooLong`, `search.noneOnline`), keine Platzhalter vergessen.
- Browserbericht: Exit 0, Ablauf `imkerei/karte` in allen vier Projekten (Desktop/Mobil × Hell/Dunkel) „passed“, 0 `findings`. Vorhandene `hints` (axe „ungeprüft“ zu Leaflet-Zoom-Buttons, Topbar-Kontrast, Zielgrößen der Hauptnavigation) betreffen Bestandscode (Leaflet-Steuerung, Navigationsleiste) und sind durch diesen Job nicht neu entstanden; sie sind als Hinweise, nicht als Befunde eingestuft.
- Mobile Screenshot (`04-adresssuche-online-mit-treffern.png`) zeigt sauberen Umbruch des Hinweistexts bei 360 px ohne horizontales Scrollen; Desktop-Screenshot zeigt sinnvolle Platznutzung.

Keine Befunde mit Schwere „hoch“ oder „mittel“ gefunden.

Urteil: OK
