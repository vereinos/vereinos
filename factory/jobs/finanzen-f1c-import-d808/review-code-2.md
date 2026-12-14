# Code-Review Runde 2
Prüfungen: ./scripts/check – grün (eigener Lauf auf 3e0a0d2d, Exit 0, „✓ all checks passed“, finanzen-Oberfläche 1541 Tests; Log [geschwärzt]). Browsercheck nicht gestartet (Vorgabe; Bericht 20261204T103624Z laut build.md).

## Befunde
1. [niedrig] docs/finanzen-verfahren.md:565 – „Liegen die passenden Zeilen einer Seite auf verschiedenen Konten … `transfer_ambiguous`; dann hilft ein Gegenkonto je Zeile“ stimmt meist nicht. Mit eigener Probe: Kasse→Bank und Sparbuch→Festgeld, Kasse→Bank und Sparbuch→Bank sowie die Kette Kasse→Bank→Sparbuch (gleicher Tag und Betrag) bleiben auch mit Gegenkonto auf jeder Zeile viermal `transfer_ambiguous`. Ein Gegenkonto hilft nur, wenn eine Zeile danach zu keiner Zeile der anderen Seite mehr passt (Testfall „counter decides“). Der Ausweg, der immer geht (nachgestellt): die Einnahmezeilen per `lines` auf `skip`, jede Ausgabezeile mit ihrem Gegenkonto. Das Verhalten selbst ist sicher (lauter Fehler, nichts gebucht). → Satz entsprechend ersetzen, am besten zusammen mit den Versionsstellen beim Merge; F2b-ii nicht den jetzigen Wortlaut als Hilfetext übernehmen lassen.
2. [niedrig] modules/finanzen/internal/store/store.go:79 – Die exportierte Option `ImportHook` sagt nicht, dass sie nur für Tests ist (nur das private Feld sagt es). Gesetzt wird sie nur in `api/imports_test.go`. → „tests only“ ergänzen.
3. [niedrig] modules/finanzen/internal/api/imports_test.go:693–702 – Scheitert eine Prüfung vor `close(release)`, bleibt die erste Vorschau im Haken hängen (mögliches Hängen beim Aufräumen statt klarer Meldung); ebenso `<-entered`, falls die erste Vorschau den Haken nie erreicht. → `release` per `defer`/`sync.OnceFunc` schließen. Betrifft nur den Fehlerfall des Tests.

## Geprüft
- **`pair`** (mapping.go, durchgerechnet und mit eigener Probe in einer Kopie): `fits` verlangt A ≠ B und passende Gegenkonten in beiden Richtungen. Bei je einem Konto pro Seite passt tatsächlich jede Ausgabe zu jeder Einnahme (Gegenkonto leer oder das eine andere Konto), die Dateireihenfolge ist also zulässig. Rest: mit Gegenkonto gebucht, ohne `transfer_unpaired`. Unpassende Gegenkonten werden nie still ersetzt. Abhebung und Einzahlung auf einer Kasse mit Gegenkonto Bank ergeben zwei Umbuchungen, ohne Gegenkonto `transfer_same_account`. Gemischt (Kasse −50, Kasse +50, Bank +50): Paar Kasse→Bank, Kasse +50 `transfer_same_account`. Zwei Ausgaben, nur die erste mit Gegenkonto, eine Einnahme: erste gepaart, zweite `transfer_unpaired` (Dateireihenfolge laut Spec, sichtbar). `transfer_ambiguous` nur bei mehreren Konten auf einer Seite. Runde-1-Befunde 1 und 2 behoben, Tabellenfälle prüfen Verhalten.
- **Musterdateien:** `TestSamples`, `TestImportGolden` (53 Einträge) und `TestImportPerAccount` (Endbestände 585,96 / 9.673,05) grün, auch dreimal wiederholt.
- **Bremse:** `TryLock` nach der Eingabeprüfung, `defer Unlock` direkt danach, also frei bei jedem Rückweg einschließlich Fehler, Zeitlimit und Panic. Gilt für Vorschau und Übernahme; `429 import_busy` mit `Retry-After: 5`. `ImportHook` ist außerhalb von Tests nirgends gesetzt. `TestImportBusy` prüft 429, Lesen daneben und Freigabe; die in build.md genannte Grenze (Leserouten mit Immediate-Transaktion warten) steht auch im Testkommentar. `TestImportAtomic` akzeptiert 201 + 409/429 (sortiert) und verlangt weiter genau einen Import mit 53 Einträgen; keine Abschwächung der Zusage.
- **Zeitlimit:** 12 s, unter den 15 s des Proxys, in Konstante, README und Abschnitt 18 gleich; keine Reste von „20 s“ zum Import.
- **Beträge-Parser:** die 13 neuen Fälle passen zum Code. Weiter lesbar (nachgestellt): `1.234,56`, `1 234,56`, `- 5,00 €`, `-5,00 €`, `€ -5`, `EUR -5`, `-1.234,56 EUR`, `1.234 €`, `0,00 €`, `00,50`, `-0,50`. Neu abgelehnt sind nur Leerraum außerhalb von Dreiergruppen und eine führende Nullgruppe. `+12` ergibt `formula`, `-€ 5`, `- € 5` und `- €` ergeben `invalid_amount`; alle vier waren schon vor 3e0a0d2d so (`+` ist laut Spec Formelzeichen), also keine neue Ablehnung. Musterdateien ohne neue Fehler.
- **README-Fehlercodes:** `import_busy` an beiden Routen und in der neuen Liste der Antwortcodes; die Liste deckt die Antworten der Importrouten ab (dazu die allgemeinen `invalid`/`too_large`, oben genannt bzw. modulweit).
- **Merge 819c2756 (`--cc`):** Konfliktauflösung in Änderungsverzeichnis (.74 vor .76) und `module.json` (.76) in Ordnung.

## Merge mit main (3a397f3d)
Probemerge (`git merge-tree`): zwei Konflikte.
- `docs/finanzen-verfahren.md` ab Zeile 638 (Änderungsverzeichnis): beide Zeilen behalten, 2026.11.75 „Kleinkorrektur“ (main) vor 2026.11.76 F1c.
- `modules/finanzen/module.json` Zeile 3: `2026.11.76` behalten.
- `modules/finanzen/README.md` mergt automatisch; Migration `0031_imports.sql` ist auf main weiter frei.

Versionsstellen (kein Befund, beim Merge angleichen):
- `modules/finanzen/README.md:3` „Stand: Version …“ samt Kurzbeschreibung: im Branch 2026.11.74, nach dem Automerge 2026.11.75 „Fokus nach Dialogen“; auf 2026.11.76 / F1c setzen.
- `modules/finanzen/module.json:3` (2026.11.76, Konflikt).
- `docs/finanzen-verfahren.md:638` (Änderungsverzeichnis 2026.11.76, Konflikt).
- `README.md:176` und `docs/finanzen-verfahren.md:247` nennen 2026.11.74 als Herkunft des Prüfhinweises; bleibt so.

Gemergter Stand in einer Kopie (Konflikt in `module.json` auf .76 gelöst): `go test -count=1 ./modules/finanzen/...` grün. Das volle `./scripts/check` auf dem gemergten Stand ist nicht gelaufen.

Urteil: OK
