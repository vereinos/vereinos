# Build wortwahl-2-ce7a (Wortwahl Etappe 2: Vereinskasse)

## Runde 1
Status: FERTIG
Commits: dd2bb2c41 finanzen: say Funktion and Zugang like the core (2026.11.79)

Geändert:
- `web/finanzen/src/locales/de.json` – 73 Texte: „Rolle(n)“ → „Funktion(en)“ (86 Stellen), Menüwege „Verwaltung → Rollen/Konten“ → „Verwaltung → Funktionen“ / „Verwaltung → Personen“ (wie die Hilfe), „zweites Konto“ → „zweite Person“, „Frag den Vorstand oder die Kasse“ → „Frag die Administration deines Vereins oder die Kasse“ (7 ×), Kennung der Funktion statt „Name der Rolle, wie er unter Rollen steht“.
- `web/finanzen/src/locales/en.json` – 16 Texte: „Ask the board“ → „Ask the administration of your club“ (7 ×), Menüwege „Administration → Accounts“ → „Administration → People“, „second account“ → „second person“, „identifier of a role … in the role’s “Details”“, „Manage roles“ statt „Open role management“.
- `modules/finanzen/internal/approvalnotice/approvalnotice.go`, `internal/api/scope.go` – Mitteilungen: „(Funktion für Benachrichtigungen)“, „Die Funktionen, die die Kasse … führen dürfen“.
- `modules/finanzen/internal/api/records.go` – nur `De`, 58 Zeilen: „Rolle“ → „Funktion“, „Benachrichtigungsrolle“ → „Funktion für Benachrichtigungen“, „Rollenverzeichnis“ → „Funktionsverzeichnis“; „Konto“ → „Zugang“ nur, wo der VereinOS-Zugang gemeint ist („Zugänge mit dem Recht …“, „welcher Zugang …“, „Kennung des Zugangs (sub)“, „der Kern den Zugang löscht“, „buchender Zugang (sub)“ …). Kassen- und Bankkonten bleiben „Konto“. Fristen, Empfänger und Zwecke sind unverändert.
- `modules/finanzen/internal/api/records_vocabulary_test.go` (neu) – prüft alle deutschen Texte von `/vos/records`: kein „Rolle“, keine Zugangs-Wendungen mit „Konto“, „Vorstand“ nur als Beispiel in Klammern; dazu ein Tabellentest der Prüffunktion. Gegenprobe: mit dem alten `records.go` 115 Befunde.
- Modul-Tests (Go und vitest) mit festen Texten nachgezogen; Golden-Dateien sind nicht betroffen.
- `web/app/src/vocabulary.test.ts` – prüft jetzt auch `web/finanzen/src/locales/{de,en}.json` (je > 1000 Texte). Regel „Verwaltung → (Rollen|Konten)“ kommt allgemein dazu, wie in Go. Für die Kasse gilt statt der allgemeinen Konto-Regel eine engere Regel („zweites/dein/beantragende Konto“, „Konto der Person“), weil „Konto“ dort Kassen- oder Bankkonto heißt. Dazu ein Test dieser Regel. Begründete Ausnahmen (de + en, je 8): `overview.chainBrokenAction`, `overview.printHint`, `budget.body.BOARD`, `audit.discharge`, `audit.dischargeName.*` (echter Vorstand), `approvals.fourEyesOff/closeYear.othersDecide`, `settingChange.card.othersDecide` („etwa der Vorstand“ als Beispiel einer Funktion, Vorgabe `vorstand` der Kasse).
- `docs/hilfe/vocabulary_test.go` – drei keptPhrases der Kasse entfernt. Die Kasse-keptPhrase der Spenden bleibt (Etappe 3).
- `docs/hilfe/de/finanzen-*.md` (6 Seiten) – Zitate angeglichen: „Funktion für Benachrichtigungen“, „Funktionen zuordnen“, „Speichern und Funktion beantragen“. Die Vermerke „(so heißt … in der Vereinskasse noch)“ sind entfernt.
- `modules/finanzen/module.json` 2026.11.78 → **2026.11.79**; `modules/finanzen/README.md` (Stand) und `docs/finanzen-verfahren.md` (Änderungstabelle) mit einer Zeile; `packaging/module-images.json`: alter finanzen-Pin entfernt, das nächste Release schreibt den neuen (wie in 7550dd0f0/a6a96d542).

Ergebnistabelle (Auswahl):

| Ort | alt | neu | Anzahl |
| --- | --- | --- | --- |
| de, Feld/Karte | Rolle für Benachrichtigungen | Funktion für Benachrichtigungen | 17 Texte |
| de, Teilkasse | Rollen zuordnen (Knopf, Dialog) | Funktionen zuordnen | 3 |
| de, Knopf | Speichern und Rolle beantragen | Speichern und Funktion beantragen | 1 |
| de, Link | Rollenverwaltung öffnen / Rollen verwalten | Funktionen verwalten | 2 |
| de, Menüweg | Verwaltung → Rollen / Verwaltung → Konten | Verwaltung → Funktionen / Verwaltung → Personen | 5 Texte |
| de, Rechte | Frag den Vorstand oder die Kasse. | Frag die Administration deines Vereins oder die Kasse. | 7 |
| de, Rechte | wer im Verein Rollen verwalten darf | wer im Verein Funktionen verwalten darf | 4 |
| de, Vier-Augen | So bekommt ein zweites Konto das Recht | So bekommt eine zweite Person das Recht | 2 |
| en | Ask the board or the treasurer. | Ask the administration of your club or the treasurer. | 7 |
| en | … under Administration → Accounts | … on their page under Administration → People | 3 |
| Go, Mitteilung | (Rolle für Benachrichtigungen) / Die Rollen, die die Kasse … | (Funktion für Benachrichtigungen) / Die Funktionen, die … | 2 |
| Go, records De | Konten mit dem Recht …, welches Konto, Kennung des Kontos (sub), Rolle … | Zugänge mit dem Recht …, welcher Zugang, Kennung des Zugangs (sub), Funktion … | 84 Ersetzungen in 58 Zeilen |
| bleibt | Vorstand (Entlastung, Gremium BOARD, Kette gebrochen, Druck, „etwa der Vorstand“) | – | 9 de, 9 en |

Prüfungen:

| Prüfung | Ergebnis |
| --- | --- |
| `./scripts/check` | grün („all checks passed“, inkl. Modul-Manifeste, Go-Tests, vitest) |
| `pnpm test` in web/finanzen | 1620/1620 grün |
| Vokabeltest web/app (mit finanzen) | 23/23 grün |
| Gegenprobe Records-Vokabeltest mit altem `records.go` | rot (115 Befunde), danach zurück |
| `./scripts/browsercheck --module finanzen` (vorher `docker ps`: kein anderer Lauf) | grün, Exit 0, 243 Tests, beide Durchgänge (.cache/browsercheck/20261210T140550Z, 606 s) |

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- **Englisch „role“/„account“ bleiben.** Im Auftrag stand „im Englischen access statt account, function statt role wie im Kern festgelegt“. Der Kern sagt aber im Englischen weiter „Roles“/„accounts“ (`web/app/src/locales/en.json`: nav.roles „Roles“, „Other accounts“; ~460 × role, ~260 × account), und die Regeln in `web/app/src/vocabulary.test.ts`, `core/internal/vocabulary` und `docs/hilfe` sagen ausdrücklich „English keeps role and account“. Damit die Kasse zum Kern passt, habe ich im Englischen nur „board“ (Rechtevergabe) und die Menüwege angeglichen. Eine englische Umstellung auf „function/access“ wäre ein eigener Job für Kern und alle Module.
- „etwa der Vorstand“ (3 Texte, de + en) ist geblieben und als Ausnahme begründet: gemeint ist eine Funktion, die typischerweise „Bestätigen“ hat (Vorgabe `vorstand` der Kasse), keine Rechtevergabe. Ebenso „(Kassenwart, Vorstand, Kassenprüfung)“ in records.go (Beispiele für Inhaber, im Test zugelassen).
- `error.code.too_many_roles` „Höchstens 8 Funktionen je Konto“: Hier ist „Konto“ das Kassenkonto (Teilkasse), also richtig.
- Die Konto-Regel der Kasse ist eng (Wendungen statt jedes „Konto“). Ein neues „dein Konto“ würde auffallen, ein ungewohntes Muster vielleicht nicht – bewusster Kompromiss nach Spec („Ausnahmen für Kassen-/Bankkonto per Muster“).
- Nicht geändert: Namen der E2E-Screenshots und Testtitel in `web/e2e/flows/finanzen*` (z. B. `vos.check('Rollen zuordnen')`). Das sind Bezeichner; die Texte kommen über `t()`, der Browsercheck ist grün. `docs/datenschutz/finanzen.md` und ältere Abschnitte von `docs/finanzen-verfahren.md` sind Entwicklerdoku wie in Etappe 1 und sagen weiter „Konto/Rolle“. Die Tests, die Sätze aus der Doku prüfen, sind grün.
- Modulversion: Die Reihe läuft wie bisher als 2026.11.N weiter (zuletzt 2026.11.78 am 05.12.). Ein neues Image bzw. einen neuen Digest erzeugt erst `scripts/release`; der alte Pin ist deshalb entfernt.

Status: FERTIG
