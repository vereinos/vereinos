# Vereinsstruktur Teil 3b-ii: Struktur auf der Transport-Seite und im Web-Terminal bestätigen

## Ziel
Seit Teil 3b-i plant der Kern Abteilungen, Beitragsarten, Gruppen und Bindungen Rolle → Gruppe, aber niemand kann sie anwenden. Seite und Web-Terminal enden mit `confirmation_required`, also muss die Struktur weiter von Hand nachgebaut werden. Danach zeigt *Verwaltung → Transport* die Struktur-Schritte und Hinweise. Jeder Schritt mit Reichweite wird mit der Zahl vom Server bestätigt („wirkt für N Personen“), danach wird angewendet. Dieselbe Bestätigung erscheint neben dem Web-Terminal für `vos stand apply`.

## Umfang
- **lib/transport.ts:** `PlanStep` bekommt die Struktur-Felder aus `stepJSON` (`department`, `fee_type`, `group`, `parent`, `group_kind`, `rule`, `reach`, `confirm`). `toPlan` prüft sie streng (Schlüssel `^[a-z0-9-]{1,64}$`, `reach` ganze Zahl ≥ 0, `confirm` nur bei `reach`). `structureStepsOf(plan)`, neue `NOTE_CODES` (`department_moved`, `group_kind_differs`, `key_missing`, `binding_only_current`, `binding_admin`, `binding_role_missing`). `planTransport(text, {withDepartments})` und `applyTransport(text, planId, {withDepartments, confirmReach})`: `confirm_structure` geht genau dann mit, wenn der Plan Struktur-Schritte hat, `confirm_reach` enthält nur Paare `confirm → reach` aus dem zuletzt geladenen Plan. 409 `confirmation_required` mit `reach` wird wie `plan_changed` behandelt: Plan neu laden, Kästchen leeren, Hinweis zeigen. `StoredTransport` merkt sich `withDepartments`.
- **admin-transport.tsx (Plan-Schritt des Assistenten):** Schalter „Abteilungen und Beitragsarten mitnehmen“ (Standard aus, plant beim Umschalten neu). Abschnitt „Vereinsstruktur“ mit Schritten in der Plan-Reihenfolge, Namen über `roleName` (maskiert), Regeln als Schlüssel. Hinweise je Code mit Text und Handlungsempfehlung. Jeder Schritt mit `reach` hat ein Kästchen „Wirkt für N Personen – bestätigt“ (Plural über i18n, 0 = „noch niemand“). Bei einer Bindung mit sensiblem Recht steht eine Warnung dabei, wie in `reach-confirm-dialog`. „Freigeben“ bleibt aus, bis alle Kästchen gesetzt sind. Der Freigabe-Dialog nennt die Zahl der Struktur-Schritte (`confirmDetail` erweitert). `role:<id>` (sensibles Recht an Regelgruppe) wird ebenso bestätigt. Die alten Texte „im Rollen-Editor bestätigen“ entfallen.
- **Rechte auf der Seite:** Der Download-Knopf für den eigenen Stand verlangt zusätzlich `core.groups.read`. Antwortet `plan`/`apply` mit `403` und `rights: ["core.groups.read"]`, steht ein eigener Text da („Dieser Plan zeigt die Vereinsstruktur; dafür brauchst du das Recht ‚Gruppen lesen‘“). `roles_forbidden` mit `rights` nennt die fehlenden Rechte mit den Namen aus dem Rollen-Editor. Fehlercodes `structure_conflict`/`structure_invalid` bekommen Texte ohne Shell-Verweis („Wer den Server betreut, findet den Schritt im Protokoll des Kerns“).
- **Web-Terminal-Bestätigung:** `terminal.Action` bekommt `WithDepartments` und `Structure []StructureStep` (Art, Schlüssel, Regel, `reach`, `confirm`, maskierter Name, keine Personen). `transport.ask` füllt beides. Der Kern lehnt Pläne mit Bestätigungsbedarf im Terminal nicht mehr vorab ab. Die Bestätigung im Browser (`readAction`) nimmt für `transport` zusätzlich `confirm_structure` und `confirm_reach` an. `RunConfirmed` plant mit `WithDepartments` aus der Action neu, prüft `check` und dann `plan.confirmed(...)`, sonst `409 confirmation_required`. `lib/terminal.ts` (`parseConfirm` mit Grenzen wie `MAX_ROLE_STEPS`/200 Struktur-Schritte) und `terminal-confirm-dialog.tsx` zeigen dieselbe Liste mit Kästchen über eine gemeinsame Komponente `components/transport-structure.tsx`.
- **CLI-Texte (`core/cmd/vos/stand_apply.go`, `stand.go`):** `confirmation_required` und die Zeile unter Struktur-Schritten verweisen jetzt auf die Bestätigung im Browser neben dem Terminal statt auf Handarbeit. `structure_*` ohne `journalctl`, mit „ask whoever runs the server“. Goldens anpassen.
- **Texte:** Transport-Texte „gebunden“ → „verbunden“ (de), „bound“ → „linked“ (en), wo es um Rolle↔Gruppe geht. Alle neuen Texte in `web/app/src/locales/{de,en}.json`.
- **Hilfe:** neue Seite `docs/hilfe/{de,en}/transport-struktur.md` (≤ 60 Zeilen: Schalter, Schritte, Hinweise, Reichweite bestätigen, was nie transportiert wird). Link aus `transport.md` (#plan). `docs/stand.md`: Kasten „Heute nur planen“ und Abschnitt „Noch nicht in der Oberfläche“ ersetzen. `docs/terminal.md`: Bestätigung mit Struktur.
- **Browserprüfung:** `web/e2e/flows/core/transport.spec.ts` um einen Plan mit Struktur-Schritten, Hinweisen und `reach` erweitern (360 px/Desktop, hell/dunkel, axe).
- Annahme: Keine Auswahl einzelner Schritte, freigegeben wird der ganze Plan. Keine Migration, kein neues Recht.

## Nicht im Umfang
- `vos stand apply --confirm` (Bestätigung in der Shell): **nicht gebaut, auch nicht „Später“.** `vos stand apply` läuft nur im Web-Terminal und wird immer im Browser daneben bestätigt. Dort zeigt dieser Job je Schritt die Reichweite mit Kästchen und dem Recht `core.transport.apply`. Eine zweite, getippte Bestätigung in der Shell wäre ein schwächerer Weg zum selben Ziel und müsste Reichweiten aus der Terminal-Ausgabe zurücksenden.
- Verschieben von Abteilungen, Entfernen von Bindungen, Löschen, Wechsel der Gruppenart.
- Schreibtisch-Karte, Hostname-Anzeige, gemeinsame Dialog-Komponente bei 32 Schritten (Backlog „Später aus transport-oberflaeche/anwenden“).

## Akzeptanzkriterien
1. `toPlan` liest einen Plan mit allen sieben Struktur-Schritt-Arten und allen sechs Hinweisen. Es lehnt ungültige Schlüssel, negative oder gebrochene `reach`, `confirm` ohne `reach` und unbekannte Schritt-Arten mit `invalid_response` ab (vitest, tabellengetrieben).
2. Seite: Ein Plan mit `role_group_bind` (`reach` 3) und `group_update` (`reach` 0) zeigt „Wirkt für 3 Personen“ und „Wirkt noch für niemanden“. „Freigeben“ ist erst aktiv, wenn beide Kästchen gesetzt sind. `apply` sendet `confirm_structure: true` und `confirm_reach` genau `{"r@g":3,"group:g":0}` (vitest prüft den Body).
3. Der Schalter „Abteilungen mitnehmen“ plant mit `with_departments: true` neu, und `apply` sendet denselben Wert. Ohne Schalter erscheint `key_missing` mit Text und Verweis auf den Schalter.
4. Jeder der sechs Struktur-Hinweise hat einen Text in de und en und eine Handlungsempfehlung. Ein i18n-Test findet keinen fehlenden Schlüssel.
5. Antwortet `apply` mit `409 plan_changed` oder `409 confirmation_required` mit `reach`, lädt die Seite den Plan neu, leert alle Kästchen und zeigt den Hinweis „Der Plan hat sich geändert“. Sie sendet nie eine Zahl, die nicht aus dem aktuellen Plan stammt.
6. Ohne `core.groups.read`: Der Download-Knopf fehlt, und ein `403` bei Plan oder Anwenden zeigt den eigenen Text mit dem Rechtenamen, keinen allgemeinen Fehler. `roles_forbidden` mit `rights: ["core.groups.write"]` nennt „Gruppen bearbeiten“.
7. Web-Terminal (Go-Test): `vos stand apply --with-departments` für einen Plan mit Bindung öffnet eine Bestätigung (202, kein 409). Die Nachricht an den Browser enthält `structure` mit `reach`/`confirm` und keine Personen-IDs. Bestätigen ohne passendes `confirm_reach` ergibt `409 confirmation_required` ohne Änderung, mit passendem werden Struktur und Bindung angelegt (`source=transport`). Ändert sich die Reichweite dazwischen, kommt `plan_changed`.
8. `terminal-confirm-dialog` zeigt Struktur-Schritte mit Kästchen. „Bestätigen“ bleibt aus, bis alle gesetzt sind. `parseConfirm` lehnt eine Struktur-Liste über der Grenze oder mit ungültigen Feldern ab (vitest).
9. Texte: Keine Transport-Zeichenkette in de.json enthält noch „gebunden“ für Rolle↔Gruppe. `vos stand apply` nennt bei `structure_conflict`/`structure_invalid` kein `journalctl`, und `confirmation_required` verweist auf die Browser-Bestätigung (Goldens).
10. Hilfe `transport-struktur.md` gibt es in de und en mit ≤ 60 Zeilen, `transport.md` verlinkt sie, und `hilfe_test` ist grün. `docs/stand.md` enthält keinen Satz „noch nicht anwenden“ mehr.
11. `./scripts/browsercheck --core` deckt den Struktur-Plan auf der Transport-Seite ab: 360 px und Desktop, hell und dunkel, keine axe-Verstöße, keine CSP-/Konsolenfehler. Lange Schlüssel und Namen brechen um.
12. `./scripts/check` ist grün.

## Sicherheit & Datenschutz
- Reichweite und Bestätigungsschlüssel kommen nur vom Server. Der Client spiegelt sie und rechnet nie selbst. Der Kern prüft `plan_id` und `confirmed` in der schreibenden Transaktion (3b-i), auch beim Terminal-Weg.
- Angezeigt werden nur Organisationsdaten (Schlüssel, maskierte Namen, Rollen-IDs) und Zahlen, nie Personen. Namen aus der Datei laufen durch `roleName` bzw. dieselbe Maskierung und landen nicht in Logs. Der Terminal-Weg loggt nur Zähler.
- Rechte unverändert: `core.transport.apply` mit frischer Bestätigung bzw. Browser-Bestätigung neben dem Terminal, dazu `core.groups.read` zum Lesen sowie die Schreibrechte und Eskalationsregeln aus 3b-i. Die Seite bleibt im Bereich `transport` (nur am Computer).
- Keine neue Datenart, keine Löschfrist. sessionStorage enthält wie bisher nur Plan-Bezug und den Schalter, keine Bestätigungen. Nur Kern betroffen, kein Modul.

## Bedienung
- Der Assistent bleibt wie gehabt (Datei → Plan → Freigabe → Fortschritt) mit „Später“/„Jetzt nicht“. Der Abschnitt „Vereinsstruktur“ steht im Plan-Schritt nach den Rollen. Jedes Kästchen ist ein beschriftetes Formularfeld, die Warnung nutzt die Warnfarbe aus Material-3-Tokens, und der Hilfe-Link führt zu `transport-struktur`.
- Alle Texte über i18n (de + en), mit Pluralformen für „Person/Personen“.

## Vorbild
SAP-Transportwesen: Customizing-Import mit Bestätigung. Hier übernehmen wir die eigene Reichweiten-Bestätigung aus dem Rollen-Editor (`reach-confirm-dialog`): die Zahl vom Server, Bestätigung je Wirkung, bei Abweichung neu fragen.

## Später
- Verschieben von Abteilungen und Entfernen von Bindungen per Transport.
- Auswahl einzelner Struktur-Schritte statt des ganzen Plans.
