# Imkerei: Hilfeseite Wanderung/Jahresbilanz und Kleinkram aus W1, W4, W5

## Ziel
Die Wanderung und die Jahresbilanz aus W5 erklärt bisher nur die Oberfläche selbst, eine Seite in der Hilfe fehlt. Dazu kommen Reste aus den Reviews von W1 (Varroa), W4 (Königinnen) und W5: unnötige Klicks, Rückfragen statt Rückgängig, eine breite Tabelle am Handy und offene Kontrastfragen. Danach finden Imkerinnen die Erklärung in der Hilfe, tragen eine nötige Behandlung mit einem Klick ein und können die Jahresbilanz auch am Handy lesen.

## Umfang
- **Hilfeseite** `docs/hilfe/de/imkerei-wanderung.md` und `docs/hilfe/en/imkerei-wanderung.md` (Vorbild: `imkerei-varroa.md`). Titel de „Wanderung und Jahresbilanz“, en „Moving hives and annual summary“. Abschnitte mit festen IDs `{#umsetzen}`, `{#mehrere}`, `{#verlauf}`, `{#rueckgaengig}`, `{#jahresbilanz}`, `{#bienenjahr}`, `{#drucken}`, `{#rechte}`. Inhalt nach dem Stand von W5: Umsetzen am Volk mit Datum und Notiz, mehrere Völker gemeinsam von der Standseite aus, der Formular-Hinweis, nur der jüngste Umzug lässt sich rückgängig machen (Gründe für eine Ablehnung: neuerer Umzug, Stand gelöscht, offene Ernte), „anderer Stand“ für Helfer, die Ernte bleibt am alten Stand, die Jahresbilanz nur für die Halterin, Kalender- oder Bienenjahr (1.8.–31.7.), Stichtag, Winter-Stichtage 1.11./1.5., Druck und CSV.
  - `docs/hilfe/hilfe_test.go`: `want` in der Seitenliste um `{"imkerei-wanderung", "Moving hives and annual summary"}` ergänzen, `required["imkerei-wanderung"]` mit den IDs oben.
  - `web/app/src/lib/help.ts`: `HELP_PAGES` um `'imkerei-varroa'` und `'imkerei-wanderung'` ergänzen (alphabetisch). Die Varroa-Seite fehlte dort bisher.
- **W1, Link „Behandlung eintragen“** (`components/varroa-count.tsx`): Der Link gibt den Router-State `{ action: 'TREATMENT' }` mit. `InspectionCreateState` (`pages/inspection-form.tsx`) bekommt dafür das Feld `action?: 'TREATMENT'`. `InspectionCreatePage` reicht es an `InspectionForm` weiter, dort öffnet sich beim ersten Anzeigen der Aktionsdialog mit vorgewählter Art „Behandlung“. `ActionDialog`/`defaults` in `components/action-form.tsx` bekommen dafür eine optionale Vorgabe der Art für neue Aktionen. Bricht man den Dialog ab, bleibt man in der leeren Durchsicht.
- **W1, `encodeURIComponent`**: Die Links auf `/hives/<id>/inspections/create` in `varroa-count.tsx` und `pages/hive-detail.tsx` (2×) kodieren die ID, wie `queue.tsx` es tut. Neue Links dieses Jobs ebenso.
- **W1, Kontrast der Achsentexte** (`components/line-chart.tsx`): axe kann SVG-Text nicht messen. Ein neuer vitest in `web/imkerei` berechnet deshalb mit dem Theme-Generator aus `@vereinos/ui` (`theme.ts`, nur lesen) für die Vorgabe-Farbe und eine zweite Farbe, jeweils hell und dunkel, den Kontrast der Achsentext-Rolle gegen `surface` und gegen die Fläche, auf der das Diagramm steht. Verlangt sind mindestens 4,5:1. Wird das nicht erreicht, wechseln die Achsentexte auf `fill-on-surface`.
- **W4, Entfernen** (`components/queen.tsx`): Der Knopf „Entfernen“ wird destruktiv abgesetzt, mit `variant="ghost"` und den Klassen `text-error hover:bg-error/8`, nur mit Tokens. Er steht als letzter Knopf in der Reihe. Die Rückfrage im Dialog bleibt.
- **W4, Fake-Server** (`web/imkerei/src/test/fake-server.ts`, `undoSplit`): Ein 409 nennt auch `varroaCounts` und `queens`, wenn die Tochter Varroa-Zählungen bzw. eine Königin hat, wie der Go-Server. Ein vitest in `split.test.tsx` zeigt die beiden Gründe in der Meldung.
- **W4, Kontrast Weiß/Gelb**: Die Tokens in `web/ui` bleiben, denn eine Änderung würde Chat neu bauen. Ein vitest sichert den Zustand ab: Jeder Farbpunkt ist `aria-hidden`, trägt `border-outline`, und der Farbname steht als Text daneben. Eine Kommentarzeile an der Punkt-Komponente verweist darauf.
- **W5, Rückgängig ohne Rückfrage** (`components/hive-moves.tsx`, `MoveUndo`): Ein Klick auf „Rückgängig“ führt den Umzug sofort zurück, ohne `ConfirmDialog`. Bei Erfolg kommt eine Statusmeldung (`role="status"`) „Umzug rückgängig gemacht. <Volk> steht wieder auf <Stand>.“. Bei einem Fehler steht die bisherige Meldung je Grund (`move.undo.conflict.*`) mit Ernte-Link als `role="alert"` unter dem Eintrag. Solange es läuft, ist der Knopf `busy`/deaktiviert.
- **W5, Karten statt Tabelle** (`pages/year-report.tsx`): Unter dem Breakpoint `md` zeigt die Je-Volk-Tabelle je Volk eine Karte mit `<dl>` (dieselben Werte und Begriffe wie die Spalten). Ab `md` bleibt die Tabelle. Das geschieht nur über CSS (`md:hidden` bzw. `hidden md:block`), ohne JS-Medienabfrage. Die Summen-Tabelle bleibt unverändert.
- **W5, Link „Umsetzen“ im Formular-Hinweis** (`pages/hive-form.tsx`): `move.formHint` bekommt einen Link „Umsetzen“ auf `/hives/<id>` mit State `{ move: true }`. `HiveDetailState` erhält `move?: boolean`, und `hive-detail.tsx` öffnet dann den Dialog „Umsetzen“, sofern die Person bearbeiten darf.
- **Texte**: neue und geänderte Schlüssel in `web/imkerei/src/locales/de.json` und `en.json`, also `move.undo.done` und der Linktext im Formular-Hinweis. Nicht mehr genutzte Schlüssel des Undo-Dialogs (`move.undo.title`, `move.undo.text`) fallen weg.
- **Version**: `modules/imkerei/module.json` steigt auf `2026.11.19`, der Eintrag `imkerei` fällt aus `packaging/module-images.json` heraus. Der Chat-Pin bleibt, denn `web/ui` wird nicht geändert. `modules/imkerei/README.md` bekommt einen Verweis auf die Hilfeseite.

### Annahmen
- „Destruktiv absetzen“ heißt hier Fehlerfarbe als Text und keine gefüllte Fläche. Die gefüllte `destructive`-Variante bleibt der Bestätigung im Dialog vorbehalten.
- Rückgängig braucht keine eigene Rückfrage, denn der Umzug lässt sich jederzeit neu setzen und der Verlauf geht nicht verloren.
- Die Oberfläche der Imkerei verlinkt die neue Hilfeseite in diesem Job noch nicht (siehe „Später“).

## Nicht im Umfang
- Keine Migration, keine Änderung an Go-Code oder API der Imkerei. Ausnahme ist die Version in `module.json`.
- Keine Änderungen in `web/ui` (Tokens, Button-Varianten).
- Rückgängig statt Rückfrage beim Entfernen der Königin.

## Akzeptanzkriterien
1. `go test ./docs/hilfe/` ist grün. Die Seite `imkerei-wanderung` steht in der Liste (de/en), hat alle `required`-IDs, und die Übersetzungsprüfung findet dieselben IDs in derselben Reihenfolge.
2. Der vitest zum Link „Behandlung eintragen“ prüft: Ein Klick öffnet die neue Durchsicht mit offenem Aktionsdialog und gewählter Art „Behandlung“. Ohne den State öffnet sich kein Dialog.
3. Ein vitest mit der Hive-ID `a/b c` prüft, dass alle drei Links auf `inspections/create` kodiert sind (`a%2Fb%20c`).
4. Der Kontrast-Test der Achsentexte ist grün (≥ 4,5:1, hell und dunkel, zwei Farben).
5. vitest Königin: „Entfernen“ hat die Fehlerfarbe und öffnet weiter die Rückfrage. Der Test zu den Farbpunkten (aria-hidden, Rahmen, Farbname als Text) ist grün.
6. vitest Ableger: Hat die Tochter eine Varroa-Zählung und eine Königin, nennt die 409-Meldung beim Rückgängigmachen beide Gründe.
7. vitest Umzug: Ein Klick auf „Rückgängig“ schickt das DELETE ohne Dialog, das Volk steht wieder am alten Stand, die Statusmeldung erscheint. Ein 409 `notLatest` zeigt die Meldung je Grund.
8. vitest Jahresbilanz: Je Volk gibt es Karte und Tabelle im DOM, die Karte hat alle Werte des Volks. `./scripts/browsercheck --flow` für die Jahresbilanz zeigt bei 360 px kein horizontales Scrollen und keinen axe-Befund.
9. vitest Volksformular: Der Link „Umsetzen“ führt auf die Volksseite mit offenem Dialog „Umsetzen“. Wer nur ansehen darf, bekommt keinen Dialog.
10. Alle neuen Texte stehen in de und en (`i18n.test.tsx` grün). Es gibt keine festen Farben (`no-fixed-colors.test.ts` grün).
11. Die Version ist `2026.11.19`. `go test ./packaging/` ist grün (Pins, Epoch-Test), der Chat-Pin ist unverändert. `git diff main -- web/ui` ist leer.
12. `./scripts/check` ist grün. `./scripts/browsercheck` für die Abläufe varroa, Volk und Jahresbilanz ist grün (360 px/Desktop, hell/dunkel).

## Sicherheit & Datenschutz
- Es gibt keine neuen Daten, Endpunkte oder Rechte. Rückgängig und Umsetzen laufen über die bestehenden Server-Prüfungen (Rolle Editor, `sameOwner`, 409). Die Oberfläche blendet nur Knöpfe aus.
- Die Hilfeseite enthält keine personenbezogenen Beispiele (keine echten Standnamen oder Adressen) und erklärt die Regel „anderer Stand“ für Helfer.
- Router-State (`action`, `move`) ist kein Sicherheitsmerkmal. Ein unbekannter Wert wird ignoriert.
- Die ID-Kodierung verhindert Pfadmanipulation durch ungewöhnliche IDs in Links.

## Bedienung
- Hier entsteht kein Assistent. Der Aktionsdialog behält „Abbrechen“, der Dialog „Umsetzen“ ebenso.
- Rückgängig gibt Rückmeldung als Statustext statt über eine Rückfrage. Der Fokus bleibt im Verlauf.
- Karten am Handy haben dieselben Begriffe wie die Tabellenköpfe, Zahlen werden über die Locale formatiert.
- Alle Texte laufen über i18n (de + en).

## Vorbild
Die Hilfeseite folgt Aufbau und Ton von `docs/hilfe/*/imkerei-varroa.md`. Die Karten am Handy folgen dem Material-3-Muster „Liste statt Datentabelle auf kompakten Breiten“.

## Später
- Link aus der Imkerei-Oberfläche (Jahresbilanz, Varroa) auf die Hilfeseiten.
- Rückgängig statt Rückfrage beim Entfernen der Königin.
- Tokens Weiß/Gelb in `web/ui` überarbeiten, zusammen mit dem nächsten Chat-Release.
