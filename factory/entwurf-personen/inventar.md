# Inventar: Rechte- und Zugriffssystem von VereinOS aus Sicht der Vereinsleitung

Stand: Lesezugriff auf das Repo `<repo>`, nichts geändert. Belegt ist nur, was im Code (`core/`, `web/app/src/`, `modules/*/module.json`, Migrationen) oder in der Doku (`docs/`, `docs/hilfe/de/`) steht. **Vermutung** ist ausdrücklich so gekennzeichnet. Alle deutschen Texte sind aus `web/app/src/locales/de.json` (Schlüssel in Klammern) oder `docs/hilfe/de/*.md` zitiert.

Abkürzungen: **R** = „frische Bestätigung“ (Passkey oder Code, nur nötig, wenn die letzte Anmeldung oder Bestätigung länger als 10 Minuten her ist; `docs/rollen.md`, „Frische Bestätigung“). **Verwaltung** = `/verwaltung` (Code: `ADMIN_PATH` in `web/app/src/lib/admin.ts`). Pfade zu Seiten sind relativ zu `web/app/src/`.

---

## 1. Begriffe und Datenmodell

### 1.1 Begriffsübersicht

| Begriff (UI-Wort) | Was es ist | Tabelle / Code | Hängt zusammen mit |
|---|---|---|---|
| **Mitglied** | Person im Verein, mit Eintritt und optional Austritt. Hat Vorname, Nachname, Eintrittsdatum (`members.joinedOn`), Austrittsdatum (`left_on`), Status „Aktiv/Ausgetreten“. Braucht kein Konto. | `members` (Migration `0002_members.sql`), `core/internal/members/` | Konto (0..1), Abteilungszugehörigkeiten (0..n), Gruppen (0..n) |
| **Konto** (Navigation „Konten“, Mitglieds-Seite „Zugang zur Verwaltung“, Einladung „VereinOS mitzuverwalten“) | Anmeldeidentität mit Passkey oder Authenticator-App, frei gewähltem **Anzeigenamen** (`auth.invite.nameHint`: „Ein Spitzname oder Pseudonym ist erlaubt“). Nur ein Konto je Mitglied (`CREATE UNIQUE INDEX accounts_member`). Arten: `regular` und `guest`. | `accounts` (0005, `member_id` ab 0008, `kind` ab 0042), `core/internal/auth/` | Mitglied (`accounts.member_id`, bei Gast und beim allerersten Admin leer), Rollen (`role_assignments.principal_id`) |
| **Einladung** | Einmal-Link, 7 Tage gültig, einlösbar nur für **ein Mitglied** (`invitations.member_id NOT NULL UNIQUE`). Die einladende Person wird mitgespeichert (`invited_by`, Migration 0044) und beim Einlösen erneut geprüft. | `invitations` (0008, 0044), `auth/invite.go`, `invitemail/` | Mitglied → Konto. Eine Einladung vergibt **keine** Rolle (`docs/rollen.md`), aber das neue Konto hat sofort alle Rollen, die an Gruppen seines Mitglieds hängen. |
| **Rolle** | Bündel von Rechten mit Name und fester Kennung (`kassenwart`). Einzige eingebaute Rolle: `admin` („Administration“), hat alle Rechte außer den „expliziten“ (heute nur `core.mcp.use`). | `roles`, `role_rights` (0004), `core/internal/roles/` | Rechte; Zuweisung an Konten direkt, über Gruppen, oder nur für eine Abteilung |
| **Recht / Berechtigung** | Einzelnes Recht aus dem Katalog: 24 Kern-Rechte (`core.*`, `access.CoreRights()`) plus Modul-Rechte aus `module.json` → `provides.rights` (heute 20: finanzen 7, imkerei 5, beitraege 4, spenden 4, chat 0). Rechte werden **nie** direkt an Personen vergeben, nur über Rollen. | `role_rights`; `core/internal/access/access.go` | Voraussetzungen (`access.Requires`, Modul: `right_requires`) |
| **Rollenzuweisung direkt** | Konto ↔ Rolle (ganzer Verein) | `role_assignments` | Konto muss existieren (Trigger 0007), kein Gast (0042), kein Austritt eingetragen (0026) |
| **Rolle über Gruppe** | Rolle ist an eine Gruppe **gebunden**; jedes berechtigte Konto eines Mitglieds, das heute in der Gruppe ist, hat sie. Wird bei jeder Prüfung neu berechnet, nie gespeichert. `admin` nie. Maximal 10 Rollen je Gruppe. | `role_group_assignments` (0044), `core/internal/roles/groups.go`, `core/internal/rolereach/` | Gruppe, Mitglied (nicht Konto!) |
| **Rolle nur für eine Abteilung** („Geltungsbereich“, „scoped“, im Alltag „Abteilungsleitung“) | Rolle gilt für eine Abteilung samt Unterabteilungen. Nur für Rollen, die ausschließlich scopable-Rechte enthalten (laut Doku `core.members.read`, `core.members.write`, `core.mail.broadcast`, `core.mail.mandatory`; Code `access/scope.go`, Migration 0046 nannte zunächst nur die ersten beiden). `admin` nie. | `scoped_role_assignments` (0046), `core/internal/roles/scoped.go` | Abteilung, Konto; wirkt nur auf Mitglieder dieser Abteilung |
| **Abteilung** | Baum (bis 5 Ebenen, ≤ 200 Knoten), z. B. „Fußball / Jugend“. | `departments` (0040) | Beitragsarten (`fee_types`), Mitglieder über Zugehörigkeiten, Rollen mit Bereich, Regelgruppen |
| **Mitgliedschaft / Zugehörigkeit** | Zeitraum, in dem ein Mitglied in einer Abteilung ist (mit optionaler Beitragsart, Beginn, Ende). Mehrere je Mitglied. **Nicht** zu verwechseln mit dem Abschnitt „Mitgliedschaft“ (Status, Eintritt) auf der Mitgliedsseite (`members.detail.label`). | `department_memberships` (0040) | Mitglied, Abteilung, Beitragsart |
| **Gruppe** | Quer zu den Abteilungen: „von Hand“ (Mitglieder einzeln) oder „nach Regel“ (aus Abteilungen/Beitragsarten berechnet). Art fest. | `groups`, `group_rules`, `group_members` (0043) | Mitglieder, Rollen (Bindung), Rundmail-Ziele |
| **Gast / Helfer** | Konto ohne Mitglied (`kind='guest'`), über Einmal-Link von einem Mitglied (Gastgeber) eingeladen. Bekommt **nie eine Rolle**, sondern „Gast-Rechte“ eines Moduls (`provides.guest_rights`, heute nur `imkerei.helfen`), vergeben vom Gastgeber im Modul. | `accounts.kind`, `helper_relations`, `guest_links` (0042), `core/internal/guests/` | Gastgeber (Mitglied mit Recht `core.guests.invite`), Schalter „Gäste zulassen“ (Verwaltung → Verein) |
| **Sperre** | Konto kann sich nicht anmelden; Rollen werden entzogen und (nur bei Sperre durch die Administration) in `account_locked_roles` gemerkt. | `accounts.disabled_at` | Austritt sperrt automatisch (`reason=member_left`) |
| **Vorstand** | **Kein Begriff im Datenmodell.** Taucht nur als Text auf (`forbidden.text`: „Frag jemanden aus dem Vorstand, der die Rollen vergibt“, `accounts.error.unlockLeft`: „Wende dich an den Vorstand“) und als Rollenvorschlag-Name in `modules/beitraege|finanzen|spenden/module.json`. | – | – |
| **Administration / Admin** | Rolle `admin`. In der UI teils „Administration“, teils „Rolle admin“ (`home.notice.memberLeft`, `clubWizard.security.adminText`). Schutz „Immer ein Admin“: View `effective_admins` und Trigger (0036). | `roles` (builtin) | – |
| **Modulrechte** | Rechte, die ein Modul im Manifest anmeldet (`provides.rights`) und die im Kern-Rollenkatalog landen. | `modules/*/module.json` | Rollen; Modul-Sichtbarkeit (`access.ModuleVisible`) |
| **Berechtigungen des Moduls** (`permissions`) | **Etwas ganz anderes**: Was das **Modul** im Kern darf (z. B. `core.members.read`), vom Admin bei der Installation bestätigt. | `module.json` → `permissions`, Anzeige `modules.permissions.*` | Nur Modul ↔ Kern, hat mit Personenrechten nichts zu tun |

### 1.2 Beziehungsbild (textuell)

```
Mitglied ──0..1── Konto ──n── Rolle ──n── Recht (Kern + Modul)
   │                 │          ▲
   │                 │          ├── direkt            (role_assignments)
   │                 │          ├── nur Abteilung     (scoped_role_assignments)  ← Konto × Rolle × Abteilung
   │                 │          └── über Gruppe       (role_group_assignments)   ← Rolle × Gruppe, wirkt über das MITGLIED
   │                 └── Einladung (Mitglied → Konto), Sperre, Gast-Konto (ohne Mitglied, ohne Rollen)
   ├── n Zugehörigkeiten ── Abteilung (Baum) ── Beitragsart
   └── n Gruppen: von Hand (group_members) | nach Regel (aus Zugehörigkeiten berechnet)
```

### 1.3 Was gilt zusammen, was überschneidet sich

- **Drei verschiedene Wege zu denselben Rechten**: direkte Rolle (Seite Konten), Rolle über Gruppe (Seite Rollen → Editor → Abschnitt „Gruppen“), Rolle nur für eine Abteilung (Seite Konten, Dialog „Rolle vergeben“ mit Umschalter). Dazu kommt, dass **Zugehörigkeit zu einer Abteilung → Regelgruppe → Rolle** Rechte auslösen kann, ohne dass jemand je „Rolle vergeben“ gedrückt hat (`docs/rollen.md`, „Rollen über Gruppen“).
- **Abteilung und Gruppe überschneiden sich**: Eine Regelgruppe ist eine gespeicherte Abfrage über Abteilungen. Beide stehen in der Navigation unter einem Ziel „Struktur“ mit Reitern (`components/structure-tabs.tsx`, `nav.structure`).
- **Konto und Mitglied sind getrennt gepflegt**: Gruppen und Abteilungen gehören zum **Mitglied**, Rollen zum **Konto**. Beim allerersten Admin gibt es ein Konto ohne Mitglied; der Einrichtungsassistent bietet den Schritt „Du im Verein“ an (`clubWizard.member.*`, `components/wizard-member-step.tsx`).
- **Rollen über Gruppen und Bereichsrollen gelten nur für „berechtigte Konten“**: regulär, nicht gesperrt, Mitglied nicht gelöscht, vor dem Austrittstag. Konten ohne Mitglied und Gäste bekommen Rollen nur direkt (`docs/rollen.md`).
- **Bereichsrollen kommen beim Entsperren nicht zurück**, direkte Rollen schon (`docs/rollen.md`, „Rollen mit Geltungsbereich“: „beim Entsperren kommen sie nicht zurück“; der Entsperren-Dialog `accounts.unlock.choose` spricht nur von „Diese Rollen hatte das Konto vor dem Sperren“).
- **Zwei Bedeutungen von „Rechte“ im Modulbereich**: Personenrechte (`provides.rights`, werden in Rollen gewählt) und Modul-Berechtigungen (`permissions`, werden bei Installation bestätigt). Die UI nennt beides „Rechte“ (`modules.update.nothing`: „Rechte und Internetzugang bleiben gleich“, `modules.publishers.wizard.explain.rights`) bzw. „Berechtigung“ (`modules.errors.forbidden`: „Dafür fehlt dir die Berechtigung“) bzw. „Darf in VereinOS“ (`modules.catalog.permissions`).
- **Kein Vorlagen-/Profilbegriff im Kern**: Es gibt keine Kern-eigenen Rollenvorlagen außer `admin`. Vorschläge kommen nur aus Modulen (`provides.role_hints`).

---

## 2. Seiten und Dialoge, auf denen Person / Rolle / Rechte / Abteilung / Gruppe / Konto / Einladung / Modulzugriff zu sehen oder zu ändern sind

Routen aus `app.tsx`; Rechte-Wächter dort `RequireRight`. Alle Verwaltungs-Routen liegen unter `/verwaltung`. Navigationsreihenfolge der Verwaltung (`components/destinations.ts`): Übersicht, **Mitglieder**, **Struktur** (Abteilungen + Gruppen), Postfach, **Konten**, Verein, **Rollen**, Module, Backup, Löschungen, Verarbeitungsverzeichnis, Export, Rundmail, Import, System, Terminal, Transport.

### 2.1 Mitglieder

| Seite | Route / Datei | Recht | Tun | Nicht möglich | Verweise |
|---|---|---|---|---|---|
| **Mitglieder** (Liste) | `/verwaltung/mitglieder`, `pages/members.tsx` | `core.members.read` (auch nur für eine Abteilung) | Filter Status (Aktiv/Ausgetreten/Alle), Abteilung (mit Unterabteilungen), Gruppe; „Mitglied anlegen“. Texte: `members.list.*`, `members.filter.*`. | Zeigt **nicht**, wer ein Konto oder Rollen hat. | Mitglied → Mitgliedsseite |
| **Mitglied anlegen** | `/verwaltung/mitglieder/neu`, `pages/member-new.tsx` | `core.members.write` (auch Bereich: dann Abteilung Pflicht) | Name, Eintritt (Vorgabe: heute), weitere Angaben, **Abteilung** (freiwillig, bei Bereichsrolle Pflicht, `departments.member.departmentOptional/Required`), Beitragsart. Submit „Anlegen“ (`members.new.submit`). | Kein Konto, keine Gruppe, keine Rolle. | Nach „Anlegen“ **zurück zur Liste** mit „Mitglied angelegt.“ (`members.notice.created`), **ohne Link zum neuen Mitglied** (`navigate(MEMBERS_PATH, …)`, `member-new.tsx` Zeile 79). |
| **Mitglied bearbeiten** | `/verwaltung/mitglieder/:id`, `pages/member-edit.tsx` | `core.members.read`/`write` | Abschnitte der Reihe nach: Zusammenfassung (Status, „Mitglied seit“), Formular „Speichern“; **Abteilungen** (`components/member-departments.tsx`: „Abteilung hinzufügen“, „Beitragsart wechseln“, „Beenden“, „Korrigieren“, „Löschen“); **Gruppen** (`components/member-groups.tsx`: „Zu Gruppe hinzufügen“, nur Gruppen von Hand, Regelgruppen mit „aus Regel“); **Austritt** (`LeaveSection`: Datum + „Austritt erfassen“ / „Austritt zurücknehmen“); **Zugang zur Verwaltung** (`AccessSection`, siehe unten); Zustellung (Postfach); Auskunft (`DataExportSection`, `core.privacy.manage`); Löschen auf Antrag (`MemberEraseSection`). | Rollen vergeben oder ändern (nur Anzeige der Herkunft, siehe nächste Zeile). Bereichs-Rollen: nur Lesemodus (`members.scope.readOnly`), wenn das Mitglied auch in anderer Abteilung ist oder ein Konto hat. | Link „Zur Mitgliederliste“; zu Gruppen (`GROUPS_PATH/:id`). **Kein Link** zu Konten oder Rollen. |
| Abschnitt **Zugang zur Verwaltung** | in `member-edit.tsx`, `AccessSection` (ab Zeile ~440); nur sichtbar mit `core.accounts.read` | `accounts.read`; Einladen: `accounts.invite` | Zustände: **ohne Konto** → Text „Kein Zugang zur Verwaltung.“ + „Mit einer Einladung bekommt das Mitglied ein eigenes Konto mit Passkey, zunächst ohne Rechte. Rollen vergibst du danach.“ + Knopf „Einladen“; **eingeladen** → „Eingeladen. Der Link gilt bis …“ + „Neuen Link erzeugen“ / „Widerrufen“; **mit Konto** → „Hat ein Konto: {Anzeigename}“ + mit `core.roles.read` der Aufklapper „Warum hat … diese Rollen?“ (`components/role-origins.tsx`: Rollen mit „direkt“ / „über Gruppe X“). Ausgetreten: „Ausgetretene Mitglieder können nicht eingeladen werden.“ | Rolle vergeben/entziehen, Sperren, Entsperren. Zeigt **keine Rechte**, nur Rollennamen. Bereichsrollen sind hier **nicht** aufgeführt (Hinweis: `RoleOrigins` liest `rolesWithOrigins`; ob Bereichsrollen dort erscheinen, wurde nicht geprüft, **Vermutung: nein**). | Keine Absprünge zu Konten/Rollen. |
| **Einladungs-Dialog** | `components/invite-dialog.tsx` | `core.accounts.invite` | Schritt „ask“ („Mitglied einladen“): „Link per E-Mail senden“ (`accounts.inviteDialog.sendMail`) oder „Link erstellen“; Schritt „issued“: „Einladungslink“, Link, „Link kopieren“, QR-Code, „Fertig“. Texte: „Er ist 7 Tage gültig und funktioniert nur einmal.“, „Der Link wird nur jetzt angezeigt.“ Bei fehlendem Postfach: Verweis „Vereinspostfach einrichten“ (Absprung, wenn `core.club.write`). | Rollen mitgeben oder vorwählen. | Link „Zum Mitglied“ (`invite-dialog.tsx` Zeile 271). |
| Import | `/verwaltung/import`, `pages/admin-import.tsx` | `core.members.write` | Mitglieder samt Abteilung/Beitragsart aus CSV/XLSX. | Konten, Rollen, Gruppen. | Link zur Mitgliederliste. |

### 2.2 Konten und Rollen

| Seite | Route / Datei | Recht | Tun | Nicht möglich | Verweise |
|---|---|---|---|---|---|
| **Konten** | `/verwaltung/konten`, `pages/accounts.tsx` + `components/account-roles.tsx` + `components/account-actions.tsx` | `core.accounts.read` (Rollen-Chips: `core.roles.read`; vergeben/entziehen: `core.roles.write`; sperren/löschen: `core.accounts.manage`) | Liste „Konten“ (Anzeigename, „Mitglied: {Name}“ als Link oder „Mit keinem Mitglied verknüpft“, „Angelegt am …“, ggf. „Gesperrt seit … (von der Administration / Mitglied ausgetreten / Gast ohne Gastgeber)“, „Gast“-Marke); je Konto Rollen-Chips (nur direkte), „Rolle vergeben“, je Chip Entziehen (X), Bereichs-Chips „Rolle · Abteilung“, Aufklapper „Warum hat … diese Rollen?“, „Sperren/Entsperren“, „Löschen“, „Auskunft“. Liste „Offene Einladungen“ mit „Widerrufen“. Hinweis: „Einladen kannst du auf der Seite eines Mitglieds unter „Zugang zur Verwaltung“.“ (`accounts.list.inviteHint`) | **Einladen** (nur Hinweis). **Anzeige der Rechte** einer Rolle. **Eine Person nach Namen suchen** (keine Suche/Filter im Code der Seite, **Vermutung**: bei vielen Konten nur Scrollen). Mehrere Rollen in einem Zug (Dialog nimmt eine Rolle, Radio-Auswahl). | Link zum Mitglied. **Kein Link zur Rollenseite**, keine Hilfe-Verknüpfung. Konten ohne Mitglied/mit Gast nur durch Anzeigenamen erkennbar. |
| Dialog **Rolle vergeben** | `AssignDialog` in `components/account-roles.tsx` (ab Zeile ~560) | `core.roles.write` | Titel „Rolle vergeben“, „Welche Rolle soll {Name} bekommen?“, **Radiobuttons mit Rollennamen** (nicht erlaubte ausgegraut mit Grund `roles.reason.*`); ab bestimmten Rollen zweite Frage „Wofür soll „{Rolle}“ gelten?“ → „Für den ganzen Verein“ / „Nur für eine Abteilung (mit Unterabteilungen)“ → Abteilung wählen; Hinweis bei `admin` (`roles.assign.adminHint`). Bestätigen „Vergeben“, dann R. | **Rechte der gewählten Rolle werden nicht angezeigt** (nur der Name). Keine Rolle-nach-Vorlage, keine Mehrfachauswahl. | Hilfe-Link „Was eine Rolle für eine Abteilung darf“ (`rollen#abteilung`) nur im Abteilungs-Zweig. |
| Dialog **Rolle entziehen** | gleiche Datei | `core.roles.write` | „Rolle entziehen?“, „… verliert die Rolle … und damit alle Rechte, die nur diese Rolle gibt.“ Bleibt die Rolle über eine Gruppe, steht das dabei (`roles.unassign.staysVia_*`). | – | – |
| Dialoge **Sperren / Entsperren / Löschen** | `components/account-actions.tsx` | `core.accounts.manage` | Sperren: „Alle Rollen werden entzogen und gemerkt. Alle Anmeldungen enden sofort.“ Entsperren: Auswahl der gemerkten Rollen. Löschen: „endgültig“, Liste (Passkeys, Authenticator-App, Anmeldungen, Rollen, Moduldaten). | Konto des eigenen Kontos, letzten Admin, ausgetretenes Mitglied entsperren (`accounts.error.unlockLeft`). | „Brauchst du vorher eine Auskunft? Erzeuge sie zuerst.“ → `/verwaltung/konten/:id/auskunft` |
| **Rollen** (Liste) | `/verwaltung/rollen`, `pages/roles.tsx` | `core.roles.read`; ändern `core.roles.write` | Je Rolle Karte: Name, „Kennung: …“, Rechte (Kurztitel, Modulrechte mit Modulname), Knöpfe „Rechte bearbeiten“, „Umbenennen“, „Löschen“; „Rolle anlegen“. Intro: „Eine Rolle bündelt Rechte. Wer eine Rolle hat, darf alles, was ihre Rechte erlauben; wer keine hat, kann nichts sehen oder ändern.“ (`roles.list.intro`); „Vergeben und entziehen kannst du Rollen bei den Konten.“ (`roles.list.assignHint`) | **Wer die Rolle hat** (nur Zahl beim Löschen). Zuweisen. | Knopf „Zu den Konten“ (`roles.list.toAccounts`), Hilfe „Rollen anlegen und Rechte wählen“ (`rollen`). |
| **Rolle anlegen / bearbeiten** (Editor in 3 Schritten) | `/verwaltung/rollen/neu`, `/verwaltung/rollen/:id`, `pages/role-edit.tsx` + `components/role-editor.tsx` | `core.roles.write` | Schritt 1 Name + Kennung (aus Name vorgeschlagen), Schritt 2 Rechte in zugeklappten Bereichen „Verein (Kern)“ und je „{Modulname} (Modul {id})“, je Recht Titel + Langtext, Abhängigkeiten „Benötigt: …“, automatisch ergänzt; Abschnitt **„Gruppen“** (Rolle mit Gruppe verbinden/trennen, „wirkt für N Personen“); Abschnitt **„Für Abteilungen vergeben“** (wer hat die Rolle für welche Abteilung, nur Lesen); Schritt 3 Zusammenfassung → „Speichern“. | Zuweisen an Personen. Direkte Inhaber der Rolle anzeigen. | Hilfe-Links `rollen#voraussetzungen`, `rollen#ausweitung`; Link zur Gruppe; „Zu den Konten“ (nur im Abteilungs-Abschnitt, `roles.scoped.toAccounts`). |
| Dialoge Umbenennen / Löschen / Reichweite | `components/role-dialogs.tsx`, `components/reach-confirm-dialog.tsx` | `core.roles.write` | Löschen nennt „N Konten haben diese Rolle“ (`roles.delete.holders_*`). Reichweiten-Dialog „Diese Rolle wirkt dann für N Personen“ bei sensiblen Rechten und Regelgruppen. | – | Hilfe `rollen#gruppen` |

### 2.3 Struktur: Abteilungen und Gruppen

| Seite | Route / Datei | Recht | Tun | Nicht möglich | Verweise |
|---|---|---|---|---|---|
| **Abteilungen** | `/verwaltung/abteilungen`, `pages/admin-departments.tsx`, `components/department-dialogs.tsx` | lesen `core.members.read` oder `core.departments.write`; ändern `core.departments.write` | Baum mit Beitragsarten und Zahl der Mitglieder; Unterabteilung/Beitragsart anlegen, umbenennen, verschieben, löschen. Intro: „Wer in welcher Abteilung ist, trägst du auf der Seite des Mitglieds ein.“ (`departments.intro`) | Mitglieder zuordnen (geht nur auf der Mitgliedsseite); „Abteilungsleitung“ benennen oder zuweisen (**kein Feld, kein Hinweis**). | Zahl → gefilterte Mitgliederliste; Hilfe `abteilungen`. **Kein Link zu Rollen/Konten.** |
| **Abteilungen einrichten** (Assistent) | `/verwaltung/abteilungen/einrichten`, `pages/departments-wizard.tsx` | `core.departments.write` | „Hat euer Verein Abteilungen?“ → Abteilungen eintragen → Beitragsarten → Zusammenfassung; „Später“/„Jetzt nicht“. | – | Kachel auf der Verwaltungs-Startseite (`admin.home.structureTitle`), Karte „Offene Assistenten“ auf dem Schreibtisch (`desk.wizards.title`) |
| **Gruppen** | `/verwaltung/gruppen`, `pages/admin-groups.tsx`, `components/group-dialogs.tsx`, `group-rule-editor.tsx` | `core.groups.read`/`write` | Liste mit Art („von Hand“ / „nach Regel“) und Zahl; Anlegen, Umbenennen, Löschen. | – | Zahl → Mitgliederliste mit Gruppenfilter; Hilfe `gruppen`. |
| **Gruppe (Detail)** | `/verwaltung/gruppen/:id`, `pages/admin-group.tsx`; Druck `…/drucken` | `core.groups.read`/`write` | Mitglieder hinzufügen/entfernen (nur von Hand), Regel bearbeiten (Zeilen: Abteilung, „mit Unterabteilungen“, Beitragsart; Vorschau „für N Mitglieder“), Abschnitt **„Rollen dieser Gruppe“** („Wer in der Gruppe ist und ein Konto hat, hat diese Rollen. Verbinden und trennen kannst du sie auf der Seite der Rolle.“, `groups.roles.intro`), nur lesend. | Rolle hier verbinden/trennen (nur auf Seite der Rolle). | Rollenname → `/verwaltung/rollen/:id` (mit `core.roles.write`) bzw. Rollenliste; Hilfe `gruppen#rollen`. |
| **Gruppen einrichten** (Assistent) | `/verwaltung/gruppen/assistent`, `pages/groups-wizard.tsx` | `core.groups.write` | Wofür braucht ihr Gruppen? (von Hand/nach Regel) → Name → Mitglieder bzw. Regel → Zusammenfassung. Der Assistent fragt **nicht** nach Rollen. | Rolle verbinden | `groupsWizard.kind.toDepartments` |

### 2.4 Module, Gäste, Sonstiges

| Seite | Route / Datei | Recht | Tun | Nicht möglich | Verweise |
|---|---|---|---|---|---|
| **Module** (Installiert/Hinzufügen/Updates) | `/verwaltung/module`, `pages/admin-modules.tsx`, `components/module-*.tsx` | `core.system.read` oder `core.modules.manage` | Katalogkarte: „Darf in VereinOS:“ (`modules.catalog.permissions`) mit Liste; **Installations-Assistent** (`components/module-install-wizard.tsx`): Schritte „was das Modul darf“ → **„Rollen“** (nur wenn das Modul Rollen vorschlägt) → Zusammenfassung; „Damit jemand mit {Name} arbeiten kann, braucht er eine Rolle.“ (`modules.wizard.rolesIntro`); Hinweis „Details“ klappt Kennungen auf. Danach **„Nächste Schritte“** (Einstellungen / „Rollen an Personen vergeben“ / Öffnen) mit Haken (`components/module-install-finish.tsx`, `lib/module-next-steps.ts`; Zustand nur im Browser, `localStorage`). | Modul-Zugriff je Person festlegen (dafür gibt es nur Rollen). Anzeigen, **wer ein Modul nutzen darf**. | „Zu den Konten“ (`modules.finish.toAccounts`), „Zur Rolle „{Name}““, `ROLES_PATH` |
| **Modul-Detailseite** | `/verwaltung/module/:id`, `components/module-detail.tsx` | wie oben | Abschnitt „Was darf es“ (`modules.detail.may`), „Gäste“ (Gast-Rechte, nur Anzeige, `components/module-guest-rights.tsx`), **„Rollen“** („Diese Rollen schlägt das Modul vor. Wer damit arbeiten soll, bekommt eine davon unter „Rollen“.“, `modules.detail.rolesIntro`), Liste nur mit Namen. | Rechte des Moduls einzeln anzeigen (nur Rollen-Namen). | `ROLES_PATH` („Zu den Rollen“); **kein Link zu Konten** |
| **Verein** (Einstellungen) | `/verwaltung/verein`, `pages/admin-club.tsx` | `core.club.write` u. a. | Schalter **„Gäste zulassen“** (`admin.club.guests.hint`: „Mitglieder mit dem Recht „Gäste und Helfer einladen“ können dann Helfer ohne Mitgliedschaft einladen. Auskunft und Löschung je Gast erledigt die Verwaltung unter „Konten“.“) | – | – |
| **Einrichtungsassistent Verein** | `/verwaltung/verein/einrichten`, `pages/club-wizard.tsx` | `core.club.write` | Schritte Sprache, Dein Verein, **Du im Verein** (eigenes Mitglied anlegen), Domain, **Verein absichern** („Zweiten Admin einladen … Lade eine zweite Person ein und gib ihr die Rolle admin.“ → Link „Zu den Konten“). | Einladen (das geht auf der Konten-Seite **nicht**, nur am Mitglied). | `ACCOUNTS_PATH` |
| **Meine Helfer** (Gäste) | `/konto/helfer`, `pages/my-helpers.tsx` + `components/helper-invite-dialog.tsx` | `core.guests.invite` + aktives Mitglied + „Gäste zulassen“ | Helfer einladen (Notiz, Link/QR), neuen Link, Zugang zurücksetzen/beenden. | Rechte des Gasts festlegen (das tut der Gastgeber **im Modul**). | Hilfe `gaeste` |
| **Einladung annehmen** | `/einladung/…`, `pages/invite.tsx` | – | Anzeigename, „Mit Passkey annehmen“. Text: „Du wurdest eingeladen, VereinOS mitzuverwalten … welche Rechte du bekommst, legt die Administration fest.“ (`auth.invite.intro`) | – | – |
| **Verwaltung Startseite** | `/verwaltung`, `pages/admin-home.tsx` | mindestens ein Verwaltungsrecht | Kacheln je Zielseite mit Kurztexten (`admin.home.members` „Wer im Verein ist, mit Eintritt und Austritt.“, `admin.home.accounts` „Wer sich anmelden kann, Einladungen und gesperrte Konten.“, `admin.home.roles` „Welche Rolle welche Rechte hat.“ …). | – | Hinweisleisten, z. B. letzter Admin ausgetreten (`home.notice.memberLeft` → „Zu den Konten“). |
| **Export** | `/verwaltung/export`, `pages/admin-export.tsx` | je Datenart | Datenarten „Rollen“ (Rolle mit Rechte-Kennungen) und **„Rollenzuordnungen“** („Wer welche Rolle hat, mit Vor- und Nachnamen.“, `clubExport.kind.role_assignmentsHint`). | – | – |
| **Transport** | `/verwaltung/transport`, `pages/admin-transport.tsx`, `components/transport-roles.tsx` | `core.transport.apply` | Rollendefinitionen von Test- nach Produktionsinstallation, nie Zuweisungen. | – | Hilfe `transport` |
| **Mein Konto** (Sicherheit, Meine Daten) | `/konto/sicherheit`, `/konto/meine-daten` | eigenes Konto | Passkeys, Authenticator, Auskunft über eigene Daten. **Keine Anzeige der eigenen Rechte.** | – | – |

Weitere Eintrittspunkte außerhalb der Weboberfläche: Kommandozeile `vos roles list|rights|assign|unassign [--department]`, `vos members add|leave|erase`, `vos groups list|members`, `vos departments list`, `vos export roles|role-assignments` (`docs/cli.md`); MCP-Tool „whoami“ (`mcp.tools.whoami`: „Dein Anzeigename und deine Rechte“, nur mit `core.mcp.use`, das auch `admin` nicht von selbst hat).

### 2.5 Wo ist was eingebettet / gesperrt

- **Handy-Sperre** („Bitte am Computer erledigen“, `docs/hilfe/de/am-computer.md`): Rollen anlegen/ändern/löschen, Konten sperren/entsperren/löschen, **Rollen vergeben und entziehen**, Modul-Aktionen, Gruppen mit Rolle (Regel ändern, Mitglieder, Löschen), Verein „Gäste zulassen“, Mitglied auf Antrag löschen. Offen auf dem Handy: Mitglied anlegen, Mitglied ändern, Austritt, **Einladen** (Code `grep`: nicht in der Liste; **nicht im Detail geprüft**).
- **Frische Bestätigung R**: jeder schreibende Aufruf der Rollen-API, Einladen, Sperren, Löschen, Rolle binden usw.

---

## 3. Konkrete Abläufe mit Klickzählung

Zählweise: Klicks auf Links, Knöpfe, Radio-Buttons, Häkchen und Auswahlfelder (ein Öffnen einer Auswahl zählt 1). Tippen von Text wird nicht gezählt. **R** = ein zusätzlicher Klick „Mit Passkey bestätigen“ plus Systemdialog des Geräts, nur wenn die letzte Bestätigung > 10 Minuten zurückliegt. Start: Schreibtisch `/`. **Einstieg in die Verwaltung = 2 Klicks** (Apps-Raster → „Verwaltung“; so im E2E-Test `web/e2e/flows/core/abteilungsleitung.spec.ts` Zeilen 157–158; alternativ Einstellungsmenü). Die Zahlen unten zählen **ab Verwaltung-Startseite**, Einstieg also +2.

### 3.0 Übersicht: Aufgabe → Orte → Klicks

Klicks ab Verwaltung-Startseite (Einstieg +2), ohne R. Details in 3.1 bis 3.6.

| Aufgabe | Orte (Seiten in Reihenfolge) | Klicks | Seitenwechsel |
|---|---|---|---|
| (a) Mitglied anlegen + Konto geben | Mitglieder → Mitglied anlegen → Liste → Mitgliedsseite (Zugang) → Einladungs-Dialog; danach Annahme auf dem Gerät der Person | 7 (+1 Abteilung, +1 Kopieren) | 4 + 1 Dialog + Fremdgerät |
| (b) Abteilung zuordnen | im Anlegen-Formular, oder Mitgliedsseite → „Abteilung hinzufügen“ | 0 bzw. 4 ab Verwaltung | 0–2 |
| (b) Gruppe zuordnen (von Hand) | Mitgliedsseite → „Zu Gruppe hinzufügen“ (Regelgruppen automatisch über Abteilung) | 4 | 2 |
| (c) Bestehende Rolle (Kassenwart) geben | Konten → „Rolle vergeben“ | 4 | 1 + Dialog |
| (c) Rolle erst anlegen, dann geben | Rollen → Editor (3 Schritte) → Konten → Dialog | ca. 25 (Kassenwart über 3 Module), ca. 9–10 (kleine Rolle) | 3 |
| (c) Abteilungsleiter | Rollen → Editor → Konten → Dialog mit Bereichswahl | ca. 16 | 3 |
| (d) Rolle zusätzlich / entziehen | Konten → Dialog | 4 / 3 | 1 |
| (d) Rechte der Rolle ändern (alle Inhaber) | Rollen → Editor | ca. 6–7 | 2 |
| (d) Rechte nur dieser einen Person ändern | nicht vorgesehen | – | – |
| (e) Austritt | Mitglieder → Mitgliedsseite → Austritt | 3 | 2 |
| (e) Konto sperren / löschen | Konten → Dialog | 2 | 1 |
| (f) „Was darf X?“ | Konten (Chips, Aufklapper „Warum …?“) → Rollen (Rechte lesen) | 3+ (Nachschlagen) | mind. 2–3, keine Gesamtsicht |
| (f) „Wer hat Rolle / Recht Y?“ | Konten durchsehen, Rollen-Editor (Bereiche/Gruppen), oder Export „Rollenzuordnungen“ | ca. 5–6 (Export) | 3+ |
| Modulrechte setzen | Modul hinzufügen (Schritt „Rollen“) oder Rollen → Editor (Bereich je Modul) | im Assistenten 0 extra; Editor wie oben | 1–2 |

### 3.1 (a) Neues Mitglied anlegen und ihm ein Konto geben

| Schritt | Seite | Klicks |
|---|---|---|
| 1 | Navigation „Mitglieder“ → Liste | 1 |
| 2 | „Mitglied anlegen“ → Formular | 1 |
| 3 | Name, Eintritt (Vorgabe heute), optional Abteilung (Auswahl), „Anlegen“ | 1 (+1 für Abteilung) |
| 4 | Zurück auf der **Liste**; Mitglied suchen und anklicken (der neue Eintrag ist nicht verlinkt) → Mitgliedsseite | 1 |
| 5 | Abschnitt „Zugang zur Verwaltung“ → „Einladen“ | 1 |
| 6 | Dialog „Mitglied einladen“: „Erstellen und senden“ (E-Mail) oder „Link erstellen“ (ohne Postfach entfällt der Dialog, der Link wird sofort erzeugt) | 1 |
| 7 | R (falls fällig) | 0–1 |
| 8 | „Fertig“ (bei Link-Weitergabe zusätzlich „Link kopieren“) | 1 (+1) |

**Gesamt: 7 Klicks (+1 Abteilung, +1 R, +1 Kopieren) über 4 Seiten (Liste → Neu → Liste → Mitgliedsseite) und 1 Dialog.** Danach muss die eingeladene Person auf ihrem Gerät den Link öffnen, Namen wählen und einen Passkey erstellen (`pages/invite.tsx`). Ergebnis: Konto **ohne jede Rolle**, sieht „nichts“ (`roles.account.none`: „Keine Rolle – kann nichts sehen oder ändern“) – außer Rollen über Gruppen, die ihr Mitglied schon erreicht.
Reihenfolgezwang: Mitglied **vor** Konto (Einladung braucht `member_id`); Konto **vor** Rolle (Trigger „roles can only be assigned to accounts“); Einladung erst nach Annahme als Konto sichtbar.

### 3.2 (b) Einer Abteilung oder Gruppe zuordnen

| Weg | Klicks (ab Verwaltung) | Seiten |
|---|---|---|
| Abteilung **beim Anlegen** (Auswahl im Formular) | 0 zusätzlich (1 Auswahl) | – |
| Abteilung **später**: Mitglieder → Mitglied → „Abteilung hinzufügen“ → (Abteilung, Beitragsart, Beginn wählen) → „Hinzufügen“ | 4 (+2–3 Auswahlfelder) | Liste → Mitgliedsseite → Dialog |
| Gruppe **von Hand**: Mitglieder → Mitglied → „Zu Gruppe hinzufügen“ → Gruppe wählen → „Hinzufügen“ | 4 (+1) | Liste → Mitgliedsseite → Dialog |
| Gruppe **von Hand** von der Gruppenseite aus: Struktur → Gruppen → Gruppe → „Mitglied hinzufügen“ → Suche → Auswahl | ca. 5 | Gruppen → Gruppe |
| Gruppe **nach Regel** | 0: ergibt sich aus der Abteilungszugehörigkeit (`groups.member.manualOnly`) | – |

Nebenwirkung: Ist eine Rolle an die Gruppe gebunden, bekommt das Konto sie sofort; der Kern lehnt die Zuordnung mit `403` ab, wenn die handelnde Person diese Rolle selbst nicht vergeben dürfte (`rolereach`, `docs/rollen.md`). Die Mitgliedsseite sagt vorab nichts davon (Vermutung; im Abschnitt „Gruppen“ gibt es kein Hinweisfeld, Texte `groups.member.*`).

### 3.3 (c) Rolle / Rechte geben (Beispiele Kassenwart, Abteilungsleiter)

**Fall 1: Rolle existiert schon, Konto existiert** (Normalfall nach 3.1)

Konten → „Rolle vergeben“ → Radio der Rolle → „Vergeben“ (→ R) = **4 Klicks (5 mit R), 1 Seite + 1 Dialog.** Die Person wählt die Rolle nur anhand des **Namens**, die Rechte stehen im Dialog nicht.

**Fall 2: Rolle „Kassenwart“ gibt es noch nicht**
- Variante A: bei der Modulinstallation im Schritt „Rollen“ vorausgewählt (`modules.wizard.roles`), 0 zusätzliche Klicks außer „Weiter“ im Assistenten. Die Rolle wird erst nach erfolgreicher Installation mit eigener Bestätigung angelegt (`docs/rollen.md`, „Vorgeschlagene Rollen aus Modulen“). **Mehrere Module schlagen dieselbe Kennung `kassenwart` vor** (`modules/finanzen`, `beitraege`, `spenden`): Beim zweiten und dritten Modul **ergänzt** der Vorschlag die bestehende Rolle und ist **nicht vorausgewählt und hervorgehoben** („Die Rolle „…“ gibt es schon. Sie bekommt zusätzlich N Rechte“, `modules.roleHints.extend_*`). Ob man das ankreuzt, muss man selbst merken.
- Variante B: von Hand: Rollen (1) → „Rolle anlegen“ (2) → Name tippen → „Weiter“ (3) → Bereiche aufklappen (je Modul 1, hier 3) → Rechte ankreuzen (Finanzen 4 + Beiträge 4 + Spenden 4 = 12, wenn man die Vorschläge der Manifeste nachbaut) → „Weiter“ → „Speichern“ → R → dann Fall 1. **Rund 25 Klicks über 3 Seiten.** Im Editor stehen die 24 Kern-Rechte in einem einzigen zugeklappten Bereich „Verein (Kern)“.

**Fall 3: Abteilungsleiter** (keine Vorlage im Kern; nur Text in der Hilfe `rollen#abteilung`, `abteilungen#abteilungsleitung`)
1. Rollen → „Rolle anlegen“ → Name „Abteilungsleitung“ → Weiter → „Verein (Kern)“ aufklappen → „Mitglieder lesen“ + „Mitglieder ändern“ ankreuzen (+ ggf. „Rundmail senden“) → Weiter → Speichern → R ≈ **9–10 Klicks**.
2. Konten → „Rolle vergeben“ → Radio „Abteilungsleitung“ → Radio „Nur für eine Abteilung (mit Unterabteilungen)“ → Abteilung auswählen → „Vergeben“ → R ≈ **6–7 Klicks**.
**Gesamt rund 16 Klicks, 2 Seiten, 3 Dialoge.** Die Seite Abteilungen (wo man „Fußball“ sieht) kennt diesen Weg nicht. Zusatzerklärungen: `roles.assign.departmentWay` („Die Mitglieder findet die Person oben unter „Apps“ → „Verwaltung“ → „Mitglieder“.“), `roles.assign.scopeWrite`. Beim Zuweisen **prüft der Kern**, dass die Rolle nur scopable Rechte enthält (`roles.error.notScopable`); eine Rolle mit „Rollen verwalten“ lässt sich nicht für eine Abteilung vergeben. Das erfährt man erst im Fehlerfall (**Vermutung**: der Dialog zeigt die Wahl „Nur für eine Abteilung“ nur für passende Rollen; in `account-roles.tsx` Zeile ~647 steht `scopeChoice`, Bedingung nicht im Detail verfolgt).

**Gesamtkette „Neue Person wird Kassenwart“**: Mitglied anlegen → Einladen → (Person nimmt an) → Konten → Rolle vergeben: **4 Seiten + 2 Dialoge + 1 Fremdgerät, ca. 11–12 Klicks**, falls die Rolle schon da ist.

### 3.4 (d) Rechte einer bestehenden Person ändern

| Absicht | Weg | Klicks |
|---|---|---|
| Person bekommt eine weitere Rolle | Konten → Konto finden → „Rolle vergeben“ → Radio → „Vergeben“ (→ R) | 4 (5) |
| Person verliert eine Rolle | Konten → Chip „Rolle {…} entziehen“ → „Entziehen“ (→ R) | 3 (4) |
| Rechte **dieser Person** abweichend ändern | **Nicht möglich**. Es gibt keine Rechte direkt an Personen. Nur eine neue Rolle mit passenden Rechten anlegen oder die Rolle für alle ändern. | – |
| Rechte **der Rolle** ändern (wirkt für alle Inhaber sofort) | Rollen → „Rechte bearbeiten“ → Weiter → Häkchen → Weiter → „Speichern“ (→ R) | ca. 6–7 |
| Person soll Rolle über Gruppe verlieren | Gruppe von Hand: Mitglieder → Mitglied → „Entfernen“ in „Gruppen“; Regelgruppe: Abteilung beenden (Mitglied → Abteilungen → „Beenden“) | 3–5 |
| Herausfinden, woher eine Rolle kommt | Konten → „Warum hat … diese Rollen?“ | 1 |

Fallstricke: Entziehen einer direkten Rolle nimmt eine Rolle über Gruppe nicht weg (Hinweis im Dialog `roles.unassign.staysVia_*`). Bereichsrollen stehen in einem getrennten Chip-Bereich. Wer **nicht** alle Rechte der Rolle selbst hat, darf sie weder vergeben noch entziehen („Niemand vergibt mehr, als er selbst hat“, `roles.reason.missingRights`).

### 3.5 (e) Person ausscheiden lassen / sperren

| Absicht | Weg | Klicks | Folge |
|---|---|---|---|
| **Austritt** | Mitglieder → Mitglied → Datum → „Austritt erfassen“ (`members.leave.submit`) | 3 (ohne Rückfrage-Dialog; in `LeaveSection` nicht gefunden) | Am Austrittstag (sofort, wenn Datum ≤ heute) sperrt der Kern das Konto als `system/accounts`, Rollen enden; Rollen über Gruppen enden am Austrittstag. Hat das Konto Rollen, die die handelnde Person nicht entziehen dürfte (z. B. `admin`), schlägt es mit `members.leave.forbidden` fehl („Bitte eine Person mit Administration …“). Letzter effektiver Admin: `members.leave.lastAdmin`. |
| **Sperren** ohne Austritt | Konten → „Sperren“ → „Sperren“ (→ R) | 2 (3) | Rollen entzogen und gemerkt, Anmeldungen enden, Bereichsrollen werden mit entzogen und **kommen nicht zurück**. |
| **Entsperren** | Konten → „Entsperren“ → gemerkte Rollen ankreuzen → „Entsperren“ | 3+ | – |
| **Löschen** des Kontos | Konten → „Löschen“ → „Endgültig löschen“ | 2 (3) | Mitglied bleibt, kann neu eingeladen werden. |
| **Löschen auf Antrag** des Mitglieds | Mitglied → „Mitglied löschen …“ → „Endgültig löschen“ | 3 | – |
| **Wieder aufnehmen** nach Austritt | Der Text `accounts.error.unlockLeft` spricht von „Neuaufnahme“; im Code und in den Docs wurde **kein beschriebener Weg** gefunden (**Vermutung**: neues Mitglied anlegen, Konto neu einladen; „Austritt zurücknehmen“ geht nur bis zum Austrittstag, `members.leave.cancelLeft`). | – | – |

### 3.6 (f) „Was darf Person X?“ und „Wer darf Y?“ – gibt es eine Ansicht der wirksamen Rechte?

**Nein, keine zusammengeführte Ansicht in der Oberfläche.** Belegt: In `web/app/src/` wird `GET /api/v1/me/rights` nur für die eigene Navigation und Wächter genutzt (`lib/grants-context.tsx`); keine Seite listet die Rechte des **eigenen** Kontos auf, und keine die Rechte **einer anderen** Person.

**„Was darf Person X?“** (heute, jeweils eigener Schritt):
1. Konten → Konto von X finden → Chips mit direkten Rollen lesen (1 Navigations-Klick).
2. Aufklapper „Warum hat X diese Rollen?“ → alle wirksamen Rollen mit Herkunft „direkt“, „über Gruppe …“ (1 Klick). Das Mitglied hat denselben Aufklapper unter „Zugang zur Verwaltung“.
3. Bereichsrollen: Chips „Rolle · Abteilung“ auf der Konten-Seite.
4. Rechte jeder Rolle: Rollen → Karte der Rolle (1 Klick Navigation, dann Karten durchsuchen).
5. Modul-Sichtbarkeit: nirgends; **Vermutung/Ableitung**: man muss die Rechte jeder Rolle gegen die Modul-Rechte lesen.
→ Mindestens **3 Seitenwechsel**, davon einer zum Zusammensetzen im Kopf. Rechte aus mehreren Rollen werden nicht vereint, Voraussetzungen (z. B. „Mitglieder ändern“ braucht „Mitglieder lesen“) bleiben unerklärt.
Zusatzweg: API `GET /api/v1/roles?principal=<Konto>` liefert die wirksamen Rollen samt Herkunft (und Rechten, `HeldRole`, `core/internal/roles/me.go` `heldRoleJSON`/`RolesWithOrigins`), aber **keine UI** dafür; `vos roles list` nur Rollen, nicht Personen.

**„Wer darf Y?“** (Y = Recht oder Rolle):
- Wer hat Rolle R: Rollen-Seite zeigt nur die Zahl, beim Löschen („N Konten haben diese Rolle“); Editor „Für Abteilungen vergeben“ zeigt Namen **nur** der Bereichszuweisungen; direkte Inhaber nur durch Durchsehen aller Konten, oder Export „Rollenzuordnungen“ (Assistent in 3 Schritten, ca. 5–6 Klicks, XLSX/CSV; `docs/export.md`). Die Modul-Folgeseite nutzt `principalsOf` nur für „noch hat sie niemand“ (`admin-modules.tsx` Zeile 637).
- Wer hat Recht Y: Rechte → Rollen → Inhaber ist ein **dreistufiger Rückschluss ohne Suchfunktion** (Rollen suchen, die Y enthalten; dann Inhaber der Rolle; dann Gruppen der Rolle: im Editor „Gruppen“ mit „wirkt für N Personen“; dann Mitglieder der Gruppe). Es gibt keine Suche nach Recht.
- Wer darf Modul M nutzen: Modul sichtbar, wenn ein Modulrecht vorhanden ist (`access.ModuleVisible`); keine Seite zeigt es.

---

## 4. Modulrechte in der Verwaltung

### 4.1 Was die Manifeste definieren (`modules/*/module.json`)

| Modul | `provides.rights` (Namen aus `right_names.de`) | `role_hints` | Besonderheit |
|---|---|---|---|
| **Finanzen** (`finanzen`, „Vereinskasse“) | `finanzen.lesen` Kassenbuch, Konten und Auswertungen ansehen; `.buchen` Buchen, stornieren und Kassen zählen; `.bestaetigen` Freigaben als zweite Person bestätigen; `.abschliessen` Geschäftsjahr abschließen und Haushalt beschließen; `.pruefen` Kasse prüfen und den Prüfvermerk unterschreiben; `.einrichten` Kasse einrichten …; `.teilkasse` Nur zugeordnete Kassen führen | `kassenwart`, `kassenpruefer`, `vorstand`, `abteilungskassierer` | `right_requires` je Recht → `lesen`; `provides.setup` (Einrichtungsassistent hinter Modul-Recht); `permissions` u. a. `core.departments.read`, `core.roles.read`, `core.ledger.read` |
| **Beiträge** (`beitraege`) | `.lesen`, `.verwalten`, `.einziehen`, `.einrichten` („Beiträge ansehen/…“) | `kassenwart`, `beitraege-lesen`, `kassenpruefer`, `vorstand` | – |
| **Spenden** (`spenden`) | `.lesen`, `.verwalten`, `.bestaetigen`, `.einrichten` | `kassenwart`, `vorstand`, `spenden-lesen`, `kassenpruefer` | `self_service` (Seite „Meine Spenden“ für jedes Mitglied) |
| **Imkerei** (`imkerei`) | `.staende.lesen`, `.staende.schreiben`, `.nachweise.drucken`, `.helfen`, `.verkauf` | `imker`, `imkerei-lesen`, `imkerei-helfer` | **`guest_rights`: `imkerei.helfen`** (Gäste) |
| **Chat** (`chat`) | **keine** (`provides` nur `notifications`, `counters`) | – | `permissions` enthält `core.counters.write`; alle Konten (kein Gast) sehen das Modul, weil `ModuleVisible` bei leerer Rechteliste `true` liefert (`core/internal/access/access.go`, Zeile ~252) |

Gleiche Rollen-Kennungen kommen in mehreren Modulen vor (`kassenwart` in finanzen, beitraege, spenden; `kassenpruefer` in drei; `vorstand` in drei). Sie verschmelzen zu **einer** Rolle (Ergänzung).

### 4.2 Wo man sie in der Verwaltung sieht oder steuert

| Ort | Was sichtbar | Was steuerbar |
|---|---|---|
| Rollen-Editor, Schritt „Rechte“ (`pages/role-edit.tsx`, `components/role-editor.tsx`) | Je Modul ein Bereich „{Modulname} (Modul {id})“ mit Rechten, Name aus `right_names`, **darunter die Kennung** (`RightId`, z. B. `finanzen.lesen`, kleine Schrift), Voraussetzungen „Benötigt: …“ | Rechte in Rollen wählen. Bei Rechten ohne Namen (kein `right_names`) steht nur die Kennung. |
| Rollen-Liste (`pages/roles.tsx`) | Modulrechte mit Modulname | – |
| Modul hinzufügen / aktualisieren (Assistent, Detailseite) | Rechte des **Moduls selbst** („Darf in VereinOS“), vorgeschlagene Rollen mit Rechte-Anzahl, Zusatz „wirkt für N Personen“ | Rollen auswählen, die angelegt/ergänzt werden |
| Konten (`pages/accounts.tsx`) | Nur Rollen-Namen | Rolle vergeben/entziehen |
| Modul-Detailseite, „Gäste“ | Gast-Rechte mit Namen (nur Imkerei) | Nur Anzeige, Gäste-Rechte bestätigt der Admin bei Installation/Update (`modules.update.guestRights`: „Neue Gast-Rechte:“) |
| Anwendungs-Raster oben | Modul erscheint nur mit mindestens einem seiner Rechte (oder wenn es keine Rechte hat) | – |
| Einrichtungsassistent des Moduls (Finanzen, Beiträge, Spenden) | Karte „{Modul} einrichten“ auf dem Schreibtisch nur für Konten mit `provides.setup.right` (`docs/konzept-vereinsstruktur.md` Abschnitt 3) | – |

Weiteres:
- Bei Entfernen eines Moduls bleiben seine Rechte an den Rollen gespeichert und werden im Editor unter „Rechte entfernter Module“ mit Kennung gezeigt (`roles.editor.removedTitle`).
- Rechte eines neu per CLI eingerichteten Moduls wirken erst nach Neustart des Kerns (`docs/module-anmeldung.md`, Abschnitt `set`).
- Gast-Rechte werden **nicht** vom Admin an Personen vergeben, sondern vom Gastgeber im Modul (`docs/hilfe/de/gaeste.md`). Der Admin kann Gästen nichts zuordnen und sieht sie nur unter Konten als „Gast“ mit „N Gastgeber“.
- Modul-interne Rollen (z. B. Chat-Gruppenleitung „Jedes Konto im Verein“, `docs/konzept-chat.md`) und das Rollenverzeichnis für Module (`docs/datenschutz/rollenverzeichnis.md`, `core/internal/roledir/`) existieren neben dem Rollensystem des Kerns. Wie `finanzen.teilkasse` einer Person „zugeordnet“ wird, wurde nicht geprüft (**offen**).

---

## 5. Inkonsistenzen und Reibungspunkte

### 5.1 Gleiche Sache, verschiedene Namen (Beleg: de.json bzw. Hilfe)

| Sache | Namen an verschiedenen Stellen |
|---|---|
| Anmeldeidentität | „Konto“ (Navigation, Konten-Seite), „Zugang zur Verwaltung“ (Mitgliedsseite `accounts.access.title`), „Gastzugang“ (Gäste), „Anmeldung“, Anzeigename statt Mitgliedsname. Die Einladung sagt „VereinOS mitzuverwalten“ (`auth.invite.intro`), auch wenn das Mitglied nur Schreibtisch/Kalender/Postfach nutzen soll. |
| Höchste Rolle | „Administration“ (Rollenname, `roles.assign.adminHint`), „Rolle admin“ (`home.notice.memberLeft`, `clubWizard.security.adminText`, `clubWizard.member.consequences`), „Admin“ („Zweiten Admin einladen“), „Vorstand“ (`forbidden.text`, `accounts.error.unlockLeft`) – der Vorstand existiert aber nicht als Konzept; Verben „Administration ernennen“ / „Rolle geben“ / „Rolle vergeben“. |
| Rolle ↔ Gruppe | UI „verbinden/trennen“ (`roles.groups.bind`), Doku/API „binden/lösen“, Menü „Gruppe hinzufügen“. Die Doku sagt es selbst: „Die Oberfläche sagt „verbinden/trennen“, die API und diese Seite „binden/lösen““ (`docs/rollen.md`). |
| Rolle zuweisen | UI „Rolle vergeben“, „Entziehen“; API/CLI „assign/unassign“ („zuweisen“); Export „Rollenzuordnungen“; Modul-Wizard „Rollen an Personen vergeben“. |
| Zuordnung zur Abteilung | „Abteilung hinzufügen“ (Dialog), „Zugehörigkeit“ (`departments.member.endTitle`), „Mitgliedschaft“ (Entwicklerdoku, `department_memberships`), `members.detail.label` „Mitgliedschaft“ meint dort etwas anderes (Status). |
| „Lesen“ | Kurztitel: „Mitglieder **lesen**“, „Rollen **sehen**“, „Konten **sehen**“, „Gruppen **ansehen**“, „Geburtsdatum **sehen**“ (`roles.rightShort.*`); Fehlermeldung: „Rollen **lesen**“ (`clubExport.error.forbidden.roles`); Modul-Permission „Rollen lesen“. |
| Mitglied ändern | „Mitglieder ändern“ (Kurz) vs. „Mitglieder anlegen, ändern und Austritte eintragen“ (Lang) vs. „für den ganzen Verein“ (`members.scope.readOnly`: „Ändern kann sie, wer Mitglieder für den ganzen Verein bearbeiten darf“) – das gleiche Recht mit drei Beschreibungen. |
| „Rechte“ der Module | Personenrechte vs. Modul-Berechtigungen (siehe 1.3). Dazu „Darf in VereinOS:“ und „Gast-Rechte“. |
| Bereichsrolle | UI „Nur für eine Abteilung (mit Unterabteilungen)“, Hilfe „Rolle nur für eine Abteilung“, „Abteilungsleitung“ (Beispielname, kein Begriff im Kern), Doku „Geltungsbereich“, „Bereich“, „scoped“. Auf der Mitgliederseite „Du siehst die Mitglieder von: …“. |
| Gäste | „Gast“ (Konten), „Helfer“ (Seite Meine Helfer, Dialog), Recht „Gäste und Helfer einladen“, „Gastgeber“, Hilfe „Helfer und Gäste“. |

### 5.2 Technische Namen, die Nutzern gezeigt werden

- **`core.counters.write`** (Chat) hat keine Übersetzung in `MODULE_PERMISSIONS` (`lib/modules.ts` 293–311); `PermissionList` fällt auf `<code>core.counters.write</code>` zurück, sofern `ids=true` (Katalogkarte `module-catalog.tsx:195` und Modul-Detailseite `module-detail.tsx:118`). Nur der Installationsassistent unterdrückt das (`ids={false}` → „Ein weiteres Recht (unter „Details“)“).
- **Modul-Rechte mit Kennung** in Kleinschrift unter jedem Namen im Rollen-Editor (`RightId`, z. B. `finanzen.abschliessen`), und bei Rechten ohne Namen die nackte Kennung. Absicht laut Code-Kommentar: „so a module cannot pass its right off as“ ein Kernrecht (`components/role-editor.tsx` ~130). Für eine Vereinsleitung ist das Rauschen.
- **Rollen-Kennung** („Kennung: kassenwart“, 2–32 Zeichen, nach Speichern fest) wird beim Anlegen abgefragt und auf der Rollenkarte gezeigt (`roles.list.id`, `roles.editor.id`). Beim Anlegen erscheint ein zweites Feld, das ein Laie nicht braucht.
- **Exporte**: „Rollen-ID (interne Kennung)“, „Rechte (Kennungen, mit Leerzeichen getrennt)“ (`clubExport.column.roles.*`) – gedacht für Verwaltung, aber technisch.
- **Hilfetexte** nennen Rechte in Klammern (`core.roles.write`, `core.departments.write` in `docs/hilfe/de/rollen.md`, `abteilungen.md`), statt nur den Alltagsnamen.
- **Keine** `core.…`-Kennungen in `de.json`-Fließtexten (Test-Suche mit Regex: 0 Treffer in Werten außerhalb der Berechtigungsliste). Die in der Aufgabe genannte Kennung `core.calendar.write` ist ein *Modul-Permission* und hat den Text „Termine in den Kalender eintragen“ (`modules.permissions.core_calendar_write`).

### 5.3 Fehlende Vorlagen, Voreinstellungen, Assistenten, Verknüpfungen

1. **Keine Rollenvorlagen im Kern.** Außer `admin` gibt es keine mitgelieferte Rolle („Vorstand“, „Kassenwart“, „Abteilungsleitung“, „Schriftführung“). Vorlagen kommen nur als `provides.role_hints` der Module (Finanzen, Beiträge, Spenden, Imkerei) und nur **während der Modul-Installation**. Ein Verein ohne Modul oder mit schon installierten Modulen hat sie später nicht mehr zur Hand (**Vermutung**: der Dialog öffnet sich nur beim Installieren/Aktualisieren; eine spätere Wiederaufnahme von Vorschlägen im Detail-Tab zeigt nur Namen, `modules.detail.rolesIntro`, ohne Übernehmen).
2. **Kein Assistent „Person einrichten“**, der Mitglied → Konto → Abteilung/Gruppe → Rolle in einem Fluss erledigt. Vorhandene Assistenten: Verein einrichten, Abteilungen einrichten, Gruppen einrichten, Export, Import, Backup, Domain, Modul hinzufügen, Modul-Einrichtung.
3. **Reihenfolgezwang** (belegt): Mitglied → Einladung → Annahme durch die Person → Konto → Rolle. Das Zuweisen geht erst, wenn die Person die Einladung angenommen hat. Der Konten-Seite fehlt „Einladen“ (`accounts.list.inviteHint`), obwohl der Einrichtungsassistent dorthin schickt (`clubWizard.security.adminLink`: „Zu den Konten“) und `modules.finish.toAccounts` ebenso.
4. **Neues Mitglied → Mitgliedsseite**: nach „Anlegen“ landet man auf der Liste ohne Direktlink (`member-new.tsx:79`). Der Anschluss „Einladen“ liegt auf einer Seite, die man erst suchen muss.
5. **Keine Verknüpfungen zwischen den Orten** (Beleg: Suche nach `ROLES_PATH`, `ACCOUNTS_PATH`, `MEMBERS_PATH` in `pages/` und `components/`):
   - Mitgliedsseite → Konto/Rollen: **kein Link**.
   - Konten → Rollen: **kein Link** (nur Rollen → Konten: „Zu den Konten“).
   - Abteilungen → Rollen (Abteilungsleitung): **kein Link**, kein Hinweis.
   - Rollen-Dialog „Rolle vergeben“ → Rechte der Rolle: **nicht einsehbar**.
   - Gruppe → Rolle verbinden: nur Anzeige, Verbinden **nur im Rollen-Editor** (Doku erklärt es `groups.roles.intro`).
   - Konten/Mitglieder/Module/Abteilungen: **keine Hilfe-Links** außer an Rollen, Gruppen, Abteilungen. Es gibt **keine Hilfeseite** zu Konten/Einladungen/Mitgliederverwaltung in `docs/hilfe/de/` (nur `rollen`, `gruppen`, `abteilungen`, `gaeste`, `mitglieder-angaben`, `module`).
6. **Mehrere Rechte für eine Aufgabe**: „Neue Person aufnehmen und ihr ein Amt geben“ braucht mindestens `core.members.write` (+`read`), `core.accounts.invite` (+`accounts.read`), `core.roles.write` (+`roles.read`), je nach Abteilung `core.departments.write`. Ein Kassenwart-Vorstand ohne Rollenvergaberecht kann Einladen, aber nicht Rolle geben; Hilfe erklärt „nur für die Administration empfohlen“ (`docs/rollen.md`).
7. **Rechte-Katalog ohne Gruppierung nach Aufgaben**: 24 Kern-Rechte in einer Liste, Titel technisch („Verein einrichten“, „Domain und Zertifikate“, „Web-Terminal öffnen“, „KI-Anwendungen verbinden“, „Transport anwenden“) neben Alltagsrechten. Die Auswahl ist nach Systemteil (Kern/Modul), nicht nach Aufgabe („Mitglieder verwalten“, „Finanzen“, „Vereinsleitung“).
8. **Kein Vorab-Hinweis zur Wirkung** beim Vergeben: Der Dialog zeigt nur Rollennamen (keine Rechte, keine Inhaberzahl). Beim Löschen sieht man die Inhaberzahl; beim Vergeben nicht.
9. **Rolle vergeben immer einzeln**, je Person und Rolle ein eigener Dialog mit R; kein Vergeben an mehrere Personen auf einmal (Beleg: Dialog hat nur ein `account`, `radio name="role"`).
10. **Rechte und Sperre/Austritt sind für Laien schwer zu überblicken**: Austritt kann scheitern, wenn die Person Rollen hat, die man selbst nicht entziehen dürfte (`members.leave.forbidden`); gesperrte Konten verlieren Bereichsrollen endgültig; Entsperren stellt nur direkte Rollen wieder her. Der Hinweis erscheint erst nach dem Fehler.
11. **Gäste**: Admin kann Gästen weder Rechte geben noch sehen, welches Modul sie nutzen (nur Anzahl der Gastgeber); das Recht dazu liegt bei den Gastgebern im Modul.
12. **Chat ohne Rechte**: nicht steuerbar, jedes reguläre Konto sieht das Modul (`ModuleVisible`). Es gibt in der Verwaltung keine Stelle, „Chat nur für Mitglieder X“ zu setzen (**Vermutung**: gewollt, aber für Vereinsleitungen nicht erkennbar).
13. **Keine Zusammenschau**: keine Seite „Was darf ich?“ (eigene Rechte), keine Seite „Was darf X?“, keine Rechte-Matrix. Prüfprotokoll vorhanden, aber nicht auf Rollen filterbar (**nicht geprüft**).
14. **Handysperre** kollidiert mit Alltag der Vereinsleitung: Rollenvergabe ist gesperrt, Einladen und Mitglied anlegen nicht (Beleg Hilfe; Einladen nicht in der Sperrliste).
15. **Zwei Hilfen mit Rechteglossar**: `docs/rollen.md` (Entwickler-Doku, Rechteliste) und `docs/hilfe/de/rollen.md` (Anwenderhilfe, ohne Rechteliste); die Rechtebeschreibungen in Alltagssprache stehen nur in `de.json` (`roles.right.*`) und im Rollen-Editor.

---

## 6. Wiederverwendbare Bausteine

**Assistenten und Fortschritt**
- Wizard-Muster mit „Zurück/Weiter/Später/Jetzt nicht“ und Zustand `open|later|dismissed|done`: `pages/club-wizard.tsx` (+ `lib/club-wizard-context.tsx`), `pages/departments-wizard.tsx`, `pages/groups-wizard.tsx`, `pages/admin-export.tsx`, `components/module-install-wizard.tsx` (Schritte `may` → `roles` → `summary`), `components/offsite-wizard.tsx`; Schreibtisch-Karte „Offene Assistenten“ (`components/desk-wizards.tsx`, `lib/desk.ts`).
- **„Nächste Schritte“ mit Haken** nach der Modulinstallation (`components/module-install-finish.tsx`, `lib/module-next-steps.ts`): ein Muster für „Mitglied angelegt → eingeladen → Rolle vergeben“.
- Schritt „Du im Verein“: `components/wizard-member-step.tsx` (legt Mitglied zum eigenen Konto an).

**Rollen und Rechte**
- Rollenvorschläge der Module: `provides.role_hints` in den `module.json`, Übernahme transaktional über `roles.ApplyDefinitions` (`core/internal/roles`, `core/internal/modules/rolehints.go`, `components/module-role-hints.tsx`). Der Kern wendet dabei die Eskalationsregeln an (`rolereach`).
- **Rechtebeschreibungen in Alltagssprache**: `roles.right.*` (Langtext) und `roles.rightShort.*` (Kurztitel) in `locales/de.json`; Modul: `right_names` (de/en) + `right_requires` im Manifest. Hilfsfunktionen `rightShortKey`, `rightLabelKey`, `requirementsOf`, `prerequisites`, `fillGaps`, `dependents` in `lib/roles.ts`; `RightLabel`, `rightName`, `groupTitle` in `components/role-editor.tsx`.
- **Wirksame Rollen mit Herkunft** bereits vorhanden: `GET /api/v1/roles?principal=` (`origins`: direct/group), `roles.Service.RolesWithOrigins`, `lib/roles.ts` `rolesWithOrigins`, Komponente `components/role-origins.tsx`. Daraus ließe sich eine Ansicht „Was darf X?“ bauen (**Vorschlag, nicht Bestand**).
- Rechte-Berechnung eigener Rechte: `lib/roles.ts` `effectiveGrants`, `catalogGrants`, `hasRight`, `scopeOf`, `grantsHave`; `lib/grants-context.tsx` (`useGrants`).
- Eskalationsschutz: UI-Erklärung `roles.reason.*`, `rightsGrantable`, `mayManage`; Kern `rolereach`.
- Rolle-Gruppe-Verbindung: `components/role-groups.tsx`, `components/reach-confirm-dialog.tsx`.
- Bereichsrolle: Auswahl in `components/account-roles.tsx` (`scopeChoice`), Anzeige `components/role-scoped.tsx`, Text `scopeRuleText`.
- Gäste: `components/helper-invite-dialog.tsx`, `components/share-link.tsx`, `components/qr-code.tsx`, `components/invite-dialog.tsx` (Link/E-Mail/QR, wiederverwendbar).
- Frische Bestätigung: `components/reauth-dialog.tsx` (`useReauth`, `ReauthCancelled`).
- Handysperre: `components/desktop-only.tsx`, `lib/desktop-only.ts`.
- Auswahlkomponenten: `components/member-picker.tsx`, `components/text-field.tsx`, `components/dialog.tsx`, `components/tabs.tsx`, `components/structure-tabs.tsx`, `components/action-menu.tsx`.
- Hilfe: `components/help-link.tsx` + `lib/help.ts` (`helpHref('rollen','abteilung')`), Markdown in `docs/hilfe/de/` mit Anker; bestehende Anker: `rollen#anlegen`, `#rechte`, `#voraussetzungen`, `#ausweitung`, `#vorgeschlagene-rollen`, `#gruppen`, `#abteilung`, `#loeschen`; `abteilungen#abteilungsleitung`, `gruppen#rollen`, `gaeste#…`.
- Hilfetexte zu den Abläufen, die schon in Alltagssprache existieren: `docs/hilfe/de/rollen.md` („Niemand vergibt mehr, als er selbst hat“, „Rolle nur für eine Abteilung“ mit Schrittfolge „So vergibst du sie“), `abteilungen.md#abteilungsleitung`, `gruppen.md`, `gaeste.md`, `module.md#vorgeschlagene-rollen`, `am-computer.md`.
- Export als „Wer darf was“-Brücke: Datenarten `roles` und `role_assignments` (`pages/admin-export.tsx`, `core/internal/clubexport`).
- Navigation und Kacheln: `components/destinations.ts` (ein Ziel pro Seite mit Hinweis `hint`), `pages/admin-home.tsx`.
- CLI: `vos roles assign|unassign|list|rights`, `vos members add|leave`, `vos groups`, `vos departments` (`docs/cli.md`).

---

## Anhang: Zusammenfassung der Belegstellen

| Thema | Wichtigste Dateien |
|---|---|
| Rechtemodell, Regeln, API, UI-Beschreibung | `docs/rollen.md` (Abschnitte „Rechtemodell“, „Schutz vor Rechteausweitung“, „In der Oberfläche“, „Gruppen“, „Rollen über Gruppen“, „Rollen mit Geltungsbereich“) |
| Konzept Struktur/Gruppen/Bereich | `docs/konzept-vereinsstruktur.md` (Datenmodell Abschnitt 2, Entscheidungen E1–E11) |
| Rechtekatalog im Code | `core/internal/access/access.go`, `access/scope.go`, `core/internal/roles/*.go`, `core/internal/rolereach/rolereach.go` |
| Datenmodell | `core/internal/store/migrations/0002, 0004, 0005, 0007, 0008, 0036, 0040, 0042, 0043, 0044, 0046` |
| Routen | `web/app/src/app.tsx`, `lib/*.ts` (`*_PATH`), `components/destinations.ts` |
| Seiten | `pages/{members,member-new,member-edit,accounts,roles,role-edit,admin-departments,admin-groups,admin-group,departments-wizard,groups-wizard,club-wizard,admin-modules,my-helpers,invite}.tsx` |
| Komponenten | `components/{account-roles,account-actions,invite-dialog,role-editor,role-dialogs,role-groups,role-origins,role-scoped,reach-confirm-dialog,member-departments,member-groups,module-role-hints,module-install-wizard,module-install-finish,module-detail,module-catalog}.tsx` |
| Texte | `web/app/src/locales/de.json` (Schlüssel `roles.*`, `accounts.*`, `members.*`, `departments.*`, `groups.*`, `modules.*`, `admin.*`, `home.*`, `clubWizard.*`, `auth.invite.*`) |
| Module | `modules/{beitraege,chat,finanzen,imkerei,spenden}/module.json` |
| Hilfe | `docs/hilfe/de/{rollen,abteilungen,gruppen,gaeste,module,am-computer}.md` |
| Klickfolge E2E | `web/e2e/flows/core/abteilungsleitung.spec.ts` (Konten → „Rolle vergeben“ → Radio → Bereich → Abteilung → „Vergeben“) |

### Offene Punkte (nicht geprüft oder Vermutung)
- Ob `RoleOrigins` auf der Mitgliedsseite Bereichsrollen mit anzeigt.
- Ob „Einladen“ von der Handysperre erfasst ist.
- Ob der Rollendialog die Bereichs-Wahl nur bei passenden Rollen zeigt (`scopeChoice`-Bedingung nicht verfolgt).
- Wie `finanzen.teilkasse` in Finanzen einer Person zugeordnet wird.
- Der in `accounts.error.unlockLeft` genannte Weg „Neuaufnahme“ für ausgetretene Mitglieder.
- Ob das Prüfprotokoll nach Konto/Rolle filterbar ist.
- Keine Browserprüfung durchgeführt; Klickzahlen sind aus dem Code abgeleitet (Komponenten, E2E-Test), nicht gemessen.
