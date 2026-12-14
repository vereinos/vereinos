## Runde 1
Status: FERTIG
Commits: 51e6881b5 web: tooltips on buttons (knoepfe-kurzhilfe, stage a) · 958e9feea e2e: find the rail label inside its link, not its tooltip

Geändert:
- `web/ui/src/components/tooltip.tsx` (neu): `Tooltip` mit `text`, `mode` (description/label), `side`; Popover `manual` im Top-Layer, Position über CSSOM, 400 ms Hover / sofort bei `:focus-visible`, Esc nur bei offener Kurzhilfe abgefangen, 150 ms Nachlauf, Hinüberfahren möglich, nur eine offen (Modul-Zustand), Touch nie. In `label` ohne `text` zeigt sie das `aria-label` des Kindes.
- `web/ui/src/components/tooltip.test.tsx` (neu): 10 Tests (Fokus, 400 ms mit Fake-Timern, Touch, Esc samt umgebendem Handler, `aria-describedby` angehängt, `label` mit `aria-hidden`, Hinüberfahren, Klick/Blur, nur eine offen, `aria-disabled` mit eigenem Handler und Ref).
- `web/app/src/components/hint.tsx` (neu): `Hint` (Text `hint.<name>`, `blocked` zeigt stattdessen den Grund als Label) und `BlockedHint` (nur Grund, für Knöpfe ohne eigene Kurzhilfe); Regel 1–5 als Kommentar.
- `web/app/src/locales/de.json`, `en.json`: Bereich `hint.*` (18 Texte); `desk.tiles.up/down` gelöscht (nur noch im entfernten `title` benutzt).
- Symbolknöpfe `mode="label"`: `action-menu.tsx` (einmal in der Komponente, deckt alle Aufrufe), `settings-menu.tsx` (Schließen), `desk-tiles.tsx` (Pfeile, `title` weg), `departments-wizard.tsx` (×), `group-rule-editor.tsx` (×), `navigation.tsx` (Umschalter der Seitenleiste und Symbol-Links ohne Beschriftung, `title` weg).
- Symbolknöpfe mit eigenem Text: `admin-modules.tsx` Aktualisieren (`title` weg), `module-job-bar.tsx` und `module-role-hints.tsx` Ausblenden.
- Knöpfe mit Folgen (Tabelle „a“): `person-access.tsx` (Einladen, Neuen Link, Widerrufen, × Entziehen), `account-actions.tsx` (Sperren/Entsperren/Löschen), `account-roles.tsx` (× Entziehen, zwei Stellen; gemeinsame Klasse `unassignClass`), `pages/roles.tsx` (Löschen), `role-groups.tsx` (Trennen), `pages/admin-group.tsx` (Trennen), `department-lead-dialog.tsx` (Entziehen), `pages/my-helpers.tsx` (Helfer einladen, Neuen Link senden, Zugang zurücksetzen, Zugang beenden, Widerrufen).
- Gesperrte Knöpfe mit Grund (Regel 3, Grund als Label-Kurzhilfe, kein neuer Text): `person-access.tsx` (×, „Funktion vergeben“ beim Austritt), `account-actions.tsx` (Grund `accounts.reason.*`), `account-roles.tsx` (×, Vergeben beim Austritt), `pages/roles.tsx` (Bearbeiten, Umbenennen, Löschen mit `roles.reason.manage`), `role-template-card.tsx` (Anlegen/Ergänzen, auf der Seite Funktionen). `role-groups.tsx`, `my-helpers.tsx` und `department-lead-dialog.tsx` haben keine gesperrten Knöpfe mit Grund, nur `aria-disabled` während `busy`.
- Tests: `hint.test.ts` (≤ 14 Wörter, Punkt am Ende, gleiche Platzhalter, gleiche Schlüssel de/en), `no-title-tooltip.test.ts` (kein `title=` an `Button`/`button`, Tags mit Klammerzählung), `vocabulary.test.ts` (prüft `hint.*`, keine Ausnahme greift), Seitentests in `person-access.test.tsx` (Sperren beschreibt per `aria-describedby` `hint.accounts.lock`, Tastaturfokus öffnet; gesperrtes × zeigt Grund) und `roles.test.tsx` (gesperrtes Löschen zeigt Grund als Kurzhilfe, `aria-hidden`; freies Löschen beschreibt `hint.roles.delete`). Bestehende Tests, die `textContent` ganzer Chips/Listen oder `title` lasen, lesen jetzt den Namen bzw. die Kurzhilfe (`navigation`, `account-roles(-scoped)`, `accounts`, `role-origins`, `desk`).
- `web/e2e/flows/core/kurzhilfe.spec.ts` (neu, liest nur, 6–15 s je Projekt); `seitenleiste.spec.ts` prüft Kurzhilfen statt `title`.
- `docs/architektur.md` §7: Abschnitt „Kurzhilfe an Knöpfen“ mit Regel und Textleitfaden.

Texte gegen den Code geprüft (Abweichung → Code gilt):

| Schlüssel | Spec-Text | Befund im Code | eingebaut (de) |
|---|---|---|---|
| modules.refresh | „Holt die Modulkataloge neu.“ | `refresh` lädt `GET /api/v1/modules` (Zustand der Module), nicht die Kataloge | Lädt den Zustand der Module neu. Letzter Stand: {{time}} Uhr. |
| modules.dismiss | – | stimmt | wie Spec |
| accounts.invite | „…, noch ohne Rechte.“ | Funktionen über Gruppen gelten sofort mit dem Zugang (`checkGroupRoles`) | Mit dem Link richtet die Person ihren Zugang mit Passkey ein. |
| accounts.newLink | – | `CreateInvite` löscht die offene Einladung (`replaced`) | wie Spec |
| accounts.revoke | – | stimmt (Sonderfall: bei Ausgetretenen ist Neu-Einladen gesperrt) | wie Spec |
| accounts.lock | „Entsperren gibt sie zurück.“ | Beim Entsperren wählt man die gemerkten Funktionen aus | Beendet alle Anmeldungen und nimmt die Funktionen. Beim Entsperren kannst du sie zurückgeben. |
| accounts.unlock | – | stimmt | wie Spec |
| accounts.delete | – | stimmt (Sonderfall Ausgetretene: Dialog sagt es) | wie Spec |
| roles.unassign | „Die Person verliert diese Funktion.“ | Entzieht nur die direkte Vergabe, über Gruppen bleibt sie | Nimmt die direkt vergebene Funktion. Du kannst sie jederzeit wieder vergeben. |
| roles.delete | „…, wen es trifft.“ | Der Dialog zeigt die Anzahl, keine Namen | Nimmt die Funktion allen Personen. Vorher siehst du, wie viele es trifft. |
| roles.unbindGroup, groups.releaseRole, departments.revokeLead | – | stimmen | wie Spec |
| helpers.invite | „Eine Person bekommt Zugang, um dir bei deinen Aufgaben zu helfen.“ | Der Helfer sieht nur, was in Modulen freigegeben ist | Die Person sieht danach nur, was du ihr in Modulen freigibst. |
| helpers.revokeInvite | „…, bevor sie angenommen ist.“ | Link wird ungültig, neu einladen jederzeit | Der Einladungslink funktioniert dann nicht mehr. Neu einladen geht jederzeit. |
| helpers.newLink | „Schickt einen neuen Anmeldelink, falls der alte nicht mehr da ist.“ | `CreateSignInLink` schickt nichts, erstellt einen Link für 24 h zum Teilen | Erstellt einen Anmeldelink für 24 Stunden, den du der Person schickst. |
| helpers.reset, helpers.remove | – | stimmen | wie Spec |

Englisch jeweils inhaltlich gleich (siehe `en.json`).

Prüfungen:
- `./scripts/check` – grün (gofmt, vet, Tests, Fuzz, Manifeste, i18n, shellcheck, web: typecheck, 3286 App-Tests, 116 UI-Tests, e2e-Unit).
- `./scripts/browsercheck --core --flow kurzhilfe` – grün in allen vier Projekten (desktop-hell, desktop-dunkel, mobile-hell, mobile-dunkel), 57 s; axe ohne Befund (1 Hinweis „color-contrast ungeprüft“ am Dialogtext hinter dem Backdrop, nicht an der Kurzhilfe).
- `./scripts/browsercheck --core --flow seitenleiste` – grün in allen vier Projekten.
- `./scripts/browsercheck --core` (voll), 1. Lauf: 202/204, rot nur `seitenleiste` desktop (Locator `getByText('Kalender')` fand auch die Kurzhilfe) → behoben in 958e9feea. 2. Lauf: **grün, 204/204** (51 Abläufe × 4 Projekte, 324 Tests), 674 s (unter 20 min), keine CSP- oder Konsolenfehler, axe ohne Befund (106 Hinweise „ungeprüft“ wie bisher), Bericht `.cache/browsercheck/20261210T102817Z`.

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- Die Kurzhilfe ist ein Geschwister-`span` des Knopfs (im DOM immer da, `hidden`, im Top-Layer, wenn offen). Wer `textContent` eines Containers liest, bekommt den Text mit; deshalb die angepassten Tests.
- Esc: `stopPropagation` + `preventDefault` nur bei offener Kurzhilfe; im Browser schließt das erste Esc in `<dialog>` nur die Kurzhilfe (E2E bestätigt).
- Gesperrte Knöpfe mit eigenem Hint (`Hint blocked=…`) zeigen den Grund statt der Beschreibung; die Beschreibung erscheint wieder, sobald der Grund wegfällt.
- Seitenleisten-Links ohne Beschriftung haben die Label-Kurzhilfe statt `title` (Ausnahme von Regel 4 „Links“, in §7 genannt).
- Aktualisieren: das `aria-label` („Aktualisieren, Stand: … Uhr“) blieb, die Beschreibung nennt die Zeit noch einmal; bewusst nicht geändert, um bestehende Abläufe nicht zu brechen.
- E2E: Die Personenseite ist die eigene (einziger Zugang mit Mitglied im Testkern), „Sperren“ ist dort gesperrt; die Kurzhilfe zeigt daher den Grund `accounts.reason.self`, `toHaveAccessibleDescription` prüft denselben Text. Die Beschreibung `hint.accounts.lock` prüft der Seitentest. Der Dialog heißt im Code „Kacheln anpassen“ (Spec: „Schreibtisch anpassen“). Zwei `vos.check` je Projekt (Symbolknopf, Dialog).

Status: FERTIG

## Runde 2
Status: FERTIG
Commits: a8742cf83 web: Escape closes a hovered tooltip; sharper tooltip texts

Geändert:
- `web/ui/src/components/tooltip.tsx`: solange offen, `keydown`-Listener am `document` (Capture) – Esc schließt die Kurzhilfe, wo auch immer der Fokus liegt, mit `stopPropagation`/`preventDefault` (erstes Esc im Dialog nur die Kurzhilfe); der Esc-Zweig am Knopf entfällt dadurch. Per Tastatur geöffnet bleibt sie offen, auch wenn die Maus über den Knopf fährt (`leave` prüft Fokus + `:focus-visible`). `label` ohne Text und ohne `aria-label` rendert nur den Knopf. `hide` ruft `clear`.
- `web/ui/src/components/tooltip.test.tsx`: 3 neue Tests (Esc bei Hover-Öffnung mit Fokus woanders, umgebender Handler bekommt das erste Esc nicht; bleibt offen bei Tastaturfokus trotz Maus; leeres Label rendert nichts).
- `web/app/src/locales/de.json`, `en.json`: Texte nach review-ux-1 (siehe unten); `modules.refreshButton` neu („Aktualisieren“/„Refresh“), `modules.refreshAt` gelöscht.
- `web/app/src/pages/admin-modules.tsx`: `aria-label` des Aktualisieren-Knopfs ohne Uhrzeit; die Zeit steht nur noch in der Kurzhilfe (Code-Review 4), Tests `admin-modules(-tabs).test.tsx` angepasst.
- `person-access.test.tsx`, `roles.test.tsx`: erwartete Texte angepasst.
- `web/e2e/flows/core/kurzhilfe.spec.ts`: im Dialog zusätzlich Hover über den Abwärtspfeil (Fokus bleibt am Aufwärtspfeil), Esc schließt nur die Kurzhilfe, das nächste den Dialog.
- `docs/architektur.md` §7: Esc unabhängig vom Fokus, offen bei Tastaturfokus.

Texte (de / en, Wörter), jeweils gegen den Code geprüft:

| Schlüssel | de | en |
|---|---|---|
| accounts.invite | Die Person richtet über den Link ihren Zugang ein, gültig 7 Tage. (12) | Through the link, the person sets up an account. Valid for 7 days. (13) |
| accounts.newLink | Erstellt einen neuen Einladungslink, der bisherige gilt dann nicht mehr. (10) | Creates a new invitation link; the previous one stops working. (10) |
| accounts.lock | Beendet alle Anmeldungen, entzieht die Funktionen. Beim Entsperren wählst du sie neu. (12) | Ends all sign-ins, removes the roles. You pick them again when unlocking. (12) |
| accounts.delete | Löscht den Zugang endgültig. Die Person bleibt Mitglied, neu einladen geht. (11) | Deletes the account for good. The person stays a member; you can reinvite. (13) |
| roles.unassign | Nimmt nur die einzeln vergebene Funktion. Neu vergeben geht jederzeit. (10) | Removes only the individually given role. You can give it again. (11) |
| roles.delete | Nimmt die Funktion allen Personen, nicht rückgängig. Vorher siehst du, wie viele. (12) | Takes the role from everyone, for good. You see how many first. (12) |
| roles.unbindGroup = groups.releaseRole | Wer die Funktion nur über diese Gruppe hat, verliert sie. Neu verbinden geht. (13) | Anyone holding the role only via this group loses it. You can relink. (13) |
| helpers.newLink | Erstellt einen Anmeldelink für 24 Stunden, ein offener alter gilt nicht mehr. (12) | Creates a 24-hour sign-in link; an open old one stops working. (11) |
| helpers.reset | Meldet überall ab und löscht die Passkeys. Du schickst einen neuen Link. (12) | Signs out everywhere and deletes the passkeys. You send a new link. (12) |
| helpers.remove | Die Person verliert den Zugang zu deinen Freigaben. Neu einladen geht. (11) | The person loses access to what you shared. You can invite again. (12) |
| departments.revokeLead (nur en) | unverändert | The person no longer leads the department. You can appoint them again. (12) |

Belege im Code: `CreateInvite` ersetzt die offene Einladung, `InviteTTL` 7 Tage; Sperren-Dialog nennt „Anmeldungen“ (en „sign-ins“) – Begriffe stimmen überein; `DeleteRole` löscht Funktion und alle Zuweisungen (neu anlegen stellt nichts wieder her), der Löschdialog zählt die Personen (`roles.delete.holders`); `CreateSignInLink` ersetzt einen offenen Anmeldelink, gilt 24 h (`SignInTTL`).

Prüfungen:
- `./scripts/check` – grün.
- `./scripts/browsercheck --core --flow kurzhilfe` – grün in allen vier Projekten (53 s).
- `./scripts/browsercheck --core` (voll) – grün, 204/204 (324 Tests), 671 s (unter 20 min), keine CSP- oder Konsolenfehler, axe ohne Befund (107 Hinweise „ungeprüft“ wie bisher), Bericht `.cache/browsercheck/20261210T105228Z`.

Review-Punkte:
- UI 1 [mittel] Esc ohne Fokus: behoben (Capture-Listener am `document`, Unit-Test und E2E im Dialog).
- UI 2 [niedrig] Maus über per Tastatur geöffnete Kurzhilfe: behoben.
- UI 3, 4 [niedrig]: kein Handlungsbedarf laut Review.
- UX 1 lock: behoben, 12 Wörter (der Vorschlag hatte 13; „und“ durch Komma ersetzt).
- UX 2 delete: übernommen.
- UX 3 roles.delete: Rückgängig-Aussage ergänzt; der Dialog zeigt die Anzahl wirklich, „wie viele“ bleibt.
- UX 4 Trennen: beide Texte jetzt gleich (Folge + Rückweg), „sofort“ entfällt. 13 Wörter statt Ziel 12: Der 12-Wort-Vorschlag „Wer sie nur über …“ lässt offen, was „sie“ ist; Klarheit vor einem Wort, der Test (≤ 14) ist grün.
- UX 5 Begriffe Kurzhilfe/Dialog: geprüft, beide sagen „Anmeldungen“ / „sign-ins“; nichts zu ändern.
- UX 6 invite: „Passkey“ entfernt. „noch ohne Funktionen“ **nicht** übernommen: Funktionen über Gruppen gelten sofort mit dem Zugang (`checkGroupRoles` im Kern), die Aussage wäre falsch; stattdessen die Gültigkeit (7 Tage).
- UX 7 accounts.newLink, UX 8 Einladungslink einheitlich, UX 9/17 unassign (ohne „direkt“, mit „einzeln vergebene“, en „individually given“), UX 12 helpers.newLink (alter Link ungültig – im Kern bestätigt), UX 13 reset, UX 14 remove: übernommen.
- UX 10 refresh: belassen, weil der Knopf den Zustand der Module lädt, nicht die Kataloge (Review: „falls nicht, Text belassen“).
- UX 11, 15, 16: kein Änderungsbedarf laut Review.
- Code 1 (= UI 1), Code 2 leeres Label, Code 3 Timer: behoben. Code 4 doppelte Uhrzeit: behoben, `aria-label` jetzt nur „Aktualisieren“.

Hinweise für Reviewer:
- Der `document`-Listener hängt nur, solange eine Kurzhilfe offen ist (höchstens eine), und wird im Layout-Effekt entfernt.
- Ein Esc bei offener Kurzhilfe erreicht weder React-Handler noch den nativen `cancel` des `<dialog>` (Capture + `preventDefault`).

Status: FERTIG

## Merge mit main
Status: FERTIG
Commits: e25f6d252 web: check tooltip vocabulary for web/app only (Merge 452ac5a4f kam vom Koordinator)
Geändert: `web/app/src/vocabulary.test.ts` – main prüft die Wortwahl jetzt auch für `web/topbar`; mein Test „jeder `hint.*`-Text ohne Ausnahme“ lief dadurch auch für die topbar, die keine `hint.*` hat (0 Treffer → rot). Er steht jetzt in einem eigenen `describe.each` nur für `web/app` de/en. Die Wortwahl-Prüfung der topbar (Wörter, veraltete Ausnahmen, keine Rechte-IDs) bleibt unverändert.
Prüfungen: ./scripts/check – grün. Kein Browsercheck nötig (nur ein Unit-Test geändert).

Status: FERTIG
