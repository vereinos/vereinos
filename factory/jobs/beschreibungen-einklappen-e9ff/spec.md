# Lange Beschreibungen einklappen (zwei Zeilen, „Mehr anzeigen“)
## Ziel
Beim ersten Test (2026-12-10) waren Erklärtexte und Rechte-Listen überall komplett ausgeklappt. Funktionen, Personen-Assistent, „Wer darf was?“ und die Modul-Einrichtung wirkten dadurch unübersichtlich. Danach zeigt die Oberfläche von jeder langen Beschreibung nur zwei Zeilen und darunter „Mehr anzeigen“. Was in zwei Zeilen passt, bleibt ganz sichtbar und bekommt keinen Knopf. Das soll ins Release 2026.12.4.

## Umfang
- **Neue Komponente `web/ui/src/components/expandable-text.tsx`** (`ExpandableText`):
  - Props: `children`, `labels: { more; less }` (Texte kommen vom Aufrufer, wie bei `SetupWizard`), `mode: 'text' | 'block'` (Vorgabe `text`), `as` (`p` | `div` | `span`, Vorgabe `p`), `className`, `measure?`.
  - **Messung statt Textlänge:** Der Inhalt wird zuerst eingeklappt gezeigt. `measure(el)` entscheidet dann, ob er überläuft (Vorgabe `el.scrollHeight - el.clientHeight > 1`). Neu gemessen wird bei jeder Größenänderung über `ResizeObserver` (Breite, Drehen, Schriftgröße, Nachladen von Schriften) und wenn sich `children` ändern. Ohne `ResizeObserver` (jsdom) wird nur einmal gemessen.
  - **Austauschbare Messung:** `measure` ist eine Prop. Zusätzlich gibt es einen `ExpandableTextMeasureProvider` (React-Context), damit Tests in `web/app` die Messung für ganze Seiten setzen können. jsdom liefert 0/0, also „passt“: Ohne Provider zeigen Unit-Tests alles ohne Knopf.
  - `text`: `line-clamp-2`, mit Auslassungspunkten. `block` (für Listen): `max-h-[2lh] overflow-hidden`, gemessen an der Zeilenhöhe des Containers.
  - Läuft der Inhalt über, erscheint darunter ein `<button type="button">` mit `aria-expanded` und `aria-controls` (auf den Inhalt, `useId`). Beschriftung `labels.more` bzw. `labels.less`. Stil wie `summaryClass` in `web/app/src/components/text-link.ts`: `min-h-12`, `text-primary`, `text-label-large`, Fokusring `focus-visible:outline-3 … outline-ring`, nur Tokens. Ausgeklappt bleibt der Knopf („Weniger anzeigen“) stehen.
  - Bekommt ein abgeschnittenes Element im eingeklappten Inhalt den Fokus (z. B. „Details“ einer Recht-ID), klappt der Inhalt per `focusin` auf. So verschwindet der Fokus nie unsichtbar (WCAG 2.4.11).
  - Ein Klick auf den Knopf macht `preventDefault()` und `stopPropagation()`. Das ist nötig, weil der Knopf in `step-roles.tsx` innerhalb eines `<label>` mit Checkbox liegt.
  - **Druck:** `print:line-clamp-none print:max-h-none print:overflow-visible`, Knopf `print:hidden`.
  - Der Zustand wird nicht gespeichert: Nach dem Neuladen ist alles wieder eingeklappt.
- **`web/app`:**
  - Dünner Wrapper `components/description.tsx` (`Description`), der die Labels über i18n einsetzt.
  - Neue Schlüssel `description.more` / `description.less`: de „Mehr anzeigen“ / „Weniger anzeigen“, en „Show more“ / „Show less“. Die anderen Sprachen kommen über Weblate.
  - `RightSentenceList` bekommt die optionale Prop `collapsible`, die die Liste in `ExpandableText mode="block"` packt.
- **Umgestellte Stellen** (Annahme: „Beschreibung“ = einführender oder erklärender Fließtext und Rechte-Listen auf Karten):
  - Rechte-Listen mit `collapsible` (Knopf „Alle Rechte anzeigen“): `pages/roles.tsx` (Funktionskarte, `RightSentenceList`), `pages/who-may-what.tsx` (Karte, um Z. 444). *Runde 2 (UX-Review):* nicht in `role-template-card.tsx` und `person-wizard/step-roles.tsx`, dort sind die Rechte die Folge des Ankreuzens bzw. Anlegens.
  - Fließtext mit `Description`:
    - Funktionen: `roles.functions.intro`, `roles.templates.intro`, `roles.templates.<id>.for`, `roles.groups.intro`, `roles.scoped.intro`, `whoMayWhat.intro`.
    - Personen: `personWizard.<key>.intro` (`pages/person-wizard.tsx`), `personWizard.where.scopeIntro`, `personWizard.where.groupsText`, `personCopy.intro`, `personChange.<key>.intro`, `accounts.access.intro`.
    - Module: `modules.catalog.intro`, `modules.publishers.intro`, `modules.guestRights.intro` (in `module-guest-rights.tsx`) und `modules.ledger.intro` (in `module-ledger.tsx`) nur in Katalog und Detailansicht, `modules.wizard.rolesIntro`, `modulePeople.intro`, Modulbeschreibung `data-summary` in `module-card.tsx`. *Runde 2:* im Installationsassistenten bleiben `guestRights.intro` und `ledger.intro` ganz (`fold={false}`), `modules.roleHints.intro` wird nirgends eingeklappt (immer eine Entscheidung).
    - Einstellungen und Verwaltung: `admin.club.intro`, `memberFields.settings.intro`, `auth.security.intro` und die Abschnitts-Intros `passkeys`, `totp`, `external` und `cli`, `notifications.push.intro`, `groups.rule.intro`, `groups.roles(.bind).intro`, `transport.structure.intro`, `inbox.intro`, `inboxAdmin.intro`, `calendar.intro`, `help.intro`. *Runde 2:* `auth.security.devices.intro`, `mcp.connections.intro` und `transport.config.intro` bleiben ganz, sie enthalten Hinweise mit Folgen.
- **Doku:** ein Satz in `docs/architektur.md` §7 Bedienung: lange Beschreibungen zeigen zwei Zeilen mit „Mehr anzeigen“, kurze Hinweise bleiben ganz stehen.

## Nicht im Umfang
- Warnungen und Status: `role="alert"`, `role="status"`, `role="note"` (z. B. Geld-Hinweise), Fehlertexte, Gründe für gesperrte Knöpfe.
- Dialogtexte mit Folgen (Löschen, Entfernen, Backup, Terminal, erneute Anmeldung, Einladen), Schrittanweisungen in Domain-, Transport- und Import-Assistent, Anmelde-, Einrichtungs- und Einladungsseiten.
- `person-rights.tsx` (die Rechte der Person sind dort der Hauptinhalt).
- Modul-Oberflächen (`web/finanzen`, `web/imkerei`, `web/chat`, …) und die obere Leiste. Kein Kern- oder Modulcode, keine Migration, keine gespeicherte Einstellung.

## Akzeptanzkriterien
1. `web/ui/src/components/expandable-text.test.tsx` mit Stub-`measure`:
   - überläuft nicht: kein Knopf, keine Klemm-Klasse;
   - überläuft: Knopf „more“ mit `aria-expanded="false"` und `aria-controls` auf die Inhalts-ID;
   - Klick: `aria-expanded="true"`, Beschriftung „less“, Klemm-Klasse entfernt;
   - Enter/Leertaste schalten ebenfalls um;
   - `focusin` auf ein Element im Inhalt klappt auf;
   - der Klick gibt nichts an ein umgebendes `<label>` weiter, die Checkbox bleibt unverändert;
   - Druck-Klassen und `print:hidden` sind vorhanden.
2. Der gleiche Test prüft die Neumessung: ein Stub-`ResizeObserver`-Callback mit geänderter `measure`-Antwort blendet den Knopf ein bzw. aus.
3. Unit-Test in `web/app` (z. B. `roles.test.tsx`) mit `ExpandableTextMeasureProvider`, der „überläuft“ meldet: Funktionskarte und Intro zeigen „Mehr anzeigen“. Ohne Provider bestehen alle bestehenden Tests unverändert oder mit minimaler Anpassung.
4. Neuer E2E-Ablauf `web/e2e/flows/core/beschreibungen.spec.ts`:
   - Bei 360 px auf der Seite Funktionen hat `roles.functions.intro` (170 Zeichen) den Knopf. Die Höhe des Textes ist ungefähr zwei Zeilenhöhen. Nach dem Klick ist der ganze Text sichtbar und der Knopf heißt „Weniger anzeigen“.
   - Ein kurzer einzeiliger Text bleibt ohne Knopf. `page.setViewportSize` auf 1280 px blendet den Knopf bei einem Text aus, der dann in zwei Zeilen passt; der Ablauf wählt diesen Text nachweislich aus.
   - Eine Funktionskarte mit mehr als zwei Rechten zeigt „Mehr anzeigen“; nach dem Aufklappen ist jedes `li[data-right]` im Sichtbereich.
   - Mit `expectPaper` (Druck) auf „Wer darf was?“ ist kein Knopf sichtbar und die Rechte-Liste nicht abgeschnitten (`scrollHeight == clientHeight`).
5. Bestehende Flows in `web/e2e/flows/core` laufen weiter. Klicken oder fokussieren sie etwas innerhalb einer eingeklappten Liste (z. B. „Details“ einer Recht-ID in `rollen.spec.ts`, `wer-darf-was.spec.ts`, `person-einrichten.spec.ts`), klappen sie vorher auf. Prüfungen per `toHaveText` und `getByText` bleiben gültig, weil der Text im DOM steht.
6. `./scripts/browsercheck --core` ist grün (360 px und Desktop, hell und dunkel, axe ohne neue Befunde, keine CSP- oder Konsolenfehler) für Funktionen, „Wer darf was?“, Personen-Assistent und Modul-Einrichtung.
7. `./scripts/check` ist grün, darunter i18ncheck (de und en), `vocabulary.test.ts`, `no-fixed-colors.test.ts` und `focus-ring.test.ts`. Letzterer erfasst die Klassen des neuen Knopfs automatisch.

## Sicherheit & Datenschutz
Nur Darstellung. Keine neuen Daten, Endpunkte oder Rechte. Der Zustand wird nirgends gespeichert. Eingeklappter Text bleibt im DOM und damit für Screenreader vollständig lesbar: Das ist gewollt, versteckt wird nur visuell. Warnungen und Folgen-Hinweise bleiben bewusst immer ganz sichtbar (siehe „Nicht im Umfang“), damit niemand eine Konsequenz übersieht.

## Bedienung
Kein Assistent. Der Knopf liegt direkt unter dem Text, ist 48 px hoch und per Tab erreichbar. Er nutzt nur Material-3-Tokens und einen sichtbaren Fokusring. Texte über i18n (`description.more`/`.less`, de und en).

## Später
- Dasselbe Muster in den Modul-Oberflächen (`web/finanzen`, `web/imkerei`, `web/beitraege`, `web/spenden`, `web/chat`), wenn dort lange Texte auffallen.
- Den Zustand je Seite merken, falls der Maintainer das nach dem Test wünscht.
