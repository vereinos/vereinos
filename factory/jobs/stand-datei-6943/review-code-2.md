# Code-Review Runde 2
Prüfungen: ./scripts/check – grün (laut `.cache/check-r2.log` im Worktree, nicht erneut ausgeführt)

## Befunde
1. [niedrig] `core/cmd/vos/main.go:65` – Beim Umbrechen der Usage-Zeile (Review-Punkt „Code 1“ aus Runde 1) ist eine Zeile übrig geblieben, die deutlich länger ist als die übrigen (105 statt ~70–80 Zeichen): `(vereinos/session.json) and lasts at most 12 hours. Changes to roles, erasing a member and exports need a`. Rein kosmetisch, aber inkonsistent mit dem Rest des Absatzes und dem in build.md vermerkten „behoben“. → Zeile wie die anderen auf ~75 Zeichen umbrechen.

## Würdigung
- `escapeControls` (stand.go) maskiert korrekt ab U+007F (Cc/Cf), lässt die von `encoding/json` bereits maskierten Steuerzeichen < U+0020 (reines JSON-Whitespace außerhalb von Strings) unverändert, behandelt Zeichen oberhalb der BMP korrekt als UTF-16-Surrogatpaar und wird sowohl in `Encode` als auch in `js` (diff.go) verwendet – deckt also `vos stand show` und `vos stand diff` gleichermaßen ab. Tests (`TestEncodeEscapesControls`, Diff-Fall „control and format characters“) decken C1-Controls, DEL, Bidi-Override, Soft Hyphen/NEL und Zeichen außerhalb der BMP ab und prüfen den Rundlauf Decode→Encode auf Bytegleichheit.
- Rechtevergleich in `Diff` nun über `map[string]bool` statt `slices.Contains` – behebt die O(n·m)-Beobachtung aus Runde 1, ohne das Verhalten zu ändern.
- API verlangt jetzt `core.system.read` **und** `core.roles.read`; Handler-Test deckt den Fall ab, dass ein Konto nur `core.system.read` hat (403, kein Rollen-Inhalt im Body). `access.go`-Kommentar und Doku (`docs/rollen.md`, `docs/cli.md`, `docs/stand.md`) sind konsistent angepasst.
- `standURL` entfernt Userinfo, Query und Fragment aus `public_url`/`acme_directory_url` unabhängig vom TLS-Modus; Test deckt leeren String, einfache URL, Userinfo, Query mit/ohne `?`, Fragment, Kombination und eine ungültige URL ab, inklusive des Falls `tls: "off"` mit `acme_directory_url` gesetzt (von der Konfiguration sonst nicht geprüft).
- Fehlermeldungen von `Decode`/`uniqueIDs` nennen jetzt den betroffenen Schlüssel bzw. die ID (`%q`), was bei Handbearbeitung hilft und selbst durch `%q` maskiert ist, also keine neue Angriffsfläche für Terminal-Steuerzeichen öffnet. `vos stand diff`-Fehlermeldung ist nicht mehr doppelt mit „stand:“ präfixiert; Test prüft den vollen Wortlaut.
- Paketgrenzen weiterhin eingehalten: `core/internal/stand` importiert nur Standardbibliothek; keine neuen Abhängigkeiten.
- Keine toten Codepfade oder unnötigen Abstraktionen erkennbar; die offen gelassene Code-Anmerkung „Typ-Schalter in `js`“ (zwei Fälle) ist angesichts der geringen Komplexität vertretbar.

Urteil: OK
