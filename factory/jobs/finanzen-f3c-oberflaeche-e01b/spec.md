# Finanzen F3c-i: Kasse zählen und Tageslosung (Oberfläche)

## Ziel
Thekendienst und Kassenwart zählen nach Schichtende am Handy die Barkasse. Das Backend aus F3a kann das schon, eine Oberfläche dafür fehlt. Nach diesem Job zählen sie mit Stückelung in einer Seite und sehen Ist, Soll und Differenz sofort. Die Tageslosung (`OPEN_TILL`) bzw. die Kassendifferenz (`LEDGER`) wird mit einem Tipp gebucht, danach druckt man den Kassenbericht Tag bzw. das Zählprotokoll.

## Umfang
- **Theke einrichten:** Der Konto-Dialog aus F2a-ii setzt `cash_mode` schon (Anlegen und `PATCH`). Eine Theke ist also eine Barkasse mit „offene Ladenkasse“. Hier wird nichts gebaut, nur die Hilfe verweist darauf.
- **Einstieg:** `pages/ledger.tsx` zeigt bei einer aktiven Barkasse mit `finanzen.buchen` den Knopf „Kasse zählen“. Er öffnet `/count?account=<id>`. Im Menü bleibt „Kassenbuch“ aktiv (`also` in `lib/nav.ts`), es gibt keinen neuen Menüpunkt.
- **Neue Seite `pages/count.tsx`** (Route in `app.tsx`, nur mit `book`, sonst die Seite ohne Zugang):
  - Oben stehen Konto (Chips der aktiven Barkassen), Modus und Tag. Vorbelegt ist `me.today`, wählbar sind die Tage von `last_counted_on` bis heute. Die Vorschau kommt über `GET /api/accounts/{id}/count?day=`.
  - Dann folgen 15 Zeilen Stückelung (500 € … 1 ct), je eine Eingabe „Stück“ mit `inputMode="numeric"`, nur Ziffern 0–1.000.000 und der Zeilensumme daneben. Eine Leiste am unteren Rand bleibt sichtbar und zeigt laufend **Gezählt**, **Laut Kassenbuch** und **Differenz**. Der Soll lässt sich aufklappen: Anfangsbestand, Einnahmen, Losung, Ausgaben, Umbuchungen.
  - `OPEN_TILL`, Differenz > 0: Es gibt eine Zeile „Tageslosung“ mit Betrag = Differenz (nur Anzeige). Als Kategorie ist `bar_sales` vorgeschlagen, wenn sie aktiv ist, sonst muss man wählen. Zur Wahl stehen nur Kategorien mit Richtung `IN`/`BOTH`. Der Bereich ist Pflicht, der Vorschlag kommt wie beim Buchen aus `lineArea` (Kategorie, dann Konto). Bei Differenz = 0 wird nur gezählt. Bei Differenz < 0 ist „Speichern“ gesperrt. Ein Hinweis fragt dann „Ausgaben oder Entnahmen noch nicht gebucht?“ und verlinkt auf `/book`.
  - `LEDGER`, Differenz ≠ 0: Die Begründung (1–140 Zeichen) ist Pflicht und hat den Hinweis „keine Namen“. Kategorie (Vorschlag `cash_difference`, passende Richtung `IN` bei Überschuss bzw. `OUT` bei Fehlbetrag oder `BOTH`) und Bereich sind Pflicht. Bei Differenz = 0 gibt es weder Zeile noch Begründung.
  - Der Rumpf entsteht in einer reinen Funktion `countBody()` in `lib/count.ts`: `{counted_on, denominations (nur Anzahl > 0), book_cents aus der Vorschau, lines?, reason?}`. Die Formregeln sind die von F3a. `countTotal()` rechnet in ganzen Cent.
  - Nach `201` kommt eine Ansicht „Gezählt“ mit Ist, Soll, Differenz und gegebenenfalls Belegnummer. Der Knopf „Kassenbericht drucken“ (`OPEN_TILL`) bzw. „Zählprotokoll drucken“ (`LEDGER`) ruft `openPrintout` aus `@vereinos/ui/lib/printout` im Klick auf. „Fertig“ führt zum Kassenbuch des Kontos.
  - Unten steht „Zählungen <Jahr>“ (`GET …/counts?year=`) mit Tag, Ist, Differenz, Belegnummer und je einem Druckknopf.
- **API/Typen:** `lib/api.ts` (`countPreview`, `saveCount`, `counts`, `countReport` als Blob), `types.ts` (`CountPreview`, `Count`, `CountInput`), `api/hooks.ts` (Schlüssel `counts`). Nach dem Speichern werden Konten, Buchungen, Übersicht und Zählungen neu geladen.
- **Fehler:** `lib/errors.ts` bekommt `not_cash`, `takings_negative`, `count_order`, `count_changed` und `day_counted` mit eigenem Text in de und en. `day_counted` gilt auch beim Buchen und beim Storno. Bei `count_changed` wird die Vorschau neu geladen, die Stückelung bleibt, und die Meldung nennt den neuen Soll.
- **Texte** in `locales/de.json` und `en.json`. Die neue Hilfeseite `docs/hilfe/{de,en}/finanzen-zaehlen.md` hat die Anker `zaehlen`, `tageslosung`, `differenz` und `bericht` und höchstens 60 Zeilen. Sie wird in `docs/hilfe/hilfe_test.go` eingetragen. `finanzen-einrichten.md` bekommt einen Satz „Theke = offene Ladenkasse“ mit Link.
- **Browserprüfung:** `web/e2e/flows/finanzen/zaehlen.spec.ts`, Zeile in `docs/browserpruefung.md`, Fake-Routen im Testserver.
- `modules/finanzen/module.json` und README bekommen Version **2026.11.14**. Es gibt keine Migration und keine Go-Änderung außer der Versionsangabe.

## Nicht im Umfang
Teilkassen-Oberfläche (F3c-ii), Festkasse (F3a-ii, im Backend noch nicht da), Aufteilen der Losung auf mehrere Positionen, Zwischenspeichern einer angefangenen Zählung, Erinnerungen, Zeuge und alles aus F4a (Migration 0008, Version 2026.11.15).

## Akzeptanzkriterien
1. Im Kassenbuch hat eine aktive Barkasse mit `finanzen.buchen` den Knopf „Kasse zählen“. Ohne `finanzen.buchen`, bei einem Girokonto und bei einem inaktiven Konto fehlt er. Ohne `finanzen.buchen` zeigt `/count` die Seite ohne Zugang (vitest).
2. Die Seite lädt die Vorschau für heute und bei jedem Wechsel von Tag oder Konto neu. Sie zeigt Modus, Soll, die aufklappbare Herleitung und den letzten Zähltag. Tage vor `last_counted_on` und in der Zukunft sind nicht wählbar.
3. `countTotal`/`countBody` sind tabellengetestet: alle 15 Stückelungen, Anzahl 0 fehlt im Rumpf, die Grenze 1.000.000, Nicht-Ziffern abgelehnt, keine Fließkomma-Rundung. Die Formregeln je Modus und Differenz (>0, =0, <0) stimmen mit F3a überein.
4. Beim Tippen ändern sich Zeilensumme, Gezählt und Differenz sofort ohne Serveraufruf. Die Summenleiste bleibt bei 360 px sichtbar.
5. `OPEN_TILL` mit Differenz > 0: Der POST enthält genau eine Position mit Betrag = Differenz, Kategorie `bar_sales` (Vorschlag) und Bereich. Bei Differenz < 0 ist „Speichern“ gesperrt, der Hinweis mit dem Link zu „Buchen“ ist da, und es geht kein POST raus.
6. `LEDGER` mit Differenz ≠ 0: Ohne Begründung, Kategorie oder Bereich zeigt das Formular Fehler am Feld, und es geht kein POST raus. Zur Wahl stehen nur Kategorien passender Richtung. Mit Differenz = 0 enthält der POST weder `lines` noch `reason`.
7. Ein Doppeltipp auf „Speichern“ sendet genau einen POST. Bei offener Restore-Sperre oder offline ist „Speichern“ gesperrt und erklärt.
8. Fehlercodes: `count_changed` lädt die Vorschau neu, behält die Stückelung und zeigt den neuen Soll. `takings_negative`, `count_order`, `day_counted`, `not_cash`, `year_closed`, `account_inactive` und `restore_unconfirmed` haben je einen eigenen Text. `day_counted` erscheint auch beim Buchen und beim Storno (vitest mit Fake-Server).
9. Nach `201` zeigt die Ansicht Ist, Soll, Differenz und Belegnummer. „Kassenbericht drucken“ öffnet über `openPrintout` ein Fenster mit `…/counts/{count}/report`. Ein blockiertes Pop-up gibt eine eigene Meldung. Kassenbuch und Zählungsliste zeigen die neue Losung, ohne dass man die Seite neu lädt.
10. Die Liste „Zählungen“ zeigt die Zählungen des Jahres, die neueste zuerst. Jede lässt sich erneut drucken.
11. Alle Texte gibt es in de und en (i18n-Test). `finanzen-zaehlen` hat in beiden Sprachen höchstens 60 Zeilen, `hilfe_test.go` ist grün, und die HelpLinks der Seite zeigen auf die Anker. Es gibt keine festen Farben (`no-fixed-colors.test.ts`).
12. `./scripts/browsercheck` mit dem Ablauf `finanzen/zaehlen` ist grün: 360 px und Desktop, hell und dunkel, axe, CSP, kein waagrechtes Scrollen, Zahlentastatur über `inputMode`. Version 2026.11.14 ist in `module.json` und README, `./scripts/check` ist grün.

## Sicherheit & Datenschutz
- Die Oberfläche blendet nur aus, entscheiden tut der Server (`finanzen.buchen` für Vorschau und POST, `finanzen.lesen` für Liste und Bericht).
- Es gibt keine personenbezogenen Daten außer dem Freitext `reason`, deshalb steht der Hinweis „keine Namen“ am Feld. Nichts landet in `localStorage`/`sessionStorage` oder in der URL außer Konto-ID und Tag. Der Druck läuft über ein Blob ohne `opener`, die URL wird danach widerrufen.
- Modulgrenzen bleiben: keine neue Kern-Berechtigung und keine neue Route.

## Bedienung
- 360 px zuerst: eine Spalte, große Eingabefelder, Enter/„Weiter“ springt zur nächsten Stückelung, die Summenleiste ist unten fixiert, der Druckknopf ist groß. Ab 600 px stehen Stückelung und Ergebnis nebeneinander.
- Die Seite ist kein Assistent, sondern eine Arbeitsseite. „Später“/„Jetzt nicht“ entfallen. Wer abbricht, verlässt die Seite, und nichts wird gespeichert.
- Alle Texte laufen über i18n, Farben über Material-3-Tokens. Die Differenz ist nicht nur farbig, sondern auch mit Vorzeichen und Wort („Überschuss“/„Fehlbetrag“) markiert.

## Vorbild
Papiervordrucke „Kassenbericht offene Ladenkasse“ und Zählprotokolle mit Stückelung (siehe F3a). Wir übernehmen die Zähltabelle mit laufender Summe, aber keine Kassenfunktion und keine Einzelverkäufe.

## Später
- **F3c-ii Teilkassen-Oberfläche:**
  - `Me.sub_cash` und eine Berechtigung `subCash` in `lib/rights.ts`: Die App öffnet mit `finanzen.teilkasse` auch ohne `finanzen.lesen`. Übersicht und Einrichten sind ausgeblendet, es gibt nur die eigenen Konten, und bei `503 core_unavailable` steht eine verständliche Meldung.
  - Zuordnung Konto ↔ Rolle auf der Kontenseite (nur `finanzen.einrichten`, `GET /api/sub-cash`, `PUT /api/accounts/{id}/sub-cash`). Für die Rollennamen gibt es noch keine Modul-Route. Klein ergänzen: `GET /api/roles` (`finanzen.einrichten`, `partialDeny`), die aus `coredir` nur `{id, name}` liefert, ohne Inhaber und ohne Speicherung, nach dem Muster von `GET /api/departments`. Dazu kommt die Empfehlung aus der README, nur Rollen mit `finanzen.teilkasse` zuzuordnen.
- Losung auf mehrere Positionen aufteilen, angefangene Zählung zwischenspeichern, Festkasse öffnen/schließen (nach F3a-ii), eigener Menüpunkt „Zählen“, falls der Thekendienst ihn braucht.
