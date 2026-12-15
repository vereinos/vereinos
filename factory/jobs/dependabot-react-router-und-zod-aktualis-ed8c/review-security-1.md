# Security-Review Runde 1
## Befunde
Keine.

## Ohne Befund geprüft
- Lieferkette, `web/pnpm-lock.yaml`: In der Lock-Datei ändern sich nur `react-router` (7.18.4 auf 7.18.7, sechs Importer) und `zod` (3.25.76 auf 4.6.7), außerdem der Snapshot-Schlüssel von `@hookform/resolvers` (Peer jetzt `zod@4.6.7`). Neu ist nur der optionale Peer `@types/react` von react-router 7.18.7; der hängt dort an der schon vorhandenen Version 19.3.0. Es gibt kein neues Paket, keine neue transitive Abhängigkeit und keine `overrides`. Die Abhängigkeiten von react-router bleiben `cookie` 1.1.1 und `set-cookie-parser` 2.7.2. zod 4.6.7 hat keine Abhängigkeiten. `grep -E "react-router@7\.18\.4|zod@3\."` findet nichts.
- Integritätswerte: Beide `sha512` stimmen mit `npm view <paket>@<version> dist.integrity` aus der Registry überein. Die installierten `package.json` haben keine `install`-, `postinstall`- oder `prepare`-Skripte. Die Lizenz bleibt MIT (EUPL-kompatibel). `pnpm install --frozen-lockfile --offline` läuft durch, die Supply-Chain-Policies von pnpm sind erfüllt.
- Behobene Meldungen (GitHub Advisory API): GHSA-2rq8-3rm6-2w8f und GHSA-qhgm-jj2j-75wj betreffen react-router `>= 7.0.0, < 7.18.5` und sind ab 7.18.5 behoben. GHSA-mrhx-c7xc-m3w5 betrifft zod `< 4.6.6` und ist ab 4.6.6 behoben. Die neuen Versionen 7.18.7 und 4.6.7 liegen darüber, alle drei sind also behoben. In der Lock-Datei bleibt keine verwundbare Version zurück.
- zod ohne JIT, CSP: Der Diff fügt nirgends `unsafe-eval` hinzu. `modules/imkerei/internal/webui/webui.go:47` und `core/internal/ingress/proxy.go:59` bleiben unverändert streng. `z.config({ jitless: true })` sitzt in `web/imkerei/src/zod-config.ts` und wird als erster Import in `main.tsx` geladen; die Reihenfolge sichert ein Test ab. Gegen den Quelltext von zod 4.6.7 geprüft:
  - `allowsEval` in `v4/core/util.js:219-222` gibt unter `jitless` `false` zurück, ohne `new Function` aufzurufen.
  - `schemas.js:1194-1196` schaltet damit den JIT-Pfad ab.
  - Ein weiteres `new Function` gibt es nur in `compile.js:180`, hinter der ausdrücklichen API `compile()`/`withParser`. Die Imkerei nutzt diese API nicht.
  - `zod-config.test.ts` läuft grün (2/2) und belegt, dass `Function` nicht aufgerufen wird.
  - Wäre die Konfiguration zu spät geladen, ginge das sicher aus: Die CSP blockiert den Aufruf, zod fängt das ab und prüft ohne JIT weiter. Es bliebe nur eine CSP-Meldung, keine Lücke.
- Formularprüfung: zod läuft nur im Browser als Komfortprüfung. Die Grenzen prüft weiter der Server (`internal/api/inspections.go`). Die Typänderung in `inspection-form.tsx` ändert die Laufzeit nicht.
- `packaging/module-images.json = {}`, alle Pins leer: Das geht sicher aus. Katalogeinträge ohne `image.json` haben `pin == nil`, und Installation (`supervisor.go:496`), Update (`update.go:260`) und Transport (`transport.go:186`) lehnen sie mit `CodeNotPinned` ab. Nur mit `--no-pull` geht es trotzdem, und das ist nur für die Entwicklung gedacht. `UpdateAvailable` ist ohne Pin `false` (`catalog.go:455`). Images werden also nie über ein veränderliches Tag ohne Digest gezogen. Ein ungepinnter Paketeintrag übernimmt einen Pin nur aus dem signierten Katalog und nur bei gleicher Version und gleichem Manifest (`signedcatalog.go:510-515`). Das ist dasselbe Vorgehen wie in Commit dd2bb2c41. `scripts/release` schreibt die Pins beim nächsten Release neu.
- Modulversionen 2026.12.0: Sie sind höher als alle bisherigen Versionen (2026.11.11 bis 2026.11.79), der Update-Pfad läuft also vorwärts und nicht zurück. Ein Paketeintrag kann nicht hinter eine installierte Version zurückfallen. `mcptool_test.go` ist nur an die neue Manifest-Version angepasst. Rechte, Endpunkte, Egress und Ressourcen der Manifeste bleiben unverändert (der Diff ändert nur das Feld `version`).
- Zugriff, Modulgrenzen, DSGVO, Geheimnisse, Härtung: Es gibt keine neuen Endpunkte, Rechte, Daten, Logs oder Schlüssel. Container, Header und Fehlermeldungen bleiben unverändert.

Urteil: OK
