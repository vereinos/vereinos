# Module: Rollenvorschläge beim Hinzufügen (Teil 1: `provides.role_hints`)

## Ziel
Wer ein Modul installiert, muss heute selbst herausfinden, welche Rolle welche Modul-Rechte braucht, und sie im Rollen-Editor zusammenklicken. Künftig schlägt das Modul im Manifest passende Rollen vor; der Zustimmungsdialog unter *Verwaltung → Module* zeigt sie, und nach Bestätigung legt der Kern sie an oder erweitert bestehende Rollen – nie ohne Zustimmung, nie mit Zuweisungen, immer unter den Eskalationsregeln (Konzept `docs/konzept-vereinsstruktur.md` Abschnitt 3, E10).

## Umfang
- **Schema** `sdk/module.schema.json`: optional `provides.role_hints`, Liste (höchstens 10) aus `{role, name:{de,en}, rights:[…]}`. `role` mit dem Muster der Rollen-Kennungen, `admin` per `not`/Muster abgelehnt, in der Liste eindeutig; `name` je Sprache wie `right_names` (1–64 Zeichen, nicht nur Leerzeichen, ohne Steuerzeichen); `rights` 1–32, eindeutig.
- **Manifest-Prüfung** `core/internal/manifest`: `validateRoleHints` – jedes Recht steht in `provides.rights` des Moduls (also `<id>.*`, nie `core.*` oder fremd), `admin` und eingebaute Rollen-Kennungen abgelehnt, Formatzeichen in Namen abgelehnt (wie `validateRightNames`). `ParseInstalled` lässt ungültige `role_hints` weg und meldet `provides.role_hints` in `ignored`. `vos module validate` prüft mit. Doku in `sdk/pflicht-endpunkte.md` (neuer Abschnitt „Vorgeschlagene Rollen (optional)“).
- **Katalog** (Supervisor `core/internal/supervisor/catalog.go` → `modules/client.go` → `GET /api/v1/modules/catalog`): je Eintrag `role_hints`, vom Kern angereichert je Vorschlag um `state` (`create` | `extend` | `present`), `missing` (Rechte, die der Rolle fehlen), `role_name`/`role_rights` der bestehenden Rolle, `holders` (Zahl der direkt Zugewiesenen, `HolderCounts`) und `allowed` + `reason` (`builtin`, `escalation`) für das anfragende Konto. `present` (Rolle hat schon alle Rechte) blendet die Oberfläche aus – so funktioniert derselbe Abschnitt bei Installation und Update.
- **Übernahme** neuer Endpunkt `POST /api/v1/modules/{id}/role-hints`, `manage(true, …)` (Recht `core.modules.manage` **und** frische Bestätigung; zusätzlich gelten die Regeln von `roles`). Body `{"lang":"de|en","apply":[{"role","from_name","from_rights"}]}` (max. 4 KiB, `DisallowUnknownFields`). Name und Rechte kommen aus dem **installierten** Manifest (`ParseInstalled`), nie aus der Anfrage; `from_*` sind die gesehene Rolle (fehlen bei `create`). Der Kern baut `[]roles.Change` (Create mit `name[lang]`; Erweitern = Vereinigung aus bestehenden und Vorschlagsrechten, Name unverändert) und ruft `roles.ApplyDefinitions` – eine Transaktion, alles oder nichts. Antworten: 204; 400 `invalid_request`/unbekannte Rolle im Vorschlag; 403 `forbidden`/`reauth_required`; 404 Modul nicht installiert; 409 `changed` (`roles.ErrChanged`).
- **Prüfprotokoll:** `roles.ApplyDefinitions` bekommt eine Herkunft (z. B. Feld `Source` am Aufruf oder Variante `ApplyDefinitionsFrom`), sodass `role.create`/`role.right_grant` hier `source=module_hint` und `module=<id>` tragen; der Transport bleibt unverändert (ohne `source` bzw. wie bisher).
- **Oberfläche** `web/app/src/components/module-dialogs.tsx` (Hinzufügen) und `module-update-dialog.tsx` (Update): Abschnitt „Vorgeschlagene Rollen“ unter den Berechtigungen. Je Zeile Kontrollkästchen, vorausgewählt bei `create`; `extend` hervorgehoben, **nicht** vorausgewählt, Text „Rolle *X* bekommt zusätzlich N Rechte – wirkt für M Personen“ mit Rechtenamen aus dem Manifest (Text, nie HTML, Kennung darunter). `allowed=false`: deaktiviert mit Begründung. Nach erfolgreichem Job (`succeeded`) ruft die Seite den Endpunkt mit der Auswahl; bei `reauth_required` die übliche Bestätigung, dann erneut; bei `changed` Hinweis und frische Vorschau. Fehlschlag der Rollen lässt die Installation bestehen (eigene Meldung mit Link zur Rollen-Seite).
- **Imkerei** `modules/imkerei/module.json`: `role_hints` `imker` („Imker“/„Beekeeper“: `staende.lesen`, `staende.schreiben`, `nachweise.drucken`) und `imkerei-lesen` („Imkerei ansehen“/„View beekeeping“: `staende.lesen`). Version 2026.11.6 → 2026.11.7 (Bau-Eingabe, CONTRIBUTING „Wann die Modulversion steigt“), Eintrag `imkerei` aus `packaging/module-images.json` entfernen (neuer Pin erst nach Veröffentlichung).
- **i18n** de + en unter `modules.roleHints.*`; **Hilfe** `docs/hilfe/de|en/module.md` und `rollen.md` (Abschnitt „Vorgeschlagene Rollen“); `docs/rollen.md` und Lücke „Bezeichnungen für Modul-Rechte“ als erledigt vermerken.

## Nicht im Umfang
- Rollen-**Zuweisungen** aus Vorschlägen (nie, Konzept).
- Einrichtungs-Assistent (`provides.setup`, `GET /vos/setup`, `vos-setup.v1`, `web/ui`-Komponente) – siehe Später.
- Zählen über Gruppen/Geltungsbereich in `holders` (gibt es erst ab VS Teil 3/4).
- Entfernen von Vorschlagsrollen beim Deinstallieren; Übernahme über CLI/Transport.

## Akzeptanzkriterien
1. `vos module validate` lehnt ab: `role:"admin"`, eingebaute Rolle, Recht `core.members.read` oder fremdes Modulrecht, Recht nicht in `provides.rights`, Name > 64 Zeichen, nur Leerzeichen, mit Steuer- oder Bidi-Zeichen, doppelte Rolle; nimmt das neue Imkerei-Manifest an (tabellengetriebene Tests in `core/internal/manifest`).
2. `ParseInstalled` mit ungültigen `role_hints` liefert das Manifest ohne sie und `ignored` enthält `provides.role_hints`.
3. Katalog-Test: für nicht vorhandene Rolle `state=create`; für vorhandene Rolle mit Teilmenge `extend`, `missing` korrekt, `holders` = Zahl direkter Zuweisungen; für vollständige Rolle `present`; Nicht-Admin mit `core.modules.manage` + `core.roles.write`, dem ein Recht der Zielrolle fehlt: `allowed=false`, `reason=escalation`.
4. Endpunkt-Tests: ohne frische Bestätigung 403 `reauth_required`; Rolle nicht im installierten Manifest 400; nicht installiertes Modul 404; geänderte Zielrolle (`from_rights` veraltet) 409, nichts geschrieben; zwei Vorschläge, einer verletzt Regel 3 → 403, **keiner** angelegt (Transaktion); Erfolg legt Rolle mit `name[lang]` an bzw. ergänzt Rechte, ändert keine Zuweisungen und keine eingebauten Rollen.
5. Prüfprotokoll enthält `role.create`/`role.right_grant` mit `source=module_hint` und `module=imkerei`; Transport-Tests bleiben grün.
6. Oberfläche (vitest): Abschnitt erscheint nur mit nicht-`present`-Vorschlägen; `extend` hervorgehoben mit „wirkt für N Personen“ und nicht vorausgewählt; `allowed=false` deaktiviert mit Begründung; nach `succeeded` genau ein Aufruf mit der Auswahl; keine Auswahl → kein Aufruf.
7. `./scripts/check` grün; `./scripts/browsercheck --core` für *Verwaltung → Module* mit geöffnetem Hinzufügen-Dialog der Imkerei: 360 px/Desktop, hell/dunkel, axe ohne Fehler.

## Sicherheit & Datenschutz
- Neue Rechte entstehen nicht: Vorschläge enthalten nur eigene Rechte des Moduls; die Prüfung liegt im Kern (Manifest-Prüfung **und** erneut beim Übernehmen aus dem installierten Manifest).
- Eskalation: `ApplyDefinitions` mit der bestätigenden Person als Akteur; Erweitern nur, wenn sie alle Rechte der Zielrolle hat (Regel 3, `mayManage`) und die neuen Rechte vergeben darf (Regel 4). Frische Bestätigung Pflicht.
- Personenbezogen: nur Zahlen (`holders`), nie wer; keine Namen in Logs. Rollennamen aus dem Manifest sind Text, nie HTML; die Modul-Kennung steht immer dabei.
- Keine neue Datenart, keine neue Löschfrist; Prüfprotokoll wie bisher.

## Bedienung
- Kein eigener Assistent: Abschnitt im bestehenden Zustimmungsdialog, alle Zeilen abwählbar; „Ohne Rollen fortfahren“ = nichts ausgewählt. Alle Texte über i18n (de + en), Material-3-Tokens aus `web/ui`, keine festen Farben; Hervorhebung von `extend` über Token (z. B. `tertiary-container`) plus Text, nicht nur Farbe.

## Vorbild
- Home Assistant Add-ons / YunoHost-Manifest: die App deklariert, der Admin bestätigt bei der Installation. Kubernetes-RBAC (Eskalationsregeln) ist im Rollen-Dienst schon umgesetzt; der Transport (`ApplyDefinitions`) ist das direkte Vorbild für die Übernahme.

## Später
- Teil 2: Einrichtungs-Assistent der Module – `provides.setup {path, right}` (Schema `^/[A-Za-z0-9/_-]*$` ohne `//`/`..`, `right` eigenes Modulrecht, URL baut der Kern), `GET /vos/setup` mit `vos-setup.v1` (Aufruf-Token, Zeitlimit, Circuit-Breaker), `web/ui`-Komponente mit „Später“/„Jetzt nicht“, Hinweis auf Verwaltungs-Startseite und Modulübersicht, Sprung nach der Installation.
- `holders` über Gruppen und Geltungsbereiche (nach VS Teil 3/4).
- Vorschläge auch in `vos`-CLI und im Transport-Stand.
