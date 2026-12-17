# Code-Review Runde 2
Prüfungen: ./scripts/check – grün (selbst ausgeführt, Exit 0). Kein Browsercheck (laut Auftrag).

Geprüft: 61f64012b im Gesamtdiff `main...HEAD`. Akzeptanzkriterien 1–4 erfüllt: Listenpunkt nach `rights` mit vitest (prüft jetzt auch die Bedingung und den nächsten Schritt), Schlüssel de/en, Anker `{#datenschutz}` in beiden Hilfeseiten an derselben Stelle, Art. 28 und Verantwortung des Vereins genannt, „meist“ ohne Zusage der Entbehrlichkeit. Die Abweichung vom Wortlautvorschlag der Spec (Bedingung Datenfluss zum Anbieter statt Leserecht des Moduls) ist durch den Security-Befund begründet.

Verschobene und gestrichene Sätze: nichts Wichtiges geht verloren.
- „Ein Anbieter kann nie Module von VereinOS ersetzen …“ steht jetzt bei „Wer ein Modul herausgibt“ und passt dort besser.
- Prüfprotokoll/Mitteilung steht jetzt direkt beim Vorgang des Hinzufügens.
- Gestrichen: „Ein Modul bekommt nur die Rechte, denen du beim Installieren zustimmst, und lässt sich jederzeit wieder entfernen.“ Die Rechte-Grenze steht in „Was ‚nicht von VereinOS‘ heißt“, das Entfernen in „Abo beenden“ und „Herausgeber wechseln“; der ganze Satz steht sinngemäß im Assistenten (`explain.rights`, dort „beim Hinzufügen“).
- Der Absatz zu Später/Jetzt nicht ist wieder eigenständig (Befund aus Runde 1 erledigt).

## Befunde
1. [niedrig] docs/hilfe/de/module-anbieter.md:25 und :32 (en ebenso) – Die Seite sagt nach der Streichung nicht mehr allgemein, dass sich ein Modul jederzeit entfernen lässt; es steht nur noch im Zusammenhang mit Abo-Ende und Herausgeberwechsel. → Hinnehmbar (der Assistent sagt es); bei Gelegenheit in „Was ‚nicht von VereinOS‘ heißt“ ergänzen, ohne neue Zeile.

Urteil: OK
