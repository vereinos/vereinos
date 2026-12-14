## Runde 1
Status: FERTIG
Commits: 458b44c Add locale files for all EU languages and an i18n check
Geändert:
- `web/app/src/locales/{bg,cs,da,el,es,et,fi,fr,ga,hr,hu,it,lt,lv,mt,nl,pl,pt,ro,sk,sl,sv,zh-Hans}.json` – Platzhalter `{}`, keine Übersetzungen
- `web/app/src/locales/de.json`, `en.json` – nur `language.<code>` für alle Codes, jeweils Eigenname (in beiden Dateien gleich)
- `web/app/src/i18n.ts` – `LANGUAGES` (alle Codes), `OFFERED = ['de','en']`, `SOURCE_LANGUAGES`/`sourceLanguage()` für Kern-Texte, `isOffered`, `detectLanguage(preferred, offered = OFFERED)` mit zh-Regeln und Rückfall `en`, `loadLanguage()` über `import.meta.glob` (de/en ausgenommen, bleiben fest eingebunden), `fallbackLng: ['en','de']` und `returnEmptyString: false`
- `web/app/src/lib/settings.ts` – gespeicherte Sprache gilt nur, wenn sie in `OFFERED` steht, sonst neu erkennen
- `web/app/src/lib/settings-context.tsx` – lädt eine Sprache erst nach und schaltet dann um (alter Text bleibt stehen); abgebrochene Wechsel greifen nicht mehr
- `web/app/src/main.tsx` – rendert erst, wenn eine gespeicherte Nicht-de/en-Sprache geladen ist (bei Fehler Englisch)
- `web/app/src/components/settings-menu.tsx`, `pages/club-wizard.tsx` – Auswahl zeigt `OFFERED`
- `web/app/src/pages/help.tsx`, `lib/help.ts`, `lib/mail.ts`, `pages/admin-mail.tsx` – Hilfe und Testmail fragen den Kern nur in `de`/`en` (`SourceLanguage`), weil `Language` jetzt alle Codes umfasst; Hilfe-Sprachknöpfe aus `OFFERED`, Fokus-Erhalt über Container statt Einzel-Ref
- `scripts/i18ncheck/` – Prüfwerkzeug (nur Standardbibliothek) mit tabellengetriebenen Tests und `testdata/` je Fehlerfall, dazu ein Test gegen die echten `web/app`-Dateien
- `scripts/check` – `gofmt` auch über `scripts/`, neuer Schritt „i18n“ (läuft ohne pnpm)
- Tests: `i18n.test.tsx` (detectLanguage, Nachladen, Rückfall pro Schlüssel, alter Text während des Ladens, Datei und Name je Code), `lib/settings.test.ts` (fr → en, nicht angebotene gespeicherte Sprache), `app.test.tsx`/`club-wizard.test.tsx` (Auswahl = `OFFERED`); die „ohne fehlende Schlüssel“-Schleifen laufen über `SOURCE_LANGUAGES` statt `LANGUAGES`
- `CONTRIBUTING.md` „Übersetzen“ – Format, Prüfung, Einrichtung von Codeberg Translate, Regeln; `docs/architektur.md` §7 – Hinweis auf Format und Prüfung
Prüfungen: ./scripts/check – grün (Protokoll `.cache/check.log`); ./scripts/browsercheck --core – grün, 32/32 (`.cache/browsercheck-core.log`); `pnpm build`: jede Zusatzsprache ist ein eigener Chunk (`fr-*.js`, `pl-*.js` …, je 0,03 kB), nicht im Haupt-Bundle (`.cache/build.log`); Gegenprobe: unbekannter Schlüssel in `fr.json` → `i18ncheck` Exit 1 mit `web/app/src/locales/fr.json: gibtsnicht: key not in en`
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- **Anzahl Dateien: 25, nicht 26.** Die Spec nennt 22 Codes + `zh-Hans` + `de`/`en` = 25 (24 EU-Amtssprachen inkl. Englisch, plus Chinesisch). „26“ in Spec und Akzeptanzkriterium 1 ist ein Zählfehler; ich habe genau die aufgezählten Codes angelegt. `docs/architektur.md` §7 sagte „24 EU-Amtssprachen, Englisch und Chinesisch“, jetzt „24 EU-Amtssprachen (darunter Englisch) und Chinesisch (vereinfacht)“.
- `returnEmptyString: false` ist nötig, damit leere Texte (wie Weblate sie schreiben kann) auf Englisch fallen; i18next gibt sonst `""` zurück.
- „Test setzt die Liste“ (Kriterium 4) ist als zweiter Parameter `offered` von `detectLanguage` gelöst, nicht als veränderbares globales `OFFERED`.
- Der Test „keep the old texts while loading“ verzögert `./locales/pl.json` per `vi.mock`, prüft deutschen Text und `lang="de"` vor, englischen Text und `lang="pl"` nach dem Laden.
- `i18ncheck`: Zusatz-Pluralformen werden gegen `en` `<basis>_other` auf Platzhalter geprüft; leere Texte in Zielsprachen gelten als unübersetzt (kein Fehler, keine Abdeckung). Abdeckung = nichtleere en-Schlüssel / alle en-Schlüssel, eine Zeile je Sprache inkl. `de`.
- Ohne passende Browser-Sprache gilt jetzt `en` statt `de` (Annahme der Spec); das betrifft z. B. französische Browser beim ersten Besuch.
- Die Weblate-Anleitung (Webhook `https://translate.codeberg.org/hooks/gitea/`, Sprachfilter `^(?!de$).*$`) ist nach bestem Wissen; sie wird erst bei der echten Einrichtung durch einen Menschen geprüft.
