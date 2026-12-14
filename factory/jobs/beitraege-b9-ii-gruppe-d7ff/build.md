## Runde 1
Status: FERTIG
Commits: 2e16e72b beitraege: suggest auditor and board roles, join menu group (B9-ii)
Geändert:
- `modules/beitraege/module.json` – Version 2026.11.23, `role_hints` + `kassenpruefer`/`vorstand` (nur `beitraege.lesen`), `provides.group` mit einer Seite „Beiträge“/„Fees“ an `/`, `people`, `order` 10 (Entscheidung 1 = b).
- `modules/beitraege/internal/api/rolehints_test.go` – `TestManifestRoleHints` (tabellengetrieben, liest beide Manifeste, Namen gegen `modules/finanzen/module.json`) und `TestRolesDocumented` (AK 7: Abschnitt `{#rollen}` de/en mit Kassenprüfer/Vorstand bzw. Auditor/Board, Hilfeseiten ≤ 60 Zeilen, README mit Menügruppe und Mindest-Kernversion, Datenschutz-Doku mit beiden Rollen als Empfänger).
- `web/beitraege/src/components/app-nav.tsx` – `MENU_GROUP = 'finanzen'`, `group` am `<vos-nav>` und im JSX-Typ; `NAV_ITEMS`/`BELOW` unverändert.
- `web/beitraege/src/locales/{de,en}.json` – `nav.group` „Beiträge“/„Fees“.
- `web/beitraege/src/group.test.tsx` – AK 2–4 mit dem echten `<vos-nav>`: Manifest gegen Locales, alle 14 Routen mit und ohne `beitraege.einrichten` (28 Fälle), ohne Kern-Adresse kein Menü, mit `vos-topbar-groups` Menü „Finanzen“, Kassenbuch + Beiträge vor den eigenen Kindern ohne „Sollliste“, genau ein `aria-current` (Beiträge auf `/`, `/report`, `/item`, `/charge-run`; Einzug auf `/collections`).
- `web/beitraege/package.json`, `web/pnpm-lock.yaml` – Workspace-Paket `@vereinos/topbar` als devDependency (kein fremder Code, wie F9 bei finanzen).
- `web/e2e/flows/beitraege/steps.ts` – `menu()` über `vos-nav[group="finanzen"]`, `GROUP`/`GROUP_TEST`; `openMenuEntry` wartet auf das Gruppenmenü und nimmt für `nav.charges` die Beschriftung `nav.group`. `pageFetch`/Zeitlimits unberührt (in dieser Datei gibt es kein `pageFetch`; nichts dergleichen geändert).
- `web/e2e/flows/beitraege/gruppe.spec.ts` – neuer Ablauf (AK 5).
- `web/e2e/flows/sdk/group.spec.ts` – unter `--module beitraege` steht die Gruppenseite „Beiträge“ im Menü der Prüfseite; ohne diese Anpassung wäre `sdk/group` (läuft in jedem Modul-Lauf) rot.
- `docs/hilfe/{de,en}/beitraege.md` – Abschnitt „Rollen und Menü Finanzen“ `{#rollen}`; damit die Seite bei 60 Zeilen bleibt, sind die drei Absätze von „Storno und Korrektur“ zu einem zusammengezogen (Text unverändert).
- `modules/beitraege/README.md` – Stand B9-ii, Abschnitt Rollen und Menügruppe, Mindest-Kernversion K-F1 + K-F3, Zustimmung zusammen mit B9-i, Release-Satz.
- `docs/datenschutz/beitraege.md` – Empfänger Kassenprüfer und Vorstand (soweit übernommen), was `beitraege.lesen` zeigt und was nicht.
- `docs/browserpruefung.md` – Zeile `beitraege/gruppe`, `sdk/group` unter `--module beitraege`, `sollstellung` klickt jetzt „Beiträge“.
Prüfungen:
- `./scripts/check` – grün („✓ all checks passed“, „# skipped 0“, Modul-Manifeste geprüft).
- `./scripts/browsercheck --module beitraege` auf dem Commit 2e16e72b – grün, Exit 0, 56/56 (14 Abläufe × 4 Projekte, 60 Tests mit Selbsttest), keine `networkidle`-Hinweise; Ordner `.worktrees/beitraege-b9-ii-gruppe-d7ff/.cache/browsercheck/20261130T134219Z`. Vorher allein `--flow beitraege/gruppe` grün (`.cache/browsercheck/20261130T133623Z`).
- Fotos Gruppenmenü (im Ordner oben): `screenshots/beitraege/gruppe/{mobile-hell,mobile-dunkel,desktop-hell,desktop-dunkel}/menugruppe/02-menu-mit-gruppe.png`, „Mehr“ in `03-…`, Raster in `04-…`.
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- **Abweichung von AK 5 im Wortlaut:** Der Kern sortiert nach dem Anker nach Modulnamen („beiträge“ < „gruppentest“). Im Testkern steht daher Kassenbuch, Kassenbericht (Vorlage `finanzen`), **Beiträge**, Gruppentest, Mehr – „Gruppentest“ kommt nach „Beiträge“, nicht davor. Der Ablauf prüft die echte Reihenfolge; das passt zur Regel „zuerst die Kasse, dann nach Namen“.
- Im Testkern hat das Menü 4 Gruppenseiten + 6 eigene Kinder, darum liegen alle eigenen Kinder unter „Mehr“; in einer echten Installation (Kasse + Beiträge) zeigt die Bar Kassenbuch, Beiträge, Einzug, Mandate, Mehr.
- Merge mit dem Spenden-Job: `web/e2e/flows/sdk/group.spec.ts` (`memberPages`) bekommt dann einen Eintrag `spenden`; `web/pnpm-lock.yaml` wird wohl konfliktieren (beide fügen `@vereinos/topbar` hinzu) – `pnpm install` löst es.
- Zahler unter „Mehr“ trägt dasselbe Symbol `people` wie „Beiträge“ (laut Festlegung hingenommen).

## Runde 2
Status: FERTIG
Commits: 3f18704a beitraege: state exactly what beitraege.lesen opens (B9-ii) (vorher `git merge main`: bereits aktuell)
Geändert:
- `docs/hilfe/{de,en}/beitraege.md` – Abschnitt `{#rollen}` nach der Routentabelle berichtigt (sichtbar inkl. Kassenprüfung, Abrechnung, Gläubigerdaten mit verdeckter IBAN; mitnehmbar: Abrechnung als CSV und Druck, Kassenprüfung als CSV mit Konto-Kennung und Mandatsreferenz; verschlossen: volle IBAN, Mandatsformular, Auskunft für Kontoinhaber, Liste der Vorabankündigungen, Lastschriftdatei, jede Änderung), Hinweis auf die Erweiterung bestehender Rollen, in zwei Absätze geteilt (Rollen/Rechte, Menü Finanzen); dafür die beiden Absätze unter „Beitragssätze“ zusammengezogen, Seiten bleiben bei 60 Zeilen.
- `modules/beitraege/README.md` – dieselbe Aussage mit Routen (`…/audit-report/csv`, `…/department-report/csv` und `…/print`, `GET /api/settings`; gesperrt `…/iban`, `…/form`, `…/holder-report`, `POST /api/prenotices/list`, `…/collections/preview`, `…/collections/{id}/file`), Verweis auf die Routentabelle, `HintExtend`.
- `docs/datenschutz/beitraege.md` – Empfänger-Absatz berichtigt (Abfluss als CSV/Druck genannt, Gläubigerdaten), Erweiterung bestehender Rollen für alle Inhaber, Anzeige der Inhaberzahl vor der Übernahme.
- `modules/beitraege/internal/api/rolehints_test.go` – `TestRolesDocumented` prüft die berichtigten Aussagen und die Rollenerweiterung in Hilfe (de/en), README und Datenschutz-Doku und schließt die alte Falschaussage aus („die Druckseiten“, „the printouts“, „nicht die Druckseiten“, „Nicht dabei: die volle IBAN, die Druckseiten und“). Gegenprobe: Mit den alten Texten meldet der Test 27 Fehler.
Prüfungen:
- `./scripts/check` – grün („✓ all checks passed“, „# skipped 0“), auf dem committeten Stand 3f18704a.
- `./scripts/browsercheck --module beitraege` auf 3f18704a – Exit 0, 56/56 grün (14 Abläufe × 4 Projekte), 60 Tests bestanden (63 passed / 1 failed im Rohlauf = Selbsttest mit absichtlich gescheitertem Test), Selbsttest erkannt axe, console, csp, overflow, target; Hinweise: axe ungeprüft 27; Ordner `.cache/browsercheck/20261130T135621Z`, 155 s.
Review-Punkte:
- Security 1 (mittel, „nicht die Druckseiten“ falsch): behoben an allen vier Stellen, Wortlaut aus `server.go` `routes()` abgeleitet; Test angepasst.
- Security 2 (niedrig, Erweiterung bestehender Rollen): behoben in Hilfe, README und Datenschutz. Am Kern geprüft: `rolehints.go` setzt bei vorhandener Rolle `HintExtend` und übernimmt mit `union(from, suggested)` in dieselbe Rolle; `roles.Service.hasRight` liest die Rechte je Anfrage aus der Datenbank, also gilt das Recht für alle bisherigen Inhaber sofort. Die Übernahme-Ansicht nennt die Inhaberzahl (`holders`, `modules.roleHints.holders`).
- UX 4 (niedrig, Abschnitt teilen): behoben, zwei Absätze. Die Aufzählung ist nicht gekürzt, weil Security eine genaue Beschreibung verlangt.
- UX 5 (niedrig, „Storno und Korrektur“ teilen): nicht übernommen – bei 60 Zeilen ist kein Platz; die freien zwei Zeilen braucht der Rollen-Abschnitt. Grundsätzliche Klärung der Zeilengrenze/Seitenteilung bleibt offen (wie Code 5).
- UX 1 (Überschrift „Sollliste“ vs. „Beiträge“): nicht in diesem Job – betrifft Oberfläche/i18n, Auftrag schließt Menü/Oberfläche aus; Kandidat für den Backlog.
- UX 2/3, UI 1–4, Code 2–4, 6: laut Reviews nichts zu tun.
- Code 1 / AK 5: **Die Spec nennt die Reihenfolge in AK 5 falsch** („Gruppenseiten der Testvorlagen vor Beiträge“). Der Kern ordnet nach dem Anker nach Modulnamen: Kassenbuch, Kassenbericht, Beiträge, Gruppentest. Die Umsetzung und `gruppe.spec.ts` prüfen die echte Reihenfolge; der Code stimmt.
Hinweise für Reviewer: Manifest, Menü, E2E und Version (2026.11.23) unverändert. Bitte die Liste „verschlossen“ gegen `server.go` `routes()` gegenlesen; `GET /api/mandates/{id}/prenotices` (Vorabankündigungen je Mandat ansehen) bleibt lesbar und ist als „Vorabankündigungen“ unter „sieht“ genannt, verschlossen ist nur die erzeugte Liste (`POST /api/prenotices/list`).

## Runde 3
Status: FERTIG
Commits: 818e169f beitraege: list reductions per member under beitraege.lesen (B9-ii)
Geändert:
- `docs/hilfe/de/beitraege.md`, `docs/hilfe/en/beitraege.md` – im Abschnitt `{#rollen}` Ermäßigungen je Mitglied mit Art, Zeitraum und Datum der Nachweisprüfung (nie der Nachweis selbst) ergänzt, dazu der Hinweis, dass schon die Art (etwa „Sozialtarif“) auf die soziale Lage oder die Gesundheit schließen lassen kann. Ergänzt in der bestehenden Zeile, beide Seiten bleiben bei 60 Zeilen.
- `modules/beitraege/README.md` – in „Was `beitraege.lesen` zeigt“ Ermäßigungen je Mitglied mit Route `GET /api/member-reductions` (welches Mitglied welche Ermäßigung, Name wie „Sozialtarif“, Zeitraum, Datum „Nachweis geprüft am“, nie der Nachweis).
- `docs/datenschutz/beitraege.md` – im Empfänger-Absatz dieselbe Angabe ergänzt, mit Hinweis auf Rückschlüsse auf die soziale Lage und (etwa bei Ermäßigung für Schwerbehinderte) auf die Gesundheit (Art. 9 DSGVO).
- `modules/beitraege/internal/api/rolehints_test.go` – `TestRolesDocumented` führt `readRoutes`, die Liste aller Routen mit `RightRead` samt den Daten, die sie zeigen. Der Test vergleicht diese Liste in beide Richtungen mit `(&server{}).routes()`. Kommt eine lesende Route dazu oder fällt eine weg, schlägt er fehl und nennt die vier Texte. Die Ermäßigungen je Mitglied sind in allen vier Dateien Pflichtaussage. Gegenproben: Mit den Texten von Runde 2 meldet der Test 8 Fehler; ohne den Eintrag `GET /api/member-reductions` in `readRoutes` schlägt er mit Verweis auf die Doku fehl.

Routen mit `RightRead` (aus `routes()` in `server.go`, Zeile für Zeile), mit den personenbezogenen Daten, die sie liefern:

| Route | Personenbezogene Daten | in den vier Texten |
| --- | --- | --- |
| `GET /api/me` | keine (Rechte der Sitzung, Adresse des Kerns, heutiger Tag) | – |
| `GET /api/fee-types` | keine (Beitragsarten, Abteilung, heutiger Satz) | – |
| `GET /api/members` | Pseudonym, Vor- und Nachname, Mitgliedsnummer | „Namen und Mitgliedsnummern“ |
| `GET /api/settings` | Gläubigerdaten des Vereins (Name, Anschrift, Gläubiger-ID, IBAN verdeckt) | „Gläubigerdaten (IBAN verdeckt)“ |
| `GET /api/fee-rates` | keine (Sätze) | – |
| `GET /api/reductions` | keine (Arten: Name, Prozent/Betrag, Nachweis nötig) | – |
| `GET /api/member-reductions` | Mitglied, Ermäßigung, gültig von/bis, „Nachweis geprüft am“ | **neu:** „Ermäßigungen je Mitglied …“ |
| `GET /api/payers` | Zahler und Zahlweg je Mitglied | „Zahler“ |
| `GET /api/charges` | Sollposten je Mitglied (Betrag, Ermäßigung, Saldo) | „Soll“ / „Sollposten“ |
| `GET /api/charges/{id}` | Posten mit Fassungen, Storni, Zahlungen (Notiz) | „Zahlungen, … Verlauf je Mitglied“ |
| `GET /api/open-items` | offene Posten und Guthaben je Mitglied | „offene Posten“ |
| `GET /api/charge-history` | Verlauf je Mitglied | „Verlauf je Mitglied“ |
| `GET /api/mandates` | Referenz, Kontoinhaber, IBAN verdeckt, Status, Daten | „Mandate mit Kontoinhaber, Referenz und verdeckter IBAN“ |
| `GET /api/mandates/{id}` | dasselbe und die zahlenden Mitglieder | dito |
| `GET /api/mandates/{id}/prenotices` | Vorabankündigungen je Mandat (Betrag, Fälligkeit) | „Vorabankündigungen“ |
| `GET /api/collections` | Einzugsläufe | „Einzugsläufe“ |
| `GET /api/collections/{id}` | Posten des Einzugs mit Rückgabegrund | „mit Posten und Rückgabe-Grund“ |
| `GET /api/audit-report` | Zeit, Konto-Kennung `sub`, Mandatsreferenz, Änderungsdetail | „die Kassenprüfung“ |
| `GET /api/audit-report/csv` | dasselbe als CSV | „Kassenprüfung als CSV“ |
| `GET /api/department-report` | Summen je Abteilung | „Abrechnung je Abteilung“ |
| `GET /api/department-report/csv` | dasselbe als CSV | „als CSV“ |
| `GET /api/department-report/print` | dasselbe zum Drucken | „zum Drucken“ / „Druckseite“ |

Damit nennen alle vier Texte jede Route mit personenbezogenen Daten. Die Routen ohne Personenbezug (`me`, `fee-types`, `fee-rates`, `reductions`) führen sie nicht eigens auf.

Prüfungen:
- `./scripts/check` auf 818e169f: grün, „# pass 80“, „# fail 0“, „# skipped 0“, „✓ all checks passed“. Der erste Lauf lief parallel zum Browsercheck und war rot: `TestGuestAccountReport` in `core/cmd/vos-core` scheiterte am Aufräumen von `t.TempDir` („directory not empty“). Das ist ein Wettlauf unter Last ohne Bezug zu dieser Änderung (nur Doku und ein Beiträge-Test geändert). Der zweite Lauf, allein, war grün.
- `./scripts/browsercheck --module beitraege` auf 818e169f: Exit 0, 56/56 grün (14 Abläufe × 4 Projekte), 60 Tests bestanden. Der Selbsttest erkannte axe, console, csp, overflow, target und den absichtlich gescheiterten Test. Hinweise: axe ungeprüft 25. Dauer 144 s, Ordner `.cache/browsercheck/20261130T140725Z`.
Review-Punkte:
- Security R2 Befund 1 (mittel, Ermäßigungen je Mitglied fehlen): an allen vier Stellen behoben, im README mit Route. Hilfe und Datenschutz-Doku weisen ehrlich auf mögliche Rückschlüsse hin. Der Test prüft jetzt außerdem die Menge der `RightRead`-Routen.
Hinweise für Reviewer: Manifest, Menü, E2E und Version (2026.11.23) sind unverändert. Die Tabelle oben bitte gegen `server.go:200-262` gegenlesen. Die Zeile 58 der Hilfeseiten ist lang, die Seiten haben aber weiter 60 Zeilen.
