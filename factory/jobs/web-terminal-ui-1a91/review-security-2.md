# Security-Review Runde 2

## Befunde
Keine.

## Ohne Befund geprüft
- **Befund 1 aus Runde 1 (OSC-8-Links) behoben:** `web/app/src/terminal/terminal-view.tsx` setzt `linkHandler: createLinkHandler(...)`, das native englische `confirm` von xterm (`Ol` im Bundle) wird damit nie aufgerufen. `web/app/src/terminal/links.ts`: `linkTarget` parst mit `new URL` und lässt nur `http:`/`https:` durch, sonst `null`. Geöffnet wird erst nach Rückfrage mit `window.open(url, '_blank', 'noopener,noreferrer')`. `allowNonHttpProtocols: false` ergibt eine zweite Schicht: Im Bundle (`lib/xterm.mjs`, Klasse `wt` = OscLinkProvider) verwirft xterm Links mit anderem Schema schon beim Erzeugen. Die Rückfrage zeigt `url.href`, also das echte Ziel und nicht den angezeigten Ankertext. Damit fällt ein Link wie „https://bank.de“ mit fremdem Ziel auf. Hostnamen mit IDN erscheinen normalisiert als Punycode. Den Text übersetzt i18n (`admin.terminal.openLink`, de + en). `escapeValue: false` ist hier unbedenklich, denn `confirm` zeigt nur Klartext.
- **Tests:** `links.test.ts` weist `javascript:` (auch in gemischter Schreibweise), `data:`, `file:`, `vbscript:`, `mailto:`, protokollrelative Adressen und ungültige Eingaben ab. Weitere Tests: keine Rückfrage und kein Öffnen bei fremdem Schema, kein Öffnen nach „Nein“, `noopener,noreferrer` als Standard, `allowNonHttpProtocols === false`. Lokal: `vitest run src/terminal` mit 45/45 grün.
- **Einfache URL-Texte ohne OSC 8:** Es gibt keine Erkennung, daher auch kein ungeschützter Weg. `@xterm/addon-web-links` ist nicht installiert: `package.json` nennt nur `@xterm/xterm` 6.0.0, und `src/` enthält weder `registerLinkProvider` noch WebLinks. Der xterm-Kern registriert als einzigen Link-Provider den OSC-8-Provider, und für den gilt der neue Handler. Ein reiner URL-Text ist also nicht klickbar. Kommt das Addon später dazu, braucht es denselben `linkTarget`/Rückfrage-Weg (Hinweis für später, kein Befund).
- **Übrige Änderungen in 7f7b316:** Der Hinweistext nennt `vos-supervisor` nicht mehr, ohne Wirkung auf die Sicherheit. Der Kommentar zur Reihenfolge in `serveCheck` stimmt mit dem Verhalten aus Runde 1 überein. `sessionGoroutines` im Test liest nur Stacks. Der Kommentar in `styles.ts` beschreibt das in Runde 1 geprüfte Verhalten, der Code ist unverändert.

Urteil: OK
