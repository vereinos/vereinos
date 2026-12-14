# Finanzen F4c-iii: Druckansicht des Abschlussnachweises und Fokus beim Wiederöffnen

## Ziel
Wer den Abschlussnachweis der Kasse druckt, bekommt heute die obere Leiste und das Menü mit aufs Papier. Am Desktop verdeckt die Rail den Text, und im dunklen Schema kommt weiße Schrift auf weißem Papier heraus. Die gemeinsame Leiste und das Menü stören auch in den Druckansichten des Kerns. Danach druckt jede Seite ohne Leiste und Menü, immer dunkel auf hell, und der Fokus beim Wiederöffnen-Antrag geht nicht mehr verloren (F10-i, `build.md` „Im Produkt gefunden“ 1–3).

## Umfang
- **Ursache:** Leiste und Menü setzen im Shadow-Root `:host { display: block !important }`. Diese Regel schlägt jede normale Seitenregel. `applyTheme` (`web/ui/src/theme.ts`) setzt `color-scheme` inline am Wurzelelement, das schlägt `:root:has(…) { color-scheme: light }`.
- **Leiste und Menü (`web/topbar/src/styles.ts`, `nav-styles.ts`):** Je eine Regel `@media print { :host { display: none !important; } }` kommt ans Ende von `STYLES` und `NAV_STYLES`. Damit blenden sich beide auf Papier selbst aus. Die Rail fällt weg, und der Nachweis rutscht nicht mehr unter sie. Begründung: Der Fehler liegt im gemeinsamen Paket, und eine Leiste auf Papier will keine Seite. Eine Korrektur nur in der Kasse ginge an `!important` im Shadow-Root nicht vorbei. Ohne diese Korrektur blieben auch die Kern-Seiten (Druckliste, Verarbeitungsverzeichnis, Gruppe drucken) fehlerhaft, die in `web/app/src/index.css` ebenfalls vergeblich `vos-topbar` ausblenden. Die bestehenden `display:none`-Regeln für `vos-topbar`/`vos-nav` in `web/finanzen` und `web/app` bleiben als harmlose Doppelung stehen.
- **Folgen der Änderung an `web/topbar`:** Module laden Leiste und Menü zur Laufzeit vom Kern (`/sdk/topbar.v1.js`, `/sdk/nav.v1.js`), und `web/app` baut sie in den Kern ein. Die Korrektur kommt also nur mit dem nächsten Kern-Paket (.deb). Die `Dockerfile.inputs` von chat und imkerei nennen aus `web/topbar` nur `package.json`, finanzen nennt nichts daraus. Das heißt: **`web/topbar/package.json` bleibt unverändert**. Dann ändern sich keine Image-Digests, kein Pin in `packaging/module-images.json` fällt (chat 2026.11.9, imkerei 2026.11.20) und keine veröffentlichte Modulversion steigt. Damit gibt es keinen Mensch-Prüfpunkt wegen der Pins. Muss `package.json` doch geändert werden, hält der Builder an und meldet es.
- **Helles Schema nur auf Papier:** In den `@media print`-Blöcken wird es `color-scheme: light !important`. Das betrifft `web/finanzen/src/index.css` (`data-print-closing`) und `web/app/src/index.css` (Liste, Verarbeitungsverzeichnis, Gruppe, Sicherungsschlüssel). Ein `!important` im Stylesheet schlägt den normalen Inline-Wert. Das Bildschirm-Schema, `applyTheme` und die Tokens bleiben unverändert. Die Textfarbe kommt wie bisher über `Canvas`/`CanvasText`.
- **Fokus bei leerem Grund (`web/finanzen/src/pages/closing.tsx`, `submitAsk`):** Ist der Grund leer oder zu lang, geht der Fokus ans Grund-Feld. Muster wie bei Storno und Wiederherstellung: `setTimeout(0)`, danach `[aria-invalid="true"]` im Formular fokussieren.
- **Fokus nach Zurückziehen, Ablehnen und Bestätigen (`Reopen.run`):** `focus.restore(() => heading.current)` läuft erst nach `await refresh()`. Ist der Knopf dann weg, fällt der Fokus auf die Überschrift „Wiederöffnen“. Steht sie ebenfalls nicht mehr (nach dem Bestätigen ist das Jahr offen), fällt er auf die Seitenüberschrift. Die Statusmeldung wird weiter per `aria-live` angesagt.
- **Tests:**
  - In `web/e2e/flows/finanzen-vorjahr/abschluss.spec.ts` fallen die sechs `test.fail` und die Konstante `F4C_III` weg. Die Tests bleiben als harte Prüfungen.
  - In `web/e2e/flows/core/gruppen.spec.ts` wird in der Druckansicht auch `vos-topbar` als ausgeblendet geprüft.
  - Dazu kommen vitests in `web/topbar` und `web/finanzen/src/closing.test.tsx`.
- **Doku:**
  - In `docs/browserpruefung.md` geht der Absatz „Bekannte Fehler“ unter „Vorjahr“ in eine Beschreibung der Prüfungen über.
  - `sdk/topbar.md` und `sdk/nav.md` erhalten den Satz „im Druck ausgeblendet“.
- **Version:** finanzen bekommt die nächste freie Version nach dem Merge mit main. Derzeit ist 2026.11.27 vergeben, F3a-ii nimmt 2026.11.28. Kein Server-Code.
- **Bestandsaufnahme der Druckwege:**
  - Die laufende Seite drucken (betroffen) nur `closing.tsx` in finanzen und in `web/app` `admin-print-list.tsx`, `admin-records.tsx`, `admin-group-print.tsx` sowie `backup-setup-dialog.tsx`. Der Sicherungsschlüssel hat das Leistenproblem nicht, weil `body > :not(…)` mit `!important` ausblendet. Sein Schema ist aber betroffen.
  - Nicht betroffen sind die eigenen Druckseiten vom Server über `openPrintout` (spenden; beitraege; finanzen Prüfung und Zählung) und die Server-Seiten von imkerei (Links in neuem Tab, ohne Leiste). chat druckt nicht.

## Nicht im Umfang
- Server-Code und Druckseiten vom Server (`modules/*/internal/printout`, imkerei `internal/ui/*.css`).
- Der Rand für die Rail (`--vos-nav-inset-left`) auf Seiten ohne eigene Druckregeln. Auf Papier bleibt dort links Platz frei, aber nichts wird verdeckt.
- Pfeil des Jahres-Auswahlfelds bei 360 px und „Liste der Sperren“ im Nachweis (F10-i, Punkte 4 und 5).

## Akzeptanzkriterien
1. In `web/e2e/flows/finanzen-vorjahr/abschluss.spec.ts` gibt es kein `test.fail` mehr. „Druckansicht ohne Leiste“ und „Druckansicht ohne Menü“ sind in allen 4 Projekten hart grün, „Druckansicht ohne verdeckten Nachweis“ auch am Desktop.
2. „Druckansicht hell“ ist in allen 4 Projekten hart grün. Der Test prüft zusätzlich: Nach `emulateMedia({ media: 'screen' })` ist `color-scheme` in den dunklen Projekten wieder `dark`. Das Bildschirm-Schema bleibt also unverändert.
3. Ein vitest in `web/topbar` belegt, dass `STYLES` und `NAV_STYLES` eine `@media print`-Regel mit `:host { display: none !important }` enthalten. Der Test liest das Stylesheet des Shadow-Roots von `<vos-topbar>` und `<vos-nav>`.
4. Fokus bei leerem Grund:
   - Ein vitest in `closing.test.tsx` belegt: Nach einem Klick auf „Antrag stellen“ ohne Grund ist das Grund-Feld fokussiert und hat `aria-invalid="true"`. Es geht kein POST raus.
   - Der Browsertest „Wiederöffnen: Fokus am Grund nach Klick ohne Grund“ ist hart grün.
5. Fokus nach Zurückziehen und Ablehnen:
   - Ein vitest belegt: Nach dem Zurückziehen und nach dem Ablehnen ist die Überschrift `#closing-reopen` fokussiert, nicht `body`.
   - Ein weiterer vitest belegt: Nach dem Bestätigen liegt der Fokus nicht auf `body`.
   - Der Browsertest „Wiederöffnen: Fokus nach dem Zurückziehen“ ist hart grün.
6. Kern-Seiten:
   - In `web/e2e/flows/core/gruppen.spec.ts` ist in der Druckansicht `vos-topbar` ausgeblendet (`toBeHidden`).
   - `web/app/src/index.css` setzt in allen drei Druckblöcken `color-scheme: light !important`.
   - `./scripts/browsercheck --core` ist grün.
7. `./scripts/browsercheck --module finanzen` endet mit Exit 0. Weder `report.md` noch `report.json` enthalten einen bekannten Fehler (`known[]` ist leer), und es kommt kein „Finanzen F4c-iii“ vor. `docs/browserpruefung.md` erwähnt F4c-iii nicht mehr als offen.
8. Rahmenbedingungen:
   - `./scripts/check` ist grün.
   - `git diff main -- web/topbar/package.json packaging/module-images.json modules/chat modules/imkerei` ist leer.
   - Die Version von finanzen ist die nächste freie nach dem Merge mit main.
   - `sdk/topbar.md` und `sdk/nav.md` nennen das Verhalten im Druck.

## Sicherheit & Datenschutz
Es gibt keine neuen Daten, Rechte oder Endpunkte. Der Nachweis enthält wie bisher keine Namen (Hashes, Zahlen). Die Druckansicht zeigt nur, was die Seite bereits zeigt. Modulgrenzen: Die Änderung an `web/topbar` ist eine reine Darstellungsregel im SDK-Skript des Kerns, der Vertrag (`topbar.v1`/`nav.v1`) bleibt abwärtskompatibel. CSP: Es kommen keine Inline-Stile hinzu, die Regeln stehen im Stylesheet.

## Bedienung
Es entstehen keine neuen Texte oder Assistenten, alle Texte sind schon in i18n vorhanden. **Nachprüfung durch den Maintainer:** Am echten Gerät druckt er den Nachweis eines abgeschlossenen Jahres und eine Kern-Druckliste einmal in die Druckvorschau, jeweils im hellen und im dunklen Schema, am Desktop (Chrome oder Firefox) und am Handy. Erwartet: keine Leiste, kein Menü, kein abgeschnittener Text, dunkle Schrift.

## Vorbild
Home Assistant und hitobito blenden die App-Leiste mit `@media print` in der Komponente selbst aus, statt jede Seite gegen sie ankämpfen zu lassen. Das übernehmen wir für `<vos-topbar>`/`<vos-nav>`.

## Später
- Den Rand für die Rail auf Papier allgemein zurücksetzen. Das geht etwa über eine Druckregel in `web/ui/tokens.css`, die `--vos-nav-inset-*` auf 0 setzt, und wäre dann für alle Module einheitlich.
