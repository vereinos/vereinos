# UX-Review Runde 1

Geprüft: spec, build, Diff, Texte `personChange.*` (de), Hilfe „Ändern“, `person-change.tsx` (Später/Jetzt nicht, Fehler, Laden). Nicht im Browser gelaufen (E2E laut build nicht ausgeführt).

Gut gelöst: Einstieg an der richtigen Stelle (Personenseite, nur mit Recht, nicht bei Ausgetretenen). Start bei Schritt 2 mit „Schritt 1 erledigt: Name“. „neu“/„entfällt“ als Text plus Symbol, nicht nur Farbe. Feste Karten nennen den Grund und den nächsten Schritt („Gib zuerst einer weiteren Person die Administration“). „Später“ und „Jetzt nicht“ mit erklärendem Satz. Ladefehler mit „Erneut versuchen“. Bei Selbst-Entzug ein Pflicht-Häkchen und ein klarer Warntext. Hilfe de/en vorhanden und mit Anker `#aendern`.

## Befunde
1. [niedrig] `personChange.check.unchanged` – Der Knopf heißt „Nichts geändert“. Das liest sich wie eine Meldung, nicht wie ein Knopf. → Der Knopf bleibt als „Ändern“ (ausgegraut) und der Grund steht im Hinweis darunter. Oder der Hinweis steht sichtbar neben dem Knopf, nicht nur in `aria-describedby`.
2. [niedrig] `personChange.check.submitPlain` – „Ändern“ ist allein wenig aussagekräftig, vor allem nach „Vorher/Nachher“. → „Änderungen speichern“.
3. [niedrig] `personChange.roles.several` – „Bleibt: mehrfach vergeben (…)“ ist für Laien unklar. → „Bleibt, wie es ist: Die Person hat diese Funktion für mehrere Abteilungen. Ändere das einzeln auf der Personenseite.“
4. [niedrig] `personChange.access.locked` und `roles.locked` – Der Weg zum Entsperren steht nur als Text („Weitere Aktionen“). Am Handy ist ein Link „Zur Personenseite“ hilfreicher. → Dort `toPerson` als Link anbieten. Das gilt auch für „Abteilung ändern“, das schon ein Link ist.
5. [niedrig] `personChange.own.text` – „womöglich Rechte, auch um das rückgängig zu machen“ ist etwas verschachtelt. → „Danach fehlen dir vielleicht Rechte, um das wieder rückgängig zu machen.“
6. [niedrig] `personChange.skipHint` – „Später“ merkt nur im Browser-Tab und erinnert nicht. Das passt zur Wellen-Vorgabe von „Person einrichten“. Die Gleichbehandlung ist in Ordnung. → Optional im Hinweis sagen, wo man den Assistenten neu startet („Auf der Personenseite unter Funktion und Zugang“), damit „Jetzt nicht“ nicht nach „weg“ klingt.
7. [niedrig] Wortschatz – „Passkey“ steht im Knopf „Mit Passkey bestätigen und ändern“. Das Wort ist im Produkt etabliert und in Ordnung. Die Hilfe sollte es einmal kurz erklären oder verlinken.

Keine Befunde der Stufe hoch oder mittel: Der Ablauf ist kurz, die Standardwerte stimmen (Ist-Stand vorbelegt), nichts wird doppelt abgefragt, Fehler sagen, was zu tun ist, und leer, lädt, Fehler und ohne Rechte sind bedacht. „Ohne KI“ ist hier nicht betroffen.

Urteil: OK
