## Runde 1
Status: OK
Commits: b64cbb11 finanzen: audit page UI with drafts, signatures and help
Geändert:
- `web/finanzen/src/pages/audit.tsx` (neu) – Seite `/audit?year=`: Jahreswähler, Meldung/Ablehnung in `AuditPage` oberhalb des `key={year}`-Teils, 8 Tatsachen-Abschnitte als `<details>` mit Zahl in der `h3`, Befangenheits-Hinweis, Hinweis für offenes Jahr, Formular „Prüfentwurf anlegen“, Entwurfskarte (Unterschriften, Stichprobe mit Links ins Kassenbuch, Sperre bei geändertem Snapshot), Vermerkkarte, Dialoge (alle `ConfirmDialog` mit `hold`), Druck über `openPrintout`; async/await mit Sende-Sperre wie `closing.tsx`.
- `app.tsx` – Route `/audit` hinter `NotForSubCash`; `lib/nav.ts` – „Übersicht“ auch aktiv auf `/audit`; `lib/rights.ts`, `types.ts` – `RIGHT_AUDIT`, `audit`-Recht, Typen der Prüfseite.
- `api/hooks.ts` (`useAudit`, `gcTime: 0`, `staleTime: 0`), `lib/api.ts` (6 Aufrufe der Prüfung) – keine neue Route am Server, nur die vorhandenen.
- `lib/errors.ts` – Kontext `audit` für `invalid`, `year_open`, `audited`, `restore_unconfirmed` (die Basistexte gehören dem Jahresabschluss bzw. dem Buchen und bleiben).
- `pages/overview.tsx` – Link „Kassenprüfung {year}“ nur mit `audit`; `pages/closing.tsx` – Abschnitt „Kassenprüfung“ mit „Zur Kassenprüfung“ bei abgeschlossenem Jahr, nur mit `audit`.
- `locales/de.json`, `en.json` – Block `audit`, `overview.audit`, `closing.audit`, geschärfte Fehlertexte.
- Tests: `audit.test.tsx` (neu, 69 Tests zu AK 1–10), `test/fake-server.ts` (Prüf-Routen inkl. Druck, Befangenheit, Snapshot, Vermerk sperrt Wiederöffnen), `i18n.test.tsx` (Aktionen/Ergebnisse/Entlastung/Rechte übersetzt, R13-g-Sätze, Hilfeabschnitte), `sub-cash.test.tsx` (`/audit`).
- `web/e2e/flows/finanzen/pruefung.spec.ts` (neu) – Browserablauf nur lesend.
- `docs/hilfe/{de,en}/finanzen-pruefung.md` (neu, 6 Abschnitte), `hilfe_test.go` (beide Listen), `finanzen-abschluss.md` `#nachweis` verweist auf die neue Seite (im selben Absatz, Seite bleibt bei 60 Zeilen).
- `docs/finanzen-verfahren.md` – Absatz „Oberfläche“ in Abschnitt 13, Zeile im Änderungsverzeichnis; `modules/finanzen/README.md` – `/audit` und Satz bei `/closing`; `modules/finanzen/module.json` – 2026.11.24.
Prüfungen: ./scripts/check – grün (`# skipped 0`, „all checks passed“); ./scripts/browsercheck --module finanzen – grün, 48/48 (alle vier Projekte, auch `finanzen/pruefung`), zweimal gelaufen.
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- **Keine Server-Änderung.** `me.today` der Spec ist das `today` aus `GET /api/me` (die Prüfseite hat kein eigenes `today`). Der früheste Prüfungstag ist der Tag des letzten Abschlusses in Europe/Berlin (`berlinDay`), wie der Server rechnet.
- **Zahl in der Überschrift:** Abschluss = Zahl der Abschlüsse (1 + Wiederabschlüsse, 0 ohne), Kette = Zahl der Lücken (Kettenbruch und geänderte Zählungen stehen zusätzlich als „Achtung: …“), sonst `count` der Liste.
- **Befangenheit:** Der Hinweis steht einmal oben (mit Hilfe-Link `#befangen`). An Stelle des Formulars bzw. der Knöpfe steht je ein kurzer Satz, wer das stattdessen tut; „Entwurf drucken“ bleibt.
- **Neulade-Codes** schließen den Dialog, die Ablehnung steht in `AuditPage` (überlebt das Neuzeichnen, getestet mit verworfenem Entwurf → Formular erscheint, Text bleibt). Andere Fehler bleiben im Dialog.
- **Datenschutz:** Name und Feststellungen nur im React-State, Feld mit `autocomplete="off"`, Query `gcTime: 0`; Tests prüfen, dass nichts in `localStorage`/`sessionStorage` landet. Kein `console.*`.
- **Browserablauf und gemeinsame Datenbank:** Anna bucht eine Einnahme „Spenden“ `3{slot},00 €` auf K1 (Girokonto) – wie `uebersicht.spec.ts` es mit `4{slot},00 €` tut. Kein anderer finanzen-Ablauf prüft feste Summen auf K1, feste Belegnummern (nur Muster) oder Zahlen der Jahresübersicht; die Barkassen (Zählen, Teilkasse) bleiben unberührt. Browsercheck aller Abläufe grün.
- `<h3>` liegt im `<summary>`; axe meldet dazu nichts.

### Wortlaute des Mensch-Prüfpunkts (de, endgültig)
- **Befangenheit** (`audit.conflict.text`): „Du kannst {year} nicht prüfen, weil du in diesem Jahr selbst an der Kasse mitgearbeitet hast – etwa gebucht, gezählt, Konten oder Anfangsbestände geändert oder das Jahr abgeschlossen. Wer die Bücher führt, prüft sie nicht selbst. Lesen und drucken kannst du alles. Prüfen muss eine andere Person mit dem Recht „Kasse prüfen“.“
  - statt des Formulars: „Einen Prüfentwurf legt eine andere Person mit dem Recht „Kasse prüfen“ an.“
  - statt der Knöpfe am Entwurf: „Unterschreiben und Verwerfen kann nur eine andere Person mit dem Recht „Kasse prüfen“.“
- **Dialog „Prüfentwurf anlegen“:** Titel „Prüfentwurf {year} anlegen?“; Text „Die Stichprobe wird jetzt zufällig gezogen.“; Punkte „Ergebnis und Text lassen sich danach nur ändern, indem ihr den Entwurf verwerft und neu anlegt – dann mit einer neuen Stichprobe.“ und „Verworfene Entwürfe bleiben im Prüfprotokoll.“; Knopf „Anlegen und Stichprobe ziehen“. Meldung danach: „Der Prüfentwurf ist angelegt. Prüft jetzt die Belege der Stichprobe und unterschreibt dann.“
- **Unterschreiben-Dialog:** Titel „Prüfentwurf {year} unterschreiben?“; Text „Mit deiner Unterschrift bestätigst du Ergebnis, Feststellungen und Empfehlung dieses Entwurfs.“; Punkte:
  - „Die Unterschrift lässt sich nicht zurücknehmen.“
  - nicht letzte Unterschrift: „Danach fehlt noch {n} Unterschrift; erst dann ist der Prüfvermerk eingetragen.“ / „Danach fehlen noch {n} Unterschriften; erst dann ist der Prüfvermerk eingetragen.“
  - **Variante letzte Unterschrift:** „Es ist die letzte fehlende Unterschrift: Danach ist der Prüfvermerk eingetragen. {year} lässt sich dann nicht mehr wiederöffnen, und der Kassenbericht trägt den Prüfhinweis.“
  - „Die Unterschrift hier ersetzt keine handschriftliche, wenn eure Satzung eine verlangt.“
  - mit `held_rights`: „Der Bericht nennt, dass du außerdem diese Rechte hast: {Rechte}.“ (Rechte als „Buchen“, „Abschließen“, „Bestätigen“, „Einrichten“)
  - Feld „Dein Name, wie er im Prüfbericht stehen soll“; Knopf „Verbindlich unterschreiben“. Meldungen: „Du hast unterschrieben.“ bzw. „Du hast unterschrieben. Der Prüfvermerk {year} ist eingetragen.“
- **Namenshinweis Feststellungen:** „Nenne Personen nur, wenn es für die Feststellung nötig ist. Der Text steht im Prüfbericht und wird bis 31.12.{year+10} aufbewahrt.“
- **Namenshinweis am Namensfeld:** „So steht dein Name im Prüfbericht; er wird bis 31.12.{year+10} aufbewahrt.“
- **Verwerfen-Dialog:** Titel „Prüfentwurf {year} verwerfen?“; Text „Der Entwurf gilt dann nicht mehr.“; Punkte „Seine Unterschriften bleiben gespeichert.“ und „Danach könnt ihr einen neuen Entwurf anlegen, mit einer neuen Stichprobe.“; Knopf „Entwurf verwerfen“. Meldung danach: „Der Prüfentwurf ist verworfen. Ihr könnt einen neuen anlegen.“

## Runde 2
Status: FERTIG
Commits: 71994314 finanzen: audit page review fixes (F4c-ii r2)
Geändert:
- `web/finanzen/src/pages/audit.tsx` – Abschnitte mit `ChevronDown` (`aria-hidden`, dreht über `group-open:rotate-180`, ohne Bewegung bei `motion-reduce`), Browser-Marker aus, Trennlinie `border-t` über dem Inhalt; `warn` je Abschnitt: „– Achtung“ in der Überschrift (Text, dazu Symbol und `text-error`), ohne „(0)“, anfangs offen; Einzeiler je Abschnitt für Fachwörter; nummerierte Ablaufschritte (`Steps`) nach dem Einleitungssatz; Befangenheit im offenen Jahr einzeilig unter dem Hinweis zum offenen Jahr, sonst gekürzt nach den Schritten; `MAX_LIST = 1000` (store.MaxAuditList); `auditor_is_bookkeeper` lädt zusätzlich neu (Text im Dialog und oben); Datumsfeld `w-full max-w-56`.
- `locales/de.json`, `en.json` – `audit.steps.*`, `conflict.text` neu (Grund zuerst), `conflict.short`, `facts.headingWarn(Count)`, `facts.*Explain`, `facts.truncated` mit Gesamtzahl und nächstem Schritt, `afterRestore` erklärt Wiederherstellung, `create.explain`/`done`, `sample.explain` mit Fund, `discard.signatures`/`again`.
- `docs/hilfe/{de,en}/finanzen-pruefung.md` – Ablauf nummeriert am Anfang; Widerspruch in `#entwurf` entfernt („Stichprobe gibt es erst nach dem Anlegen“); Absatz „Was tun bei einem Fund?“ in `#stichprobe`; Achtung in der Überschrift; Wiederherstellung erklärt; Unterschriften nach dem Verwerfen klar (54 Zeilen, Grenze 60).
- `docs/finanzen-verfahren.md` – Absatz „Oberfläche“ um Schritte und Achtung in der Überschrift ergänzt.
- `audit.test.tsx` – Chevron und zu ohne Warnung (Tabelle), Achtung-Überschriften + offen (Kopf, Kette, nur Zählungen, nur Kettenbruch), Schritte in Reihenfolge, Befangenheit einzeilig im offenen Jahr und nach den Schritten, `auditor_is_bookkeeper` beim Unterschreiben (Dialog bleibt mit Text und Namen, Seite neu geladen, Knopf weg) und beim Anlegen (Formular weg, Text oben), Wortlaut-Test aktualisiert.
- `web/e2e/flows/finanzen/pruefung.spec.ts` – kurzer Befangenheitstext, Schritte, Chevron je Abschnitt.
Prüfungen: ./scripts/check – grün (`# skipped 0`, „all checks passed“); vitest finanzen 690/690; ./scripts/browsercheck --module finanzen – grün, 48/48 (alle vier Projekte).
Review-Punkte:
- UI 1 (mittel, Pfeil/Zustand) – behoben; UI 3 (Trennlinie) – behoben; UI 4 (`w-full max-w-56`) – behoben; UI 2 – wie empfohlen gelassen (axe grün); UI 5 – positiv, nichts zu tun.
- UX 1 (Ablauf) – behoben: Schritte oben auf der Seite und am Anfang der Hilfe, `create.explain` sagt, dass die Stichprobe erst beim Anlegen entsteht und wie man das Ergebnis vorher wählt.
- UX 2 (Fund) – behoben in `sample.explain` und Hilfe. Am Server geprüft (Abschnitt 13): Unterschreiben bindet, Verwerfen + neuer Entwurf zieht neue Stichprobe, Fehler werden im offenen Jahr korrigiert, Wiederöffnen vor dem Vermerk verwirft den offenen Entwurf – genau so beschrieben.
- UX 3 (Verwerfen) – behoben. Am Server geprüft: Unterschriften hängen am Entwurf (`audit_signatures.audit_draft_id`), bleiben beim verworfenen Entwurf; ein neuer Entwurf hat keine. Text sagt deshalb „bleiben beim verworfenen Entwurf gespeichert“ (nicht „im Prüfprotokoll“: dort stehen nur Ereignisse ohne Namen).
- UX 4 (Warnung in der Überschrift) – behoben für Kettenbruch, geänderte Zählungen, Kettenkopf; Lücken ohne Wiederherstellung lösen bewusst kein „Achtung“ aus (sie stehen schon als Zahl > 0 in der Überschrift und als Warnung im Inhalt).
- UX 5 (Befangenheit) – behoben: offenes Jahr einzeilig, sonst zwei Sätze nach den Schritten, Grund zuerst; Aufzählung der Tätigkeiten steht in der Hilfe `#befangen`.
- UX 6 (Fachwörter) – behoben (Einzeiler je Abschnitt, Wiederherstellung erklärt). UX 10 (1000er-Grenze) – behoben. UX 9 (Name vorbelegen) – bewusst nicht (Spec). UX 8 (`hold`) – bewusst nicht abgeschwächt (Auftrag).
- Code 1 (`auditor_is_bookkeeper` neu laden) – behoben; Code 2 (`MAX_LIST`) – behoben.
Nicht erledigt (niedrig):
- UX 7: Hinweis auf der Startseite der Kasse für Prüfer (Auffindbarkeit) – eigene Oberflächenentscheidung, nicht klein.
- Code 3: zusätzlicher Test `facts_changed`/`draft_open` beim Anlegen – nicht übernommen, die Neulade-Logik ist für beide Wege dieselbe (`useSteps.run`) und über den Unterschreiben-Weg getestet.
- Code 4: Abhängigkeit des Prüfungstags von `me` beim Einhängen – kein Handlungsbedarf (Reviewer), unverändert.
Hinweise für Reviewer:
- Keine Server- oder Regeländerung; R13 unverändert, die Stichprobe entsteht weiter beim Anlegen.
- `auditor_is_bookkeeper` zeigt den Text im Dialog und zusätzlich oben (`Refusal`), weil beim Anlegen das Formular nach dem Neuladen verschwindet und mit ihm der Dialog.
- `<details open>` wird nur beim ersten Zeichnen gesetzt; wer einen Warn-Abschnitt zuklappt, behält das bis zum Jahreswechsel.

### Wortlaute des Mensch-Prüfpunkts (de, wörtlich, Stand Runde 2)
- **Ablaufschritte** (Überschrift „So läuft die Prüfung“):
  1. „Zahlen und Abschnitte dieser Seite ansehen.“
  2. „Prüfentwurf anlegen – dabei zieht die Kasse die Stichprobe.“
  3. „Die Stichprobe gegen die Belege prüfen.“
  4. „Alle Prüfer unterschreiben.“
- **Befangenheit, abgeschlossenes Jahr** (`audit.conflict.text`): „Du hast {year} selbst an der Kasse mitgearbeitet, etwa gebucht oder gezählt – und wer die Bücher führt, prüft sie nicht selbst. Lesen und drucken kannst du alles; prüfen muss eine andere Person mit dem Recht „Kasse prüfen“.“ Dazu Link „Warum kann ich nicht prüfen?“.
  - statt des Formulars: „Einen Prüfentwurf legt eine andere Person mit dem Recht „Kasse prüfen“ an.“
  - statt der Knöpfe am Entwurf: „Unterschreiben und Verwerfen kann nur eine andere Person mit dem Recht „Kasse prüfen“.“
- **Befangenheit, offenes Jahr** (`audit.conflict.short`, einzeilig): „Du hast {year} selbst an der Kasse mitgearbeitet; prüfen wird dieses Jahr eine andere Person.“ Dazu Link „Warum kann ich nicht prüfen?“.
- **Erklärung über dem Formular** (`audit.create.explain`): „Ein Prüfentwurf hält euer Ergebnis fest. Die Stichprobe zieht die Kasse erst beim Anlegen. Wählt das Ergebnis nach dem, was ihr bis jetzt gesehen habt; fällt in der Stichprobe noch etwas auf, verwerft ihr den Entwurf und legt ihn mit Feststellungen neu an. Er gilt erst, wenn alle Prüfer unterschrieben haben.“
- **Dialog „Prüfentwurf anlegen“:** Titel „Prüfentwurf {year} anlegen?“; Text „Die Stichprobe wird jetzt zufällig gezogen.“; Punkte „Ergebnis und Text lassen sich danach nur ändern, indem ihr den Entwurf verwerft und neu anlegt – dann mit einer neuen Stichprobe.“ und „Verworfene Entwürfe bleiben im Prüfprotokoll.“; Knopf „Anlegen und Stichprobe ziehen“. Meldung danach: „Der Prüfentwurf ist angelegt. Prüft jetzt die Belege der Stichprobe; passt alles, unterschreibt ihn.“
- **Unterschreiben-Dialog:** Titel „Prüfentwurf {year} unterschreiben?“; Text „Mit deiner Unterschrift bestätigst du Ergebnis, Feststellungen und Empfehlung dieses Entwurfs.“; Punkte:
  - „Die Unterschrift lässt sich nicht zurücknehmen.“
  - nicht letzte Unterschrift: „Danach fehlt noch {n} Unterschrift; erst dann ist der Prüfvermerk eingetragen.“ / „Danach fehlen noch {n} Unterschriften; erst dann ist der Prüfvermerk eingetragen.“
  - **letzte Unterschrift:** „Es ist die letzte fehlende Unterschrift: Danach ist der Prüfvermerk eingetragen. {year} lässt sich dann nicht mehr wiederöffnen, und der Kassenbericht trägt den Prüfhinweis.“
  - „Die Unterschrift hier ersetzt keine handschriftliche, wenn eure Satzung eine verlangt.“
  - mit `held_rights`: „Der Bericht nennt, dass du außerdem diese Rechte hast: {Rechte}.“
  - Feld „Dein Name, wie er im Prüfbericht stehen soll“ (leer); Knopf „Verbindlich unterschreiben“. Meldungen: „Du hast unterschrieben.“ bzw. „Du hast unterschrieben. Der Prüfvermerk {year} ist eingetragen.“
- **Namenshinweis Feststellungen:** „Nenne Personen nur, wenn es für die Feststellung nötig ist. Der Text steht im Prüfbericht und wird bis 31.12.{year+10} aufbewahrt.“
- **Namenshinweis am Namensfeld:** „So steht dein Name im Prüfbericht; er wird bis 31.12.{year+10} aufbewahrt.“
- **Verwerfen-Dialog:** Titel „Prüfentwurf {year} verwerfen?“; Text „Der Entwurf gilt dann nicht mehr.“; Punkte „Bisherige Unterschriften gelten nicht für einen neuen Entwurf: Alle Prüfer unterschreiben ihn neu. Die alten bleiben beim verworfenen Entwurf gespeichert.“ und „Danach könnt ihr einen neuen Entwurf anlegen; die Kasse zieht dabei eine neue Stichprobe.“; Knopf „Entwurf verwerfen“. Meldung danach: „Der Prüfentwurf ist verworfen. Ihr könnt einen neuen anlegen.“
- **Fund in der Stichprobe** (`audit.sample.explain`): „Die Stichprobe sind zufällig gezogene Buchungen. Seht euch ihre Belege an und vergleicht sie mit dem Kassenbuch. Fällt etwas auf, unterschreibt nicht: Klärt es mit dem Kassenwart; bleibt eine Feststellung, verwerft den Entwurf und legt ihn mit der Feststellung neu an – dabei zieht die Kasse eine neue Stichprobe.“
