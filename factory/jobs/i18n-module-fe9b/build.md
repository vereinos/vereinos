## Runde 1
Status: FERTIG
Commits: 406b3d1 i18n: chat, beekeeping and top bar follow web/app
Geändert:
- `web/ui/src/lib/languages.ts` (+ Test) – gemeinsame, reine Spracherkennung: `LANGUAGES`, `Language`, `isLanguage`, `isOffered`, `detectLanguage` (zh-Regeln, Rückfall `en`), aus `web/app` verschoben
- `web/app/src/i18n.ts` – importiert von dort, exportiert `LANGUAGES`/`Language`/`isLanguage` weiter; `isOffered`/`detectLanguage` behalten ihren Standard `OFFERED`, für Aufrufer ändert sich nichts
- `web/chat/src/i18n.ts`, `web/imkerei/src/i18n.ts` – wie `web/app`: eigenes `OFFERED`, feste `de`/`en`, übrige Sprachen per `import.meta.glob` nachgeladen, `loadLanguage`, `fallbackLng: ['en','de']`, `returnEmptyString: false`; Kommentar „Copied from web/chat“ entfällt; `main.tsx` unverändert
- `web/{chat,imkerei,topbar}/src/locales/<code>.json` – 23 Platzhalter `{}` je Paket
- `web/topbar/src/i18n.ts` – alle Sprachen per eager glob, `OFFERED`, `languageOf` über `detectLanguage` (ohne Treffer `en`), `translate` nur `{{ x }}`, Rückfall je Schlüssel Sprache → en → de (leer = fehlend), `plural` mit allen CLDR-Formen und Rückfall auf `_other`
- `web/topbar/src/locales/{de,en}.json` – `{x}` → `{{x}}`
- `web/topbar/src/i18n.test.ts` (neu), `topbar.test.ts` – Tests für translate/plural/languageOf; Test „Text mit `<b>` landet als Text, nie als HTML“; Label-Regex auf `{{x}}`
- `web/chat/src/i18n.test.tsx`, `web/imkerei/src/i18n.test.tsx` – `['fr','pl'] → en`, `[] → en`, `['de-AT'] → de`; Datei je Sprache; Nachladen mit einem übersetzten, einem leeren und einem fehlenden Schlüssel → Englisch; echte Platzhalterdatei; Bildschirm-Tests laufen über `OFFERED` statt `LANGUAGES`
- `web/imkerei/src/quantities.test.tsx` – Typ der Testsprache auf `de`/`en` eingeengt (sonst Typfehler, da `Language` jetzt 25 Codes hat)
- `web/e2e/src/i18n.ts` – nur noch `{{x}}`
- `scripts/check` – i18ncheck über alle vier Ordner; `scripts/i18ncheck/main.go` Kommentar verweist auf `web/ui/src/lib/languages.ts`; `main_test.go` `TestCheckWebLocales` prüft app, chat, imkerei, topbar
- `CONTRIBUTING.md` („Übersetzen“: Pakete, Tabelle der vier Komponenten mit Dateimaske/Basisdatei, gemeinsame Einstellungen, `OFFERED` je Paket), `docs/architektur.md` Abschnitt 7 (vier Ordner, gemeinsame Erkennung)
Prüfungen:
- `./scripts/check` – grün (`.cache/check.log`; ui 63, topbar 144, chat 168, app 985, imkerei 1428 Tests; Abdeckung für alle vier Ordner)
- `./scripts/browsercheck` (Imkerei) – grün 80/80; `--module chat` – grün 8/8; `--core` – grün 32/32 (`.cache/browsercheck-*.log`)
- `pnpm build` (`.cache/build.log`): `fr-*.js` ist in app, chat und imkerei ein eigener Chunk (0,03 kB), nicht im Haupt-Chunk; `/assets/fr-….js` steht in `FILES` von Imkereis `sw.js` (der Service Worker nahm schon alle Dateien aus dem Build, keine Änderung nötig). `topbar.v1.js` 22,66 kB, enthält alle Sprachen.
- Gegenprobe Kriterium 2 (`.cache/i18ncheck-negative.log`, danach zurückgesetzt): `web/topbar/src/locales/fr.json: gibtsnicht: key not in en` und `web/chat/src/locales/de.json: list.unread_one: placeholders [], en has [count]`, Exit 1
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- `detectLanguage`/`isOffered` in `web/ui` verlangen `offered` ausdrücklich (kein versteckter Standard); jedes Paket bindet sein `OFFERED` als Standard in einem dünnen Wrapper. Die ui-Tests rufen daher `detectLanguage(['fr','pl'], ['de','en'])`.
- `isLanguage` wird in chat/imkerei nicht weiter exportiert, weil es dort niemand nutzt.
- Topbar-`plural`: Hat die Sprache gar keinen Text für die Basis, nimmt es Englisch mit den englischen Pluralregeln (sonst stünde für 1 „1 unread chat messages“). Hat sie `_other`, aber nicht die passende Form, gilt ihr `_other`.
- `loadLanguage` ist in app, chat und imkerei dreifach vorhanden, weil `web/ui` laut Spec ohne i18next bleibt.
- `nav.v1.js` bindet über `i18n.ts` ebenfalls alle Sprachen ein (18,88 kB).
- Der Typfehler in `quantities.test.tsx` war eine Folge von `Language` mit 25 Codes, keine Verhaltensänderung.
