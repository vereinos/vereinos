# Security-Review Runde 1
## Befunde
Keine.

## Ohne Befund geprüft
- Topbar-Texte nie als HTML: `web/topbar/src/topbar.ts` setzt alle `translate`/`plural`-Ergebnisse über `el()` (`createElement`, `setAttribute` mit festen Attributnamen, `append` mit Strings, also Textknoten). Im Shadow DOM, in `web/topbar`, `web/chat` und `web/imkerei` gibt es außerhalb von Tests weder `innerHTML` noch `insertAdjacentHTML`, `dangerouslySetInnerHTML` oder `<Trans>`. Der neue Test „sets translations as text, never as HTML“ (`<b>` als Text, kein `b`-Element im Shadow Root) läuft grün, ebenso die übrigen 69 Topbar-Tests.
- Einziger HTML-Sink mit übersetztem Text: die Leaflet-Attribution in Imkerei (`web/imkerei/src/lib/map.ts` `attributionHtml`). Der Text `osm` läuft durch `escapeHtml` (`& < > " '`). Daran ändert dieser Job nichts.
- Platzhalter: `fill` setzt Werte nur als String ein, das Ergebnis wird als Text gesetzt. In chat und imkerei bleibt `escapeValue: false` sicher, weil React escapt.
- Fremde Inhalte in Locale-Dateien: `scripts/i18ncheck` (`flatten`) lässt nur Strings und Objekte zu und prüft jetzt alle vier Ordner (`scripts/check`, `TestCheckWebLocales`). Unbekannte Schlüssel und fremde Platzhalter scheitern.
- Dynamisches Nachladen: `import.meta.glob` mit festem Muster `./locales/*.json` wird beim Build aufgelöst. `loadLanguage` greift nur über das feste `LOADERS`-Objekt mit dem Typ `Language` zu. Laufzeit-Eingaben wie Browser-Sprache oder `lang`-Attribut gehen nur durch `detectLanguage` und landen auf `OFFERED`. Daraus entstehen weder ein Pfad noch eine URL.
- `languageOf` liest das `lang`-Attribut aus, das die Seite setzt. Der Wert wird nur verglichen und landet nie im DOM. Die Sprache wird nicht an einen Server gesendet.
- Service Worker der Imkerei: `vite.config.ts` schreibt wie bisher alle Build-Dateien (ohne Punktdateien und ohne `sw.js`) in `FILES`. Neu sind nur die gehashten Sprach-Chunks vom eigenen Ursprung. Es entstehen keine neuen Cache-Regeln und keine fremden Ursprünge.
- CSP: Die Chunks kommen vom eigenen Ursprung und sind durch `script-src 'self'` erlaubt (`core/internal/ingress/proxy.go:41`, `modules/imkerei/internal/webui/webui.go:47`). An CSP und `connect-src` ändert sich nichts. Die Topbar bindet alle Sprachen eager ein und lädt keine weiteren Ressourcen.
- Modulgrenzen: `@vereinos/ui/lib/languages` ist reine Logik ohne Netz- und DOM-Zugriff. Server, Kern-API, Manifeste und Rechte bleiben unverändert.
- Lieferkette: keine neuen Abhängigkeiten, `package.json` und `go.mod` unverändert.
- DSGVO: keine neuen personenbezogenen Daten, keine neuen Speicherorte, keine Logs.
- Geheimnisse und Härtung: keine Schlüssel, keine Zufallsquellen, keine Server- oder Container-Änderungen.
Urteil: OK
