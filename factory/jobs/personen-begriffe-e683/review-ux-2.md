# UX-Review Runde 2

## Prüfung der Befunde aus Runde 1
1. Finanzen-einrichten (Pfad, „Rolle anlegen“): behoben. Schritt 1 nennt jetzt „Verwaltung → Funktionen“ und „Funktion anlegen“. „Rollen zuordnen“ steht nur als Schaltflächenname mit dem Zusatz „(so heißt die Schaltfläche in der Vereinskasse noch)“.
2. Prosa „seiner Rolle“ in Teilkasse, Zählen, Freigaben, Vier-Augen: behoben. Es bleiben nur die zitierten Modul-Beschriftungen „Rolle für Benachrichtigungen“ und „Rollen zuordnen“, was zulässig ist. Siehe Befund 2 unten.
3. `beitraege-einzug.md` Z. 14: behoben („mit deinem Zugang protokolliert“).
4. `imkerei.md`: behoben („Helfer mit dem Recht „Bearbeiten““).
5. Menüpfade „Verwaltung → Funktionen / Zugänge“: stimmen mit `nav.roles` = „Funktionen“, `nav.accounts` = „Zugänge“ und `nav.admin` = „Verwaltung“ überein. In allen Hilfeseiten, die ich geprüft habe, ist der Pfad einheitlich.

## Neue Beschriftung „Weiteres Recht n von m aus „Modul“ (Kennung unter „Details“)“
Das ist für Laien gut verständlich. „Weiteres Recht“ sagt, dass es ein Recht ohne Klartextnamen ist. „n von m“ hält gleichartige Zeilen auseinander. Der Modulname gibt Orientierung. Der Hinweis „unter „Details““ sagt, wo man mehr findet. Die Zeile ist lang, besonders am Handy, aber sie bricht normal um. Verwandte Texte („Ein weiteres Recht (unter „Details“)“, „Ohne Namen (Kennung unter „Details“)“) sind einheitlich. Die englische Fassung („Further right … ID under “Details”“) passt dazu.

## Befunde
1. [niedrig] `de.json` `roles.editor.otherRight*` – „Kennung“ ist leichter Fachjargon. Die Zeile braucht ihn nur als Hinweis auf „Details“. → Optional „(Näheres unter „Details“)“. Kein Muss.
2. [niedrig] `finanzen-einrichten.md` Z. 15 – „trag die Kennung einer Funktion ein … leer bleibt es bei `vorstand`“. Für Laien ist das die einzige Stelle mit einer Kennung im Fließtext. Der Weg dorthin ist beschrieben („unter Details“), das genügt. → Beim Backlog-Eintrag für die Modul-Oberflächen mitführen: ein Auswahlfeld statt freier Kennung.
3. [niedrig] Modul-Oberflächen (Finanzen, Spenden) behalten „Rolle“ in Beschriftungen. Die Hilfe erklärt das jetzt. → Folgezeile im Backlog, wie in Runde 1 angeregt.
4. [niedrig] Der Browsercheck am 360-px-Bildschirm für die längere Rechtezeile und „Details“ ist weiter offen. → Vor dem Merge `./scripts/browsercheck --core` laufen lassen, falls möglich.

Alle Befunde aus Runde 1 mit „mittel“ sind behoben. Es bleiben nur niedrige Hinweise.

Urteil: OK
