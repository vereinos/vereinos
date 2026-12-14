## Runde 1
Status: FERTIG (nur Teil 3a, AK 1–12; Teil 3b, AK 13–24, bleibt laut Auftrag für den Folgejob nach dem Merge von 2a)
Commits: bb5cba1ad Add "Who may do what?" overview and module people section
Geändert:
- `web/app/src/lib/who-may-what.ts` (neu): reine Logik `buildOverview`, `modulePeople`, `departmentAndAbove`, `originText`, Pfad `WHO_MAY_WHAT_PATH`.
- `web/app/src/lib/who-may-what.test.ts` (neu): AK 1 und AK 8 (Zellen direkt/Gruppe/Abteilung, Gesperrte und Gäste gezählt statt gezeigt, Bereichsfilter mit Oberabteilungen, Modulzuordnung über die Katalog-Modulgruppe).
- `web/app/src/pages/who-may-what.tsx` (neu): Seite `/verwaltung/wer-darf-was` mit Tabelle (`th scope`), Handy-Liste (< 600 px per CSS), Funktionskopf klappt „… kann:“ mit `RightSentenceList` auf, Kennungen nur unter „Details“, Filter `?abteilung=`, Zählzeilen ohne Namen, Drucken mit Vereinsname, „Stand: …“ und „Nur für den internen Gebrauch“.
- `web/app/src/pages/who-may-what.test.tsx` (neu): AK 2–7 inkl. Request-Zählung, Forbidden-Fälle, Links, Kennungs-Suche außerhalb „Details“, Druckinhalte, Englisch.
- `web/app/src/components/module-people.tsx` (neu) + Test: Abschnitt „Wer arbeitet damit?“ (AK 8–10).
- `web/app/src/components/module-detail.tsx`: bindet den Abschnitt ein (vor „Vorgeschlagene Funktionen“), Abschnitt der Vorschläge bekommt den Anker `#funktionsvorschlaege`.
- `web/app/src/components/forbidden.tsx`: optionale Prop `text` für den spezifischen Grund.
- `web/app/src/app.tsx`: Route unter `RequireRight anyOf=[core.roles.read]`.
- `web/app/src/pages/roles.tsx`, `people.tsx`: Link „Wer darf was?“ nur bei `roles.read` + `accounts.read`; `people.test.tsx` zählt den zusätzlichen 48-px-Link.
- `web/app/src/index.css`: `[data-print-overview]` in die vorhandenen Druckregeln (Navigation weg, dunkel auf hell, Tabellenlinien).
- `web/app/src/locales/de.json`, `en.json`: nur neue Namensräume `whoMayWhat.*` und `modulePeople.*` (eingefügt vor `inboxAdmin`, nicht am Dateiende).
- `docs/hilfe/de|en/wer-darf-was.md` (neu, 29 Zeilen), `lib/help.ts` (`HELP_PAGES`), `docs/hilfe/hilfe_test.go` (erwartete Seitenliste), je ein Satz in `personen.md` und `module.md` (an bestehende Zeilen angehängt, `module.md` bleibt bei 60 Zeilen).
- `web/e2e/flows/core/wer-darf-was.spec.ts` (neu): AK 12.
Prüfungen: Kein volles `./scripts/check` (Maschine ausgelastet, laut Auftrag gezielt): vitest web/app komplett grün (120 Dateien, 2885 Tests), `pnpm typecheck` in web/app und web/e2e grün, `i18ncheck` grün, `go test ./docs/...` grün. Nicht gelaufen: `./scripts/browsercheck --core` und die E2E-Flows (Docker) – AK 6 (Browsercheck) und AK 12 (Ausführung) sind damit nur geschrieben, nicht ausgeführt.
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- AK 2 „je ein Aufruf von `/roles`“: `GET /api/v1/roles?holders=1` liefert die Funktionen samt Rechten schon mit (`core/internal/roles/http.go`), deshalb gibt es keinen zweiten `/roles`-Aufruf; der Test prüft genau einen `?holders=1`, einen `/accounts`, höchstens je einen `/departments`/`/groups` und null einfache `/roles`. Zusätzlich lädt die Seite den Rechtekatalog (`/roles/rights`) für die „kann:“-Sätze.
- Ohne `accounts.read` macht die Seite gar keinen Datenaufruf und zeigt `Forbidden` mit „Diese Übersicht braucht das Recht, Zugänge zu sehen.“; ohne `groups.read` wird `/groups` nicht gefragt („über eine Gruppe“).
- Zählzeilen: „weitere Zugänge“ = reguläre Zugänge ohne Zeile (ohne Funktion oder gesperrt), „Gäste“ = `kind=guest`. In der Abteilungsansicht entfallen die Zählzeilen, weil sie sich auf den ganzen Verein beziehen.
- Druck/Datensparsamkeit: Kopfzeile (Vereinsname aus `useSettings().club`, kein zusätzlicher Request) und Hinweis sind `hidden print:block`; Knöpfe, Filter, aufgeklappte „kann:“-Bereiche, Details und Zählzeilen sind `print:hidden`. Auf Papier stehen nur Anzeigename, Funktion, Herkunft, Abteilung. Tab-Titel immer „Wer darf was? – VereinOS“, auch mit Abteilungsfilter.
- Modulabschnitt: Antwortet der Kern 403/404 (z. B. älterer Kern), verschwindet der Abschnitt still statt eines Fehlers – so bleiben die bestehenden Modultests ohne Stub für `?holders=1` unverändert grün. Netzwerkfehler zeigen einen Hinweis mit „Erneut versuchen“. „Noch niemand …“ greift, wenn außer der Administration keine Funktion Rechte im Modul hat; der Link zeigt auf `#funktionsvorschlaege` (Abschnitt der Vorschläge auf derselben Seite) oder, ohne Vorschläge, auf die Funktionen-Seite. Ohne `accounts.read` steht „N Personen“ (alle Inhaber, da Zustände nicht bekannt sind).
- E2E spielt Inhaber und Zugänge per `page.route` (wie `rollen-gruppen.spec.ts`), damit parallel laufende Projekte am selben Kern nichts Verändertes lesen; „Bert über eine Gruppe“ nutzt die echte Gruppe `GROUPS.manual` des Set-ups mit der gespielten Funktion „Schriftführung“.
- Auf dem Handy gibt es kein Aufklappen von „kann:“ (nur die Liste, wie in der Spec beschrieben).

## Runde 2
Status: FERTIG (weiterhin nur Teil 3a)
Commits: a51d0a8d9 Who may do what: review fixes (panels, phone, print, a11y)
Geändert:
- `web/app/src/pages/who-may-what.tsx`: „… kann:“-Bereiche stehen jetzt über der Tabelle bzw. Liste. Beim Öffnen bekommt ihre Überschrift den Fokus (`tabIndex=-1`, sichtbarer Ring), sie wird dadurch sichtbar und vorgelesen. „Schließen“ klappt zu und gibt den Fokus an den auslösenden Knopf zurück. In der Handy-Liste ist jede Funktion ein Knopf (`aria-expanded`/`aria-controls`, min. 48 × 48 px). Der Tabellencontainer ist `role="region"` mit `aria-label`, `tabIndex=0` und sichtbarem Fokus. Jede zweite Zeile hat `bg-surface-container-low` (im Druck transparent). Im Druck brechen Namen nur noch mit `wrap-break-word` statt `wrap-anywhere`. Der Spaltenkopf-Knopf hat `min-w-12`. Im Druck gibt es eine Summenzeile ohne Namen (`data-print-counts`). `/departments` wird nur mit `members.read` oder `departments.write` (irgendwo) gefragt.
- `web/app/src/components/module-people.tsx`: `/departments` mit derselben Rechteprüfung. Rechte werden nach 3 Sätzen mit „und N weitere Rechte“ gekürzt.
- `web/app/src/components/module-detail.tsx`: Der Anker `#funktionsvorschlaege` liegt jetzt auf der Überschrift (`tabIndex=-1`, sichtbarer Fokusring) statt auf der Section mit `outline-hidden`.
- `web/app/src/index.css`: `@page wide { size: landscape }`, gesetzt über `body:has([data-print-overview]) { page: wide }`. Benannte Seite am body, damit kein Seitenumbruch vor der Übersicht entsteht.
- `web/app/src/app.tsx`: neue Importe ans Ende der lib- bzw. pages-Blöcke verschoben (nach `@/lib/roles` bzw. `@/pages/unsubscribe`).
- `locales/de.json`, `en.json`: `modulePeople.empty` präzisiert, `modulePeople.rightsMore_*` und `whoMayWhat.close` neu, `whoMayWhat.listItem` entfernt (nicht mehr benutzt).
- `docs/hilfe/de|en/wer-darf-was.md`: Aufklappen über der Tabelle, Schließen, seitliches Verschieben per Pfeiltasten, Tippen auf dem Handy, Querformat und Zahlen auf Papier, Kürzung der Rechte am Modul. Weiterhin je 29 Zeilen.
- Tests: `who-may-what.test.tsx` (Fokus und Position der Bereiche, Schließen mit Fokus zurück, Antippen in der Handy-Liste, Region, Druck-Summenzeile, kein `/departments` ohne Recht), `module-people.test.tsx` (kein `/departments` ohne Recht, „und 2 weitere Rechte“, neuer Leertext, Anker auf h2), E2E-Flow auf die neue Listenstruktur und Fokus beim Antippen angepasst.
Prüfungen: Kein volles `./scripts/check` (laut Auftrag gezielt). vitest für who-may-what (lib+page), module-people, people, vocabulary, module-detail und modules: grün. `tsc --noEmit` in web/app und web/e2e: grün. `i18ncheck` web/app: grün (de 100 %). `go test ./docs/...` (Hilfe, 60-Zeilen-Limit): grün. Nicht gelaufen: browsercheck und E2E (Docker).
Review-Punkte:
- UX 1 (mittel, „kann:“ nicht sichtbar): behoben. Der Bereich steht über der Tabelle, die Überschrift bekommt den Fokus (scrollt hin und wird angesagt).
- UX 2 (mittel, Handy): behoben. Funktionen in der Liste sind antippbar und öffnen denselben Bereich. Der Einleitungssatz stimmt damit überall und bleibt unverändert.
- UX 3 Leertext: behoben („Noch keine Funktion hat Rechte in diesem Modul. Die Administration darf hier alles.“).
- UX 4 Aufzählung kürzen: behoben (3 Sätze + „und N weitere Rechte“).
- UX 5 Zählzeilen im Druck: behoben, eine Summenzeile ohne Namen.
- UX 6 leere Zellen: behoben mit Zeilen-Tönung per Token. Einen sichtbaren „seitlich verschieben“-Hinweis gibt es nicht, weil ohne Messung nicht bekannt ist, ob die Tabelle überläuft. Der Hinweis steht stattdessen in der Hilfe.
- UX 7 Hilfe: angeglichen.
- UI 1 (mittel, Scroll-Container): behoben (`role="region"`, `aria-label`, `tabIndex=0`, `focus-visible`-Ring).
- UI 2 Ansage beim Öffnen: behoben über den Fokus auf die Überschrift des Bereichs.
- UI 3 verwaiste Panels unter 600 px: behoben, die Handy-Liste hat eigene Schalter, und jeder Bereich hat „Schließen“.
- UI 4 Druck: Querformat über eine benannte `@page` (Chromium/Firefox unterstützen `page:`; die Annahme des Reviews, `@page` je Ansicht gehe nicht, trifft damit nicht zu). Dazu `print:wrap-break-word`.
- UI 5 `min-w-12`: behoben.
- Security 1: behoben, Testfälle in beiden Testdateien.
- Code 3 Importreihenfolge: behoben (die Liste ist auf main nicht streng alphabetisch, deshalb ans Blockende).
- Code 4 Anker-Fokus: behoben, Fokus auf der Überschrift mit sichtbarem Ring.
- Code 1 (E2E/Browsercheck ausführen) und Code 2 („N Personen“ ohne `accounts.read`): nicht Teil dieser Runde. Ausführung braucht Docker, Punkt 2 ist akzeptiert.
Hinweise für Reviewer:
- Der Fokus springt beim Öffnen auf den Bereich über der Tabelle. Wer mehrere Funktionen nacheinander öffnet, kommt über „Schließen“ oder Umschalt-Tab zurück. Die Bereiche stehen in Spaltenreihenfolge, ein neuer kann also zwischen bestehenden erscheinen.
- `@page wide` bitte im Browser-Druck einmal ansehen (Querformat, keine leere erste Seite).

## Merge mit main
Commit: b90270897 Merge branch 'main' into factory/personen-uebersichten-d4e0
Konflikte (Ursache: Welle 2a, Hilfe „person-einrichten“, auf main):
- `docs/hilfe/{de,en}/personen.md`: Einleitungsabsatz zusammengeführt – Assistenten-Satz samt Verweis auf „Person einrichten“ und „Später“ von main, danach unser Satz zu „Wer darf was?“. 39 Zeilen (Limit 60).
- `docs/hilfe/hilfe_test.go`, `web/app/src/lib/help.ts`: Seitenliste enthält jetzt `person-einrichten` und `wer-darf-was`.
Prüfungen: `go test ./docs/hilfe/` grün, vitest help/vocabulary (3 Dateien, 22 Tests) grün, `pnpm typecheck` grün, i18ncheck grün. Volles `./scripts/check` macht der Aufrufer.
