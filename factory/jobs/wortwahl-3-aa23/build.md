# Build wortwahl-3-aa23 (Wortwahl Etappe 3: übrige Module)

## Runde 1
Status: FERTIG
Commits: 4799591af modules: say Funktion, Zugang and Freigabe like the core

Geändert:
- `web/spenden/src/locales/de.json` (7 Texte) – „Funktion für Hinweise zum Bescheid“; Hinweis: „dann geht die Erinnerung … an die Funktion mit der Kennung „vorstand““ (so steht es auch in der Hilfe; Vorgabe `vorstand` des Moduls), „Kennung einer Funktion“; `unknown_role` „Diese Funktion gibt es im Verein nicht …“; „Mitglieder mit/ohne Zugang“ (2 Texte); „frag … die Administration deines Vereins“ statt „den Vorstand“ (2 ×).
- `web/spenden/src/locales/en.json` (3) – „ask the administration of your club“ statt „the board“ (2 ×), roleHint „goes to the role with the ID “vorstand”“.
- `web/chat/src/locales/de.json` (15) – „Rolle(n)“ → „Funktion(en)“, „Rollengruppe“/„Gruppe für eine Rolle“ → „Gruppe für eine Funktion“, „Deine Funktionen“, „Funktion: {{role}}“. Englisch unverändert (role bleibt).
- `web/beitraege/src/locales/{de,en}.json` – „mit deinem Zugang protokolliert“ (wie die Hilfe schon sagt), 2 × „frag die Administration deines Vereins“ / „ask the administration of your club“. Bankkonten („Konto erloschen“, „Mitglied, dem das Konto gehört“ …) bleiben.
- `web/imkerei/src/locales/de.json` (14) – Offline-Warteschlange: „anderen Zugang“, „Einträge eines anderen Zugangs“, „Mit dem vorigen Zugang anmelden“ usw. (10 Texte); „Unter Mein Zugang → Meine Helfer“ (Menüname aus web/app `auth.account.title`); Freigabe am Stand: „Freigabe von {{name}}“, „Freigabe … geändert“, Überschrift „Freigabe“. DATEV-Konten bleiben. Englisch „Account → My helpers“ passt schon zum Kern.
- `modules/*/…records` (nur `De`): spenden `internal/api/records.go` (≈ 40 Ersetzungen: „Zugänge mit dem Recht …“, „welcher Zugang“, „Kennung des Zugangs (sub)“, „der Kern den Zugang löscht“, „Funktionsverzeichnis“, „Funktion für Benachrichtigungen“), chat `internal/vos/records.go` (17 Texte: Zugänge, „Gruppe für eine Funktion“, „Funktionsverzeichnis“; „Mitgliedschaften: Gespräch, Leitung oder Mitglied, …“ statt „Rolle“, weil dort die Rolle im Gespräch gemeint ist), beitraege `internal/api/records.go` (≈ 30; Kontoinhaber, Vereinskonto und „Hinweise auf Konto“ der Kasse bleiben), imkerei `internal/api/vos.go` (≈ 20: Zugang; „Helfer mit der Freigabe Bearbeiten (EDITOR)“, „Art der Freigabe (Ansehen oder Bearbeiten)“, „Freigabe (eigener Stand, Ansehen oder Bearbeiten)“; beim Ableger „Seite der Teilung (Muttervolk oder Ableger)“ statt „Rolle“). Fristen, Zwecke, Empfänger unverändert.
- `modules/{spenden,chat,beitraege,imkerei}/internal/…/records_vocabulary_test.go` (neu) – wie finanzen: alle deutschen Texte von `/vos/records` (chat: `Records()`), Regeln Rolle (ohne „Kontrolle“), Konto (chat/spenden: jedes; beitraege/imkerei: nur Zugangs-Wendungen), Vorstand nur als Beispiel in Klammern; je ein Tabellentest der Prüffunktion.
- `modules/beitraege/internal/printout/lists.go` (+ Test) – Spaltenkopf der Prüfprotokoll-Liste/CSV „Konto“ → „Zugang“ (dort steht die Kennung des Zugangs).
- `web/app/src/vocabulary.test.ts` – prüft jetzt per `import.meta.glob` alle `web/*/src/locales/{de,en}.json`; Tabelle `SURFACES` mit eigenen Regeln/Ausnahmen für web/app, finanzen, beitraege, imkerei, sonst allgemeine Regeln ohne Ausnahmen (topbar, spenden, chat, künftige Module). Test, dass alle 7 Oberflächen in de/en erfasst sind und keine `SURFACES`-Zeile verwaist. `TREASURY_RULES` → `MONEY_RULES` (Kasse, Beiträge, Imkerei) mit zusätzlichen Zugangs-Wendungen („anderen/vorigen Konto(s)“, „mit/ohne Konto“, „Konto →“). Rolle-Regel `/(?<!kont|sc)rolle/i`, weil „Schnellkontrolle“ und „scrollen“ sonst treffen. Ausnahmen Imkerei en (4): „bottom board“/Windel beim Milbenfall.
- `docs/hilfe/vocabulary_test.go` – letzte keptPhrase eines Modultexts („Rolle für Hinweise zum Bescheid“) entfernt, Kommentare angepasst; `docs/hilfe/de/spenden.md` zitiert „Funktion für Hinweise zum Bescheid“.
- vitest der Module (spenden 2, chat 2, imkerei 6 Dateien) auf die neuen Texte; `web/e2e/flows/chat/rollengruppe.spec.ts` Kommentar.
- Versionen: spenden 2026.11.20 → **2026.11.21**, chat 2026.11.10 → **2026.11.11**, beitraege 2026.11.24 → **2026.11.25**, imkerei 2026.11.21 → **2026.11.22** (`module.json`, je eine README-Zeile „Wortwahl Etappe 3“; `imkerei/internal/api/mcptool_test.go` prüft die Version mit). `packaging/module-images.json`: alle vier alten Pins entfernt, die Datei ist jetzt `{}` (kanonische leere Form laut `packaging/pins_test.go`); das nächste Release schreibt die neuen.

Prüfungen:

| Prüfung | Ergebnis |
| --- | --- |
| `./scripts/check` | grün („all checks passed“) |
| vitest | app 3452, spenden 475, chat 272, beitraege 535, imkerei 2274, finanzen 1620 – alle grün |
| Go-Tests der vier Module inkl. neuer Records-Vokabeltests | grün |
| `./scripts/browsercheck --module spenden/chat/beitraege/imkerei` (jeweils erst gestartet, als `docker ps` keinen `vos-bc-*` mehr zeigte) | alle Exit 0 (.cache/browsercheck/20261210T145250Z, …150434Z, …150612Z, …150825Z) |

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- **Englisch** behält „role“/„account“ wie der Kern (Begründung wie Etappe 2); geändert sind nur „board“ (Rechtevergabe) und der Hinweis zur Vorgabe-Funktion der Spenden. Imkerei en „Role of …“ bleibt deshalb ebenfalls.
- **Spenden-Hinweis:** „an die Funktion mit der Kennung „vorstand““ statt „an den Vorstand“ – sachlich genauer (es ist die Vorgabe `DefaultNotifyRole = "vorstand"`), passt zur Hilfe („Funktion `vorstand`“).
- **Chat-Kurzlabel:** `list.roleGroup` (aria-label des Symbols) und `history.roleGroup` heißen jetzt „Gruppe für eine Funktion“ statt „Rollengruppe“ – länger, aber wie Spec vorgibt; Browsercheck 360 px grün.
- **Imkerei-Ableger:** „Rolle (Muttervolk oder Ableger)“ war keine Personenrolle; neu „Seite der Teilung“, damit der Records-Test ohne Ausnahme auskommt. Inhalt unverändert.
- **Konto-Regel** für Geldoberflächen bleibt eine Wendungsliste (Kompromiss wie Etappe 2): ungewohnte neue Zugangs-Wendungen mit „Konto“ fielen dort evtl. nicht auf.
- Nicht geändert: Namen von `vos.check(...)`-Schritten in E2E-Specs (Bezeichner, wie Etappe 2), Entwicklerdoku (`docs/datenschutz/*.md`, `docs/konzept-*.md`, Modul-READMEs außer der Standzeile), Mandatstext/Vorabankündigung in `beitraege/internal/printout` („von meinem Konto“ = Bankkonto).
- `factory/backlog.md` nicht angefasst.

Status: FERTIG
