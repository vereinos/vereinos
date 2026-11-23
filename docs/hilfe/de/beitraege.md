# Beiträge

Mit dem Modul Beiträge führt die Kasse die Mitgliedsbeiträge des Vereins: welche Beiträge gelten, wer eine Ermäßigung hat, wer für wen zahlt und was jedes Mitglied je Zeitraum schuldet. Ansehen darf, wer das Recht **Beiträge und Auswertungen ansehen** hat; ändern und die Sollstellung anlegen nur mit **Beitragssätze, Ermäßigungen und Zahler pflegen**. Die Beiträge brauchen Netz.

## Einrichtung {#einrichtung}

Unter **Einrichtung** im Menü (Recht **Beiträge einrichten**) richtest du das Modul in fünf Schritten ein; dort änderst du die Einstellungen auch später. (1) **Einstellungen:** wie viel zahlt, wer im Laufe eines Zeitraums eintritt, der **Vorlauf** der Lastschrift in Bankarbeitstagen (1 bis 10, frag deine Bank) und die **Ankündigung** vor dem Einzug (1 bis 60 Tage, üblich 14, weniger nur, wenn Satzung, Beitragsordnung oder Mandat das vorsehen); die Vorgaben passen für die meisten Vereine. (2) **Beitragssätze prüfen:** Fehlt einer Beitragsart der [Beitragssatz](#saetze), legt die Sollstellung für sie nichts an. (3) **Gläubiger:** Name und Anschrift des Vereins, wie sie auf dem Mandatsformular stehen sollen, die **Gläubiger-ID** und die IBAN des Vereinskontos; ohne Gläubiger-ID lass die Felder leer. Gespeichert zeigt die Seite das Konto nur verdeckt, mit **Ändern** gibst du alles neu ein. (4) **Mandatsreferenz:** das **Kürzel** (A bis Z und Ziffern, 1 bis 10 Zeichen), mit dem jede Mandatsreferenz beginnt (TSV-1, TSV-2 …); mit gespeichertem Gläubiger schlägt die Seite eines aus dem Vereinsnamen vor. (5) **Zusammenfassung:** was erledigt ist und was fehlt, mit **Zum Schritt**.

**Gläubiger-ID beantragen:** In Deutschland vergibt sie die Deutsche Bundesbank kostenlos über ihr Online-Verfahren; such im Netz nach „Gläubiger-Identifikationsnummer Bundesbank beantragen“. Du brauchst Name und Anschrift des Vereins, die Vereinsregister-Nummer und eine Ansprechperson; die Nummer kommt per Post oder E-Mail. **Das Kürzel wähle mit Bedacht:** Es steht auf jedem Mandatsformular und auf den Kontoauszügen der Zahlenden. Nach dem Speichern lässt es sich nicht mehr entfernen, nur ändern; schon angelegte Mandate behalten ihre Nummer.

**Weiter** speichert den Schritt. **Später** merkt sich die Einrichtung, **Jetzt nicht** blendet sie aus; beide verwerfen, was im aktuellen Schritt noch nicht gespeichert ist. **Fertig** schließt ab, auch mit offenen Schritten, und nennt, was fehlt. Sollliste und Überweisungen gehen auch so, **Lastschriften erst mit Gläubiger und Kürzel**. Weitermachen kannst du jederzeit unter **Einrichtung** oder unter Verwaltung → Module.

## Sollstellung {#sollstellung}

Die **Sollliste** zeigt je Mitglied, Beitragsart und Zeitraum, was es schuldet (**Soll**), was gezahlt ist (**Ist**) und den **Saldo**. Wähle oben den Zeitraum (Jahr, Halbjahr, Quartal oder Monat) und, wenn du willst, Abteilung, Beitragsart und Stand. Ein Jahr zeigt auch die Quartale und Monate darin. Mit **Mehr laden** kommen weitere Zeilen. Wen der Verein gelöscht hat, steht als „gelöschtes Mitglied“ da.

Mit **Sollstellung** legst du die Beiträge eines Zeitraums an, in zwei Schritten:

1. Zeitraum wählen und **Vorschau anzeigen**. Die Vorschau nennt die Zahl der Posten, die Summe, die Summen je Abteilung und Hinweise mit Namen: Beitragsart ohne Satz, Mitglied ohne Zahler, Nachweis zur Ermäßigung fehlt oder ist älter als 12 Monate, gelöschtes Mitglied übersprungen.
2. **Anlegen …** fragt noch einmal nach („Sollstellung für 2027 anlegen: 412 Posten, 24.680,00 €“). Erst **Anlegen** im Dialog legt die Posten an.

Hat sich seit der Vorschau etwas geändert, etwa ein Satz oder eine Zugehörigkeit, legt das Modul nichts an und zeigt die neue Vorschau. Prüfe sie und bestätige noch einmal. Ein zweiter Lauf für denselben Zeitraum legt nur an, was noch fehlt; ein neuer Satz ändert schon angelegte Posten nicht. Angelegte Posten lassen sich nicht löschen, nur stornieren oder korrigieren (siehe [Storno und Korrektur](#storno)).

## Zahlungen {#zahlungen}

Ein Klick auf einen Namen in der Sollliste öffnet den **Posten**: oben Mitglied, Beitragsart, Abteilung und Zeitraum, darunter Soll, Ist, Saldo und Fälligkeit, dann der **Verlauf** mit jeder Fassung des Postens, jedem Storno und jeder Zahlung. Eine Ermäßigung steht so am Posten, wie sie bei der Sollstellung galt: Grundbetrag, Ermäßigung, Betrag. Mit dem Filter **Mitglied** zeigt die Sollliste nur die Posten eines Mitglieds, mit **Stand** nur offene Posten oder nur Guthaben.

Mit **Zahlung erfassen** (auf der Seite des Postens oder direkt in der Zeile der Sollliste, nur solange etwas offen ist) trägst du ein, was eingegangen ist: den **Betrag in Euro** (vorausgefüllt mit dem offenen Betrag, von 0,01 € bis 100.000,00 €), den **Zahltag** (vorausgefüllt mit heute, vom 01.01.2000 bis ein Jahr nach heute; liegt er in der Zukunft, fragt der Dialog eigens nach), die **Zahlart** (Überweisung, bar oder sonstige) und, wenn du willst, eine **Notiz** mit höchstens 200 Zeichen, etwa „Kasse Sommerfest“. Schreibe in die Notiz bitte keine Gesundheits- oder Sozialdaten, auch keine Gründe für eine Ermäßigung.

Vor dem Speichern fasst der Dialog alles zusammen („Zahlung 30,00 € bar am 12.11.2026 für Erika Muster, Grundbeitrag 2026 erfassen?“). **Zahlungen und Posten sind Belege:** Sie lassen sich danach weder ändern noch löschen, nur mit einer Gegenbuchung ausgleichen (Storno, Verrechnung, Erstattung). So bleibt für die Kassenprüfung nachvollziehbar, was wann gebucht wurde, und die Aufbewahrungsfrist von acht Jahren nach Ende des Jahres gilt für jeden Beleg.

## Storno und Korrektur {#storno}

**Stornieren** legt zu einem Posten einen Storno mit dem Gegenbetrag an; beide bleiben im Verlauf. Ein Storno lässt sich nicht noch einmal stornieren, und ein stornierter Posten kein zweites Mal. Was auf den Posten schon gezahlt war, wird dadurch zu Guthaben.

**Korrigieren** gibt es nur an der neuesten Fassung, die nicht storniert ist. Du gibst den neuen Betrag an (ab 0,00 €) und, wenn nötig, eine neue Fälligkeit vom 01.01.2000 bis zwei Jahre nach Ende des Zeitraums. Daraus entstehen ein Storno des alten und ein neuer Posten mit dem neuen Betrag, ohne Ermäßigung; die bisherigen Zahlungen zählen weiter. Beides fragt vorher noch einmal nach.

Hat jemand anderes den Posten inzwischen storniert oder korrigiert, sagt das der Dialog und der Verlauf lädt neu. Ist ein Mitglied im Verein gelöscht, lassen sich seine Posten noch bezahlen, stornieren, verrechnen und erstatten, damit die Kasse abgewickelt werden kann, aber nicht mehr korrigieren.

## Guthaben {#guthaben}

Ist mehr gezahlt als geschuldet, zum Beispiel nach einem Storno, ist der Saldo negativ: ein **Guthaben**. **Verrechnen** bucht Guthaben auf einen offenen Posten desselben Mitglieds, etwa auf den Beitrag des nächsten Jahres; der Betrag ist mit dem kleineren Wert aus Guthaben und offenem Betrag vorausgefüllt, und die Verrechnung trägt immer das Datum von heute. **Erstatten** zahlt Guthaben aus, höchstens so viel, wie da ist, mit dem Tag der Auszahlung (vom 01.01.2000 bis ein Jahr nach heute).

Ist alles storniert, bucht das Modul das Guthaben an der neuesten Fassung, die kein Storno ist. Auch Verrechnung und Erstattung lassen sich danach nicht ändern.

## Beitragssätze {#saetze}

Unter **Sätze** stehen die Beitragsarten des Vereins nach Abteilungen, je Art der Satz von heute und der Verlauf. Die Beitragsarten selbst legt der Verein bei den Abteilungen an. Mit **Satz anlegen** gibst du an: den **Betrag in Euro** für den ganzen Zeitraum, mit Komma, höchstens auf den Cent (12,50); den **Rhythmus** (jährlich, halbjährlich, vierteljährlich oder monatlich); **Gilt ab**, den Monat, ab dessen Erstem der Satz gilt; und **Fällig nach Tagen**, wie viele Tage nach Beginn des Zeitraums der Beitrag fällig ist.

Je Beitragsart gibt es ab einem Monat nur einen Satz. Eine Erhöhung legst du als neuen Satz ab dem Monat an, ab dem sie gilt; der alte bleibt im Verlauf.

## Ermäßigungen {#ermaessigungen}

Unter **Ermäßigungen** legst du die Arten an, etwa „Schüler 50 %“ oder „Familienrabatt 10,00 €“, mit oder ohne **Nachweis nötig**. Eine Art, die ein Mitglied hat, lässt sich erst löschen, wenn du die Zuordnungen entfernt hast. „Nachweis nötig“ lässt sich nicht abschalten, solange bei einem Mitglied ein Prüfdatum dazu steht.

Mit **Ermäßigung zuordnen** suchst du das Mitglied nach Namen oder Nummer und gibst an, ab wann und bis wann die Ermäßigung gilt (leer: ohne Ende) und wann du den Nachweis geprüft hast. Den Nachweis selbst speichert das Modul nie. Ein Mitglied hat zur gleichen Zeit höchstens eine Ermäßigung; überschneiden sich zwei, sagt das der Dialog.

## Zahler {#zahler}

Unter **Zahler** steht für jedes Mitglied, wer seinen Beitrag zahlt und wie: per **Überweisung** oder **Lastschrift**. Mit **Ändern** wählst du „zahlt selbst“ oder ein anderes Mitglied, zum Beispiel ein Elternteil für die Kinder. Ketten gibt es nicht: Wer für andere zahlt, hat selbst keinen Zahler. **Eintrag entfernen** löscht die Zeile; die Vorschau der Sollstellung weist dann auf das Mitglied ohne Zahler hin.

## Mandate {#mandate}

Für eine Lastschrift braucht der Verein ein unterschriebenes **SEPA-Mandat** des Kontoinhabers. Unter **Mandate** im Menü siehst du alle aktiven Mandate (mit **Zeigen** auch die beendeten): Referenz, Kontoinhaber, die IBAN nur verdeckt, Status, Tag der Unterschrift, wie lange es ohne Einzug gültig bleibt (36 Monate nach dem letzten Einzug) und für wie viele Mitglieder es zahlt. Ansehen darf, wer Beiträge ansehen darf; anlegen, ändern, drucken und die volle IBAN sehen nur mit **Lastschriften und Mandate bearbeiten**.

**Mandat anlegen:** Wähle, ob der Kontoinhaber ein Mitglied ist oder nicht (etwa ein Elternteil), trage seinen Namen ein, wie er auf dem Konto steht (höchstens 70 Zeichen), die **IBAN** (Leerzeichen sind egal, die Seite prüft die Prüfziffer), den Tag der **Unterschrift** (nicht in der Zukunft) und die 1 bis 20 Mitglieder, für die das Mandat zahlt. Steht die IBAN schon bei einem anderen Mandat, nennt die Seite dessen Referenz; nur mit **Trotzdem anlegen** entsteht ein zweites. Ohne **Kürzel der Mandatsreferenz** (siehe [Einrichtung](#einrichtung)) lässt sich kein Mandat anlegen.

Auf der Seite des Mandats stehen die Zahler mit Namen und die **Vorabankündigungen**. **Ändern**, **Zahler ändern** und **Widerrufen** fragen vorher mit einer Zusammenfassung nach.

- **Formular drucken** öffnet das Mandatsformular mit der Ankündigung der Fälligkeiten in einem neuen Fenster, **Auskunft für Kontoinhaber** zeigt, was das Modul über den Kontoinhaber speichert; beides auf Deutsch oder Englisch und mit voller IBAN. Erlaube dafür Pop-ups für die Seite. Ohne eingetragenen Gläubiger gibt es kein Formular; die Seite verlinkt dann den Schritt der Einrichtung.
- **IBAN anzeigen** zeigt die volle IBAN erst nach einer Rückfrage, nur im Dialog, und jeder Abruf wird mit deinem Konto protokolliert.
- **Ändern** nimmt einen neuen Namen oder eine neue IBAN; die Bank erfährt die Änderung mit dem nächsten Einzug.
- **Zahler ändern** legt fest, für wen das Mandat zahlt; ohne Mitglied endet es.
- **Widerrufen** trägt den Tag ein, an dem der Kontoinhaber widerrufen hat (zwischen Unterschrift und heute). Ein beendetes Mandat lässt sich nicht wieder aufnehmen.

## Einzug {#einzug}

Unter **Einzug** stehen die Lastschrift-Läufe mit Ausführungstag, Zustand, Zahl der Lastschriften, Summe und dem verdeckten Vereinskonto. **Neuer Einzug** geht wie die Sollstellung in zwei Schritten:

1. **Vorschau:** Vorgegeben ist der früheste mögliche Ausführungstag (Vorlauf aus der Einrichtung, nur Bankarbeitstage); einen späteren Tag bis ein Jahr nach heute kannst du wählen. Die Vorschau nennt Zahl und Summe, das Vereinskonto, die Lastschriften je Mandat und die übersprungenen Posten mit Namen und Grund: kein Zahler, Lastschrift ohne Mandat, Mandat beendet oder abgelaufen, schon in einem anderen Einzug, durch Guthaben gedeckt oder der Einzug ist voll.
2. **Einzug anlegen …** fragt noch einmal nach („Einzug zum 01.12.2026 anlegen: 12 Lastschriften, 1.440,00 €“). Danach stecken die Posten im Einzug und lassen sich nicht stornieren oder korrigieren, bis der Einzug verworfen ist.

Haben sich die Angaben zum Gläubiger seit dem letzten Einzug geändert, zeigt die Vorschau das neue Konto; setze erst nach der Prüfung das Häkchen **Gläubiger-Änderung geprüft**. Auf der Seite des Einzugs lädst du mit **Datei herunterladen** die Datei für die Bank (`lastschrift-<Tag>.xml`, mit vollen IBANs, der Abruf wird protokolliert). Lade sie im Online-Banking hoch und lösche sie danach. Neben dem Einzug steht der Anfang der **Prüfsumme**: Vergleiche sie mit der Upload-Bestätigung deiner Bank. Dann vermerkst du **Bei der Bank eingereicht**; danach gibt es keine Datei mehr. **Verwerfen** gibt die Posten wieder frei, eine heruntergeladene Datei darfst du dann nicht mehr hochladen. Meldet die Seite, dass sich die Datei geändert hat (ein Mandat oder der Gläubiger wurde geändert), verwirf den Einzug und lege einen neuen an.

**Nach einer Wiederherstellung** aus einem Backup ruhen Einzüge: Ein Banner nennt den Stand der Daten. Prüfe auf dem Kontoauszug, welche Lastschriften seitdem gelaufen sind, und bestätige das mit dem Häkchen; erst dann gehen neue Einzüge, Dateien und Vermerke wieder.
