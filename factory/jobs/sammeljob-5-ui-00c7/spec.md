# Sammeljob Oberfläche: 48-px-Ziele als Befund, Sprunglinks, Fehlerort der Modul-Dialoge

## Ziel
Die Browserprüfung meldet bei jedem Lauf „Ziele < 48 px“ nur als Hinweis, vor allem bei Hilfe-Links. Darum fallen echte zu kleine Ziele nicht auf. Danach halten die gemeinsamen Komponenten und die Imkerei 48 px ein, die Prüfung meldet zu kleine Ziele als **Befund**, und `--core`, Imkerei und Chat sind ohne Zielflächen-Meldungen grün. Außerdem kommen Tastaturnutzer am Terminal vorbei, und Fehler in den Modul-Dialogen stehen dort, wo sie auch in der Modulübersicht stehen.

## Umfang
1. **HelpLink** (`web/app/src/components/help-link.tsx`): Der Link wird `inline-flex min-h-12 items-center` (Symbol `shrink-0`, Text darf umbrechen). Die Wirkung gilt automatisch für alle Aufrufer (Modulübersicht, Modul-Dialoge, Import, Update-Dialog, Transport usw.). `className` und die Farbe auf `error-container` bleiben erhalten. **`admin-transport.tsx` wird nicht geändert**, weil dort parallel kern-update-rollback-f9af arbeitet.
2. **Sprunglink „Zum Inhalt springen“** (`web/app/src/components/app-shell.tsx`): Ist er fokussiert und sichtbar, misst er mindestens 48 px (`min-h-12 inline-flex items-center`). Heute sind es etwa 44 px (`py-3` + label-large).
3. **Terminal** (`web/app/src/pages/admin-terminal.tsx`): Direkt vor `TerminalView` kommt ein Sprunglink „Terminal überspringen“. Er ist nur bei Fokus sichtbar, misst dann mindestens 48 px und hat dieselbe Gestaltung wie der Sprunglink der Hülle. Er setzt den Fokus auf „Beenden“, wenn die Sitzung läuft, sonst auf eine Zielmarke direkt nach dem Terminal (`tabIndex=-1`). Annahme: Wir verschieben den Fokus per `onClick` mit `preventDefault`, nicht über einen Hash in der URL, damit der Router nicht reagiert. Esc+Tab aus xterm bleibt, wie es ist. Neue i18n-Schlüssel `admin.terminal.skip` in de und en.
4. **Modul-Dialoge** (`web/app/src/components/module-dialogs.tsx`), nach dem Muster der Modulübersicht (`data-action-error`, `SignInMissing`). Pro Dialog gibt es **eine** Fehlerstelle direkt **unter der Knopfzeile** mit `id`, `tabIndex=-1`, `aria-live="assertive"` und `aria-atomic`:
   - Entfernen: Die Fehlerstelle (`data-remove-error`) wandert unter „Abbrechen/Entfernen“. „Entfernen“ bekommt bei einem Fehler `aria-describedby` auf den Fehler. Der Fokus bleibt auf „Entfernen“.
   - Hinzufügen: Die Fehlerstelle (`data-install-error`) wandert unter die Zeile mit „Abbrechen“. Wie heute beschreibt der Fehler den Installieren-Knopf des Eintrags, und der Fokus geht nur dann auf den Fehler, wenn der Eintrag verschwunden ist.
5. **Browserprüfung** (`web/e2e/src/check.ts`, `findings.ts`, `report.ts`):
   - `target` wird ein **Befund** (in `findings` statt `hints`), weiter nur in den Mobil-Projekten. Die Kommentare und `MIN_TARGET` werden entsprechend angepasst. Im Bericht zählt `target` nicht mehr unter „Hinweise, kein Fehler“. Bekannte Ausnahmen laufen wie bei den übrigen Befunden über `web/e2e/allow.ts`.
   - Ausgeschlossen werden: (a) **Stretched Links**: Hat `::before`/`::after` des Links `position: absolute` und Inhalt, zählt die Box des Elternelements, an dem es positioniert ist (`offsetParent`). (b) **Nur bei Fokus sichtbare Sprunglinks**: optisch versteckt (Box ≤ 4 px bzw. `clip`/`sr-only`), ohne Label. Das macht die Prüfung heute schon. Wir sichern es mit einem Test ab, und im fokussierten Zustand wird der Sprunglink normal gemessen.
   - Checkbox/Radio in einem `<label>` (oder mit zugeordnetem `label`): Gemessen wird das Label, weil ein Klick darauf das Feld bedient. So lautet auch die bisherige Regel der Fabrik („Kästchen 20 px, Label 48 px“). Annahme: Das ist der Befund „Checkbox 20 px“ in der Imkerei. Alle Checkboxen der Imkerei liegen in Labels mit `min-h-12`, also ändern wir die Prüfung und nicht die Gestaltung.
   - Selbsttest: Die Prüfseite (`core/cmd/vos-testcore/selftest.go`) bekommt einen absichtlich zu kleinen Knopf, und `SELFTEST_KINDS` bekommt `target`. Der Selbsttest läuft im Mobil-Viewport.
6. **Imkerei Brotkrumen** (`web/imkerei/src/components/page.tsx`): Link und aktuelle Seite bekommen `min-w-12` (kurze Namen messen heute 45 px Breite).
7. Weitere Zielflächen-Funde in `--core`, Imkerei und Chat beheben wir im selben Job, wenn sie klein sind (eine Klasse). Sonst kommen sie mit Begründung in `allow.ts` und unter „Später“.
8. **Doku** `docs/browserpruefung.md`: Den Abschnitt „Ziele unter 48 px“ und die Grenze „48 px sind nur ein Hinweis“ auf „Befund“ umschreiben, die Ausnahmen (Stretched Link, Sprunglink, Label) nennen, beim Selbsttest `target` ergänzen und den Ablauf `core/terminal` um den Sprunglink erweitern.

## Nicht im Umfang
- Änderungen in `admin-transport.tsx` (nur indirekt über HelpLink), keine Migration, keine API-Änderungen.
- Prüfung der 48 px auf dem Desktop.
- Neue Gestaltung der Checkboxen (M3-Zustandsschicht 40/48 px).

## Akzeptanzkriterien
1. vitest: HelpLink rendert einen Link mit `min-h-12`. In einem Komponententest der Modulübersicht hat der Hilfe-Link `min-h-12`.
2. vitest Terminal: Der Sprunglink steht in der Tab-Reihenfolge vor dem Terminal. Bei laufender Sitzung setzt Enter den Fokus auf „Beenden“, ohne laufende Sitzung auf die Zielmarke. Text kommt aus i18n (de/en).
3. vitest Modul-Dialoge: Scheitert „Entfernen“, steht der Fehler im DOM nach dem Knopf „Entfernen“, `aria-describedby` des Knopfs enthält seine `id`, und der Fokus bleibt auf dem Knopf. Beim Hinzufügen steht der Fehler nach „Abbrechen“. Die bestehenden Tests zum Fokus auf den Fehler bleiben grün.
4. Ein Test der Browserprüfung (Node-Test in `web/e2e/src/*.test.ts`) zeigt, dass der Bericht `target` als Befund zählt und nicht unter den Hinweisen.
5. `./scripts/browsercheck --selftest` endet mit Exit 1 und meldet genau csp, console, axe, overflow und target.
6. `./scripts/browsercheck --core`, `./scripts/browsercheck` (Imkerei) und der Chat-Lauf enden mit Exit 0, ohne `target`-Befunde und ohne neue `allow.ts`-Einträge für HelpLink, Brotkrumen, Checkboxen oder Sprunglinks.
7. Der Ablauf `core/terminal` prüft den Sprunglink: Tab vom Schalter „Bildschirmleser-Modus“ auf den Sprunglink, Enter setzt den Fokus auf „Beenden“, und der fokussierte Sprunglink misst mindestens 48 px.
8. `./scripts/check` ist grün.

## Sicherheit & Datenschutz
Der Job verarbeitet keine neuen Daten und vergibt keine neuen Rechte. Der Sprunglink des Terminals sendet nichts an die Shell. Fehlertexte bleiben die von `useManageErrorText`, ohne Details vom Server. Die Modulgrenzen bleiben: Die Änderung an der Imkerei betrifft nur ihre eigene Oberfläche.

## Bedienung
Es gibt keinen neuen Assistenten. Alle neuen Texte laufen über i18n (de + en). Farben kommen nur über Tokens. Sprunglinks sind nur bei Fokus sichtbar, mit Fokusring nach Material 3.

## Vorbild
Für den Sprunglink am Terminal das Muster „Skip link“ (WAI-ARIA APG / GOV.UK). Wir übernehmen: nur bei Fokus sichtbar und ein klares Ziel hinter dem Widget.

## Später
- Desktop-Projekte ebenfalls auf 48 px prüfen (oder 24 px nach WCAG 2.5.8 als Befund).
- Checkboxen nach M3 mit eigener Zielfläche statt Label-Regel.
- Funde, die nicht klein zu beheben sind (siehe Umfang 7).
