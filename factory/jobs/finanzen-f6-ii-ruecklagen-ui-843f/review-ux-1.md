# UX-Review Runde 1

Angesehen: 01-rucklagen-leer, 02-dialog-zufuhrung, 03-rucklagen-liste, 04-dialog-gegeneintrag, 05-rucklage-mit-gegeneintrag, 07-rucklagen-lesend (alle mobile-hell). Die Druckansicht (06) und die Übersicht mit dem Knopf wurden nicht angesehen; der Knopf „Rücklagen {Jahr}“ ist nur anhand der Texte (de/en vorhanden, direkt nach „Haushaltsplan“) geprüft.

## Befunde
1. [niedrig] Karte, „Zuführungen 0,00 €“ nach Gegeneintrag (Foto 05) – Verständlich genug: Die Bewegung trägt „berichtigt“, der Gegeneintrag zeigt −100,00 € und den Verweis auf die berichtigte Zuführung, Stand 31.12. ist 0,00 €. Die Kassenwartin sieht aber nur, dass 100 € fehlen, nicht warum. Erklärt wird es nur in der Hilfe („Gegeneinträge abgezogen“) → Beschriftung „Zuführungen (nach Gegeneinträgen)“ oder eine Zeile „Gegeneinträge abgezogen“ unter den Zahlen; kein Blocker.
2. [niedrig] Dialog Zuführung (Foto 02) – Das Häkchen „Der Beschluss liegt vor, der Eintrag ist endgültig.“ sagt nicht, warum es nötig ist, und nicht, dass ein Fehler später per Gegeneintrag korrigierbar ist. Das mindert die Hemmschwelle (Gegensatz zum Gegeneintrag-Dialog, der das sagt) → eine Zeile unter dem Häkchen: „Ein Fehler lässt sich später mit einem Gegeneintrag berichtigen.“
3. [niedrig] Dialog Gegeneintrag (Foto 04) – „Abbrechen“ steht über „Gegeneintrag eintragen“ in zwei Zeilen, im Zuführungsdialog nebeneinander. Uneinheitlich, wohl wegen der langen Beschriftung → kürzer („Eintragen“, wie dort) oder Reihenfolge angleichen.
4. [niedrig] Karte (Foto 03/05) – „Geplantes Jahr der Verwendung: nicht eingetragen“ erscheint auch bei der freien Rücklage, wo das Jahr nie erwartet wird, und der Wert steht rechtsbündig unter der Beschriftung. Wirkt wie ein Fehlen → bei freien und Wiederbeschaffungsrücklagen ohne Jahr die Zeile ausblenden; nur bei zweckgebundenen zeigen (dort kommt `no_plan`).
5. [niedrig] Hinweis `timely_use_exempt` (Foto 07) – „§ 55 Abs. 1 Nr. 5 Satz 4 AO“ ist Fachjargon. Der Satz „Dann besteht keine Pflicht zur zeitnahen Mittelverwendung“ ist inhaltlich durch Abschnitt 15 gedeckt, klingt aber wie eine Zusage → vorn mit „Hinweis, keine Beratung:“ rahmen geht schon über „Hinweis:“ plus Info-Symbol; ausreichend. Optional den Paragrafen ans Ende stellen, erst die Aussage in Alltagssprache.
6. [niedrig] en-Texte – „Moves“ (Bewegungen), „Body“ (Gremium, Spaltenkopf) und „State on 1 January“ sind sperrig → „Entries“ bzw. „Transactions“, „Decision body“, „Balance on 1 January“.
7. [niedrig] Hinweistexte – Alle sechs Codes (de + en) sind als Hinweis erkennbar (Etikett „Hinweis:“, Info-Symbol, „klärt eure Steuerberatung“), sperren nichts, und `free_cap`, `replacement_cap`, `timely_use_exempt`, `late_allocation` gehen inhaltlich nicht über Abschnitt 15 hinaus. `exceeds_funds` und `no_plan` sind knapp, aber klar. `late_allocation` nennt „bis zum Ende des zweiten folgenden Jahres“ – holprig, aber richtig.

Geprüft ohne Befund:
- **Feste Sätze (Foto 01, 07):** Der Satz oben steht sichtbar im eigenen Kasten, ist verständlich, und der Wortlaut entspricht der Vorgabe. Er ist wegen seiner Länge etwas dicht; für das Handy akzeptabel.
- **Ablauf Anlegen → Zuführung → Gegeneintrag:** drei kurze Dialoge, Standardwerte (heute, Mitgliederversammlung, Jahr fest), Beispiele in den Hinweisen, „Bitte keine Namen“. Der Leerzustand (Foto 01) ist freundlich, erklärt den Zweck und bietet Knopf plus Hilfe-Link.
- **Unumkehrbares:** Beim Gegeneintrag steht „zählt negativ, lässt sich nicht rückgängig machen“ im Dialog, dazu ein Häkchen. Das Zuführungs-Häkchen ist durch die Zeile „Das bucht nichts“ im Dialogtext flankiert.
- **Fehlertexte** (`reserve_negative`, `move_reversed`, `reserve_has_moves`): sagen, was passiert ist („Nichts ist gespeichert“, „Liste ist neu geladen“) und bei `reserve_negative` was zu tun ist („prüfe Betrag und Jahr“). Gut. `move_reversed` und `reserve_has_moves` nennen keinen nächsten Schritt, brauchen ihn aber auch nicht. `is_reversal`: „Ein Storno lässt sich nicht stornieren“ verwendet „Storno“ statt „Gegeneintrag“ – siehe Befund 8.
- **„Auflösung“ nur bei Stand > 0:** Foto 05 (Stand 0,00 €) zeigt nur „Zuführung eintragen“, Foto 03 (100,00 €) beide Knöpfe. Korrekt.
- **Leseansicht (Foto 07):** keine Knöpfe, Hinweis und Satz sichtbar. Das Bild zeigt nur den oberen Teil, die Karten darunter wurden nicht geprüft.
- **Hilfeseiten:** je 50 Zeilen, fünf Anker (`anlegen`, `beschluss`, `gegeneintrag`, `hinweise`, `drucken`), verständlich, de und en deckungsgleich. Beide Hilfeseiten erklären auch die Wirkung „Gegeneinträge abgezogen“.
- **Assistent „Später“ / „Jetzt nicht“:** nicht anwendbar, es gibt keinen Assistenten, nur Dialoge. Zustände leer, ohne Rechte (`mayNot`), Teilkasse (kein Zugriff) und Fehler sind bedacht; „ohne KI“ nicht berührt.

8. [niedrig] `error.code.is_reversal` – „Ein Storno lässt sich nicht stornieren.“ (de) bzw. „A reversal cannot be reversed.“ (en) passt zur Buchungswelt; in der Rücklagen-Oberfläche heißt es „Gegeneintrag“ → in diesem Kontext („Kontext reserve“) „Ein Gegeneintrag lässt sich nicht berichtigen.“ Die Oberfläche bietet den Knopf dort ohnehin nicht an.

Alle Befunde sind niedrig, keine Blocker für den Merge.

Urteil: OK
