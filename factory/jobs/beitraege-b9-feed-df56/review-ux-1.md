# UX-Review Runde 1
Keine Oberfläche; geprüft: Feed-Texte (`ledgerText`), Namen der Arten im Manifest, Hilfe de/en, Datenschutz.

## Befunde
1. [niedrig] `ledgerText`, `fees.return` / `fees.return-fee` – „Rücklastschrift aus Beitragseinzug vom 15.03.2027“ nennt weder Betrag-Richtung noch Posten; auf dem Kontoauszug steht „Rücklastschrift“ plus Kennung. Ein Kassenwart erkennt es trotzdem → so lassen; optional „…, 1 Lastschrift“ nicht nötig.
2. [niedrig] `ledgerText`, Zahlungen – „Mitgliedsbeiträge, sonstiger Zahlweg, 3 Zahlungen“ ist verständlich, sagt aber nicht, dass es eine Tagessumme ist (Datum steht im Buchungstag) → optional „… am Tag“ ergänzen oder in der Hilfe erwähnen (steht dort bereits „je Tag und Zahlweg“).
3. [niedrig] Manifest en – „Bank fee for returned debit“ und „Returned direct debit“ uneinheitlich → „Returned direct debit“ / „Bank fee for returned direct debit“.
4. [niedrig] Manifest, `fees.collection` – „Beitragseinzug (Sammellastschrift)“ passt zum Kontoauszug (Sammler/Sammellastschrift); gut. `fees.payment` „(Überweisung, bar)“ ist ungenau, weil auch „sonstiger Zahlweg“ enthalten ist → „Beitragszahlungen (Überweisung, bar, sonstige)“ oder Klammer weglassen.
5. [niedrig] Hilfe de/en „Vereinskasse“ – Der Absatz zu Datenschutz ist ehrlich und für Vorstände verständlich, aber der dritte Satz (Revisionen einer Tagessumme) ist abstrakt → ein Beispiel ergänzen („60 €, dann 180 €: die zweite Zahlung war 120 €“, steht schon im Datenschutz-Dokument).
6. [niedrig] Hilfe en – „Beitragseinzug vom …, Lastschriften“ ist als Beispiel mit Hinweis auf deutsche Texte gekennzeichnet; gut. Begriff „Eingangskorb“/„inbox“ muss mit der Kassen-Oberfläche übereinstimmen (bitte gegen i18n von `finanzen` prüfen).

Positiv: Die Hilfe sagt klar, was an die Kasse geht (Betrag, Anzahl, Tag, Kennung), was nicht (Namen, IBAN, Abteilung, Grund), dass die Kasse trotzdem Einzelne erkennen kann, und dass nicht eingetragene Gebühren (MD01, nicht weiterberechnet) vom Kontoauszug gebucht werden. Die Texte zu Verrechnungen und Storno sind knapp und korrekt. Zustimmungsdialog: Alle sechs Arten sind als „personal“ markiert, die Namen sind ohne Modulkenntnis verständlich.

Urteil: OK
