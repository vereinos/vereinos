# UX-Review Runde 1
## Befunde
1. [niedrig] `member-new.tsx` – Bei fehlgeschlagenem Laden (Netz/Fehler) sagt der Hinweis „Für deinen Bereich gibt es gerade keine Abteilung zur Auswahl.“ Das stimmt dann nicht ganz; „Erneut versuchen“ passt aber und das Wort „gerade“ entschärft es → optional später ein eigener Text für „konnte nicht geladen werden“.
2. [niedrig] `member-new.tsx` – Bei leerer Liste (nicht Fehler) hilft „Erneut versuchen“ nur selten; ein Satz „Frag den Vorstand, ob deine Rolle stimmt“ wäre hilfreicher → später.
3. [niedrig] `docs/hilfe/de/abteilungen.md` – Aufzählungspunkt „Mitglieder anlegen“ (en „Adding members“) ist stimmig zum Knopf „Mitglied anlegen“/„Add member“; Begriff ist in Oberfläche, Hilfe und docs einheitlich (Rest-Treffer in import.md/konzept meinen kein Knopf-Label). Kein Handlungsbedarf.
4. [niedrig] `ChoiceList` – Der Hinweis steht nicht im Namen, sondern als Beschreibung (aria-describedby); gute Lösung, Zielgröße bleibt erhalten.

Geprüft und gut:
- Texte de/en gekürzt und parallel, per du, ohne Jargon. `departmentHint` kurz, Weg-Satz nur bei Rolle mit „Mitglieder sehen“ und in aria-describedby eingebunden.
- Einladungshinweis nennt den Ort („in den Angaben des Mitglieds“ / „in the member’s details“), nennt keinen Grund zu einem einzelnen Mitglied.
- Leseansicht: Hinweis jetzt als Box oben, `text-body-medium`, Token-Farben; vor der Liste, gut lesbar am Handy.
- Hinweis „keine Abteilung“: nicht beim Laden, Knopf nutzt `members.list.retry`, „Anlegen“ bleibt gesperrt.
- Hilfe Kalender de/en: klarer Satz zu „Konten sehen“; passt zu `editable`.
- Alle neuen Texte über i18n (de + en).
Urteil: OK
