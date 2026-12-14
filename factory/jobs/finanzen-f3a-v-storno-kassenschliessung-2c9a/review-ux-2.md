# UX-Review Runde 2
## Befunde
Behoben aus Runde 1:
- Kassenbuch-Hinweis (mittel): Je Buchung steht nur noch eine Zeile „Storno nicht möglich: Kasse „…“ ist geschlossen.“, darunter der Knopf „Warum? Wie weiter?“ (aria-expanded, aria-controls, Buchungsnummer im Label, Pfeil dreht sich). Aufgeklappt folgen Grund, nächster Schritt, „Zu den Konten“ bzw. „Frag den Vorstand oder die Kasse.“ und die Hilfe. Die Fotos mobile-hell 05 und 06 sowie mobile-dunkel 06 zeigen das ruhig und gut lesbar. Das gilt auch für die Zielkonto-Hälfte (Buchung 0011 „Kassenbestand bei Schließung“). Hell und dunkel haben genug Kontrast. Der zugeklappte Zustand ist deutlich kürzer als vorher.
- Vier-Augen (mittel): Hinweistext und Hilfe `finanzen-festkasse#storno` nennen jetzt beides, nämlich Wieder-Aktivieren und Storno je durch eine zweite Person mit Leserecht. Die Hilfe ist in de und en gleich lang (56 Zeilen), de und en sind inhaltlich parallel. Verlinkt ist „wer entscheiden darf“.
- Niedrig: „(dort als „deaktiviert“ gekennzeichnet)“ steht in der Hilfe. „Der Vorschlag bleibt so lange offen.“ steht im Eingangskorb-Fehler (`cash_box_closed_inbox`).

Neue oder offene Punkte:
1. [niedrig] locales de/en `reverseClosedNextFourEyes` – Der Vier-Augen-Absatz hat vier Sätze. Er steht nur im aufgeklappten Bereich und ist dort vertretbar. Der letzte Satz ist sperrig („Das Aktivieren und auch das Storno bestätigt je eine zweite Person“; englisch „The reactivation and the reversal too are each confirmed“) → etwa: „Beides, Aktivieren und Storno, bestätigt jeweils eine zweite Person; sie braucht dafür das Recht „Kassenbuch, Konten und Auswertungen ansehen“.“
2. [niedrig] `cash_box_closed_inbox` – „so lange“ nennt kein Ende → „Der Vorschlag bleibt offen, bis die Kasse wieder aktiv ist.“
3. [niedrig] Foto 06 – Im aufgeklappten Zustand liegt „Zu den Konten“ hinter der unteren Leiste. Das ist nur der Bildausschnitt, die Seite scrollt. Die Fotos zeigen den Vier-Augen-Text nicht, weil die Browserprüfung ohne Vier-Augen läuft; der lange Satz ist daher nur im Test und nicht auf dem Foto belegt.

Zustände: Der Bereich ist im Standard zugeklappt (hidden). Es gibt Varianten mit und ohne Einrichten-Recht und mit und ohne Vier-Augen. Alle Texte laufen über i18n in de und en.
Urteil: OK
