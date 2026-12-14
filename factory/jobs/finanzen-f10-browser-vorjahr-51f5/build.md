## Runde 1
Status: FERTIG
Commits: 328a52a8 browsercheck: second pass "Vorjahr" for the treasury
Geändert:
- `scripts/browsercheck` – Modulstart und Gesundheitstest als Funktionen (`start_module`, `wait_module`, jeder Start mit neuem Datenschlüssel und neuer Restore-Markierung), Runner als `run_runner`; bei `--module finanzen` zweiter Durchgang: `docker rm -f` des Moduls, warten bis der Name frei ist, Neustart mit identischen Flags und `module-vorjahr.log`, Runner mit `VOS_E2E_MODE=vorjahr`, `VOS_E2E_OUT=/out/vorjahr`, `VOS_E2E_TOP=/out`, `VOS_E2E_FIRST=/out/report.json`; Exit = schlechterer beider Durchgänge (auch als Schutz in der Shell); `--flow finanzen-vorjahr[/<ablauf>]` nur zweiter Durchgang, `--flow finanzen/<ablauf>` nur erster; Fehler im zweiten Durchgang: Exit 2 mit „Durchgang Vorjahr: …“, Bericht des ersten bleibt als `report-ablaeufe.md/.json`; Hilfe ergänzt.
- `core/cmd/vos-testcore/browsercheck_test.go` – drei neue Tests mit Docker-Stub: Neustart mit gleichen Flags und anderem Schlüssel, Reihenfolge start→flows→rm→start→vorjahr, Exit = schlechterer (4 Fälle), `--flow`-Auswahl und Ablehnung vor Docker, Gesundheitstest im zweiten Durchgang scheitert → Exit 2, Meldung, erster Bericht bleibt, Aufräumen.
- `web/e2e/src/env.ts` – Modus `vorjahr`, `partStarted`, `top`, `topHost`, `first`.
- `web/e2e/playwright.config.ts` – Projekt `finanzen-vorjahr-setup` (Desktop hell) als Abhängigkeit der vier Projekte, `testMatch` `finanzen-vorjahr/*.spec.ts`, ohne Selbsttest und `sdk/*`.
- `web/e2e/src/report.ts` – `summarize` für `vorjahr` (Setup gescheitert → Exit 1 mit Meldung, nicht gelaufen/abgebrochen → Exit 2), `Report.setup`/`parts`, `combine()` (Bericht beider Durchgänge, Pfade unter `vorjahr/`), `partsLine`, Zeilen „Durchgänge“, „Aufbau Vorjahr“, „Notizen der Abläufe“ (Annotationen der Tests, `notes` in report.json), `markdown(r, folder)`.
- `web/e2e/src/report.test.ts` – 8 neue Tests (vorjahr grün/Setup rot/Setup fehlt, combine schlechteres Ergebnis und Pfade, Fehler je Durchgang, nur zweiter Durchgang, Notizen).
- `web/e2e/flows/finanzen-vorjahr/{years.ts,setup.ts,abschluss.spec.ts}` – gemeinsame Schritte und Daten, Setup, zwei Tests.
- `web/e2e/flows/finanzen/steps.ts` – `createAccount` aus `setupByWizard` herausgezogen (verhaltensgleich), damit das Setup ihn importiert statt kopiert (Spec: „wiederverwendet, nicht kopiert“).
- `web/e2e/flows/finanzen/{abschluss,pruefung}.spec.ts` – nur Kommentare, verweisen auf den neuen Durchgang.
- `docs/browserpruefung.md` – Abschnitt „Vorjahr (Vereinskasse)“ (Warum eigene DB, Jahre, keine Test-Uhr, Aufruf, Ergebnis, Notizen, Laufzeit, Silvester), Aufruf-Zeilen, Ergebnisdateien, Fehlerzeile, zwei Tabellenzeilen unter „Abläufe“, „Was nicht geprüft wird“.

Prüfungen:
- `./scripts/check` – grün (`# fail 0`, `# skipped 0`, „all checks passed“).
- `./scripts/browsercheck --module finanzen` zweimal hintereinander grün, ohne Wiederholungen (retries 0): Lauf A 87 s (Abläufe 65 s, Vorjahr 22 s), Lauf B 87 s (63 s / 24 s), je „Tests: 65 bestanden“, 60/60 Abläufe × Projekte + Setup. Keine Zeitüberschreitung trotz parallelem F3a-ii-Builder.
- AK 1 mit absichtlich gescheitertem Schritt (temporäres `expect(1).toBe(2)` am Ende von „Abschluss bereit“, danach zurückgenommen, nicht committet): Exit 1, `report.md` „Befunde (Exit 1)“, Zeile `finanzen-vorjahr/abschluss` rot (1) in allen 4 Projekten neben den grünen `finanzen/*`, „Durchgänge: Abläufe grün (Exit 0, 67 s) · Vorjahr Befunde (Exit 1, 22 s, vorjahr/report.md)“.
- `./scripts/browsercheck --module spenden` – grün, 44/44, 189 s; Bericht wie bisher (keine Zeilen „Durchgänge“/„Aufbau Vorjahr“, kein `vorjahr/`).
- `git diff main -- modules/ web/finanzen/src core/internal sdk/ packaging/` – leer.

Annahmen der Spec geprüft:
1. Assistent mit schon eröffnetem Y-2: geht. Der Assistent nimmt im Feld „Erstes Jahr“ Y-2 an; ein Folgejahr bietet er aber nicht an, solange ein Jahr offen ist (`offerNext` in `year-card.tsx`), daher Y-1 und Y unter `/settings`. „Fertig“ geht ohne vollständige Schritte. Anfangsbestand Y-2 unter `/accounts?year=Y-2`, nicht im Assistenten (der zeigt das jüngste offene Jahr Y).
   Abweichung in der Reihenfolge: `confirmRestore` steht nicht am Anfang, sondern nach Konto und Jahr Y. Grund: Die Markierung fragt Belegnummern je Konto für die Jahre ab dem Jahr der Markierung (Y) ab; ohne `K1`/Y hat der Dialog kein Feld, und `confirmRestore` (wiederverwendet, unverändert) braucht das Feld `K1`/Y. Jahre, Konten und Anfangsbestände sperrt die Markierung nicht, gebucht wird erst danach.
2. Anna kann ihren eigenen Antrag zurückziehen: ja (`pending.mine` → „Zurückziehen“ mit Rückfrage), Y-2 bleibt abgeschlossen, Antrag unter „Frühere Anträge“ als „zurückgezogen“.

Im Produkt gefunden (nicht behoben, Folgejobs nötig; der Ablauf misst sie und legt die Werte als Annotation ab, `report.md` nennt sie in „Notizen der Abläufe“, Werte unter `notes` in `report.json`):
1. **Druckansicht des Abschlussnachweises behält Leiste und Menü, im dunklen Schema weißer Text** (mittel–hoch, alle 4 Projekte). `web/finanzen/src/index.css` blendet unter `@media print` `vos-topbar`/`vos-nav` aus und setzt `color-scheme: light`. Beides greift nicht: Leiste und Menü setzen im Shadow-Root `:host { display: block !important }` (`web/topbar/src/styles.ts`, `nav-styles.ts`), das schlägt die normale Seitenregel; `applyTheme` (`web/ui/src/theme.ts:126`) setzt `color-scheme` inline am Wurzelelement, das schlägt `:root:has(...)`. Gemessen (`emulateMedia print`): `display` von Leiste und Menü `block`, im dunklen Projekt `color-scheme: dark`, Textfarbe `rgb(255, 255, 255)`. Auf Papier (Hintergründe fallen weg) wäre der Nachweis im Dunkelmodus weiß auf weiß; am Desktop liegt die Rail über dem Inhalt, der wegen `padding: 0` unter sie rutscht (Text links abgeschnitten).
   Schritte: `--module finanzen --flow finanzen-vorjahr`, Test „Nachweis und Wiederöffnen“, Schritt „Druckansicht 2024“.
   Screenshots: `.cache/browsercheck/finalB/vorjahr/screenshots/finanzen-vorjahr/abschluss/<projekt>/nachweis-und-wiederoffnen/02-druckansicht-2024.png` (deutlich in `desktop-dunkel`: Rail über abgeschnittenem Text; `mobile-dunkel`: Leiste, Bottom-Bar, dunkler Hintergrund). Der Ablauf prüft das Ausblenden der `print:hidden`-Teile (grün) und lässt Leiste/Menü/Schema als Notiz, damit der Lauf grün bleibt; mit dem Fix kann er `toBeHidden()` für `vos-topbar`/`vos-nav` und `color-scheme: light` verlangen.
2. **Leerer Grund beim Wiederöffnen-Antrag: Fokus bleibt nach Klick auf „Antrag stellen“ auf dem Knopf** (niedrig–mittel, A11y). Fehler steht am Feld (`aria-invalid`, Text „Bitte nenne einen Grund.“), aber `submitAsk` in `web/finanzen/src/pages/closing.tsx` bewegt den Fokus nicht ans Feld (anders als Storno und Wiederherstellung). Mit Enter im Feld bleibt der Fokus am Feld; das prüft der Ablauf (AK 7 so erfüllt), den Klick-Weg hält er als Notiz fest (Fokus: `button „Antrag stellen“`).
   Screenshot: `.cache/browsercheck/finalB/vorjahr/screenshots/finanzen-vorjahr/abschluss/<projekt>/nachweis-und-wiederoffnen/03-wiederoffnen-beantragen-grund-fehlt.png`.
3. **Nach dem Zurückziehen geht der Fokus verloren** (niedrig–mittel, A11y). `useReturnFocus.restore` fokussiert per `setTimeout 0` noch den Knopf „Zurückziehen“, der mit dem Neuladen samt Karte verschwindet; Fokus danach auf `body`, statt auf die Überschrift „Wiederöffnen“ (Fallback in `Reopen.run`). Betrifft vermutlich auch „Bestätigen“/„Ablehnen“ (nicht geprüft).
   Screenshot: `.../nachweis-und-wiederoffnen/06-antrag-zuruckgezogen.png`.
4. Hinweis zur Spec (kein Fehler): AK 5 nennt beim abgeschlossenen Jahr eine „Liste der Sperren“. Die Seite eines abgeschlossenen Jahres zeigt keine; die Sperren stehen in der Vorschau des offenen Jahres und im Bestätigungsdialog (beide geprüft: Dialog Y-2 im Setup, Dialog Y-1 in allen 4 Projekten). Ob der Nachweis sie zeigen soll, wäre eine UX-Frage.
5. Randbeobachtung, nicht Teil des Jobs: Das Auswahlfeld „Geschäftsjahr“ auf `/closing` zeigt bei 360 px den Pfeil weit rechts außerhalb des 160 px breiten Kastens (`max-w-40` am Select, der Pfeil sitzt wohl am Wrapper); vorhanden auch im ersten Durchgang, axe/Überlauf melden nichts.
Keine axe-, Kontrast-, CSP-, Konsolen- oder Überlauf-Befunde im abgeschlossenen Zustand (axe „ungeprüft“ nur als Hinweise wie im ersten Durchgang).

Neue Screenshots (Lauf B, `.cache/browsercheck/finalB/vorjahr/screenshots/finanzen-vorjahr/`):
- `setup/finanzen-vorjahr-setup/vorjahr-aufbauen/`: `01-assistent-erstes-jahr-2024.png`, `02-einrichten-drei-jahre-offen.png`, `03-kassenbuch-wiederherstellung-gesperrt.png`, `04-nummern-bestatigen-bei-360-px.png`, `05-nummern-bestatigen-hakchen-fehlt.png`, `06-jahr-2024-abschliessen-bestatigung.png` (Bestätigungsdialog Y-2).
- `abschluss/<projekt>/abschluss-bereit/` (je 4 Projekte): `01-konten-2025-anfangsbestand-ubernommen.png`, `02-prufliste-2025-erfullt.png` (Prüfliste Y-1 grün), `03-jahr-2025-abschliessen-bestatigung.png` (Bestätigungsdialog), `04-jahr-2025-abschliessen-abgebrochen.png`.
- `abschluss/<projekt>/nachweis-und-wiederoffnen/` (je 4 Projekte): `01-abschlussnachweis-2024.png`, `02-druckansicht-2024.png`, `03-wiederoffnen-beantragen-grund-fehlt.png`, `04-offener-antrag.png` (Antragskarte), `05-antrag-zuruckziehen-bestatigung.png`, `06-antrag-zuruckgezogen.png`.
Bei 360 px scrollt der Ablauf den geprüften Teil vor jedem Schritt in die Mitte (`show()` in `years.ts`), damit Leiste und Bottom-Bar ihn nicht verdecken.

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- Laufzeit: Durchgang „Vorjahr“ 22–24 s, gesamt 87 s (AK 8: ≤ 3 min); die Spec schätzte 2–3 bzw. 5–8 min. Gemessen in `docs/browserpruefung.md`.
- Die drei Befunde sind bewusst nicht als `expect` formuliert (der Lauf wäre sonst dauerhaft rot und AK 8 unerfüllbar), sondern als Annotation + Screenshot + Kommentar „Known finding of F10-i“ im Ablauf. `allow.ts` deckt nur Befunde von `vos.check`, nicht Schritte; die Notizen sind der neue, schmale Weg dafür. Bitte prüfen, ob das so gewollt ist oder ob die Befunde stattdessen rot laufen sollen. Folgejobs sollten die drei Punkte beheben und die Notizen durch `expect` ersetzen.
- `combine()` überschreibt das oberste `report.json`/`report.md` des ersten Durchgangs mit dem Bericht beider; die Läufe des ersten stehen vollständig darin, sein Exit/Dauer unter `parts`. Die Zeile „Traces der roten Läufe: traces/…“ ist generisch; im zweiten Durchgang liegen sie unter `vorjahr/traces/…` (in `report.json` richtig).
- Das Setup nutzt die Uhr genau einmal (welche Jahre eröffnen), die Abläufe nur `GET /api/years`. Grenze zu Silvester in der Doku.
- `createAccount` in `flows/finanzen/steps.ts` ist eine reine Extraktion; der erste Durchgang blieb in allen Läufen grün.

## Runde 2
Status: FERTIG
Commits: 0aa47177 browsercheck: known bugs as test.fail tests with a report section
Geändert:
- `web/e2e/flows/finanzen-vorjahr/abschluss.spec.ts` – Annotationen und `activeElement` entfernt; sechs kleine Tests mit hartem `expect` und `test.fail(…, 'bekannter Fehler, Finanzen F4c-iii: …')`: „Druckansicht ohne Leiste“ (`vos-topbar` `toBeHidden`), „Druckansicht ohne Menü“ (`vos-nav nav` – der Host `vos-nav` hat keine eigene Fläche, `toBeHidden` am Host war schon heute grün, im Probelauf so aufgefallen), „Druckansicht ohne verdeckten Nachweis“ (`elementFromPoint` an der linken oberen Ecke des Nachweises; `test.fail` nur am Desktop), „Druckansicht hell“ (`color-scheme: light`; `test.fail` nur in den dunklen Projekten), „Wiederöffnen: Fokus am Grund nach Klick ohne Grund“ (`toBeFocused` am Feld), „Wiederöffnen: Fokus nach dem Zurückziehen“ (`toBeFocused` an der Überschrift „Wiederöffnen“; stellt und zieht einen eigenen Antrag zurück). Die Fokus-Tests unter der Sperre `finanzen-vorjahr-y2`, jeder scheitert erst am letzten `expect`.
- `web/e2e/src/report.ts` – `notes` entfällt; `TestRun.fail` (Beschreibung von `test.fail`), `TestOutcome.known`; `mergeRuns`: erwartet gescheitert (`failed`) = bekannter Fehler, Lauf bleibt grün, kein Schritt-Befund; bestanden trotz `test.fail` = `failed` mit „Bekannter Fehler ist behoben – test.fail entfernen (…)“; `timedOut` bleibt rot (wie Playwright); `test.fail` ohne Form `bekannter Fehler, <Ticket>: <was>` = Befund. `knownBugs()` → `known[]` in report.json (flow, title, ticket, what, projects, error) auch in `combine()`; `testLine` „bekannte Fehler: n“; Abschnitt „## Bekannte Fehler (n, test.fail, Exit bleibt 0; behoben → test.fail entfernen)“ in report.md (höchstens 6 Zeilen); Selbsttest erkennt den absichtlichen Test nur, wenn er wirklich (nicht „bekannt“) scheitert; Traces-Zeile nennt je Durchgang den Pfad (`traces/…/trace.zip`, `vorjahr/traces/…/trace.zip`).
- `web/e2e/src/check.ts`, `findings.ts` – `KNOWN_FIXED`; der Schritt-Befund eines unerwartet bestandenen `test.fail`-Tests mit `vos` sagt „test.fail entfernen“ statt „Schritt fehlgeschlagen“.
- `web/e2e/src/report.test.ts` – Notiz-Test ersetzt durch 5 Tests: bekannter Fehler Exit 0 mit Zeile/Abschnitt/`known`; behoben → Exit 1 mit Meldung; Zeitüberschreitung, axe-Befund, übersprungener Test (Exit 1 neben bekanntem Fehler) und fehlendes Ticket; Selbsttest (absichtlicher Test als `known` → nicht erkannt, Exit 2; bekannter Fehler in Abläufen lässt den Selbsttest grün); `combine` mit `known` und Traces-Pfaden beider Durchgänge.
- `docs/browserpruefung.md` – neuer Abschnitt „Bekannte Fehler und `test.fail`“ (eintragen, Bericht, beheben, Selbsttest), „Notizen“ im Vorjahr-Abschnitt durch „Bekannte Fehler“ ersetzt, Zeile `Tests:`, `known[]` in report.json, Traces-Pfad des zweiten Durchgangs, Ablauf-Tabelle.

Prüfungen:
- `./scripts/check` – grün (`# fail 0`, `# skipped 0`, „✓ all checks passed“; e2e-Unit 76 Tests).
- `./scripts/browsercheck --module finanzen` – Exit 0, 108 s (Abläufe 65 s, Vorjahr 42 s), keine Zeitüberschreitung, keine Wiederholung nötig. Wörtlich:
  ```
  # Browserprüfung finanzen: grün (Exit 0)
  | **Summe** 60/60 grün | 15/15 | 15/15 | 15/15 | 15/15 |
  Tests: 69 bestanden, bekannte Fehler: 20
  Durchgänge: Abläufe grün (Exit 0, 65 s) · Vorjahr grün (Exit 0, 42 s, vorjahr/report.md)
  Aufbau Vorjahr (finanzen-vorjahr/setup, Projekt finanzen-vorjahr-setup): grün.
  Selbsttest: erkannt axe, console, csp, overflow, target und der absichtlich gescheiterte Test.

  ## Bekannte Fehler (6, test.fail, Exit bleibt 0; behoben → test.fail entfernen)
  - finanzen-vorjahr/abschluss „Druckansicht ohne Leiste“ (alle 4 Projekte): Finanzen F4c-iii, Druckansicht zeigt die Leiste
  - finanzen-vorjahr/abschluss „Druckansicht ohne Menü“ (alle 4 Projekte): Finanzen F4c-iii, Druckansicht zeigt das Menü
  - finanzen-vorjahr/abschluss „Druckansicht ohne verdeckten Nachweis“ (desktop-dunkel, desktop-hell): Finanzen F4c-iii, Rail überdeckt den Nachweis in der Druckansicht
  - finanzen-vorjahr/abschluss „Druckansicht hell“ (desktop-dunkel, mobile-dunkel): Finanzen F4c-iii, Druckansicht bleibt im dunklen Schema
  - finanzen-vorjahr/abschluss „Wiederöffnen: Fokus am Grund nach Klick ohne Grund“ (alle 4 Projekte): Finanzen F4c-iii, Fokus bleibt nach leerem Grund auf „Antrag stellen“
  - finanzen-vorjahr/abschluss „Wiederöffnen: Fokus nach dem Zurückziehen“ (alle 4 Projekte): Finanzen F4c-iii, Fokus geht nach dem Zurückziehen verloren
  → .cache/browsercheck/r2full (exit 0)
  ```
  In `report.json` → `known[].error` scheitert jeder Test am erwarteten `expect` (`toBeHidden` an `vos-topbar` bzw. `vos-nav nav`, „top left corner … under another element“, `"light"` vs. `"dark"`, `toBeFocused` am Feld „Grund“ bzw. an der Überschrift).
- Probelauf „Fehler behoben“ (`--flow finanzen-vorjahr`, `test.fail(true, …)` bei „Druckansicht hell“ auch in den hellen Projekten, danach zurückgenommen, nicht committet): Exit 1, „Schritt … Druckansicht hell: Bekannter Fehler ist behoben – test.fail entfernen (bekannter Fehler, Finanzen F4c-iii: …)“ in desktop-hell und mobile-hell, Zeile „Traces der roten Läufe: vorjahr/traces/…/trace.zip“. Derselbe Lauf zeigte, dass `toBeHidden` am Host `vos-nav` unerwartet bestand → Locator auf `vos-nav nav` geändert.
- `./scripts/browsercheck --module spenden` – Exit 0, „Tests: 44 bestanden“, 179 s, keine Zeile „Bekannte Fehler“.
- `./scripts/browsercheck --selftest` – unverändert: Exit 1 (gewollt), „Tests: 2 bestanden, 1 gescheitert“, „Selbsttest: erkannt axe, console, csp, overflow, target und der absichtlich gescheiterte Test.“
- Kein Produktivcode: Diff nur in `web/e2e/` und `docs/`.

Review-Punkte:
1. [mittel] behoben – je Fehler ein Test mit `test.fail` und Ticket Finanzen F4c-iii (Druckansicht in Leiste/Menü/Rail/Schema getrennt), Reporter mit „bekannte Fehler: n“, Abschnitt, `known` in report.json, behoben → Exit 1 „test.fail entfernen“; Zusammenspiel mit Selbsttest und „übersprungen = Exit 1“ in report.test.ts festgehalten. `test.fixme` nicht verwendet (wäre übersprungen = Exit 1).
2. [niedrig] entfällt mit 1 – „Notizen der Abläufe“ und `notes` gibt es nicht mehr; Ticket und Beschreibung stehen in der Zeile des bekannten Fehlers, der gemessene Fehler unter `known[].error`.
3. [niedrig] behoben – Traces-Zeile nennt die Pfade je Durchgang (`traces/…/trace.zip`, `vorjahr/traces/…/trace.zip`), Unit-Test dazu.
4. Doku – Abschnitt „Bekannte Fehler und `test.fail`“ in `docs/browserpruefung.md`.

Hinweise für Reviewer:
- Ein `test.fail`-Test, der an einer anderen Stelle als dem Ziel-`expect` scheitert, zählte ebenfalls als „bekannt“. Gegenmittel: Tests kurz, Ziel-`expect` zuletzt, `known[].error` in report.json zeigt die Fehlermeldung; Zeitüberschreitungen zählen nicht als bekannt.
- Die Zählung „bekannte Fehler: 20“ zählt Test × Projekt (wie „bestanden“), der Abschnitt zählt Tests (6).
- Bedingtes `test.fail` (Desktop für die Rail, dunkel für das Schema): in den übrigen Projekten sind die Tests gewöhnliche grüne Prüfungen; im Probelauf bestätigt (helle Projekte grün bei „Druckansicht hell“).
