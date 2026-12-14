# UX-Review Runde 1
Geprüft im Worktree `/home/[geschwärzt]/vereinos/.worktrees/finanzen-f5-ii-haushaltsplan-ui-08ae`, Commit b64e6749, mit `git diff main...HEAD -- web/ docs/hilfe/`, `locales/{de,en}.json` (Block `budget.*`, Fehlertexte), `pages/budget.tsx`, `overview.tsx`, `nav.ts`, Hilfe de/en. Keine Tests neu ausgeführt (siehe build.md). Entscheidungen vom 2026-11-28 nicht hinterfragt.

## Was gut gelöst ist
- Leerer Zustand erklärt in zwei Sätzen, was ein Haushaltsplan ist und was zuerst zu tun ist; Hilfe-Link dabei. Ohne Recht steht ein erklärender Satz statt eines toten Knopfes.
- Beschluss-Dialog sagt klar: „Danach lässt sie sich nicht mehr ändern; Änderungen gehen nur noch als Nachtrag.“ Dazu Häkchen mit den Summen, Hinweis „keine Namen“, Zähler bei der Fundstelle.
- Zustände mit Wort und Langtext („Entwurf, noch nicht beschlossen“, „beschlossen und gültig“, „abgelöst durch einen späteren Nachtrag“).
- Rückmeldungen nach jeder Aktion („Version 2 ist als Entwurf angelegt, mit den Positionen der gültigen Version“, „Der Beschluss ist eingetragen. Version 1 gilt jetzt.“).
- Hinweis im abgeschlossenen Jahr vorhanden und verständlich. Fehlertexte nennen jeweils den nächsten Schritt; „Plan hat sich inzwischen geändert“ sagt, dass neu geladen wurde und was zu tun ist.
- Auffindbarkeit: Seite unter „Übersicht“ (`also`), Link „Haushaltsplan {{year}}“ in der Jahresübersicht.
- Hilfe de/en gleichwertig, gleiche Anker und Gliederung, passt zum Verhalten (Wertebereich Datum, 200 Zeichen, 20 Versionen, Entwurf verwerfen, Druck auch für Entwurf). i18n de und en vollständig.

## Befunde
1. [niedrig] `pages/budget.tsx` (Entwurfsansicht, Knopf „Beschluss eintragen“) – Es gibt Hilfe-Links für Aufstellen, Nachtrag und Drucken, aber keinen für `#beschluss`, obwohl dies der folgenreichste Schritt ist. → `HelpLink` „Beschluss in der Hilfe“ neben den Knopf, Schlüssel `budget.adopt.help` (de + en).
2. [niedrig] `budget.supplement.button` – „Nachtrag anlegen“ wird auf der Seite nicht erklärt; wer das Wort nicht kennt, erfährt es erst über den Hilfe-Link oder nach dem Klick. → Ein Satz unter dem Knopf, etwa „Für Änderungen am beschlossenen Plan: Es entsteht ein Entwurf mit den bisherigen Positionen.“
3. [niedrig] `error.code.budget_changed` – Nach dem 409 schließt der Dialog; Gremium und Fundstelle müssen neu eingegeben werden. Der Text sagt, dass der Beschluss neu einzutragen ist, erwähnt das aber nicht. → Optional Eingaben im Dialogzustand behalten oder im Text „Gremium und Fundstelle bitte erneut eingeben“. Kein Blocker, tritt selten auf.
4. [niedrig] `error.code.restore_unconfirmed_budget` – „nächste Belegnummern bestätigt (im Kassenbuch)“ ist Fachsprache. → „Bitte bestätige zuerst im Kassenbuch die Belegnummern nach der Wiederherstellung.“
5. [niedrig] `budget.mayNot` – „Aufstellen darf, wer das Recht „Abschließen“ hat.“ Der Lesende erfährt nicht, an wen er sich wenden soll. → „… Bitte wende dich an den Kassenwart.“ Begriff passt zu den übrigen Seiten, daher nur Hinweis.

Keine Befunde mit Stufe kritisch, hoch oder mittel. Zustände leer, lädt (`Loading`), Fehler (`ErrorView` mit Wiederholen), ohne Rechte, Teilkasse, Vollliste (20 Versionen) sind bedacht. Ein Assistent mit „Später/Jetzt nicht“ entfällt laut Spec (einzelner Arbeitsschritt).

Urteil: OK
