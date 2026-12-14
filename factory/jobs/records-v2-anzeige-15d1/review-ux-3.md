# UX-Review Runde 3

## Befunde
1. [niedrig] `push.tsx` `notifications.push.dialog.service` – Der Hinweis nennt immer alle vier Anbieter und sagt pauschal „Für Apple und Mozilla kein Angemessenheitsbeschluss“, unabhängig davon, welchen Browser die Person tatsächlich nutzt (die App kennt den Dienst nicht). Chrome-/Edge-Nutzende lesen damit eine Risikoaussage, die sie nicht betrifft. Technisch nicht vermeidbar und in den Job-Notizen bewusst in Kauf genommen – kein Handlungsbedarf, ggf. später per Browsererkennung verfeinern.
2. [niedrig] Gleicher Text – vier Sätze mit dem Fachbegriff „Angemessenheitsbeschluss“ (in Klammern hinter einer laienverständlichen Erklärung) sind für ein Erlaubnis-Popup auf dem Handy recht dicht. Vertretbar, weil es sich um die ausdrückliche Einwilligung nach Art. 49 Abs. 1 lit. a DSGVO handelt, die inhaltlich korrekt und vollständig sein muss; die Erklärung in Klartext steht vor dem Fachbegriff, das reicht.

## Prüfung im Detail
- **Einwilligung vor der Handlung:** Der Absatz steht als sichtbarer Text im Dialog, vor den Knöpfen „Jetzt nicht“/„Erlauben“, nicht in einem Tooltip oder ausgeklappten Bereich versteckt. Der Knopf „Erlauben“ (bzw. „Noch einmal versuchen“ nach Ablehnung) ist per `aria-describedby` mit genau diesem Absatz verknüpft – die Einwilligung ist eindeutig dem Klick zugeordnet, nicht einer separaten Checkbox, die man übersehen könnte. Kein zusätzlicher Klick nötig, der Ablauf bleibt unverändert einstufig.
- **Klarheit:** Drittland, fehlender Angemessenheitsbeschluss (mit laienverständlicher Erklärung davor), Ende-zu-Ende-Verschlüsselung und der Satz „Mit „Erlauben“ willigst du in diese Übermittlung ein.“ stehen explizit und in der Reihenfolge, die man vor einer Zustimmung erwartet (Sachverhalt → Risiko → Schutz → was der Klick bedeutet).
- **Später/Jetzt nicht:** Unverändert vorhanden; „Jetzt nicht“ merkt die Wahl dauerhaft (`setHintChoice('notNow')`), „Später“ im Hinweis darüber bleibt unberührt von diesem Commit.
- **Texte über i18n:** Ja, `locales/de.json`/`en.json`, keine Hardcodierung; englische Fassung sinngemäß und terminologisch gleich aufgebaut.
- **Zustände:** Nach Ablehnung zeigt derselbe Absatz weiterhin den Hinweis, auch beim Knopf „Noch einmal versuchen“ (per Test abgedeckt) – Einwilligungstext bleibt bei jedem Erlauben-Versuch sichtbar, kein Zustand vergisst ihn.
- **CLI:** nicht betroffen.

Urteil: OK
