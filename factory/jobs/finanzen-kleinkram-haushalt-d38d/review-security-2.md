# Security-Review Runde 2
## Befunde
Keine.

## Ohne Befund geprüft
- Befund Runde 1 (mittel) ist erledigt. `modules/finanzen/internal/api/entries_test.go` `amountLeak` lehnt jeden Schlüssel ab, der auf `_cents` endet oder `amount` enthält. Damit fällt auch der Fall `in_cents` aus Runde 1 auf. Außerdem lehnt der Walker jeden JSON-Zahlenwert 4242 ab, auch in verschachtelten Objekten und Arrays. Der Test ist damit mindestens so streng wie die alte Textsuche, aber ohne falsche Treffer in UUIDs. Die Gegenprobe des Builders mit `in_cents` in `store.EntryRef` war rot.
- Stabilität: `raw` wird mit `json.Unmarshal` in `any` dekodiert, ohne `UseNumber`. Zahlen kommen also als `float64` an und werden als Zahl mit `== 4242` verglichen, nicht als Text. 4242 ist als `float64` exakt darstellbar. Andere Zahlen im Export (z. B. `years_opened: [2026]`) treffen nicht. UUIDs und `doc_no` sind Strings und werden nicht verglichen, `TestAmountLeak` deckt diesen Fall ab. `go test -count=20 -run 'TestEntriesExportErase|TestAmountLeak'` ist grün.
- Export nach `/vos/erase`: Der zweite Export prüft jetzt den Status (`mustStatus 200`) und läuft durch denselben Walker.
- Die Gegenprobe `jsonHasKey(raw, "doc_no")` bleibt bestehen. Der Walker läuft also nachweislich auf echten Daten.
- Restlicher Diff der Runde 2: In `web/finanzen/src/pages/budget.tsx` ändern sich nur Tailwind-Breiten. `web/e2e/flows/finanzen-vorjahr/haushalt.spec.ts` ist nur Testcode und nutzt `evaluateAll` zur Layoutmessung. Es gibt keine neuen Backend-Aufrufe, Rechte, Abhängigkeiten, Logs oder Geheimnisse.
- Die Prüfpunkte aus Runde 1 (Rechte, Druckvorlage, Logs, Abhängigkeiten, Manifest) sind vom Nachtrag nicht berührt.

Urteil: OK
