# Code-Review Runde 1
Prüfungen: ./scripts/check – nicht ausgeführt (laut Auftrag)

## Befunde
(keine)

## Anmerkungen (ohne Einfluss auf das Urteil)
- Die vier gemeldeten Abweichungen von `build.md` sind im Diff nachvollziehbar und sauber begründet:
  - `web/app/src/pages/help.tsx` (+ Test): neues `tabIndex=0` auf `<pre>` zur Behebung des axe-Befunds `scrollable-region-focusable`, den der neue e2e-Schritt „Hilfe“ unter `/hilfe/module` fand. Außerhalb der Spec, aber klein, begründet und mit eigenem Test abgedeckt.
  - `map-pick.test.tsx`/`helpers.tsx`: `Date` zusätzlich zu `setTimeout`/`clearTimeout` gefälscht (Geocoder-Sperre rechnet mit `Date.now()`); `flush()` prüft jetzt per Vergleich mit dem echten `setTimeout`, ob gefälscht wurde, statt nur `vi.isFakeTimers()` – nachvollziehbar, da sonst 50 andere Tests (nur `Date` gefälscht) brechen würden; Gegenprobe im Bericht dokumentiert.
  - Imkerei-`flush()`-Anpassung wirkt sich nur aus, wenn `setTimeout` selbst gefälscht ist; für alle anderen (nur `Date` gefälschten) Tests bleibt das alte Verhalten (echtes `setTimeout(0)`) erhalten – geprüft im Diff, kein Rückschritt erkennbar.
  - e2e-Schritt „Wartet“: `vos.check` bewusst erst nach der verzögerten Antwort, mit nachvollziehbarer Begründung (networkidle ohne Zeitlimit); während der Wartezeit wird stattdessen gezielt auf `<Checking />`, `aria-disabled` der Zeile und „kein zweiter POST“ geprüft.
- Stichproben zu den Akzeptanzkriterien decken sich mit dem Code:
  - AC1: `ModuleActions` zeigt `<Checking />` nur am geklickten Knopf, alle Knöpfe der Zeile `aria-disabled`, `opacity-38` nur bei vorhandenem Sperrgrund (`stopLocked`/`startLocked` getrennt von `pending`); zweiter Klick läuft ins `if (locked || pending) return;` leer.
  - AC2/AC3: Fehlerzustand liegt zentral auf der Seite (`ActionError`), `confirmAsked` fängt den Fehler, schließt den Dialog (`setAsking(null)` bleibt aus bei `ReauthCancelled`, da `fail` dann `false` liefert und früh zurückkehrt) und setzt `{target, text}`; getrennte Regionen für Karte und „Alle Module sichern“; jeder auslösende Klick (Aktion, „Alle sichern“, „Hinzufügen“, „Aktualisieren“) leert den alten Fehler.
  - AC4: Abbruch der Passkey-Bestätigung – `fail` liefert `false` bei leerem Text (angenommen für `ReauthCancelled`), Dialog bleibt offen, kein `setActionError`. Durch Test „keeps the question open without an error …“ abgedeckt.
  - AC5: Terminal – `problemOf` liefert bei `expired` keinen eigenen `Problem`-Fall mehr im Dialog (`else setProblem`), die Seite setzt das Ergebnis erst einen Render-Tick nach dem Schließen (`shown` zweistufig), Region ist jetzt `role="status"`; neue Anfrage leert `outcome` (`setOutcome(null)`). Tests prüfen explizit „einmal im Dokument“, „außerhalb von `[inert]`“ und das Leeren beim zweiten Öffnen.
  - AC6: beide `module.md` bei 59 Zeilen, Liste mit 5 Punkten, alle genannten Fakten (SQLite-Minute, PostgreSQL, Überspringen, `vos-supervisor start <id>`, `backup#jetzt-sichern`, `backup#schluessel`) weiterhin vorhanden, de/en inhaltsgleich strukturiert.
  - AC7: `grep` nach echten `setTimeout(resolve/r, >=100)` in Tests findet laut Bericht nichts mehr; im Diff sind genau die zwei genannten Fundstellen plus eine dritte (`domain-setup.test.tsx`) auf Fake-Timer umgestellt, mit Gegenproben.
  - AC8/AC9: neue e2e-Schritte („Wartet“, „Fehler nach Rückfrage“, „Hilfe“, „Ergebnis“ im Terminal) und `docs/browserpruefung.md`-Tabelle ergänzt; laut Bericht beide Flows Exit 0.
- Keine neuen Abhängigkeiten, keine Server-Rohtexte in Fehlermeldungen, keine Personendaten in Tests.

Urteil: OK
