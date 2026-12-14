# UX-Review Runde 2

Geprüft: Diff `main...HEAD` (Commit e4a6e8623), `de.json`, `role-template-card.tsx`, Hilfe `rollen.md` und `module.md`. Nur Code und Texte gelesen, nicht im Browser. W1a ist in `main` noch nicht enthalten. Alles, was davon abhängt, ist unten als Merge-Prüfung vermerkt.

## Stand der Befunde aus Runde 1
1. [hoch] `roles.rightShort.*` – nicht in diesem Job. In diesem Stand stehen noch „Rollen verwalten“, „Konten sehen“, „Mitglieder einladen“ und „Mitglieder lesen“. Laut Auftrag löst der Merge von W1a das. Siehe Befund A.
2. [mittel] Hilfe `rollen.md` – behoben. Titel, Einleitung und Abschnitte sprechen von Funktion und Zugang, die Kennung steht nicht mehr im Fließtext, die Anker `#vorlagen` und `#anpassen` sind da.
3. [mittel] Vorgeschlagene Rollen – in der Hilfe behoben (`module.md`: Überschrift, Schritt „Funktionen“, Text). Die Oberfläche ist es noch nicht. Siehe Befund A.
4. [mittel] Geld-Hinweis – behoben. Die Karten mit Finanzrechten tragen `moneyBook` oder `moneyConfirm`. Der Text sagt, dass eine zweite Person Freigaben bestätigt, und der Kassenwart wird nicht mehr als Bestätigender dargestellt. Die Hilfe sagt dasselbe, im Abschnitt „Geld“.
5. [niedrig] Leere Vorlage – behoben. Der Text nennt die Bausteine Finanzen, Beiträge, Spenden. Dazu gibt es den Link „Zu den Modulen“, nur für Personen mit Recht. Die Hilfe beschreibt das.
6. [niedrig] Fehlertexte – behoben. `escalation` und `error.forbidden` enden mit „Bitte die Administration, das zu tun, oder lass dir die fehlenden Rechte geben.“. `error.empty` und `error.other` sagen, was zu tun ist.
7. [niedrig] „Funktion ergänzen“ – behoben. Der Knopf heißt so, der Text sagt „Wirkt sofort für N Personen, die sie schon haben“. Die Hilfe erklärt, dass es nur von Hand rückgängig geht.
8. [niedrig] Gruppen bei vielen Betroffenen – bleibt „nur beobachten“.
9. [niedrig] Personen und Zugänge – behoben. `holders.count` sagt jetzt „Person/Personen“.

## Befunde
A. [mittel, Prüfung beim Merge von W1a] `roles.roleHints.*` in `de.json` (Titel „Vorgeschlagene Rollen“, „Neue Rolle mit …“, `reason.*`) und `roles.rightShort.*` – Hier stehen in diesem Stand noch die alten Wörter. Die Hilfe sagt dazu schon „Vorgeschlagene Funktionen“. Auch `roles.list.intro` und `scopeRule` sprechen noch von „Rolle“. Wenn W1a die Wörter umstellt, ist es gelöst. → Nach dem Merge diese Schlüssel prüfen, auch `roleHints` und den Dialogtitel. Prüfen, dass `roles.templates.*` nicht überschrieben wird. Prüfen, dass der Wortschatztest die „Kann:“-Sätze einschließt. Der Job gilt nicht als ausgeliefert, solange die Oberfläche der Hilfe widerspricht.
B. [niedrig] `roles.templates.moneyBook` – Der Satz ist mit zwei Hinweisen lang geworden. Am Handy steht er unter jeder Finanzkarte. → Wenn es dort zu viel wird, kürzen: „Hier geht es um Geld: Vergib diese Funktion nur an Personen, die der Verein dafür bestimmt hat.“ Der Rest steht in der Hilfe.
C. [niedrig] `roles.templates.empty` – Der Text gilt für alle drei Kassenfunktionen gleich. Er nennt Finanzen, Beiträge und Spenden, obwohl Abteilungskassierer nur Finanzen braucht. → Nur beobachten.

## Zustände
Leer mit Weg zu den Modulen, ohne Recht, Eskalation, eingebaut, Ladefehler mit „Erneut versuchen“, Konflikt, nur Zahl ohne `core.accounts.read`: alle bedacht. „Ohne KI“ nicht betroffen.

Urteil: OK
