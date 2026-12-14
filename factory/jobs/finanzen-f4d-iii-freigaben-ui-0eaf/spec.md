# Finanzen F4d-iii: Oberfläche Freigaben (Vier-Augen)

## Ziel
Seit F4d-i kann die Kasse Stornos an eine zweite Person binden, aber nur über die API. Danach schaltet der Kassenwart das Vier-Augen-Prinzip unter „Einrichten“ ein, der Storno-Dialog sagt, dass eine zweite Person bestätigen muss, und auf der Seite „Freigaben“ sehen Kassierer und Vorstand offene und erledigte Freigaben und können sie bestätigen, ablehnen oder zurückziehen.

## Umfang
- **Backend, nur lesend, klein:** `GET /api/me` (`modules/finanzen/internal/api/ui.go`) bekommt `four_eyes` (bool, aus `settings`). Grund: Eine reine Teilkasse hat kein `finanzen.lesen` und kann `GET /api/settings` nicht lesen, muss im Storno-Dialog aber Bescheid wissen. Sonst keine Backend-Änderung.
- **Einrichten** (`pages/settings.tsx`, neue `components/four-eyes-card.tsx`): Karte „Vier-Augen-Prinzip“ unter den Einstellungen mit Zustand (an/aus), Erklärung (wirkt auf Stornos; zweite Person mit „Buchen“ oder „Bestätigen“; 7 Tage; die beantragende Person bucht), Warnhinweis „nur einschalten, wenn mindestens eine zweite Person …“, Knopf „Einschalten“/„Ausschalten“ mit Bestätigungsdialog; sendet `PUT /api/settings {"four_eyes": …}` allein. Ausschalten-Dialog sagt, dass offene Freigaben bestehen bleiben.
- **Storno-Dialog** (`components/reverse-dialog.tsx`, `lib/api.ts`): bei `four_eyes` Hinweis „Eine zweite Person muss bestätigen …“, Knopf „Storno beantragen“. `api.reverse` liefert `{entries}` (201) oder `{approval}` (202); bei 202 – auch wenn der Schalter erst nach dem Öffnen umgelegt wurde – Meldung „Storno beantragt, wartet auf Freigabe“ mit Link auf `/approvals`.
- **Kassenbuch** (`pages/ledger.tsx`, `components/entry-list.tsx`): mit `book` oder `confirm` lädt die Seite `GET /api/approvals?state=PENDING`; Hinweisleiste „N Freigaben warten“ mit Link (nur wenn N > 0); Buchungen mit offener Freigabe (über `object_id` und `transfer_pair_id`) tragen das Kennzeichen „Storno wartet auf Freigabe“, statt „Stornieren“ steht „Zur Freigabe“.
- **Seite „Freigaben“** (`pages/approvals.tsx`, Route `/approvals`, im Menü unter `also` von „Kassenbuch“, sichtbar mit `book` oder `confirm`, Teilkasse erlaubt): Abschnitte „Offen“ und „Erledigt“ aus `GET /api/approvals`. Karte je Freigabe: Belegnummer, Konto, Betrag, Text und Tag der Buchung (aus `GET /api/entries/{id}`, je Karte, im Cache), Storno-Tag, Grund, beantragt am, „läuft ab am … (noch N Tage)“, Zustand mit Wort und Zeichen, „Von dir beantragt“ bei `mine`. Aktionen: eigene → „Zurückziehen“ und Satz „Du hast diesen Storno beantragt. Bestätigen muss eine andere Person.“; fremde mit Bestätigungsrecht (nicht Teilkasse allein) → „Bestätigen“ (Dialog zeigt den Inhalt erneut, sendet `payload_sha256` der angezeigten Freigabe) und „Ablehnen“; Teilkasse ohne Recht → Satz, wer bestätigen kann. „Erledigt“ zeigt die 20 neuesten, „Mehr anzeigen“ je 20 weitere.
- **Fehler** (`lib/errors.ts`, Kontext `approval`): `same_person`, `payload_mismatch`, `approval_pending`, `approval_closed`, `expired`, `not_found` und die Storno-Fehler (`year_closed`, `day_counted`, `cash_negative`, `restore_unconfirmed` …) mit eigenen Texten; nach `payload_mismatch`, `approval_closed`, `expired` lädt die Liste neu und sagt das.
- Texte de + en (`locales/*.json`, `i18n.test.tsx`); Hilfe `docs/hilfe/{de,en}/finanzen-freigaben.md` (≤ 60 Zeilen, eingebunden wie `finanzen-ruecklagen`), Verweise aus `finanzen.md#storno` und `finanzen-einrichten.md`; `docs/finanzen-verfahren.md` Abschnitt 16 (Satz „Oberfläche kommt mit F4d-iii“ ersetzen) und Änderungsverzeichnis; finanzen 2026.11.49 (`module.json`, README).
- **Browserablauf** `web/e2e/flows/finanzen-vorjahr/freigaben.spec.ts` im Durchgang „Vorjahr“ (eigene Datenbank): Der Schalter gilt für die ganze Kasse, im ersten Durchgang würde er `finanzen/storno`, `teilkasse` und `festkasse` stören. Unter `withLock('finanzen-vier-augen')`, den auch `reverseExpense` in `uebertrag.spec.ts` nimmt; Schalter im `finally` wieder aus.

## Nicht im Umfang
Benachrichtigung „Freigabe wartet“ (siehe Später); Wiederöffnungs-Anträge auf der Seite „Freigaben“ (bleiben auf der Abschlussseite); Freigaben für Differenz, Abschluss, Kontoänderung (F4d-ii); Prüfseite/Prüfbericht (F4d-iv); Schalter im Einrichtungsassistenten; Zählung berechtigter Personen.

## Akzeptanzkriterien
1. `GET /api/me` enthält `four_eyes` (false/true nach `PUT /api/settings`), auch für eine reine Teilkasse (Go-Test in `api`).
2. Karte „Vier-Augen-Prinzip“ nur mit `finanzen.einrichten`; Einschalten und Ausschalten je mit Bestätigungsdialog, Body enthält nur `four_eyes`, danach Meldung und neuer Zustand; der Warnhinweis zur zweiten Person steht immer sichtbar (vitest).
3. Storno-Dialog mit `four_eyes`: Hinweistext und Knopf „Storno beantragen“; Antwort 202 → Meldung „wartet auf Freigabe“ mit Link, keine Gegenbuchung in der Liste; ohne Schalter unverändert (bestehende `reverse.test.tsx` grün); 202 bei veraltetem Schalter wird ebenso gezeigt (vitest).
4. Kassenbuch: Hinweisleiste mit Zahl offener Freigaben und Link nur bei N > 0 und Recht `book`/`confirm`; Buchung (beide Hälften einer Umbuchung) mit offener Freigabe zeigt Kennzeichen und „Zur Freigabe“ statt „Stornieren“; nur `finanzen.lesen` lädt `/api/approvals` nicht (vitest mit Fake-Server).
5. Seite „Freigaben“ zeigt offene und erledigte Freigaben mit Buchungsangaben, Grund, Storno-Tag, Ablaufdatum mit Resttagen, Zustand in Worten; ohne `book`/`confirm` und ohne Teilkasse gibt es weder Menüeintrag noch Seite (NoAccess) (vitest).
6. Eigene Freigabe: kein „Bestätigen“, stattdessen der Satz zur zweiten Person und „Zurückziehen“ → `cancel` → Zustand „Zurückgezogen“ (vitest).
7. Fremde Freigabe: „Bestätigen“ sendet `{"confirm":true,"payload_sha256":<angezeigt>}`, danach „Bestätigt“ und die Gegenbuchung im Kassenbuch; „Ablehnen“ → „Abgelehnt“; reine Teilkasse sieht bei fremden Freigaben keine Knöpfe (vitest).
8. Jeder Fehler aus Umfang/Fehler hat de- und en-Text im Kontext `approval`; `payload_mismatch`, `approval_closed`, `expired` laden neu und melden es; ein Storno-Fehler bei der Bestätigung lässt die Freigabe offen und nennt den Grund (vitest je Code).
9. Alle neuen Texte über i18n in de und en, keine festen Farben (`i18n.test.tsx`, `no-fixed-colors.test.ts`); Fokus nach Dialogen zurück auf den Auslöser, Meldungen als Statusmeldung.
10. Browserablauf (4 Projekte, 360 px und Desktop, hell/dunkel): Anna schaltet ein, bucht und storniert auf `K1` im Jahr Y → „wartet auf Freigabe“; auf „Freigaben“ sieht sie „Von dir beantragt“ ohne „Bestätigen“; Ole (Cookie `ole`, `bestaetigen` ohne `buchen`) bestätigt; Anna sieht die Gegenbuchung; zweiter Antrag wird von Anna zurückgezogen; Schalter im `finally` aus. API-Lesen nur per `fetch` in `page.evaluate` mit gelesenem Body, kein `route.fetch`; axe, CSP, Konsole grün.
11. `./scripts/browsercheck --module finanzen` Exit 0 inklusive „Vorjahr“ (`uebertrag` mit gemeinsamer Sperre unverändert grün).
12. Hilfe de/en ≤ 60 Zeilen je Sprache, Verfahrensdoku und Änderungsverzeichnis 2026.11.49 angepasst; `./scripts/check` grün.

## Sicherheit & Datenschutz
- Keine neuen Rechte, keine neuen Routen. Die Oberfläche blendet nur aus; maßgeblich bleiben die Prüfungen des Servers (`same_person`, Teilkasse, `payload_sha256`).
- Bestätigt wird genau der angezeigte Inhalt: der Dialog nimmt `payload_sha256` aus derselben Antwort, aus der er Tag und Grund zeigt; nach Neuladen muss neu bestätigt werden.
- Keine Personen auf der Seite: nur `mine` („Von dir beantragt“), nie Namen oder `sub` – wie beim Wiederöffnen. Der Grund kann Namen enthalten; er ist nur für Konten mit `buchen`/`bestaetigen` (Teilkasse: eigene Konten) sichtbar, die die Buchung ohnehin sehen. `four_eyes` in `/api/me` ist keine Personendaten.
- Keine neuen Daten, Fristen unverändert (Freigaben 1 Jahr, F4d-i). Keine Inhalte in `console`/Logs.

## Bedienung
Kein Assistent (Karte und Dialoge), deshalb kein „Später“/„Jetzt nicht“. Muster: Wiederöffnen in `pages/closing.tsx` (Karten, Entscheidungs-Dialog), Karten/Dialoge/Tabellen aus `pages/reserves.tsx`. 360 px: Karten untereinander, Knöpfe umbrechend, min. 48 px.

## Vorbild
Eigenes Muster F4a-ii/F4c-i (Wiederöffnen mit zweiter Person): gleiche Zustandswörter, `mine`, „Zurückziehen/Bestätigen/Ablehnen“. Einstieg wie die Hinweise der Kasse (Restore-Banner): Hinweisleiste oben im Kassenbuch.

## Festlegungen (nach Empfehlung)
- **Hinweis bei nur einer Person allgemein:** Das Modul kennt aus dem Kern nur Rollen-Kennung und -Name (`coredir.Role`), weder Mitglieder je Rolle noch Rechte; `core.members.read` fehlt im Manifest. Text: „Schalte es nur ein, wenn mindestens eine zweite Person das Recht ‚Buchen‘ oder ‚Bestätigen‘ hat. Sonst bleibt jeder Storno liegen und verfällt nach 7 Tagen. Ausschalten geht jederzeit.“
- **Benachrichtigung abgetrennt:** braucht eine neue Art in `provides.notifications`, Senden im Backend beim Antrag und danach `oidc-client set` durch die Administration; Empfänger kann nur die Benachrichtigungsrolle sein (kein Empfänger „Recht“ im Kern). Das ist keine reine Lese-Änderung.
- Kein neuer Menüeintrag (vier Einträge reichen am Handy); Einstieg über Hinweisleiste und Kennzeichen, Route unter `also` von „Kassenbuch“.
- Buchungsangaben per `GET /api/entries/{id}` je Karte statt neuer Felder an `/api/approvals`; „Erledigt“ in 20er-Schritten hält die Zahl der Abrufe klein.
- Wörter: „Freigabe“, „Bestätigen“, „Ablehnen“, „Zurückziehen“, Zustände „Wartet“, „Bestätigt“, „Abgelehnt“, „Zurückgezogen“, „Abgelaufen“.

## Entscheidungen für den Maintainer
1. **Schalter wird jetzt für `finanzen.einrichten` erreichbar, Ausschalten frei und protokolliert** (am 2026-11-30 für F4d-i entschieden; Ausschalten als Freigabe kommt mit F4d-ii). Empfehlung: so lassen, der Ausschalten-Dialog nennt das Prüfprotokoll. Bau kann beginnen.

## Später
- Backlog-Zeile: `- [ ] Finanzen F4d-v: Benachrichtigung „Freigabe wartet“ – neue Art finanzen.approval in provides.notifications, beim Storno-Antrag an die Benachrichtigungsrolle (ohne Namen, Betrag und Grund, Link auf /approvals, Schlüssel je Freigabe), Hinweis auf erneutes oidc-client set in README/Hilfe – nach F4d-iii (≤ 8 AK)`
- Wiederöffnungs-Anträge zusätzlich auf der Seite „Freigaben“ (nach F4d-ii, wenn alle Aktionen dort liegen).
