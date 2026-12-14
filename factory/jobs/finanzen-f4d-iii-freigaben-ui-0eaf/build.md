## Runde 1
Status: FERTIG
Commits: 28e1f45a finanzen: approvals UI for four eyes (F4d-iii) · afd2b65c finanzen: own element for the state word, unique link in the flow · 6a588709 e2e: switch four eyes off through the card, default role as null · e0e525f4 finanzen: name the document number in the confirm dialog
Geändert:
- `modules/finanzen/internal/api/ui.go`: `GET /api/me` liefert `four_eyes` (aus `settings`, rein lesend). Die einzige Backend-Änderung.
- `modules/finanzen/internal/api/ui_test.go`, `approvals_test.go`: `TestMe` erwartet 5 Felder mit `four_eyes:false`; der neue `TestMeFourEyes` prüft für Kasse und reine Teilkasse aus/an/aus, die Teilkasse bekommt auf `GET /api/settings` 403.
- `web/finanzen/src/components/four-eyes-card.tsx` (neu), `pages/settings.tsx`: Karte „Vier-Augen-Prinzip“ unter den Einstellungen mit Zustand, Erklärung, immer sichtbarem Warnhinweis und Ein-/Ausschalten mit Rückfrage; danach Meldung, Fokus zurück auf den Knopf.
- `components/reverse-dialog.tsx`, `lib/api.ts`, `types.ts`: Hinweis und „Storno beantragen“ bei `four_eyes`; `api.reverse` liefert `{entries}` oder `{approval}`; neue Aufrufe `entry`, `approvals`, `confirmApproval` (sendet `payload_sha256`) und `cancelApproval`; Typen `Approval`, `ReverseResult`, `four_eyes` in `Me`, `Settings` und `SettingsInput`.
- `pages/ledger.tsx`, `components/entry-list.tsx`: Hinweisleiste „N Freigaben warten“ (nur bei N > 0 und mit Recht), Kennzeichen „Storno wartet auf Freigabe“ und „Zur Freigabe“ statt „Stornieren“ (beide Hälften einer Umbuchung über `transfer_pair_id`); Meldung nach einem 202 mit Link.
- `pages/approvals.tsx` (neu), `app.tsx`, `lib/nav.ts`: Seite `/approvals` (unter `also` von „Kassenbuch“) mit den Abschnitten „Offen“ und „Erledigt“ (je 20, „Mehr anzeigen“), Karten mit der Buchung aus `GET /api/entries/{id}` und Zurückziehen/Bestätigen/Ablehnen; nach 403/404/409 neu laden und den Grund nennen.
- `lib/rights.ts`: `approvals` (buchen/bestätigen oder Teilkasse) und `decide` (buchen/bestätigen).
- `lib/errors.ts`, `locales/{de,en}.json`: neue Codes `approval_pending`, `approval_closed`, `payload_mismatch`; Kontext `approval` mit eigenen Texten für `same_person`, `expired`, `not_found`, `invalid`, `year_closed`, `year_not_open`, `day_counted`, `cash_negative`, `restore_unconfirmed`, `already_reversed`, `is_reversal`, `carry_correction`; alle neuen Texte in de und en.
- `api/hooks.ts`: `useApprovals`, `usePendingApprovals`, `useEntry`, alle mit `gcTime: 0`.
- `test/fake-server.ts`: Freigaben-Routen, `GET /api/entries/{id}`, Storno mit Vier-Augen (202), `four_eyes` in `me` und den Einstellungen; der Storno-Code ist in `reverseRefused`/`reverseNow` aufgeteilt und prüft jetzt auch `year_closed`.
- `approvals.test.tsx` (neu, 42 Tests), `lib/rights.test.ts`: decken AK 2–9 ab, dazu Resttage über die Zeitzone Berlin und die Länge der Hilfe.
- `docs/hilfe/{de,en}/finanzen-freigaben.md` (neu, je 29 Zeilen), `finanzen-einrichten.md` (Abschnitt `#vier-augen`), `finanzen.md#storno` (Verweis), `hilfe_test.go`.
- `docs/finanzen-verfahren.md`: In Abschnitt 16 ersetzt ein neuer Absatz **Oberfläche (F4d-iii)** den Satz „kommt mit F4d-iii“; Zeile 2026.11.49 im Änderungsverzeichnis.
- `modules/finanzen/module.json`, `README.md`: Version 2026.11.49; Seiten `/approvals`, Kassenbuch und Einrichten beschrieben, `four_eyes` in `/api/me`.
- `web/e2e/flows/finanzen-vorjahr/freigaben.spec.ts` (neu), `years.ts` (Konstante `FOUR_EYES`), `uebertrag.spec.ts` (`reverseExpense` unter `withLock(FOUR_EYES)`), `docs/browserpruefung.md` (Absatz und Tabellenzeile).
Prüfungen:
- `./scripts/check` auf dem Endstand e0e525f4: grün („✓ all checks passed“, „# skipped 0“). Im ersten Lauf vor dem Commit scheiterte einmal `core/internal/supervisor TestAgentEnds/second_init`. Das hat mit diesem Job nichts zu tun und lief beim Wiederholen grün.
- `./scripts/browsercheck --module finanzen` auf e0e525f4: Exit 0, 92/92 grün, 183 Tests bestanden. Beide Durchgänge grün, Vorjahr mit `freigaben` und `uebertrag` in allen 4 Projekten. Ordner `.cache/browsercheck/20261130T122802Z`.
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- **Abweichung „Body enthält nur `four_eyes`“:** Ohne Backend-Änderung geht das nicht. `PUT /api/settings` verlangt `small_business` (sonst 400), und ein fehlendes `notify_role` setzt der Server auf die Vorgabe zurück (`notify_role = ?` mit NULL). Die Karte schickt deshalb `small_business` und `notify_role` so mit, wie sie geladen wurden (die Vorgabe `vorstand` als `null`, wie das Einstellungsformular). Geändert wird nur `four_eyes`, und die Tests prüfen, dass `notify_role` erhalten bleibt. Wenn der Body wirklich nur `four_eyes` enthalten soll, braucht `SettingsInput.Validate` ein optionales `small_business` – das wäre ein eigener kleiner Backend-Job.
- Bestätigen sendet `payload_sha256` aus genau dem Objekt, das der Dialog anzeigt (`decision.approval`). Der Knopf bleibt aus, bis die Buchung geladen ist. Nach jedem 403/404/409 schließt der Dialog, die Liste lädt neu und der Text steht als Alarm auf der Seite. Andere Fehler (Netz, 500) bleiben im Dialog.
- Das Kassenbuch lädt eine fehlende Freigabe-Buchung nur, wenn in der Liste eine Umbuchung steht. Die genannte Buchung steht sonst direkt in der Liste, und die andere Hälfte findet die Seite über `transfer_pair_id`.
- Text: Ich habe „jedes Storno“ / „dieses Storno“ statt „jeder Storno“ / „diesen Storno“ aus der Spec geschrieben, passend zu den übrigen Texten der Kasse („das Storno“).
- Im Bestätigen-Dialog steht die Belegnummer zusätzlich als Zeile „Beleg“.
- Der Browserablauf bucht auf K1 im laufenden Jahr. Anna schaltet am Ende über die Karte aus, `finally` schaltet sicherheitshalber per API aus (Vorgabe-Rolle als `null`; der erste Lauf scheiterte an `notify_role: "vorstand"` → 422 und ließ den Schalter an, daraus folgten Fehler in `uebertrag` und `abschluss` – behoben).
- Fotos (je mobile-hell, mobile-dunkel, desktop-hell, desktop-dunkel) unter `.cache/browsercheck/20261130T122802Z/vorjahr/screenshots/finanzen-vorjahr/freigaben/<projekt>/freigaben-mit-zweiter-person/`: 01 Karte Vier-Augen, 02 Storno-Dialog mit Hinweis, 03 Kassenbuch mit Kennzeichen, 04 Freigaben offen (eigener Antrag), 05 Bestätigen-Dialog, 06 Freigaben erledigt.
- Nicht gebaut, wie vereinbart: Benachrichtigung F4d-v. Die Backlog-Zeile aus „Später“ steht nicht in `factory/backlog.md`, weil der Hauptcheckout nicht angefasst wird; der Orchestrator sollte sie eintragen.

## Runde 2
Status: FERTIG
Commits: b73e234d Merge branch 'main' into factory/finanzen-f4d-iii-freigaben-ui-0eaf · f111fcd4 finanzen: say the second person gets no message yet · 36962a61 e2e: name the plural form of ledger.waiting in the flow · 10e3de62 e2e: centre the withdraw button for its photo
Geändert:
- Merge mit main: `docs/browserpruefung.md` hat Git ohne Konflikt zusammengeführt (alle Änderungen von main – `networkidle`-Punkt, Absätze „API-Aufrufe aus der Seite“ und „Laufzeit vorher/nachher“, `report.md`-Zeile – und die Freigaben-Zeilen sind beide da). Einen echten Konflikt gab es in `docs/hilfe/hilfe_test.go`, in der Liste der Hilfeseiten: Ich habe die Liste von main (mit `beitraege-abrechnung`) genommen und `finanzen-freigaben` wieder eingefügt.
- `web/finanzen/src/locales/{de,en}.json`: Alle Stellen, an denen ein Antrag entsteht oder erklärt wird, sagen jetzt „Sag ihr Bescheid – sie bekommt noch keine Nachricht.“ (`reverse.requested`, `reverse.fourEyes`, `approvals.mineText`, `settings.fourEyes.text`). Auf der Karte steht „Vorerst gilt es nur für Stornos …“, im Warnkasten „Ein- und Ausschalten stehen im Prüfprotokoll“. Der Bestätigen-Text nennt die Gegenbuchung. `approval_closed` endet mit „du musst nichts weiter tun“, `not_found_approval` mit „Schau, was jetzt dasteht“. Den Hinweis im Storno-Dialog habe ich gekürzt, damit die Knopfleiste bei 360 px ganz zu sehen ist. Neue Schlüssel sind `approvals.{confirm,decline,withdraw}Label` und `approvals.counter`.
- `pages/approvals.tsx`: Die Knöpfe heißen jetzt `aria-label` „Bestätigen: Storno von <Beleg>“ (ebenso Ablehnen und Zurückziehen). Der Name beginnt mit dem sichtbaren Wort. Ist die Buchung nicht geladen, bleibt es beim sichtbaren Wort plus `aria-describedby`. Der Bestätigen-Dialog zeigt die Zeile „Gegenbuchung“ mit umgekehrtem Vorzeichen.
- `pages/ledger.tsx`: Solange die Meldung nach einem Antrag mit dem Link „Zu den Freigaben“ steht, ist die Zählleiste ausgeblendet. Es gibt dann nur eine Leiste mit diesem Link.
- `approvals.test.tsx`: Die Tests prüfen den neuen Satz in Dialog, Meldung und Karte, dass es nach dem Antrag genau einen Link „Zu den Freigaben“ gibt und die Zählleiste nach einem Kontowechsel zurückkommt, die zugänglichen Namen und die Zeile „Gegenbuchung“. Neu ist auch ein Test „reine Teilkasse im Kassenbuch lädt `/api/approvals` und sieht ihren eigenen wartenden Antrag“. Jetzt sind es 43 Tests.
- `docs/hilfe/{de,en}/finanzen-freigaben.md` und `finanzen-einrichten.md#vier-augen`: Dort steht jetzt, dass es vorerst nur für Stornos gilt und dass man der zweiten Person Bescheid sagen muss. Die Hilfe nennt die Gegenbuchung im Dialog, und das Zitat aus dem Dialog ist angepasst.
- `web/e2e/flows/finanzen-vorjahr/freigaben.spec.ts`: `entryOf` und `switchOff` laufen jetzt über `pageFetch` und prüfen den Status (`switchOff` aus zwei einzelnen Aufrufen). Die Knöpfe sucht der Ablauf über die neuen Namen. Er prüft, dass „Storno beantragen“ innerhalb des Dialogs liegt (Begrenzungsrahmen) und dass nach dem Antrag keine Zählleiste und genau ein Link „Zu den Freigaben“ da ist. Neue Fotos: 07 „Kassenbuch, 1 Freigabe wartet“ (nach Neuladen) und 08 „Freigaben, Zurückziehen beim eigenen Antrag“ (der Knopf wird mittig gescrollt, sonst läge er bei 360 px unter der unteren Navigation).
- `docs/browserpruefung.md`: Die Tabellenzeile `finanzen-vorjahr/freigaben` nennt jetzt die neuen Schritte, Fotos und `pageFetch`.
Prüfungen:
- `./scripts/check` auf 10e3de62: grün („✓ all checks passed“, „# fail 0“, „# skipped 0“).
- `./scripts/browsercheck --module finanzen` auf 10e3de62: Exit 0, 92/92 grün, 183 Tests bestanden. Abläufe dauerten 150 s, Vorjahr 110 s. Kein `networkidle`-Hinweis (nur „axe ungeprüft 50“). Der Bericht liegt in `.cache/browsercheck/20261130T125619Z`. Ein Lauf davor (20261130T125147Z) war ebenfalls grün, aber auf Foto 08 lag der Knopf unter der Navigation. Deshalb habe ich ihn nachgebessert.
- Fotos (je vier Projekte) unter `.cache/browsercheck/20261130T125619Z/vorjahr/screenshots/finanzen-vorjahr/freigaben/<projekt>/freigaben-mit-zweiter-person/`: 01 Karte mit „Vorerst nur für Stornos“ und Prüfprotokoll, 02 Storno-Dialog mit gekürztem Hinweis und ganz sichtbarem „Storno beantragen“, 03 Kassenbuch nach dem Antrag mit nur einer Leiste, 05 Bestätigen-Dialog mit „Gegenbuchung -41,00 €“, 07 Leiste „1 Freigabe wartet auf eine zweite Person.“, 08 Karte mit „Zurückziehen“.
Review-Punkte:
- UX 1 (mittel, Benachrichtigung): behoben. Der Satz steht in Meldung, Storno-Dialog, Karte „Von dir beantragt“, Einrichten-Karte und Hilfe (de/en).
- UX 2 (nur Stornos): behoben auf der Karte und in der Hilfe (`#vier-augen` und Freigaben).
- UX 3 (Prüfprotokoll im Warnkasten): behoben.
- UX 4 (`approval_closed`, `not_found_approval`): behoben, beide nennen jetzt einen nächsten Schritt.
- UX 5 (Gegenbuchung im Bestätigen-Dialog): behoben mit Text und eigener Zeile „Gegenbuchung“.
- UX 6 / UI 2 (Storno-Dialog bei 360 px): Ich habe den Hinweis gekürzt. Auf Foto 02 (alle Projekte) ist der Knopf jetzt ganz zu sehen, und der Ablauf prüft das. An `Modal` und `FormDialog` habe ich nichts geändert. Eine haftende Knopfleiste hätte alle Formulardialoge der Kasse verändert, und ohne `scroll-padding` könnte sie fokussierte Felder verdecken (WCAG 2.4.11).
- UX 7 (Menü): nichts zu tun. Laut Review genügt der Weg über die Leiste, sobald Befund 1 gelöst ist.
- UI 1 (zugängliche Namen mit Belegnummer): behoben.
- UI 3 (zwei Leisten mit „Zu den Freigaben“): behoben, die Zählleiste ist ausgeblendet, solange die Meldung mit dem Link steht.
- UI 4 (Hilfe-Link mit `-ms-3`): nicht geändert. Es ist das gleiche Muster wie auf den anderen Seiten der Kasse, und das Review stuft es als rein optisch ein.
- UI 5 (roter Knopf „Storno buchen“): nicht geändert. Das Review hält Rot wegen der Unumkehrbarkeit für vertretbar.
- Code 1 (Kassenbuch lädt mit `may.approvals`): Das weicht bewusst von der Spec ab, ich habe es so gelassen. Eine reine Teilkasse, die ein Storno beantragt hat, sähe sonst wieder „Stornieren“ statt „Storno wartet auf Freigabe / Zur Freigabe“ und bekäme beim zweiten Versuch nur `approval_pending`. Der Server liefert ihr nur Freigaben auf eigenen Konten (`inApprovalScope`). Sie lädt also nur, was sie sehen darf und für Kennzeichen und Leiste braucht. Die Seite „Freigaben“ ist ihr laut Spec ohnehin erlaubt. Der neue Test sichert das ab.
- Code 2 (`test.setTimeout(240_000)`): wie vom Review empfohlen behalten. Dieser Wert ist das Gesamtlimit des Tests (gleich wie `haushalt.spec.ts`), die Erwartungen selbst haben keine erhöhten Zeitlimits. Der Ablauf hat jetzt zwei Fotos mehr.
- Code 3 und Security 1 (Lost Update beim Schalter): Das Review sieht hier keinen Handlungsbedarf in diesem Job. Der Backend-Vorschlag (`small_business`/`notify_role` optional) gehört in den Backlog. Den Eintrag übernimmt der Orchestrator.
- Code 4 (flackernder `TestAgentEnds`): nicht in diesem Job, gehört in den Backlog. In beiden Läufen dieser Runde war er grün.
- Code 5 (Konflikte und `pageFetch`): erledigt, siehe Merge und Spec.
Hinweise für Reviewer:
- Die Zählleiste im Kassenbuch kommt zurück, sobald die Meldung verschwindet (Konto- oder Jahreswechsel, Neuladen). Das zeigen Test und Foto 07.
- Der Satz „Sag ihr Bescheid …“ kann mit F4d-v (Benachrichtigung) wieder entfallen. Er steht in `reverse.fourEyes`, `reverse.requested`, `approvals.mineText`, `settings.fourEyes.text` und in der Hilfe.
- Version bleibt finanzen 2026.11.49, kein Backend geändert.
