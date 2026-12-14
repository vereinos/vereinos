# UX-Review Runde 2
Geprüft im Worktree `/home/[geschwärzt]/vereinos/.worktrees/finanzen-f5-iii-soll-ist-d8e0`, Commit 0badcd66, mit `git diff 32fcca59..HEAD -- web/finanzen/src/pages web/finanzen/src/locales web/finanzen/src/lib docs/hilfe` sowie `grep` auf Schlüssel, Anker und `budgetcompare.go`. Ich habe die Tests nicht ausgeführt.

## Zu den drei mittleren Befunden aus Runde 1
1. Abweichungswort je Richtung: behoben. Die Abweichung ist `Ist − Soll` (`c.sub(Ist, Soll)` in `budgetcompare.go`). Bei positivem Wert steht „mehr eingenommen“, „mehr ausgegeben“ oder „Überschuss höher“, bei negativem Wert die Gegenform, bei 0 „wie geplant“. Das Vorzeichen passt in allen drei Richtungen. Beim Überschuss gilt das auch bei negativen Werten, denn ein höherer Überschuss kann ein kleineres Minus sein, und genau das erklärt die Hilfe. Die Texte de/en sind gleichwertig. Das Wort „Überschuss“ erscheint auch im Label der Karte, sodass die Zeile lesbar bleibt.
2. Satz zur gültigen Fassung und Hilfe: behoben. Der Satz „Verglichen wird die zuletzt beschlossene Fassung; ein Nachtrag ersetzt die frühere.“ steht direkt hinter der Kopfzeile mit Version und Gremium. Die Hilfe erklärt Nachtrag, Entwürfe und frühere Fassungen. Der Hilfelink zeigt auf `#soll-ist`, und der Anker ist in der Hilfe vorhanden.
3. Hinweis ohne beschlossenen Plan: behoben. Er enthält den Grund („Erst nach dem Beschluss wird mit dem Plan verglichen; ein Entwurf zählt noch nicht.“), den Button „Zum Haushaltsplan {{year}}“ und den Hilfelink. Die Schlüssel `plan.noneWhy` und `plan.help` gibt es in de und en.

## Neue Texte
- Jahressoll-Satz: „Soll gilt für das ganze Jahr, Ist ist gebucht bis {{day}}. Mitten im Jahr liegt das Ist deshalb meist unter dem Soll.“ Er ist verständlich und gut. Die englische Fassung ist gleichwertig.
- Hilfe zum Überschuss („Einnahmen minus Ausgaben … ein höherer Überschuss kann auch ein kleineres Minus sein“): klar und in de/en gleichwertig. Das Beispiel „Ausgaben ohne Plan“ ist hilfreich.
- Die Hilfe sagt „die gezählten Tageseinnahmen einer Barkasse (etwa der Theke)“ statt „Tageslosungen“. Das ist besser verständlich.

## Befunde
1. [niedrig] `web/finanzen/src/locales/*.json`, `overview.plan.yearly` – „Ist ist gebucht bis …“ hat zwei „ist“ hintereinander und klingt etwas holprig → z. B. „Das Ist umfasst die Buchungen bis {{day}}.“ Das ist optional und nicht verbindlich.

Urteil: OK
