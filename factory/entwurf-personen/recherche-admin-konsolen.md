# Recherche: Benutzer, Rollen und Rechte so, dass Laien es verstehen

Stand: 2026-12-09. Nur lesend recherchiert. Alles sind eigene Paraphrasen.
Kennzeichnung: **[belegt]** = Seite wurde gelesen. **[Suche]** = nur Suchtreffer-Zusammenfassung. **[Eigene Einschätzung]** = Schluss aus mehreren Quellen, kein Beleg.

Nicht erreicht: NN/g hat nach meiner Suche keinen eigenen Artikel zu Berechtigungsoberflächen. Es gibt nur allgemeine NN/g-Leitlinien (Wizards, Defaults, Progressive Disclosure). Die Material-3-Seite zu Stepper/Assistenten habe ich nicht gefunden. Material 3 hat soweit ich sehe keine offizielle Stepper-Komponente. Die Treffer stammen von Material 1, MUI, Visa, GitLab und Red Hat. Die Quellen zu Slack, Jira und Asana sind teils Suchtreffer oder Hilfeseiten, die sich nicht abrufen ließen.

## 1. Je System: was gut gelöst ist, was nicht

### Google Workspace Admin-Konsole
- Gut: Nutzer anlegen ist ein kurzer Dialog: Name, E-Mail, optional Organisationseinheit und Passwort. Danach kommt „Vorschau und senden“ für die Willkommensmail. **[belegt]** https://knowledge.workspace.google.com/admin/users/add-an-account-for-a-new-user
- Gut: Die Willkommensmail führt zum Passwort-Zurücksetzen, der Link läuft nach 48 h ab, und der Zugriff kann bis 24 h dauern. Das sind ehrliche Hinweise auf Verzögerungen. **[belegt]** (gleiche URL)
- Gut: Admin-Rollen sind vordefiniert, benutzerdefinierte Rollen sind eine Auswahl von „Privilegien“. Die Privilegien bestimmen, welche Kacheln und Einstellungen sichtbar sind. Ein Rollen-Admin kann nie Super-Admins ändern. **[belegt]** https://knowledge.workspace.google.com/admin/users/create-edit-and-delete-custom-admin-roles
- Schwach: Anlegen und Rechte sind getrennt (Nutzer, Gruppe und Rolle sind jeweils eigene Orte). Bei der Rolle gibt es keine Alltagszusammenfassung, nur eine Liste von Privilegien mit Verweis auf eine Erklärseite. Die Organisationseinheit (Baum) ist für Laien schwer. **[belegt/Eigene Einschätzung]**

### Microsoft 365 Admin Center / Entra
- Gut: „Benutzer hinzufügen“ ist ein geführter Assistent mit festen Schritten: Grunddaten, Lizenzen, optionale Einstellungen (Rollen, Profil), Überprüfen und beenden. Rollen sind absichtlich in einem eingeklappten Bereich „Optional“. **[belegt]** https://learn.microsoft.com/en-us/microsoft-365/admin/add-users/add-users
- Gut: Der Abschluss bietet Passwort drucken oder als PDF, Willkommensmail und „als Vorlage speichern“. Das Passwort wird automatisch erzeugt und muss beim ersten Login geändert werden (beides vorausgewählt). **[belegt]** (gleiche URL)
- Gut: Jede Rolle hat eine Beschreibung der Form „Weisen Sie die Rolle Personen zu, die … tun müssen“. Das ist Aufgabensprache. Beispiel: Passwort-Admin statt Global Admin, wenn jemand nur Passwörter zurücksetzen soll. **[belegt]** https://learn.microsoft.com/en-us/microsoft-365/admin/add-users/about-admin-roles
- Gut: Rollen-Detailansicht mit Reiter „Berechtigungen“ (was darf die Rolle) und „Zugewiesen“ (wer hat sie). Zusätzlich gibt es Warnkarten, etwa ab 5 Global Admins oder mehr als 10 privilegierten Zuweisungen. **[belegt]** about-admin-roles und https://learn.microsoft.com/en-us/entra/identity/role-based-access-control/best-practices
- Gut: Hinweis „fewest permissions“ steht direkt im Anlege-Dialog. Ein Global Admin kann seine eigene Rolle nicht entfernen, damit nie null Admins übrig bleiben. **[belegt]**
- Schwach: Über 65 Rollen, Lizenzen, Gruppen, Admin-Einheiten, PIM und Conditional Access verwirren Laien. Lizenz und Rolle sind zwei getrennte Konzepte. Es fehlt die Frage „was darf Person X jetzt wirklich?“ in einfacher Form. **[belegt/Eigene Einschätzung]**

### Slack
- Gut: Wenige, klar abgegrenzte Rollen (Owner, Admin, Mitglied, Gast). Eine Vergleichstabelle zeigt pro Fähigkeit Häkchen, ein Sonderzeichen für „nur Owner“ und eins für „nur wenn Owner die Standardeinstellung ändert“. **[belegt]** https://slack.com/help/articles/201314026-Permission-levels-in-Slack
- Gut: Zugriff entsteht über Kanäle, die man sichtbar betritt. Gäste sind klar eingeschränkt, etwa keine Kanäle anlegen. **[belegt]**
- Schwach: Die Tabelle ist nur Dokumentation und kein Teil der Rollenauswahl. Standardwerte, die der Owner ändern kann, machen die Rollen je Workspace unterschiedlich. **[Eigene Einschätzung]**

### Microsoft Teams
- Nur über M365 mitbehandelt (Rollen Owner/Mitglied/Gast je Team, Admin-Rollen im Admin Center). Nicht separat geprüft. Teams-Mitgliedschaft hängt an einer Microsoft-365-Gruppe. **[Eigene Einschätzung, nicht belegt]**

### Notion
- Gut: Vier Stufen in Alltagsworten: Voller Zugriff, Kann bearbeiten, Kann kommentieren, Kann ansehen. Freigabe läuft über den „Teilen“-Knopf direkt an der Seite. Dort sieht man, wer schon Zugriff hat. **[belegt]** https://www.notion.com/help/sharing-and-permissions
- Gut: Unterseiten erben, lassen sich aber gezielt abweichend einstellen. Teamspaces haben eigene Standardrechte für neue Seiten. **[belegt]**
- Schwach: Bei Überschneidung gilt die breiteste Berechtigung. Wer Zugriff beschränken will, versteht schlecht, warum jemand trotzdem mehr darf. Gäste brauchen ein eigenes Konto. Wird eine Seite in den privaten Bereich verschoben, bleibt der Zugriff auf deren Unterseiten bestehen, was Laien überrascht. **[belegt]**

### GitHub Organizations
- Gut: Organisationsrollen haben eine Zeile pro Rolle (Owner, Member, Moderator, Billing Manager, Security Manager, Outside Collaborator). Billing Manager kann Zahlung verwalten, ohne Daten zu sehen. Hinweis: Owner auf mindestens zwei Personen begrenzen, aber klein halten. **[belegt]** https://docs.github.com/en/organizations/managing-peoples-access-to-your-organization-with-roles/roles-in-an-organization
- Gut: Repository-Rollen Read/Triage/Write/Maintain/Admin sind als „für wen gedacht“ beschrieben (Beispiel: Maintain für Verantwortliche ohne heikle, unumkehrbare Aktionen). **[belegt]** https://docs.github.com/en/organizations/managing-user-access-to-your-organizations-repositories/managing-repository-roles/repository-roles-for-an-organization
- Gut: Teams können verschachtelt sein. Unterteams erben die Rechte des Elternteams. Mitglieder von Unterteams sind nicht automatisch im Elternteam, erscheinen aber in dessen Mitgliederliste. **[belegt]** https://docs.github.com/en/organizations/organizing-members-into-teams/about-teams
- Schwach: Vererbung über Teams ist für Laien kaum nachvollziehbar. Eine „Vorschau des Zugriffs“ konnte ich nicht belegen. Die Seite zu Base permissions war nicht abrufbar. Eigene Rollen gibt es nur in Enterprise Cloud. **[belegt/offen]**

### Nextcloud
- Gut: Neue Accounts sind standardmäßig in keiner Gruppe (sicherer Start). Passwort wird entweder gesetzt oder der Nutzer legt es selbst per E-Mail fest. Gruppen weisen Zugriff auf Ressourcen zu. Neue Mitglieder haben sofort Zugriff. **[belegt]** https://docs.nextcloud.com/server/latest/admin_manual/configuration_user/user_configuration.html
- Gut: Delegation über Gruppen-Admins: Sie dürfen nur in ihren Gruppen Konten anlegen und ändern. Sie haben keinen Systemzugriff und können keine bestehenden Konten in ihre Gruppe ziehen. Die Standard-Quota gilt automatisch für neue Konten. **[belegt]** (gleiche URL)
- Schwach: Anzeigename gegen Gruppen-ID (nur die ID zählt für Befehle) ist verwirrend. Der Konto-Name kann nicht mehr geändert werden. Es gibt keine Zusammenfassung „was darf diese Person“. **[belegt/Eigene Einschätzung]**

### Okta (Kurzform)
- Modell: Principal (Nutzer, Gruppe, App) + Rolle + Ressourcenset = Zuweisung. Standardrollen gelten org-weit, lassen sich auf Apps oder Gruppen eingrenzen. Rechte ergeben sich aus direkten und über Gruppen geerbten Rollen. **[belegt]** https://developer.okta.com/docs/concepts/role-assignment/
- Bewertung: Sehr mächtig, für Laien zu abstrakt (Binding, ORN). Als Idee taugt „Rolle gilt nur für diesen Bereich“. **[Eigene Einschätzung]**

### Auth0 (Kurzform)
- Rollen bündeln Berechtigungen und Personen bekommen nur Rollen. Mehrere Rollen addieren sich (Vereinigungsmenge). Rechte sind technische Aktionen („lesen:Berichte“). **[belegt]** https://auth0.com/docs/manage-users/access-control/rbac
- Bewertung: Gutes Entwicklermodell (Rollen, additiv), aber keine Laienoberfläche. **[Eigene Einschätzung]**

### Atlassian / Jira Projektrollen
- Idee: Projektrollen sind Platzhalter, die pro Projekt mit Personen oder Gruppen gefüllt werden. Schemata ordnen den Rollen die Rechte zu und lassen sich für mehrere Projekte wiederverwenden. Klassisch gab es Administratoren, Developers und Users. In neuerem Jira Cloud sind es Administratoren, Mitglieder und Betrachter. Die Quellen widersprechen sich je nach Produkt und Version. **[Suche]** https://confluence.atlassian.com/display/JIRA062/Managing+Project+Roles und https://community.atlassian.com/learning/lesson/explore-roles-for-a-software-project
- Gut: Berechtigungsschema einmal definieren, Rollen pro Projekt belegen. Das entkoppelt „was darf die Rolle“ von „wer hat sie“.
- Schwach: Zwei Schichten (Schema und Rolle) plus globale Jira-Admins sind für Laien nicht einfach. Das ist ein bekanntes Pain-Point-Thema. **[Eigene Einschätzung]**
- Die offizielle Cloud-Seite lieferte keine Details und verwies nur auf Unterartikel. **[belegt, leer]**

### Asana
- Gut: Vier Projektstufen: Project admin, Editor, Commenter, Viewer. Zugriff läuft über den „Teilen“-Knopf, daneben ein Dropdown pro Person. Wer einem geteilten Projekt beitritt, wird standardmäßig Editor. Bei mehreren Ebenen gewinnt meist die höhere. **[Suche]** https://help.asana.com/s/article/individual-project-permissions und https://forum.asana.com/t/asana-permissions-the-guide-2026/1133053
- Schwach: Ausnahmen (zugewiesene Aufgabe gibt Viewer zusätzliche Rechte) sind unerwartet. Quellen widersprechen sich bei den Details des Commenters. Die Hauptseite war nicht abrufbar. **[Suche]**

## 2. Übertragbare Muster, nach Wirkung für Laien sortiert

Wirkung ist meine Einschätzung (hoch, mittel, gering). Die Belege stützen jeweils das Muster, nicht die Wirkung.

| # | Muster | Wirkung | Beleg |
|---|---|---|---|
| 1 | **Wenige Rollen mit Aufgaben-Namen und „für wen gedacht“-Satz** (Mitglied, Kassenwart, Vorstand statt Einzelrechte). | hoch | GitHub-Repo-Rollen https://docs.github.com/en/organizations/managing-user-access-to-your-organizations-repositories/managing-repository-roles/repository-roles-for-an-organization ; M365-Rollenbeschreibungen https://learn.microsoft.com/en-us/microsoft-365/admin/add-users/about-admin-roles |
| 2 | **Ein geführter Assistent mit festen, benannten Schritten** (Wer? Was darf die Person? Prüfen und fertig). Nur für seltene Vorgänge. Konkrete Button-Beschriftungen, Zurück, Fortschritt sichtbar, Abbruch und Fortsetzen möglich. | hoch | NN/g https://www.nngroup.com/articles/wizards/ ; M365 https://learn.microsoft.com/en-us/microsoft-365/admin/add-users/add-users |
| 3 | **Sichere Standardwerte, vorausgewählt, mit Erklärung** (automatisches Passwort, Wechsel beim ersten Login, neue Konten ohne Gruppe/ohne Adminrechte). Zufällige Defaults vermeiden. | hoch | NN/g https://www.nngroup.com/articles/the-power-of-defaults/ ; M365 und Nextcloud (siehe oben) |
| 4 | **Erweiterte Optionen zuklappen** (Rollen und Profil als optionaler Schritt). Maximal zwei Ebenen. | hoch | NN/g https://www.nngroup.com/articles/progressive-disclosure/ ; M365 add-users |
| 5 | **Übersicht „Was kann diese Person?“ in Alltagssatz** plus „Wer hat diese Rolle?“ als zweite Ansicht (Reiter Berechtigungen und Zugewiesen). | hoch | M365 Role assignments (about-admin-roles). Bei Google fehlt die Laienfassung. Die Alltagssprach-Zusammenfassung selbst ist **[Eigene Einschätzung]** |
| 6 | **Zusammenfassungsschritt vor dem Speichern** („Überprüfen und beenden“), idealerweise mit Wirkungsvorschau („Danach darf Anna: …, nicht: …“). Der Schritt selbst ist belegt, die Wirkungsvorschau als Text nicht. | hoch | M365 add-users; Vorschlag dazu bei https://saasui.design/blog/saas-permissions-roles-ux-patterns **[Suche]** |
| 7 | **Abschluss mit Zugangsdaten-Weitergabe** (drucken oder PDF, Willkommensmail mit Vorschau). Hinweis, wie lange der Link gilt. | hoch | M365 und Google (siehe oben) |
| 8 | **Vorlagen** („als Vorlage speichern“, Rolle als Paket). „Wie Person X“ als Kopierfunktion ist eine Ableitung davon. | mittel/hoch | M365 add-users (Vorlage speichern). Kopieren von Person X selbst nicht belegt **[Eigene Einschätzung]** |
| 9 | **Sicherungen gegen Aussperren** (letzten Admin nicht entfernbar, Warnung bei der eigenen Rechtsminderung, Warnkarte bei zu vielen Admins). | hoch | M365 about-admin-roles ; Entra best practices https://learn.microsoft.com/en-us/entra/identity/role-based-access-control/best-practices ; Warnungen laut https://saasui.design/blog/saas-permissions-roles-ux-patterns **[Suche]** |
| 10 | **Wenige Admins und „fewest permissions“ direkt an der Stelle der Zuweisung** erklären (Passwort-Admin statt Alles-Admin). | mittel | M365 about-admin-roles ; GitHub: Owner auf wenige Personen begrenzen |
| 11 | **Zugriff über „Teilen“ direkt am Objekt** mit vier Stufen in Alltagsworten (Ansehen, Kommentieren, Bearbeiten, Voller Zugriff). | mittel | Notion https://www.notion.com/help/sharing-and-permissions ; Asana (Suche) |
| 12 | **Delegation im Kleinen** (Gruppen-Admin darf nur eigene Gruppe verwalten, keine Systemeinstellungen). Passt zu Abteilungsleitern im Verein. | mittel | Nextcloud https://docs.nextcloud.com/server/latest/admin_manual/configuration_user/user_configuration.html |
| 13 | **Gründe für gesperrte Aktionen anzeigen** und Vererbung erklären („Rechte kommen von Gruppe X“), statt Schalter, die nichts tun. | mittel | https://saasui.design/blog/saas-permissions-roles-ux-patterns **[Suche]**; M365 sagt, dass fehlende Rolle der Grund ist |
| 14 | **Regelmäßige Zugriffsüberprüfung** (jährlich Liste „Wer hat noch welche Rolle?“ mit Bestätigen oder Entfernen). | mittel | Entra Access Reviews (best-practices-Seite, Punkt 4). Die Laienfassung für Vereine ist **[Eigene Einschätzung]** |
| 15 | **Rollen addieren sich, nie abziehen** (einfache Regel: Rechte sind die Summe aller Rollen). | mittel | Auth0 https://auth0.com/docs/manage-users/access-control/rbac ; Okta role-assignment ; Notion (breiteste gewinnt) |
| 16 | **Ein Bereich gilt nur für einen Teil** (Rolle für „Kasse“ oder „Jugendabteilung“, nicht für alles). | mittel | Okta Resource Sets ; Entra Administrative Units (best-practices, Punkt 10) |
| 17 | **Gruppen- und Teamvererbung** | gering für Laien | GitHub-Teams: nützlich, aber schwer zu durchschauen. Wenn Gruppen, dann höchstens eine Ebene tief. **[Eigene Einschätzung]** |

## 3. Typische Fehler, die man vermeiden sollte

1. **Zu viele Rollen und Einzelrechte** (Entra über 65 Rollen). Für Laien reicht eine Handvoll. Eigene Rollen nur als „Fortgeschritten“.
2. **Rollenname ohne Satz dazu.** Wer „Maintain“ oder „Triage“ liest, weiß nichts. Jede Rolle braucht einen Satz „für Personen, die …“.
3. **Rechte nur als Liste technischer Privilegien** (Google-Privilegien, Auth0 `read:reports`). Es fehlt die Übersetzung in Alltagssprache.
4. **Anlegen und Rechte an verschiedenen Orten.** Danach weiß niemand, ob die Person schon alles hat. Alles in einem Ablauf zeigen.
5. **Zwei Konzepte nebeneinander** (Lizenz und Rolle bei Microsoft, Schema und Rolle bei Jira). Pro Frage ein Konzept.
6. **Unklare Konfliktregeln.** Notion (breiteste gewinnt), Asana (höhere gewinnt, Aufgabenausnahmen). Regel einmal klar nennen und im Ergebnis anzeigen.
7. **Vererbung unsichtbar.** Die Frage „Warum darf Person X das?“ muss die Quelle nennen (direkt, Gruppe, Rolle).
8. **Gefährliche Standardwerte.** Beitretende werden Editor (Asana), neue Mitglieder dürfen Kanäle anlegen. Standard sollte die kleinste sinnvolle Stufe sein.
9. **Kein Schutz vor Aussperren oder Admin-Wildwuchs.** Letzten Admin nicht entfernbar machen, Mindestzahl (zwei) empfehlen, Obergrenze warnen.
10. **Stille Verzögerungen.** Google nennt bis 24 h und 48 h Ablauf. Das nicht zu sagen führt zu Supportfragen.
11. **Wizard für Häufiges.** NN/g: für seltene Vorgänge gut, für häufige nervig. Ein Schnellweg (Vorlage oder Kopieren) ist Pflicht.
12. **Passwort im Klartext weitergeben lassen ohne Zwang zum Wechsel.** Besser: Einladungslink oder erzwungener Wechsel.
13. **Berechtigungsänderung ohne Vorschau und Rückgängig.** Besonders beim Entfernen und bei „Löschen“. Bestätigung nennt die Folge in Worten.
14. **Technische Begriffe aus dem Backend im UI** (Nextcloud: Anzeigename gegen ID, nicht änderbarer Kontoname). Bezeichner nie dem Laien zeigen.
15. **Gesperrte Schalter ohne Begründung.** Sieht aus wie ein Fehler.
16. **Einmal vergeben, nie wieder geprüft.** Ohne jährliche Überprüfung sammeln Personen Rechte an (Entra-Hinweis zu Teamwechseln).

## Offene Punkte
- GitHub „Vorschau des Zugriffs“ nicht belegt. Base-permissions-Seite war 404.
- Asana-Hauptseite und Jira-Cloud-Rollenseite nicht lesbar, nur über Suchtreffer.
- Slack-Kanalzugriff und Teams wurden nur am Rand behandelt.
- NN/g hat keine eigene Berechtigungs-UX-Quelle. Das Muster „Zugriffsprüfung in Alltagssprache“ ist keine belegte Branchenpraxis, sondern ein Vorschlag.
- Material 3 hat keine belegte offizielle Stepper-Seite. Für Assistenten (Schritte, Zurück, Abbruch) gelten die NN/g-Hinweise und andere Designsysteme (Visa: Abbruch ohne Verlust https://design.visa.com/patterns/wizard/usage/, GitLab: Bestätigung beim Verlassen https://design.gitlab.com/components/stepper, Red Hat: 3 bis 5 Schritte https://ux.redhat.com/elements/progress-stepper/guidelines/) **[Suche]**.
