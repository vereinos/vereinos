# Finanzen F4c-v: Vereinsname als Blattkopf und Unterschriftszeile im Abschlussnachweis

## Ziel
Die Kassenwartin druckt den Abschlussnachweis eines abgeschlossenen Jahres und heftet ihn ab oder legt ihn der Versammlung vor. Heute steht der Vereinsname mitten auf dem Blatt (über „Gedruckt am“). Außerdem gibt es keinen Platz, an dem jemand das Blatt von Hand unterschreiben kann. Danach steht der Name ganz oben wie auf den Server-Druckseiten, und unter dem Nachweis gibt es nur im Druck eine Unterschriftszeile für die Person, die den Abschluss gemacht hat.

**Fachliche Klärung (Grundlage der Empfehlung):** Der Abschlussnachweis belegt den Abschluss (Kettenkopf, Prüfwerte, Endbestände). Das ist das Blatt der Kassenwartin, kein Prüfergebnis. Die Kassenprüfer haben ihr eigenes Blatt: Der Prüfbericht (`modules/finanzen/internal/printout/audit.go`, `SignLines`) hat schon je Prüfer eine Zeile „Ort, Datum / Unterschrift“ für die handschriftliche Unterschrift (R13, `docs/finanzen-verfahren.md` Abschnitt 13 „Druck“). Variante (b) ist also schon gebaut. Eine Zeile „Geprüft am ____“ auf dem Abschlussnachweis wäre missverständlich: Sie sähe nach einer Prüfung aus, ohne Prüfvermerk, und es gäbe zwei Blätter für die Unterschrift der Prüfer. **Empfehlung:** Variante (a) nur für die Kassenwartin (siehe Offene Fragen, Frage 1).

## Umfang
Annahme: Frage 1 wird wie empfohlen beantwortet.
- `web/finanzen/src/pages/closing.tsx`:
  - Ist das gewählte Jahr abgeschlossen, rendert `ClosingPage` die Komponente `ClubName` nur im Druck (`hidden print:block`) **vor** dem `PageHeader`. Sie ist dann das erste Element auf dem Blatt, über „Jahresabschluss {Jahr}“. Ob das Jahr abgeschlossen ist, steht schon in der Jahresliste oder in `useClosing`; dafür kommt keine neue Abfrage dazu. In `ClosedYear` bleibt nur `PrintedAt` stehen. Ohne Namen gibt es kein Element (wie bisher).
  - Neue Komponente `SignLine`: einmal unter allen Abschlusskarten und dem Erklärsatz, innerhalb von `[data-print-closing]`. Sie hat `data-print-sign`, ist nur im Druck sichtbar (`hidden print:flex`) und besteht aus zwei Feldern nebeneinander mit Linie darüber, Beschriftung „Ort, Datum“ und „Unterschrift Kassenwart/in“. Darstellung wie `.sign` in `printout/report.css`: 3rem Abstand nach oben, Linie in `CanvasText` bzw. dem Material-Token, keine feste Farbe.
- `web/finanzen/src/index.css`: `[data-print-sign]` mit `break-inside: avoid`. Die Zeile soll auch nicht allein auf eine neue Seite rutschen; das genügt.
- `web/finanzen/src/locales/{de,en}.json`: `closing.proof.signPlace` („Ort, Datum“ / „Place, date“) und `closing.proof.signTreasurer` („Unterschrift Kassenwart/in“ / „Signature of the treasurer“).
- Tests: `web/finanzen/src/closing.test.tsx` und `web/e2e/flows/finanzen-vorjahr/abschluss.spec.ts` (siehe Akzeptanzkriterien). `docs/browserpruefung.md` bekommt die neue Testzahl und die Ablaufzeile.
- Doku: `docs/hilfe/{de,en}/finanzen-abschluss.md` Abschnitt `#nachweis`: „Der Ausdruck hat unten Platz für Ort, Datum und Unterschrift der Kassenwartin; die Kassenprüfer unterschreiben ihren Prüfbericht.“ Außerdem eine Änderungszeile in `docs/finanzen-verfahren.md`.
- `modules/finanzen/module.json` und README: Version +1, erst nach dem Merge mit main (F11 läuft parallel).

## Nicht im Umfang
- Server, Go-Code, Golden-Dateien, Prüfbericht und Kassenbericht bleiben unverändert (der Prüfbericht hat seine Unterschriftszeilen schon).
- Eine Zeile „Geprüft am / Unterschrift Kassenprüfer“ auf dem Abschlussnachweis.
- Ein vorausgefüllter Name der Kassenwartin: Die Sitzung kennt keinen Anzeigenamen, und die Person, die abgeschlossen hat, wird nicht gezeigt.
- Druck des offenen Jahres.

## Akzeptanzkriterien
1. vitest: Bei einem abgeschlossenen Jahr mit `clubName` ist `[data-print-club]` im DOM vor der `<h1>` der Seite. Bei einem offenen Jahr und ohne Namen gibt es das Element nicht. Gegenprobe: Mit dem alten `closing.tsx` scheitert der Test.
2. vitest: Ein abgeschlossenes Jahr mit zwei Abschlüssen hat genau eine `[data-print-sign]`. Sie hat die Klassen `hidden print:flex` und beide Texte aus i18n. Bei einem offenen Jahr fehlt sie.
3. Browser, Durchgang „Vorjahr“ (`abschluss.spec.ts`): Der Test „Druckansicht mit Vereinsname“ prüft jetzt, dass der Name über der Überschrift „Jahresabschluss {Jahr}“ steht (bisher: über dem Druckdatum). Ein neuer Test „Druckansicht mit Unterschriftszeile“ prüft: Die Zeile ist im Druck sichtbar und steht unter dem letzten Erklärsatz, am Bildschirm ist sie verborgen. Die bestehenden Tests „ohne Link und Knopf“, „ohne verdeckten Nachweis“ und „hell“ bleiben grün, in allen vier Projekten.
4. `./scripts/check` ist grün. de und en haben dieselben Schlüssel. `pnpm typecheck` läuft ohne Fehler.

## Sicherheit & Datenschutz
Es gibt keine neuen Daten, keinen neuen Endpunkt und keine neuen Rechte. Der Vereinsname kommt wie bisher aus `/api/me` (`clubName`). Die Unterschriftszeile ist leer und nennt keine Person. Es wird nichts gespeichert und nichts geloggt.

## Bedienung
Am Bildschirm ändert sich nichts. Auf dem Blatt stehen von oben nach unten: Vereinsname, „Jahresabschluss {Jahr}“, Zustandssatz, „Gedruckt am …“, Nachweis und Erklärsatz, dann die Unterschriftszeile. Alle Texte laufen über i18n (de und en). Es gibt keinen Assistenten.

## Vorbild
Server-Druckseiten der Kasse: Vereinsname als erste Zeile (K-S2) und `.sign` im Prüfbericht. Wir übernehmen die Reihenfolge und die Form der Zeile, damit alle Ausdrucke der Kasse gleich aussehen.

## Später
- Hinweis in der Oberfläche, wenn kein Vereinsname vorliegt (K-S2, UX 7).
- Zweite Unterschriftszeile für den Vorstand, wenn ein Verein das braucht. Das ginge über eine Einstellung, nicht fest im Druck.

## Offene Fragen
Bitte vor dem Build entscheiden:
1. **Wer unterschreibt den Abschlussnachweis?** Empfehlung: nur die Kassenwartin, mit „Ort, Datum“ und „Unterschrift Kassenwart/in“. Es gibt keine Zeile „Geprüft am / Kassenprüfer“, weil die Prüfer schon im Prüfbericht von Hand unterschreiben und eine leere „Geprüft“-Zeile auf diesem Blatt eine Prüfung vortäuscht. Andere Möglichkeit: (c) gar keine Zeile, nur den Vereinsnamen als Blattkopf. Dann schrumpft der Job auf AK 1, 3 (nur der Teil zum Namen) und 4.
2. **Wortlaut:** Passt „Unterschrift Kassenwart/in“ („Signature of the treasurer“)? Oder lieber neutral „Unterschrift“, weil die Rolle in manchen Vereinen anders heißt (Schatzmeister/in)? Empfehlung: „Kassenwart/in“, wie in der übrigen Hilfe der Kasse.
