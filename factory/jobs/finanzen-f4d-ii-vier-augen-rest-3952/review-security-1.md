# Security-Review Runde 1
## Befunde
Keine.

## Ohne Befund geprüft
- Schreibwege auf `settings.four_eyes`: Im ganzen Modul gibt es genau zwei, `PutSettings` (setzt `on := was || in`, also nie 0 bei eingeschaltetem Schalter) und `fourEyesOff` (wird nur aus `ConfirmApproval` aufgerufen). Ein Teil-Update ohne `four_eyes` lässt den Schalter stehen. Setup-Assistent (`setup.go`), Wiederherstellung (`restore.go`, nur `restore_ack`), Kategorien-Vorlage (`template`), Schlüssel (`key_check`), Fristlauf (`anchor_month`) und `/vos/erase` (`updated_by_sub`) schreiben andere Spalten. Die CLI `cmd/finanzen` kennt keine Einstellungen. Es gibt keine Hintertür im Modul.
- `PutSettings` mit offener FOUR_EYES_OFF: `insertApproval` liefert `ErrApprovalPending`, die ganze Transaktion wird zurückgerollt und nichts gespeichert (Test `TestFourEyesSettings`). Der eindeutige Index `approvals_pending (action, object_id)` hält das zusätzlich fest.
- Wettlauf Antrag/Bestätigung: `inTx` läuft mit `_txlock=immediate` (`store.go:165`). Damit sind Lesen des Schalters, Antrag und Wirkung serialisiert. Eine doppelte Bestätigung endet als `approval_closed`.
- Bestätigung: Die Wirkung liest nur die gespeicherte Payload (strikt dekodiert, `DisallowUnknownFields`). Aktion und Bezug werden gegen `object_id` geprüft, `payload_sha256` muss passen. `same_person` wird über `sub` geprüft, in Go und per CHECK `decided_by_sub <> requested_by_sub`, plus Trigger (CONFIRMED braucht beide `sub`). Eine zweite Sitzung oder ein Rollenwechsel ändern den `sub` nicht.
- `mayDecide`: FOUR_EYES_OFF nur `bestaetigen`/`einrichten`, CLOSE_YEAR nur `abschliessen`/`bestaetigen`, unbekannte Aktion niemand. `mayAct` prüft vor dem Store für confirm und cancel auf vollem Bereich (403). Die Aktion ist per Trigger unveränderlich, daher gibt es kein TOCTOU. `buchen` allein bekommt 403 beim Bestätigen und 404 beim Lesen.
- Sichtbarkeit: `approvalVisible` gilt für Liste und Einzelabruf. Teilkassen sehen nur Freigaben auf eigenen Konten. Die neuen Aktionen haben keine Konten (`withAccounts` nur für REVERSE) und sind deshalb für Teilkassen unsichtbar. Die confirm-Route bleibt ohne `partial`, also `partialDeny`.
- Jahresabschluss: Der einzige Weg zu `fiscal_years.state = CLOSED` und `year_closings` ist `closeYear`. Er wird nur aus `CloseYear` (Schalter in derselben Transaktion gelesen, dann `ErrFourEyes`) und aus `ConfirmApproval` erreicht. Wiederöffnen und erneutes Schließen laufen über dieselbe Prüfung. Bei der Bestätigung läuft `checkClose` erneut: `checklist_changed`, `year_closed` und `restore_unconfirmed` rollen alles zurück, die Freigabe bleibt PENDING (`onPending`, Test vorhanden).
- Migration 0018: Sie läuft im Migrationsrahmen, die Zeilen werden 1:1 kopiert, Indizes und Trigger sind wörtlich wie in 0017. CHECK je Aktion:
  - FOUR_EYES_OFF: Die Payload ist exakt festgelegt.
  - CLOSE_YEAR: `$.year` ist ein Integer und gleich der vierstelligen `object_id`.
  - REVERSE: unverändert.
  - Für alle gilt `length(payload) <= 16384`.
  - `settings`, `audit_log` und die Hash-Kette sind unberührt. Ich sehe keine Lücke, über die eine Zeile mit anderem Bezug wirksam würde.
- Payload-Größe: Die Grenze von 16 KiB wird in Go vor dem Insert geprüft (400 invalid) und per CHECK gehalten. Die Einträge sind auf existierende Bankkonten und Übertragskonflikte begrenzt, Gründe auf 1–140 Zeichen (`checkCorrections`).
- Logs: Fehler der Payload-Dekodierung und `errOtherObject` enthalten keine Inhalte. Ein Test prüft, dass keine Payload und kein Hash im Log stehen.
- DSGVO: `/vos/export` und `/vos/erase` behandeln `approvals` aktionsunabhängig (eigene offene werden WITHDRAWN, bestätigte bleiben unter `retained`). `/vos/records` nennt Zweck, Inhalte (Kontoauszugsbeträge, Korrekturgrund mit möglichem Personenbezug) und Empfänger je Aktion, Frist 1 Jahr. Die Datenschutzdoku ist angepasst. Kein KI-Aufruf.
- Notausgang: Die Karte zeigt die Warnung immer, auch vor dem Einschalten. Sie sagt ehrlich, dass dann nur die Administration einem zweiten Konto „Bestätigen“ geben kann und das Modul keinen Weg daran vorbei kennt.
- Geänderte Bestandstests: Die Helfer `setFourEyes`, `fourEyes` und `closeYear` gehen jetzt über Antrag und Bestätigung durch eine zweite Person. `TestFourEyesSettings` prüft Antrag, 409, `same_person`, Bestätigung und Protokoll-`sub` direkt. `TestFourEyesOff` zählt nur REVERSE, weil das Ausschalten selbst eine FOUR_EYES_OFF-Zeile hinterlässt. Ich sehe keine verdeckte Abschwächung. `go test ./modules/finanzen/...` ist grün.
- Lieferkette: keine neue Abhängigkeit. Härtung: keine Änderung an Container, Headern oder Fehlertexten (neu ist nur `403 forbidden` ohne Interna).

Urteil: OK
