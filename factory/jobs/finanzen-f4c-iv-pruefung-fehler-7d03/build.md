## Runde 1
Status: FERTIG
Commits: d85b8e7b Fix audit focus, report wording and narrow layout (F4c-iv)
Geändert:
- `web/finanzen/src/pages/audit.tsx` – `Notice` mit optionalem `focus`, `AuditPage` reicht es an `<Message focus>`; `useSteps.run` schließt bei Erfolg mit `close(false)` (ohne `focus.restore`), wartet `await refresh()` und setzt erst dann `{ text, focus: true }`; `close(restore = true)` in `DraftCard`/`CreateForm` („Abbrechen“ und RELOAD-Ablehnungen wie bisher mit Rückgabe); `focusFirstError` (setTimeout 0, bei `fieldset` die gewählte, sonst die erste Option); Ref am Namensfeld, Fokus bei leerem/zu langem Namen.
- `web/finanzen/src/pages/closing.tsx`, `locales/de.json`, `locales/en.json` – `AuditLink` bekommt `audited` (`reopen_blocked === 'audited'`) und zeigt `closing.audit.textAudited`.
- `modules/finanzen/internal/printout/audit.go` – `rightNames` in den Worten der Oberfläche, `germanList` („A, B und C“), `plural`; Scope-Satz im Template mit `<span class="head">`, Konstante `AuditScope` entfällt; Prüfwerte `class="val"`, Tabelle `class="facts"`.
- `report.go`, `overview.go` – `Count int` → `Entries string` mit `plural` („1 Buchung · …“).
- `report.css` – `.facts th { overflow-wrap: normal; hyphens: auto; }`, `.val` (rechtsbündig, tabellarisch, `overflow-wrap: break-word`); `@media print` unverändert.
- `printout/audit_test.go` – angepasste Erwartungen plus `TestAuditRightNames`, `TestAuditRightsSentence`, `TestAuditPlural`, `TestAuditNarrow`; Golden-Dateien `audit_note.html`, `audit_draft.html` per `-update`.
- `web/finanzen/src/audit.test.tsx` – Block „focus (F4c-iv)“ (8 Tests) und zwei Tests zu `/closing` eines geprüften Jahres.
- `web/e2e/flows/finanzen-vorjahr/pruefung.spec.ts` – alle `knownBug`/`attempt`/`knownBugWas`/`TICKET` entfernt, neun harte Tests; die Tests nach dem Schritt prüfen zusätzlich `[role="status"]:focus` mit dem Text des Schritts; „Rechte in Worten“ erwartet `Bestätigen.`; „Abschluss Y-3“ erwartet zusätzlich den neuen Text.
- `web/e2e/flows/finanzen-vorjahr/known.ts` (neu) – die Helfer, Ticket als Parameter (Präzisierung des Koordinators: diese Datei statt `web/e2e/src`): `knownBug(ticket, what, when = true)`, `attempt(check)`, `knownBugWas(ticket, what, err)`; Beschreibung wie bisher `bekannter Fehler, <ticket>: <was>`.
- `docs/browserpruefung.md` – Liste der bekannten Fehler wird Beschreibung der Prüfungen, „Derzeit ist kein bekannter Fehler eingetragen“, Verweis auf `known.ts`, Tabellenzeile `finanzen-vorjahr/pruefung` ohne „alle bekannte Fehler“.
- `docs/finanzen-verfahren.md`, `modules/finanzen/README.md`, `modules/finanzen/module.json` – Version 2026.11.31 (main: 2026.11.30), Änderungszeile, Satz zu den Rechten im Prüfbericht.

Prüfungen:
- `./scripts/check` – grün (`✓ all checks passed`, `# skipped 0`).
- `./scripts/browsercheck --module finanzen --out .cache/browsercheck/f4c-iv-3` – Exit 0, beide Durchgänge grün, Zeile wörtlich: `Tests: 135 bestanden` (kein „bekannte Fehler“, `known` in `report.json` und `vorjahr/report.json` leer, kein Abschnitt „Bekannte Fehler“ in den report.md). Keine Zeitüberschreitung, keine Wiederholung nötig.
- Gegenprobe vitest: mit der alten `audit.tsx` (`git show HEAD~:…`) scheitern alle 7 neuen Fokus-Tests (Feldfehler, Ergebnis-Gruppe, Name, Anlegen, Unterschrift, letzte Unterschrift, Verwerfen); „Abbrechen“ bestand schon vorher (wie beabsichtigt). Die Schritt-Tests halten den Reload mit `server.hold` an (`clickThenHold`).

Golden-Dateien (Diff geprüft, nur erwartete Änderungen): in `audit_note.html` und `audit_draft.html` (1) Kettenkopf in `<span class="head">…</span>`, (2) `<table>` → `<table class="facts">`, (3) 13× `td class="num"` → `td class="val"`, (4) nur in `audit_note.html` „buchen, bestaetigen“ → „Buchen und Bestätigen“. Zahlen der Fixture (412/31) bleiben Mehrzahl. Die übrigen vier Golden-Dateien sind unverändert: `golden()` schneidet das CSS heraus (anders als die Spec annahm, „alle sechs wegen des CSS“), und Kassenbericht-Fixture hat 412 Buchungen.

CSP: Hash wird aus `report.css` errechnet; `printout`- und `api`-Tests (Hash-Prüfungen) grün; im Browserlauf öffnen Prüfbericht und Entwurf ihr Druckfenster mit aktivem CSP-Wächter (`__vosCsp` in `printWindow`) ohne Befund.

Was ich auf den Bildern sehe:
- Prüfbericht 360 px (`.worktrees/finanzen-f4c-iv-pruefung-fehler-7d03/.cache/browsercheck/f4c-iv-3/vorjahr/screenshots/finanzen-vorjahr/pruefung/mobile-dunkel/prufbericht-ohne-uberlauf/01-prufbericht-breite.png`, ebenso `mobile-hell/prufvermerk-y-3/03-druckfenster-prufbericht.png`): Breite = Bildschirmbreite (Test scrollWidth ≤ clientWidth grün in allen 4 Projekten). Der Kettenkopf bricht in Monoschrift über zwei Zeilen, „1 Buchung, 0 Zählungen“ steht dahinter. Zeilenköpfe brechen nur zwischen Wörtern bzw. mit Silbentrennstrich („Kon-ten, Teilkassen, An-fangsbeständen“); „0 (davon nach / Wiederherstellung: 0)“ bricht zwischen Wörtern, rechtsbündig.
- Entwurf 360 px (`…/f4c-iv-3/vorjahr/screenshots/finanzen-vorjahr/pruefung/mobile-hell/prufentwurf-y-2/07-druckfenster-entwurf.png`): wie oben mit „ENTWURF“-Rahmen, gleiche Umbrüche.
- Prüfbericht Desktop (`…/f4c-iv-3/vorjahr/screenshots/finanzen-vorjahr/pruefung/desktop-hell/prufvermerk-y-3/03-druckfenster-prufbericht.png`): einspaltige Zeilen ohne Umbruch, Kettenkopf in einer Zeile, Unterschriften „… Weitere Rechte im Modul beim Unterschreiben: Bestätigen.“ bzw. „keine.“
- Kassenbericht/Jahresübersicht: Kein e2e-Ablauf öffnet ihr Druckfenster; ich habe die Seiten aus den Test-Fixtures (Chain.Count = 1, mit Vorjahr) und die Zählberichte aus den Golden-Dateien mit `report.css` erzeugt und im Browser bei 360 px und Desktop gemessen (scrollWidth, gleiche Seite mit der alten th-Regel zum Vergleich): Jahresübersicht 360/360 (alt 360), Kassenbericht 580/580 (alt 580), Prüfbericht 360 (alt breiter), Entwurf 360, Zählberichte 360/360. Am Ende steht „1 Buchung · Kette vollständig“. Bilder des Browser-Fensters: `/home/[geschwärzt]/[geschwärzt]` (Kassenbericht 360 px, Ende) und `…-jk8107.jpg` (Jahresübersicht Desktop).
- A4: `@media print` ist unverändert; die einzige neue Regel für den Druck ist `.facts th` (Umbruch zwischen Wörtern), die auf A4-Breite nichts umbricht, was vorher nicht umbrach. Eine echte PDF-Vorschau habe ich nicht erzeugt.

Review-Punkte: – (Runde 1)

Abweichungen von der Spec (begründet):
1. **`th` nicht global**: Die Spec verlangt `th { overflow-wrap: normal; hyphens: auto }` für alle Druckseiten (AK 6 „setzt bei th kein anywhere mehr“). Gemessen machte das Kassenbericht (580 → 654 px) und Jahresübersicht (360 → 667 px, mit Kopf-Regel für Spaltenköpfe noch 375 px) bei 360 px breiter, weil Spaltenköpfe und kurze Zeilenköpfe neben nicht umbrechenden Beträgen nicht mehr schrumpfen. Deshalb gilt die Regel nur für die Prüfseiten-Tabelle (`<table class="facts">`, `.facts th`); alle anderen Tabellen brechen wie bisher. `TestAuditNarrow` sichert das.
2. **`.val` mit `overflow-wrap: break-word`** statt `anywhere`: Mit `anywhere` presste die Tabelle die Werte auf „Wiederherstel|lung: 0)“ (erster Browserlauf `.cache/browsercheck/f4c-iv-1/…/mobile-hell/prufvermerk-y-3/03-druckfenster-prufbericht.png`). Mit `break-word` bricht der Wert zwischen Wörtern und ein Wort nur, wenn es nicht passt.
3. Helfer liegen in `web/e2e/flows/finanzen-vorjahr/known.ts` (Präzisierung des Koordinators), Ticket als erster Parameter.

Hinweise für Reviewer:
- Fokus nach einer RELOAD-Ablehnung bzw. `auditor_is_bookkeeper`: dieselbe Ursache (Rückgabe an den Auslöser, der nach dem Neuladen verschwindet), aber die Korrektur fällt nicht ohne Risiko mit ab – `ChangeError` (role=alert) kann keinen Fokus nehmen, das wäre eine neue Eigenschaft einer gemeinsam genutzten Komponente. Bleibt unter „Später“ (wie in der Spec).
- Die Meldung erscheint jetzt erst nach dem Neuladen (vorher davor); die bestehenden vitests und der Browserlauf warten darauf ohnehin.
- `setup.ts` nicht angefasst.
- Später: Kassenbericht ist bei 360 px schon vor diesem Job 580 px breit (Beträge `nowrap`, Spaltenköpfe brechen buchstabenweise, z. B. „Überschuss“ senkrecht); eigener Job.
- `daily.go` (Monatsanker „%d Buchungen“) hat dieselbe Einzahl/Mehrzahl-Lücke, ist aber kein Druck und nicht im Umfang.

Mensch-Prüfpunkt, Wortlaut:
- `closing.audit.textAudited` de: „{{year}} ist geprüft: Der Prüfvermerk ist eingetragen. Ihn und den Prüfbericht zum Drucken findest du auf der Prüfseite.“
- `closing.audit.textAudited` en: „{{year}} has been audited: the audit note is entered. You find it and the audit report to print on the audit page.“
- Prüfbericht, Rechte in Worten: „Weitere Rechte im Modul beim Unterschreiben: Bestätigen.“ / „… Abschließen und Bestätigen.“ / „… Buchen, Abschließen und Einrichten.“ / „… keine.“ (Namen: Buchen, Abschließen, Bestätigen, Einrichten)
- Einzahl/Mehrzahl: Prüfbericht/Entwurf „(…, Kettenkopf …, 1 Buchung, 1 Zählung)“, „0 Buchungen, 0 Zählungen“, „412 Buchungen, 31 Zählungen“; Kassenbericht und Jahresübersicht „1 Buchung · Kette vollständig“, sonst „n Buchungen · …“.
