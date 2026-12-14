# Modulübersicht und Terminal: Rückmeldungen glätten

## Ziel
Wer in **Verwaltung → Module** startet, anhält oder sichert, sieht nach dem Klick kurz keine Rückmeldung und findet Fehler mal im Dialog, mal unter der Karte. Im Web-Terminal ist der Übergang vom Bestätigungsdialog zur Meldung auf der Seite für Vorleser abrupt, und der Hilfeabschnitt „Starten, anhalten und sichern“ ist ein schwer überfliegbarer Block. Danach zeigt jeder Knopf, dass der Klick ankam, Fehler stehen immer am selben Ort, Terminal-Meldungen kommen genau einmal an, die Hilfe ist eine Liste, und zwei Tests warten nicht mehr echt.

## Umfang
Nur Oberfläche, Tests, Hilfe und Browser-Abläufe. Grundlage: Reviews in `factory/jobs/modul-knoepfe-9ef3/` und `web-terminal-aktionen-1931/`.

1. **Rückmeldung im pending-Zustand** (`web/app/src/pages/admin-modules.tsx`, `ModuleActions`): Zwischen Klick und Antwort zeigt der geklickte Knopf `<Checking />` statt seiner Beschriftung (wie die Dialoge), alle Knöpfe der Zeile sind `aria-disabled`. Gedimmt (`opacity-38`) bleibt nur ein Knopf mit Sperrgrund. Gleiches für `BackupAllButton`, falls er ohne Rückfrage startet (sonst nur der Dialog).
2. **Ein Fehlerort: unter der Knopfzeile** (`admin-modules.tsx`, `components/module-dialogs.tsx`, `ModuleActionDialog`): Annahme nach UX-Review: Scheitert der Auftrag nach einer Rückfrage, schließt der Dialog, und der Fehler erscheint in der bestehenden `aria-live="assertive"`-Region `data-action-error` der Karte, bei „Alle Module sichern“ in einer neuen gleichartigen Region unter diesem Knopf. Der Fokus geht zurück auf den auslösenden Knopf (Rückgabe des `Dialog`). Der Fehlerzustand liegt dafür auf der Seite (`{ target: <modul-id> | 'all', text }`); ein neuer Klick irgendwo leert ihn. Die Fehlerregion im `ModuleActionDialog` entfällt. Bricht jemand die Passkey-Bestätigung ab (`ReauthCancelled`), bleibt der Dialog wie heute offen und ohne Meldung. `RemoveModuleDialog` und `AddModuleDialog` bleiben unverändert (Eingaben im Dialog).
3. **Terminal-Meldungen** (`components/terminal-confirm-dialog.tsx`, `pages/admin-terminal.tsx`): Regel: Solange der Dialog offen ist, meldet nur der Dialog (Probleme assertive, „arbeitet“ polite). Nach dem Schließen meldet nur die Region `data-terminal-confirm-outcome` (wird `role="status"`). Bei `expired` setzt der Dialog kein eigenes Problem mehr (er schließt ohnehin, die Seite sagt „abgelaufen“). Öffnet eine neue Anfrage, wird `outcome` geleert, damit dasselbe Ergebnis zweimal hintereinander erneut vorgelesen wird. Das Ergebnis wird erst gesetzt, wenn der Dialog geschlossen und die Seite nicht mehr `inert` ist.
4. **Hilfe** `docs/hilfe/de/module.md` und `en/module.md`, Abschnitt `{#starten-anhalten}`: ein Einleitungssatz (Passkey, Fortschritt oben, Seite verlassen erlaubt), dann eine Liste: **Starten / Anhalten** (wann welcher Knopf, Anhalten fragt), **Sichern** (Backup-Ordner, SQLite kurz angehalten mit Rückfrage, PostgreSQL läuft weiter, ohne eigene Daten kein Knopf), **Alle Module sichern** (nacheinander, angehaltene PostgreSQL-Module übersprungen), **Gesperrt** (ein Auftrag zur Zeit, Update/Wiederherstellung sperrt Starten/Sichern, nicht Anhalten; `vos-supervisor start <id>`), **Fehler** (stehen unter den Knöpfen der Karte; Schlüssel fehlt → Link `backup#schluessel`). Kein Fakt fällt weg, Anker und Links bleiben. Grenze 60 Zeilen (`docs/hilfe/hilfe_test.go`) bleibt; Platz schafft die Liste direkt unter dem Einleitungssatz (CommonMark/goldmark erlaubt das) und, falls nötig, Zusammenlegen kurzer Absätze derselben Seite ohne Inhaltsverlust.
5. **Tests mit echten Wartezeiten > 100 ms** nach dem Muster aus sammeljob-3-355e (`vi.useFakeTimers({ toFake: ['setTimeout','clearTimeout'] })` nur im betroffenen Test, `act(() => vi.advanceTimersByTimeAsync(...))`, `flush()` aus `test/render.tsx` kann das schon): `web/app/src/components/domain-setup.test.tsx:302` (1100 ms) und `web/imkerei/src/map-pick.test.tsx:520` (1000 ms). Suche vorher erneut (`grep -rnE "setTimeout\((r|resolve), [0-9]{3,}"` in `web/*/src`) und nimm weitere Fundstellen mit; bleibt ein Fall echt (z. B. weil Leaflet echte Timer braucht), Grund im Bericht.
6. **Tests:** Vitest für 1–3 in `admin-modules.test.tsx`/`admin-modules-manage.test.tsx`, `admin-terminal.test.tsx`; neue Texte nur, wenn nötig, in `web/app/src/locales/de.json` und `en.json`.
7. **Browserprüfung** (`web/e2e/flows/core/module-aktionen.spec.ts`, `terminal.spec.ts`, Tabelle in `docs/browserpruefung.md`): Schritt „Wartet“ (Antwort per `page.route` verzögert, `<Checking />` sichtbar), Schritt „Fehler nach Rückfrage“ (Anhalten → bestätigen → `409 busy` mit `vos.expectAnswer`, Fehler unter der Karte), Schritt „Hilfe“ (Link → `/hilfe/module#starten-anhalten`, Liste sichtbar); im Terminal-Ablauf ein Schritt „Ergebnis“ nach „Ablehnen“.

## Nicht im Umfang
- Kern, Supervisor, API, CLI-Texte (englische CLI-Meldungen bleiben).
- `HelpLink`-Zielgröße unter 48 px, Skip-Link und xterm-Hilfsfeld (Browsercheck-Hinweise, eigenes Ticket); axe „color-contrast (ungeprüft)“.
- Entfernen-/Hinzufügen-Dialog, Übernahme einer zweiten Terminal-Sitzung.

## Akzeptanzkriterien
1. Test: Klick auf „Anhalten“/„Starten“/„Sichern“ ohne Rückfrage bei offener Antwort → der Knopf enthält den Text von `auth.security.checking`, alle Knöpfe der Zeile `aria-disabled="true"`, keiner hat `opacity-38`; zweiter Klick sendet nichts; nach der Antwort normale Beschriftung.
2. Test: Sichern eines SQLite-Moduls mit Rückfrage, Antwort `409 busy` → Dialog geschlossen, Text von `modules.errors.busy` steht im `data-action-error` der Karte dieses Moduls, `document.activeElement` ist dessen Knopf „Sichern“; im Dialog gibt es kein `data-action-error` mehr.
3. Test: „Alle Module sichern“ mit Fehler → Meldung unter diesem Knopf, nicht in einer Karte. Ein neuer Klick leert die alte Meldung.
4. Test: Abbruch der Passkey-Bestätigung im Dialog → Dialog bleibt offen, keine Fehlermeldung.
5. Test Terminal: Problem `busy` erscheint nur im Dialog; `expired` schließt den Dialog, „abgelaufen“ steht genau einmal im Dokument (nur in `data-terminal-confirm-outcome`, das `role="status"` hat und beim Füllen nicht in einem `[inert]`-Vorfahren liegt); zweimal nacheinander „Ablehnen“ → Region ist beim Öffnen der zweiten Anfrage leer und danach wieder gefüllt.
6. `docs/hilfe/{de,en}/module.md`: Abschnitt `starten-anhalten` enthält eine Liste mit mindestens vier Punkten; `go test ./docs/hilfe` grün (≤ 60 Zeilen, Links gültig); alle bisherigen Fakten (SQLite bis etwa eine Minute, PostgreSQL, Überspringen, `vos-supervisor start <id>`, `backup#jetzt-sichern`, `backup#schluessel`) stehen weiter drin; de und en inhaltsgleich.
7. `grep -rnE "setTimeout\((r|resolve), [0-9]{3,}" web/*/src` findet in Tests nichts mehr (oder jeder Rest ist im Bericht begründet); die geänderten Tests prüfen weiterhin dasselbe, Gegenprobe wie in sammeljob-3-355e im Bericht.
8. `./scripts/browsercheck --core --flow core/module-aktionen` und `--flow core/terminal` mit Exit 0 (360 px/Desktop, hell/dunkel, axe, CSP, Konsole); jeder neue Dialogzustand hat ein `vos.check`.
9. `./scripts/check` grün (inkl. `pnpm test`, `pnpm typecheck`, i18ncheck).

## Sicherheit & Datenschutz
Keine neuen Rechte, Endpunkte oder Daten. Fehlertexte bleiben die bestehenden übersetzten Codes, ohne Server-Rohtexte oder Personendaten. Sperrlogik (Auftrag läuft, Update) und Passkey-Bestätigung bleiben serverseitig maßgeblich; die Oberfläche sperrt nur zusätzlich. Testdaten in Abläufen ohne echte Personen.

## Bedienung
Kein Assistent. Texte über i18n (de + en), Material-3-Tokens, keine festen Farben; `<Checking />` mit `motion-safe`. Bei 360 px darf der Knopf mit `<Checking />` umbrechen (`wrapButtonClass`), die Zeile springt nicht über die Karte hinaus. Fehler unter der Knopfzeile in `text-error`, assertive; Fokus nach geschlossenem Dialog auf dem auslösenden Knopf.

## Vorbild
Home Assistant: Fehler einer Aktion erscheinen an der auslösenden Karte, nicht im bereits geschlossenen Dialog; Knöpfe zeigen während der Anfrage einen Ladezustand.

## Später
- `HelpLink` mit 48-px-Tippfläche; Skip-Link-Zielgröße im Terminal.
- Einheitlicher Fehlerort auch für Entfernen/Hinzufügen prüfen, sobald diese ohne Eingabe auskommen.
