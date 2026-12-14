# UX-Review Runde 1
## Befunde
1. [niedrig] de.json `transport.note.key_missing` – „die Gruppe und ihre Rollen bleiben weg“ ist unklar (Rollen werden nicht gelöscht, nur die Verbindung fehlt) → „Die Gruppe wird übersprungen, damit auch ihre Verbindungen zu Rollen.“
2. [niedrig] de.json `structure_conflict`/`structure_invalid` – „Protokoll des Kerns“ ist Jargon, aber mit „Wer den Server betreut“ als Adressat vertretbar → ggf. „Protokoll von VereinOS“.
3. [niedrig] Hinweise mit Pfad davor (`binding_only_current`, `binding_admin`) beginnen klein, passend zum bestehenden Muster „Pfad: Text“; Handlungsempfehlungen stehen je Code dabei. Kein Handlungsbedarf, nur Konsistenz beachten.
4. [niedrig] Kästchen „Wirkt für N Personen – bestätigt“ als Beschriftung: Für Ungeübte klarer wäre „Ich weiß: wirkt für N Personen“ → optional; die Zahl kommt wie im Rollen-Editor vom Server, Verhalten ist konsistent.
5. [niedrig] Transport-Vergleich SAP: Die Seite zeigt Schlüssel (`group`, `department/feeType`) neben Namen. Für Vorstände ist das ok, die Hilfe erklärt „übersprungen“ und „nie transportiert“ verständlich.

Geprüft und gut:
- Hilfe `transport-struktur` (38 Zeilen): Schalter, Schritte, sechs Hinweise mit Vorschlag, Reichweite, „was nie transportiert wird“; verständlich und freundlich.
- Reichweite: Plural, 0 = „noch niemand“, Warnung bei sensiblen Rechten mit Folge („ohne weitere Rückfrage“); „Transport starten“ erst nach allen Kästchen; Hinweis, wenn sich die Zahl ändert („du bestätigst noch einmal“).
- Fehlerzustände: 403 mit Rechtenamen und Ansprechpartner („Frag jemanden aus dem Vorstand“), „Es hat sich nichts geändert“; Standard Schalter aus mit Begründung.
- CLI: `confirmation_required` verweist auf Bestätigung im Browser, kein `journalctl`, „nothing was done“ durchgehend; Begriffe (Administration → Transport/Structure/Roles) entsprechen der Oberfläche. Kleiner Mangel: `too_many_structure_steps` verweist nur auf die Seite, wo die Grenze nicht gilt, das ist beabsichtigt.
- Assistent bleibt mit „Später“/„Jetzt nicht“; „gebunden“ → „verbunden“ umgesetzt.
Urteil: OK
