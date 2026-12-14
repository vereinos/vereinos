# Code-Review Runde 1
Prüfungen: ./scripts/check – grün (`# skipped 0`, `# fail 0`, "all checks passed")

## Geprüfte Punkte des Builders
1. Modulversionen: stimmt. Die vier Modul-Dockerfiles (chat, imkerei, spenden, beitraege) kopieren von web/topbar nur `package.json`; `Dockerfile.inputs` listet ebenfalls nur diese Datei (web/ui nur `src`). Geändert sind `web/topbar/src` und Locales, `web/topbar/package.json` und `web/ui` nicht. Inhalt, SOURCE_DATE_EPOCH und Digest der Images ändern sich also nicht, die Pins (chat 2026.11.9, imkerei 2026.11.20) bleiben gültig.
2. `topbar.Rights` mit `HasMember`: sauber. Compile-Zeit-Prüfung statt Typ-Assertion, `roles.Service` erfüllt beides (`var _`-Zusicherung). Alle Fakes sind angepasst, denn vet und Tests sind grün. Fehler bei der Mitgliedsprüfung ergeben leeres `selfService` (nie null) und eine Warnung ohne Konto-ID, nicht 500. Die Prüfung läuft nur, wenn ein ausgeliefertes Modul das Feld hat, und höchstens einmal je Anfrage. `SelfServiceVisible` ist fail-closed und die einzige Stelle der Regel.
3. Fixture `meinbereich` in jedem Testkern-Lauf: Es kommt nur eine zusätzliche Kachel in der Rasterzeile „Für mich“ für Mitglieder (anna/ida/kai) dazu. Das Fixture-Recht hält niemand, die ID kollidiert mit keinem Modul (Test), ein gleichnamiges Modul unter Test ersetzt die Fixture. Das Fixture beeinflusst `modules` und `groups` nicht. Der Leerhinweis „Noch keine weiteren Apps“ entfällt dadurch bei Mitgliedern ohne Apps. Das ist für eigene Abläufe harmlos, weil keiner auf diesen Text als Dauerzustand setzen sollte. Der Builder meldet `--module spenden`, `--module finanzen` und `--core` grün. Es ist keine Abhängigkeit zwischen Abläufen zu erkennen.
4. Zusammengelegte Absätze in `docs/hilfe/{de,en}/module.md`: Der Text ist wortgleich und vollständig erhalten, nur die Absatzgrenze vor „Im Assistenten …“ / „In the wizard …“ entfällt. Der neue Abschnitt „Für mich“ (`#fuer-mich`) und die Ergänzung im Update-Vergleich sind in de und en gleichwertig.

## Befunde
1. [niedrig] web/topbar/src/data.ts:11 – Eine unbeteiligte Leerzeile wurde entfernt (reines Diff-Rauschen). → Kann bleiben oder zurückgenommen werden, ohne Folgen.
2. [niedrig] web/app/src/lib/desk.ts (`TileData`) – Die Kachel „Für mich“ nutzt `list` mit leerem `title`/`url` als Sonderfall. Das ist dokumentiert und in `desk-tiles.tsx` abgefangen, aber implizit. → Akzeptabel, weil es die vorhandene Darstellung wiederverwendet (so verlangt es die Spec). Eine explizite Variante wäre nur mehr Code.

Abgedeckt: AK1/2 (Tabellentest Manifest, `vos module validate`, alle `modules/*`), AK3 (Supervisor-Tests), AK4 (access-Tabellentest), AK5/6 (topbar-Tests inkl. `HasMember` nicht aufgerufen), AK7/8 (vitest in topbar und app), AK9 (Testkern-Test), AK10/11 (Browserablauf `sdk/selfservice`, laut Bericht grün), AK12 (check grün, Doku vorhanden). Der Contract `topbar.v1.json` ist nur additiv erweitert. Konventionen (Standardbibliothek, slog ohne personenbezogene Daten, i18n de/en, englische Kommentare) sind eingehalten. Ich habe die Browserläufe nicht selbst wiederholt (Docker, siehe Bericht).

Urteil: OK
