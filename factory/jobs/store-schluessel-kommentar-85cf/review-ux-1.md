# UX-Review Runde 1

Geprüft: `web/app/src/lib/publishers.ts` (`keyBlob`), `core/internal/modules/publishers.go` (`publisherKey`), Tests, Doku (`docs/supervisor-schnittstelle.md`, `docs/installation.md`, `docs/module-anbieten.md`), dazu Meldung `modules.publishers.wizard.problem.key` (de/en) und Hilfe `docs/hilfe/*/module-anbieter.md`.

Der Anlass ist behoben: Die Prüfung in der Oberfläche und im Kern folgt jetzt derselben Regel wie OpenSSH. Eine unveränderte `.pub`-Zeile mit Kommentar aus mehreren Wörtern führt nicht mehr zu einer Meldung, die der Kassierer oder Vorstand nicht nachvollziehen kann. Oberfläche und Kern bleiben gleich streng, deshalb gibt es kein „Oberfläche ok, Server lehnt ab“. Für alle Fälle, die weiter abgelehnt werden (anderer Schlüsseltyp, nur ein Teil kopiert, Zeile beim Kopieren aus einer Mail umgebrochen, zwei Schlüssel), passt die Meldung „Füge die ganze Zeile ein, die mit „ssh-ed25519“ beginnt.“ weiter und sagt, was zu tun ist. Es gibt keine neuen Texte und damit auch keine i18n-Lücke. Assistent, Ablauf, Zustände, Rechte und CLI bleiben unverändert. Die Hilfe („eine Zeile, die mit `ssh-ed25519` beginnt“) stimmt weiter.

## Befunde
1. [niedrig] `web/app/src/locales/de.json` `modules.publishers.wizard.problem.key` – Häufigster verbleibender Fehler am Handy ist eine Schlüsselzeile, die beim Kopieren aus Mail oder Messenger umgebrochen wurde. Die Meldung sagt „ganze Zeile“, aber nicht „in einer Zeile“. → Für einen späteren Job: Meldung etwa „Füge die ganze Zeile ein, die mit „ssh-ed25519“ beginnt, ohne Zeilenumbruch.“ (de + en). Laut Spezifikation bewusst nicht im Umfang.
2. [niedrig] Abnahmekriterium 4 (Sicht im Assistenten unter `pnpm dev`) wurde laut build.md nicht im Browser geprüft. Die Fehlermeldung hängt allein an `keyBlob`, und vitest deckt das ab. Das Risiko ist daher gering. → Beim Test durch den Maintainer einmal mit der Original-`.pub`-Datei gegenprüfen.

Urteil: OK
