# Code-Review Runde 1
Prüfungen: ./scripts/check – nicht ausgeführt (laut Auftrag nicht gefordert; Fokus dieser Runde ist die Golden-Datei-Ausnahme)

## Befunde

Geprüft wurde ausschließlich die vom Orchestrator erlaubte Ausnahme (AK 2 der Spec): dass die Golden-Dateien nach dem Umbau nur in genau einem, dafür vorgesehenen Commit und nur um die Escaping-Änderung von `club's` zu `club&#39;s` abweichen.

- `git diff d70bcae..962e2c6 -- core/internal/oidc/testdata core/internal/ingress/testdata` ist leer: Commit `962e2c6` (Umbau) ändert keine Golden-Datei.
- `git diff 962e2c6..c2e1f6c -- core/internal/oidc/testdata core/internal/ingress/testdata` zeigt genau 8 Dateien (`core/internal/ingress/testdata/page-{bad_request,no_module,not_found,open,timeout,too_large,unreachable,upgrade}.golden.html`), je eine Zeile, ausschließlich `club's` → `club&#39;s`. Keine OIDC-Golden-Datei ist betroffen.
- `git show --stat c2e1f6c` bestätigt: der Commit ändert ausschließlich diese 8 Golden-Dateien, sonst nichts (kein Produktivcode, keine anderen Testdaten).
- Die Commit-Nachricht von `c2e1f6c` ("Accept the escaped apostrophe in the proxy page golden files") nennt die Begründung: der Linktext kommt jetzt als Daten ins Template, `html/template` escaped das Apostroph als `&#39;`; Browser zeigen denselben Text.
- Die drei Commits der Runde (`d70bcae`, `962e2c6`, `c2e1f6c`) entsprechen damit exakt dem in AK 2 der Spec verlangten Ablauf: Commit 1 nur Testcode/Golden-Dateien, Commit 2 Umbau ohne Golden-Änderung, Commit 3 ausschließlich die erlaubte Ausnahme.

Keine Befunde hoch/mittel/niedrig zu diesem Prüfpunkt.

Urteil: OK
