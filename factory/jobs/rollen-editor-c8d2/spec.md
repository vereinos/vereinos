# Rollen-Editor in der Verwaltung

## Ziel
Wer Rollen verwaltet, kann sie heute unter *Verwaltung → Rollen* nur ansehen. Anlegen, Rechte setzen, Umbenennen und Löschen gehen nur über die API, und Modul-Rechte erscheinen dabei als rohe Kennungen wie `imkerei.staende.lesen`. Danach geht all das in der Oberfläche: Die Rechte sind verständlich beschriftet und nach Kern und Modulen gruppiert. Rechte, die man nicht vergeben darf, sind erklärt und lassen sich nicht wählen.

## Umfang
**Kern: Bezeichnungen für Modul-Rechte (minimal, keine Migration)**
- Manifest: neues optionales Feld `provides.right_names`: `{"<recht>": {"de": "…", "en": "…"}}`. In `sdk/module.schema.json` und `core/internal/manifest` (Struct und `Validate`): Jeder Schlüssel muss in `provides.rights` stehen, `de` und `en` sind Pflicht, je 1–64 Zeichen ohne Steuer- oder Formatzeichen. Fehlt ein Name, ist das erlaubt, und die Oberfläche zeigt die Kennung.
- `modules/imkerei/module.json`: Namen für alle drei Rechte ergänzen. Das ist nur eine Manifest-Änderung ohne neues Image. Verlangt `./scripts/check` dafür eine neue Version, wird sie nach den Konventionen erhöht.
- `roles.Catalog` merkt sich je Modul-Recht die Modul-Kennung, den Modulnamen (`manifest.name`) und den Rechtenamen.
- `GET /api/v1/roles/rights` bekommt zusätzlich `groups`. `rights` bleibt unverändert, weil `vos` und `stand` es lesen:
  `{"rights":[…], "groups":[{"module":"core","rights":[{"id":"core.members.read"}]}, {"module":"imkerei","name":{"de":"Imkerei","en":"…"},"rights":[{"id":"imkerei.staende.lesen","name":{"de":"…","en":"…"}}]}]}`.
  Die Reihenfolge entspricht dem Katalog. `name` fehlt, wenn es keinen gibt. Das Recht `core.roles.read` bleibt nötig wie bisher.
- Doku: `docs/rollen.md` (Lücke „keine Bezeichnungen“ schließen, Abschnitte „API“ und „In der Oberfläche“), `sdk/`-Doku zum Manifestfeld.

**Oberfläche (`web/app`)**
- `lib/roles.ts`: Dazu kommen `createRole`, `renameRole`, `setRoleRights`, `deleteRole`, `listRightGroups`, `suggestRoleId(name)` und `rightsGrantable(grants, right)`.
- `pages/roles.tsx`: Mit `core.roles.write` erscheinen „Rolle anlegen“ sowie je eigener Rolle „Rechte bearbeiten“, „Umbenennen“ und „Löschen“. Ohne das Recht bleibt die Seite lesend wie heute. `admin` ist immer nur lesend und trägt den Hinweis „Eingebaut – alle Rechte“.
- Neuer Dialog `components/role-editor.tsx` für Anlegen und Rechte bearbeiten:
  - Beim Anlegen gibt es einen Namen und eine Kennung. Die Kennung wird aus dem Namen vorgeschlagen (Kleinbuchstaben, ä→ae, ö→oe, ü→ue, ß→ss, alles andere wird zu `-`, beginnt mit einem Buchstaben, höchstens 32 Zeichen, nicht `rights`) und bleibt bis zum Speichern änderbar. Ein Hinweis sagt, dass sie danach fest ist.
  - Die Rechte sind Checkboxen, gruppiert nach „Verein (Kern)“ und je Modul mit dem Modulnamen in der aktuellen Sprache (sonst `en`, sonst Kennung). Kern-Rechte tragen die vorhandenen Bezeichnungen `roles.right.*`, Modul-Rechte den Namen aus `groups` (sonst die Kennung).
  - Gespeicherte Rechte, die nicht mehr im Katalog stehen (entferntes Modul), stehen unter „Rechte entfernter Module“, nur lesend. Sie werden beim Speichern unverändert mitgeschickt.
- Eigene Rechte: Bei `admin` alle außer den expliziten Rechten. Sonst gilt die Vereinigung der Rechte der eigenen Rollen (`rolesOf(self)` und `effectiveGrants`, wie auf der Kontenseite). Das deckt auch Modul-Rechte ab, die `/me/rights` nicht liefert.
- Gegen Rechteausweitung (nur als Erklärung, entscheiden tut der Kern):
  - Rechte, die man selbst nicht hat, sind ausgegraut. Der Grund steht sichtbar daneben („Du hast dieses Recht selbst nicht“).
  - Umbenennen und Löschen sind deaktiviert, wenn `mayManage` falsch ist, ebenfalls mit Grund.
- Umbenennen: kleiner Dialog mit Namensfeld (`PATCH`).
- Löschen: Rückfrage, bei der „Abbrechen“ den Fokus hat.
  - Sie nennt die Zahl der Konten mit dieser Rolle (`principalsOf`) und dass diese Konten die Rechte der Rolle verlieren, wenn keine andere Rolle sie gibt. Die API kennt kein `409 in use`: Zuweisungen werden mit gelöscht und protokolliert.
  - Hat man die Rolle selbst, gibt es eine zusätzliche Warnung, und danach werden die eigenen Rechte neu geladen.
- Alle Schreibaufrufe laufen über `useReauth` (`403 reauth_required` → Bestätigungsdialog wie bei Konten). Abbrechen ändert nichts.
- Fehlertexte über i18n:
  - `409 exists`: „Kennung schon vergeben“, am Feld.
  - `400 invalid` mit `fields`: je Feld (`required`, `invalid`, `reserved`, `too_long`, `invalid_chars`, `unknown_right` → Katalog neu laden).
  - `403 forbidden`: „Niemand vergibt mehr, als er selbst hat“.
  - `404`: „Rolle gibt es nicht mehr“, Liste neu laden.
  - `409 builtin`: „Eingebaute Rolle kann nicht geändert werden“.
  - Sonst ein allgemeiner Fehler mit „Erneut versuchen“.
- i18n: alle Texte in `locales/de` und `locales/en`.
- Hilfe: `docs/hilfe/de/rollen.md` und `docs/hilfe/en/rollen.md` mit festen `##`-IDs (`anlegen`, `rechte`, `ausweitung`, `loeschen`), verlinkt aus der Seite.

## Nicht im Umfang
- Rollen-Vorschläge von Modulen (`provides.role_hints`), Gruppen und Rollen je Gruppe.
- Zuweisen und Entziehen von Rollen: Das bleibt auf der Kontenseite.
- Änderung der Rollen-API selbst (Regeln, Fehlercodes) und eine Migration.

## Akzeptanzkriterien
1. Go-Tests `manifest`: `right_names` mit unbekanntem Recht, ohne `de` oder `en`, mit leerem, zu langem oder Steuerzeichen-Namen wird abgelehnt. Ein Manifest ohne `right_names` bleibt gültig. `vos module validate modules/*/module.json` ist grün.
2. Go-Test `roles/http`: `GET /api/v1/roles/rights` liefert `rights` wie bisher und `groups` in Katalogreihenfolge mit Modulname und Rechtenamen. Bei einem Modul-Recht ohne Namen fehlt `name`. Die bestehenden Tests von `core/cmd/vos` und `stand` bleiben unverändert grün.
3. vitest `suggestRoleId`: „Kassenwart“ → `kassenwart`, „Übungsleitung Jugend“ → `uebungsleitung-jugend`, „2. Vorsitz“ → beginnt mit einem Buchstaben, ein langer Name wird auf 32 Zeichen gekürzt, „Rights“ wird nicht zu `rights`.
4. vitest Seite: Ohne `core.roles.write` gibt es keine Bearbeiten-Knöpfe. `admin` hat nie Bearbeiten-, Umbenennen- oder Löschen-Knöpfe.
5. vitest Editor: Als Nicht-Admin sind nur eigene Rechte wählbar. Fremde Rechte sind `disabled` und tragen den sichtbaren Grund. Gruppenüberschriften zeigen den Modulnamen. Ein Modul-Recht ohne Namen zeigt die Kennung.
6. vitest: Anlegen schickt `POST` mit `id`, `name`, `rights`. Bei `409 exists` steht der Fehler am Kennungsfeld, und der Dialog bleibt offen.
7. vitest: Ein gespeichertes Recht außerhalb des Katalogs erscheint unter „Rechte entfernter Module“ und ist im `PUT …/rights` weiter enthalten.
8. vitest: Löschen zeigt die Zahl der Konten, „Abbrechen“ hat den Fokus. Erst die Bestätigung schickt `DELETE`. Bei der eigenen Rolle erscheint die zusätzliche Warnung.
9. vitest: `403 reauth_required` öffnet den Bestätigungsdialog. Nach der Bestätigung wird der Aufruf einmal wiederholt, nach Abbrechen nicht.
10. vitest: `403`, `404`, `409 builtin` und `500` zeigen die i18n-Texte, nie den rohen Code. Die i18n-Tests finden jeden Schlüssel in `de` und `en`.
11. `./scripts/browsercheck --core` auf `/verwaltung/rollen` mit offenem Editor: 360 px und Desktop, hell und dunkel, keine CSP- oder Konsolenfehler, axe ohne Befund, Klickflächen mindestens 48 px, keine festen Farben (`no-fixed-colors.test.ts`).
12. `./scripts/check` ist grün. `hilfe_test` und `translations_test` finden die neue Hilfeseite in beiden Sprachen.

## Sicherheit & Datenschutz
- Es gibt keine neuen Rechte. Lesen braucht `core.roles.read`, Schreiben `core.roles.write` plus frische Bestätigung. Rechteausweitung, `builtin` und letzte Administration prüft weiterhin allein der Kern. Die Oberfläche erklärt die Regeln nur.
- Der Katalog liefert nur Manifest-Daten, keine personenbezogenen Daten. Beim Löschen wird nur die Zahl der Konten angezeigt, keine Kennungen.
- Im Browser wird nichts gespeichert. Logs bleiben ohne Namen von Rollen. Das Prüfprotokoll bleibt unverändert (`role.*`).
- Modulgrenze: Module liefern nur Text im Manifest, der Kern prüft ihn bei der Validierung. React rendert ihn als Text, nie als HTML.

## Bedienung
Die Dialoge folgen Material 3 (Tokens aus `web/ui`) und sind ab 360 px einspaltig. Die Gruppen lassen sich einklappen, das Speichern bleibt sichtbar. Ein Dialog hat „Abbrechen“ statt „Später“/„Jetzt nicht“, denn er ist kein Assistent. Alle Texte laufen über i18n (de und en), die Hilfe-Links gehen auf `docs/hilfe/*/rollen.md`.

## Vorbild
Home Assistant und YunoHost: Module melden ihre Rechte mit Anzeigenamen im Manifest an, vergeben werden sie zentral. Kubernetes RBAC: „Niemand vergibt mehr, als er selbst hat“. hitobito: Rollen bündeln Rechte.

## Später
- `provides.role_hints` (Rollen-Vorschläge von Modulen) und der Assistent „Rollen einrichten“.
- Gruppen und Rollen je Gruppe.
- Rechtenamen in weiteren Sprachen über Codeberg Translate.
