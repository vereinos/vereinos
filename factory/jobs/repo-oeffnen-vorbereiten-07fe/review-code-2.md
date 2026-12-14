# Code-Review Runde 2
Prüfungen: ./scripts/check – nicht vollständig gelaufen, weil der Rechner ausgelastet ist (Mini-Runde). Gezielt geprüft: de.json und en.json sind gültiges JSON, ein grep nach `myclub.example`, `verein.example.de` und `etwa verein.example` in .ts/.tsx/.go/.md findet nichts, also hängt kein Test an den alten Texten. Laut build.md sind grün: i18ncheck, `go test ./packaging/...` und vitest für `domain-setup`, `app-shell` und `admin-modules`. Das volle `./scripts/check` macht der Orchestrator vor dem Merge.

Geprüft: Commit 6610a32b (6 Dateien, +13/-11) gegen die Befunde in review-*-1.md.

- code 1 / security 1 / ux 2 (`verein.example.de`): behoben, an beiden Stellen steht jetzt `verein.example.org`. Der Satz in `hint` („heißen die Namen „verein“ und „*.verein““) stimmt weiter.
- code 2 (Zielwert für chmod): behoben, `sudo chmod 644 /etc/vereinos/backup-recipients.txt` passt zu docs/backup.md Z. 29/43/62/64.
- code 3: wie empfohlen unverändert gelassen.
- security 2 (Historie, Autorenfeld): kein Code betroffen, das entscheidet der Maintainer. Richtig, dass hier nichts geändert wurde.
- ux 1: In `desk.ip.text` und `steps.set` steht jetzt in de `verein.example.org`, in en `myclub.example.org`. Beide Domains sind reserviert, Schlüssel und Platzhalter sind unverändert.
- ux 3: Punkt 4 in CONTRIBUTING verweist jetzt ausdrücklich auf den Abschnitt „Konventionen“ in CLAUDE.md, „für Menschen wie für Claude Code“. Der Link zeigt weiter auf eine vorhandene Datei.
- ux 4: Unter `## Images per Digest` steht ein Hinweissatz. Überschriften und Anker sind unverändert.
- ux 5: Die README-Klammer ist gestrichen, der Satz ist jetzt knapp.
- ux 6: Der Satz ist umgestellt und liest sich jetzt flüssig.
- ux 7: „Neu nach 2026.11.6:“ ist aus der Überschrift gestrichen, der Inhalt gilt weiter. Es gibt keinen Anker, weil es eine fette Zeile ist und keine Überschrift. Kein Test prüft den Text.
- Keine persönlichen Angaben, keine neuen Abhängigkeiten, kein Verhalten geändert. SECURITY.md ist in dieser Runde nicht angefasst.

## Befunde
Keine.

Urteil: OK
