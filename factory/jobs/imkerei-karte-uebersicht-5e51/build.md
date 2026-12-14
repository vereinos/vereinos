## Runde 1
Status: FERTIG
Commits: 7ae8700 imkerei: overview map of all apiaries on the list
Geändert:
- `web/imkerei/src/components/map-surface.tsx` (neu): `MapSurface` mit Leaflet-Laden, `cspTileLayer`, Attribution, Zoom-Knöpfen, `isolate`/Tokens, Fehleranzeige (Text überschreibbar), Start als Punkt oder Grenzen (`fitBounds`), Eingang `focus` (schwenkt nur bei geändertem Wert), `onMap`-Rückruf; `pinIcon` als gemeinsames Marker-Icon.
- `web/imkerei/src/components/apiary-map.tsx`: ApiaryMap (2h-i) auf `MapSurface` umgebaut, Verhalten unverändert (bestehende Tests unverändert grün).
- `web/imkerei/src/components/apiaries-map.tsx` (neu): ein Marker je Stand, `title` = Name, `aria-label` „Stand „{{name}}“ öffnen“ per `setAttribute`, `keyboard: true`, nicht ziehbar, keine Popups; Klick, Enter und Leertaste navigieren zu `/apiaries/<id>`; Höhe `h-[60vh] min-h-72`.
- `web/imkerei/src/lib/map.ts`: `placedApiaries`, `overviewView` (1 Punkt bzw. lauter gleiche Punkte → Zoom 15, mehrere → Grenzen mit Rand 32 px, maxZoom 15), Typen `MapStart`/`MapBounds`/`PlacedApiary`, `isBounds`.
- `web/imkerei/src/pages/apiary-list.tsx`: Umschalter „Liste“/„Karte“ (`role=group`, `aria-pressed`, Icons), nur online, ohne Offline-Liste, mit `me.map` und ≥1 platziertem Stand; Wahl in `?ansicht=karte` per `replace`; Kachel-Hinweis solange Liste; Hinweis „n Stände ohne Ort …“ mit Plural unter der Karte.
- `web/imkerei/src/locales/{de,en}.json`: `apiary.view.{label,list,map}`, `apiary.map.{overviewLabel,overviewFailed,open,unplaced_one,unplaced_other}`.
- `web/imkerei/src/index.css`, Kopfkommentar `lib/map.ts`: nur Kommentarverweise auf `map-surface.tsx`.
- Tests: `src/lib/map.test.ts` (reine Funktionen), `src/map-overview.test.tsx` (neu, echtes Leaflet in jsdom: AK 2–6 inkl. `MapSurface`-Fokus), `web/e2e/flows/imkerei/karte-uebersicht.spec.ts` (neu).
- `modules/imkerei/internal/api/vos.go` + `vos_test.go`: `map-tiles` Zweck, Kategorien, Empfänger de/en um die Übersichtskarte ergänzt; Test prüft Zweck und Kategorien de/en.
- `modules/imkerei/README.md`: Abschnitt „Karte“ (MapSurface, Stand-Liste, Datenschutz).
Prüfungen:
- `./scripts/check` – grün (Exit 0).
- Vitest imkerei: 32 Dateien, alle grün; `map.test.tsx`, `map-pick.test.tsx`, `no-fixed-colors.test.ts` unverändert grün.
- `./scripts/browsercheck --flow imkerei/karte-uebersicht` – grün, 0 Befunde: `.cache/browsercheck/uebersicht1/report.md` (im Worktree).
- `./scripts/browsercheck` komplett – grün (Exit 0), alle Abläufe 0 Befunde: `/home/[geschwärzt]/vereinos/.worktrees/imkerei-karte-uebersicht-5e51/.cache/browsercheck/komplett/report.md`. Hinweise (kein Fehler) wie in 2h-i: axe „ungeprüft“ für Leaflet-Link-Kontrast und Zoom-Knopf-Namen, Kartenlinks < 48 px Höhe auf dem Handy.
Review-Punkte: – (Runde 1)
Abweichungen:
- Browserprüfung: Alle Abläufe und Projekte teilen eine Datenbank und laufen parallel. Der Ablauf prüft deshalb die eigenen zwei Marker (per Name) und dass der Hinweis „<n> Stand/Stände ohne Ort …“ erscheint (Zahl per Regex), nicht exakt „1 Stand ohne Ort“ und nicht genau zwei Marker; die exakten Zahlen prüft Vitest. Die Stände jedes Projekts liegen auf eigenen Längengraden, damit sich Marker nicht überdecken.
- Zusätzlich zu Enter öffnet auch die Leertaste den Stand (Leaflet gibt dem Marker `role="button"`). Enter löst Leaflet ohne Popup nicht selbst aus, daher eigener `keydown`-Handler am Marker-Element.
- Marker tragen neben `title` ein `aria-label` („Stand „Name“ öffnen“) als die in der Spec genannte i18n-Marker-Beschriftung; beides als Attribut, nie HTML.
- Eigener Fehlertext der Übersicht (`apiary.map.overviewFailed`), da der 2h-i-Text auf das Formular verweist.
Hinweise für Reviewer:
- `MapSurface` liest `start` nur einmal; `ApiariesMap` friert den Startausschnitt per `useState` ein, ein Refetch der Liste ersetzt nur die Marker.
- `focus` schwenkt nur bei geändertem Wert (Schlüssel aus Mittelpunkt+Zoom), nicht beim ersten Rendern und nicht erneut bei gleichem Wert.
- Ein Aufruf mit `?ansicht=karte` (Zurück, Lesezeichen) lädt die Karte direkt – laut Spec gewollt; ohne Parameter nie.
