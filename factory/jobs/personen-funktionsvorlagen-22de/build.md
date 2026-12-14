## Runde 1
Status: FERTIG
Commits: 15e2f9659 Add ready-made roles (role templates) and plain-word rights
Geändert:
- `core/internal/roles/templates.go` – `Template`, `Templates()` (Kopie), die sechs Vorlagen laut Spec, `SourceCoreTemplate`, `Catalog.TemplateRights`.
- `core/internal/roles/catalog.go` – `NewCatalog` merkt sich `provides.role_hints` intern; `Catalog.HintRights(role)` = Vereinigung samt Voraussetzungen, nie nil.
- `core/internal/roles/templates_http.go` – `NewTemplatesHandler` unter `/api/v1/role-templates` (gleiches Tor wie die Rollen-API: Recht zuerst, Schreiben mit frischer Bestätigung, no-store); `GET` mit `state/missing/role_name/role_rights/holders/allowed/reason`, `POST /{id}` über `ApplyDefinitionsFrom(…, Origin{Source: "core_template"})`.
- `core/cmd/vos-core/main.go` – Handler neben `roles.Prefix` eingehängt.
- `core/internal/roles/templates_test.go` – Vorlagen-Tabelle (IDs gültig, nie admin, Scoped nur scopable, keine expliziten/Technik-Rechte, Kopie), HintRights (kassenwart = 12 Rechte aus finanzen+beitraege+spenden), `right_names` de+en für jedes Modulrecht in `modules/*/module.json`, API: Anlegen mit Prüfprotokoll `source=core_template`, Eskalation 403 ohne Änderung, admin/unbekannt 404 (auch ApplyDefinitions-Weg auf admin scheitert), `extend` bei `vorstand` mit veraltetem `from_rights` → 409, ohne Finanzmodule `empty`, Autorisierung, fehlerhafte Bodies.
- `web/app/src/lib/right-sentences.ts` (+Test) – `makeRightSentences`/`useRightSentences` wie in der Spec; neuer Schlüssel nur `rights.sentence.core_system_read` („Domain und Zertifikate ansehen“), sonst `roles.rightShort.*`.
- `web/app/src/lib/role-templates.ts` – API-Client für die Vorlagen.
- `web/app/src/components/role-template-card.tsx`, `role-holders.tsx`, `right-sentence-list.tsx` – Vorlagen-Karte, „Wer hat diese Funktion?“ (lädt beim ersten Öffnen; Namen nur mit `core.accounts.read`, sonst Zahl), Satzliste nach Verein/Modul gruppiert.
- `web/app/src/pages/roles.tsx` – Seite „Funktionen“: „Fertige Funktionen“, dann „Funktionen des Vereins“ mit „Kann: …“ (bei jedem Rendern abgeleitet), „Funktion anpassen“, Umbenennen, Löschen, Kennung und Rechte-IDs unter „Details“; Hinweis nach Anlegen mit Link zu den Zugängen.
- `web/app/src/lib/modules.ts`, `components/module-role-hints.tsx` – `preselectedRoleHints` wählt auch `extend && allowed` vor.
- `web/app/src/locales/{de,en}.json` – `roles.templates.*`, `roles.functions.*`, `rights.sentence.core_system_read`; Werte `nav.roles` und `roles.list.title` de → „Funktionen“ (en bleibt „Roles“ wie in W1a-Spec).
- Tests angepasst: `roles.test.tsx` (neu geschrieben), `roles-editor.test.tsx`, `role-edit.test.tsx` (+ AC7: Karte zeigt nach Speichern im Editor die neue Kann-Liste), `admin-modules-role-hints.test.tsx` (+ Vorauswahl `kassenwart`), Navigationstests, `desktop-only.test.tsx`; `test/roles.ts` beantwortet `/api/v1/role-templates`.
- E2E-Specs angepasst (nicht gelaufen): `rollen.spec.ts` (Fertige Funktionen, Kennung unter Details, „Wer hat diese Funktion?“), `am-computer.spec.ts` (neue Schlüssel), `modul-rollen.spec.ts` (Erweiterung jetzt vorausgewählt).
- Doku: `docs/hilfe/{de,en}/rollen.md` (Abschnitte `{#vorlagen}` mit Tabelle, Chat-Absatz, `{#anpassen}`), `docs/hilfe/{de,en}/module.md` (Vorauswahl), `docs/rollen.md` (Abschnitt „Funktionsvorlagen“ mit API, Oberfläche, Modulvorschläge), `sdk/pflicht-endpunkte.md` (Hint-IDs treffen Vorlagen).
Prüfungen: gezielt laut Orchestrator – gofmt (leer), go vet roles + vos-core, `go test ./core/internal/roles/ ./core/internal/access/ ./core/internal/manifest/ ./core/internal/modules/ ./core/cmd/vos-core/` grün; i18ncheck grün; `pnpm typecheck` (alle Pakete) grün; komplettes `vitest run` in web/app grün (112 Dateien, 2736 Tests); `pnpm --filter @vereinos/e2e unit` und tsc der E2E grün. Nicht gelaufen: volles `./scripts/check` (macht der Orchestrator), Playwright-E2E und `./scripts/browsercheck --core` (AC 10 offen).
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- **Abweichung von der Spec beim POST-Body:** zusätzlich Pflichtfeld `rights` (die gezeigten Vorlagen-Rechte); weichen sie vom aktuellen Stand ab (Modul inzwischen installiert), `409 changed`. Gleiches Muster wie bei den Modulvorschlägen, damit niemand Rechte übernimmt, die er nicht gesehen hat. `name` nur beim Anlegen, beim Ergänzen verboten (Name bleibt). `409 empty` bei Vorlage ohne Rechte.
- `reason`-Reihenfolge: `empty` vor `builtin` vor `escalation`. Ohne `core.roles.write` zeigt die Karte nur den Grund `empty` (sonst stünde überall „Dafür fehlen dir Rechte“).
- Kassenwart-Zeile „Freigaben nur als zweite Person bestätigen“ aus dem Entwurf: kommt laut Rechten (`finanzen.bestaetigen` im Hint `vorstand`) beim Vorsitz an; die Hilfetabelle folgt den Rechten, Modul-Manifeste unverändert.
- Nicht mehr genutzte Schlüssel `roles.list.intro|rights|allRights|noRights|id|edit|editLabel|create` bewusst stehen gelassen, um Merge-Konflikte mit W1a (ändert parallel deren Werte) zu vermeiden; nach dem Merge von W1a entfernen.
- Neue de-Texte vermeiden „Rolle“/„Konto“/„Vorstand“ (W1a-Vokabeltest); en nutzt „role“/„account“ wie in der W1a-Spec.
- `useRightSentences` lädt den Katalog je Mount; bis er da ist, zeigen Modulrechte ihre Kennung (Spec-Fallback). Der Hook selbst hat keinen eigenen Test, `makeRightSentences` schon.
- Departments für „nur für Abteilung X“ werden nur geladen, wenn es Vergaben mit Abteilung gibt; 403 → „nur für eine Abteilung“ ohne Namen.

## Runde 2
Status: FERTIG
Commits: e4a6e8623 Address role template review: reach, money hint, wording
Geändert:
- `core/internal/roles/templates_http.go` – optionales `confirm_reach` beim Ergänzen → `Change.ConfirmReach`; ohne es setzt der Handler einen nie passenden Wert (-1), damit der Kern `409 confirmation_required` mit `reach`/`rights` antwortet statt `400 invalid`; beim Anlegen ist `confirm_reach` `400 invalid_body`.
- `core/internal/roles/templates_test.go` – `TestAPITemplateExtendConfirmsReach` (Funktion an Regelgruppe: ohne/falsche Bestätigung 409 und keine Änderung, kein Prüfprotokoll; richtige Zahl → 204), Bad-Body-Fall `confirm_reach` beim Anlegen, `TestTemplateSentencesUseNewWords` (Wortschatz der „Kann:“-Sätze).
- `web/app/src/pages/roles.tsx` – Vorlagen getrennt laden (Ausfall → „Die fertigen Funktionen sind gerade nicht verfügbar …“ + „Erneut versuchen“, Liste bleibt); Ergänzen über `useReachConfirm` (gleicher Dialog wie Rollen-Editor); gemeinsame Link-/Summary-Klassen.
- `web/app/src/components/role-template-card.tsx` – Geld-Hinweis (`moneyBook`/`moneyConfirm`), Link „Zu den Modulen“ bei `empty` (nur mit Schreibrecht).
- `web/app/src/lib/role-templates.ts` – `moneyKind(rights)`, `applyRoleTemplate(…, confirmReach?)`.
- `web/app/src/components/role-holders.tsx` – Live-Region dauerhaft, `summaryClass` mit `focus-visible`.
- `web/app/src/components/right-sentence-list.tsx` – Liste per `aria-labelledby` an den Gruppentitel gebunden.
- `web/app/src/components/text-link.ts` (neu) – `textLinkClass`, `summaryClass` statt drei Kopien.
- `web/app/src/lib/right-sentences.test.tsx` (umbenannt von .ts) – Hook-Test `useRightSentences` (Katalog geladen / Katalog-Fehler → Kennung).
- `web/app/src/pages/roles.test.tsx` – neue Texte; Tests Geld-Hinweis, Modul-Link, Reichweite bestätigen/abbrechen, Vorlagen-Ausfall mit Wiederholen.
- `web/app/src/locales/{de,en}.json` – „Funktion ergänzen“, „Wirkt sofort für N Personen, die sie schon haben“, `empty` mit Weg zu „Module“, `escalation`/`error.forbidden`/`error.empty` mit nächstem Schritt, `holders.count` mit „Personen“, neue Schlüssel `toModules`, `moneyBook`, `moneyConfirm`, `unavailable`, `retry`.
- `docs/hilfe/de/rollen.md` – auf dem Wortlaut von W1a (Worktree `personen-begriffe-e683`, Stand heute) aufgebaut, damit der Merge möglichst gleiche Hunks hat; Abschnitte `{#vorlagen}`/`{#anpassen}` eingefügt; Überschrift „Eigene Funktion anlegen“ passend zum Knopf; Kennung aus dem Fließtext; Kassenwart-Zeile und Absatz „Geld“ sagen, wer Freigaben bestätigt (nur Vorsitz hat `finanzen.bestaetigen`); Reichweite beim Ergänzen.
- `docs/hilfe/de/module.md` – ebenfalls W1a-Wortlaut, plus Vorauswahl-Satz dieses Jobs.
- `docs/hilfe/en/rollen.md` – Kennung aus dem Fließtext, „Complete role“, Modul-Link, Geld-Absatz, Überschrift „Create your own role“ (en behält role/account wie W1a).
- `docs/rollen.md` – `confirm_reach`, `409 confirmation_required`, getrenntes Laden, Geld-Hinweis.
- `sdk/pflicht-endpunkte.md` – Satz zur Vorauswahl korrigiert.
Prüfungen: kein volles `./scripts/check` (Maschine ausgelastet, laut Orchestrator). Gezielt: gofmt leer, `go vet ./core/internal/roles/`, `go test ./core/internal/roles/` grün bis auf **`TestTemplateSentencesUseNewWords` – rot bis W1a gemergt ist** (Absicht, siehe unten); `go test ./core/cmd/vos-core/` (Hilfe-Verdrahtung) grün; i18ncheck grün; `pnpm typecheck` grün; vitest roles, right-sentences, role-edit, role-edit-groups, roles-editor, admin-modules-role-hints, i18n, help-link, admin-modules-publishers grün (182 Tests). Nicht gelaufen: volles vitest, Playwright, `browsercheck --core`.
Review-Punkte:
- UX 1 (hoch, `roles.rightShort.*`): Werte hier **nicht** geändert (macht W1a, Konfliktvermeidung laut Orchestrator). Stattdessen `TestTemplateSentencesUseNewWords` (Go, `core/internal/roles`): für alle Rechte der sechs Vorlagen (Katalog aus allen `modules/*/module.json`, Satz wie `right-sentences.ts`: `rights.sentence.*`, sonst `roles.rightShort.*`, Modulrechte `right_names`) in de und en kein `/rolle/i`, bei Kern-Rechten auch kein `\bKont(o|os|en)\b` (Modulrechte dürfen „Konten“ als Bankkonten nennen, z. B. `finanzen.lesen`). W1a ist noch nicht in `main` (git log main geprüft) → der Test ist im Worktree **rot** (Rollen sehen/verwalten, Konten sehen/sperren). Gegen die Locales aus dem W1a-Worktree geprüft: grün. Nach `git merge main` mit W1a muss er grün sein; bis dahin ist `./scripts/check` dieses Branches rot.
- UX 2 (mittel, Hilfe rollen.md): behoben (s. o.); Anker `{#vorlagen}`, `{#anpassen}` und alle alten Anker bleiben.
- UX 3 (mittel, „Vorgeschlagene Rollen“): Kasten-Werte (`modules.roleHints.*`) ändert W1a bereits (im W1a-Worktree „Vorgeschlagene Funktionen“) → hier nicht angefasst; Hilfe module.md auf W1a-Wortlaut gebracht.
- UX 4 (mittel, Geld): behoben – Hinweis auf Karten mit `finanzen.buchen|abschliessen|teilkasse`/`beitraege.einziehen` (Freigaben bestätigt eine zweite Person, etwa der Vorsitz, bei Vier-Augen) bzw. mit `finanzen.bestaetigen` (diese Funktion bestätigt als zweite Person). Manifeste unverändert; Kassenprüfung (nur lesen/prüfen) ohne Hinweis.
- UX 5 (niedrig, Sackgasse `empty`): behoben – Text nennt Finanzen, Beiträge, Spenden und „Module“, Link „Zu den Modulen“. Ein Satz je Funktion nicht umgesetzt: ein gemeinsamer Satz für die drei leeren Vorlagen. Beim Abteilungskassierer hilft eigentlich nur Finanzen, der Satz ist dort also etwas weit gefasst. Möglicher Feinschliff in W2.
- UX 6 (niedrig, nächster Schritt): behoben (`escalation`, `error.forbidden`, `error.empty`).
- UX 7 (niedrig, „Ergänzen“): behoben – „Funktion ergänzen“, „Wirkt sofort für …“; Hilfe sagt, dass es nur von Hand rückgängig geht.
- UX 8 (niedrig, beobachten): nichts zu tun.
- UX 9 (niedrig, Personen/Zugänge): behoben – Zahl und „Person ohne Namen“.
- Security 1: behoben (`confirm_reach` durchgereicht, 409 mit `reach`, Dialog wie im Editor, Go- und Seitentests).
- Security 2: behoben (sdk/pflicht-endpunkte.md).
- UI 1–5: behoben (Live-Region dauerhaft, `focus-visible` an beiden `summary`, `aria-labelledby` an den Satzlisten, `text-link.ts`, getrenntes Laden mit Hinweis und Wiederholen).
- Code 1 (`rights` im POST-Body dokumentieren): stand schon in `docs/rollen.md`; die Spec im Job-Ordner habe ich nicht geändert (gehört dem Spec-Schreiber).
- Code 2: behoben (Hook-Test).
- Code 3 (`roles.list.*` entfernen): bleibt Folgeaufgabe nach dem W1a-Merge (Konfliktvermeidung).
- Code 4 (E2E/browsercheck): weiter offen, vor dem Merge laufen lassen.
Hinweise für Reviewer:
- Der Sentinel `-1` für fehlendes `confirm_reach` steht nur im Vorlagen-Handler; Modulvorschläge (`module_hint`) behalten `400 invalid` wie bisher.
- `docs/hilfe/de/rollen.md` und `module.md` beschreiben in einigen Sätzen schon W1a-Oberfläche (z. B. Kennung unter „Details“ im Editor). Das ist Absicht: der Branch wird erst nach W1a gemergt; beim Merge-Konflikt die W1a-Fassung nehmen und die Abschnitte `{#vorlagen}`/`{#anpassen}`, die Überschrift „Eigene Funktion anlegen“ und den Vorauswahl-Satz in module.md behalten.
- Erwartete Merge-Konflikte mit W1a: `de.json`/`en.json` (nur angrenzende Zeilen), die beiden Hilfeseiten.

## Runde 3
Status: FERTIG
Commits: 1e44b21d4 Shorten roles help pages and drop Go wording test
Geändert:
- docs/hilfe/de/rollen.md, docs/hilfe/en/rollen.md – auf 60 Zeilen (Limit `maxLines`) gestrafft: Absätze innerhalb der Abschnitte zusammengelegt (Vorlagen/Geld/Chat, Rechte/Administration, Voraussetzungen, Gruppen, Abteilung), Geld-Hinweis gekürzt (doppelte Aussage zum Vorsitz aus der Tabelle entfernt). Alle Anker bleiben, keine neue Seite nötig.
- core/internal/roles/templates_test.go – `TestTemplateSentencesUseNewWords` entfernt (dazu die Importe `os`, `regexp`).
- core/internal/roles/templates_http.go – Kommentar von `applyTemplate` neu umbrochen.
Prüfungen: gezielt (Maschine ausgelastet): gofmt -l und go vet für core/internal/roles leer/grün; `go test ./core/internal/roles/ ./docs/hilfe/` – grün. Volles ./scripts/check nicht gelaufen.
Review-Punkte (review-code-2):
1. Zeilenlimit Hilfe – behoben, `TestContent` grün.
2. TestTemplateSentencesUseNewWords – entfernt; der Wortschatz-Test von W1a (web/app/src/vocabulary.test.ts) prüft nach dem Merge alle de/en-Werte inkl. `roles.rightShort.*` mit der echten Logik.
3. Kommentar-Umbruch – behoben.
4. `confirm_reach`-Sentinel – beibehalten, wie vom Review empfohlen.
5. Folgepunkte (`roles.list.*` nach W1a entfernen, E2E/browsercheck --core/volles vitest) – weiter offen, vor dem Merge laufen lassen.
Hinweise für Reviewer: In den Hilfeseiten stehen fette Einleitungen („**Verbinden und trennen.**“, „**Was sie darf.**“ …) jetzt teils mitten im Absatz; inhaltlich unverändert bis auf den gekürzten Geld-Hinweis.

## Merge mit main (W1a)
Status: FERTIG
Commits: 33a0ef0ce Merge main (W1a wording) into role templates
Geändert:
- docs/hilfe/de/rollen.md, docs/hilfe/en/rollen.md: Abschnitte {#vorlagen}/{#anpassen} und „Eigene Funktion anlegen“ behalten (je 60 Zeilen); W1a-Wortlaut übernommen (Kennung unter „Details“, „Ein weiteres Recht (unter „Details“)“, Einleitung en).
- docs/hilfe/de/module.md: Satz zur Vorauswahl (auch bestehende Funktionen vorausgewählt) dieses Jobs behalten.
- web/app/src/pages/roles.tsx: Vorlagenkarten, RoleHolders, RightSentenceList behalten; W1a-Block `IdDetails data-role-ids` und den eigenen `<details data-role-details>` zu einem `IdDetails data-role-details` (am Kartenende) zusammengeführt; `summaryClass`-Import entfällt.
- web/app/src/lib/right-sentences.ts, components/right-sentence-list.tsx: Recht ohne Namen zeigt nicht mehr die Kennung, sondern `otherRightText` von W1a („Weiteres Recht n von m aus …“, entfernte Module untereinander nummeriert) mit eigenem `RightIdDetails`; neues Feld `named`.
- web/app/src/locales/de.json, en.json: W1a-Texte (Zugänge, Funktionen) übernommen; ungenutzte `roles.list.intro|rights|allRights|noRights|id|edit|editLabel|create` entfernt (per grep ungenutzt; andere Sprachen hatten sie nicht). `roles.functions.details` bleibt, weil web/e2e/flows/core/rollen.spec.ts ihn nutzt.
- Tests: roles.test.tsx vereint Vorlagen-Tests mit W1a-Ersatzbeschriftungen (Imker-Karte, neuer Test „zwei Rechte ohne Namen“ mit CHAT, idsOutsideDetails); right-sentences.test.tsx auf Ersatztexte umgestellt; admin-area/admin-groups/role-edit/roles-editor/desktop-only/admin-modules-role-hints mit W1a-Wörtern („Zugänge“, „Funktionen übernehmen“, „Die Funktion … ist gespeichert“), Verhalten dieses Jobs (Vorauswahl der Erweiterung, „Eigene Funktion anlegen“, „Funktion anpassen“) behalten.
Prüfungen: pnpm typecheck grün; vitest web/app komplett grün (114 Dateien, 2758 Tests, inkl. vocabulary.test.ts ohne neue Ausnahmen); go test ./core/internal/roles/ ./docs/hilfe/ ./core/internal/manifest/ ./core/internal/access/ ./core/cmd/vos-core/ grün; gofmt -l leer; i18ncheck grün. Volles ./scripts/check macht der Orchestrator.
Hinweise für Reviewer: Karten der Vereinsfunktionen haben jetzt pro unbenanntem Recht ein eigenes „Details“ plus das Karten-„Details“ mit allen Kennungen (wie W1a im Editor). `lib/right-sentences.ts` importiert `otherRightText` aus `components/role-editor` (kein Zyklus).
