# UI-Review Runde 2
## Befunde
1. [niedrig] web/finanzen/src/pages/overview.tsx:158 – Schaltfläche wechselt nur über Beschriftung und Hinweis (`audited`), `Action`, Tokens, `id` und Tippfläche sind unverändert; i18n de+en vorhanden, keine festen Farben/Inline-Styles. Während des Jahreswechsels bleibt „(Entwurf)“ (Prüfung `data.year === year`) → kein Handlungsbedarf.
2. [niedrig] Foto 360 px hell/dunkel (`…/mobile-hell/haushaltsplan/09-…png`, `…/mobile-dunkel/haushaltsplan/08-…png`) – Abschnitt „Soll und Ist“ ist gestapelt (Soll / Ist / Ist − Soll je Posten), Zeilen brechen sauber um, keine seitliche Rolle, Trennlinien und Abstände gleichmäßig, Text gut lesbar (schwarz auf weiß, weit über 4,5:1). Die Abweichungsrichtung steht als Wort („weniger eingenommen als geplant“), nicht nur über Vorzeichen oder Farbe. Der Bericht bleibt im dunklen Modus hell wie ein Papierdokument; das entspricht dem bisherigen Kassenbericht (beide Fotos sind bis auf die Zahlen identisch). → nichts zu tun.
3. [niedrig] Lücke vor „€“ – Begründung trägt: Auf den Fotos ist der Abstand bei allen Beträgen („200,00 €“, „30,00 €“) gleich groß und kein Leerzeichen vor dem Komma sichtbar; Markup ohne Leerraum, Gegenprobe mit reinem Text zeigt dasselbe, Ursache ist die Ersatzschrift im Testcontainer. Auf echten Geräten mit der Systemschrift nicht zu erwarten.
4. [niedrig] `<caption>` je Tabelle – Begründung trägt: Bei 360 px sind die Tabellen `display:block` ohne Kopfzeile, jede folgt direkt ihrer `<h3>`; eine sichtbare Caption würde Desktop und Druck doppeln und bräuchte CSS außerhalb des erlaubten Blocks. Optional später ein `aria-label` an der Tabelle (kein CSS nötig).
5. [niedrig] Leerer Bereich als Textzeile statt Nulltabelle – besser lesbar und kürzer bei 360 px; i18n vorhanden.

Nicht gesehen: Desktop/Druck des neuen Abschnitts wurde in dieser Runde nicht erneut an Fotos geprüft (unverändert zu Runde 1, `report.css` nicht geändert).
Urteil: OK
