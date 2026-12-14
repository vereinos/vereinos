# UX-Review Runde 2
## Befunde
Alle Befunde aus Runde 1 sind mit Commit 16265bcd behoben:
1. Hilfe: behoben. Abschnitt „Einrichtung {#einrichtung}“ in de und en, Hilfe-Link in setup.tsx (`/hilfe/beitraege#einrichtung`), Pflichtabschnitt im Hilfetest.
2. Kürzel: behoben. Satz `setup.prefix.lasting` (steht auf Formularen und Kontoauszügen, nicht entfernbar, bestehende Mandate behalten ihre Nummer), Vorschlag aus dem Gläubigernamen mit Hinweis „Vorschlag aus dem Namen des Vereins“.
3. Abschluss: behoben. „Fertig“ nennt fehlende Schritte, bei fehlendem Gläubiger oder Kürzel folgt bei Später, Jetzt nicht und Fertig der Hinweis, dass keine Lastschriften gehen.
4. Vorgaben: behoben („passt für die meisten Vereine“ in `settings.intro`).
5. Bundesbank: behoben. Suchbegriff genannt, Link bewusst später.
6. Begriffe: behoben. Schritt 2 sagt durchgehend „Beitragssatz“.

1. [niedrig] docs/hilfe/{de,en}/beitraege.md – Der Abschnitt „Einrichtung“ ist ein sehr langer Absatz mit Nummern im Fließtext, am Handy schwer zu überfliegen. Grund ist die Zeilengrenze im Hilfetest. → Bei Gelegenheit als Liste setzen und die Grenze anpassen.

Positiv: Fehlerfokus aufs erste fehlerhafte Feld, `key_unavailable` als Status, de und en gepflegt, Tests und browsercheck grün laut build.md.
Urteil: OK
