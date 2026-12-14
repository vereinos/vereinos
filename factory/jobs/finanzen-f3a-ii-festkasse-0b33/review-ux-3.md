# UX-Review Runde 3
Geprüft: Diff 67445a3e..HEAD (web/, docs/hilfe/), build.md Runde 3 (Wortlaute), Screenshots Lauf 20261127T105814Z (mobil/Desktop, hell/dunkel, 01, 03, 04).

## Vorbefunde aus Runde 2
- UX 1 (mittel, Abschnitt bei der Haupt-Barkasse): behoben. Im Kassenbuch zugeklappt, neutral „Kasse nicht mehr gebraucht?“, keine Empfehlung mehr. Auf der Zählseite offen mit „Diese Zählung genügt dafür. Das geht auch später im Kassenbuch.“ – passt dort.
- UX 2 (Tag der Zählung, später schließen): behoben. „(Tag der Zählung)“ in Dialog und Meldung, Satz zur Nachbuchung, Hilfeabsatz zum späteren Schließen.
- UX 3, 5 (Hilfe-Sätze): behoben.
- UX 4 (Legende „Bereich“ doppelt): behoben (nur noch für Screenreader; Screenshot 01 zeigt sie nicht mehr). Der Bereich ist im Screenshot aufgeklappt, weil der Ablauf ihn öffnet – kein Fehler.
- UX 6 (Meldung nach dem Schließen unten): behoben. Screenshot 04 mobil: Meldung oben unter der Kopfzeile, sichtbarer Fokusrahmen, „Zum Kassenbuch“ als Weg.

## Die Kassenwartin am Montag
Sie schließt die am Samstag gezählte Festkasse. Der Dialog sagt: Betrag, „am 22.11.2026 (Tag der Zählung)“, Ziel, Deaktivierung, Rückweg (Einrichten → Konten), dazu „Weil die Rückbuchung erst heute erfasst wird, steht sie im Kassenbuch als Nachbuchung.“ Das beantwortet „Was wird gebucht?“ und „Warum steht dort ein altes Datum?“. Das Wort „Nachbuchung“ ist dasselbe wie das Abzeichen im Kassenbuch („Nachbuchung“) und in der Prüfseite, also konsistent; „nachgetragen“ taucht nur in einer Randnotiz zum Bestand auf. Verständlich. Der Satz erscheint erst bei mehr als einem Tag Abstand (Barkasse), das entspricht der Regel für Nachbuchungen. Die Meldung danach wiederholt den Tag. Ausreichend.

## Neue Fehlertexte
Alle nennen den Grund und einen nächsten Schritt; „Zur Zählung“ (Kassenbuch) bzw. „Heute neu zählen“ (Zählseite) macht den Schritt mit einem Tipp erreichbar. `target_counted` bietet zwei Wege („anderes Ziel“ oder heute neu zählen). `year_closed`/`count_new_year` sind ohne Fachwort formuliert („Anfangsbestand“ ist Vereinsbuchführungs-Alltag, vertretbar). Befolgbar.

## Befunde
1. [niedrig, Kleinkram] Dialog `count_new_year` – „Eine Rückbuchung in das Jahr der Zählung passt nicht mehr dazu“ ist etwas abstrakt. → Optional: „Darum kann der Bestand nicht mehr ins alte Jahr zurückgebucht werden.“
2. [niedrig, Kleinkram] Dialog `target_counted` – wer „heute neu zählen“ wählt, weiß nicht, dass die Zielkasse nicht betroffen ist. → Kein Muss.
3. [niedrig, Kleinkram] Meldung nach dem Schließen (Screenshot 04 mobil) – Zeilenumbruch mitten im Zielnamen („auf K1 / · Girokonto“). → Namen mit geschütztem Leerzeichen oder `whitespace-nowrap` an „K1 · Girokonto“ binden.
4. [niedrig, Kleinkram] Knopf „Schließen“ im Dialog ist kräftig rot (Screenshot 03), obwohl das Schließen wieder rückgängig zu machen ist. Wirkt alarmierend für ältere Mitglieder. → Neutrale Primärfarbe erwägen.
5. [niedrig, Kleinkram] Screenshot 03 Desktop dunkel: der Dialog überdeckt den Abschnitt dahinter ab der Mitte; dahinter lesbarer Text läuft unter den Dialog – nur Scrim-Optik, kein Fehler.

Sichtbare UI-Probleme (Kontrast, Abschneidungen, Hell/Dunkel, 360 px): keine gefunden. Texte stehen über i18n (de/en gepflegt).

Urteil: OK
