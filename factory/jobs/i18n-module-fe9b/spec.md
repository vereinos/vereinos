# i18n Teil b: Chat, Imkerei und Topbar auf die Struktur von web/app

## Ziel
Seit Teil a (`i18n-sprachen-65bd`) hat `web/app` Platzhalter-Dateien für 25 Sprachen, einen englischen Rückfall und eine Prüfung. `web/chat`, `web/imkerei` und `web/topbar` kennen aber nur `de`/`en`, fallen ohne Treffer auf Deutsch zurück, und die Topbar schreibt Platzhalter als `{x}`. Übersetzer könnten sie deshalb nicht in Codeberg Translate bearbeiten. Nach diesem Job folgen alle vier Oberflächen denselben Regeln, `./scripts/check` prüft sie, und jede Oberfläche wählt bei gleichen Browser-Sprachen dieselbe Sprache.

## Umfang
- **Gemeinsame Spracherkennung** `web/ui/src/lib/languages.ts`, rein, ohne i18next: `LANGUAGES` (25 Codes), `Language`, `isLanguage`, `isOffered(value, offered)` und `detectLanguage(preferred, offered)`. Die Logik wird aus `web/app/src/i18n.ts` verschoben: `zh`/`zh-CN`/`zh-SG`/`zh-Hans*` → `zh-Hans`, `zh-TW`/`zh-HK` → kein Treffer, ohne Treffer `en`. `web/app/src/i18n.ts` importiert von dort und exportiert die Namen weiter, damit sich für die Aufrufer in `web/app` nichts ändert. **Annahme:** Ein Paket statt drei Kopien. Die Liste in `scripts/i18ncheck` bleibt eine eigene Go-Liste, mit Kommentar auf die neue Datei.
- **`web/chat` und `web/imkerei`, jeweils `src/i18n.ts`:** wie `web/app` aufgebaut. Je Paket gibt es ein eigenes `OFFERED = ['de','en']` und die festen Ressourcen `de`/`en`. Alle anderen Sprachen lädt `import.meta.glob` (ohne `eager`) nach. Dazu kommen `loadLanguage(instance, lng, loaders)`, `fallbackLng: ['en','de']` und `returnEmptyString: false`. `main.tsx` bleibt wie bisher (Browser-Sprache, `document.documentElement.lang`). Der Kommentar „Copied from web/chat“ entfällt. Bei Imkerei gilt außerdem: Der Service Worker nimmt alle Dateien aus `dist` in den Vorab-Cache, also auch die nachgeladenen Sprach-Chunks. Damit funktioniert jede Sprache auch offline.
- **Platzhalter-Dateien** `src/locales/<code>.json` mit Inhalt `{}` für die 23 weiteren Codes in `web/chat`, `web/imkerei` und `web/topbar`. `de.json`/`en.json` bleiben inhaltlich gleich, nur in der Topbar ändern sich die Platzhalter. Keine maschinellen Übersetzungen.
- **`web/topbar`** bleibt ohne i18next, denn es ist ein klassisches Skript (`topbar.v1.js`, `nav.v1.js`, IIFE) ohne Chunks.
  - In `de.json`/`en.json` wird `{x}` zu `{{x}}`. `translate` ersetzt nur noch `{{x}}`, auch mit Leerzeichen innen.
  - Die Texte werden per `import.meta.glob(..., { eager: true })` eingebunden. **Annahme:** Das IIFE-Format kann nicht nachladen. Die Texte sind klein (< 1,1 KB je Sprache), deshalb landen alle Sprachen im Skript. Nachladen über `<core>/sdk/` steht unter „Später“.
  - Rückfall je Schlüssel: Sprache → `en` → `de`. Leere Texte zählen als fehlend.
  - `plural` nutzt alle CLDR-Formen von `Intl.PluralRules`, z. B. `_few`. Fehlt eine Form, gilt `_other`.
  - `languageOf` wertet das `lang`-Attribut aus, sonst `<html lang>`, und wählt über `detectLanguage` mit dem `OFFERED` der Topbar (`['de','en']`). Ohne Treffer gilt `en`, bisher war es `de`.
- **`scripts/check`:** `go run ./scripts/i18ncheck web/app/src/locales web/chat/src/locales web/imkerei/src/locales web/topbar/src/locales`. `main_test.go` prüft auch die drei neuen Ordner auf grün, so wie es heute für `web/app` geschieht.
- **`web/e2e/src/i18n.ts`:** Die Ersetzung `{x}` entfällt, es bleibt nur `{{x}}`.
- **Doku:** In `CONTRIBUTING.md` wird „Übersetzen“ ergänzt um die Komponenten `web-chat`, `web-imkerei` und `web-topbar`. Für jede stehen dort Dateimaske, Basisdatei `en.json` und die übrigen Einstellungen wie bei `web-app` (Tabelle statt Wiederholung). Die Aufzählung „folgen“ wird auf Module ohne TypeScript-Oberfläche und Go-Texte gekürzt, `OFFERED` je Paket wird erwähnt. In `docs/architektur.md` Abschnitt 7 werden die vier Ordner genannt statt nur `web/app`.

## Nicht im Umfang
- Gemeinsame Sprachwahl über Ursprünge hinweg: Module laufen auf eigenem Ursprung und sehen `vereinos.settings` der Kern-Oberfläche nicht (siehe „Später“).
- Eine Sprachauswahl in Chat/Imkerei, Go-Texte (Kern, Module), `docs/hilfe`, Modul-Namen im Manifest (`name.de/en`), echte Übersetzungen, Einrichtung in Weblate.

## Akzeptanzkriterien
1. In `web/chat`, `web/imkerei` und `web/topbar` liegen je 25 Dateien unter `src/locales/`. Alle außer `de`/`en` enthalten `{}`. `./scripts/check` ist grün und gibt eine Abdeckung für alle vier Ordner aus.
2. Ein unbekannter Schlüssel in `web/topbar/src/locales/fr.json` oder ein `{count}` statt `{{count}}` in `web/chat/src/locales/de.json` lässt `./scripts/check` mit Exit 1 scheitern, mit Datei und Schlüssel in der Ausgabe.
3. vitest `web/ui`: `detectLanguage(['fr','pl'])` → `en`, `['de-AT']` → `de`, `['zh-CN']` → `zh-Hans` mit `zh-Hans` in `offered`, `['zh-TW']` → `en`. Die bestehenden `detectLanguage`-Tests in `web/app` bleiben grün.
4. vitest chat und imkerei: Die Tests `['fr','pl'] → de` werden auf `en` angepasst. Eine Testsprache mit nur einem von zwei übersetzten Schlüsseln zeigt für den anderen den englischen Text. Nach `pnpm build` steht `fr.json` als eigener Chunk da und nicht im Haupt-Chunk. Bei Imkerei steht der Chunk außerdem in der Dateiliste von `sw.js`.
5. vitest Topbar: `translate('en','profileOf',{name:'A'})` → `Profile of A`. Ein leerer `pl`-Text zeigt Englisch. `plural('pl','chatUnread',3)` nutzt `chatUnread_few`, wenn vorhanden, sonst `_other`. `lang="fr"` → Englisch, `lang="de-AT"` → Deutsch.
6. `./scripts/browsercheck`, `./scripts/browsercheck --module chat` und `./scripts/browsercheck --core` bleiben grün (Browser `de-DE`, Texte unverändert deutsch).
7. `CONTRIBUTING.md` nennt die drei neuen Komponenten mit Dateimaske und Basisdatei.

## Sicherheit & Datenschutz
- Es gibt keine neuen personenbezogenen Daten und keine neuen Speicherorte. Die Sprache kommt aus dem Browser bzw. aus dem `lang`-Attribut und wird nicht an Server gesendet.
- Übersetzungen sind fremder Inhalt. In React wird nichts als HTML gerendert. Die Topbar setzt Texte nur über `textContent`/Attribute, nie über `innerHTML`, das prüft ein Test für einen Text mit `<b>`. Die Prüfung lässt nur Strings zu.
- Modulgrenzen bleiben: Die Topbar kommt weiter vom Kern unter `<core>/sdk/` und lädt keine zusätzlichen Ressourcen. CSP und `connect-src` ändern sich nicht.

## Bedienung
Keine neue Oberfläche. Beim Nachladen bleibt der alte Text stehen, bis die neue Sprache da ist.

## Vorbild
Home Assistant Frontend: je Oberfläche eine Weblate-Komponente mit englischer Basis und Rückfall auf Englisch. Das ist schon in Teil a übernommen und gilt hier für drei weitere Pakete.

## Später
- **Sprache am Konto (Kern-API):** `/api/v1/topbar` liefert die gewählte Sprache mit. Topbar, Chat und Imkerei übernehmen sie dann, und Kern und Module zeigen dieselbe Sprache, auch wenn sie von der Browser-Sprache abweicht. Vorrang: Konto, lokale Wahl, Browser.
- Topbar-Sprachen von `<core>/sdk/locales/` nachladen, wenn das Skript durch Übersetzungen merklich wächst.
- Teil c: Go-Texte des Kerns und der Module, `docs/hilfe`, Modul-Namen im Manifest für alle Sprachen.
- `OFFERED` aus der Abdeckung der Prüfung ableiten, statt die Liste von Hand zu pflegen.
