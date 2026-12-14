# Code-Review Runde 1
Prüfungen: ./scripts/check – grün (erneut gelaufen, "all checks passed")
## Befunde
1. [niedrig] web/beitraege/src/coreclub.test.tsx:291 – AK 4 verlangt eine leere Region bei gleichem Namen und bei `name: null`. Geprüft wird nur `name: null`; im Test für gleichen Namen fehlt `differsRegion(...)?.textContent === ''`. → eine Zeile im Test für gleichen Namen ergänzen.
2. [niedrig] web/beitraege/src/coreclub.test.tsx (neuer Test „short hint“) – prüft `prefilled` über den Schlüsseltext und `toContain`. Der Kernsatz-Test von AK 6 ist damit erfüllt, aber der Text kommt aus derselben i18n-Quelle. Das fängt Wortlautänderungen nur über die `toContain`-Teile („Weiter“/Next, Anschrift/IBAN) ab. Das reicht, nur zur Kenntnis.
## Beantwortete Schwerpunkte
- `decodeClubName`: Regel identisch zu `store.validText` (IsControl oder Cf), Rückgabe `""` ohne Fehler, also keine Pause und keine Warnung. Der leere Name wird wie ein guter Name gecacht (`TestClubNameUnsafe` prüft Log leer und Neuabruf nach `ClubMaxAge`). Richtig und wie spenden.
- `api/coreclub_test.go`: Die zwei Fälle „control character“ und „format character“ erwarten jetzt `null`. Das ist eine gewollte Verhaltensänderung, denn AK 1 verlangt `{"name":null,"fits":false}` für Steuer- und Formatzeichen. U+200B kam dazu. Gültige Namen, auch „TSV <Muster> & Co“, bleiben unverändert.
- `Field`/`liveHint`: Die Region steht ab dem ersten Rendern im DOM. Ohne Hinweis ist sie leer, hat keine id und erscheint nicht in `aria-describedby`. `empty:sr-only` und `break-words` sind gesetzt. Ohne `liveHint` bleibt das Verhalten bis auf `break-words` gleich. Am Namensfeld steht vor der Antwort `nameHint`, der Wechsel zu `prefilled` geschieht im selben Element. Der Test deckt das ab: dasselbe Element, `aria-describedby` zeigt darauf.
- `setup.tsx` `differsId`: Das `<p>` steht immer im DOM, ist `aria-live="polite"` und `empty:sr-only`. Der Inhalt ist `{differs && …}`, also bei `false` wirklich leer, ohne Leerraum-Textknoten. Der Knopf erscheint nur bei `differs && fits` und hat `aria-describedby`. Passt zu AK 3.
- vitest-Fälle: aussagekräftig. Sie prüfen dasselbe Element vor und nach `holdOnly`, den Text, den Knopf und `aria-describedby`. Dazu kommen en-Fälle und der Test auf die Grenze.
- `mandates.test.tsx`: `HOLDER_NAME_MAX` statt `CREDITOR_NAME_MAX` ist richtig. Der Test prüft den Kontoinhaber (Mandatsdialog), und `mandates.tsx` nutzt dieselbe Konstante (`lib/limits.ts`, 70). Die Spec-Abweichung ist sinnvoll. Die `grep`-Prüfung aus AK 5 findet nichts.
- Texte: Wortlaut de und en entspricht Option B der Spec (Maintainer 2026-11-30), wie sie dort steht. README und `module.json` (2026.11.20) sind angepasst. Keine Befunde zu Stabilität, Ressourcen oder Konventionen.
- Nicht selbst gelaufen: `./scripts/browsercheck` (Builder meldet 48/48).
Urteil: OK
