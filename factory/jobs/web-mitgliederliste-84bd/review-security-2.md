# Security-Review Runde 2

## Befunde
1. [niedrig] web/app/src/components/app-shell.tsx:20 – Der Fix greift, aber zwischen Wiederherstellung und Neuladen bleibt die eingefrorene Seite mit den Namen sichtbar. `reloadPage()` startet eine Navigation. Bis das neue Dokument committet, zeigt Chromium das alte weiter an (Paint Holding), und es bleibt bedienbar.
   - Gemessen per Screencast gegen den Produktions-Build: Lokal ist die Liste etwa 30 ms sichtbar, ein Frame bei 24 ms, die leere Seite bei 54 ms.
   - Mit 3 s künstlicher Verzögerung auf `GET /mitglieder` blieb die Liste etwa 3 s im Bild. Frames bei 23 ms (Liste) und 3042 ms (leer).
   - Bei einem langsamen oder hängenden Kern bzw. schlechtem Netz ist das Fenster also so lang wie die Antwortzeit für `index.html`.

   Niedrig, weil das Fenster im Normalbetrieb nur eine Round-Trip-Zeit dauert und der Ablauf ohnehin einen Dokumentwechsel vor der Abmeldung voraussetzt.
   → Optional härten: Den Inhalt vor dem Neuladen synchron verbergen, z. B. `if (e.persisted) { document.body.hidden = true; reloadPage(); }`. Das `hidden`-Attribut ist mit der CSP verträglich und die Tailwind-Preflight-Regel setzt dafür `display:none !important`. Im Test zusätzlich prüfen, dass `document.body.hidden` gesetzt ist. Dauerhaft bleibt die Go-Seite zuständig: `Cache-Control: no-store` für `index.html`, als eigener Job.

## Ohne Befund geprüft
- **bfcache-Befund aus Runde 1 wirksam behoben.** Durchlauf mit Playwright 1.63 aus /home/[geschwärzt]/stockkarte gegen ein normal gestartetes Chromium 153 (chromium-1243, `--headless=new`), angebunden per `connectOverCDP`. So bleiben bfcache und Paint Holding auf Browser-Standard. Playwrights eigener Start setzt `--disable-back-forward-cache`, der hätte den Effekt verdeckt.
  - Aufbau: Kern aus einer `git archive HEAD`-Kopie mit `golang:1-alpine` und `CGO_ENABLED=0` gebaut, UI per `pnpm build` eingebettet. Gestartet auf einem freien Port mit passender `VOS_PUBLIC_URL`, Daten im Scratchpad. Einrichtung per virtuellem CTAP2-Authenticator, drei Mitglieder angelegt.
  - Ablauf wie in Runde 1:
    1. `/mitglieder` öffnen (Dokument 1, Liste sichtbar).
    2. Per Adresszeile auf eine fremde Seite, danach `/` (Dokument 2).
    3. Über das Einstellungsmenü abmelden. Danach `/anmelden`, die API antwortet 401.
    4. Zweimal „Zurück“.
  - Ergebnis: Dokument 1 wird tatsächlich aus dem bfcache geholt (`pageshow` mit `persisted:true`, Namen im DOM). Direkt danach kommt ein Reload (`pageshow` mit `persisted:false`, ohne Namen) und der Wächter leitet auf `/anmelden` um. Nach dem Einschwingen sind 0 Treffer für die Namen sichtbar. Bleibt nur das kurze Fenster aus Befund 1.
- **Listener:** Kein Neuladen bei `persisted:false`, also keine Schleife. Nach dem Aushängen der Shell wird der Listener entfernt. Er hängt nur an der `AppShell` und damit an allen Seiten mit Personendaten (Liste, Anlegen, Bearbeiten). Ein `pageshow`-Listener macht die Seite anders als `unload` nicht bfcache-untauglich. Er wirkt auch in Firefox und Safari.
- **Test `components/app-shell.test.tsx`:** deckt `persisted:false`, `persisted:true` und das Aushängen ab. `lib/reload.ts` hat keine weitere Logik.
- **`call()` mit bereits abgebrochenem Signal:** bricht vor jedem `fetch` ab und hinterlässt keinen Timer. Ein Test ist vorhanden.
- **Neue Texte:** `leftUntil` interpoliert nur das formatierte `erase_after`. Die Ausgabe ist ein React-Textknoten, es gibt kein HTML. Der 403-Hinweis ist weiterhin ein fester i18n-Text ohne Serverdetails, geändert ist nur die Farbklasse.
- **API-Antworten:** Mitglieder-, Auth- und Rollen-API senden `Cache-Control: no-store`, damit landen keine Personendaten im HTTP-Cache. Die Security-Header des Produktions-Builds sind vorhanden (CSP `default-src 'self'; frame-ancestors 'none'`, `nosniff`, `X-Frame-Options: DENY`, `Referrer-Policy: no-referrer`).
- **Gesamtbild seit Runde 1:** Die Feststellungen zu XSS, Pfad-Injection, Speicherung außerhalb des React-Zustands, CSRF/Origin, 401/403/404 und Grenzen gelten unverändert. Runde 2 berührt diese Stellen nicht.
- **Lieferkette:** `package.json` und Lockfile sind unverändert, es gibt keine neuen Abhängigkeiten.
- **Tests:** In der Scratchpad-Kopie laufen `components/app-shell.test.tsx`, `lib/members.test.ts` und `pages/*` grün, 74 von 74.
- **Aufräumen:** Testkern beendet. Kopie, Binary, Daten, Profil, Skript und Screenshots gelöscht. Den Kern auf Port 8300 habe ich nicht angefasst. `git status --short --ignored` im WT ist leer.

Urteil: OK
