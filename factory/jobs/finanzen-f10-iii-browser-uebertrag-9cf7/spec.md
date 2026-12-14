# Finanzen F10-iii: Browserprüfung Übertragskorrektur im Durchgang „Vorjahr“

## Ziel
Die Übertragskorrektur (F4a-iii) ist bisher nur mit Go-Tests und vitest gegen eine nachgestellte API belegt. Kassenwartinnen sehen sie selten, aber dann bei einem endgültigen Schritt, dem Jahresabschluss. Nach diesem Job laufen Konflikt, Vormerken, Abschluss und die Kennzeichnung danach (Kassenbuch, Übersicht, Kassenbericht, Prüfseite) über die echten Server-Wege, bei 360 px und am Desktop, hell und dunkel. Gefundene Fehler im Produkt werden zu bekannten Fehlern mit Ticket.

## Umfang
**Server-Regeln, aus denen der Aufbau folgt** (store/closing.go, carry.go, accounts.go, counts.go): Ein Anfangsbestand lässt sich nicht mehr ändern, sobald das Konto im Jahr Buchungen oder Zählungen hat. Zählungen müssen in der Reihenfolge der Tage liegen. Ein Konto, das nach dem Jahr angelegt wurde, gehört nur dann zum Abschluss, wenn es im Jahr einen Anfangsbestand oder Buchungen hat. Ein Konflikt durch eine Zählung lässt sich deshalb nicht zurücknehmen. Ein Konflikt durch „fiele ins Minus“ verschwindet dagegen, wenn die Ausgabe am selben Tag storniert wird. Auf der Zählseite lässt sich das Datum wählen (ein vergangener Tag in einem offenen Jahr). Ein nicht korrigierbarer Fall lässt sich bei einer Barkasse über normale Wege nicht erzeugen (E ≥ 0, |O − E| ≤ 1 Mrd. €).

**Gewählt: Variante (a) mit (b).** Eine eigene Barkasse `B1` neben K1 (`CASH` aus `flows/finanzen/steps.ts`, Kassenbuch-Modus). Sie lebt erst ab Y-2. Y-3, der Prüfvermerk und alle Zahlen von K1 bleiben gleich.
- **Setup** (`setup.ts`), nach dem Abschluss von Y-3 und vor dem von Y-2:
  - B1 anlegen mit Anfangsbestand Y-2 = 50,00 €. Zählung am 31.12.Y-2 mit 50,00 € (über `/count` mit Datumsfeld).
  - Anfangsbestand Y-1 von Hand 80,00 €. Zählung am 02.01.Y-1 mit 80,00 €.
  - `/closing?year=Y-2`: Prüfpunkt `carry_possible` rot, Karte B1 (80,00 / 50,00 / +30,00, Einnahme).
  - Dialog „Vormerken“ mit Grund „Anfangsbestand vertippt“ (ohne Namen), Bereich vorbelegt, Häkchen.
  - Abschluss-Bestätigung nennt die Korrektur. Danach Abschluss, Meldung, Hinweis „Kasse bald zählen“ mit Link auf `/count`, alles mit `vos.check`.
  - Danach eine Zählung am 31.12.Y-1 mit 80,00 € (damit `cash_counted` für Y-1 grün bleibt) und der Anfangsbestand Y von Hand 150,00 €. Ergebnis: Y-1 ist weiter „bereit zum Abschluss“ (der Übertrag 80 → 150 ist kein Konflikt, weil B1 in Y nicht gezählt ist und nicht ins Minus fällt).
  - Die übrigen Schritte des Setups bleiben (Vermerk Y-3 usw.). `expectChecksMet` entfällt nur beim Abschluss von Y-2.
- **Neuer Ablauf `flows/finanzen-vorjahr/uebertrag.spec.ts`**, in allen vier Projekten:
  - **„Übertragskorrektur vormerken Y-1“** unter der neuen Sperre `finanzen-vorjahr-y1`. Ablauf:
    - Anna bucht auf B1 eine Ausgabe von 120,00 € am heutigen Tag (mit 150,00 € Anfangsbestand bleibt B1 bei 30,00 €). Ab dem Übertrag E = 80,00 € fiele B1 ins Minus. Daraus entsteht ein korrigierbarer Konflikt für Y-1 über +70,00 € (Einnahme).
    - `/closing?year=Y-1` zeigt den roten Prüfpunkt mit dem Hinweis auf die Korrektur und die Karte.
    - Im Dialog: Feldfehler (Grund fehlt, Häkchen fehlt) mit Fokus am ersten Feld, „Abbrechen“, Vormerken, Ändern, Entfernen (Statusmeldung, Fokus), erneut Vormerken.
    - K1-Auszug 1040,00 eintragen. Die Bestätigung nennt B1, 70,00 € und den 1.1.Y. Dann „Abbrechen“.
    - **Aufräumen im `finally`:** Storno der Ausgabe **mit ihrem Buchungstag** (nicht „heute“, damit auch ein Lauf über Mitternacht sauber bleibt). Danach ist `carry_possible` wieder grün, geprüft über `GET …/closing`.
  - **„Übertragskorrektur Y-1 sichtbar“**, nur lesend, ohne Sperre:
    - Kassenbuch `/?year=Y-1&account=<B1>`: Chip „Übertragskorrektur“, Grund, kein Knopf „Stornieren“ (Gegenprobe: K1-Buchung in Y-1 hat ihn). Am Desktop als Tabelle, mobil als Karte.
    - Jahresübersicht Y-1 mit Hinweissatz. Kassenbericht Y-1 im Druckfenster (`printWindow`) mit Hinweissatz.
    - `/audit?year=Y-1` (als Ina): Abschnitt „Übertragskorrekturen am 1.1. (1)“ aufgeklappt mit B1, +30,00 € und Grund. `/audit?year=Y-2`: Abschnitt Abschluss nennt die Belegnummer der Korrektur.
- **`abschluss.spec.ts`** (F10-i), nur zwei kleine Änderungen:
  - „Abschluss bereit“ läuft unter `finanzen-vorjahr-y1`, sonst sähe es den zeitweiligen Konflikt.
  - Der Text „übernommen aus dem Abschluss Y-2“ wird auf die Zeile von K1 eingeschränkt, denn jetzt ist auch B1 übernommen (strict mode). Der Inhalt der Prüfungen bleibt gleich.
  - `pruefung.spec.ts`, `audit.tsx`, `closing.tsx` und die Druckvorlagen werden **nicht** angefasst (F4c-iv läuft parallel).
- **Bekannte Fehler:** `knownBug`/`attempt`/`knownBugWas` als Kopie in die neue Datei `flows/finanzen-vorjahr/known.ts`, nicht aus `pruefung.spec.ts` herausgezogen. Ticket „Finanzen F4a-iv“, Mechanik wie F10-ii (Vorbedingung, dann Ziel-expect, aufräumen vor dem Markieren). In `build.md` unter „Im Produkt gefunden“, mit einem Vorschlag für die Backlog-Zeile.
- **Bei 360 px** wird jeder geprüfte Teil vor `vos.check` mit `show()` ins Bild gescrollt. Konstanten (Beträge, Grund) stehen in `years.ts`.
- **`docs/browserpruefung.md`:**
  - B1 und die Beträge je Jahr
  - warum der Konflikt in Y-1 zeitweilig und über „fiele ins Minus“ entsteht
  - die Sperre `-y1`
  - die Zeilen in der Ablauf-Tabelle
  - die Laufzeit
  - die Lücke (nicht korrigierbarer Fall)
- **Laufzeit-Schätzung:** Das Setup braucht +15–20 s. Unter `-y1` laufen nacheinander „Abschluss bereit“ (~7 s) und „vormerken“ (~20 s), je Projekt, zusammen ~110 s. Das läuft parallel zur Kette unter `-y2` (~70 s). Der Durchgang „Vorjahr“ wächst damit von ~90 s auf **~140–170 s**. Liegt die Messung über 3 min, kommen Feldfehler, Ändern und Entfernen in einen eigenen Test mit Tag `@fokus` (nur helle Projekte, `grepInvert` wie gehabt, kein frühes `return`).

## Nicht im Umfang
- Jede Änderung an `modules/`, `web/finanzen/src`, `web/ui`, `core/`, `sdk/`, `packaging/`. Der Testkern bleibt unverändert, Ina hat schon `finanzen.lesen`.
- Ein nicht korrigierbarer Konflikt im Browser.
- Wiederöffnen von Y-2 mit erneutem Abschluss und Korrektur.
- Die Teilkasse, die die Korrektur sieht.
- Den Prüfbericht als Ausdruck mit der Korrektur: Die Druckvorlagen ändert F4c-iv.

## Akzeptanzkriterien
1. Das Setup baut B1 nur über Klicks auf:
   - Zählungen am 31.12.Y-2, 02.01.Y-1 und 31.12.Y-1 über das Datumsfeld von `/count`.
   - Y-2 abgeschlossen mit genau einer Übertragskorrektur +30,00 € am 1.1.Y-1.
   - Y-1 und Y offen, Vermerk Y-3 unverändert.
   
   `vos.check` prüft dabei Karte, Vormerk-Dialog, Bestätigung mit Korrektur, Erfolgsmeldung und „Kasse bald zählen“ mit Link auf `/count`.
2. Alle Tests in `abschluss.spec.ts` und `pruefung.spec.ts` bleiben grün, abgesehen von den beiden genannten Änderungen in `abschluss.spec.ts`. `pruefung.spec.ts` ist unverändert: Y-2 hat weiter 0 Übertragskorrekturen am 1.1., Y-3 hat 1 Buchung. Die Zahl der bekannten Fehler aus F4c-iv bleibt gleich.
3. „vormerken Y-1“ zeigt in allen vier Projekten mit `vos.check` den roten Prüfpunkt „Anfangsbestände lassen sich übernehmen“ mit dem Hinweis auf die Korrektur und die Karte B1 mit 150,00 € / 80,00 € / +70,00 € und der Richtung „Einnahme am 1.1.Y“.
4. Der Dialog zeigt Feldfehler bei fehlendem Grund und fehlendem Häkchen, mit `aria-invalid` und Fokus am ersten fehlerhaften Feld. „Abbrechen“ merkt nichts vor. Vormerken, Ändern (neuer Grund sichtbar) und Entfernen (Statusmeldung „entfernt“) setzen den Fokus jeweils sinnvoll zurück. Jeder Zustand wird mit `vos.check` geprüft.
5. Mit Vormerkung und K1-Auszug ist „Jahr Y-1 abschließen“ frei. Die Bestätigung nennt B1, 70,00 € und den 1.1.Y. Nach „Abbrechen“ ist Y-1 offen (`GET /api/years`).
6. Nach jedem Lauf von „vormerken Y-1“, auch einem roten, ist die Ausgabe am selben Tag storniert und `carry_possible` für Y-1 erfüllt. Belegt wird das mit einer Gegenprobe: ein absichtlich roter Schritt, danach bleibt „Abschluss bereit“ in den anderen Projekten grün.
7. Im Kassenbuch von Y-1 hat die Korrektur den Chip „Übertragskorrektur“ und den Grund, aber keinen Knopf „Stornieren“. Eine K1-Buchung hat den Knopf. Das gilt für die Tabelle am Desktop und die Karte bei 360 px, jeweils mit `vos.check`.
8. Die Jahresübersicht Y-1 und der Kassenbericht Y-1 enthalten den Hinweissatz aus R4-y. Das Druckfenster hat `opener = null`, kein `sub-`, keinen Konsolen- oder CSP-Befund und einen Screenshot.
9. Die Prüfseite Y-1 zeigt den Abschnitt „Übertragskorrekturen am 1.1. (1)“ mit B1, Betrag und Grund. Die Prüfseite Y-2 nennt im Abschnitt Abschluss die Belegnummer der Korrektur. Beides wird mit `vos.check` geprüft.
10. `./scripts/browsercheck --module finanzen` ist zweimal hintereinander grün, ohne Wiederholungen. Der Durchgang „Vorjahr“ braucht warm ≤ 3 min, die Zeit steht in `docs/browserpruefung.md`. Neue Fehler stehen nur als `knownBug` mit „Finanzen F4a-iv“ da. `git diff main -- modules/ web/finanzen/src web/ui core/ sdk/ packaging/ web/e2e/flows/finanzen-vorjahr/pruefung.spec.ts` ist leer, und `./scripts/check` ist grün.

## Sicherheit & Datenschutz
- Gründe und Texte sind erfunden und enthalten keine Namen („Anfangsbestand vertippt“, Ausgabe „Material Probe {slot}“). Die Datenbank liegt im tmpfs des zweiten Durchgangs.
- Rechte bleiben unverändert. Anna (`finanzen.abschliessen`) merkt vor und bucht. Ina sieht die Prüfseite nur lesend. Kein Weg an der Oberfläche vorbei: keine API-Schreibzugriffe, keine Datenbank, keine Test-Uhr.
- Der Testkern kommt weiter nicht ins Paket.

## Vorbild
F10-ii: Sperre mit Aufräumen im `finally`, `knownBug` vor dem Ziel-expect, `printWindow`, `@fokus` mit `grepInvert`. F10-i: Setup nur über Klicks, Jahre aus `GET /api/years`.

## Später
- `knownBug`-Hilfen in einer Datei zusammenführen (`known.ts` und `pruefung.spec.ts`), nach dem Merge von F4c-iv.
- Ein nicht korrigierbarer Konflikt im Browser. Er ist über normale Wege nicht erreichbar, nur mit einem Test-Weg im Modul.
- Der Prüfbericht mit Korrektur im Druckfenster, nach F4c-iv.
- Wiederöffnen von Y-2 bestätigen und erneut abschließen: Die Korrektur bleibt stehen, ein neuer Konflikt entsteht nur bei geändertem Endbestand.
