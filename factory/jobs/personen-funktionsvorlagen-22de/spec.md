# Personen W1b: Fertige Funktionen (Funktionsvorlagen)

## Ziel
Vereinsleitungen müssen heute jede Rolle selbst aus 24 Kern-Rechten und Modulrechten zusammensetzen (Kassenwart über drei Module rund 25 Klicks, inventar.md 3.3) und sehen nirgends, was eine Rolle in Alltagssprache erlaubt oder wer sie hat. Danach wählen sie eine fertige **Funktion** (Vorsitz, Kassenwart, …) mit einem Satz „für wen“ und einer Liste „Kann: …“ und legen sie mit einem Klick an. Installierte Module ergänzen sie automatisch.

## Umfang
**Kern (Go): Vorlagen als Code-Konstanten, keine Migration.**
- Neu `core/internal/roles/templates.go`: `type Template struct{ ID string; Core []access.Right; Scoped bool }`, `Templates()` gibt eine Kopie zurück. Kennungen = vorhandene `role_hints`-Kennungen der Module, damit Modulvorschläge auf dieselbe Funktion treffen:

  | ID | Funktion | Kern-Rechte | Modulrechte kommen aus Hint |
  |---|---|---|---|
  | `vorstand` | Vorsitz | members.read/write, accounts.read/invite/manage, roles.read/write, groups.read/write, departments.write, mail.broadcast, mail.mandatory, calendar.manage | `vorstand` |
  | `kassenwart` | Kassenwart | keine (Mitgliederdaten nur über das Beitragsmodul, Datensparsamkeit) | `kassenwart` |
  | `schriftfuehrung` | Schriftführung | members.read/write, groups.read/write, mail.broadcast | – |
  | `abteilungsleitung` | Abteilungsleitung, `Scoped` | members.read, members.write, mail.broadcast | – |
  | `abteilungskassierer` | Abteilungskassierer | keine | `abteilungskassierer` |
  | `kassenpruefer` | Kassenprüfung | keine | `kassenpruefer` |

  Bewusst nicht in Vorlagen: club.write, system.read, modules.manage, privacy.manage, ai.manage, terminal.use, mcp.use, transport.apply, guests.invite, members.birthdate (Technik und besonders schützenswerte Daten bleiben bei `admin` bzw. eigenen Funktionen).
- `Catalog` merkt sich beim `NewCatalog` die `provides.role_hints` der registrierten Manifeste (nur intern, **kein neues Feld in module.json**); `Catalog.HintRights(roleID)` = Vereinigung aller Hint-Rechte dieser Kennung samt Voraussetzungen (`WithRequirements`).
- Neuer Handler unter **`/api/v1/role-templates`** (eigener Pfad, damit keine bestehende Rolle mit Kennung `templates` verdeckt wird; in `vos-core` neben `roles.Prefix` einhängen):
  - `GET` (Recht `core.roles.read`): je Vorlage `id`, `scoped`, `rights` (Kern + HintRights, sortiert), `state` `create|extend|present` wie bei Modulvorschlägen, `missing`, `role_name`, `role_rights`, `holders` (nur Zahl), `allowed` + `reason` (`escalation`, `empty` wenn keine Rechte, d. h. kein passendes Modul installiert).
  - `POST /{id}` (Recht `core.roles.write`, frische Bestätigung wie die Rollen-API): Body `{name, from_name, from_rights}`; legt per `ApplyDefinitionsFrom(…, Origin{Source: "core_template"}, …)` an oder ergänzt um `missing`. Name kommt aus i18n des Browsers, Prüfung wie `CreateRole`. Eskalationsregeln, Gruppen-Reichweite (`ConfirmReach`) und Prüfprotokoll unverändert über `ApplyDefinitions`.
- Tabellengetriebene Tests: Vorlagen-IDs gültig, nie `admin`, `Scoped`-Vorlagen enthalten nur `access.Scopable`-Rechte, keine Vorlage enthält `access.Explicit`-Rechte; HintRights verschmilzt `kassenwart` aus finanzen+beitraege+spenden.
- Go-Test über `modules/*/module.json`: jedes Recht in `provides.rights` hat `right_names` de und en (Entwurf Entscheidung 2: fehlender Klartext ist ein Fehler).

**Gemeinsamer Baustein `web/app/src/lib/right-sentences.ts`** (wird von W1c „Was darf <Name>?“ wiederverwendet):
```ts
export interface RightSentence { right: string; text: string; module: string /* 'core' | Modul-ID */ }
export interface SentenceGroup { module: string; title: string; sentences: RightSentence[] }
export function makeRightSentences(groups: readonly RightGroup[], t: TFunction, lang: string): {
  rightSentence(rightId: string): RightSentence;      // Kern: roles.rightShort.*, Modul: right_names[lang] → en → Kennung
  groupedSentences(rightIds: readonly string[]): SentenceGroup[]; // Kern zuerst, dann Module in Katalog-Reihenfolge; ohne Doppelte
};
export function useRightSentences(): ReturnType<typeof makeRightSentences>; // lädt GET /api/v1/roles/rights einmal
```
Texte in Verbform („Mitglieder ändern“, „Kassenbuch, Konten und Auswertungen ansehen“). Die vorhandenen Werte von `roles.rightShort.*` sind schon Verbformen; fehlende/ungeeignete ergänzt dieser Job als **neue** Schlüssel `rights.sentence.<right_key>` nur dort, wo nötig, bestehende Schlüssel werden nicht umbenannt (W1a ändert parallel nur Werte). Die Kennung steht nie im Text, nur im Feld `right`. Test `right-sentences.test.ts`: Kern und Modul, Gruppierung, Fallback, jedes `CORE_RIGHTS` hat Satz in de und en.

**Oberfläche**
- `pages/roles.tsx` wird die Seite „Funktionen“ (Route `/verwaltung/rollen` bleibt): oben „Fertige Funktionen“ als Karten (Name, „für wen“, „Kann: …“ aus `groupedSentences(template.rights)`, Knopf „Funktion anlegen“ bzw. bei `extend` „Ergänzen“ mit Satzliste der neuen Rechte und „wirkt für N Personen“, bei `present` Link „Funktion anpassen“, bei `empty` Hinweis „Bekommt ihre Rechte aus Modulen für Kasse, Beiträge oder Spenden“). Darunter „Funktionen des Vereins“: je Karte Name, „Kann: …“ (zur Laufzeit abgeleitet, nicht gespeichert), Knöpfe „Funktion anpassen“ (= bestehender Editor `role-edit.tsx`), Umbenennen, Löschen; Kennung und Rechte-IDs nur unter aufklappbaren „Details“.
- Aufklapper „Wer hat diese Funktion?“ je Karte, nur vorhandene Schnittstellen: `GET /roles/{id}/principals` + `listAccounts()` (Name, Link zum Mitglied `/verwaltung/mitglieder/:id`), `GET /roles/{id}/scoped` („nur für Abteilung X“), `GET /roles/{id}/groups` (Link zur Gruppe, „alle in Gruppe X“). Ohne `core.accounts.read` nur die Zahl.
- Abteilungsleitung-Karte: Satz „Gilt nur für eine Abteilung. Vergeben bei den Zugängen mit „Nur für eine Abteilung“.“
- Doppelvorschläge: `preselectedRoleHints` in `lib/modules.ts` wählt auch `state === 'extend' && allowed` vor; Hervorhebung und „wirkt für N Personen“ bleiben.
- Neue Texte de+en unter `roles.templates.*` und `roles.functions.*` mit Wortschatz „Funktion“/„Zugang“; Navigationslabel `nav.roles` bekommt nur einen neuen Wert („Funktionen“), falls W1a das nicht schon tut (Merge-Konflikt dann zugunsten W1a).
- Hilfe `docs/hilfe/{de,en}/rollen.md`: neuer Abschnitt „Fertige Funktionen“ `{#vorlagen}` (Tabelle Funktion/für wen/kann), „Funktion anpassen“, Satz „Eine Funktion ist eine Aufgabe im Verein, zum Beispiel Kassenwart.“, Absatz zu Chat; `module.md#vorgeschlagene-rollen` nennt das Vorauswählen. `docs/rollen.md` (Entwicklerdoku): Abschnitt „Funktionsvorlagen“ mit API.

## Nicht im Umfang
Personenseite und „Was darf <Name>?“ (W1c), Umbenennen bestehender i18n-Schlüssel (W1a), Assistenten „Person einrichten“ (Welle 2), „Abteilungsleitung ernennen“ an der Abteilung (Welle 3), neue Felder in `module.json`, Änderungen an Modul-Hints, Speicherung von Vorlagen in der Datenbank, „Keine besondere Funktion“ als Karte (kommt mit dem Assistenten).

## Akzeptanzkriterien
1. `go test ./core/internal/roles/...`: Vorlagen-Tests aus „Umfang“ grün; `POST /api/v1/role-templates/kassenwart` mit finanzen+beitraege+spenden im Katalog legt eine Funktion mit allen 12 Hint-Rechten an, Prüfprotokoll mit `source=core_template`.
2. Eskalation: Ein Konto mit `core.roles.write`, aber ohne `finanzen.buchen`, bekommt für `kassenwart` `allowed=false, reason=escalation`; `POST` antwortet 403, nichts wird geändert (Test).
3. `POST /api/v1/role-templates/admin` → 404; keine Vorlage ändert die eingebaute Rolle `admin` (Test über `ApplyDefinitions`-Weg).
4. Bestehende Funktion `vorstand` (aus Finanzen-Hint) → `GET` zeigt `extend` mit fehlenden Kern-Rechten; „Ergänzen“ fügt nur `missing` hinzu, mit veraltetem `from_rights` → 409.
5. Ohne Finanzmodule: Kassenwart, Abteilungskassierer, Kassenprüfung zeigen `empty`, Knopf gesperrt mit Hinweistext.
6. `right-sentences.test.ts` grün; Rollen-Seite zeigt nirgends eine Kennung außerhalb von „Details“ (vitest: kein `core.`/`finanzen.` im sichtbaren Text).
7. Ändert jemand die Rechte einer Funktion im Editor, zeigt die Karte danach die neue „Kann“-Liste ohne Neuladen der Seite.
8. „Wer hat diese Funktion?“ listet direkte, Abteilungs- und Gruppen-Inhaber mit Links (vitest mit Mock-Antworten); ohne `core.accounts.read` nur Zahl.
9. Modulinstallation mit bestehender Funktion `kassenwart`: Vorschlag ist vorausgewählt und hervorgehoben (`admin-modules-role-hints.test.tsx` angepasst).
10. `./scripts/check` grün; `./scripts/browsercheck --core` ohne Befund für `/verwaltung/rollen` (360 px, hell/dunkel, axe).

## Sicherheit & Datenschutz
„Niemand vergibt mehr, als er selbst hat“ gilt unverändert, weil jede Anlage über `ApplyDefinitions` läuft; der Kern berechnet `allowed` selbst, die Oberfläche zeigt es nur. Vorlagen enthalten nie `admin`, nie explizite Rechte (`core.mcp.use`) und nie Technik-Rechte. Vorauswahl bei „Ergänzen“ ändert Rechte bestehender Inhaber: deshalb hervorgehoben mit Zahl der Betroffenen, Bestätigung der Installation wie bisher, Reichweiten-Bestätigung bei Regelgruppen bleibt. „Wer hat diese Funktion?“ zeigt Namen nur mit `core.accounts.read` (wie die Konten-Seite), keine neue Datenart, keine neue Löschfrist. **Chat** hat keine Rechte und ist bewusst für alle Zugänge (nicht Gäste) sichtbar (`ModuleVisible` bei leerer Rechteliste); es taucht daher in keiner „Kann“-Liste auf, die Hilfe sagt das ausdrücklich. Vergeben/Anlegen bleibt auf dem Handy gesperrt (`desktop-only`).

## Bedienung
Kein Assistent in diesem Job. Karten statt Tabelle, ein Knopf je Karte, alle Texte über i18n (de+en), Material-3-Tokens. Anlegen fragt mit Passkey nach, wenn fällig, danach Hinweis „Funktion angelegt. Vergeben kannst du sie bei den Zugängen.“ mit Link.

## Vorbild
DLRG-Berechtigungsgruppen („Beinhaltet“ + „Zu beantragen für …“): wir übernehmen „für wen“ und Rechte in Aufgabensprache. Planning Center „Personen nach Berechtigung“: Vorbild für „Wer hat diese Funktion?“. Eigener Mechanismus der Modulvorschläge (`role_hints`, Zustände create/extend/present) wird für Kernvorlagen wiederverwendet.

## Später
Vorlagen für Jugendwart, Trainer, Öffentlichkeitsarbeit, Datenschutz-Ansprechperson (Teams fehlen im Datenmodell); „Funktion für eine Abteilung vergeben“ direkt von der Karte (Welle 3); Vorlage beim Kern-Update automatisch nachziehen.
