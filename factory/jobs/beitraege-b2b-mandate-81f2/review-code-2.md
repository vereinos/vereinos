# Code-Review Runde 2
Prüfungen: ./scripts/check – grün (web übersprungen, pnpm fehlt; B2b berührt web/ nicht)

Geprüft: Nacharbeits-Commit 78acd460 und Gesamtstand gegen main.

- PlanLine.Items: Aufteilung je (Tag, Beitragsart, Zeitraum) mit deterministischer Sortierung. Die Tagessumme entsteht aus den Posten und entspricht der bisherigen Summe; `prenotices` bleiben je Tag eine Zeile mit gleichem Betrag. Der Filter `Betrag <= 0` je Posten ersetzt den Filter je Tag, die Ergebnisse stimmen für positive Posten überein. Tests (zwei Posten an einem Tag, Teilzahlung, Vergangenheit, fremde Mandate) decken das ab.
- `Count` zählt Posten, nicht Mitglieder. Je Mitglied und Beitragsart/Zeitraum gibt es genau einen Posten, daher fachlich gleich „Anzahl Mitglieder“.
- Directory.FeeTypes im Formular: Fehler wird wie bei den Namen zu `503 core_unavailable`, vor jeder Transaktion; es bleibt also keine Zeile zurück. Unbekannte Beitragsart ist im Printout-Test abgedeckt. Die Auskunft braucht den Aufruf nicht.
- printout: Texte de/en, `sentence()` gegen doppelten Punkt, Zeiträume in Worten, Leertexte für leeren Plan und Mandat ohne Mitglieder (Golden-Files `form_empty_*`). Alles weiter über `html/template` mit Hash-CSP, kein Skript; Golden-Files neu und konsistent mit dem Code (Tests grün).
- Rechtstexte (Pflichttext 8 Wochen, lit. b/f, Frist aus `MandateRetainMonths`) laut Build-Notiz inhaltlich unverändert; die Freigabe liegt bei R2/R3 beim Maintainer.
- Round-1-Befunde (niedrig, Duplikate bei mehrfachem Druck für B3b, A→B→A bei Gläubiger-ID für B3a) bleiben als Hinweise für B3a/B3b bestehen und blockieren nicht.

## Befunde
1. [niedrig] modules/beitraege/internal/store/mandateprint.go (`PlanItem.Count`) – Der Name sagt nicht, dass Posten gezählt werden (gleich Mitglieder nur wegen Eindeutigkeit je Mitglied/Art/Zeitraum) → Kommentar oder Umbenennung zu `Members`, optional.

Urteil: OK
