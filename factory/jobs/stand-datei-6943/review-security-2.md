# Security-Review Runde 2
## Befunde
Keine.

## Ohne Befund geprüft
- Befund 1 (Cc/Cf) behoben: `escapeControls` (core/internal/stand/stand.go) maskiert ab U+007F alle Runen der Kategorien Cc und Cf als `\uXXXX` (oberhalb der BMP als Surrogatpaar, Rundlauf bytegleich); `Encode` und `js` in diff.go nutzen es, damit sind `vos stand show` (stdout und `--out`) und `vos stand diff` abgedeckt. Probe-Test (danach entfernt): U+2028/U+2029 (Zl/Zp) werden bereits von `encoding/json` unabhängig von `SetEscapeHTML` als ` `/` ` ausgegeben, ESC als `\u001b`, U+FEFF und U+200E als `﻿`/`‎` – keine rohen Zeichen in der Ausgabe. Rohe Zeichen < U+0020 kommen nur als JSON-Leerraum vor. Diff-Pfade bestehen nur aus geprüften IDs/Schlüsseln (`namePattern`); die neuen Decode-Fehlermeldungen geben den Wert mit `%q` aus (Probe: `module id "ka‮sse" is not valid`, U+202E maskiert). Kommentar korrigiert, Tabellentests für U+009B, U+007F, U+202E, U+2066, U+2069, U+0085, U+00AD, U+E0041 vorhanden.
- Befund 2 (Rechte) behoben: core/cmd/vos-core/stand_wiring.go verlangt `core.system.read` und danach `core.roles.read`, 401/403 wie bisher ohne Interna; Test „Technik“ nur mit `system.read` → 403 und keine Rolleninhalte im Body; `access.go`, `docs/stand.md`, `docs/rollen.md`, `docs/cli.md`, Usage angepasst.
- Befund 3 (URL) behoben: `standURL` entfernt Userinfo, Query und Fragment aus `public_url` und `acme_directory_url` unabhängig vom TLS-Modus; nicht parsebare Werte werden zu `(not a valid URL)` statt roh ausgegeben; Tabellentest inkl. `tls: off` mit `user:pass@…?token=`.
- Befund 4 (O(n·m)) behoben: Rechtevergleich über `map[string]bool`, linear; mit 1-MiB-Limit ausreichend.
- `readStand` kürzt nur das Präfix der Fehlermeldung; keine neuen Ausgabepfade für unmaskierte Werte.
- Keine neue Abhängigkeit (nur `unicode`, `unicode/utf16`, `unicode/utf8`, `net/url` der Standardbibliothek); kein Logging des Stand-Inhalts.
- Tests `core/internal/stand`, `core/cmd/vos`, `core/cmd/vos-core` grün.

Urteil: OK
