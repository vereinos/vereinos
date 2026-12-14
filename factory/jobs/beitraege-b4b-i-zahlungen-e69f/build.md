## Runde 1
Status: FERTIG
Commits:
- 8c734015 beitraege: charge history endpoint, today in /api/me, referrer policy
- a3d68b4d beitraege: item page with payments, cancellation, correction, credit

Geändert:
- `modules/beitraege/internal/store/history.go` (neu): `ChargeHistory` liest Posten, Zahlungen und Sperre eines Schlüssels in einer Transaktion und berechnet `item` daraus nach den Regeln von `OpenItems` (`itemOf`); eigene Typen ohne `created_by_sub`/`retain_until`; `Today()`.
- `modules/beitraege/internal/api/history.go` (neu): `GET /api/charge-history`, alle drei Parameter Pflicht (über `chargeFilter`), sonst `400 invalid`; Interface `historyStore`.
- `modules/beitraege/internal/api/server.go`: nur Routenzeile und eingebettetes `historyStore` im `Store`-Interface (zwei Zeilen).
- `modules/beitraege/internal/api/pages.go`: `/api/me` liefert `today`.
- `modules/beitraege/internal/webui/webui.go`: `Referrer-Policy: same-origin` auf jeder Antwort der Hülle.
- Tests: `api/history_test.go` (Verlauf mit Rev. 1, Storno, Rev. 2 und Zahlungen auf beiden, Vergleich mit `open-items`, alles storniert, gesperrt; Tabelle 400/404; Log ohne Pseudonym/Betrag/Zeitraum/Notiz; `today` mit Uhr kurz nach Mitternacht UTC+1), Rollen-Fall in `api_test.go`, `newEnv` nimmt optional `store.Options` (`env_test.go`), `TestMe` erwartet drei Felder, webui-Test prüft Referrer-Policy und `/item?member=…`.
- `web/beitraege/src/pages/item.tsx` (neu): Seite Posten mit Kopf, Hinweis bei gesperrtem Mitglied, Stand, Zeitleiste (Revisionen, Stornos, Ermäßigungskopie, Zahlungen), Aktionen am Handy volle Breite unten.
- `web/beitraege/src/components/action-dialog.tsx` (neu): Dialog Felder → Rückfrage(n) → Senden, genau einmal (Ref-Sperre), Fehlertext bleibt im Dialog, Hilfe-Link.
- `web/beitraege/src/components/booking-dialogs.tsx` (neu): Zahlung, Storno, Korrektur, Verrechnen, Erstatten; nach Erfolg oder 409/422 laden Verlauf und Sollliste neu.
- `web/beitraege/src/lib/limits.ts` + Tabellentest: Grenzen wie der Server (Go-`AddDate`-Verhalten am 29.02. nachgebildet).
- `lib/errors.ts`, `components/states.tsx` (`values` für Texte mit Grenzen), `lib/api.ts`, `api/hooks.ts`, `types.ts`, `app.tsx` (Route `/item`).
- `pages/charges.tsx`: Zeilen verlinken auf `/item`, Filter Mitglied (`member=`), „Stand“ = Offene Posten / Guthaben / Alle, Schnellknopf „Zahlung erfassen“ (nur `.verwalten`, Saldo > 0, Spalte „Aktionen“ in der Tabelle).
- `pages/charge-run.tsx`: Hinweis-Links mit `?period=`, `scrollIntoView` der neuen Vorschau nach `preview_changed`; Bestätigungstext nennt Storno/Korrektur (Locales).
- Locales de/en, `docs/hilfe/{de,en}/beitraege.md` (Abschnitte `#zahlungen`, `#storno`, `#guthaben`), Modul-README, `module.json` 2026.11.4.
- Vitest: `item.test.tsx` (AK 4–7), `charges.test.tsx` (AK 8), `charge-run.test.tsx` (AK 9), `sw.test.ts` (charge-history wird nicht gecacht), Fake-Server mit Posten/Zahlungen.
- Browserabläufe `web/e2e/flows/beitraege/zahlung.spec.ts`, `guthaben.spec.ts`, Hilfsfunktionen in `steps.ts`.

Prüfungen: `./scripts/check` – grün. `./scripts/browsercheck --module beitraege` – Exit 0, 28/28 grün (6 Abläufe beitraege + sdk/nav, 4 Projekte), Bericht `.worktrees/beitraege-b4b-i-zahlungen-e69f/.cache/browsercheck/20261123T121422Z/report.md`.

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- **Abweichung von der Spec:** Die Antwort von `/api/charge-history` ist `{item, held, charges}`. `held` ist zusätzlich nötig, weil die Seite sonst nicht wissen kann, dass ein Mitglied gesperrt ist (Hinweis „abgewickelt, aber nicht mehr korrigiert“); es gibt keinen anderen Lese-Endpunkt dafür. Kein neuer Personenbezug (nur ein Boolean zum Pseudonym der Anfrage).
- `item` wird nicht über `OpenItems` geholt, sondern in Go aus denselben Zeilen berechnet (`itemOf`), damit Posten und Saldo aus einer Transaktion stammen; der API-Test vergleicht beide Wege.
- `server.go`: außer der Routenzeile bettet das `Store`-Interface `historyStore` ein (eine Zeile oben), damit B2a möglichst wenig Konflikt hat.
- Browserabläufe isolieren ihre Daten: `zahlung` nimmt „Jugend“ mit Quartalssatz ab dem ersten Monat des eigenen Quartals 2026, `guthaben` „Tennis“ mit Monatssätzen in zwei eigenen Monaten 2027 (Sätze liegen immer auf dem Beginn des eigenen Zeitraums, darum ändert kein anderer Ablauf die Vorschau zwischen Vorschau und Lauf).
- Die Storno-/Korrektur-Knöpfe tragen `aria-label` „Revision n stornieren/korrigieren“, weil mehrere Posten im Verlauf stehen können.

## Runde 2
Status: FERTIG
Commits:
- dd0c0751 beitraege: keep booking dialogs open after a reload, clearer texts
- 981d784f e2e: check the credit page scrolled to the top

Geändert:
- `web/beitraege/src/pages/item.tsx`: Der `Dialog`-State hält Ziel-ID und Beträge beim Öffnen fest (`pay`: `chargeId`, `openCents`; `offset`/`refund`: `chargeId`, `creditCents`; `cancel`: `creditAfter`). Die Dialoge hängen nicht mehr am aktuellen Saldo. Bei Saldo 0 steht „Nichts offen …“ unter dem Stand, und der Storno-Dialog nennt das Guthaben, das danach bleibt.
- `web/beitraege/src/components/booking-dialogs.tsx`: Verrechnen und Erstatten haben in der Einleitung einen Satz zum Unterschied (`credit.difference`).
- `web/beitraege/src/locales/{de,en}.json`: de „Revision“ → „Fassung“ (Verlauf, Knöpfe, Storno-Text, `notLatest`). `notLatest` und `memberHeld` nennen den nächsten Schritt. Neu: `item.settled`, `cancel.creditAfter`, `credit.difference`.
- `docs/hilfe/de/beitraege.md`: „Fassung“ statt „Revision“.
- `web/beitraege/src/item.test.tsx`: Neue Tests:
  - Zahlung: Der Fake-Server bucht die Restzahlung vor dem 409, der Saldo geht auf 0, Dialog und Fehlertext bleiben.
  - Verrechnen/Erstatten: Der Fake-Server erstattet das ganze Guthaben vor dem 409 `insufficient`, nach dem Neuladen ist der Saldo 0, Dialog und Text bleiben.
  - Storno nennt das verbleibende Guthaben (20,00 €) bzw. nennt es nicht, wenn keins bleibt.
  - Hinweis „Nichts offen“.
  - Satz zum Unterschied in beiden Dialogen.
  - Die erwarteten Texte nutzen jetzt „Fassung“.
- `web/e2e/flows/beitraege/guthaben.spec.ts`: Vor `vos.check('Guthaben')` wird nach oben gescrollt (siehe Hinweise).

Prüfungen:
- `./scripts/check`: grün.
- `./scripts/browsercheck --module beitraege`: Exit 0, 28/28 grün, Bericht `.cache/browsercheck/20261123T123329Z/report.md`.

Review-Punkte:
- Code 1 [mittel] (Dialoge hängen am Saldo): behoben, mit Tests wie oben.
- Code 2 [niedrig] (Betrag im OffsetDialog nach Neuladen): behoben. `creditCents` wird beim Öffnen bewusst festgehalten. Der Server prüft den Betrag, ein 409 `insufficient` meldet den kleineren Rest mit eigenem Text.
- Code 3 [niedrig, optional] (Storno bei gesperrtem Mitglied): begründet nicht übernommen. Die Annahme im Review stimmt nicht. Das Backend lehnt bei gesperrtem Mitglied nur die Korrektur ab (`charges.go`, `ErrMemberHeld` nur in `CorrectCharge`), Storno ist erlaubt. Darum steht `member_held` nur im Korrektur-Test, und die Seite bietet Storno weiter an, wie es `item.held` beschreibt.
- UX 1 („Revision“): behoben, de „Fassung“. Im Englischen bleibt „revision“.
- UX 2 (Unterschied Verrechnen/Erstatten): behoben, ein Satz in beiden Dialogen.
- UX 3 (Guthaben nach Storno): behoben. „Danach hat der Posten X Guthaben, das du verrechnen oder erstatten kannst.“ erscheint nur, wenn nach dem Storno Guthaben bleibt.
- UX 4 (nächster Schritt in `memberHeld`/`notLatest`): behoben.
- UX 5 (kein Zahlungsknopf bei Saldo ≤ 0): behoben. Bei Saldo 0 steht „Nichts offen …“, bei Guthaben gab es den Hinweis schon.
- UI 1 [niedrig, optional] (rote Umrandung an Storno/Korrigieren): nicht übernommen. Das ist eine Gestaltungsfrage und betrifft weder Text noch Doku. Das UI-Review hält den jetzigen Stand ausdrücklich für zulässig.

Hinweise für Reviewer:
- Im Ablauf `guthaben` ist auf 360 px die Seite nach dem Klick auf „Fassung 1 stornieren“ gescrollt. Der Grund ist wohl, dass jetzt die Zeile „Nichts offen“ den Knopf tiefer schiebt. axe meldete dann den Breadcrumb-Link unter der fixierten Kopfleiste als `target-size`. Das ist eine Folge der Scroll-Lage, kein Layoutfehler: Oben gescrollt hat der Link 48 px. Darum scrollt der Ablauf vor der Prüfung nach oben.
- B2a läuft parallel im Backend. Diese Runde ändert nur `web/` und `docs/hilfe/de`.

## Merge mit main
Status: FERTIG
Commits: 527f5000 Merge branch 'main' into factory/beitraege-b4b-i-zahlungen-e69f
Konflikte und Auflösung:
- `modules/beitraege/module.json`: Version 2026.11.6 (über main 2026.11.5), `data_key: true` aus B2a bleibt.
- `modules/beitraege/README.md`: Stand-Satz vereint (B4b-i und B2a, Ausblick B4b-ii, B2b, B3a/B3b, B5); Abschnitte „Verlauf eines Postens“ und „Mandate“/„Datenschlüssel“ beide erhalten.
- `internal/api/server.go`: Route `GET /api/charge-history` und die sechs Mandats-Routen nebeneinander.
- `internal/api/api_test.go`: Rollenfälle aus `historyRoleCases()` und `mandateRoleCases()`.
- `internal/api/env_test.go`: `newEnv(t, opts ...store.Options)` bleibt (für die Uhr in `history_test.go`), setzt ohne `Keys` den Datenschlüssel 1; `newEnvAt(t, path, keys)` aus B2a bleibt; beide laufen über neues `newEnvWith(t, path, store.Options)`.
- Ohne Textkonflikt, aber Kompilierfehler: `Store.Today()` gab es doppelt (B4b-i: `string` in `store/history.go`, B2a: `time.Time` in `store/store.go`). Behalten ist die Fassung aus main; `historyStore` verliert `Today`, `GET /api/me` formatiert mit `time.DateOnly`.
Prüfungen: ./scripts/check – grün; ./scripts/browsercheck --module beitraege – grün, 28/28 (`.cache/browsercheck/20261123T125354Z`).
Hinweise für Reviewer: `/api/me` liefert `today` unverändert als `YYYY-MM-DD`.
