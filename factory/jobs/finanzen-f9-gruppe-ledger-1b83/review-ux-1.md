# UX-Review Runde 1
Geprüft: Diff 97e1de76, spec.md, build.md, Screenshots finanzen/gruppe (20261126T153839Z; gesehen: mobile-hell 01, desktop-dunkel 02; die übrigen Varianten nur über den grünen Lauf 40/40 abgedeckt).

## Befunde
1. [niedrig] Menü der Kasse bei nur einem Gruppenmodul – Die Reihenfolge Kassenbuch, Buchen, Übersicht, Einrichten bleibt, die Kachel erscheint erst ab zwei sichtbaren Gruppenmodulen. Sichtbar ändert sich nur der Menüname (Vereinskasse → „Finanzen“), sobald der Kern die Gruppe liefert. Die Aussage „nichts ändert sich sichtbar“ stimmt damit fast; `finanzen` ist ohnehin noch unveröffentlicht, also trifft es keinen echten Verein. → Im Build-Bericht „außer dem Menünamen“ ergänzen.
2. [niedrig] Kopfzeile „Vereinskasse“ vs. Menü „Finanzen“ – Auf den Screenshots steht oben „Vereinskasse“, die Kachel und das Menü heißen „Finanzen“. Das ist für Selten-Nutzer leicht verwirrend, entspricht aber dem Vertrag (sdk/nav.md). → Beobachten; bei B9/S7/EA7 nochmal ansehen.
3. [niedrig] Testkern-Menü mit zweitem Modul – „Kassenbuch, Gruppentest, Buchen, Übersicht, Einrichten“ ist verständlich: Gruppenseiten stehen vorn, eigene danach, die aktive Markierung (Kassenbuch) ist deutlich, fünf Einträge passen bei 360 px ohne „Mehr“, Beschriftungen sind nicht abgeschnitten. Beim echten Zusammenspiel zeigen Gruppenseiten anderer Module Beschriftungen wie „Gruppentest“ mitten zwischen Kassenfunktionen. → Kein Handlungsbedarf in F9; bei B9/S7/EA7 auf kurze, klare Seitennamen achten.
4. [niedrig] README „Menügruppe und Kernversion“ und Release-Hinweis – Der Abschnitt ist für Entwickler und Administration verständlich und nennt Zustimmung und Mindestkern. Der Satz im Release-Hinweis sagt „Kern ab dem ersten Release mit Menügruppen (nach 2026.11.14)“. Das ist für Administratoren etwas abstrakt. → Beim Release die konkrete Versionsnummer einsetzen, sobald bekannt.
5. [niedrig] Zustände – Gruppenseite ohne Rechte, Teilkasse (Kassenbuch, Gruppentest, Buchen), „Kein Zugriff“ mit Menü und die leere Buchungsliste („Mit „Buchen“ trägst du die erste ein.“) sind durch Tests und Ablauf abgedeckt. Es kommen keine neuen Texte hinzu, i18n bleibt über `nav.ledger`.

## Fazit
Keine hohen oder mittleren Befunde.
Urteil: OK
