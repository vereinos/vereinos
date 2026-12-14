# Prüfpunkt R8 – Entscheidung Maintainer 2026-11-24
- Regel, Obergrenze 50 €, Hinweistext `returns.feeHint` und Häkchen `returns.feeActual`: passt so.
- Bankgebühr bei MD01 (nicht autorisiert): **nicht erlaubt**. Mit `fee_cents` und Grund MD01 antwortet die Rücklastschrift mit Fehler (z. B. 400 `fee_not_allowed`, nichts gebucht). MD06 und alle anderen Codes: Gebühr erlaubt.
- README/Datenschutz-Doku: „im Zweifel nicht“ durch die feste Regel ersetzen.
