# Lastschrift: Mandate und Einzug

Lastschriften gehen erst mit Gläubiger und Kürzel der Mandatsreferenz, beides in der [Einrichtung](/hilfe/beitraege#einrichtung). Ansehen darf, wer Beiträge ansehen darf; alles andere braucht das Recht **Lastschriften und Mandate bearbeiten**. Sollliste, Zahlungen und Sätze erklärt die Seite [Beiträge](/hilfe/beitraege).

## Mandate {#mandate}

Für eine Lastschrift braucht der Verein ein unterschriebenes **SEPA-Mandat** des Kontoinhabers. Unter **Mandate** im Menü siehst du alle aktiven Mandate (mit **Zeigen** auch die beendeten): Referenz, Kontoinhaber, die IBAN nur verdeckt, Status, Tag der Unterschrift, wie lange es ohne Einzug gültig bleibt (36 Monate nach dem letzten Einzug) und für wie viele Mitglieder es zahlt.

**Mandat anlegen:** Wähle, ob der Kontoinhaber ein Mitglied ist oder nicht (etwa ein Elternteil), trage seinen Namen ein, wie er auf dem Konto steht (höchstens 70 Zeichen), die **IBAN** (Leerzeichen sind egal, die Seite prüft die Prüfziffer), den Tag der **Unterschrift** (nicht in der Zukunft) und die 1 bis 20 Mitglieder, für die das Mandat zahlt. Steht die IBAN schon bei einem anderen Mandat, nennt die Seite dessen Referenz; nur mit **Trotzdem anlegen** entsteht ein zweites. Ohne **Kürzel der Mandatsreferenz** (siehe [Einrichtung](/hilfe/beitraege#einrichtung)) lässt sich kein Mandat anlegen.

Auf der Seite des Mandats stehen die Zahler mit Namen und die **Vorabankündigungen**. **Ändern**, **Zahler ändern** und **Widerrufen** fragen vorher mit einer Zusammenfassung nach.

- **Formular drucken** öffnet das Mandatsformular mit der Ankündigung der Fälligkeiten in einem neuen Fenster, **Auskunft für Kontoinhaber** zeigt, was das Modul über den Kontoinhaber speichert; beides auf Deutsch oder Englisch und mit voller IBAN. Erlaube dafür Pop-ups für die Seite. Ohne eingetragenen Gläubiger gibt es kein Formular; die Seite verlinkt dann den Schritt der Einrichtung.
- **IBAN anzeigen** zeigt die volle IBAN erst nach einer Rückfrage, nur im Dialog, und jeder Abruf wird mit deinem Zugang protokolliert.
- **Ändern** nimmt einen neuen Namen oder eine neue IBAN; die Bank erfährt die Änderung mit dem nächsten Einzug.
- **Zahler ändern** legt fest, für wen das Mandat zahlt; ohne Mitglied endet es.
- **Widerrufen** trägt den Tag ein, an dem der Kontoinhaber widerrufen hat (zwischen Unterschrift und heute). Ein beendetes Mandat lässt sich nicht wieder aufnehmen.

## Einzug {#einzug}

Unter **Einzug** stehen die Lastschrift-Läufe mit Ausführungstag, Zustand, Zahl der Lastschriften, Summe und dem verdeckten Vereinskonto. **Neuer Einzug** geht wie die Sollstellung in zwei Schritten:

1. **Vorschau:** Vorgegeben ist der früheste mögliche Ausführungstag (Vorlauf aus der Einrichtung, nur Bankarbeitstage); einen späteren Tag bis ein Jahr nach heute kannst du wählen. Die Vorschau nennt Zahl und Summe, das Vereinskonto, die Lastschriften je Mandat und die übersprungenen Posten mit Namen und Grund: kein Zahler, Lastschrift ohne Mandat, Mandat beendet oder abgelaufen, schon in einem anderen Einzug, durch Guthaben gedeckt oder der Einzug ist voll.
2. **Einzug anlegen …** fragt noch einmal nach („Einzug zum 01.12.2026 anlegen: 12 Lastschriften, 1.440,00 €“). Danach stecken die Posten im Einzug und lassen sich nicht stornieren oder korrigieren, bis der Einzug verworfen ist.

Haben sich die Angaben zum Gläubiger seit dem letzten Einzug geändert, zeigt die Vorschau das neue Konto; setze erst nach der Prüfung das Häkchen **Gläubiger-Änderung geprüft**. Auf der Seite des Einzugs lädst du mit **Datei herunterladen** die Datei für die Bank (`lastschrift-<Tag>.xml`, mit vollen IBANs, der Abruf wird protokolliert). Lade sie im Online-Banking hoch und lösche sie danach. Neben dem Einzug steht der Anfang der **Prüfsumme**: Vergleiche sie mit der Upload-Bestätigung deiner Bank. Dann vermerkst du **Bei der Bank eingereicht**; danach gibt es keine Datei mehr. Zeigt der Kontoauszug den Einzug, vermerkst du ihn als [gebucht](#buchen), sonst als [zurückgewiesen](#zurueckweisen). **Verwerfen** gibt die Posten wieder frei, eine heruntergeladene Datei darfst du dann nicht mehr hochladen. Meldet die Seite, dass sich die Datei geändert hat (ein Mandat oder der Gläubiger wurde geändert), verwirf den Einzug und lege einen neuen an.

## Als gebucht vermerken {#buchen}

Hat die Bank den eingereichten Einzug abgebucht und steht die Gutschrift auf dem Kontoauszug, vermerkst du auf der Seite des Einzugs **Als gebucht vermerken**. Das geht erst ab dem Ausführungstag; bis dahin ist der Knopf gesperrt und nennt den Tag. Die Rückfrage nennt Ausführungstag, Zahl der Lastschriften und Summe. Danach entsteht je Posten eine Zahlung „Lastschrift“ mit dem Ausführungstag; die Posten sind damit bezahlt. Oben steht **Gebucht** mit dem gebuchten Betrag. Weicht er von der Summe ab, nennt die Seite das; das sollte nicht vorkommen, gib den Einzug dann der Kassenprüfung zur Klärung. Ein gebuchter Einzug lässt sich nicht mehr zurückweisen.

## Von der Bank zurückgewiesen {#zurueckweisen}

Hat die Bank die Datei abgelehnt oder den Einzug nicht ausgeführt, prüfe zuerst den Kontoauszug: Es darf nichts abgebucht sein. Dann wählst du **Von der Bank zurückgewiesen**, setzt das Häkchen **Kontoauszug geprüft: nichts abgebucht** und bestätigst mit **Zurückweisen**. Es entsteht keine Zahlung, die Posten sind wieder offen und kommen in den nächsten Einzug. Das ist endgültig.

## Rücklastschrift {#ruecklastschrift}

Kommt eine Lastschrift eines gebuchten Einzugs zurück, wählst du auf der Seite des Einzugs an ihrer Zeile **Rücklastschrift erfassen**. Trage den Tag laut Kontoauszug ein (vom Ausführungstag bis heute, höchstens 13 Monate danach) und den **Grund**, den die Bank nennt. Je Posten entsteht eine Zahlung „Rücklastschrift“, die Posten sind wieder offen, und die Zeile zeigt „Zurückgebucht am …“ mit dem Grund.

- **AM04** (Konto nicht gedeckt), **MS02** (Widerspruch), **SL01** (Sperre bei der Bank): Wiedereinzug möglich, siehe [unten](#wiedereinzug).
- **AC06** (Konto gesperrt), **MD06** (Erstattung auf Wunsch), **anderer Grund**: kein Wiedereinzug; kläre die Zahlung mit dem Mitglied.
- **MD01** (kein gültiges Mandat), **AC04** (Konto erloschen): Das Mandat wird ungültig und endet; weitere Lastschriften brauchen ein neues Mandat.

Die **Bankgebühr** ist freiwillig. Trage nur ein, was die Bank dem Verein laut Kontoauszug tatsächlich belastet hat (0,01 € bis 50,00 €), und setze das Häkchen **Gebühr laut Kontoauszug, keine Pauschale**; eine Pauschale ist nur erlaubt, wenn Satzung oder Beitragsordnung sie vorsehen. Bei MD01 gibt es keine Gebühr. Die Gebühr trägt ein Mitglied, für das diese Lastschrift eingezogen wurde – auch wenn es heute nicht mehr über das Mandat zahlt. Waren es mehrere, wählst du, wer sie trägt. Die Gebühr steht als eigener Posten „Bankgebühr Rücklastschrift“ in der Sollliste und wird nie per Lastschrift eingezogen.

## Wiedereinzug und Vorabankündigung {#wiedereinzug}

Zurückgebuchte Posten zieht der nächste Einzug nicht von selbst ein. Die Vorschau zeigt sie unter **Zurückgebuchte Posten wieder einziehen**; nur was du anhakst, kommt in den Einzug, und Zahl und Summe passen sich an. Hat sich die Auswahl inzwischen geändert, lädt die Vorschau neu, und du hakst noch einmal an.

Fehlt einem Mandat die passende **Vorabankündigung** (keine, anderer Tag oder Betrag, älter als die Änderung der IBAN oder zu spät), nennt die Vorschau das mit einem Link zum Mandat. Das sperrt das Anlegen nicht; kündige die Lastschrift dem Kontoinhaber aber vorher an.

Dafür steht unter den Hinweisen der Abschnitt **Vorabankündigung**: **Liste drucken** öffnet die Liste je Mandat (Kontoinhaber, verdeckte IBAN, Betrag, Ausführungstag, Gläubiger-ID) in einem neuen Fenster, **CSV herunterladen** gibt sie als Datei für einen Serienbrief, beides auf Deutsch oder Englisch. Hake Wiedereinzüge vorher an, sonst fehlen sie in der Liste. Mit jeder Liste vermerkt das Modul beim Mandat „Liste erzeugt am“ mit Betrag und Tag als Nachweis, und die Hinweise der Vorschau laden neu. Lösche die CSV-Datei nach dem Serienbrief.

## Nach einer Wiederherstellung {#wiederherstellung}

Nach einer Wiederherstellung aus einem Backup ruhen Einzüge: Ein Banner nennt den Stand der Daten. Prüfe auf dem Kontoauszug, welche Lastschriften seitdem gelaufen sind, und bestätige das mit dem Häkchen; erst dann gehen neue Einzüge, Dateien und Vermerke wieder, auch **Als gebucht vermerken** und **Von der Bank zurückgewiesen**.

## Kassenprüfung {#kassenpruefung}

Unter **Einzug → Kassenprüfung** sehen alle, die Beiträge ansehen dürfen, welche Mandate und Gläubigerdaten seit dem letzten Einzug (nicht verworfen oder zurückgewiesen) angelegt oder geändert wurden: Zeit, Art, Mandatsreferenz (bei gelöschten Mandaten „gelöscht“), die Änderung und eine gekürzte Kennung, wer sie gemacht hat; ohne IBAN und Namen. Mit **Seit** wählst du einen anderen Tag, **Zurücksetzen** nimmt wieder den letzten Einzug; gibt es keinen, zeigt die Seite das ganze Prüfprotokoll der letzten zwei Jahre. **CSV herunterladen** gibt dasselbe als Datei für die Prüfakte.
