# Code-Review Runde 3
Prüfungen: ./scripts/check – grün (mit Node 22/pnpm: Go-Tests 17 Pakete grün, typecheck grün, vitest 17+185 Tests grün; ohne Node: „web: übersprungen“, Go-Tests grün). `node_modules`/`.cache` danach entfernt, `git status --short --ignored` leer.

Hinweis zur Prüfung: Beim allerersten Lauf ohne Node (frischer `go-run`-Docker-Download) schlug `core/internal/auth` einmalig fehl; fünf Wiederholungen direkt danach (auch `-count=1` mehrfach) waren grün, ebenso ein vollständiger `./scripts/check`-Wiederholungslauf. Da Runde 3 keinen Go-Code ändert (reines Web-Diff) und der Fehler nicht reproduzierbar war, werte ich das als Infrastruktur-Flake beim Kaltstart, nicht als Befund dieser Runde.

## Befunde
Diff von Runde 3 geprüft (Commit c501c75, nur `web/`): `checking.tsx` (neu), `reauth-dialog.tsx`, `totp-dialog.tsx`, `locales/{de,en}.json`, `security.test.tsx`. Kern unverändert, wie im Commit behauptet.

- Beide Review-Punkte aus Runde 2 sind sauber umgesetzt:
  - `codeLocked`-Text ist jetzt neutral (unterstellt keine falschen Codes mehr), und die Einrichtung hat einen eigenen Text ohne Passkey-Hinweis (dort hilft kein Passkey, die Zeremonie läuft in 10 min ab). de/en sind beide angepasst, inhaltlich gleichwertig.
  - Doppelklickschutz per `useRef` (`inFlight`) statt über `busy`-State ist korrekt, weil der State-Update erst nach dem nächsten Render im Handler sichtbar wäre; der Ref ist synchron. In beiden Dialogen konsistent angewendet, inkl. Formular-Submit-Pfad (`submitCode`/`submit` prüfen `inFlight.current` vor dem Setzen).
  - `aria-disabled` statt `disabled` erhält den Fokus während der Prüfung – entspricht der Begründung im Kommentar und dem Vorbild `member-form.tsx` (gleiches `opacity-38`-Muster).
  - `aria-live="polite"` für „Wird geprüft …“ getrennt von der bestehenden `aria-live="assertive"`-Fehlermeldung – sinnvoll getrennt (Status vs. Fehler).
- Tests prüfen Verhalten, nicht Implementierung: zwei Klicks im selben `act`, danach genau ein Request, Button-Text/`aria-disabled`/Fokus/`aria-live`, anschließend 429 mit neutralem Text; ebenso für die Einrichtung. Die Tests würden mit dem alten `if (busy) return`-Schutz fehlschlagen (laut Build-Notiz gegengeprüft) – deckt den eigentlichen Zweck der Änderung ab.
- `Checking`-Komponente ist eine sinnvolle, nicht überflüssige Abstraktion (in zwei Dialogen wiederverwendet), `motion-safe:animate-spin` respektiert reduzierte Bewegung, `aria-hidden` auf dem Icon.
- Keine neue Abhängigkeit, keine toten Pfade, kein Polling; JSON-Dateien valide, i18n-Vollständigkeitstest (`i18n.test.tsx`) unverändert und deckt weiterhin de/en ab.
- Kleinigkeit, nicht blockierend: Im Bestätigungsdialog wird der *nicht aktive* Button zusätzlich mit `opacity-38` gedimmt, der gerade laufende Button bleibt in normaler Opazität (zeigt den „Wird geprüft“-Text) – das ist konsistent und wird von den Tests nur indirekt über `aria-disabled` abgedeckt, nicht über die Opacity-Klasse selbst. Kein funktionales Problem, nur als Hinweis für zukünftige visuelle Regressionstests.

Keine Befunde der Stufe hoch oder mittel.

Urteil: OK
