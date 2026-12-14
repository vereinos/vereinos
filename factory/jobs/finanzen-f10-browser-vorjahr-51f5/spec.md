# Finanzen F10-i: Browserprüfung mit abgeschlossenem Vorjahr (Abschluss, Nachweis, Druck, Wiederöffnen-Antrag)

## Ziel
Jahresabschluss, Abschlussnachweis, Druckansicht und Wiederöffnen-Antrag sind heute nur mit vitest gegen eine nachgestellte API geprüft. `./scripts/browsercheck` zeigt nur das offene Jahr 2026, weil sich alle vier Projekte eine Datenbank teilen und ein Abschluss dort endgültig wäre. Danach laufen diese Zustände im echten Browser über die echten Server-Wege, bei 360 px und am Desktop, hell und dunkel, mit axe, CSP und Überlaufprüfung. Damit sind die Lücken aus den Reviews von F4c-i und F4a-ii geschlossen.

## Umfang
Gewählter Weg (d): **ein zweiter Durchgang „Vorjahr“ mit frischer Modul-Datenbank**, ohne Uhr und ohne Produktivcode.
- Schlüsselbefund: `OpenYear` erlaubt als **erstes** Jahr jedes Jahr von 2000 bis zum laufenden, und die Jahreskarte in `/settings` hat dafür ein Eingabefeld. In einer leeren Datenbank entstehen Y-2 und Y-1 (Y = laufendes Jahr in Europe/Berlin) also über die normale Oberfläche, und beide sind „vorbei“. Eine verstellte Uhr braucht es nicht.
- `scripts/browsercheck`: Nur bei `--module finanzen` folgt auf den bisherigen Runner-Lauf ein zweiter Durchgang am **selben** Testkern. Der Modul-Container wird entfernt und mit denselben Härtungs-Flags, demselben Label und frischem `/data`-tmpfs neu gestartet, mit neuem Datenschlüssel und neuer Wiederherstellungsmarke. Es folgt der Gesundheitstest, dann der Runner mit `VOS_E2E_MODE=vorjahr`. Modul-Log in `module-vorjahr.log`, Ergebnis in `<out>/vorjahr/`. Exit des Gesamtlaufs ist der schlechtere der beiden, `report.md` nennt beide Teile. `--flow finanzen-vorjahr/<ablauf>` startet nur den zweiten Durchgang, `--flow finanzen/<ablauf>` nur den ersten. Andere Module bleiben unverändert.
- `web/e2e`: `env.ts` bekommt den Modus `vorjahr`. In `playwright.config.ts` gibt es das Projekt `finanzen-vorjahr-setup` (Desktop hell, wie `core-setup`) als Abhängigkeit der vier Ansichtsprojekte, `testMatch` ist `finanzen-vorjahr/*.spec.ts`, ohne Selbsttest und ohne `sdk/*`.
- `web/e2e/flows/finanzen-vorjahr/setup.ts` baut alles nur über die Oberfläche auf, einmal je Lauf. Erst die Wiederherstellung bestätigen (`confirmRestore`), dann im Assistenten bzw. in `/settings` das erste Jahr Y-2 eintippen und danach Y-1 und Y eröffnen. Dann Konto K1 Girokonto (BANK) anlegen, ohne Barkasse, damit keine Zählung am 31.12. nötig ist, mit Anfangsbestand Y-2 = 1000,00 €. Danach Vorlage SPORT, Assistent „Fertig“, je eine Buchung in Y-2 und Y-1 (Nachbuchungen). Zum Schluss **Y-2 abschließen**: Bankbestand bestätigen, Bestätigungsdialog prüfen (`vos.check`), abschließen. Danach ist Y-2 abgeschlossen. Y-1 ist vorbei und offen, und alle Prüfpunkte sind erfüllt.
- `flows/finanzen-vorjahr/abschluss.spec.ts` läuft in allen vier Projekten mit zwei Tests:
  - „Abschluss bereit“ (Y-1): Prüfliste, Bestätigungsdialog prüfen, dann „Abbrechen“. Der Test ändert nichts.
  - „Nachweis und Wiederöffnen“ (Y-2), ganz unter `withLock('finanzen-vorjahr-y2')`: Nachweis, Druckansicht, Antrag stellen und zurückziehen.
  Die Jahre holt der Ablauf aus `GET /api/years` (das abgeschlossene und das offene vergangene Jahr), nicht aus der Uhr. So läuft er auch, wenn der Lauf über Mitternacht am 31.12. geht.
- Gemeinsame Schritte aus `flows/finanzen/steps.ts` werden wiederverwendet (Import), nicht kopiert.
- `docs/browserpruefung.md`: ein Abschnitt „Vorjahr (Vereinskasse)“ mit Warum, Aufbau der Jahre, Aufruf, gemessener Laufzeit und der Grenze zu Silvester.
- Laufzeit-Schätzung: Der zweite Durchgang braucht warm etwa 2–3 min (Modul-Neustart rund 5 s, Runner-Start 10–15 s, Setup 45–60 s, Abläufe 60–90 s, davon der Lock-Teil nacheinander). `--module finanzen` dauert damit insgesamt etwa 5–8 min.

Begründung gegen die Alternativen:
- (a) Eine Uhr unter Test im Produktivcode ist unnötig, weil vergangene Jahre schon regulär eröffnet werden können. Sie bliebe ein Risiko für Abschluss und Löschfristen.
- (b) Eine zweite, parallele Instanz unter eigenem Label bräuchte im Testkern eine zweite Route, eine zweite Redirect-URI und doppelte Topbar- und Nav-Einträge mit derselben Modul-ID. Das ist mehr Test-Infrastruktur, bei kaum kürzerer Laufzeit, denn die 4 Worker sind ohnehin der Engpass.
- (c) Je Projekt eine Datenbank hieße vier Modul-Container und vier Labels, mit denselben Testkern-Umbauten.
- Ein Vorjahr in der **gemeinsamen** Datenbank wäre auch keine Lösung: Abschluss-Übertrag und die Anfangsbestände bzw. Zählungen von K1/B1 aus `zaehlen` und `einrichtung` würden sich gegenseitig stören, und die bisherigen Abläufe würden wackelig.

## Nicht im Umfang
- Kassenprüfung mit zweiter Person, Übertragskorrektur, Wiederöffnen **bestätigen** und erneuter Abschluss (siehe „Später“).
- Jede Änderung an `modules/finanzen`, `web/finanzen/src`, `core/internal`, `sdk/`. Findet der Ablauf einen echten Fehler in der Oberfläche, wird er als Befund gemeldet und nicht in diesem Job behoben.
- Änderungen an den bestehenden Abläufen unter `flows/finanzen/`, außer den Kommentaren in `abschluss.spec.ts`/`pruefung.spec.ts`, die auf den neuen Durchgang verweisen.

## Akzeptanzkriterien
1. `./scripts/browsercheck --module finanzen` lässt beide Durchgänge laufen. `report.md` zeigt die bisherigen Abläufe und `finanzen-vorjahr/abschluss` mit Setup in allen vier Projekten. Der Exit ist der schlechtere der beiden Teile (gezeigt mit einem absichtlich gescheiterten Schritt: Exit 1).
2. Der zweite Durchgang startet mit leerer Datenbank: Der Modul-Container wird neu gestartet und hat dieselben Flags (read-only, cap-drop, Speicher- und CPU-Grenze, internes Netz). Der Testkern bleibt derselbe. Scheitert der Neustart oder der Gesundheitstest, endet der Lauf mit Exit 2 und klarer Meldung.
3. Das Setup baut Y-2 (abgeschlossen) und Y-1 (offen) nur über Klicks in der Oberfläche auf, ohne direkte Schreibzugriffe auf DB oder API. Der Bestätigungsdialog „Jahr {Y-2} abschließen?“ wird dabei mit `vos.check` geprüft.
4. „Abschluss bereit“ prüft Y-1 in allen vier Projekten:
   - Alle Prüfpunkte erfüllt, auch `year_ended` und `previous_closed`.
   - K1 zeigt für Y-1 „übernommen aus dem Abschluss {Y-2}, bleibt“.
   - Nach Eingabe des Bankbestands ist der Knopf aktiv.
   - Der Dialog hat den Fokus im Dialog, wird mit `vos.check` geprüft und geht mit „Abbrechen“ zu. Danach ist der Fokus zurück und Y-1 weiter offen.
5. Der Nachweis zu Y-2 wird in allen vier Projekten mit `vos.check` geprüft: Zustand abgeschlossen, Liste der Sperren, Nachweiskarte, Hilfelinks.
6. Die Druckansicht wird mit `page.emulateMedia({ media: 'print' })` und `vos.check` geprüft. Die Abschnitte mit `print:hidden` sind unsichtbar, der Nachweis ist sichtbar, und bei 360 px gibt es keinen Überlauf.
7. Der Wiederöffnen-Antrag zu Y-2 läuft in jedem Projekt unter dem Lock:
   - Dialog mit Datenschutzhinweis und Zeichenzähler, leerer Grund führt zu einem Fehler am Feld, das den Fokus hat.
   - Grund ohne Namen eintragen, z. B. „Probe {slot}“, und absenden. Der offene Antrag wird mit `vos.check` geprüft.
   - Zurückziehen über den Dialog. Danach ist Y-2 weiter abgeschlossen, und kein Antrag ist mehr offen.
8. Der Durchgang „Vorjahr“ läuft warm in höchstens 3 min. Die gemessene Gesamtzeit steht in `docs/browserpruefung.md`. Zwei Läufe hintereinander sind grün, ohne Wiederholungen.
9. `git diff main -- modules/ web/finanzen/src core/internal sdk/ packaging/` ist leer. `./scripts/check` ist grün, auch der Packaging-Test, der `vos-testcore` aus dem Paket fernhält.
10. `docs/browserpruefung.md` beschreibt den Durchgang: warum eine eigene Datenbank, welche Jahre in welchem Zustand, Aufruf mit `--flow`, warum es keine Test-Uhr gibt, und die Grenze zu Silvester.

## Sicherheit & Datenschutz
- Es gibt keine Test-Uhr und keinen Seed-Pfad im Modul. Das Release-Image verhält sich genau wie heute, und der Testkern kommt weiter nie ins Paket (AK 9).
- Testdaten sind erfunden: Anna, Konto K1, Gründe ohne Namen. Die Datenbank liegt im tmpfs und verschwindet mit dem Container. Der Datenschlüssel ist je Durchgang neu und liegt im temporären Ordner, der am Ende gelöscht wird.
- Rechte: Anna mit den bisherigen `-rights`, keine neue Person. Der Modul-Container bleibt ohne Weg nach draußen.

## Bedienung
Keine neue Oberfläche. Geprüft werden bestehende Dialoge (Abbrechen/Bestätigen, Fokus, Texte über i18n via `t()` in den Abläufen).

## Vorbild
Das Projekt `core-setup` aus `--core` (eigenes Setup-Projekt als Abhängigkeit) und `confirmRestore` (Änderung unter `withLock`, für alle Projekte wiederholbar).

## Später
- **F10-ii Kassenprüfung im Browser:** Eine neue Testperson im Testkern (Flag `-audit-rights`, Cookie z. B. `ina`, nur `finanzen.lesen,finanzen.pruefen`). Im Vorjahr-Durchgang legt sie für Y-2 einen Entwurf an, zieht die Stichprobe, unterschreibt (nur einmal, unter Lock im Setup oder in einem eigenen Setup-Schritt) und sieht den Vermerk. Die Projekte prüfen Entwurfsdruck und Prüfbericht. Folge: Wiederöffnen-Antrag zu Y-2 geht danach nicht mehr, also braucht es ein eigenes Jahr oder eine Reihenfolge im Setup. ≤ 10 AK.
- **F10-iii Übertragskorrektur im Browser:** eine Barkasse mit einem Anfangsbestand Y, der abweicht, und einer Zählung in Y. Das erzeugt einen Konflikt beim Abschluss von Y-1, der Ablauf zeigt Vormerken und Abschluss. Da das Y-1 aus F10-i blockieren würde, braucht es dafür einen eigenen Aufbau der Jahre (z. B. Y-3…Y) oder einen dritten Durchgang.
- Wiederöffnen **bestätigen** durch eine zweite Person mit `bestaetigen` und erneuter Abschluss (mehrere Nachweise, „ersetzt“).
- Zustand „Achtung“ der Prüfseite mit gebrochener Kette (Review F4c-ii UI 3). Das geht nur mit einem beschädigten Speicher und damit nicht über die echten Wege.
