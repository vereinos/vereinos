# Spenden

Mit dem Modul Spenden erfasst die Kasse Geldspenden an den Verein, damit es später Zuwendungsbestätigungen gibt: Vereinsdaten und Bescheid des Finanzamts, Spender, Zuwendungen mit den Pflichtfragen und den Import alter Bestände. Ansehen darf, wer das Recht **Spenden, Bescheide und Auswertungen ansehen** hat; Spender und Zuwendungen erfassen und importieren nur mit **Spender und Zuwendungen erfassen**, Vereinsdaten und Bescheide nur mit **Spenden einrichten**. Die volle Anschrift externer Spender sieht nur, wer **Zuwendungsbestätigungen ausstellen** darf. Bestätigungen ausstellen, drucken und widerrufen: [Zuwendungsbestätigungen](/hilfe/spenden-bestaetigungen). Die Spenden brauchen Netz. Was ein Mitglied selbst sieht: [Meine Spenden](/hilfe/spenden-bestaetigungen#meine-spenden).

## Einrichtung {#einrichtung}

Vor der ersten Zuwendungsbestätigung braucht das Modul vier Dinge: die [Vereinsdaten](#einstellungen) samt Steuernummer, die Antwort auf die [Frage zum Mitgliedsbeitrag](#mitgliedsbeitrag), die Bestätigung der Sicherung und einen gültigen [Bescheid](#bescheide). Wer **Spenden einrichten** darf, findet dafür im Menü **Einrichtung** (oder auf den Einstellungen **Einrichtungs-Assistent**) einen Assistenten, der Schritt für Schritt durch alles führt; eine Karte unter Verwaltung → Module zeigt, wie weit er ist. **Später** merkt den Stand, **Jetzt nicht** blendet die Karte aus, **Fertig** geht auch, wenn noch etwas fehlt: Die Seite **Zuwendungen** sagt dann, was. Ändern kannst du alles weiter unter **Einstellungen**. Solange etwas offen ist, führt die Seite **Zuwendungen** bei leerer Liste zur Einrichtung (ohne das Recht zu den Einstellungen). Erfassen geht trotzdem.

## Einstellungen {#einstellungen}

Unter **Einstellungen** stehen die **Vereinsdaten**, wie sie auf den Bestätigungen stehen: Name und Anschrift des Vereins, das **Finanzamt** ohne das Wort „Finanzamt“ (etwa „Chemnitz-Süd“), die **Steuernummer** und wer unterschreibt. **Rolle für Hinweise zum Bescheid** lässt du normalerweise leer: Dann erinnert das Modul den Vorstand (Rolle `vorstand`), bevor der Bescheid abläuft; das Feld zeigt dann nichts, auch wenn `vorstand` gespeichert ist. Soll eine andere Rolle die Erinnerung bekommen, trag ihre Kennung ein; gibt es die Rolle nicht, sagt das das Feld. Beim ersten Einrichten steht im Feld **Name des Vereins** schon der Name aus der Vereinsverwaltung von VereinOS, wenn es einen gibt; gleich ihn mit dem Freistellungsbescheid ab, denn so steht er auf den Bestätigungen. Gespeichert ist er erst mit **Weiter**. Weicht der gespeicherte Name später vom Namen in der Vereinsverwaltung ab, nennt ein Hinweis am Feld den anderen Namen; geändert wird dabei nichts. Die [Frage zum Mitgliedsbeitrag](#mitgliedsbeitrag) ist am Anfang nicht beantwortet. Der Schalter für die [E-Mail an Mitglieder](/hilfe/spenden-mail) ist am Anfang aus. **Speichern** speichert immer alle Felder.

Darunter steht das Häkchen **Die Sicherung von VereinOS (samt Schlüsseldatei) ist eingerichtet**. Gemeint ist die Sicherung des Servers mit der Schlüsseldatei dieser VereinOS-Installation (für die Administration: `core.key`). Setz das Häkchen erst, wenn die Administration bestätigt, dass diese Sicherung läuft: Ohne die Schlüsseldatei lassen sich die Doppel der Bestätigungen nicht mehr lesen. Das Häkchen lässt sich nicht zurücknehmen; danach zeigt die Seite das Datum der Bestätigung. Fehlt der Schlüssel dieser VereinOS-Installation oder hat er sich geändert, sagt das ein Hinweis oben: Externe Spender lassen sich dann nicht anlegen, ändern oder mit Anschrift anzeigen. Wurden die Daten aus einem Backup zurückgespielt, steht ein Hinweis da; wie du die Nummern bestätigst, steht unter [Nach einer Wiederherstellung](/hilfe/spenden-bestaetigungen#wiederherstellung).

## Frage zum Mitgliedsbeitrag {#mitgliedsbeitrag}

„Soll auf den Bestätigungen stehen, dass es sich nicht um einen Mitgliedsbeitrag handelt?“ – Mit **Ja** steht auf jeder Bestätigung der Satz, dass es sich nicht um einen Mitgliedsbeitrag handelt, dessen Abzug ausgeschlossen ist. Das brauchen Vereine, deren Mitgliedsbeiträge steuerlich nicht abziehbar sind, etwa Sport-, Kultur- und Freizeitvereine. Mit **Nein** fehlt der Satz, etwa wenn auch die Beiträge abziehbar sind. Im Zweifel frag die Steuerberatung oder das Finanzamt. Ohne Antwort gibt es keine Bestätigungen.

## Bescheide {#bescheide}

Unter **Bescheide** trägst du den Bescheid des Finanzamts ein, der den Verein als steuerbegünstigt ausweist: **Art** (Freistellungsbescheid, Anlage zum Körperschaftsteuerbescheid oder Feststellung nach § 60a AO), **Finanzamt**, **Datum des Bescheids** (nicht in der Zukunft), **letzter Veranlagungszeitraum** (ein Jahr, bei der Feststellung frei) und die **Zwecke**, ein Zweck je Zeile und so, wie er nach „Förderung“ steht („des Sports“), höchstens 20. **Löschen** fragt nach und ist für Erfassungsfehler gedacht; ein Bescheid, auf dem eine Bestätigung beruht, lässt sich nicht löschen.

Der **Freistellungsbescheid** ist der Bescheid zur Körperschaftsteuer, der den Verein von ihr freistellt; die **Anlage zum Körperschaftsteuerbescheid** gibt es, wenn der Verein veranlagt wird. Die **Feststellung nach § 60a AO** bekommen neue Vereine, bevor es einen Freistellungsbescheid gibt. Den **letzten Veranlagungszeitraum** findest du im Bescheid bei „für die Jahre … bis …“: Es ist das letzte Jahr. Aus dem Bescheid ergibt sich, bis wann der Verein Bestätigungen ausstellen darf (§ 63 Abs. 5 AO). Fehlt ein Bescheid, läuft er in den nächsten sechs Monaten ab oder ist er abgelaufen, steht oben auf **Zuwendungen** und **Einstellungen** ein Hinweis mit dem Datum. Mit einem neuen Bescheid verschwindet er.

## Spender {#spender}

Unter **Spender** stehen alle Spender mit Art, Name, Postleitzahl und Ort und der Zahl der Zuwendungen; die Suche findet Namen und Orte. **Mitglieder** zeigt die Liste mit ihrem Namen aus dem Verein, wenn du Spender erfassen darfst, sonst als „Mitglied“. Gelöschte Mitglieder heißen „gelöschter Spender“; für sie wird nichts Neues erfasst.

**Spender anlegen** nimmt ein **Mitglied** (Suche nach Name oder Nummer); ist es schon Spender, öffnet sich dieser. Ein **externer** Spender bekommt einen Namen und, wenn bekannt, eine vollständige Anschrift (Straße, Postleitzahl, Ort; Land vorgegeben DE) oder gar keine. Gibt es schon Spender mit gleichem Namen und gleicher Postleitzahl, zeigt die Seite Links zu ihnen: Prüfe, ob es dieselbe Person ist. Bei Externen gibt es **Ändern**; die Straße ist verdeckt gespeichert, darum gibst du die Anschrift dabei vollständig neu ein. **Löschen** geht nur ohne Zuwendungen.

**Anschrift anzeigen** (nur mit dem Recht zum Ausstellen) sagt zuerst, dass der Abruf im Prüfprotokoll steht. Erst nach **Anzeigen** holt die Seite die volle Anschrift; sie steht nur in diesem Fenster und ist nach dem Schließen weg. Listen zeigen nur Postleitzahl und Ort.

## Zuwendungen {#zuwendungen}

**Zuwendungen** zeigt die Zuwendungen eines Jahres (Geld und Sachen) (oben wählen, acht Jahre zurück), wenn du willst nur die eines Spenders: Tag, Spender, Betrag, Zahlart, Zweck, ob die Zuwendung **bestätigungsfähig** ist oder warum nicht, Stornos und woher sie kommt (von Hand oder Import).

**Zuwendung erfassen** fragt zuerst nach der **Art der Zuwendung**: **Geld** oder **Sache** (siehe [Sachspende](/hilfe/spenden-sachspende)). Bei Geld folgen Spender (oder **Neuen Spender anlegen**), **Eingangstag** (bis heute, höchstens acht Jahre zurück), **Betrag in Euro** (höchstens auf den Cent), **Zahlart** (Überweisung, Lastschrift, bar, Bareinzahlung bei der Bank oder sonstige) und ein freier **Zweck**. Dazu kommen die Pflichtfragen, ohne Vorgabe:

- „Erhält der Geber für die Zahlung eine Gegenleistung (z. B. Werbung, Logo, Banner, Eintritt, Ware)?“ – „Ja“ heißt Sponsoring oder Leistung gegen Entgelt: keine Zuwendungsbestätigung, bitte an die Buchhaltung geben. Auch eine teilweise Gegenleistung zählt als „Ja“.
- Nur bei Mitgliedern: „Steht die Zahlung im Zusammenhang mit Aufnahme, Umlage, Beitrag oder einer anderen vom Verein erwarteten Zahlung?“ – „Ja“ heißt: keine freiwillige Zuwendung, keine Bestätigung.

Die Antworten lassen sich später nicht ändern. **Stornieren** fragt nach dem Grund (Erfassungsfehler, zurückgezahlt, anderer Grund) und legt eine Stornozeile an; Original und Storno bleiben in der Liste. Eine Korrektur ist ein Storno und eine neue Erfassung. Hat eine Zuwendung schon eine Bestätigung oder einen vereinfachten Nachweis, geht kein Storno. **Vereinskasse:** Nutzt der Verein auch das Modul **Finanzen**, muss die Kasse Geldspenden nicht ein zweites Mal ins Kassenbuch tippen: Spenden bietet ihr je Tag, Zahlart und „frei“ oder „zweckgebunden“ die **Summe und Anzahl** der Geldspenden als Buchungsvorschlag an, etwa „Geldspenden, Überweisung, zweckgebunden (3)“. Namen, einzelne Spenden und der Zweck gehen nicht mit; ein Tag mit nur einer Spende zeigt aber deren Betrag. Ein Storno wegen Erfassungsfehler oder aus anderem Grund ändert die Tagessumme; **zurückgezahlt** lässt sie stehen und erscheint als Rückzahlung am Tag, an dem du das Storno erfasst. Sach- und Aufwandsspenden erscheinen nicht, weil kein Geld fließt. Anschließen musst du in Spenden nichts: Wer die Finanzen einrichtet, wählt im **Eingangskorb** der Kasse die Quelle „Spenden“ und einen Stichtag, vor dem schon von Hand gebucht wurde. Das geht ab dem ersten Release von VereinOS nach 2026.11.14. Nach einer Wiederherstellung aus der Sicherung liefert Spenden erst wieder Vorschläge, wenn die Nummern [nach der Wiederherstellung](/hilfe/spenden-bestaetigungen#wiederherstellung) bestätigt sind.

## Import {#import}

Unter **Import** übernimmst du alte Bestände aus einer CSV-Datei (höchstens 1 MiB, 5 000 Zeilen), in zwei Schritten: Datei wählen und **Vorschau anzeigen**, dann übernehmen. Die Datei bleibt nur im Fenster; das Modul speichert nur ihre Prüfsumme. Die Vorschau nennt Zeilen, Mitglieder, vorhandene und neue Externe, je Zeile Art, Zuordnung, Tag, Betrag und Zahlart, dazu Fehler mit Zeile, Spalte und Grund und Hinweise. Mit Fehlern geht nichts: Korrigiere die Datei und wähle sie neu.

Haben Zeilen keine eigene Antwort auf die Pflichtfragen, fragt die Seite einmal **„… für alle Zeilen ohne eigene Angabe“**; die Frage nach der Pflichtzahlung nur, wenn Mitglieder-Zeilen dabei sind. **Übernehmen** speichert alles oder nichts. Hat sich die Datei seit der Vorschau geändert, macht die Seite eine neue Vorschau. Dieselbe Datei geht nur einmal.

## Spalten der Importdatei {#import-spalten}

Am einfachsten nimmst du die **Vorlage** von der Seite Import (erfundene Beispielzeilen, bitte ersetzen) und speicherst sie in Excel mit „Speichern unter“ → „CSV UTF-8 (durch Trennzeichen getrennt)“. Die erste Zeile nennt die Spalten auf Deutsch oder Englisch, Reihenfolge und Groß- und Kleinschreibung egal; Trennzeichen `;`, `,` oder Tab; UTF-8 oder die Kodierung von Excel. Eine eigene Zuordnung von Spalten gibt es nicht, andere Spalten lehnt das Modul ab.

- **Mitgliedsnummer** / `member_number`: gesetzt heißt Mitglied; Name und Anschrift der Zeile zählen dann nicht.
- **Name** / `name`: Pflicht bei Externen.
- **Straße** / `street`, **PLZ** / `postcode`, **Ort** / `city`: alle drei oder keine; **Land** / `country` mit zwei Buchstaben, leer ist DE.
- **Datum** / `date` (Pflicht): `TT.MM.JJJJ` oder `JJJJ-MM-TT`, nicht in der Zukunft, höchstens acht Jahre zurück.
- **Betrag** / `amount` (Pflicht): etwa `1234,56` oder `1.234,56`; `1.234` ist mehrdeutig.
- **Zahlart** / `method` (Pflicht): Überweisung, Lastschrift, bar, sonstige oder Bareinzahlung.
- **Zweck** / `earmark`: frei, bis 100 Zeichen; **Gegenleistung** / `consideration`, **Pflichtzahlung** / `member_obligation`: ja, nein oder leer; Pflichtzahlung nur bei Mitgliedern. Zellen dürfen nicht mit `=`, `+`, `-` oder `@` beginnen (Formeln).
