# Security-Review Runde 1
## Befunde
Keine.
## Ohne Befund geprüft
- Anmeldetest nicht schwächer (`modules/spenden/internal/session/oidc_test.go:58`, `onlySignInParams`): Vorher wurde nur nach den Zeichenfolgen „next“/„evil“ im rohen Query gesucht. Jetzt gilt eine Positivliste. Feste Parameter (`response_type`, `scope`, `client_id`, `redirect_uri`, `code_challenge_method`) müssen genau ihrem Sollwert entsprechen. `state`/`nonce`/`code_challenge` müssen die Form `^[A-Za-z0-9_-]{43}$` haben. Unbekannte und doppelte Parameter werden abgelehnt. Ein Ziel wie `/mine`, `/login?next=…` oder ein `next`-Parameter kann das nicht bestehen, weil `/`, `?` und `=` nicht ins Muster passen und andere Parameternamen abgelehnt werden. Die Prüfung ist dadurch strenger: Ein Ziel, das weder „next“ noch „evil“ enthält (z. B. `/mine`), hätte die alte Prüfung bestanden. Der Tabellentest deckt die Ablehnungsfälle ab.
- Die Form passt zum Code: `vosauth.NewSecret` (sdk/vosauth/oidc.go:27) liefert 32 Byte aus crypto/rand als RawURL-base64, also 43 Zeichen. `code_challenge` ist S256 → ebenfalls 43 Zeichen. Damit gibt es keine falsch-positiven Treffer mehr und keinen Grund für zufällige Fehlschläge.
- Die Log-Prüfung auf „next“/„evil“ in `TestLoginNext` ist unverändert, ebenso alle Ziel-Fälle (CRLF, NUL, Bidi, lange Ziele, doppeltes `next`).
- `go test -count=30 ./modules/spenden/internal/session/` grün.
- `web/ui/src/lib/printout.ts`: Es wird nur `window` einmal je Aufruf gehalten (`host`). `win.opener = null`, Widerruf der Blob-URL und das Zeitlimit (30 s) bleiben unverändert. Im Browser ändert sich das Verhalten nicht. Keine neue Angriffsfläche.
- `printout.test.ts` grün (8 Tests).
- Keine neuen Abhängigkeiten, keine Geheimnisse, keine personenbezogenen Daten in Code oder Logs, kein Produktivcode außerhalb des Druck-Helfers berührt.
Urteil: OK
