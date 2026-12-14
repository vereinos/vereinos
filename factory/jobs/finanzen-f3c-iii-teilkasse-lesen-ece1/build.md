## Runde 1
Status: FERTIG
Commits:
- 84f00139 finanzen: sub cash box beside "view the cash book" (F3c-iii)
- 23fed951 finanzen: own cash box L<slot> in the flow, compact read-only note

Geändert:
- `modules/finanzen/internal/api/subcash_test.go` – `TestSubCashWithRead` hält den Vertrag der Mischform fest (`/api/me` mit `sub_cash`, Entwürfe nur eigene, Storno/Zählvorschau fremd 404, Zählliste einer fremden Barkasse 200); keine Server-Änderung.
- `web/finanzen/src/lib/rights.ts` – `permissionsOf(rights, subCash?)` mit `bookAccounts`, `mayBook`, `scoped`; `book` daraus; Rest unverändert; `usePermissions` reicht `sub_cash` weiter (`app.tsx` ebenso).
- `pages/ledger.tsx` – Buchen, Kasse zählen, Entwürfe, Stornieren nur bei `mayBook(account.id)`; Hinweis „nur lesen“ + Hilfe-Icon `#mit-lesen` auf fremden Konten; Untertitel der Mischform; Meldung mit „Erneut versuchen“ bei fehlendem `sub_cash`.
- `pages/book.tsx` – Konto/Gegenkonto nur eigene; fremdes `?account=` fällt zurück; Entwurf mit fremdem Gegenkonto: leer + Hinweis (nur bei `scoped`); „Kein Zugriff“ mit eigenem Text bei `scoped` ohne eigene Kasse.
- `pages/count.tsx` – nur eigene Barkassen; „Kein Zugriff“-Text wie bei Buchen.
- `components/reverse-dialog.tsx`, `lib/errors.ts` – Hinweis zur Umbuchung bei `scoped`, 404 → Kontext `pair` mit eigener Meldung.
- `lib/nav.ts`, `types.ts` – nur Kommentare.
- `locales/de.json`, `en.json` – neue Texte (`subCash.mixedNote/readOnly/readOnlyHelp/mixedUnavailable/noOwnBook/noOwnCount`, `reverse.pairScoped`, `book.toForeign`, `error.code.not_found_pair`).
- `test/fake-server.ts` – Mischform: Lese-Routen vereinsweit, Schreib-/Zähl-/Entwurfs-Routen nach `subCash` (gemeinsame `outOfScope` für reine Teilkasse und Mischform).
- Tests neu: `lib/rights.test.ts` (Tabelle AK 2), `sub-cash-read.test.tsx` (AK 3–8 inkl. Regressionen lesen+buchen(+teilkasse), lesen allein).
- `core/cmd/vos-testcore/*` – Lea Lindner (Cookie `lea`), Flag `-mixed-rights` (gegen `provides.rights` geprüft); in `abteilungskasse` nur mit gesetztem Flag (`rolesOf`); Tests `TestLea`, `TestRunMixedRights`, `TestPersonCookie` um Lea ohne Rechte, Browsercheck-Test prüft das Flag für finanzen und das leere Flag für spenden.
- `scripts/browsercheck` – `-mixed-rights finanzen.lesen,finanzen.teilkasse` nur für finanzen, sonst leer.
- `web/e2e/flows/finanzen/teilkasse-lesen.spec.ts` – neuer Ablauf.
- `docs/browserpruefung.md` – Lea, Flag und Ablauf beschrieben; `docs/hilfe/{de,en}/finanzen-teilkasse.md` Abschnitt `#mit-lesen` (33 Zeilen je Seite), `hilfe_test.go`; `modules/finanzen/README.md` Stand F3c-iii; `module.json` 2026.11.26; `docs/finanzen-verfahren.md` Änderungszeile.

Prüfungen:
- `./scripts/check` – grün (`# skipped 0`, „all checks passed“).
- `./scripts/browsercheck --module finanzen` – grün, 56/56 (inkl. `finanzen/teilkasse` und `finanzen/teilkasse-lesen` in allen vier Projekten; letzter Lauf `.cache/browsercheck/20261126T201001Z`).
- `./scripts/browsercheck --module spenden` – grün, 44/44 (`.cache/browsercheck/20261126T200649Z`).

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- **Abweichung Kassencode im Ablauf:** Lea nutzt `L<slot>` „Lesekasse <slot>“ statt `S<slot>`. Mit `S<slot>` legten `teilkasse` und `teilkasse-lesen` dieselbe Kasse gleichzeitig an und kollidierten (`409 code_exists`, Kais Ablauf rot). Kai sieht die `L<n>` nun zusätzlich als Kassen seiner Rolle; sein Ablauf prüft nur `S<slot>` und „nie K1/B1“ und bleibt unverändert grün.
- **Go-Test vs. Spec AK 1:** In `newSubCash` sind K1 (Barkasse) *und* K3 der Rolle zugeordnet, daher prüft der Test `account_ids = [K1, K3]` statt nur „[Barkasse]“. „`GET …/counts` der Bank → 200“ geht nicht: eine Bank hat keine Zählungen (`409 not_cash` für jede Sitzung). Der Test prüft die vereinsweite Zählliste deshalb an einer fremden Barkasse K4 (200 mit 1 Zählung) und deren Zählvorschau (404); Zählvorschau der Bank → 404 wie verlangt.
- **Kontennamen in Vitest:** Im Fake-Server ist K1 die Bank und B1 die Barkasse (umgekehrt zum Go-Test). Eigene Kasse in den Vitests ist B1 (`acc-cash`) bzw. T1, fremd ist K1.
- **Storno-Hinweis gilt für jede `scoped` Sitzung**, also auch für Kai (reine Teilkasse) – so verlangt es die Spec („bei `scoped`“). Lesen+buchen sieht ihn nicht (Test).
- „Eine Zeile“ auf 360 px: Der vorgegebene Satz passt bei `body-medium` nicht in eine Zeile; er steht als ein Absatz (2 Textzeilen) direkt unter den Chips, das Hilfe-Icon rechts daneben (Screenshot `…/teilkasse-lesen/mobile-hell/…/01-lea-k1-nur-lesen.png`).
- Mischform mit `[]`: Auf allen Konten steht der Hinweis „nur lesen“, kein Buchen im Menü; `/book` und `/count` zeigen „Kein Zugriff“ mit dem Text `subCash.noOwnBook/noOwnCount` statt des allgemeinen „Recht zum Buchen“.
- Ohne `-mixed-rights` meldet Cookie `lea` Lea ohne Rechte an (wie Kai ohne `-partial-rights`), das Rollenverzeichnis bleibt unverändert.

### Wortlaute für den Mensch-Prüfpunkt (de)
- Hinweis „nur lesen“ auf fremden Konten: „Diese Kasse führst du nicht – hier kannst du nur lesen.“ (Hilfe-Icon, Bezeichnung „Hilfe: Was du hier lesen und wo du buchen kannst“, Ziel `finanzen-teilkasse#mit-lesen`)
- Untertitel der Mischform: „Buchen kannst du nur auf deinen Kassen.“
- Hinweis im Storno-Dialog bei Umbuchungen: „Eine Umbuchung kannst du nur stornieren, wenn du beide Kassen führst.“
- Meldung bei 404 der Gegenbuchung: „Die Gegenbuchung liegt auf einer Kasse, die du nicht führst – wende dich an den Kassenwart.“
- Hinweis bei fehlendem `sub_cash` (Kassenbuch, mit Knopf „Erneut versuchen“): „Deine Kassen lassen sich gerade nicht laden – Buchen geht gleich wieder. Lesen kannst du weiter.“
- Dazu: Entwurf mit fremdem Gegenkonto „Das Gegenkonto des Entwurfs führst du nicht. Bitte wähle eine deiner Kassen.“; `/book` ohne eigene Kasse „Buchen geht nur auf Kassen, die dir zugeordnet sind. Gerade ist dir keine zugeordnet, oder deine Kassen lassen sich nicht laden. Frag den Kassenwart oder versuch es gleich noch einmal.“ (`/count` entsprechend mit „Zählen geht nur bei Kassen …“).

## Runde 2
Status: FERTIG
Commits:
- 1bc7b18f finanzen: open own cash box first, mark own chips, softer notes

Geändert (kein Go-Code):
- `web/finanzen/src/pages/ledger.tsx` – Vorauswahl der ersten eigenen Kasse bei `scoped` ohne `?account=`; Zusatz „deine“ (Stift-Symbol `aria-hidden`, Text sichtbar, unsichtbares Komma) an eigenen Chips nur in der Mischform; Hinweis „nur lesen“ als Block (`Alert`, Auge-Symbol) über den Buchungen in einer `role="status"`-Region, Hilfe-Symbol direkt am Text; „Zu meiner Kasse“ bei genau einer eigenen Kasse; Hinweis bei fehlendem `sub_cash` jetzt `role="status"` in neutraler Variante, Knopf zeigt „Wird geladen …“ und `aria-busy` beim erneuten Laden.
- `web/finanzen/src/components/sub-cash.tsx` – neu `NoOwnCashBox`: „Kein Zugriff“ mit Text und „Erneut versuchen“ (`me.refetch`); genutzt von `pages/book.tsx` und `pages/count.tsx` bei `scoped`.
- `web/finanzen/src/pages/book.tsx` – `foreignTo` wird im Fehlerzweig des Entwurfs zurückgesetzt.
- `web/finanzen/src/components/reverse-dialog.tsx` – nur Kommentar (warum die Oberfläche die Gegenkasse nicht kennt).
- `locales/de.json`, `en.json` – neu `subCash.ownMark`, `subCash.toOwn`, `subCash.retrying`; `reverse.pairScoped` neu formuliert.
- `docs/hilfe/{de,en}/finanzen-teilkasse.md` – `#mit-lesen` beginnt mit „Du darfst alles lesen, aber nur auf deinen Kassen buchen.“; Jahresabschluss nur lesbar, Kassenprüfung braucht eigenes Recht; Vorauswahl, „deine“, „Zu meiner Kasse“ und neuer Storno-Satz beschrieben.
- `docs/browserpruefung.md` – Satz, dass `finanzen/teilkasse` weder Zahl noch Reihenfolge von Kais Kassen prüfen darf; Ablauf `teilkasse-lesen` um Vorauswahl und „deine“ ergänzt.
- `web/e2e/flows/finanzen/teilkasse-lesen.spec.ts` – prüft nach der Anmeldung eine vorgewählte eigene Kasse mit „deine“ und „Buchen“, K1 ohne Zusatz; eigener Chip über Namen „L<slot> · Lesekasse <slot>, deine“ (Regex wegen Leerraum).
- `web/finanzen/src/sub-cash-read.test.tsx` – Vorauswahl, Markierung, Hinweis als Status vor den Buchungen, „Zu meiner Kasse“ (eine/zwei eigene Kassen), keine Markierung bei lesen+buchen+teilkasse und reiner Teilkasse, „Erneut versuchen“ auf `/book` und `/count`; ein bestehender Test wartet jetzt auf die eigene Kasse statt K1.

Prüfungen:
- `./scripts/check` – grün (`# skipped 0`, „all checks passed“).
- `./scripts/browsercheck --module finanzen` – grün, 56/56 (`.cache/browsercheck/20261126T203140Z`). Zwei rote Läufe davor waren eigene Fehler, keine Zeitüberschreitung: (1) axe `label-content-name-mismatch` mit `aria-label` am Chip → ersetzt durch Name aus dem Inhalt; (2) exakter Name im Ablauf passte nicht → Regex.

Review-Punkte:
- UX 1 (mittel) Vorauswahl/Kennzeichnung – behoben. Sichtbare Änderungen je Rolle: Mischform (lesen + teilkasse): Vorauswahl eigene Kasse, Zusatz „deine“ an eigenen Chips (gewollt). Reine Teilkasse: Vorauswahl technisch auch, sichtbar unverändert (sie sieht nur eigene Kassen, `active[0]` ist ohnehin eigen); kein Zusatz, da alle Chips eigen wären. lesen + buchen (auch mit teilkasse): unverändert (`scoped` false, kein Zusatz; Test).
- UX 2 (mittel) Storno-Hinweis – Wortlaut übernommen. Ausblenden bei zwei eigenen Hälften **begründet nicht umgesetzt**: Die Oberfläche kann es ohne Server-Änderung nicht sicher wissen. `Entry` nennt kein Gegenkonto (`transfer_pair_id` ist eine Paar-ID), und das Kassenbuch hält wegen `gcTime: 0` nur die Buchungen des gezeigten Kontos im Cache, die Gegenbuchung liegt immer auf einem anderen Konto. Ein Suchen über die Seiten aller eigenen Konten wäre teuer und bei Nachbuchungen unzuverlässig. Der Hinweis bleibt also für jede `scoped` Sitzung, erklärt jetzt aber das Warum. Saubere Lösung bleibt „Später“ der Spec (`pair_account_id`).
- UX 3 / UI 1 (niedrig) Hinweis-Block über den Buchungen, `role="status"`, Symbol am Text – behoben. Abweichung von der Spec („eine Zeile unter der Kontoauswahl“) bewusst nach UX-Review.
- UX 4 (niedrig) „Zu meiner Kasse“ – behoben (nur bei genau einer eigenen Kasse).
- UX 5 (niedrig) Begriffe – die neuen Texte nennen durchweg „Kassenwart“; „Frag den Vorstand oder die Kasse“ unter /settings ist ein alter Text (`noAccess`) und bleibt unverändert, um alte Texte nicht breit umzuschreiben.
- UX 6 (niedrig) Hilfe-Einstieg – behoben (Kurzsatz, Jahresabschluss nur lesen, Kassenprüfung eigenes Recht).
- UI 2 (niedrig) Chips kennzeichnen – behoben (siehe UX 1).
- UI 3 (niedrig) „Erneut versuchen“ auf Buchen/Zählen – behoben.
- UI 4 (niedrig) Lade-Hinweis neutral, Rückmeldung – behoben.
- Code 1 (niedrig) `foreignTo` im Fehlerzweig – behoben.
- Code 2 (niedrig) – kein Handlungsbedarf laut Review.
- Code 3 (niedrig) Kais Ablauf/Kontenzahl – Satz in `docs/browserpruefung.md`.

Nicht erledigt (niedrig):
- Bei genau einer eigenen Kasse ist sicher, dass die Gegenbuchung einer Umbuchung fremd ist; der Storno scheitert dann immer mit 404. Man könnte den Knopf dort weglassen oder den konkreten Satz zeigen – das ändert Verhalten über die Spec hinaus, daher nicht gemacht.

Hinweise für Reviewer:
- Name des eigenen Chips kommt aus dem Inhalt („B1 · Barkasse, deine“ mit unsichtbarem Komma), kein `aria-label` (axe label-in-name).
- Vorauswahl hängt an `sub_cash`: Fehlt es (Mischform), bleibt `active[0]` wie bisher.
- Screenshot 360 px: `.cache/browsercheck/20261126T203140Z/screenshots/finanzen/teilkasse-lesen/mobile-hell/teilkasse-mit-kassenbuch-ansehen/01-lea-k1-nur-lesen.png`.

### Wortlaute für den Mensch-Prüfpunkt (de, Stand Runde 2)
- Hinweis „nur lesen“ auf fremden Konten (Block über den Buchungen): „Diese Kasse führst du nicht – hier kannst du nur lesen.“ (Hilfe-Symbol am Text, Bezeichnung „Hilfe: Was du hier lesen und wo du buchen kannst“, Ziel `finanzen-teilkasse#mit-lesen`); bei genau einer eigenen Kasse Knopf „Zu meiner Kasse“.
- Zusatz an eigenen Chips (Mischform): „deine“ (Name z. B. „B1 · Barkasse, deine“).
- Untertitel der Mischform: „Buchen kannst du nur auf deinen Kassen.“
- Hinweis im Storno-Dialog bei Umbuchungen: „Bei einer Umbuchung wird auch die Gegenbuchung storniert – dafür musst du beide Kassen führen.“
- Meldung bei 404 der Gegenbuchung: „Die Gegenbuchung liegt auf einer Kasse, die du nicht führst – wende dich an den Kassenwart.“
- Hinweis bei fehlendem `sub_cash` (Kassenbuch): „Deine Kassen lassen sich gerade nicht laden – Buchen geht gleich wieder. Lesen kannst du weiter.“ mit Knopf „Erneut versuchen“ (beim Laden „Wird geladen …“).
- Entwurf mit fremdem Gegenkonto: „Das Gegenkonto des Entwurfs führst du nicht. Bitte wähle eine deiner Kassen.“
- `/book` ohne eigene Kasse: „Buchen geht nur auf Kassen, die dir zugeordnet sind. Gerade ist dir keine zugeordnet, oder deine Kassen lassen sich nicht laden. Frag den Kassenwart oder versuch es gleich noch einmal.“ mit „Erneut versuchen“; `/count` entsprechend „Zählen geht nur bei Kassen, die dir zugeordnet sind. …“.
- Hilfe `#mit-lesen` beginnt: „Du darfst alles lesen, aber nur auf deinen Kassen buchen.“
