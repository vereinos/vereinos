# UX-Review Runde 1
Geprüft: Spec, Build, Diff (Dialog, Liste, Ausstell-Dialog, de-Texte, Hilfeseite de). en nur stichprobenartig auf Schlüsselgleichheit (i18n-Test grün laut Build).

## Entscheidungen
- **Art ohne Vorauswahl:** vertretbar. Es kostet einen Tipp mit großem Ziel, und die Fehlermeldung „Bitte Geld oder Sache wählen.“ sagt, was zu tun ist. Eine Vorauswahl „Geld“ würde dazu führen, dass eine Sachspende unbemerkt als Geld erfasst wird. Das ist die teurere Verwechslung: falscher Betrag, falsche Bestätigung, Haftung. Nur wenn Nutzer es später als lästig melden, wäre „zuletzt gewählte Art merken“ der bessere Weg, nicht eine feste Vorauswahl.
- **Gestuftes Formular statt Assistent:** nachvollziehbar und akzeptiert. Die Begründung (Freitext mit möglichem Art-9-Bezug, einmaliger unveränderlicher Vorgang) trägt. „Abbrechen“ ist ehrlich, weil nichts gespeichert wird. Die Hilfeseite sagt das auch („Mit Abbrechen wird nichts gespeichert“). Der Maintainer bestätigt die Annahme im Review.
- **Reihenfolge der Sach-Abschnitte:** sinnvoll. Die K.-o.-Frage Betriebsvermögen steht vorn, der Hinweis erscheint sofort an der Frage (aria-describedby). Wert, Wertgrundlage und Unterlagen folgen in der Reihenfolge, in der man sie im Kopf hat.

## Befunde
1. [niedrig] de.json `inKind.businessNotice`, `notice.in_kind_business_assets` – „Entnahmewert“ und „Betriebsvermögen“ sind Fachwörter, und „der Entnahmewert wird später unterstützt“ sagt der Kassenwartin nichts. → „…später kann das Modul auch den Wert zum Zeitpunkt der Entnahme aus dem Betrieb verwenden.“ oder den Satz streichen. „Betriebsvermögen“ steht schon mit Beispiel (Firma, Laden, Hof) in der Frage, das reicht.
2. [niedrig] Dialog bei Betriebsvermögen = Ja / Unterlagen = Nein – die Nutzerin füllt danach noch alle Felder aus, obwohl feststeht, dass es keine Bestätigung gibt. → Im Hinweis klarstellen: „Du kannst die Sache trotzdem erfassen (für die Buchführung) oder abbrechen.“ So weiß sie, dass das Weitermachen sinnvoll ist.
3. [niedrig] `donation.finalInKind` / Hilfeseite – „Storno“ und „Stornieren“ stehen ohne Erklärung. → Dasselbe Wort wie sonst in der Oberfläche verwenden (falls dort „Stornieren“ steht, belassen), sonst „rückgängig machen (stornieren)“.
4. [niedrig] Liste, Spaltenkopf „Zahlart oder Sache“ – klingt holprig. → „Zahlart / Sache“ oder „Art“. Die Zeile „Sache: <Bezeichnung>“ ist gut.
5. [niedrig] Ausstell-Dialog bei gesperrten Angaben – „…: Angaben gesperrt“ statt der Bezeichnung. Die Kassenwartin soll eine Bestätigung ohne Sicht auf die Sache prüfen. → Ausstellen bei `in_kind: null` besser ausblenden oder mit dem Hinweis „Schlüssel fehlt, bitte Administration fragen“ sperren (die Hilfeseite erklärt es, der Dialog nicht).
6. [niedrig] Hilfe `spenden-sachspende.md` – „Leg die Unterlagen zu den Unterlagen des Vereins“ doppelt „Unterlagen“. → „Heb sie bei den Vereinsunterlagen auf.“ Die Seite ist sonst klar, kurz (35 Zeilen) und hat Ankerlinks. Die Hilfe sagt außerdem „Der Wert ist der Preis, den die Sache heute bringen würde“. Das ist gut.
7. [niedrig] Wert-/Kaufpreisfehler – `value_above_cost` steht am Wertfeld und sagt, was gilt („höchstens der Kaufpreis“). Es fehlt nur der Vorschlag mit der Zahl. → „…höchstens {{Kaufpreis}}“ einfügen, falls leicht möglich.

## Zustände
Leer, Fehler am Feld mit Fokussprung, ohne Rechte (Knöpfe ausgeblendet), gesperrt (`in_kind: null`) und fehlende Art sind bedacht. „Ohne KI“ ist nicht betroffen. Die Texte laufen über i18n, die Anrede „du“ ist einheitlich. Keine hohen oder mittleren Befunde.

Urteil: OK
