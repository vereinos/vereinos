# Finanzen F4c-iv: Kassenprüfung – Fokus, Prüfbericht und Abschlussseite korrigieren

## Ziel
Kassenprüferinnen und -prüfer verlieren auf der Prüfseite nach Feldfehlern, nach dem Anlegen, nach dem Unterschreiben und nach dem Verwerfen den Fokus. Der Prüfbericht schreibt Rechte ohne Umlaut und „1 Buchungen“ und ist am Handy breiter als das Fenster. Die Abschlussseite eines geprüften Jahres fordert weiter zur Prüfung auf. Danach behebt der Job alle neun Fehler aus F10-ii (`finanzen-f10-ii-browser-pruefung-86aa/build.md`, „Im Produkt gefunden“), und jeder ist durch einen harten Test belegt.

## Umfang
- **Fokus bei Feldfehlern (`web/finanzen/src/pages/audit.tsx`):**
  - `CreateForm.submit`: Bei Fehlern geht der Fokus nach `setTimeout(0)` ans erste `[aria-invalid="true"]` im Formular. Das Muster stammt aus `book.tsx`/`count.tsx`. Ist das erste fehlerhafte Element ein `fieldset` (`Choice`), bekommt die gewählte Option den Fokus, sonst die erste.
  - `DraftCard.sign`: Bei leerem oder zu langem Namen bekommt das Namensfeld den Fokus (Ref am `Input`).
- **Fokus nach einem erfolgreichen Schritt (`useSteps.run`):** Bei Erfolg schließt der Dialog **ohne** Fokus-Rückgabe an den Auslöser. Danach folgt `await refresh()`. Erst dann wird die Meldung als `{ text, focus: true }` gesetzt, und die `Message` oben auf der Seite übernimmt den Fokus. Das ist das Muster aus F3a-ii (`Message focus`), der Zeitpunkt nach dem Neuladen kommt aus F4c-iii. Dieselbe Regel gilt für Anlegen, Unterschreiben (auch die letzte Unterschrift) und Verwerfen. Der Grund: Der Knopf ist danach immer weg, und die Meldung sagt, was geschehen ist. Lesereihenfolge danach: Meldung → Entwurfskarte, Vermerkkarte oder Formular. Dafür bekommt `Notice` ein optionales `focus`, und `AuditPage` reicht es an `<Message focus>` weiter. `close` in `DraftCard`/`CreateForm` erhält einen Parameter, der `focus.restore` auslässt. „Abbrechen“ gibt den Fokus wie bisher an den Auslöser zurück.
- **Rechte im Prüfbericht (`modules/finanzen/internal/printout/audit.go`):** `rightNames` übernimmt die Namen der Oberfläche `audit.right.*` aus `de.json`: „Buchen“, „Abschließen“, „Bestätigen“, „Einrichten“. Mehrere Rechte werden wie `Intl.ListFormat` (de) verbunden: „A, B und C“. Der Druck ist nur deutsch (`lang="de"`), eine en-Fassung gibt es nicht. Damit Oberfläche und Druck nicht auseinanderlaufen, vergleicht ein Test nach dem Muster `wording_test.go` (`TestUIWording`) `rightNames` mit `audit.right` in `de.json`. Er prüft auch, dass jedes Recht aus `store.AuditorRights` einen Namen hat.
- **Einzahl/Mehrzahl:** Ein kleiner Helfer `plural(n, eins, mehr)` in `printout`. Er gilt für `AuditScope` (Buchung/Buchungen, Zählung/Zählungen; Scope und Entwurf haben dieselbe Ursache) und für die gleiche Ursache in Kassenbericht (`report.go`, „{{.Count}} Buchungen · …“) und Jahresübersicht (`overview.go`, ebenso). Bei 0 bleibt die Mehrzahl („0 Buchungen“). Die übrigen Zähler im Prüfbericht stehen als Zahl hinter einer Beschriftung und bleiben so. Der Zählbericht (`day.go`) hat keinen solchen Zähler.
- **Layout bei 360 px (`report.css`, gemeinsam für alle Druckseiten):**
  - Im Prüfbericht steht der Kettenkopf in `AuditScope` als eigenes `<span class="head">`, das schon `overflow-wrap: anywhere` hat. Dafür wird der Satz im Template zusammengesetzt statt per `fmt.Sprintf` als ein String.
  - `th` bekommt `overflow-wrap: normal; hyphens: auto` statt `anywhere` (Silbentrennung über `lang="de"`). `td` behält `anywhere`.
  - Die Werte der Prüfseiten-Tabelle bekommen statt `num` eine Klasse `val` (rechtsbündig, Ziffern tabellarisch, **mit** Umbruch). Das betrifft z. B. „0 (davon nach Wiederherstellung: 0)“ und die Belegnummernlisten.
  - Für A4 bleibt `@media print` unverändert.
- **Folgen:**
  - Die Golden-Dateien in `printout/testdata/` werden mit `go test ./modules/finanzen/internal/printout -update` neu geschrieben: alle sechs wegen des CSS, Audit und Bericht auch inhaltlich. Der Diff wird geprüft: Es gibt nur die beabsichtigten Änderungen.
  - Der CSP-Hash wird überall aus `report.css` errechnet (`printout.StyleSource`/`CSP`, genutzt in `api/ui.go` und geprüft in `printout_test.go`, `overview_test.go`, `api/ui_test.go`, `api/overview_test.go`). Festgeschrieben ist er nirgends, und `core/internal/ingress/page.go` hat einen eigenen Stil und ist nicht betroffen. Den Hash von Hand nachzuziehen ist also nicht nötig.
- **/closing eines geprüften Jahres (`closing.tsx`, `AuditLink`):** `ClosedYear` übergibt `c.reopen_blocked === 'audited'`. Dieser Wert kommt aus dem schon geladenen `GET /api/years/{year}/closing`, und `reopenBlock` prüft „geprüft“ vor „Folgejahr abgeschlossen“. Ist das Jahr geprüft, steht der neue Text `closing.audit.textAudited` (de + en). Der Link bleibt und führt zur Prüfseite mit der Vermerkkarte und „Prüfbericht drucken“. Es gibt keine neue Abfrage und kein Datum: Das Datum steht auf der Prüfseite, und `GET …/audit` wäre für einen Satz zu teuer.
  - Wortlaut (Mensch-Prüfpunkt), de: „{{year}} ist geprüft: Der Prüfvermerk ist eingetragen. Ihn und den Prüfbericht zum Drucken findest du auf der Prüfseite.“ en: „{{year}} has been audited: the audit note is entered. You find it and the audit report to print on the audit page.“
- **Tests:**
  - In `web/e2e/flows/finanzen-vorjahr/pruefung.spec.ts` fallen `knownBug`, `attempt`, `knownBugWas` und `TICKET` samt Aufrufen weg. Die neun Tests bleiben als harte Prüfungen, die Fokus-Tests wie bisher in den hellen Projekten.
  - Der Fokus-Test „nach dem Schritt“ prüft zusätzlich, dass der Fokus in `[role="status"]` liegt.
  - Dazu kommen vitests in `web/finanzen/src/` (Prüfseite, Abschluss) und Go-Tests in `printout`.
- **Doku:** In `docs/browserpruefung.md` fallen die Liste unter „Eingetragen sind (Ticket ‚Finanzen F4c-iv‘ …)“ und der Satz „Danach neun kurze Tests, alle bekannte Fehler …“ weg. Sie werden zur Beschreibung der Prüfungen. Stehen danach keine bekannten Fehler mehr, sagt der Absatz das.
- **Version:** finanzen bekommt die nächste freie Version nach dem Merge mit main. finanzen ist nicht veröffentlicht. Derzeit ist 2026.11.30 vergeben, also 2026.11.31, falls kein paralleler Job sie nimmt (N ist ein Zähler). Es gibt keine Migration, keine neue Route und keine neue Abhängigkeit.

## Nicht im Umfang
- Fokus nach einer Ablehnung, die die Seite neu lädt (`RELOAD`-Codes, `auditor_is_bookkeeper`).
- Eine englische Fassung der Druckseiten.
- Fokus-Tests in den dunklen Projekten.
- Andere Module mit Druckseiten (spenden, beitraege, imkerei).

## Akzeptanzkriterien
1. Ein vitest belegt: „Prüfentwurf anlegen“ mit Prüfungstag morgen und „Mit Feststellungen“ ohne Text fokussiert das Feld „Prüfungstag“. Ist nur das Ergebnis fehlerhaft, liegt der Fokus auf einer Option der Gruppe „Ergebnis“. Es öffnet sich kein Dialog.
2. Ein vitest belegt: „Verbindlich unterschreiben“ ohne Namen fokussiert das Namensfeld (`aria-invalid="true"`), und es geht kein POST raus.
3. vitests belegen: Nach erfolgreichem Anlegen, Unterschreiben (auch der letzten Unterschrift) und Verwerfen liegt der Fokus auf der Statusmeldung mit dem jeweiligen Text, nicht auf `body`. Nach „Abbrechen“ liegt er wie bisher auf dem Auslöser.
4. Ein Go-Test belegt: `rightNames` stimmt Wort für Wort mit `audit.right` in `web/finanzen/src/locales/de.json` überein und deckt `store.AuditorRights` ab. Ein Bericht mit zwei Rechten schreibt „Weitere Rechte im Modul beim Unterschreiben: Abschließen und Bestätigen.“ (Reihenfolge wie bisher).
5. Go-Tests belegen: Prüfbericht und Entwurf schreiben bei 1/1 „1 Buchung, 1 Zählung“, bei 0 und bei 412/31 die Mehrzahl. Kassenbericht und Jahresübersicht schreiben bei 1 „1 Buchung · …“.
6. Die Golden-Dateien `audit_note.html` und `audit_draft.html` zeigen den Kettenkopf in `<span class="head">` und die Prüfwerte in `class="val"`. `report.css` setzt bei `th` kein `overflow-wrap: anywhere` mehr. Alle Tests in `modules/finanzen/...` sind grün, auch die CSP-Hash-Tests.
7. Ein vitest belegt: `/closing` eines Jahres mit `reopen_blocked: 'audited'` zeigt für eine Person mit `finanzen.pruefen` den neuen Text und nicht „… tragen dort ihren Prüfvermerk ein“. Ein ungeprüftes Jahr zeigt den alten Text. Ohne Prüfrecht fehlt der Abschnitt wie bisher.
8. `pruefung.spec.ts` enthält kein `test.fail`, `knownBug`, `knownBugWas` oder `Finanzen F4c-iv` mehr. „Prüfbericht ohne Überlauf“ (scrollWidth ≤ clientWidth) ist in allen 4 Projekten hart grün.
9. `./scripts/browsercheck --module finanzen` endet mit Exit 0. `report.md`/`report.json` nennen keinen bekannten Fehler (`known[]` leer), und `docs/browserpruefung.md` führt F4c-iv nicht mehr als offen.
10. `./scripts/check` ist grün. Die Version von finanzen ist die nächste freie nach dem Merge mit main. `git diff main -- core packaging` ist leer.

## Sicherheit & Datenschutz
Es gibt keine neuen Daten, Endpunkte oder Rechte. Der Abschnitt „Kassenprüfung“ auf `/closing` bleibt nur mit `finanzen.pruefen` sichtbar. Er nutzt nur `reopen_blocked`, das alle Leser von `/closing` schon im Abschnitt „Wiederöffnen“ sehen. Personen ohne Prüfrecht erfahren also nicht mehr als bisher. Der Prüfbericht nennt wie bisher nur die eingetippten Namen und Rechte. CSP: Es kommt kein Inline-Stil hinzu, der Hash folgt automatisch aus `report.css`.

## Bedienung
Der einzige neue Text ist `closing.audit.textAudited` (de + en, über i18n). **Mensch-Prüfpunkt:** der Wortlaut oben. **Nachprüfung durch den Maintainer:** Prüfbericht und Entwurf am Handy öffnen (kein seitliches Scrollen, keine Wortbrüche in den Zeilenköpfen) und in die A4-Druckvorschau schicken. Einmal per Tastatur anlegen, unterschreiben und verwerfen (der Fokus bleibt sichtbar oben bei der Meldung).

## Vorbild
F4c-iii (Fokus nach `await refresh()`, Fokus aufs fehlerhafte Feld per `setTimeout(0)`) und F3a-ii (`Message focus`). Die Herkunft der Texte in Oberfläche und Druck aus einer Quelle prüfen wir wie mit `TestUIWording` (Jahresübersicht).

## Später
- Fokus nach einer Ablehnung, die die Seite neu lädt, auf der Prüf- und der Abschlussseite (auf die Fehlermeldung oben).
- Datum der Prüfung im Abschnitt „Kassenprüfung“ auf `/closing`. Das ginge über ein `audited_on` in `GET …/closing`, mit Server-Änderung.
