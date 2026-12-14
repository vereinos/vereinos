# Finanzen: Freigaben entscheiden nur mit Leserecht, roter Knopf nur für Storno und Jahresabschluss

## Ziel
Heute kann jemand mit „Bestätigen“ (oder `buchen`/`abschliessen`/`einrichten`, je nach Aktion) über die API eine Vier-Augen-Freigabe bestätigen und sieht dabei Bestände, Stückelung, Beträge, Kategorie- und Rollennamen, auch ohne `finanzen.lesen`. Ab jetzt braucht jedes Bestätigen und Ablehnen zusätzlich `finanzen.lesen`. Wer das nicht hat, sieht nur, dass Anträge warten, und erfährt, welches Recht fehlt. Außerdem ist der Bestätigen-Knopf nur noch bei Storno und Jahresabschluss rot.

## Umfang
Version `2026.11.71` (vorläufig). Keine Migration und keine neuen Rechte. Manifest: nur `version` ändert sich. `provides`/`permissions` bleiben gleich, deshalb braucht das Update keine Zustimmung (siehe Architektur: zustimmungspflichtig sind Änderungen an `provides`/Berechtigungen).
- **Server zuerst** (`modules/finanzen/internal/api/approvals.go`):
  - `mayDecide(action, sess)` verlangt zusätzlich `sess.Has(RightRead)`, und zwar für alle acht Aktionen. Die Gruppentabelle bleibt gleich und wird als `deciderGroups(action, sess)` herausgezogen.
  - `mayAct`: Fehlt nur `finanzen.lesen` (die Gruppe würde sonst passen), kommt `403 read_required`. Sonst bleibt es bei `403 forbidden`.
  - `approvalVisible` bleibt `RequestedBy || mayDecide`. Ohne Leserecht sieht man dadurch nur noch die **eigenen** Anträge, fremde ergeben `404`.
  - Das **Zurückziehen des eigenen Antrags** bleibt ohne Leserecht möglich. Begründung: Wer den Antrag stellen konnte, kannte seinen Inhalt schon beim Stellen (Storno-Grund; Zähl-Vorschau `GET …/count` mit Stand laut Kassenbuch braucht nur `buchen`). Es kommt also nichts Neues ans Licht. Dürfte man nicht zurückziehen, hinge der Antrag fest, und das wäre eine Bedienblockade.
  - Teilkasse wie heute: entscheidet nie, zieht nur eigene Anträge auf eigenen Konten zurück. Neu geschlossen wird die Lücke „Teilkasse + `bestaetigen` ohne `lesen`“: `confirmApproval` hat bisher den Geltungsbereich nicht geprüft.
- **Neuer Endpunkt** `GET /api/approvals/waiting` (`anyRight: approvalRights`, ohne `partial` – Teilkasse allein `403`) gibt `{"waiting":[{"action":"REVERSE","count":2}],"mine":1}` zurück. Gezählt werden nur PENDING-Anträge, die nicht abgelaufen sind: fremde Anträge, bei denen die Person ohne die Lese-Bedingung entscheiden dürfte (`deciderGroups`), und die eigenen. Keine IDs, Beträge, Konten, Namen oder `sub`.
- `GET /api/me`: `anyRight {lesen, buchen, bestaetigen, abschliessen, einrichten}` mit `partialAllow` statt nur `lesen`. Die Antwort enthält keine Kassenzahlen, die Oberfläche kennt dadurch die Rechte.
- `testdata/may_decide.json`: Jeder heutige `true`-Fall ohne `finanzen.lesen` wird `false`, dazu kommen dieselben Fälle mit `lesen` als `true`. Neues Feld `"code"` (`read_required`/`forbidden`) für den Fall ohne Leserecht.
- **Oberfläche** (`web/finanzen`):
  - `lib/rights.ts` `mayDecide` verlangt `read`. Neu: `withoutRead` (eines von buchen/bestaetigen/abschliessen/einrichten ohne `lesen`, keine reine Teilkasse).
  - `app.tsx`: Bei `!may.access && may.withoutRead` erscheint auf jeder Route (auch dem Link aus der Benachrichtigung) die neue Seite `MissingReadPage` statt `NoAccessPage`.
  - Eine Stelle `confirmTone(action)` in `lib/approvals.ts` gibt `'destructive'` nur für `REVERSE` und `CLOSE_YEAR` zurück, sonst `'default'`. Sie gilt für Karte (`Button variant`) und Dialog (`tone`) in `pages/approvals.tsx`. Heute ist der Dialog immer rot und die Karte immer primär.
  - Hinweiskarte „Neu: Entscheiden braucht Leserecht“ auf der Seite Freigaben für Personen mit `setup`, mit „Verstanden“ (merkt sich nur der Browser, `localStorage`, ohne Serverdaten).
- **Benachrichtigung** `finanzen.approval`: unverändert an `notify_role`, Text schon heute ohne Inhalte (nur Art und Frist).
- **Doku:**
  - `docs/finanzen-verfahren.md` Abschnitt 16 und Änderungsverzeichnis, mit Hinweis für bestehende Installationen.
  - `docs/datenschutz/finanzen.md` und `/vos/records` (`approvalReaders`: „jeweils mit finanzen.lesen“; „Rollennamen sehen damit auch Konten mit finanzen.bestaetigen“ wird zu „… mit finanzen.lesen und finanzen.bestaetigen“; `approvers` ebenso).
  - Hilfe `finanzen-vier-augen` (de/en, heute 41 Zeilen) bekommt den Absatz „Wer entscheiden darf“. `finanzen-freigaben` (heute 60 Zeilen) bekommt nur einen Satz mit Verweis und bleibt dafür durch Kürzen an anderer Stelle bei ≤ 60 Zeilen. Keine zusammengezogenen Absätze.
- **Bestehende Installationen:** Rollen mit `bestaetigen` ohne `lesen` gibt es nur aus der Zeit vor `right_requires` (der Kern lässt neue Lücken nicht mehr zu, docs/rollen.md „keine neue Lücke“). Das Modul kann die Rechte der Rollen nicht lesen (`/api/v1/module/roles` liefert nur ID, Name, Mitglieder). Deshalb setzen wir auf drei Hinweise: die betroffene Person (`MissingReadPage`), die Einrichtenden (Hinweiskarte) und das Änderungsverzeichnis. Repariert wird im Rollen-Editor des Kerns, der fehlende Voraussetzungen beim Speichern ergänzt (`fillGaps`).
- **Henne-Ei-Fälle** (in Hilfe und Verfahrensdoku benennen):
  - Ist die einzige zweite Person eine reine „Bestätigen“-Rolle, bleiben alle Anträge offen, bis jemand mit „Rollen ändern“ der Rolle `lesen` gibt. Das kann auch die beantragende Person sein, wenn sie dieses Kern-Recht hat. Läuft ein Antrag inzwischen ab, wird er neu gestellt.
  - `FOUR_EYES_OFF` ist ebenfalls eine Freigabe. Das Vier-Augen-Prinzip lässt sich also nicht ausschalten, um die Sperre zu umgehen. Das ist gewollt.

## Nicht im Umfang
- Andere Routen, die heute ohne `lesen` gehen (z. B. `POST /api/entries`, `…/reverse` mit nur `buchen`). Die Rollenregel des Kerns deckt sie ab.
- Änderungen an `role_hints`: Alle vorgeschlagenen Rollen mit Entscheidungsrecht haben schon `finanzen.lesen` (`vorstand`: lesen+bestaetigen, `kassenwart`: lesen+…). `abteilungskassierer` hat nur `teilkasse` und entscheidet nie.
- Automatisches Ergänzen von Rollen beim Update (der Kern ergänzt nie selbst).

## Akzeptanzkriterien
1. Ein Go-Tabellentest über 8 Aktionen × Rechtekombinationen (je Entscheidungsgruppe mit/ohne `lesen`, Teilkasse allein, Teilkasse+`bestaetigen`, eigener Antrag) prüft `confirm` und `cancel`. Ohne `lesen` gibt es `403 read_required`, eine fremde Gruppe ergibt `403 forbidden`. Nur mit Gruppe und `lesen` kommt `200`. `may_decide.json` gilt für Go und `rights.test.ts` gleich.
2. Ohne `lesen` liefern `GET /api/approvals` und `/api/approvals/{id}` nur eigene Anträge, ein fremder ergibt `404`. Das eigene Zurückziehen ergibt `200 WITHDRAWN`. Teilkassen-Tests laufen unverändert grün.
3. `GET /api/approvals/waiting` zählt richtig (fremde PENDING je Aktion nach Entscheidungsgruppe, `mine`). Abgelaufene, entschiedene und nicht entscheidbare Anträge zählen nicht mit. Die Antwort enthält keine weiteren Felder (Test auf exakte Schlüssel). Teilkasse allein bekommt `403`.
4. `GET /api/me` gibt mit nur `bestaetigen` `200`, mit nur `pruefen` weiter `403`, mit Teilkasse wie bisher.
5. Vitest: `confirmTone` ist `destructive` genau für `REVERSE` und `CLOSE_YEAR`. Karte und Dialog verwenden für jede Aktion denselben Ton, als Komponententest je Aktion.
6. Vitest/E2E: Ein Konto mit nur `bestaetigen` öffnet `/approvals` und sieht `MissingReadPage`. Dort stehen die Zahl je Art, der Name des fehlenden Rechts aus dem Manifest („Kassenbuch, Konten und Auswertungen ansehen“), wer es vergeben kann, und es gibt keinen Bestätigen- oder Ablehnen-Knopf. Ein direkter `confirm`-Aufruf per `pageFetch` ergibt `403 read_required` (`vos.expectAnswer`). Regeln: kein `route.fetch`, Zeitlimits nicht angehoben, Sperrreihenfolge `finanzen-vorjahr-y1`, dann `FOUR_EYES`.
7. Die Hinweiskarte erscheint für Einrichtende und bleibt nach „Verstanden“ weg. Alle neuen Texte stehen in de+en. `./scripts/browsercheck` ist grün (360 px, hell/dunkel, axe), nur mit Material-3-Tokens.
8. `/vos/records` und `docs/datenschutz/finanzen.md` nennen `finanzen.lesen` als Bedingung (Records-Test angepasst). Beide Hilfe-Seiten haben ≤ 60 Zeilen je Sprache, das Änderungsverzeichnis hat einen Eintrag `2026.11.71`, `./scripts/check` ist grün.

## Sicherheit & Datenschutz
Die Sichtbarkeit wird enger, nicht weiter. Inhalte von Freigaben (Bestände, Stückelung, Beträge, Freitext-Gründe, Kategorie- und Rollennamen) sehen nur noch Konten mit `finanzen.lesen`. `waiting` gibt nur Anzahlen ohne Personenbezug heraus. `/api/me` ohne `lesen` gibt Rechte, Vereinsname, Datum und die Schalter `four_eyes`/`approval_notice` heraus, keine Kassendaten. Der Code `read_required` erscheint nicht mit Inhalten in Logs. Löschfristen bleiben unverändert.

## Bedienung
`MissingReadPage`: Titel „Freigaben warten auf dich“. Darunter die Zählung („2 Stornos, 1 Jahresabschluss“, i18n-Plural) und der Satz: „Um sie zu prüfen, brauchst du zusätzlich das Recht ‚Kassenbuch, Konten und Auswertungen ansehen‘. Das vergibt, wer im Verein Rollen verwalten darf.“ Kein toter Knopf, nur ein Link zurück zum Schreibtisch (`coreUrl`). Schlägt `waiting` fehl, erscheint nur der Satz ohne Zahlen. Die Hinweiskarte ist kein Assistent, daher gibt es dort kein „Später“/„Jetzt nicht“, nur „Verstanden“.

## Vorbild
hitobito: Rollen bündeln Lese- und Schreibrechte. Wer entscheidet, sieht das, worüber er entscheidet, oder entscheidet nicht.

## Später
- Berührung mit dem parallelen Job „`approval_id` im Eingangskorb nur mit Freigabe-Recht“ (`inboxdecide.go`): Er soll `mayDecide` aus `approvals.go` verwenden und keine eigene Tabelle. Dann gilt die Lese-Bedingung dort automatisch (Inbox-Routen verlangen ohnehin `lesen`). Wer später gemergt wird, rebased auf die neue Signatur, ohne Doppelung.
