# UX-Review Runde 1

Diese Runde liefert noch keine Oberfläche und keine CLI, sondern die REST-API (`/api/v1/members`) und zwei Dokumente (`docs/mitglieder.md`, `docs/konfiguration.md`). Bewertet wurden Feldnamen, Statuswerte, Fehlercodes und die Texte in den Dokumenten als Grundlage für die späteren Formulare, die CLI (#8) und die Übersetzungen.

## Assistent
Nicht betroffen. Es gibt keinen mehrstufigen Vorgang, der eine Assistentenführung bräuchte (reine Datenverwaltung: anlegen/ändern/austreten lassen), und diese Runde baut explizit keine Oberfläche. „Später“/„Jetzt nicht“ sind für Job #11 zu prüfen.

## Ablauf
Wenige, sinnvolle Felder (nur Name und zwei Daten), sinnvoller Standardfilter (`status=active`), ein PATCH ohne Felder ist ein harmloser No-Op statt eines Fehlers, ein erneuter `leave`-Aufruf korrigiert ein falsches Austrittsdatum ohne Rückfrage – das passt zur Vorgabe „Rückgängig statt Rückfrage“. Positiv: `erase_after` wird direkt mitgeliefert, ein Vorstand sieht also sofort, wie lange ein ausgetretenes Mitglied noch gespeichert bleibt, ohne das selbst nachzurechnen.

## Texte und Fehlercodes
Die Fehlerstruktur (`{"error":"invalid","fields":{...}}` mit festen Codes) ist eine gute Grundlage für i18n: Feldnamen entsprechen den JSON-Feldern, die später auch Formularfelder heißen werden. `docs/mitglieder.md` erklärt Zweck, Fristen und Fehlercodes in einfachem Deutsch, inklusive nachvollziehbarer Begründung für die 3 Jahre Löschfrist – gut geeignet, falls ein Vorstand das selbst nachlesen will.

## CLI
Nicht betroffen – diese Runde ändert keine CLI-Befehle.

## Zustände
Leer (`{"members":[]}`), keine Rechte (403), nicht angemeldet (401, auch bei unbekannter id und ungültigem Body – kein Informationsleck), nicht gefunden (404), zu groß (413), falscher Content-Type (415), interner Fehler (500, auch wenn der Authorizer selbst ausfällt statt fälschlich als „nicht angemeldet“ zu erscheinen) – alle sauber abgedeckt. „Ohne KI“ ist hier nicht einschlägig.

## Befunde
1. [niedrig] `GET /api/v1/members` (Antwort `{"members":[...], "limit":…, "offset":…}`, `docs/mitglieder.md` API-Abschnitt) – Es fehlt eine Gesamtzahl oder ein `has_more`-Hinweis. Bei mehr als 100 aktiven Mitgliedern (für größere Vereine nicht selten) sieht ein Vorstand beim Standardaufruf nur die ersten 100 ohne Hinweis, dass mehr existieren; die künftige CLI/Oberfläche kann ohne diesen Hinweis kein „100 von 240“ anzeigen. Lässt sich aber jederzeit additiv (ohne Bruch) nachrüsten, solange noch kein Client davon abhängt. → Vor Beginn von #8/#11 ein `total`-Feld ergänzen, damit Paginierung von Anfang an korrekt dargestellt werden kann.
2. [niedrig] Sortierung (`members.go: List`, `docs/mitglieder.md` Abschnitt „Grenzen“) – Binäre Sortierung nach Unicode-Codepunkten setzt Namen, die mit Ö/Ä/Ü oder anderen Nicht-ASCII-Buchstaben beginnen (z. B. „Özdemir“, „Ünal“), hinter „Z“. Das ist für den Kern eine vertretbare, bewusst dokumentierte Entscheidung (keine ICU-Abhängigkeit in der Kernbibliothek, Stdlib-first) und bereits ehrlich als Grenze benannt. Für Vorstände, die bei einer Mitgliederversammlung alphabetisch nach Nachnamen vorgehen, wirkt ein solcher Eintrag am Ende der Liste aber wie ein Fehler, nicht wie Absicht. → Die Erwartung „sprachgerechte Sortierung“ nicht nur in diesem Job, sondern auch in die Specs von #8 (CLI) und #11 (Oberfläche) übernehmen, damit sie zwischen den Jobs nicht verloren geht.
3. [niedrig] Fehlercode `invalid_chars` (`docs/mitglieder.md` Fehlertabelle) – Wird u. a. ausgelöst, wenn beim Einfügen aus Word/Excel/E-Mail unsichtbare Steuer- oder Schreibrichtungszeichen in einem Namen landen – für ehrenamtliche Vorstände ein realistischer Fall. Der Code allein sagt nicht, was zu tun ist. → Für die spätere Übersetzung schon jetzt vormerken, dass der Oberflächentext zu `invalid_chars` konkret auf „unsichtbare Zeichen, z. B. beim Einfügen aus Word“ hinweisen und zum Neu-Eintippen raten sollte, statt nur „ungültige Zeichen“.
4. [niedrig] Austritt zurücknehmen fehlt (bewusst außerhalb des Umfangs, siehe Spec „Später“) – Ein Kassierer, der sich beim Austrittsdatum vertut oder ein Austritt doch nicht wirksam wird, kann `left_on` nur auf ein anderes Datum setzen, nicht auf „kein Austritt“ zurücksetzen. Korrekt als Folge-Arbeit vermerkt; nur als Erinnerung, dass dieser Fall in der Praxis recht häufig vorkommt und bei der Priorisierung von #4/#5-Folgearbeiten nicht zu kurz kommen sollte.

Keiner der Befunde betrifft diese Runde blockierend: Alle sind bereits (teilweise) dokumentiert, additiv nachrüstbar oder ausdrücklich auf Folge-Jobs verschoben.

Urteil: OK
