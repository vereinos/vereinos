# Code-Review Runde 1
Prüfungen: ./scripts/check – grün
## Befunde
Keine.

Stichproben:
- `MapSurface` (`web/imkerei/src/components/map-surface.tsx`) zieht Leaflet-Laden, `cspTileLayer`, Attribution, Zoom-Knöpfe, `isolate`, Fehleranzeige und `pinIcon` sauber aus `ApiaryMap` heraus; `ApiaryMap` (`apiary-map.tsx`) ist nur noch der Marker-/Pick-Teil auf dieser Basis. Die bestehenden Tests (`map.test.tsx`, `map-pick.test.tsx`) bleiben laut Build-Bericht unverändert grün, kein Verhalten geändert.
- `focus`-Eingang: `MapSurface` schwenkt nur bei geändertem `viewKey` (Mittelpunkt+Zoom), nicht beim ersten Rendern, nicht erneut bei gleichem Wert (`map-surface.tsx:180-186`); ein eigener Test deckt das ab (`map-overview.test.tsx:193-234`, inkl. „schwenkt nicht zurück, wenn die Person die Karte selbst bewegt hat“). Guter Andockpunkt für 2h-iii ohne Umbau.
- `lib/map.ts`: `placedApiaries`/`overviewView` sind reine Funktionen ohne Leaflet-Import, mit Vitest-Abdeckung für alle Randfälle (keine/eine/mehrere/gleiche Punkte, teilweise Koordinaten).
- `ApiariesMap`: Namen gehen nur als `title`/`aria-label`-Attribut an Leaflet, keine Popups, kein `innerHTML`; Test prüft explizit, dass ein Name mit `<b>` als Text erscheint und kein `<b>`-Element entsteht (AK 4).
- Umschalter in `apiary-list.tsx` erscheint nur online, mit `me.map`, ohne Offline-Liste und mit ≥1 platziertem Stand; Wahl ausschließlich in `?ansicht=karte` per `replace`, kein `localStorage` (AK 2, 5).
- Datenschutz: `map-tiles`-Eintrag in `vos.go` um Übersichtskarte ergänzt, mit Go-Test auf die neuen de/en-Texte; README-Abschnitt „Karte“ entsprechend erweitert; Modul bleibt `"egress": false`.
- E2E-Flow `karte-uebersicht.spec.ts` deckt AK 8 inkl. Referer-Prüfung und „kein Kachel-Abruf vor Klick auf Karte“ ab; begründete Abweichung (Regex statt exaktem Plural-Text wegen gemeinsamer Datenbank aller Projekte) ist im Build-Bericht dokumentiert und nachvollziehbar, da die exakte Zahl weiterhin per Vitest geprüft wird.
- Kleine, aber harmlose Abweichung von der Spec-Formulierung „Marker-Beschriftung“ ohne eigenen i18n-Schlüssel für `aria-label`: `apiary.map.open` deckt den Zweck ab, Name bleibt Attribut.

Urteil: OK
