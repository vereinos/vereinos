# UX-Review Runde 4

Geprüft: Diff ef5ed8637..e5c28dc38 (Dialogtexte in Absätzen, neue Fehlermeldungen `origin_differs` und `publisher_differs`, Zeile „Herausgeber“, Filter „VereinOS“, Hinweis „nicht aus dem Katalog“, Entzug der Erlaubnis, Hilfe de/en, Verzeichnis, CHANGELOG). Screenshot aus Lauf 20261222T105240Z (mobil hell: Offline, Herkunft unbekannt). Die vom Maintainer entschiedenen Texte sind nicht erneut bewertet. Keine CLI-Ausgaben geändert.

Befund 1 aus Runde 3 („Es“ im Text „unbekannt“) ist behoben.

Gut:
- Die drei Absätze (Herkunft / Risiko / Rat) sind am Handy deutlich leichter zu lesen; Häkchen und beide Knöpfe sind im geprüften Bild sichtbar.
- Bei geänderter Herkunft oder geändertem Herausgeber bleibt der Dialog offen, zeigt den neuen Text, setzt das Häkchen zurück und sagt, was zu tun ist. de und en sind gleichwertig.
- „Katalog von VereinOS“ ist in Hinweis und Hilfe jetzt einheitlich.
- Der Filter „VereinOS“ und die Zeile „Herausgeber“ widersprechen sich nicht mehr. Module mit unbekannter Herkunft stehen bis zum nächsten Update nur unter „Alle“.

## Befunde
1. [niedrig] Modulansicht nach dem Entzug – Nur die vier Module mit Offline-Betrieb zeigen einen Hinweis. Bei WebAssembly und bei anderen Modulen steht einfach „aus“, ohne Grund; wer die Verwaltung macht, aber nicht den Server, kann sich das nicht erklären. Die Zeile „Herausgeber“, der Dialog beim Erlauben und die Hilfe geben den Zusammenhang nur indirekt. → Später einen Hinweis ergänzen, etwa „VereinOS hat die Erlaubnis zurückgenommen, weil das Modul nicht mehr aus dem Katalog von VereinOS stammt.“ (braucht den Entzugsgrund in der Antwort des Kerns).
2. [niedrig] `docs/hilfe/{de,en}/module-faehigkeiten.md`, „Herkunft nicht prüfbar“ – „… aus dem Katalog von VereinOS weiß VereinOS es“ liest sich holprig. → „… aus dem Katalog von VereinOS ist die Herkunft bekannt.“ / “After the next update of the module from the VereinOS catalogue the origin is known.”

Beide Punkte sind keine Bedingung für den Merge.

Urteil: OK
