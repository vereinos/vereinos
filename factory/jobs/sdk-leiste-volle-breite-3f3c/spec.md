# SDK-Fehler: obere Leiste neben `<vos-nav>` wieder über die volle Breite

## Ziel
Am Desktop beginnt die Leiste `<vos-topbar>` in der Imkerei erst 80 px rechts; links oben über der Navigationsschiene bleibt eine leere Ecke. Ursache: Der Ausgleich `:host { margin-left: calc(-1 * var(--vos-nav-inset-left, 0px)) }` verliert gegen Seiten-CSS wie Tailwinds Preflight (`* { margin: 0 }`), denn bei normalen Regeln gewinnt das Seiten-CSS immer gegen `:host` im Shadow DOM. Danach beginnt die Leiste in jedem Modul ganz links (Raster und App-Name links wie ohne Menü), die Schiene darunter – egal welches Reset die Seite nutzt.

## Umfang
- **Wahl: `!important` im `:host` der Leiste** (`web/topbar/src/styles.ts`): `margin-left: calc(-1 * var(--vos-nav-inset-left, 0px)) !important;`. Begründung: Bei `!important`-Regeln dreht die Kaskade die Reihenfolge der Shadow-Kontexte um – die `!important`-Regel im Shadow DOM schlägt jede Seitenregel, auch Seitenregeln mit `!important` und Regeln in `@layer`. Module tun nichts Besonderes; der Vertrag (`body`-Padding, `sdk/nav.md`) bleibt gleich, Imkerei und Prüfseite bleiben ohne Vertragsänderung gültig. Gilt für beide Wege der Stile (Constructable Stylesheet und `<style>`-Rückfall in `topbar.ts`), weil es dieselbe Zeichenkette `STYLES` ist.
- Verworfene Alternativen (kurz im Build-Bericht nennen):
  - Inline-Style per `style.setProperty(…, 'important')` am Element: auch robust, aber das Attribut `style` gehört der Seite (React kann es überschreiben), und es braucht Code statt einer CSS-Zeile.
  - Anderes Layoutmuster (nur der Inhaltsbereich wird eingerückt, Leiste außerhalb, oder Leiste `position: fixed` plus `padding-top` am `body`): würde den Vertrag ändern und von jedem Modul eine zweite Regel oder einen eigenen Wrapper verlangen. Das Padding-Muster ist nicht die Ursache, nur der Grund für den Ausgleich; die Ursache ist die Kaskade.
- `web/topbar/src/topbar.test.ts`: Die bestehende Prüfung der `:host`-Regel (Zeile ~289) verlangt jetzt `!important`. Ein Kommentar im `:host` von `styles.ts` erklärt kurz das Warum (Seiten-Resets wie Preflight).
- **Prüfseite des Testkerns** (`core/cmd/vos-testcore/selftest.go`, `navStyle`): bekommt vor der Body-Regel ein Preflight-artiges Reset `*, ::before, ::after { margin: 0; }` sowie `vos-topbar { margin: 0; }` (härtester Fall: Seite setzt den Rand der Leiste ausdrücklich). Die Body-Regel bleibt danach unverändert; Kommentar nennt den Zweck. Die bestehende Prüfung in `web/e2e/flows/sdk/nav.spec.ts` (Leiste `x = 0`, Breite = Viewport am Desktop) deckt das dann ab.
- **Imkerei-Ablauf** `web/e2e/flows/imkerei/grundablauf.spec.ts`: Im Desktop-Zweig nach der Rail-Prüfung zusätzlich `vos-topbar`: `Math.round(x) === 0` und `Math.round(width) === viewport.width`, und die Schiene beginnt unterhalb der Leiste (`navBox.y >= bar.y + bar.height - 0.5`). Am Handy: Leiste ebenfalls `x = 0`, volle Breite.
- **Doku:** `sdk/nav.md` (Abschnitt Darstellung und Layout-Regel) und `sdk/topbar.md` (Zeile zum Ausgleich): Die Leiste gleicht den linken Abstand selbst aus, auch gegen Resets wie Tailwind Preflight; das Modul muss nichts tun und soll den Rand von `vos-topbar` nicht selbst setzen. `docs/browserpruefung.md`: Zeile `sdk/nav` um „Prüfseite mit Preflight-artigem Reset, Leiste volle Breite“ ergänzen, Zeile des Imkerei-Grundablaufs um „Leiste volle Breite über der Rail“.
- Annahmen: Keine Kern-Migration, keine Änderung an `<vos-nav>` (Variablen, Rail ab 64 px) und am Imkerei-Code außer dem Ablauf. Kein Logo und kein Inhalt in der Ecke – die Leiste deckt sie.

## Nicht im Umfang
- Neues Layoutmuster oder `nav.v2.js`/`topbar.v2.js`.
- Weitere Absicherungen der übrigen `:host`-Eigenschaften (`position`, `top`, `z-index`, `height`) gegen Seiten-CSS – siehe Später.
- Gestaltung der Leiste oder der Schiene (Farben, Höhen).

## Akzeptanzkriterien
1. `pnpm test` in `web/`: `topbar.test.ts` prüft, dass `STYLES` im `:host` `margin-left: calc(-1 * var(--vos-nav-inset-left, 0px)) !important` enthält; alle bestehenden Tests der Leiste und des Menüs bleiben grün.
2. Browserprüfung `--flow sdk/nav`: Die Prüfseite liefert `nav.css` mit `* { margin: 0 }`-artigem Reset und `vos-topbar { margin: 0 }`; am Desktop (hell und dunkel) ist die Leiste `x = 0` und so breit wie das Fenster, die Rail beginnt darunter, die Überschrift `h1` bei `x >= 80`. Am Handy unverändert grün.
3. Browserprüfung `--flow imkerei/grundablauf` am Desktop (mit Tailwind Preflight): Leiste `x = 0`, Breite = Fensterbreite, Rail `x = 0` und unterhalb der Leiste, `h1` bei `x >= 80`. Am Handy: Leiste `x = 0`, volle Breite.
4. Gegenprobe (im Build-Bericht notiert): Ohne `!important` schlägt AK 2 bzw. AK 3 am Desktop fehl (Leiste bei `x = 80`).
5. Ohne `<vos-nav>` (bzw. am Handy, Variable `0px`) bleibt die Leiste an Ort und Stelle: Prüfseite der Leiste und übrige Abläufe der Browserprüfung grün.
6. Screenshot der Imkerei am Desktop zeigt keine leere Ecke oben links; Raster-Knopf und App-Name stehen ganz links.
7. `./scripts/check` grün; `go test ./core/cmd/vos-testcore/...` grün (Prüfseite durch den Ingress mit Standard-CSP unverändert erreichbar).

## Sicherheit & Datenschutz
Reine Darstellungsänderung. Keine neuen Daten, Anfragen, Rechte oder Abhängigkeiten. CSP unverändert: die Regel steht im vorhandenen Stylesheet des Shadow DOM, kein `'unsafe-inline'` nötig. Modulgrenzen unverändert; Module verlassen sich weiter nur auf `sdk/nav.md`.

## Bedienung
Keine neuen Texte, kein Assistent. Sichtbar: Leiste über die volle Breite, Schiene darunter.

## Vorbild
Material 3 (Navigation Rail unter einer Top App Bar über die volle Breite). Robustheit gegen Seiten-CSS wie bei Lit/Shoelace: Host-Stile, die nicht überschrieben werden dürfen, mit `!important`.

## Später
- `position`, `top`, `z-index`, `height` und `display` im `:host` von `<vos-topbar>` und `<vos-nav>` ebenfalls gegen Seiten-Resets absichern (prüfen, welche Resets sie treffen).
