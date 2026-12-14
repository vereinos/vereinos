## Runde 1
Status: FERTIG
Commits: 2ef51ea92 web: fold long descriptions to two lines with "Show more"
Geändert:
- `web/ui/src/components/expandable-text.tsx` neu: `ExpandableText` und `ExpandableTextMeasureProvider`, misst statt Textlänge (Klemm-Klassen werden zum Messen kurz gesetzt und vor dem Zeichnen wieder entfernt), `ResizeObserver` und Änderung von `children` messen neu, `focusin` klappt auf, Knopf mit `aria-expanded`/`aria-controls`, `preventDefault`/`stopPropagation`, Druck-Klassen.
- `web/ui/src/components/expandable-text.test.tsx` neu: 14 Tests (AK 1 und 2).
- `web/app/src/components/description.tsx` neu: Wrapper mit `description.more`/`.less`.
- `web/app/src/locales/de.json`, `en.json`: Schlüssel `description.more`/`.less`.
- `web/app/src/components/right-sentence-list.tsx`: Prop `collapsible` (Block-Modus, `leading-6`, damit zwei Zeilen = Quelle + erstes Recht).
- Rechte-Listen `collapsible`: `pages/roles.tsx`, `components/role-template-card.tsx` (nur „kann“), `pages/who-may-what.tsx`, `components/person-wizard/step-roles.tsx`.
- Fließtext auf `Description` umgestellt (alle Stellen der Spec): `pages/roles.tsx`, `role-template-card.tsx` (`.for`), `role-groups.tsx`, `role-scoped.tsx`, `who-may-what.tsx`, `person-wizard.tsx`, `step-where.tsx` (2), `copy-from-person.tsx`, `person-change.tsx`, `person-access.tsx`, `module-catalog.tsx`, `module-publishers.tsx`, `module-role-hints.tsx` (mit `id` für `aria-describedby`), `module-guest-rights.tsx`, `module-ledger.tsx`, `module-install-wizard.tsx`, `module-people.tsx`, `module-card.tsx` (`data-summary`), `admin-club.tsx`, `admin-member-fields.tsx`, `security.tsx` (Intro, passkeys, totp, external, cli), `devices.tsx`, `mcp-connections.tsx`, `push.tsx`, `admin-group.tsx` (rule, roles/bind), `admin-transport.tsx` (structure, config), `inbox.tsx`, `admin-inbox.tsx`, `calendar.tsx`, `help.tsx`.
- `web/app/src/test/members.tsx`: `renderMembersApp` nimmt optional `measure` (Provider).
- `web/app/src/pages/roles.test.tsx`: neuer Test mit Provider (AK 3).
- `web/e2e/flows/core/beschreibungen.spec.ts` neu: zwei Tests (AK 4).
- `docs/architektur.md` §7: Punkt „Kurz zuerst“.

Prüfungen:
- `./scripts/check` – grün (u. a. i18ncheck, vocabulary, no-fixed-colors, focus-ring; web/app 3031 + 1 Tests, web/ui 14 neue Tests).
- `./scripts/browsercheck --core --flow core/beschreibungen` – grün, 4/4 Projekte, 8 Tests, 45 s.
- `./scripts/browsercheck --core` (alles) – grün, 663 s.

| Prüfung | desktop-dunkel | desktop-hell | mobile-dunkel | mobile-hell |
| --- | --- | --- | --- | --- |
| core/beschreibungen (einzeln) | grün | grün | grün | grün |
| alle 49 Kern-Abläufe (196/196, 316 Tests) | 49/49 | 49/49 | 49/49 | 49/49 |

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- **Regel des Maintainers:** Eingeklappt wird nur nach Messung (`scrollHeight - clientHeight > 1` mit gesetzter Klemm-Klasse). Der E2E-Ablauf belegt es: `roles.templates.intro` hat bei 360 px den Knopf, bei 1280 px nicht mehr (Höhe ≤ 2 Zeilen, nicht abgeschnitten), zurück auf 360 px wieder; „Prüft die Kasse“ bleibt einzeilig ohne Knopf.
- **Messen ohne Flackern:** `check()` setzt die Klemm-Klassen per `classList` nur für die Messung und nimmt sie im selben Layout-Effekt/Observer-Callback wieder weg; React setzt `className` nur, wenn sich der berechnete Wert ändert. So wird auch im aufgeklappten Zustand richtig neu gemessen (z. B. Drehen auf breit blendet den Knopf aus).
- **Tastatur:** Enter/Leertaste werden in `onKeyDown` behandelt (mit `preventDefault`, Leertaste auch in `onKeyUp`), damit der jsdom-Test sie prüfen kann und der Browser keinen zweiten Klick ableitet. Der E2E-Ablauf prüft im echten Chromium, dass jede Taste genau einmal umschaltet.
- **Label/Checkbox:** Der Klick erreicht das `<label>` nativ weiterhin (React-`stopPropagation` wirkt nur auf synthetische Ereignisse), aber `preventDefault` verhindert die Label-Aktivierung; der Unit-Test prüft, dass die Checkbox unverändert bleibt.
- **Block-Modus:** `leading-6` am Container, damit `2lh` = 48 px genau Gruppentitel + erstes Recht zeigt (kein angeschnittener Rest). Eine Liste mit zwei Rechten klappt deshalb schon ein.
- **Bestehende Abläufe (AK 5):** Keiner klickt oder fokussiert etwas in einer eingeklappten Liste; alle liefen unverändert grün, deshalb wurde keine bestehende Spec angepasst.
- **Druck auf „Wer darf was?“:** Die Rollen-Panels sind dort `print:hidden`; der Ablauf prüft trotzdem wie gefordert, dass kein Knopf sichtbar und kein `[data-expandable]` abgeschnitten ist. Auf der Seite Funktionen prüft der Ablauf zusätzlich mit `emulateMedia('print')`, dass die eingeklappte Liste auf Papier ganz ist.
- `Description` liegt in einem `div.flex.flex-col` (Inhalt + Knopf); in `step-roles.tsx` steht es wie zuvor die Liste in einem `<span>` innerhalb des `<label>`.

Status: FERTIG

## Runde 2
Status: FERTIG
Commits: 5345e8e7f web: keep consequences unfolded, name the "Show more" buttons
Geändert:
- `web/app/src/components/person-wizard/step-roles.tsx`, `role-template-card.tsx`: Rechte-Listen ohne `collapsible` (die Rechte sind die Folge des Ankreuzens bzw. Anlegens).
- `web/app/src/components/module-ledger.tsx`, `module-guest-rights.tsx`: neue Prop `fold` (Vorgabe `true`); `module-install-wizard.tsx` übergibt `fold={false}`, im Installationsassistenten stehen beide Intros ganz. Katalog und Detailansicht klappen weiter ein.
- `web/app/src/components/module-role-hints.tsx`: Intro wieder `<p>`, es steht immer vor einer Entscheidung (Assistent, Update-Dialog, Rollen-Hinweis-Dialog).
- `web/app/src/pages/admin-transport.tsx` (`transport.config.intro`), `components/devices.tsx`, `components/mcp-connections.tsx`: wieder `<p>`, die Texte enthalten Hinweise mit Folgen.
- `web/ui/src/components/expandable-text.tsx`: Knopf mit `aria-describedby` auf den Text, den er öffnet (Name bleibt kurz, die Beschreibung unterscheidet mehrere Knöpfe), `min-w-12`; Kommentar zur Prop `measure`: stabil übergeben.
- `web/app/src/components/description.tsx`: Prop `rights` für das Label-Paar `description.moreRights`/`.lessRights`; `right-sentence-list.tsx` nutzt es, Kommentar zu `2lh`/`leading-6` genauer.
- `web/app/src/locales/de.json`, `en.json`: „Alle Rechte anzeigen“ / „Weniger Rechte anzeigen“, „Show all rights“ / „Show fewer rights“.
- Tests: `expandable-text.test.tsx` (`aria-describedby`, `min-w-12`), `roles.test.tsx` (Liste heißt „Alle Rechte anzeigen“, Vorlagenkarten klappen nicht ein; jetzt mit Vorlagen), `person-wizard.test.tsx` (neuer Test: Karten in Schritt 3 klappen auch bei „überläuft“ nicht ein, `open()` nimmt `measure`).
- `web/e2e/flows/core/beschreibungen.spec.ts`: Listen-Knopf mit `description.moreRights`/`.lessRights`, prüft `aria-describedby` und dass Vorlagen-Rechte nicht eingeklappt sind.
- `JOB/spec.md`: Aufzählung der umgestellten Stellen um die Ausnahmen aus Runde 2 ergänzt.

Prüfungen:
- `./scripts/check` – grün.
- Browsercheck einzeln (`--core --flow`), vorher mit `docker ps` auf fremde Läufe gewartet:

| Ablauf | desktop-dunkel | desktop-hell | mobile-dunkel | mobile-hell |
| --- | --- | --- | --- | --- |
| core/beschreibungen | grün | grün | grün | grün |
| core/rollen | grün | grün | grün | grün |
| core/person-einrichten | grün | grün | grün | grün |
| core/modul-einrichten | grün | grün | grün | grün |
| core/transport | grün | grün | grün | grün |

  `core/person-einrichten` war in zwei Läufen davor unter Last (Load 30–53, parallel ein fremder Browsercheck) je in einem Mobil-Projekt rot: Zeitlimit 120 s überschritten erst nach dem letzten Schritt „Anna mit Funktion“, alle Schritte davor bestanden. Der dritte Lauf (Load ≤ 11) war grün in allen vier Projekten. Die Laufzeit liegt aber auch dann bei 54 s bis 2,0 min, in Runde 1 (Gesamtlauf) bei 46 s bis 1,0 min. Die Änderung dieser Runde nimmt in Schritt 3 nur das Einklappen weg, macht ihn also nicht langsamer. Ich halte die Dauer für Last und keine Folge dieses Jobs. Der Ablauf liegt aber knapp am Zeitlimit (Kandidat fürs Backlog).

Review-Punkte:
- UX 1 (Rechte in step-roles/Vorlagen): behoben, dort nicht mehr eingeklappt.
- UX 2 (Intros im Installationsassistenten): behoben für ledger/guestRights (`fold={false}`) und roleHints (nirgends eingeklappt).
- UX 3 (`transport.config.intro`): behoben.
- UX 4 (devices/mcp, niedrig): behoben, ganz sichtbar.
- UX 5 (eindeutiger Name): behoben mit `aria-describedby` auf den Text; das `<label>` in step-roles enthält keinen Knopf mehr, sein Name bleibt unverändert.
- UX 6 (niedrig, Text): behoben, eigenes Label-Paar für Rechte-Listen.
- UX 7 (Zustand merken): laut Spec „Später“, nicht übernommen.
- UX 8: positiv, kein Handlungsbedarf.
- Code 1 (niedrig, `div` in `span` im Label): entfällt für den Knopf, weil step-roles nicht mehr einklappt; das `div` von `RightSentenceList` in einem `span` stand schon vor diesem Job so und bleibt unverändert (nicht im Umfang).
- Code 2 (niedrig, stabiles `measure`): behoben im Kommentar der Prop.
- Code 3 (Tastatur): nur Hinweis, keine Änderung.
- UI 1 (`min-w-12`): behoben.
- UI 2 (fragile `2lh`-Kopplung): Kommentar genauer, mit Hinweis, dass er mit den Typo-Tokens geändert werden muss.
- UI 3: kein Handlungsbedarf.

Hinweise für Reviewer:
- `aria-describedby` zeigt auf denselben Inhalt wie `aria-controls`. Bei langen Listen liest ein Screenreader die ganze Beschreibung vor. Das unterscheidet die Knöpfe, ohne den kurzen Namen „Mehr anzeigen“ zu verändern. Ein `aria-label` mit Textanfang wäre die Alternative.
- `fold` ist eine einfache Prop statt einer Kontext-Erkennung; nur der Assistent setzt sie.

Status: FERTIG
