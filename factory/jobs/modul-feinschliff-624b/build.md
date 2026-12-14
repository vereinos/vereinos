## Runde 1
Status: FERTIG
Commits: a2c971b Smooth module action and terminal confirmation feedback
Geändert:
- `web/app/src/pages/admin-modules.tsx` – `ModuleActions`: `pending` je Knopf, geklickter Knopf zeigt `<Checking />`, alle Knöpfe `aria-disabled`, `opacity-38` nur bei Sperrgrund (vorher bekam bei Update-Sperre auch „Anhalten“ während pending die Dimmung); Fehlerzustand `{ target: <id> | 'all', text }` liegt auf der Seite, `confirmAsked` fängt Fehler, schließt den Dialog und setzt den Fehler (bei `ReauthCancelled` bleibt der Dialog offen, ohne Meldung); neue Region `data-action-error="all"` unter „Alle Module sichern“; Klick auf Aktion, „Alle Module sichern“, „Modul hinzufügen“ oder „Aktualisieren“ leert den Fehler.
- `web/app/src/components/module-dialogs.tsx` – `ModuleActionDialog` ohne eigene Fehlerregion; `onConfirm` wirft laut Vertrag nicht mehr.
- `web/app/src/components/terminal-confirm-dialog.tsx` – bei `expired` kein eigenes Problem mehr, nur `onClosed('expired')`.
- `web/app/src/pages/admin-terminal.tsx` – Region `data-terminal-confirm-outcome` ist `role="status"`; Ergebnis wird als `{value, shown:false}` gesetzt und erst im Effekt danach (nach dem Schließen des `<dialog>` im Kind-Effekt) sichtbar; neue Anfrage leert weiterhin.
- `web/app/src/locales/{de,en}.json` – ungenutzten Text `admin.terminal.confirm.problem.expired` entfernt; keine neuen Texte.
- `docs/hilfe/{de,en}/module.md` – `starten-anhalten`: Einleitungssatz + Liste mit 5 Punkten direkt darunter (Starten/Anhalten, Sichern, Alle Module sichern, Gesperrt, Fehler); alle Fakten und Links bleiben. Platz: Absatz zur Abfragehäufigkeit vor die Zustandsliste gezogen, Absatz nach dem Supervisor-Codeblock in den Absatz davor gelegt (Inhalt unverändert). 59 Zeilen.
- `web/app/src/pages/help.tsx` (+ Test) – `<pre>` der Hilfe bekommt `tabIndex=0` und Fokusrahmen. Nicht in der Spec, aber nötig für Exit 0: der neue Schritt „Hilfe“ fand axe `scrollable-region-focusable (serious)` an den Codeblöcken von `/hilfe/module` (vorbestehender Fehler).
- Tests: `admin-modules-manage.test.tsx` (Wartezustand für start/backup, Fehler nach Rückfrage mit Fokus, Fehler „Alle Module sichern“ + Leeren, Passkey-Abbruch; alter Test „Fehler im Dialog“ ersetzt), `admin-terminal.test.tsx` (Probleme nur im Dialog, 410 einmal „abgelaufen“ und erst nach `close()`, zweimal „Ablehnen“).
- `domain-setup.test.tsx`, `imkerei/src/map-pick.test.tsx`, `imkerei/src/test/helpers.tsx` – Fake-Timer statt echter 1100/1000 ms.
- `web/e2e/flows/core/module-aktionen.spec.ts`, `terminal.spec.ts`, `docs/browserpruefung.md` – neue Schritte, Tabellenzeile `core/module-aktionen` (fehlte bisher) und Terminal-Zeile ergänzt, `expectAnswer`-Hinweis aktualisiert.

Prüfungen: ./scripts/check – grün. `./scripts/browsercheck --core --flow core/module-aktionen` Exit 0 (Bericht `WT/.cache/browsercheck/module-aktionen/`), `--flow core/terminal` Exit 0 (`WT/.cache/browsercheck/terminal/`); imkerei: `pnpm test` 1436/1436 grün.

Gegenproben (Test schlägt fehl ohne Änderung):
- Terminal: `onClosed` mit `shown: true` (sofort gefüllt) → Test „closes on 410 …“ rot (Region bei `close()` schon gefüllt). Ein MutationObserver-Ansatz erkannte das nicht (Callback läuft nach den Effekten), daher Spy auf `HTMLDialogElement.prototype.close`.
- map-pick: `advanceTimersByTimeAsync(GAP_MS - 1)` → „expected to be called 2 times, but got 1“.
- domain-setup: ohne die zweite Zeitspanne → `aria-disabled` bleibt `true`.
- `grep -rnE "setTimeout\((r|resolve), [0-9]{3,}" web/*/src` findet nichts mehr.

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- map-pick braucht neben `setTimeout/clearTimeout` auch `Date` als Fake: die Sperre des Geocoders rechnet mit `Date.now()` (`waitMs`), die Abkühlung der Suche mit `setTimeout(waitMs())`. Fake erst ab der ersten echten Suche, damit Leaflet-Fake und Laden echt laufen.
- `flush()` der Imkerei rückt nur dann Fake-Zeit vor, wenn `setTimeout` selbst gefälscht ist (Vergleich mit dem echten `setTimeout` beim Laden): viele Imkerei-Tests fälschen nur `Date`; ein reines `vi.isFakeTimers()` ließ 50 Tests scheitern.
- domain-setup: Fake nur für `setTimeout`, `Date.now()` bleibt echt; deshalb prüft der Test „noch gesperrt“ nach 500 ms statt kurz vor 1000 ms (sonst lastabhängig).
- e2e „Wartet“: kein `vos.check` während die Antwort zurückgehalten wird, weil `check` auf `networkidle` wartet (ohne Zeitlimit); geprüft wird `<Checking />`, `aria-disabled` der Zeile und dass ein zweiter Klick nichts sendet, `vos.check('Wartet: Fehler unter der Karte')` folgt nach der Antwort.
- „Neuer Klick irgendwo“ ist umgesetzt als jeder Knopf der Seite, der etwas auslöst (Aktion, Alle sichern, Hinzufügen, Aktualisieren), nicht jeder Klick ins Dokument.
- Fehler aus fehlgeschlagenen *Aufträgen* (z. B. `no_recipients`) bleiben im Ergebnis oben; unter der Karte stehen nur abgelehnte Anfragen. So steht es auch im Hilfepunkt „Fehler“.
