# Vereinsstruktur Teil 4-ii: Oberfläche für Rollen mit Geltungsbereich (vergeben, sehen, lesen im Bereich)

## Ziel
Seit 4-i kann der Kern eine Rolle nur für eine Abteilung vergeben, aber nur über API und CLI, und eine Abteilungsleitung mit `core.members.read` im Bereich findet in der Oberfläche keinen Mitgliederbereich, weil `/me/rights` das Recht nicht meldet. Danach vergibt die Administration solche Rollen im Konten-Dialog, sieht sie an Konto und Rolle, und die Abteilungsleitung liest ihre Mitglieder in der Oberfläche. Schreiben im Bereich (Pflichten a–c) folgt als eigener Job 4-iii, siehe „Später“.

## Umfang
- **Kern, nur additive Felder, keine Migration:**
  - `GET /api/v1/me/rights` bekommt `scoped: {"<recht>": ["<abteilungs-id>", …]}` nur für Rechte, die das Konto **nicht** vereinsweit hat und für die `roles.Service.Scope` Abteilungen liefert (heute nur `core.members.read`/`write`). `rights` bleibt unverändert vereinsweit, damit keine bestehende Prüfung der Oberfläche einen Bereich als vereinsweit wertet. Fehler bei `Scope` → Feld fehlt (fail-closed).
  - Rollen-JSON (`GET /api/v1/roles`, `/{id}`) bekommt `scopable: bool` (`Service.scopable`).
  - `GET /api/v1/roles?principal=` bekommt `scoped: [{role, department}]` aus `ScopedOfPrincipal` (Recht wie bisher `core.roles.read`).
  - Kleinkram 4-i: Text von `errNotScopable` (API-`message` und CLI) nennt die Rolle und erklärt laienverständlich; `docs/rollen.md` bekommt ein Beispiel „Abteilungsleitung Fußball in drei Schritten“ und erklärt `403 forbidden` bei Zuweisung mit Bereich (man braucht alle Rechte der Rolle vereinsweit).
- **`web/app/src/lib/roles.ts`:** `Grants` um `scoped` erweitert; neue Funktion `hasRightSomewhere(grants, right)` (vereinsweit **oder** im Bereich). `hasRight` bleibt vereinsweit. API-Funktionen `assignScoped`, `unassignScoped`, `scopedOf(principal)`, `scopedOfRole(id)`.
- **Konten-Seite (`components/account-roles.tsx`):** Im Dialog „Rolle vergeben“ erscheint bei einer Rolle mit `scopable=true` die Wahl „Für den ganzen Verein“ (Vorgabe, bisheriges Verhalten) / „Nur für eine Abteilung“ mit Abteilungsauswahl (Baum aus `GET /api/v1/departments`, Hinweis „gilt auch für Unterabteilungen“). Zuweisungen mit Bereich stehen am Konto als eigener Eintrag „<Rolle> · <Abteilung>“ und lassen sich mit Bestätigung entfernen; beides mit frischer Sitzung (`useReauth`). Fehlercodes `not_scopable`, `admin_not_allowed`, `member_leaving`, `forbidden`, `fields.department=unknown` als verständliche Texte.
- **Rollen-Editor (`pages/role-edit.tsx`, neue Komponente `components/role-scoped.tsx`):** nur lesender Abschnitt „Für Abteilungen vergeben“ mit Konto und Abteilung je Zuweisung und Link zur Konten-Seite; bei nicht scopable Rolle ein Satz, warum sie nur vereinsweit wirkt. Bestehende Zuweisungen verhindern das Hinzufügen nicht scopable Rechte (Kern meldet `fields.rights=not_scopable`) – Text dafür im Editor.
- **Mitgliederbereich für Abteilungsleitungen:** Menüziel und Route „Mitglieder“ (`destinations.ts`, `app.tsx`) nutzen `hasRightSomewhere(core.members.read)`. Mitgliederliste mit nur Bereich: Hinweis „Du siehst die Mitglieder von: Fußball, …“, kein Status-Filter „Ausgetreten/Alle“, kein Gruppenfilter, Abteilungsfilter nur im Bereich. Mitgliedsseite nur lesend (kein Schreibrecht in `rights`); Abschnitte, die vereinsweite Rechte brauchen (Gruppen, Löschung, Auskunft, Konto), werden nicht geladen. Alle anderen Stellen mit `core.members.read` (Postfach-Zustellung, Abteilungsseite, Export) bleiben bei `hasRight`.
- **Hilfe:** `docs/hilfe/de/rollen.md` und `docs/hilfe/en/rollen.md` Abschnitt „Rolle nur für eine Abteilung“ (was sie darf, was nur vereinsweit geht, wer vergeben darf); `HelpLink` aus dem Dialog. Alle Texte über i18n (`web/app/src/locales/de.json`, `en.json`).
- **Browserprüfung:** neuer Ablauf `web/e2e/flows/core/abteilungsleitung.spec.ts`; Zeile in `docs/browserpruefung.md`.
- Annahmen: Vergeben nur auf der Konten-Seite (dort gibt es schon Auswahl, Bestätigung und Reauth), der Rollen-Editor zeigt nur an. Kann die vergebende Person Abteilungen nicht lesen (`GET /departments` → 403), wird „Nur für eine Abteilung“ nicht angeboten und bestehende Einträge zeigen „Abteilung (nicht sichtbar)“.

## Nicht im Umfang
Schreibpfade im Bereich (Mitglieder anlegen/ändern, Zugehörigkeiten; Pflichten a–c) – Schreibhandler bleiben fail-closed vereinsweit. Module/SDK (4b). Seite „Meine Rechte“. `departments`- und Zugehörigkeits-Handler (parallel Beiträge V1), Rundmail (K5-ii). Transport von Zuweisungen.

## Akzeptanzkriterien
1. Go-Test `/me/rights`: Konto nur mit Bereichsrolle auf „Fußball“ → `rights` ohne `core.members.read`, `scoped["core.members.read"]` = Fußball-Teilbaum inkl. „Fußball / Jugend“; vereinsweite Rolle → kein `scoped`-Eintrag für das Recht; nach Austritt/Sperre und für Gäste → kein `scoped`.
2. Go-Test: Rollen-JSON hat `scopable` (true nur bei ausschließlich `core.members.read`/`write`, false bei `admin`); `GET /api/v1/roles?principal=` liefert `scoped` mit Rolle und Abteilung, ohne `core.roles.read` → `403`.
3. Vitest Konten-Dialog: scopable Rolle zeigt die Wahl, nicht scopable keine; „Nur für eine Abteilung“ ohne Auswahl lässt sich nicht absenden; Absenden ruft `PUT …/scoped/{konto}/{abteilung}` nach Reauth; „ganzer Verein“ ruft wie bisher `…/principals/…`.
4. Vitest: `not_scopable`, `admin_not_allowed`, `member_leaving`, `forbidden` und `fields.department=unknown` zeigen je einen eigenen i18n-Text; `forbidden` erklärt, dass man alle Rechte der Rolle vereinsweit braucht.
5. Vitest: Konto zeigt „<Rolle> · <Abteilung>“ getrennt von vereinsweiten Rollen; Entfernen fragt nach und ruft `DELETE …/scoped/…`; ohne lesbare Abteilungen fehlt die Wahl und der Eintrag zeigt „nicht sichtbar“.
6. Vitest Rollen-Editor: Abschnitt listet Zuweisungen mit Bereich; nicht scopable Rolle zeigt den Erklärsatz; `fields.rights=not_scopable` beim Speichern zeigt einen verständlichen Text.
7. Vitest: Mit nur `scoped["core.members.read"]` erscheinen Menüziel und Route „Mitglieder“; `hasRight(…, core.members.read)` bleibt false, Postfach-Zustellung, Abteilungsseite und Export verhalten sich wie ohne Recht.
8. Vitest Mitgliederliste/-seite als Abteilungsleitung: Hinweis mit Abteilungsnamen, kein Status- und Gruppenfilter, keine Bearbeiten-Knöpfe; die gemockte API sieht nur Anfragen, die mit Bereich erlaubt sind (keine an Gruppen, Löschung, Auskunft, Konten).
9. `errNotScopable` nennt die Rolle in API-`message` und CLI (Go-Test); `docs/rollen.md` hat Beispiel und Fehlererklärung.
10. Hilfe de+en vorhanden, `HelpLink` zeigt dorthin; `scripts/i18ncheck` grün.
11. `./scripts/browsercheck --core --flow core/abteilungsleitung` Exit 0 in allen vier Projekten: Admin vergibt auf der Konten-Seite eine Rolle „Abteilungsleitung“ nur für „Fußball“ (mit Reauth), eine eingeladene zweite Person (eigener Browser-Kontext) sieht unter „Mitglieder“ nur Fußball-Mitglieder, keine 403 in der Konsole; Admin entfernt die Zuweisung.
12. `./scripts/check` grün.

## Sicherheit & Datenschutz
- `rights` in `/me/rights` bleibt vereinsweit; der Bereich steht nur in `scoped` und wirkt in der Oberfläche nur über `hasRightSomewhere` an genau den genannten Stellen. Die Oberfläche entscheidet nie über Zugriff – der Kern filtert (4-i); sie vermeidet nur Anfragen, die mit 403 enden.
- `scoped` nennt nur Abteilungs-IDs des eigenen Kontos, `Cache-Control: no-store` wie bisher; keine IDs oder Namen in Logs.
- Vergeben/Entfernen nur mit `core.roles.write`, frischer Sitzung und Regel 3 (Kern); Prüfprotokoll `role.scope_assign`/`role.scope_unassign` unverändert. Abteilungsnamen können Art. 9 berühren: sie erscheinen nur für Personen, die Abteilungen ohnehin lesen dürfen.
- Keine neue Datenart, keine neue Löschfrist (Datenart aus 4-i).

## Bedienung
Kein Assistent (Dialog in bestehender Seite). Bereich „Konten“/„Rollen“/„Mitglieder“ bleibt nur am Computer (`DesktopViewAreas`). Wörter alltagsnah: „Nur für eine Abteilung (mit Unterabteilungen)“, nicht „Geltungsbereich“ im Dialog; Fokus nach Schließen zurück auf den Auslöser; Material-3-Tokens, keine festen Farben.

## Vorbild
hitobito: Rollen erscheinen am Konto immer mit der Gruppe, für die sie gelten („Leitung · Jugend“); übernommen als Anzeige „<Rolle> · <Abteilung>“.

## Später
- **4-iii Schreibpfade im Bereich:** Mitglieder und Zugehörigkeiten mit `core.members.write` im Bereich, Pflichten (a)–(c) (neues Mitglied nur mit Zugehörigkeit im Bereich, Austritt/Löschung/Einladung und vereinsweite Felder nur vereinsweit), danach Bearbeiten in der Oberfläche für Abteilungsleitungen; mit Beiträge V1 abstimmen (`departments`-Handler).
- **4b Module:** Manifest-Kennzeichen scopable, `GET /api/v1/module/scopes?sub=`, SDK-Helfer.
- Kleinkram 4-i: `vos departments list` bzw. Abteilungs-IDs in der CLI; `members.InScope` und `departments.memberships` als Einzelabfrage; `DeleteFeeType` Zuweisungsprüfung mit falscher ID.
- Vergeben direkt aus dem Rollen-Editor; „Meine Rechte“ mit Bereich.
