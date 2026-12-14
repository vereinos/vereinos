# Security-Review Runde 2

Geprüft: Nacharbeit `2564238` (Merge von main) und `b5bdf51` gegen `review-security-1.md`, dazu `build.md` „Runde 2“. Tests `auth`, `guests` und `records` sind grün.

## Befunde

Keine.

## Ohne Befund geprüft

- **Runde 1 Nr. 1 (Passkey überlebt Zurücksetzen): behoben.**
  - `core/internal/auth/factors.go:239–248`: `AddPasskeyFinish` prüft vor dem `INSERT` in der Einfüge-Transaktion `SELECT 1 FROM sessions WHERE id = ? AND account_id = ?`. Bei `sql.ErrNoRows` bricht die Funktion mit `ErrSessionEnded` ab, andere Fehler gibt sie weiter. Die Prüfung gilt für alle Konten.
  - `store.Tx` öffnet die Transaktion mit `BEGIN IMMEDIATE` (`_txlock=immediate`). Damit sind die Prüfung und `clearAccessTx` bzw. „Zugang zurücksetzen“ gegeneinander serialisiert. Das Zeitfenster zwischen Prüfung und Einfügen ist also geschlossen.
  - Die Rotation ändert nur `token_hash`, nicht `sessions.id` (`rotation.go:187`). Eine legitime Sitzung wird deshalb nicht fälschlich abgewiesen.
  - `http.go:408`: `ErrSessionEnded` ergibt `401 unauthenticated` ohne Interna, nicht mehr 500.
  - `TestAddPasskeyFinishSessionEnded` (regulär und Gast) löscht die Sitzungen zwischen Begin und Finish. Er prüft `ErrSessionEnded` und dass die Zahl der Passkeys gleich bleibt.
- **Runde 1 Nr. 2 (Transparenz bei Mit-Gastgebern): behoben.** `records.go` (de/en, Empfänger von `helpers`), `docs/datenschutz/gaeste.md` (Abschnitt „Weitergabe“) und `docs/mitglieder.md` (Abschnitt „Helfer und Gäste“) nennen jetzt den Namen des Haupt-Gastgebers und den Namen des Gastgebers, der einen Anmeldelink erzeugt hat.
- **Merge `2564238`:** konfliktfrei (`git show --cc` ohne Auflösungen). Er bringt nur main-Stände (Imkerei-Ernte, Backlog, Doku). Der Diff `main...HEAD` enthält davon nichts. Gast-Sperre, Freigabeliste und Routen-Test sind unverändert.
- **Lieferkette:** keine neuen Abhängigkeiten.
- **Logs:** Die Nacharbeit fügt keine neuen Logs hinzu.

Urteil: OK
