# UI-Review Runde 1

## Befunde

Keine. Geprüft: Diff (`apiaries-map.tsx`, `map-surface.tsx`, `apiary-list.tsx`, `apiary-map.tsx`, `index.css`, `lib/map.ts`, `locales/{de,en}.json`) und Screenshots `desktop-hell/-dunkel`, `mobile-hell/-dunkel`.

- **Material 3:** `MapSurface`/`ViewSwitch` nutzen durchgehend Tokens (`border-outline`, `bg-secondary-container`, `text-on-surface(-variant)`, `rounded-large`/`rounded-full`, `text-label-large`/`text-body-*`), keine Inline-Styles oder feste Farbwerte; Marker-SVG trägt keine `style`-Attribute, Farben kommen aus `index.css` (M3-Tokens, wie bei `ApiaryMap` 2h-i). Gemeinsame Basis `MapSurface` wird von `ApiaryMap` und `ApiariesMap` wiederverwendet statt dupliziert. Screenshots zeigen konsistente Tokens in Hell und Dunkel.
- **Responsiv:** Umschalter-Knöpfe `min-h-12` (48 px), Kartenhöhe `h-[60vh] min-h-72`; Mobil-Screenshots (360–390 px) zeigen weder horizontales Scrollen noch abgeschnittene Elemente, Desktop nutzt die Breite sinnvoll (Karte füllt Content-Spalte).
- **Hell/Dunkel:** Beide Themen in den Screenshots vorhanden, Marker, Zoom-Knöpfe, Umschalter und Hinweistexte mit ausreichendem Kontrast zum jeweiligen Hintergrund.
- **Barrierefreiheit:** Umschalter als `role="group"` mit `aria-label`, Knöpfe mit `aria-pressed`, sichtbarer Fokusring (`focus-visible:outline-ring`); Kartenregion mit `role="region"`/`aria-label`; Marker über `title` und `aria-label` (kein HTML, laut build.md per `setAttribute`), per Tab erreichbar, Enter und Leertaste öffnen den Stand (eigener `keydown`-Handler, da Leaflet Enter ohne Popup nicht selbst auslöst – nachvollziehbare, dokumentierte Abweichung). Hinweis „… ohne Ort …“ ist Text, keine reine Farbcodierung.
- **PWA/Datenschutz:** Karte lädt weiterhin erst nach Klick auf „Karte“ (bzw. Rückkehr über `?ansicht=karte`), keine externen Schriften/CDNs über die bestehende `cspTileLayer`-Lösung hinaus, Umschalter nur sichtbar, wenn online und `me.map` gesetzt – passt zur Spec.
- **Sprachen:** de/en-Texte vollständig inkl. Plural (`unplaced_one`/`unplaced_other`); Umschalter-Knöpfe und Hinweis sind flexible Text-/Icon-Container ohne feste Breiten, sollten auch mit längeren Übersetzungen nicht umbrechen/clippen.

Urteil: OK
