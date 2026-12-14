# Build personen-aendern-4da8

## Runde 1
Status: FERTIG (Teil 2b, AK 19–26 der Spec `personen-assistent-42f3`)

Commits: 9e7637744 Add the assistant "Funktion und Zugang ändern" for existing people

Geändert:
- Neu:
  - `web/app/src/lib/person-change.ts` mit Test: Ist-Stand (`Current`), Plan der Differenz (`planChange`), Rollen danach, Neuausstellung der Einladung, eigener Verlust (`ownLoss`), Vorher/Nachher-Markierung (`compareEntries`), Entwurf `vos.personChange` im sessionStorage. Ohne React.
  - `web/app/src/pages/person-change.tsx` mit Test: Seite unter `/verwaltung/personen/:id/aendern`. Sie nutzt dieselben Schrittkomponenten, startet bei Schritt 2 und zeigt Schritt 1 als erledigt mit Namen.
  - `components/person-wizard/step-compare.tsx`: Schritt 5 „Vorher / Nachher“ in zwei Spalten, „neu“/„entfällt“ als Text und Symbol, „… darf dann:“ über `RightsBody`/`useReasonText`, Kasten zum Selbst-Entzug mit Pflicht-Häkchen.
  - `web/e2e/flows/core/person-aendern.spec.ts`: Kassenwart → Kassenprüfung mit Vorher/Nachher und Passkey, danach Prüfung der Personenseite.
- Geändert, nur additiv und modus-getrennt:
  - `step-roles.tsx`: optionale Props `fixed` (bleibt, mit Grund) und `via` („über Gruppe X“, angehakt, nicht abwählbar). Ohne die Props verhält sich der Schritt wie bisher.
  - `step-access.tsx`: optionale Prop `choices`. Bei einer Neuausstellung gibt es nur Mail oder Link.
  - `step-where.tsx`: Gruppenkarten als `GroupChoice` herausgelöst. Der Ändern-Assistent nutzt sie ohne Abteilungsauswahl.
  - `lib/person-wizard.ts`: `runTasks` ist generisch und hat einen optionalen Schlüssel. Bestehende Aufrufe bleiben unverändert.
  - `pages/person-wizard.tsx` ist **nicht** angefasst (wegen Job 3b).
- Einstieg und Route:
  - `components/person-access.tsx`: Knopf „Funktion und Zugang ändern“ im Bereich Funktion und Zugang, in jedem Zustand. Er erscheint nur mit `core.roles.write` und nicht bei ausgetretenen Personen.
  - `app.tsx`: neue Route hinter `RequireRight core.roles.write`.
- `lib/auth-context.tsx`: Abmelden und eine neue Anmeldung löschen auch `vos.personChange`. Test dazu in `desktop-only.test.tsx`.
- Locales de/en: neuer Namensraum `personChange.*`. Titel und gemeinsame Texte kommen weiter aus `personWizard.*`.
- Hilfe:
  - `docs/hilfe/{de,en}/person-einrichten.md`: Abschnitt „Ändern“ `{#aendern}`, je 51 Zeilen.
  - `personenseite.md` (de/en) verweist darauf.
  - `hilfe_test.go` kennt den Anker.

Prüfungen (Absprache: kein volles ./scripts/check):
- vitest web/app komplett: 121 Dateien, 2935 Tests, grün. Darin `vocabulary.test.ts`, `person-change.test.tsx` (14) und `person-change.test.ts` (20).
- `tsc` web/app und web/e2e: grün.
- `go test ./docs/hilfe`: grün.
- i18ncheck: Exit 0.
- `gofmt -l docs core`: leer.
- Nicht gelaufen:
  - Die E2E-Flows, weil kein Browserlauf möglich war.
  - `./scripts/browsercheck --core`.
  - Das volle `./scripts/check` (übernimmt der Orchestrator).
- Kern: keine Änderung, also kein Go-Test im Kern nötig.

Review-Punkte: – (Runde 1)

Abdeckung der AK:
- 19: Der Knopf auf der Personenseite öffnet Schritt 2 mit Gruppen, direkten Funktionen und Funktionen mit Abteilung. Die Abteilung steht nur zum Lesen da, mit Link „Abteilung ändern“. Getestet.
- 20: Funktionen über Gruppen sind angehakt und deaktiviert und tragen „über Gruppe X“, auch für Gruppen mit Regel. Wer die Gruppe in Schritt 2 verlässt, gibt die Karte frei. Getestet.
- 21: Vorher/Nachher mit „neu“/„entfällt“ als Text und Symbol, getestet. Ohne Änderung heißt der Knopf „Nichts geändert“ und ist `aria-disabled`, mit Grund in `aria-describedby`.
- 22: Es wird nur die Differenz geschrieben. Ein Plan braucht genau ein `confirm()`, Gruppen allein keines. Beim Teilfehler zeigt die Seite ✓/✗/offen. „Erneut versuchen“ lädt den Ist-Stand neu und schreibt nur den Rest. Getestet: keine doppelte Gruppe, kein zweites `confirm`.
- 23: Die einzige aktive Administration ist als feste Karte deaktiviert und nennt den Grund; auch „Keine besondere Funktion“ nimmt sie nicht weg. Antwortet der Kern `409 last_admin`, steht der Text „Nicht entzogen: …“ am Schritt. Getestet.
- 24: Wer sich selbst etwas nimmt, auch über eine verlassene Gruppe, sieht in Schritt 5 „Du nimmst dir selbst: …“. Der Knopf bleibt aus, bis das Häkchen gesetzt ist. Nach dem Speichern lädt die Seite neu, wie `account-roles`. Getestet.
- 25:
  - Eingeladene Person: Der Ist-Stand sind die Funktionen der Einladung. Ändern sie sich, muss man in Schritt 4 Mail oder Link wählen, und ein neues `POST …/invites` mit den neuen Funktionen geht raus. Der Kern ersetzt dabei die offene Einladung (`invite.revoke` mit `reason=replaced`). Getestet.
  - Ändern sich nur Gruppen, bleibt die Einladung.
  - Gesperrter Zugang: Schritt 3 zeigt nur einen Hinweis mit dem Weg über „Weitere Aktionen“ zum Entsperren, Schritt 4 ebenso. Getestet.
- 26: E2E-Spec geschrieben und `tsc` grün, aber nicht ausgeführt. Der Hilfe-Abschnitt „Ändern“ ist da.

Hinweise für Reviewer:
- **Alte Einladung widerrufen.** Der Assistent ruft `revokeInvite` nicht selbst auf. `createInvite` ersetzt im Kern die offene Einladung derselben Person in einer Transaktion (`auth/invite.go`, Protokoll `invite.revoke` `replaced`). Ein eigener Widerruf vorab würde die Person ohne Einladung lassen, wenn das neue Erzeugen scheitert. Es gibt nur die vorhandenen Server-Prüfungen: `rolereach`, frische Bestätigung und `core.roles.write`.
- **Feste Karten.** Fest sind die letzte Administration, Funktionen, die man nicht entziehen darf (`onlyAdmin`/`missingRights`), und Funktionen, die mehrfach vergeben sind (zum Beispiel für zwei Abteilungen). Die mehrfachen ändert man einzeln auf der Personenseite, weil die Karte nur eine Abteilung je Funktion kennt. Die letzte Administration erkennt die Oberfläche wie `account-actions`: direkte Inhaber unter den aktiven Zugängen. Der Kern entscheidet trotzdem.
- **Karten mit Abteilung.** Eine Funktion, die die Person heute für eine Abteilung hat, bekommt im Ändern-Modus die Abteilungsauswahl (`scoped: true`), auch wenn sie keine Vorlage ist. Ein Wechsel der Abteilung wird zu PUT neu und DELETE alt.
- **Reihenfolge.** Erst Vorlagen, dann Gruppen, dann Vergeben vor Entziehen, dann die Einladung. Vergeben zuerst, damit ein Tausch den Verein unterwegs nie ohne Administration lässt.
- **Ohne Zugang.** Bei einer Person ohne Zugang läuft Schritt 4 wie in 2a, nur ohne Abfrage der Mail-Adresse, weil die Person schon existiert und `inviteMailStatus(member)` gilt. Mit „Noch keinen Zugang einrichten“ werden gewählte Funktionen nicht gespeichert; Schritt 4 sagt das.
- **Handy.** `useDesktopOnly('roles')` zeigt in Schritt 3 den Hinweis. Die Funktionen bleiben dann unverändert; Gruppen gehen.
- **Grenze 10.** `MAX_INVITE_ROLES` begrenzt die Karten auch im Zustand „Zugang ja“. Für Konten mit mehr als 10 direkten Funktionen wäre das zu streng. Das betrifft kaum jemanden; ich habe es nicht eigens getrennt.
- **Entwurf.** Er enthält nur Mitglieds-ID, Schritt, Gruppen-IDs, Funktions-IDs und die Wahl des Zugangs; Namen, Adresse und Link nie. Er gilt nur für dieselbe Person. Abmelden und eine neue Anmeldung löschen ihn.

## Runde 2
Status: FERTIG
Commits: b5331068b Person change: retry writes only the confirmed plan
Geändert:
- `web/app/src/lib/person-change.ts` – `retryPlan` (nur Aufgaben aus dem gezeigten Plan, sonst null), `rebaseDraft` (Entwurf auf heutigen Stand, `base` im Entwurf), `planChange(..., own)` mit Reihenfolge Entziehen→Vergeben für fremde, Vergeben→Entziehen fürs eigene Konto, `ownLoss` mit `roleKey` und Rückgabe `RoleChoice[]`.
- `web/app/src/pages/person-change.tsx` – Wiederholung: frischer Stand → Entwurf rebasen → `retryPlan`; bei mehr als bestätigt zurück zu Schritt 5 (Shown/Done/Bestätigung/Selbst-Häkchen zurückgesetzt, Fehlertext + Hinweis „inzwischen geändert“). Gemerkter Entwurf wird beim Fortsetzen rebased, Hinweis bei Abweichung. Links „Abteilung ändern“/„Zur Personenseite“ sichern den Entwurf; Link zur Personenseite bei gesperrtem Zugang (Schritt 3 und 4). Hinweis, wenn `roles.read`/`groups.read` fehlen. Knopf ohne Änderung heißt „Änderungen speichern“ (ausgegraut, Grund sichtbar darunter).
- `web/app/src/components/person-wizard/step-compare.tsx` – Vorher/Nachher-Listen mit `aria-labelledby`, Selbst-Entzug als `role="group"`, Kontrollkästchen `aria-describedby` auf die Warnung, `wrap-anywhere` an der h2.
- `web/app/src/components/person-wizard/step-roles.tsx` – bei reinen Gruppenrollen Zusatz „Abwählen kannst du sie nur über die Gruppe in Schritt 2.“
- `web/app/src/lib/person-wizard.ts`, `pages/person-wizard.tsx`, `lib/person-wizard.test.ts` – `runTasks` ohne unsicheren Cast, `keyOf` Pflicht.
- `web/app/src/locales/{de,en}.json` – Texte laut UX-Review; `check.unchanged` entfernt; neue Schlüssel `changedMeanwhile`, `check.changedMeanwhile`, `roles.viaOnly`, `roles.hintsHidden`.
- `docs/hilfe/{de,en}/person-einrichten.md` – Passkey kurz erklärt, Verhalten bei zwischenzeitlicher Änderung und bei „Später“.
- Tests: `lib/person-change.test.ts` (retryPlan, rebaseDraft, Reihenfolge eigen/fremd, ownLoss mit Abteilung), `pages/person-change.test.tsx` (Wiederholung mit zwischenzeitlich entzogener und vergebener Funktion, Wiederholung nach eingelöster Einladung → zurück zu Schritt 5 mit zweiter Bestätigung, eigene Reihenfolge, Entwurf-Rebase, Abteilungslink sichert Entwurf, aria-Prüfungen).
Prüfungen: kein volles ./scripts/check (Absprache). Gezielt grün: `pnpm typecheck`, `vitest run` web/app komplett (121 Dateien, 2946 Tests), `i18ncheck` web/app, `go test ./docs/hilfe/` (Hilfe je 51 Zeilen).
Review-Punkte:
- Security 1 (mittel): behoben. Wiederholung rebased den Entwurf auf den frischen Stand (Änderungen anderer bleiben) und führt nur `retryPlan(frisch, shown)` aus; enthält der frische Plan Aufgaben außerhalb von `shown` (z. B. Einladung inzwischen eingelöst → Funktionen eines Kontos), geht es zurück zu Schritt 5 mit neuer Bestätigung und ggf. neuem Selbst-Häkchen.
- Security 2 (niedrig): behoben (fremd: entziehen → vergeben; eigen: unverändert, mit Test).
- Security 3 (niedrig): behoben (`roleKey`).
- Security 4 (niedrig): behoben. Entwurf speichert `base` (Gruppen und roleKeys von damals); beim Fortsetzen wird nur die eigene Differenz angewendet, Hinweis „Seit deiner Auswahl hat jemand …“. Alte Entwürfe ohne `base` werden verworfen (nur sessionStorage).
- UX 1–7: behoben (Knopf „Änderungen speichern“ statt „Nichts geändert“, Grund sichtbar darunter; „Mit Passkey bestätigen und speichern“; Text „mehrfach vergeben“ neu; Link zur Personenseite bei gesperrtem Zugang; Selbst-Entzug-Text; skipHint nennt den Neustart; Passkey in der Hilfe erklärt).
- UI 1–5: behoben.
- Code 1: behoben. Code 3: Hinweis ergänzt. Code 2 und 4: nicht übernommen, laut Review für später (Aufteilung der Seite, Grenze 10).
Hinweise für Reviewer: `save()` in `person-change.tsx` – Pfad „mehr als bestätigt“ setzt `shown`, `done`, `confirmed` und `ownConfirmed` zurück. Durch das Rebase entstehen zusätzliche Aufgaben praktisch nur bei Zustandswechseln (eingeladen → Konto); `retryPlan` bleibt als harte Grenze. E2E (`person-aendern.spec.ts`) nutzt i18n-Schlüssel, daher von den Textänderungen nicht betroffen; nicht ausgeführt.

## Merge mit main
Commit: dbeab4b5b Merge branch 'main' into factory/personen-aendern-4da8
Konflikte: web/app/src/locales/de.json und en.json – beide Seiten hatten am Dateiende neue Namensräume angefügt (hier personChange.*, auf main departmentLead, groups.roles.bind, personCopy, whoMayWhat, modulePeople u. a.). Per Drei-Wege-Merge auf JSON-Ebene aufgelöst, alle Schlüssel beider Seiten erhalten, keine echten Wertkonflikte; de/en haben dieselben Schlüssel.
Automatisch gemergt, geprüft: step-roles.tsx (W3b `onCopy?` + Linkzeile, W2b `fixed`/`via`) – `onCopy` setzt nur pages/person-wizard.tsx (Modus „neu“); pages/person-change.tsx übergibt es nicht, also kein „Wie bei einer anderen Person“ im Ändern-Assistenten. Keine Anpassung nötig.
Prüfungen: vitest web/app 128 Dateien/3027 Tests grün, typecheck app + e2e grün, i18ncheck grün, go test ./docs/hilfe/ grün. Volles ./scripts/check nicht gelaufen (macht der Aufrufer).
