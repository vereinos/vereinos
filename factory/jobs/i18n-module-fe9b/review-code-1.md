# Code-Review Runde 1
Prüfungen: ./scripts/check – grün (laut `.cache/check.log`, nicht erneut ausgeführt wie vorgegeben; Abdeckung für `web/app`, `web/chat`, `web/imkerei`, `web/topbar` jeweils ausgegeben, `de`/`en` 100 %, alle anderen 0 %)

## Befunde

Keine Befunde hoch/mittel.

Stichproben, alle unauffällig:
- `web/ui/src/lib/languages.ts` enthält die verschobene, reine Logik (`LANGUAGES`, `isLanguage`, `isOffered`, `detectLanguage`) exakt mit den zh-Regeln aus der Spec; `web/app/src/i18n.ts` importiert und reicht weiter, ohne dass sich für Aufrufer etwas ändert.
- `web/chat/src/i18n.ts` und `web/imkerei/src/i18n.ts` folgen `web/app` 1:1 (eigenes `OFFERED`, feste `de`/`en`, `import.meta.glob` ohne `eager` für den Rest, `loadLanguage`, `fallbackLng: ['en','de']`, `returnEmptyString: false`); der Kommentar „Copied from web/chat“ ist weg.
- Je 23 Platzhalterdateien `{}` in `web/chat`, `web/imkerei`, `web/topbar`; `de.json`/`en.json` inhaltlich unverändert bis auf die Topbar-Platzhalter `{x}` → `{{x}}`.
- `web/topbar/src/i18n.ts`: `translate` ersetzt nur `{{\s*x\s*}}` (auch mit Leerzeichen), `plural` nutzt alle CLDR-Formen mit Rückfall auf `_other` und, fehlt die Basis ganz, auf Englisch mit dessen Pluralregeln; `languageOf` fällt ohne Treffer auf `en` (vorher `de`), `OFFERED = ['de','en']`.
- `scripts/check` ruft `i18ncheck` für alle vier Ordner auf; `main_test.go` hat `TestCheckWebLocales` mit Unterläufen für `app`/`chat`/`imkerei`/`topbar`; der Go-Listenkommentar verweist auf `languages.ts`.
- `web/e2e/src/i18n.ts` akzeptiert nur noch `{{x}}`.
- Tests decken die Akzeptanzkriterien ab: `web/ui/src/lib/languages.test.ts` deckt Kriterium 3 exakt (inkl. `zh-TW`→`en`, `zh-Hans` mit `zh-Hans` in `offered`); `web/chat`/`web/imkerei` `i18n.test.tsx` prüfen `['fr','pl']→en`, Teilübersetzung mit leerem Schlüssel → Englisch, sowie die reale Platzhalterdatei; `web/topbar/src/i18n.test.ts` und `topbar.test.ts` prüfen `translate`, leerer `pl`-Text → Englisch, `plural` mit `_few`, `lang="fr"`/`"de-AT"`, und dass ein Text mit `<b>` nie als HTML landet (`textContent`, kein `<b>` im Shadow-DOM).
- `.cache/build.log` zeigt `fr-*.js` als eigenen, winzigen Chunk in app/chat/imkerei statt im Haupt-Chunk; `modules/imkerei/internal/webui/static/sw.js` enthält `fr-DOwCrGXH.js` in der Dateiliste – Kriterium 4 erfüllt, auch offline.
- `CONTRIBUTING.md` nennt die drei neuen Komponenten tabellarisch mit Dateimaske und Basisdatei, `OFFERED` je Paket; `docs/architektur.md` Abschnitt 7 nennt die vier Ordner und die gemeinsame Spracherkennung.
- Keine Lücken zu Konventionen (Englisch im Code, `docs/` Deutsch, keine `innerHTML`-Nutzung, keine neue Abhängigkeit).

Urteil: OK
