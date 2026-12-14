# Finanzen F4c-ii: Oberfläche Kassenprüfung

## Ziel
Die Kassenprüfer haben seit F4b eine Prüfseite und einen Prüfvermerk, aber nur über die API. Eine Person mit der Rolle „Kassenprüfer“ (`finanzen.lesen` + `finanzen.pruefen`) sieht heute im Modul nur Kassenbuch, Übersicht und Jahresabschluss, alles nur lesend. Danach findet sie über die Übersicht und den Jahresabschluss eine Seite „Kassenprüfung“. Dort sieht sie die Auffälligkeiten des Jahres, legt einen Prüfentwurf an, unterschreibt ihn oder verwirft ihn und druckt Entwurf und Prüfbericht. Wer selbst gebucht hat, sieht, warum er nicht prüfen kann.

## Umfang
- **Seite `/audit?year=JJJJ`** (`web/finanzen/src/pages/audit.tsx`, Route in `app.tsx` hinter `NotForSubCash`, Menü „Übersicht“ mit `also: ['/closing', '/audit']`). Es kommt kein eigener Menüpunkt dazu, sonst wären es mit den Gruppenseiten mehr als 5 Ziele. Ohne `year` gilt das jüngste `CLOSED`-Jahr, gibt es keins, das jüngste Jahr. Ein Jahreswähler wie auf `/closing` ist dabei. Daten: `GET /api/years/{y}/audit` (`useAudit`, `gcTime: 0`, weil Feststellungen und Namen darin stehen), `GET /api/years` (Zustand), `GET /api/accounts` (Code · Name, auch deaktivierte Konten).
- **Rechte** (`lib/rights.ts`): `RIGHT_AUDIT = 'finanzen.pruefen'` und `audit: read && …`. Ohne `audit` zeigt `/audit` einen Hinweis mit Link zur Übersicht und ruft die Prüfseite nicht ab.
- **Einstieg:** Auf der Übersicht steht beim gewählten Jahr der Link „Kassenprüfung {year}“, nur mit `audit`. Auf `/closing` steht bei einem abgeschlossenen Jahr der Abschnitt „Kassenprüfung“ mit „Zur Kassenprüfung“, ebenfalls nur mit `audit`.
- **Tatsachen** (immer sichtbar, nur lesend). Jeder Abschnitt ist ein aufklappbarer Block (`<details>`), die Zahl steht in der Überschrift. Die Abschnitte: Abschluss (Zeitpunkt, Kettenkopf, Anzahlen, `head_matches`), Kette (Lücken, `after_restore`), Stornos, Kassendifferenzen, Nachbuchungen, Wiederabschlüsse, Änderungen (Aktionsschlüssel über i18n, Konto-IDs als Code · Name) und Importe. Leere Abschnitte zeigen „Keine“. Bei `truncated` steht „Gezeigt werden die ersten 1000“. `head_matches = false` und Kettenlücken stehen als Warnung im Text, nicht nur farbig. Oben steht ein Satz, dass die Seite eine Hilfe ist und die Belege die Prüfer selbst prüfen (R13-a).
- **Zustände:**
  - Offenes Jahr: Hinweis „Der Prüfvermerk ist erst nach dem Jahresabschluss möglich“ mit Link `/closing?year=`. Kein Formular.
  - `CLOSED` ohne Entwurf und ohne Vermerk: Formular „Prüfentwurf anlegen“.
  - Offener Entwurf: Entwurfskarte.
  - Vermerk vorhanden: Vermerkkarte.
- **Befangenheit (`me.conflict`):** Oben steht ein Hinweis mit dem Grund in einfachen Worten, mit dem, was weiter geht (lesen, drucken), und mit dem nächsten Schritt (eine andere Person mit „Kasse prüfen“). Anlegen, Unterschreiben und Verwerfen fehlen dann; an ihrer Stelle steht dieser Hinweis. Drucken bleibt möglich.
- **Prüfentwurf anlegen:**
  - Felder: Prüfungstag (Datum, vorbelegt mit `me.today`, nicht vor dem Abschlusstag und nicht in der Zukunft), Ergebnis (`CLEAN` „Passt so – keine Beanstandungen“ / `FINDINGS`), Feststellungen (nur bei `FINDINGS`, 1–2000 Zeichen, mit Zähler und Namenshinweis), Entlastung (`YES`/`NO`/`NONE` mit den Sätzen aus R13-g als Erklärung) und Zahl der Prüfer (1–3, vorbelegt 2, Hinweis „wie in eurer Satzung“).
  - Danach folgt ein `ConfirmDialog` (`hold`). Er sagt: Die Stichprobe wird jetzt zufällig gezogen. Ergebnis und Text lassen sich nur durch Verwerfen und Neuanlegen ändern. Verworfene Entwürfe bleiben im Prüfprotokoll.
  - Gesendet wird genau ein `POST …/audit/drafts` mit `confirm`, `facts_sha256` der geladenen Seite und den Feldern. Bei `CLEAN` geht `findings` nicht mit.
- **Entwurfskarte:**
  - Inhalt: Prüfungstag, Ergebnis, Feststellungen, Entlastung, „{n} von {m} unterschrieben“ mit Name und Zeitpunkt je Unterschrift.
  - Stichprobe als Liste (Belegnummer, Konto Code · Name) mit Link ins Kassenbuch (`/?year=&account=`).
  - Ist `facts_sha256 ≠ draft.snapshot_sha256`, steht ein Hinweis da: „Seit dem Entwurf hat sich etwas geändert, verwerfen und neu anlegen“. Unterschreiben ist dann gesperrt, mit dem Grund daneben.
  - Knöpfe: „Unterschreiben“ (nicht bei `me.signed`, dann steht „Du hast unterschrieben“ da), „Verwerfen“ und „Entwurf drucken“ (`GET /api/audit-drafts/{id}/report` über `openPrintout`).
- **Unterschreiben:**
  - Dialog (`ConfirmDialog`, `hold`) mit dem Feld „Dein Name, wie er im Prüfbericht stehen soll“ (1–80 Zeichen). Das Feld ist nicht vorbelegt, weil die Sitzung keinen Namen kennt, und nichts davon kommt in den Browser-Speicher.
  - Der Dialog nennt die Folgen: Die Unterschrift lässt sich nicht zurücknehmen. Bei der letzten fehlenden Unterschrift (`signatures.length + 1 = auditors_expected`) entsteht der Prüfvermerk; dann lässt sich das Jahr nicht mehr wiederöffnen, und der Kassenbericht trägt den Prüfhinweis. Die Unterschrift ersetzt keine handschriftliche, wenn die Satzung eine verlangt. Hält das Konto Rechte aus `me.held_rights`, steht dazu: „Der Bericht nennt, dass du außerdem diese Rechte hast: …“.
  - Gesendet wird `{confirm, display_name}`.
- **Verwerfen:** `ConfirmDialog` mit den Folgen (Unterschriften bleiben gespeichert, danach ist ein neuer Entwurf mit neuer Stichprobe möglich), dann `POST …/discard`.
- **Vermerkkarte:** Prüfungstag, Prüfer mit Zeitpunkt und genannten Rechten, Ergebnis, Feststellungen, Entlastung und Kettenkopf, dazu „Prüfbericht drucken“ (`GET /api/years/{y}/audit/report`). Es gibt keine Aktionsknöpfe.
- **Meldungen und Fehler:**
  - Mutationen laufen über `async`/`await` mit Sende-Sperre wie auf `closing.tsx`. Die Meldung liegt in `AuditPage` oberhalb des `key={year}`-Teils.
  - `facts_changed`, `draft_open`, `draft_closed`, `audited`, `year_open` und `already_signed` schließen den Dialog, laden neu und zeigen ihren Text.
  - Die Texte für `auditor_is_bookkeeper` und `restore_unconfirmed` werden auf die Prüfung hin geschärft.
  - `invalid` bekommt den Kontext `audit` (Prüfungstag, Feststellungen, Name).
  - Alle Texte stehen in `locales/de.json` und `en.json`. Begriffe werden erklärt: „Prüfentwurf“, „Prüfvermerk = die Kassenprüfung ist eingetragen“, „Kettenkopf“ und „Stichprobe“.
- **Hilfe:** `docs/hilfe/{de,en}/finanzen-pruefung.md` mit den Abschnitten `#pruefseite`, `#befangen`, `#entwurf`, `#stichprobe`, `#unterschreiben`, `#bericht`, eingetragen in `hilfe_test.go`. Die Hilfe beschreibt diesen Ablauf: Seite durchgehen, Entwurf anlegen, Stichprobe gegen die Belege prüfen, unterschreiben oder verwerfen. `finanzen-abschluss#nachweis` verweist auf die neue Seite.
- **Doku:** Ein Absatz „Oberfläche“ in `docs/finanzen-verfahren.md` Abschnitt 13, dazu README `/audit` und eine Zeile im Änderungsverzeichnis.
- **Tests:** `audit.test.tsx` (vitest, Prüf-Routen in `test/fake-server.ts`), `i18n.test.tsx` und `sub-cash.test.tsx` (`/audit`).
- **Browserablauf** `web/e2e/flows/finanzen/pruefung.spec.ts`, nur lesend für das laufende Jahr:
  - Anna bucht zuerst eine eigene Buchung (Text je `slot`), damit `me.conflict` sicher gilt.
  - Danach geht es über den Link auf der Übersicht zu `/audit?year=` und die Prüfung erfolgt: Überschrift, Menü „Übersicht“ aktiv, Abschnitte mit Zahl, Hinweis auf das offene Jahr mit Link zu `/closing`, Befangenheits-Hinweis sichtbar, kein Knopf „Prüfentwurf anlegen“, Hilfe-Links, `vos.check`.
  - Begründung für den Verzicht auf ein abgeschlossenes Jahr: siehe „Später“.
- **[Annahme]** Es gibt keine Server-Änderung. Alle Lese-Angaben sind vorhanden, auch Zustand, `me`, Snapshot-Hash und Unterschriften. Damit gibt es keine Migration und kein neues Feld. `module.json` bekommt nur die Patch-Version 2026.11.24.

## Nicht im Umfang
Änderungen an R13 (z. B. die Stichprobe vor dem Ergebnis), Server-Routen oder -Felder, CSV der Prüfseite, ein eigener Menüpunkt, Prüfbericht-Link für Personen nur mit `lesen`, Zeuge der Zählung (F3a-ii), Vier-Augen (F4d), Benachrichtigungen.

## Akzeptanzkriterien
1. Ohne `finanzen.pruefen` fehlen beide Einstiegslinks. `/audit` zeigt dann den Hinweis und ruft `GET …/audit` nicht auf. Eine Teilkasse sieht `NotForSubCash`. Mit dem Recht führen die Links von der Übersicht und von `/closing` (abgeschlossenes Jahr) zu `/audit?year=`, und das Menü „Übersicht“ ist aktiv (vitest).
2. Ohne `?year=` gilt das jüngste abgeschlossene Jahr. Bei einem offenen Jahr steht der Hinweis mit dem Link zu `/closing?year=`, und es gibt kein Formular (vitest).
3. Alle 8 Abschnitte zeigen Titel, Zahl, Einträge mit Code · Name, „Keine“ und den Hinweis zu `truncated`. `head_matches = false` und Kettenlücken stehen als Warnung im Text (vitest-Tabelle).
4. Bei `me.conflict` erklärt der Hinweis Grund, was weiter geht und den nächsten Schritt. Anlegen, Unterschreiben und Verwerfen fehlen, Drucken bleibt (vitest für das Jahr ohne Entwurf und für das Jahr mit Entwurf).
5. Anlegen: Feststellungen sind bei `FINDINGS` Pflicht (1–2000 Zeichen, Zähler, Namenshinweis mit Frist 31.12.{year+10}). Bei `CLEAN` ist das Feld verborgen und wird nicht gesendet. Ein Prüfungstag vor dem Abschluss oder in der Zukunft und eine Prüferzahl außerhalb 1–3 werden vor dem Senden abgewiesen. Erst die Bestätigung im Dialog sendet genau einen POST mit `confirm: true` und `facts_sha256`. Danach zeigt die Seite Entwurf, Stichprobe und eine Meldung (vitest).
6. Die Entwurfskarte zeigt „{n} von {m} unterschrieben“ mit Namen und Zeit sowie die Stichprobe mit Links ins Kassenbuch. Bei abweichendem `snapshot_sha256` ist Unterschreiben gesperrt, und der Grund steht daneben (vitest).
7. Unterschreiben: Ein leerer Name oder einer über 80 Zeichen wird abgewiesen. Der Dialog nennt die Folgen, und bei der letzten Unterschrift auch Vermerk und Wiederöffnungssperre. `held_rights` werden genannt. Gesendet wird genau `{confirm: true, display_name}`. Nach der letzten Unterschrift zeigt die Seite die Vermerkkarte und eine Meldung. Bei `me.signed` fehlt der Knopf (vitest).
8. Verwerfen sendet nach dem Dialog `POST …/discard`. Danach ist das Formular wieder da, und die Meldung bleibt sichtbar (vitest).
9. „Entwurf drucken“ und „Prüfbericht drucken“ rufen die beiden Druckrouten über `openPrintout` auf. Die Vermerkkarte hat keinen Aktionsknopf (vitest).
10. `facts_changed`, `draft_open`, `draft_closed`, `audited`, `year_open`, `already_signed`, `auditor_is_bookkeeper`, `restore_unconfirmed` und `invalid_audit` haben je einen eigenen Text in de und en. Die Neulade-Codes laden neu, und die Meldung überlebt das Neuzeichnen (vitest-Tabelle, i18n-Test).
11. `finanzen-pruefung` (de und en) mit allen Abschnitten besteht `hilfe_test.go`, und die Seite verlinkt Kopf, Befangenheit, Entwurf, Stichprobe und Unterschreiben.
12. `pruefung.spec.ts` und `./scripts/browsercheck --module finanzen` sind bei 360 px und Desktop, hell und dunkel grün (axe, CSP, Konsole), und `./scripts/check` ist grün.

## Sicherheit & Datenschutz
- Die Oberfläche blendet nur aus, entscheiden tut der Server (Routentabelle F4b, Teilkassen fail-closed). Es gibt keine neue Route und kein neues Feld.
- Personenbezogen sind die Namen der Prüfer (für Prüfer sichtbar, das ist der Zweck nach R13-e) und die Feststellungen (Freitext). Am Feld steht der Hinweis „keine unnötigen Namen“ mit der Frist 31.12.{year}+10. Grund, Name und Feststellungen kommen nicht in `localStorage`, nicht in die Konsole und nicht in den Query-Cache nach Verlassen der Seite (`gcTime: 0`). Die Oberfläche zeigt nie ein `sub`.
- Keine Kern- oder Modul-Migration, kein Kern-Aufruf.

## Bedienung
- 360 px zuerst: Abschnitte als aufklappbare Karten, Knöpfe in voller Breite. Material-3-Tokens, Zustände nicht nur über Farbe. Unumkehrbares läuft über `ConfirmDialog` mit `hold`. Es gibt keinen Assistenten, also auch kein „Später“/„Jetzt nicht“.
- **Mensch-Prüfpunkt vor Merge** (Wortlaut de, Entwurf; der Build liefert den endgültigen Text in build.md):
  - Befangenheit: „Du kannst {year} nicht prüfen, weil du in diesem Jahr selbst an der Kasse mitgearbeitet hast – etwa gebucht, gezählt, Konten oder Anfangsbestände geändert oder das Jahr abgeschlossen. Wer die Bücher führt, prüft sie nicht selbst. Lesen und drucken kannst du alles. Prüfen muss eine andere Person mit dem Recht „Kasse prüfen“.“
  - Unterschreiben (Titel „Prüfentwurf {year} unterschreiben?“): die Folgen wie im Umfang, Knopf „Verbindlich unterschreiben“.
  - Namenshinweis Feststellungen: „Nenne Personen nur, wenn es für die Feststellung nötig ist. Der Text steht im Prüfbericht und wird bis 31.12.{year+10} aufbewahrt.“ Am Namensfeld: „So steht dein Name im Prüfbericht; er wird bis 31.12.{year+10} aufbewahrt.“
  - Dialog „Prüfentwurf anlegen“ (Stichprobe wird jetzt gezogen).

## Vorbild
`closing.tsx` (F4c-i): Jahreswähler, Meldung oberhalb des neu gezeichneten Teils, `ConfirmDialog` mit Folgen, Grund neben gesperrten Knöpfen. Der Druck nutzt `openPrintout` wie der Kassenbericht auf der Übersicht. Die Abschnitte folgen der Kassenprüfungs-Liste aus `beitraege` (B3b-2).

## Später
- **Fixture für ein abgeschlossenes, ungeprüftes Vorjahr im Browsercheck.** Mit vertretbarem Aufwand geht das nicht:
  - Jahre lassen sich nur lückenlos ab dem ersten eröffnen (`ErrYearNotNext`), und der Assistent eröffnet zuerst das laufende Jahr. Über die API entsteht also kein vergangenes Jahr.
  - Anna hat alle Rechte und bucht, sie ist also immer befangen. Nötig wäre eine weitere Testperson nur mit `lesen` + `pruefen` in `vos-testcore` (Kern-Änderung) und ein Seed oder eine verstellte Uhr im Modul.
  - Ein Abschluss in der gemeinsamen Datenbank wäre für alle vier Projekte endgültig.
  - Mit so einer Fixture ließen sich Entwurf, Unterschrift, Vermerk und Druck im Browser zeigen.
- R13-b überdenken: Die Stichprobe vor dem Ergebnis ziehen statt beim Anlegen. Heute heißt eine Feststellung aus der Stichprobe: verwerfen und neu anlegen, mit neuer Stichprobe. Das ist eine fachliche Frage an den Maintainer.
- Link zum Prüfbericht für Personen mit `lesen` (Übersicht oder `/closing`). Anzeige „geprüft/ungeprüft“ in der Jahresliste. Begründung der Befangenheit je Handlung (bräuchte ein Feld am Server).
