# UI-Review Runde 2

## Befunde

Geprüfter Commit 504a363 (neutrale Statuszeile „kein Treffer“ statt roter Fehlerzeile; Zuordnung öffnet erst nach bekanntem KI-Status).

- `web/app/src/pages/admin-import.tsx:527-529` – neue Zeile `data-import-ai-note` nutzt ausschließlich Design-Tokens (`text-body-medium`, `text-on-surface-variant`), `aria-live="polite"`/`aria-atomic="true"`, keine feste Farbe, keine Inline-Styles. Sauber von der bestehenden assertiven Fehlerzeile (`text-error`, `aria-live="assertive"`, Zeile 671) getrennt – „kein Treffer“ wird dadurch korrekt als neutrale Information statt als Fehler vermittelt (keine Information nur über Farbe, da zusätzlich Text und unterschiedliche ARIA-Dringlichkeit).
- Die Statuszeile existiert nur innerhalb der KI-Sektion (nur gerendert, wenn `available`), ist aber als leeres `<p>` immer im DOM und wird per `empty:hidden` versteckt – das ist für Screenreader sinnvoll (Element bereits vor der Meldung bekannt) und optisch unauffällig, da leer kein sichtbarer Platz beansprucht.
- `readFile` wartet jetzt auf `aiStatusLoaded.current`, bevor der Schritt „Zuordnung“ aufgeht (admin-import.tsx:262). Der „Weiter“-Button bleibt währenddessen über `busy`/`aria-disabled` gesperrt (Zeile 683), es gibt also eine sichtbare Rückmeldung statt eines stillen Hängers – kein Layout-Sprung, kein unklarer Wartezustand.
- Übersetzungstexte (de/en) wurden nur um „von Mitgliedern“ ergänzt, keine Längenänderung, die neue Umbruchprobleme erwarten lässt; Container ist bereits für den langen Hinweissatz ausgelegt (Vorrunde geprüft).
- Vitest deckt die neue neutrale Note (polite, kein `text-error`, Zuordnung bleibt unverändert) sowie das verzögerte Öffnen des Zuordnungsschritts ab.
- Browserprüfung `--core` (Ordner `.cache/browsercheck/20261109T133641Z`): 44/44 grün, `core/import` ohne neue Befunde; die vorhandenen Hinweise (Sprungmarke < 48 px, `HelpLink` „Was an die KI geht“ < 48 px, axe „ungeprüft“ für eine Tabellenzelle) sind bereits aus Runde 1 bekannt und in `build.md` als bewusst nicht in diesem Job behoben dokumentiert (vorbestehende Eigenschaft gemeinsamer Komponenten).

Keine Befunde der Stufe „hoch“ oder „mittel“ in den Runde-2-Änderungen.

Urteil: OK
