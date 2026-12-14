# Code-Review Runde 1
Prüfungen: ./scripts/check – nicht ausgeführt (laut Anweisung); build.md nennt es grün mit Protokoll `.cache/check.log`, dazu `pnpm build` und `browsercheck --core` grün.

## Befunde
1. [niedrig] `web/app/src/i18n.ts:8` / Spec „26 Dateien“ – Abweichung 25 statt 26 Dateien. Die Spec zählt sich beim Addieren von „24 EU-Amtssprachen, Englisch und Chinesisch“ (Englisch ist bereits eine der 24 EU-Amtssprachen), die im Build korrekt aufgezählte Liste (24 EU-Amtssprachen inkl. `de`/`en` + `zh-Hans`) ergibt 25 – stimmt mit der Spec-Aufzählung der Codes `bg cs da el es et fi fr ga hr hu it lt lv mt nl pl pt ro sk sl sv` (22) + `zh-Hans` + `de`/`en` = 25 überein. Zählfehler der Spec, nicht des Builds; keine Änderung nötig, aber der Hinweis im `docs/architektur.md`-Text „24 EU-Amtssprachen (darunter Englisch) und Chinesisch“ sollte als verbindliche Klarstellung für Teil b/c übernommen werden, damit „26“ nicht erneut auftaucht.
2. [niedrig] `web/app/src/pages/help.tsx:124` – `key={i}` (Index als React-Key) statt eines stabilen Schlüssels wie `l`. Funktioniert hier, weil `OFFERED` eine feste, geordnete Liste ist und nur gefiltert wird, ist aber fragiler als `key={l}` bei künftigem Umbau. Kein Verhaltensfehler, nur Stil.

## Prüfung gegen die Akzeptanzkriterien
1. 25 Dateien (siehe Befund 1) statt 26, inhaltlich korrekt begründet und dokumentiert; `de.json`/`en.json` unverändert bis auf die neuen `language.<code>`-Einträge, alle anderen `{}`.
2. `scripts/i18ncheck/main_test.go`: tabellengetrieben, je ein Testfall für 1 (`only-de`, `only-en`, `empty-de`), 2 (`unknown-key`, `plural-without-other`), 3 (`placeholder`, `placeholder-de`), 4 (`invalid-json`, `number`, `array`, `unknown-code`, `missing-en`); zusätzlich `valid` mit `pl` (`_few`/`_many` neben `_other`, gültig) und `placeholder` (`{{count}}` vs. `{{anzahl}}`, scheitert) – erfüllt.
3. Gegenprobe mit unbekanntem Schlüssel in `fr.json` laut build.md: Exit 1 mit Datei und Schlüssel – durch `TestCheck`/`unknown-key` abgedeckt, Logik in `main.go` prüft das nach.
4. `i18n.test.tsx`: `['fr','pl']→en`, `['zh-CN']→en` (noch nicht angeboten) bzw. `zh-Hans` sobald `[...OFFERED,'zh-Hans']` übergeben wird, `['zh-TW']→en`, `['de-AT']→de` – alle abgedeckt, inkl. zusätzlicher zh-Variantenfälle.
5. Test „are loaded on demand and fall back to English per key“ und „keep the old texts while loading“ decken Teilübersetzung, Nachladen und flackerfreien Umschalt ab; `build.log` bestätigt eigene Chunks je Zusatzsprache.
6. `settings-menu.tsx` und `club-wizard.tsx` zeigen jetzt `OFFERED` statt `LANGUAGES`.
7. `CONTRIBUTING.md` „Übersetzen“ enthält Format, Dateimaske, Basisdatei, Sprachcode-Stil, Push nur über `weblate`-Branch/PR, Webhook, Lizenz, Regeln zu `de`/`en`, maschinellen Vorschlägen und `OFFERED`-Schwelle (90 %) – vollständig.

## Weitere Beobachtungen
- `scripts/i18ncheck` nutzt nur die Standardbibliothek, tabellengetriebene Tests liegen neben dem Code, passt zu den Go-Konventionen aus `CLAUDE.md`.
- `sourceLanguage()`/`SOURCE_LANGUAGES` begrenzen Kern-Anfragen (Hilfe, Testmail) sauber auf `de`/`en`, ohne dass der Kern alle 25 Sprachen kennen muss – sinnvolle, kleine Erweiterung, keine Überabstraktion.
- Übersetzungen bleiben Fremdinhalt (kein `dangerouslySetInnerHTML`), Prüfwerkzeug lehnt Nicht-String-Werte ab; Sprachwahl bleibt nur im Browser – Vorgaben zu Datenschutz/Sicherheit eingehalten.
- Einziger Commit, Commit-Nachricht auf Englisch, passt zum Umfang des Jobs.

Urteil: OK
