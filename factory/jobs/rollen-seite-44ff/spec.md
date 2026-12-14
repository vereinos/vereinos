# Rollen-Editor als eigene Seite, Rechte mit Voraussetzungen

## Ziel
Wer im Verein Rollen pflegt, arbeitet heute in einem engen Dialog mit einer langen, flachen Rechteliste. Dabei entstehen leicht unsinnige Rollen, etwa „Mitglieder ändern“ ohne „Mitglieder lesen“. Danach gibt es eine eigene Seite mit Schritten (Name → Rechte nach Bereichen → Zusammenfassung). Rechte können andere voraussetzen, Kern und Editor halten das ein, und bestehende Rollen funktionieren weiter.

## Umfang
**Kern – Voraussetzungen**
- `core/internal/access`: `Requires(Right) []Right` (direkte Voraussetzungen, Kopie). Festgelegt: `members.write→members.read`, `roles.write→roles.read`, `accounts.invite→accounts.read`, `accounts.manage→accounts.read` (Präfix `core.` bei allen). Ein Test prüft, dass alles im Katalog ist und es keine Zyklen gibt. `MCPUse` bleibt ohne Voraussetzungen.
- Annahme: Eine Voraussetzung ist eine Regel für die *Definition* einer Rolle, kein implizites Recht. `HasRight`, die Rolle admin und `Explicit` bleiben unverändert, Rechte werden also nicht wirksam erweitert.
- `manifest`: neues Feld `provides.right_requires` (`{recht: [recht…]}`). Regeln in `Validate`: Schlüssel und Werte stehen in den eigenen `provides.rights`, kein Selbstbezug, keine Doppelten, keine Zyklen, höchstens 8 Voraussetzungen je Recht. Jeder `role_hints`-Eintrag muss in sich abgeschlossen sein. `ParseInstalled` toleriert Verstöße: Das Feld fällt als Ganzes weg, gemeldet wird `ignored` „provides.right_requires“ (wie bei `right_names`). `sdk/module.schema.json` bekommt das Feld, `sdk/pflicht-endpunkte.md` einen Abschnitt dazu.
- `roles.Catalog`: `GroupRight.Requires` (Kern aus `access`, Modul aus Manifest), dazu `Catalog.Requires(r)`. `GET /api/v1/roles/rights` liefert je Recht in `groups[].rights[]` das Feld `requires` (immer ein Array, direkte Voraussetzungen).
- Prüfung in `CreateRole`, `SetRights` und `ApplyDefinitionsFrom` (gemeinsame Funktion) nach der Regel **„keine neue Lücke“**: Fehlt im Ergebnis eine Voraussetzung, ist das nur erlaubt, wenn genau diese Lücke (Recht, Voraussetzung) schon in der gespeicherten Rolle bestand. Beim Anlegen gibt es keine alten Lücken. Sonst antwortet der Kern mit `400 {"error":"invalid","fields":{"rights":"missing_requirement"}}`, so wie heute bei `unknown_right`. Verweist eine Voraussetzung auf ein Recht außerhalb des Katalogs (Modul entfernt), zählt sie nicht.
- Bestehende Rollen: keine Migration, keine Datenkorrektur. Lesen und Rechteprüfung bleiben wie bisher, der Editor ergänzt beim nächsten Speichern.
- Vorgeschlagene Rollen (`modules/rolehints.go`): `missing` enthält auch fehlende Voraussetzungen der vorgeschlagenen Rechte, damit „erweitern“ keine neue Lücke erzeugt. Transport: Fehlercode `missing_requirement` bekommt in `vos stand apply` (CLI) und `admin-transport.tsx` einen verständlichen Text.

**Imkerei**
- `modules/imkerei/module.json`: `right_requires` mit `staende.schreiben→staende.lesen` und `nachweise.drucken→staende.lesen`. Die Version steigt von 2026.11.7 (Stand main) auf 2026.11.8. Der Eintrag `imkerei` in `packaging/module-images.json` wird entfernt, bis ein Release ihn neu pinnt. Die `role_hints` sind schon abgeschlossen.

**Oberfläche (`web/app`)**
- Neue Seiten `ROLES_PATH/neu` und `ROLES_PATH/:id` (`pages/role-edit.tsx`). Der Dialog in `components/role-editor.tsx` entfällt, `pages/roles.tsx` verlinkt auf die neuen Seiten. Fehlerzuordnung `roleProblem` und Wiederanmeldung (reauth) bleiben erhalten.
- Schritt 1 „Name“ (Kennung nur beim Anlegen). Schritt 2 „Rechte“: Bereiche Kern und je Modul, standardmäßig eingeklappt, im Kopf „N von M ausgewählt“. Je Recht stehen Name und kurze Erklärung da. Für Kern-Rechte gibt es neue i18n-Schlüssel `roles.rightShort.*` als Titel, der bisherige Text `roles.right.*` dient als Erklärung. Modul-Rechte zeigen `right_names` und die Kennung. Schritt 3 „Zusammenfassung“: Name, ausgewählte Rechte je Bereich, automatisch ergänzte Rechte markiert, dann Speichern.
- Abhängigkeiten werden transitiv in `lib/roles.ts` berechnet (reine Funktionen, getestet). Ankreuzen wählt die Voraussetzungen mit, darunter steht „benötigt: …“. Abwählen einer Voraussetzung, die angekreuzte Rechte brauchen, öffnet eine Rückfrage, die die abhängigen Rechte nennt und anbietet, sie mit abzuwählen oder abzubrechen. Hat eine gespeicherte Rolle Lücken, ergänzt der Editor sie beim Öffnen und zeigt einen Hinweis.
- Die Seitenhülle ist eine eigene Komponente mit einer Stelle für eine spätere Bedingung („nur am Computer“), z. B. eine Prop oder ein Wrapper. Die Bedingung selbst gehört nicht in diesen Job.
- `docs/hilfe/de|en/rollen.md`, `docs/rollen.md` (Abschnitte „Rechtemodell“, „In der Oberfläche“ und „API“) sowie der Architektur-Abschnitt 4 bekommen jeweils einen Satz zu `right_requires`.

## Nicht im Umfang
- „Nur am Computer“ für kritische Verwaltungsseiten (eigener Job).
- Erklärungstexte für Modul-Rechte im Manifest (`right_descriptions`).
- Automatisches Ergänzen von Voraussetzungen beim Transport oder per API. Der Kern lehnt nur ab.
- Voraussetzungen über Modulgrenzen hinweg (Modul-Recht → Kern-Recht).

## Akzeptanzkriterien
1. `access`-Test: Jede Voraussetzung liegt im Kern-Katalog, der Graph ist zyklenfrei, `Requires` gibt eine Kopie zurück.
2. Tabellentest `manifest`: Fremdes Recht, unbekanntes Recht, Selbstbezug, Zyklus (a→b→a) und ein nicht abgeschlossener `role_hint` werden von `Parse`/`vos module validate` abgelehnt. `ParseInstalled` liefert dasselbe Manifest ohne `right_requires` und `ignored` enthält „provides.right_requires“.
3. `vos module validate modules/*/module.json` ist grün. Das Schema akzeptiert das Imkerei-Manifest und lehnt einen Nicht-Array-Wert ab.
4. `GET /api/v1/roles/rights` liefert `requires` je Recht: `core.members.write` → `["core.members.read"]`, `imkerei.staende.schreiben` → `["imkerei.staende.lesen"]`, sonst `[]`.
5. `POST /api/v1/roles` mit `core.members.write` ohne `core.members.read` ergibt 400 und `fields.rights = missing_requirement`, mit beiden ergibt es 201.
6. Eine Altrolle (per SQL nur mit `core.members.write`) bleibt lesbar und wirkt unverändert. `PUT …/rights` mit unveränderter Lücke plus einem unabhängigen neuen Recht ergibt 200. Das Entfernen von `core.roles.read` aus einer Rolle mit `core.roles.write` ergibt 400.
7. `ApplyDefinitionsFrom` (Transport und vorgeschlagene Rollen) hält dieselbe Regel ein. Eine Erweiterung über `role_hints` füllt fehlende Voraussetzungen in `missing` und gelingt (Test in `modules`).
8. Vitest `lib/roles`: transitive Voraussetzungen, abhängige Rechte beim Abwählen, Ergänzen von Lücken beim Laden.
9. Vitest Seite: Anlegen über drei Schritte. Ankreuzen von „Mitglieder ändern“ setzt „Mitglieder lesen“ und zeigt „benötigt“. Abwählen von „Mitglieder lesen“ zeigt die Rückfrage mit „Mitglieder ändern“. Bereiche sind eingeklappt und der Zähler stimmt. `missing_requirement` zeigt einen Text, nie den Code.
10. `./scripts/check` grün (inkl. i18ncheck de+en, keine festen Farben). `./scripts/browsercheck --core` zeigt Rollen-Liste und Editor-Seite bei 360 px und auf dem Desktop, hell und dunkel, ohne axe- und CSP-Fehler.

## Sicherheit & Datenschutz
- Keine neuen personenbezogenen Daten. Das Audit-Protokoll bleibt wie bei `SetRights`/`CreateRole`.
- Voraussetzungen verleihen keine Rechte. Der Schutz vor Rechteausweitung (`mayManage`) prüft weiter die vollständige Rechtemenge, ergänzte Voraussetzungen eingeschlossen.
- Modulgrenze: Ein Modul darf nur eigene Rechte verknüpfen, der Kern-Namensraum bleibt unberührt. Ein fehlerhaftes installiertes Manifest legt weder den Katalog noch den Kernstart lahm (`ParseInstalled`).
- Zyklenprüfung und die Grenze von 8 Voraussetzungen je Recht halten die Prüfung linear und begrenzt.

## Bedienung
Die Seite ist ein Bearbeitungsformular mit Schritten und kein Einführungsassistent. Deshalb gibt es dort kein „Später“/„Jetzt nicht“, sondern „Zurück“, „Weiter“ und „Abbrechen“ (mit Rückfrage bei ungespeicherten Änderungen). Material-3-Tokens aus `web/ui`, alle Texte über i18n (de + en), Hilfe-Link auf `rollen`. Die Bereiche sind per Tastatur auf- und zuklappbar (`aria-expanded`), der Zähler wird angesagt.

## Vorbild
hitobito: Rollen mit gebündelten Berechtigungen je Gruppe. Home Assistant: Abhängigkeiten im Manifest deklariert, vom Kern geprüft.

## Später
- „Nur am Computer“ für die Editor-Seite (eigener Job, Hülle vorbereitet).
- `provides.right_descriptions` für Erklärungen zu Modul-Rechten.
- Optional: Voraussetzungen beim Transport automatisch ergänzen und im Plan anzeigen.
