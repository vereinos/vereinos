# Code-Review Runde 2
Prüfungen: ./scripts/check – nicht erneut ausgeführt (laut Auftrag); laut `WT/.cache/check-r2.log` grün (59/59 Node-Tests im zuletzt protokollierten Lauf, Exit 0 vermerkt in build.md).

## Befunde

Keine Befunde mit Einstufung hoch/mittel/niedrig. Alle Punkte aus Runde 1 wurden nachvollziehbar behoben oder begründet zurückgestellt:

- **Polling nach „lost“ (30 s statt 2 s):** `web/app/src/pages/admin-transport.tsx:292-349` – `poll(now)` überspringt planmäßige Anfragen (`now=false`), solange `lost` gesetzt ist und seit der letzten Anfrage weniger als `CORE_LOST_POLL_MS` vergangen sind; „Erneut prüfen“ (`now=true`) ignoriert die Drossel, respektiert aber weiter `inFlight`. Kein unbegrenztes Polling, `setInterval`/`AbortController` werden in der Cleanup-Funktion weiter korrekt aufgeräumt (`corePollNow.current = null`, `clearInterval`, `controller.abort()`). Durch Fake-Timer-Test abgedeckt (`admin-transport-core.test.tsx:349-370`): 30 s Stille zwischen zwei Abfragen, sofortige Abfrage per Knopf.
- **Ack mit Prüfprotokoll:** `core/internal/coreupdate/coreupdate.go:632-658` – `Ack` liest Ergebnis/Bestätigungsstand und schreibt Update + `core_update.ack`-Eintrag (Auslöser, Ziel `core_update/<id>`, nur `outcome`) in einer Transaktion; zweite Bestätigung ändert nichts und erzeugt keinen weiteren Eintrag (durch `acked != ""`-Prüfung ohne Fehler). `ErrNotFound` bei unbekannter ID oder noch offenem Ergebnis bleibt erhalten und wird nicht in `fmt.Errorf` eingepackt (`errors.Is` im Aufrufer funktioniert weiter). Test `coreupdate_test.go:305-320` prüft Eintrag, Auslöser `user/acc-1` und dass ein zweiter Aufruf keinen zweiten Eintrag erzeugt. `Handler.coreUpdateAck` reicht die Person aus `authorize` korrekt durch.
- **i18n `rollbackSteps`:** `coreRollbackStep` bildet `rollback_<schritt>` auf die vier bekannten Schritte ab; unbekannte Schritte liefern über `coreCodeKey` den eigenen Schlüssel `code.rollbackOther` statt den Rohwert im Fließtext. de/en-Texte vorhanden und im it.each-Test geprüft (inkl. unbekanntem `rollback_later`).
- **`refused`-Darstellung:** ruhigere `tertiary-container`-Farbe mit Info-Symbol statt Fehlerfarbe/Warnsymbol, eigener Titel „… nichts geändert“, konsistent auf Transport-Seite (`transport-core-update.tsx`) und Startseite (`admin-home.tsx`), über `coreTone()` einheitlich hergeleitet. Getestet in beiden Komponenten.
- **HelpLink auf Erfolgskarte:** `transport-core-update.tsx:215` ergänzt, Test prüft den Link.
- **48-px-Nachbesserungen aus dem Merge:** `<summary>` (`min-h-12 py-3`) und Löschungen-Link (`inline-flex min-h-12`) angepasst; laut Protokoll vollständige Browserprüfung ohne Befund (68/68 Zellen).
- **`release_unavailable` in `CORE_CODES`:** jetzt mit Kommentar begründet (`lib/core-update.ts:52`) – der Code kommt laut Kern-Implementierung (`fetchDeb`) tatsächlich als Ergebniscode vor, wenn der Hintergrund-Download scheitert. Plausibel, kein weiterer Code nötig.
- **AbortSignal in `startCore`/`afterCore`/`start`:** bewusst nicht nachgerüstet, mit nachvollziehbarer Begründung (keine Server-seitige Rücknahme durch Abbruch, kein React-Fehlverhalten bei `setState` nach Unmount in React 18+). Akzeptabel; Aufwand/Nutzen-Abwägung ist für diese Runde angemessen dokumentiert.

Keine sonstigen Auffälligkeiten: Merge-Commit `72ec67e` ist ein konfliktfreier Merge von `main` (Sammeljob 5), keine Konfliktmarker, keine inhaltlichen Änderungen am Kern-Update-Code durch den Merge selbst. Testzahl verifiziert (19 einzelne `it` + 5+4+4 generierte `it.each`-Fälle = 32, wie in build.md behauptet). Go-Seite: Fehlerpfad (`ErrNotFound` vs. gewickelter Fehler) korrekt unterschieden, Transaktion schützt Konsistenz zwischen `acknowledged_at` und Prüfprotokoll-Eintrag.

Urteil: OK
