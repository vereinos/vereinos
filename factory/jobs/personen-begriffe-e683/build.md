## Runde 1
Status: FERTIG
Commits: 18ffc6256 Use Funktion, Zugang and Administration; IDs only under Details
Geändert:
- `web/app/src/locales/de.json` – 361 Werte auf Funktion/Zugang/Administration (Gruppen 1–3 der Spec, „Funktionen für euren“ → „Module für euren“, `auth.invite.intro`), dazu der neue Schlüssel `modules.permissions.core_counters_write`; keine Schlüssel umbenannt/gelöscht, Platzhalter unverändert (per Skript geprüft).
- `web/app/src/locales/en.json` – 27 Werte: „access to the administration“ → „account“, „admin“/„role admin“/„board“ als Rechtevergeber → „administration“, `auth.invite.intro`, `admin.home.modules`/`modules.intro` („features“ → „modules“), neuer Schlüssel.
- `web/app/src/components/id-details.tsx` (neu) – gemeinsames „Details“ (zu, `modules.catalog.details`) und `IdList`; ersetzt das lokale `IdDetails` des Installationsassistenten.
- `components/role-editor.tsx` – `RightLabel` ohne Kennung: Name, bei Modulrechten darunter der Modulname; ohne Namen/entferntes Modul „Ein weiteres Recht (unter „Details“)“. `RightId` entfernt (tot), `rightGroup` neu.
- `pages/roles.tsx` – „Kennung: …“ und alle Rechte-Kennungen der Karte in „Details“; Rechteliste mit `data-rights`.
- `pages/role-edit.tsx` – Kennungsfeld (bzw. „Die Kennung … bleibt“) in „Details“, weiter aus dem Namen vorgeschlagen; bei Fehler am Feld öffnet `focusId()` die Details vor dem Fokus. Je Rechte-Bereich „Details“ mit den Kennungen, Rechte entfernter Module als „Ein weiteres Recht“ + Details, Zusammenfassung mit Kennung und Rechte-Kennungen in Details.
- `components/module-catalog.tsx` (`PermissionList`), `module-guest-rights.tsx` (`GuestRightList`), `module-update-dialog.tsx` (`Permissions`) – nie `<code>` als Listeneintrag; unbekannt/ohne Namen → `modules.wizard.otherRight`, Kennungen in „Details“ (außer `ids={false}`, wo der Assistent sie selbst unter „Details“ zeigt).
- `lib/modules.ts` – `core.counters.write` in `MODULE_PERMISSIONS`.
- `docs/hilfe/de/*` (28 Seiten) und `docs/hilfe/en/*` (8 Seiten) – Wortschatz; `rollen.md` mit Titel „Funktionen und Rechte“ und dem Erklärsatz, beschreibt jetzt Kennung/IDs unter „Details“; `core.x.y` in abteilungen, gruppen, rollen, transport, transport-struktur (de+en) durch Klartextnamen ersetzt. Dateinamen, Seiten-IDs und Anker unverändert. In Modul-Hilfen nur Kern-Konzept-Stellen.
- Tests: `web/app/src/vocabulary.test.ts` (neu), `components/module-catalog.test.tsx` (neu), `lib/modules.test.ts` (Schema-Enum), `core/internal/access/texts_test.go` (neu), `core/internal/manifest/repo_rightnames_test.go` (neu), `docs/hilfe/vocabulary_test.go` (neu), `test/render.tsx` (`idsOutsideDetails`, Forbidden-Text); ~50 bestehende Testdateien auf die neuen Texte gezogen; `roles.test`, `role-edit.test`, `admin-modules-guest-rights.test`, `admin-modules-update.test` prüfen jetzt „Details“ statt sichtbarer Kennung. `modules/{beitraege,spenden}/internal/api/rolehints_test.go` lesen die Hilfe-Überschrift/-Satz mit „Funktion“.
- `pages/member-edit.tsx` – nur Kommentar.
Prüfungen: Laut Orchestrator gezielt statt volles `./scripts/check`: vitest komplett für `web/app` grün (113 Dateien, 2728 Tests), `tsc --noEmit` grün, `go test` für `docs/hilfe`, `core/internal/access`, `core/internal/manifest`, `core/internal/i18n`, `core/cmd/vos-core`, `modules/beitraege/internal/api`, `modules/spenden/internal/api` grün, `gofmt -l core docs modules sdk` leer, `go vet` der neuen Pakete grün, `scripts/i18ncheck` grün. Gegenprobe Akzeptanz 4: ohne `core_counters_write` in de.json schlägt `TestRightsHaveTexts` fehl. `./scripts/browsercheck --core` (Akzeptanz 7) nicht gelaufen.
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- **Ausnahmeliste UI** (`vocabulary.test.ts`): genau Spec-Gruppe 4, aber weniger: `auth.error.externalExists` und `auth.external.errors.externalExists` meinen den eigenen VereinOS-Zugang („Dein Konto ist mit diesem Anbieter schon verknüpft“) und sind deshalb umgestellt statt ausgenommen. Präfix-Einträge (`inbox.*`, `records.*`, `backup.setup.*`) gelten für alle Schlüssel darunter; veraltete Einträge lassen den Test fehlschlagen. W1b/W1c-Schlüssel fallen automatisch unter die Prüfung.
- **Muster:** `role admin` als `/\brole admin\b/i`, sonst träfe es „role Administration“. Im Go-Hilfetest lässt `rolle` „Kontrolle“ aus (`(?:^|[^t])rolle`), weil die Imkerei-Hilfe „Schnellkontrollen“ schreibt; der UI-Test nutzt `/rolle/i` wie in der Spec (keine Treffer mit „Kontrolle“ in de.json).
- **Hilfe-Ausnahmen** je Seite+Wort mit Grund in `keptWords` (Kassen-/Bankkonto, echter Vorstand, Beschriftungen der Vereinskasse „Rolle für Benachrichtigungen“/„Rollen zuordnen“, Spenden „Rolle für Hinweise zum Bescheid“, Imkerei-Helferrolle, Modul-Funktion „Vorstand“/„Board“, en „mite board“). Weil die Ausnahme je Seite gilt, habe ich in Finanzen-Seiten trotzdem die Kern-Sätze („Funktion unter Verwaltung → Zugänge geben“, „Funktionen verwalten“) umgestellt.
- **Grammatik:** Konto (n.) → Zugang (m.) wurde je Satz umgeschrieben; wo „Konto“ die Person meinte („gib einem anderen Konto …“, „Konten mit dieser Rolle verlieren …“, „Niemand hat diese Funktion“), steht „Person“. `roles.list.intro` enthält jetzt auch den Erklärsatz „Eine Funktion ist eine Aufgabe im Verein, zum Beispiel Kassenwart“.
- **Kennungen:** `RightLabel` zeigt bei benannten Modulrechten den Modulnamen (Fallback Modul-ID) unter dem Recht, damit ein Modul sein Recht nicht als Kernrecht ausgeben kann; die Rechte-Kennung selbst steht nur in „Details“. Rollenvorschläge der Module (`module-role-hints.tsx`, `ids`-Prop) zeigen ihre Kennungen weiter wie bisher – nicht in der Spec-Liste, nicht angefasst.
- **e2e (Playwright, `web/e2e/flows`)** nicht angepasst: Treffer dort sind fast nur Namen von Prüfpunkten (`vos.check('Rollen')`); ob einzelne Flows deutsche UI-Texte hart prüfen, zeigt erst ein Lauf.
- Merge mit W1b/W1c: nur Werte geändert; bei gleichem Schlüssel gilt deren Text, solange `vocabulary.test.ts` grün bleibt.

## Runde 2
Status: FERTIG
Commits: 350e67a63 Tell unnamed rights apart; finance help uses Funktion and Zugang
Geändert:
- `web/app/src/components/role-editor.tsx` – neu `otherRightText`/`rightText`: ein Recht ohne Namen heißt „Weiteres Recht n von m aus „Modul“ (Kennung unter „Details“)“ (bei nur einem: „Weiteres Recht aus „Modul“ …“; Rechte entfernter Module nummeriert im `pool`, bei einem bleibt „Ein weiteres Recht …“). `RightIdDetails` = eigenes zugeklapptes Details nur mit dieser Kennung (`data-right-id`); `RightLabel` zeigt es bei unbenannten Rechten.
- `pages/role-edit.tsx` – `label` nutzt `rightText` (damit auch Rückfrage `dependents`, `gapsText`, `addedWith`, „Benötigt: …“ unterscheidbar); `RightRow`, Zusammenfassung und „Rechte entfernter Module“ je unbenanntem Recht ein eigenes Details; das Sammel-Details der entfernten Rechte entfällt (jede Zeile hat ihres). Doppelpunkt der Zusammenfassung über neuen Schlüssel `roles.editor.idLabel`.
- `pages/roles.tsx` – Karte übergibt den `pool` der Rechte entfernter Module.
- `locales/de.json`, `en.json` – `roles.editor.idLabel`, `otherRightOf`, `otherRightOfN`, `otherRightN`; en `transport.note.binding_admin` geglättet; en „Ask an administrator …“ (members leave ×2) und „Only administrators see …“ (domain) auf „a person with administration“/„the administration“.
- `docs/hilfe/de/finanzen-einrichten, -vier-augen, -freigaben, -teilkasse, -zaehlen` – Fließtext Rolle → Funktion, Pfade „Verwaltung → Rollen/Konten“ → „Verwaltung → Funktionen/Zugänge“, „zweites Konto“ → „zweite Person“, „jedes Konto … seinen Einstellungen“ → „jede Person … ihren“; Kennung einer Funktion „unter „Details““. Zitate **Rollen zuordnen**/**Speichern und Rolle beantragen** bleiben, mit Zusatz „so heißt … in der Vereinskasse noch“. `spenden.md` ebenso (Funktion `vorstand`, andere Funktion), `beitraege-einzug.md` „mit deinem Zugang protokolliert“, `imkerei.md` „mit dem Recht „Bearbeiten““.
- `docs/hilfe/en/spenden*, konfiguration` – „administrators“ → „the administration“; `sudo`-Satz ohne zweites „administrator“.
- `docs/hilfe/vocabulary_test.go` – Ausnahmen für Modul-Beschriftungen jetzt je Wendung (`keptPhrases`: „Rolle für Benachrichtigungen“, „Rollen zuordnen“, „Speichern und Rolle beantragen“, „Rolle für Hinweise zum Bescheid“; en „administrator of the server“, „server's administrator“), die Wendung wird vor der Prüfung aus dem Text geschnitten, der Rest der Seite bleibt geprüft; ungenutzte Wendung schlägt fehl. Alle `rolle`-Einträge in `keptWords` entfernt (dort nur noch Bank-/Kassenkonto, echter Vorstand/board). Neues Verbot `menuepfad` (`Verwaltung → (Rollen|Konten)`), das keine Seitenausnahme für „konto“ aushebelt. en-Muster `\badmin(istrator)?s?\b`. Selbsttest um Wendung, Menüpfad und „administrators“ erweitert.
- Tests: `test/roles.ts` (`CHAT`: Modul mit zwei unbenannten Rechten), `roles.test.tsx` (Karte: zwei unterscheidbare Zeilen, je eigenes Details mit genau ihrer Kennung), `role-edit.test.tsx` (Kästchen, Lückenhinweis, Rückfrage, Ansage, „Benötigt“, Zusammenfassung mit zwei unbenannten Rechten; bestehende Erwartungen angepasst).
Prüfungen: Auftrag „Maschine ausgelastet“: kein volles `./scripts/check`. Gezielt grün: vitest `web/app` komplett (113 Dateien, 2730 Tests), `tsc --noEmit`, `go test ./docs/hilfe ./modules/spenden/internal/api ./modules/beitraege/internal/api`, `go vet ./docs/hilfe`, `gofmt -l docs core` leer, `scripts/i18ncheck` grün.
Review-Punkte:
- Security 1 (mittel, unbenannte Rechte nicht unterscheidbar): behoben – nummerierte Beschriftung mit Modulname überall, wo `label` gilt (Kästchen, Karte, Rückfrage, Lücken, Ansage, Benötigt, Zusammenfassung, entfernte Module), dazu je Zeile ein eigenes Details mit genau einer Kennung; Komponententests mit zwei unbenannten Modulrechten.
- Security 2 (niedrig, Modulname ähnlich Kern): nicht umgesetzt, laut Review Hinweis für später (W1b ff.).
- Code 1, 2 / UX 1, 2 (mittel, Finanz-Hilfe, Test je Seite+Wort): behoben, siehe oben; Test je Wendung plus Menüpfad-Verbot.
- UX 3 (mittel, beitraege-einzug): behoben.
- Code 3 (niedrig, „administrators“): behoben, Muster erweitert; nur Server-Administrator (root) als Wendung ausgenommen. Die UI-Prüfung (`vocabulary.test.ts`) behält `\badmins?\b`, weil en.json „administrator“ auch für Server/Docker/Ersteinrichtung nutzt; die drei Stellen, die einen Rechtevergeber meinten, sind umgestellt.
- Code 4 (niedrig, binding_admin): behoben.
- Code 5 / UI-Frage `ref` in id-details.tsx: wird genutzt (`role-edit.tsx`, `idDetails`-Ref für `focusId()`), bleibt.
- UI 1 (niedrig, Doppelpunkt): behoben (`roles.editor.idLabel`).
- UI 2 (niedrig, gleichlautende Einträge): mit Security 1 behoben.
- UI 3 / UX 8 (Fokusring summary, Browsercheck): nicht gelaufen (Maschine ausgelastet) – offen für den Merge.
- UI 4 (Katalog/Update-Dialog ohne Zuordnung): laut Review akzeptabel, nicht geändert.
- UX 4 (imkerei): behoben („mit dem Recht „Bearbeiten““).
- UX 5, 6 (beobachten / außerhalb Auftrag): kein Handlungsbedarf.
- UX 7 (Modul-Beschriftungen als Folgezeile): für den Merge; Ausnahmen stehen jetzt gebündelt in `keptPhrases`.
Hinweise für Reviewer:
- Die Vereinskasse selbst (web/finanzen) zeigt im Dialog „Rollen zuordnen“ noch „Verwaltung → Rollen“ und „Rollenverwaltung öffnen“ (Tests `web/finanzen/src/approvals.test.tsx`, `accounts.test.tsx`) – Modul-Oberfläche, laut Spec „Später“; gehört in dieselbe Folgezeile wie UX 7.
- Nummerierung zählt die unbenannten Rechte in Katalog-Reihenfolge des Moduls, nicht nur die gewählten; so trägt ein Recht überall dieselbe Nummer.
- `./scripts/browsercheck --core` weiterhin nicht gelaufen.
