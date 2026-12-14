# Personen-Kleinkram vor 2026.12.4

## Ziel
Die Prüfungen der Wellen W1–W3 haben kleine Lücken offen gelassen. Ein Ladefehler bleibt stumm, ein Text passt nicht zum Ort, und es gibt eine Wettlaufsituation beim Ernennen. Danach sagt die Oberfläche in diesen Fällen klar, was los ist und was zu tun ist. Neue Funktionen kommen nicht dazu.

## Umfang
Nur `web/app` und `web/app/src/locales/{de,en}.json`. Kein Kern-/Modulcode, keine Migration. Die en-Texte folgen dem vorhandenen en-Wortschatz (role/account).

1. **Schritt 3 „Funktionen“: Vorlagen oder Funktionen laden nicht.** `pages/person-wizard.tsx` und `pages/person-change.tsx` laden `listRoles`/`listRoleTemplates` über `optional()` und verschlucken Fehler. Neu: ein Feld `rolesFailed` (`rolesRead && !roles || rolesWrite && !templates`). `components/person-wizard/step-roles.tsx` bekommt dazu `loadFailed` und `onRetry`. Es zeigt einen Hinweis (`role="note"`, gleicher Stil wie `step-where.tsx` bei `loadFailed`) mit dem Knopf „Erneut versuchen“, der `attempt` erhöht. Neuer Text `personWizard.roles.loadFailed`, etwa „Die Funktionen ließen sich gerade nicht laden. Deshalb fehlen hier vielleicht welche.“ Die vorhandenen Karten bleiben wählbar.
2. **W3b-UX-Lows**
   a. `personCopy.reason.scopeMismatch` (de+en) wird kürzer: „Die Funktion passt hier nicht zum Bereich (Verein oder Abteilung). Vergib sie später auf der Personenseite.“
   b. **Abteilungsleitungs-Dialog ohne Kandidaten.** `MemberPicker` (`components/member-picker.tsx`) zeigt bei leerer Auswahl fest `groups.picker.noneLeft` („… schon in der Gruppe“). Das ist im Dialog falsch. Neu: ein optionaler Prop `noneLeft?: string`. `LeadPicker` in `department-lead-dialog.tsx` übergibt `departmentLead.noneLeft` („Alle aktiven Mitglieder leiten diese Abteilung schon.“). Andere Aufrufer bleiben unverändert.
   c. **„Wie bei einer anderen Person“ ohne Kandidaten.** In `copy-from-person.tsx` gilt: Ist die Liste leer und die Suche leer, steht statt `personCopy.none` der neue Text `personCopy.noneAtAll` („Noch hat keine andere Person einen Zugang. Wähle die Funktionen in diesem Schritt selbst.“).
   d. `groups.roles.bind.noCandidates` bleibt bewusst unverändert. Funktionen, die man nicht vergeben darf, stehen dort gesperrt mit Grund in der Liste. Der leere Zustand tritt also nur ein, wenn alle Funktionen schon verbunden sind.
   e. **„Zurücksetzen“ nach dem Übernehmen.** Vor `onApply` merkt sich `person-wizard.tsx` die bisherigen `roles`/`groupIds` (nur im Speicher). Neben der Statuszeile `data-copy-applied` steht dann der Knopf „Zurücksetzen“ (`personCopy.undo`). Er stellt die gemerkte Auswahl wieder her, leert die Statuszeile und meldet `personCopy.undone` per `role="status"`. Jede weitere Änderung in Schritt 2/3 verwirft ihn. Der Text `personCopy.applied` verliert den Satz „Passt etwas nicht, wähle … ab“.
3. **409 beim gleichzeitigen Anlegen der „Abteilungsleitung“** (`department-lead-dialog.tsx`, `appoint`). Ist-Stand: 409 `changed` aus `applyRoleTemplate` wird geschluckt, dann wird zugewiesen. Der Kern meldet so auch „Funktion gibt es schon“ (`roles.go` `createIn`). Noch offen sind drei Fälle:
   a. Die Seite ist veraltet (`roleExists=false`), aber die geladene Vorlage hat `state` `extend` oder `present`. Dann wird die Vorlage **nicht** angewandt, denn sie dürfte Rechte nicht stillschweigend ergänzen. Es wird direkt zugewiesen, und `createsRole` erscheint nicht.
   b. Nach dem geschluckten 409 scheitert die Zuweisung mit 404, weil die Vorlage sich geändert hat und die Funktion weiter fehlt. Dann erscheint der neue Text `departmentLead.error.roleChanged` („Die Funktion ‚Abteilungsleitung‘ hat sich gerade geändert. Die Ansicht ist neu geladen, bitte versuche es noch einmal.“). `onChanged()` wird aufgerufen und die Vorlage neu geladen.
   c. Nach jedem 409 aus der Vorlage lädt der Dialog am Ende per `onChanged()` neu, ob Erfolg oder Fehler, damit `roleExists` stimmt. Es gibt nur eine Bestätigung.
   Den `LeadPicker`-Block dabei im Prettier-Stil formatieren (W3b review-code-2).
4. **`changeTaskKey` und Einladung** (`lib/person-change.ts`, factory/ideen.md W2b). Klein behebbar, deshalb jetzt. `{ kind: 'invite' }` bekommt `from: 'none' | 'invited'` und `prior: string[]`, die sortierten `roleKey`s der offenen Einladung (bei `none` leer). `planChange` setzt beide aus `current`. Der Schlüssel lautet `invite:<from>:<prior,…>`. Wechselt der Zustand zwischen Anzeige und „Erneut versuchen“ oder ändert jemand die offene Einladung, liefert `retryPlan` `null`. Der Plan wird dann wie bei „mehr als bestätigt“ neu gezeigt. Den Eintrag in `factory/ideen.md` als erledigt streichen.
5. **Weitere offene Lows, gegen den Code geprüft.** Die meisten Lows aus W1/W2 sind schon behoben. Das gilt für Spalten-`aria-labelledby`, das `/departments`-Rechte-Gating, das getrennte Laden der Vorlagen in `roles.tsx`, den Link aus `last_admin_left`, das Sichern des Entwurfs vor „Abteilung ändern“, „Änderungen speichern“, den Doppelpunkt in `idLabel` und die dauerhafte Live-Region in `role-holders`. Noch offen und klein sind diese:
   a. `personWizard.rolesWithoutAccess` (de+en) wird kürzer: „{{roles}} vergibst du erst, wenn die Person einen Zugang hat: auf ihrer Personenseite mit „Funktion vergeben“.“
   b. `accounts.list.rolesOnPersonPage` (de+en) lautet neu: „Funktionen von Personen vergibst du auf der Seite der Person.“ `accounts.test.tsx` wird angepasst.

## Nicht im Umfang
- Neue Funktionen, Kern-Änderungen und Änderungen an der Hilfe (außer Text-Synchronität, falls eine Hilfeseite einen geänderten Satz wörtlich zitiert).
- Prüfpunkte, die nur im Browser gehen (360 px, Fokus nach Reauth, Kontraste, Druck). Sie gehören in `./scripts/browsercheck --core` und sind hier kein Bau-Auftrag.
- Validierung der Rechtenamen in `vos module validate`, Modul-Oberflächen mit „Rolle“, ein vitest für den Vorlagen-Wortschatz.
- Übersetzungen außer de/en (Fallback).

## Akzeptanzkriterien
1. `person-wizard.test.tsx`: `GET /role-templates` antwortet 500, dann zeigt Schritt 3 `[data-roles-load-failed]` mit dem Text. „Erneut versuchen“ lädt neu, danach erscheinen die Karten. Dasselbe in `person-change.test.tsx`, wenn `GET /roles` scheitert.
2. `admin-departments-lead.test.tsx`: Sind alle aktiven Mitglieder Leitung, steht `departmentLead.noneLeft` da und nicht der Gruppentext.
3. `copy-from-person`-Test: Ohne andere aktive Zugänge erscheint `personCopy.noneAtAll`. Mit Suche ohne Treffer erscheint weiter `personCopy.none`.
4. Wizard-Test: Nach „Übernehmen“ gilt nach „Zurücksetzen“ wieder exakt die vorherige Auswahl, und `personCopy.undone` wird angesagt. Nach einer Änderung in Schritt 3 ist der Knopf weg.
5. Lead-Test: `POST /role-templates/abteilungsleitung` liefert 409 `changed`, die Zuweisung 204. Ergebnis: Erfolgsmeldung, genau eine Bestätigung, und danach wird neu geladen.
6. Lead-Test: 409 `changed`, danach liefert die Zuweisung 404. Ergebnis: `departmentLead.error.roleChanged`, der Dialog bleibt offen, die Seite lädt neu.
7. Lead-Test: `roleExists=false`, die Vorlage hat `state: 'extend'`. Ergebnis: kein POST an `/role-templates`, nur die Zuweisung.
8. `person-change.test.ts`: `retryPlan` liefert `null`, wenn gezeigt `none` (Link) war und frisch `invited` ist. Ebenso, wenn sich die Funktionen der offenen Einladung geändert haben. Bei gleichem Stand liefert es den Plan. Die vorhandenen Tests bleiben grün.
9. Die geänderten Texte (2a, 5a, 5b) und alle neuen Schlüssel gibt es in de und en. Der vorhandene i18n-Vollständigkeits- und Wortschatztest bleibt grün. `./scripts/check` ist grün.

## Sicherheit & Datenschutz
Es gibt keine neuen Endpunkte und keine neuen Rechte. 3a verhindert, dass eine bestehende Funktion ohne Rückfrage Rechte dazubekommt. 4 verhindert, dass eine fremde Einladung ohne neue Bestätigung ersetzt wird. Der Kern prüft weiter die Reichweite. Die gemerkte Auswahl bei „Zurücksetzen“ liegt nur im Speicher und nicht im Entwurf oder im Storage. Es fließen keine personenbezogenen Daten in Logs.

## Bedienung
Alle Texte laufen über i18n (de+en) mit dem Wortschatz Funktion/Zugang/Person/Administration. Hinweise stehen als `role="note"`, Meldungen als `role="status"`. Knöpfe nutzen `wrapButtonClass` und Tokens, keine festen Farben. Das Verhalten von „Später“/„Jetzt nicht“ der Assistenten bleibt unverändert.

## Später
- Browsercheck-Punkte aus den W1–W3-Reviews (360 px „Leitung: …“, Fokus nach Reauth, Finnisch-Layout, Kontraste der gesperrten Karten).
- Hilfe `rollen.md`: Absätze `{#abteilung}`/`{#gruppen}` wieder lesbar gliedern.
