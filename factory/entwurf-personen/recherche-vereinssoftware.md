# Recherche: Mitglieder, Abteilungen, Funktionen und Rechte in Vereinssoftware

Stand: 2026-12-09. Nur lesend recherchiert. Alles ist in eigenen Worten wiedergegeben.

**Belegstärke:**
- Gut belegt: easyVerein, verein360, DLRG Manager, SportMember, CiviCRM, Nextcloud, Baserow, Odoo (allgemein), Discourse (nur teilweise).
- Nur aus Suchergebnis-Zusammenfassungen: Planning Center, Campai, ClubDesk, Vereinsflieger.
- Nicht gefunden: NaMi (DPSG) und DOSB-Umfeld. Als Ersatz dienen DLRG Manager und DFBnet-Handbücher, die nur in der Trefferliste standen.
- Nicht lesbar: Forgejo-Doku (404). Die Aussagen dazu sind Allgemeinwissen und nicht belegt.

## 1. Begriffe: Funktion vs. Rolle vs. Gruppe vs. Recht

| Produkt | Begriffe | Trennung Funktion / Recht |
|---|---|---|
| easyVerein | **Mitgliedsgruppen** (Beitrag, Zweck, Rechte im Mitgliederbereich/App, Filter). **Administratorgruppen** (Verwaltungsrechte je Modul). Außerdem Adress-, Inventar-, Kalender- und Aufgabengruppen. | Klar getrennt: Mitgliedsgruppe steuert, was *Mitglieder* sehen. Admingruppe steuert, was *Verwalter* dürfen. Eine "Funktion" (Kassenwart) gibt es als Begriff nicht. Man baut sie aus einer Admingruppe, z. B. Finanzmodul lesen+schreiben. |
| verein360 | **Funktionen** mit Standardnamen (Vorsitz, Kassenwart, Abteilungsleiter, Trainer ...). Berechtigungen nach **Ebenen** Verein / Abteilung / Team. | Funktion *ist* das Rechtepaket: wer die Funktion hat, bekommt die Rechte der Ebene. Keine separate Rechtevergabe. |
| SportMember | Vereinsstab ("Club staff") mit vordefinierten Rollen Webmaster, Treasurer sowie Vereinsadministratoren. Eigene Rollen mit gewählten Rechten möglich. | Rolle = Funktion = Rechtebündel. Die Rollen sind für alle Trainer und Mitglieder als Ämter sichtbar. |
| DLRG Manager (Verband) | **Berechtigungsgruppen** (Sichtbarkeit/Änderung von Kontakten) und **Workflow-Rollen** (Zugriff auf Abläufe). Nutzerprofil = Gliederung + Zugangsdaten + Berechtigungen + Workflow-Rollen. | Hierarchie spiegelt den Verband: Ortsgruppe sieht nur eigene Daten, Bezirk nur seine Ortsgruppen. Finanzdaten nur auf Ortsgruppenebene. Vier-Augen-Prinzip: Bankkonten anlegen/ändern ist bewusst von der Beitragsverwaltung getrennt. |
| Campai (nur Werbetext) | **Tags** für Abteilungen/Rollen. Hierarchien mit Rollen und Rechten. App-Räume mit Berechtigungen, synchron mit Gruppen/Abteilungen. | Details zur Rechteverwaltung nicht verifiziert. |
| ClubDesk (nur Werbetext/Bewertungen) | Gruppen, Teams, Rollen, Funktionen in der Mitgliederverwaltung. Rechte werden gruppenweise vergeben. | Nach einer Bewertung sind Rechte nicht auf Feld- oder Reiterebene einstellbar. |
| Vereinsflieger (nur Drittquelle) | Rollen wie Vorstand und Kassenwart mit Rechten (Flugbuch, Arbeitsstunden), daneben Funktionen wie Flugleiter/Technikwart. | Unklar, Quelle von 2023. |
| Planning Center (laut Suche) | Pro Produkt feste Stufen: Manager > Editor > Viewer, dazu "Selective access" (nur freigegebene Listen/Formulare/Workflows). Höhere Stufen erben die niedrigeren. | Rechte werden *pro Produkt* gesetzt. Es gibt keine Vereinsfunktion, nur Zugriffsstufen. |
| CiviCRM | CMS-Berechtigungen (grob, für alle Datensätze eines Typs) plus **ACL-Rollen** (fein). Nutzer kommen in eine Kontaktgruppe, die Gruppe wird der ACL-Rolle zugeordnet. Eine ACL besteht aus Rolle + Operation + Ziel (Gruppe, Profil, Eventsatz). | Funktionen/Ämter sind *Beziehungen* oder Gruppen, Rechte sind ACLs. Die Doku warnt vor verwirrenden Wechselwirkungen (siehe 4). |
| Odoo | **Rolle** (z. B. Administrator, Light) bestimmt die Zugriffsebene. **Gruppen** sind app-spezifische Rechtebündel. Mitgliedschaft läuft über Produkte mit Start/Ende und Status (Paid, Old, Cancelled ...). | Mitgliedschaft (kaufmännisch) ist von Zugriffsrechten (Benutzergruppen) völlig getrennt. |
| Nextcloud | Gruppen, **Gruppenadmins** (delegiert: Nutzer in ihren Gruppen anlegen/ändern, aber nicht Systemeinstellungen), Super-Admin. | Gruppe = Zugriff auf Ressourcen. Delegation je Gruppe. |
| Baserow | Rollen Admin, Builder, Editor, Commenter, Viewer, setzbar auf Workspace, Datenbank oder Tabelle. Die engere Ebene gewinnt. Teams: höchste Stufe gewinnt, individuelle Zuweisung überschreibt das Team. Rollenbasierte Rechte nur im kostenpflichtigen Tarif. | Reines Rechtemodell, kein Fachbegriff "Funktion". |
| Discourse | Trust Levels (automatisch) + Gruppen + Kategorie-Moderatoren (Gruppe mit Moderationsrechten für bestimmte Kategorien). Community rät: Trust Levels behalten, Gruppen für Feinsteuerung obendrauf. | Gruppe als Träger der Rechte, "Kategorie" als Geltungsbereich. |
| Forgejo (nicht belegt) | Organisation mit Teams. Das Team trägt die Rechte, Personen werden Teams zugeordnet. | Nur Allgemeinwissen, nicht aus Quelle gelesen. |

**Befund:** Es gibt zwei Schulen.
- **Funktion = Rechtepaket** (verein360, SportMember, Verbände): für Laien verständlich, aber starr.
- **Rechte getrennt von Vereinsstruktur** (easyVerein, CiviCRM, Odoo, Baserow): flexibel, aber erklärungsbedürftig.

Fast alle Produkte mit Abteilungen bilden **Geltungsbereich** (Verein / Abteilung / Team) und **Befugnis** (lesen / schreiben, je Modul) als zwei Achsen ab.

## 2. Mitglied mit Zugang anlegen und Rechte zuweisen

**easyVerein** (Hilfe 1.2 "Administratoren bestimmen", 2.7 Gruppen):
1. Die Person wird zuerst als Mitglied erfasst. Sie braucht eine echte primäre E-Mail-Adresse. Ob sie rechtlich Vereinsmitglied ist, spielt keine Rolle.
2. Im Mitgliederprofil wird über "Zum Administrator machen" bzw. unter "Berechtigungen" der Admin-Zugang aktiviert.
3. Danach wird entweder "alle Rechte" oder eine Admingruppe gewählt.
4. Zugangsdaten werden selbst gesetzt oder per E-Mail-Einladung verschickt, die Person setzt ihr Passwort selbst.
5. Die Zahl der Admin-Zugänge ist lizenzabhängig. Es gibt "Admin light" für Gruppen mit höchstens 2 bis 3 Modulen.
6. Es gibt keinen Assistenten, sondern Profil-Schalter. Fertige Admin-Vorlagen werden in der Doku nicht beschrieben.
7. Mitgliedsgruppen werden im Profil, per CSV (Gruppenkürzel) oder in der Gruppenverwaltung zugewiesen. Es gibt automatischen Gruppenwechsel nach Alter.
8. Abteilungen: easyVerein löst sie über eine **Mehrspartenlösung** (eigene Instanz je Abteilung unter einem Hauptaccount). Abteilungsadmins werden nur in ihrer Instanz angelegt. Das unterstützt laut Hilfe die Datensparsamkeit. Mitgliederdaten werden vom Hauptverein synchronisiert. Kontakt-, Mitgliedschafts- und Bankdaten sind in den Abteilungen standardmäßig gesperrt.

**verein360:** Standardfunktionen sind vorgegeben. Die Rechte folgen aus Funktion und Ebene. Vorlagen sind damit Teil des Produkts (siehe unten).

**SportMember:** Beim Anlegen des Vereins entsteht automatisch ein Vereinsstab mit Administratoren sowie den festen Rollen Webmaster und Treasurer. Eigene Rollen und Zuweisungen sind nur am PC möglich (siehe 4).

**DLRG Manager:** Zugänge werden **nur auf Antrag** der Gliederungsvorsitzenden (oder Stellvertretung) angelegt oder geändert. Das ist ein Formular-/Freigabeprozess mit Vier-Augen-Prinzip.

**Nextcloud:** Admin legt Konto an, wählt Gruppen, und der Nutzer bekommt eine Aktivierungsmail zum Passwortsetzen (E-Mail statt Passwort ausreichend).

**Vorlagen/Standardrollen in der Praxis**
- Belegt: verein360 (Vorsitz, 2. Vorsitz, Kassenwart, Geschäftsführer, Mitarbeiter Mitgliederverwaltung, Abteilungsleitung, Stellvertretung, Beisitzer, Jugendsprecher/Jugendwart, Kassier, Teammanager, Trainer, Co-Trainer, Betreuer).
- Belegt: SportMember (Webmaster, Treasurer, Administrator).
- Belegt: DLRG (Beitragsverwaltung, Buchhaltung, Buchhaltung alle Konten, Verwaltung Ortsgruppe, Datenimport).
- Nicht belegt: fertige Vorlagen bei easyVerein.

## 3. Wie wird Anwendern erklärt, was jemand darf?

- **easyVerein:** Pro Modul drei Stufen (keine Rechte = Modul unsichtbar, lesen, lesen+schreiben). Bei Mitgliedsgruppen "Standard / Erlauben / Verbieten". Regel: Bei Konflikt zwischen Gruppen gewinnt die Erlaubnis. Das ist eine Textregel, keine Vorschau.
- **verein360:** Die **Matrix** im Leitfaden zeigt Funktion x Bereich mit Lesen/Bearbeiten. Eine In-App-Vorschau wurde nicht belegt.
- **DLRG:** Jede Berechtigungsgruppe hat eine Liste "Beinhaltet" plus ein Feld "Zu beantragen für: Nutzer, die für X verantwortlich sind" – also **Rechte in Aufgabensprache** ("wer braucht das?") statt in Technikbegriffen. Zusätzlich steht dort ein Hinweis, wenn Rechte bewusst getrennt sind (Vier-Augen-Prinzip).
- **Planning Center:** Tabellen je Stufe, außerdem Ansicht "Personen nach Berechtigung" (view people by permissions). Das ist eine Gegenrichtung: von der Stufe zu den Personen.
- **CiviCRM:** Technische Doku mit Ablaufschritten (Rolle, Gruppe, ACL). Eher für Admins.
- **Baserow:** Rollenhierarchie mit Erklärseite.
- **Lücke:** Keine der geprüften Quellen bot eine echte "Was sieht Person X?"-Vorschau (View-as). Das ist eine Chance.

## 4. Typische Beschwerden und Stolpersteine

Belegt, aber dünn, weil Bewertungsportale kaum über Rechte schreiben (OMR-Bewertungen, Vergleichsportale):
- ClubDesk: Rechte nicht auf Feld-/Reiterebene einstellbar, vertrauliche Daten nicht in separatem Bereich. Zugleich wird die Vergabe nach Gruppen als einfach gelobt. (OMR-Review, siehe Quellen)
- WISO MeinVerein: Positiv: mehrere Vorstandsmitglieder pflegen Daten gemeinsam. Eine knappe Kritik ("Umsetzung frustrierend") nennt keine Ursache.

Aus Dokumentationen als Stolpersteine erkennbar (keine Nutzerbeschwerden, sondern Warnungen der Hersteller):
- **CiviCRM:** Grobe CMS-Rechte können feine ACLs aushebeln (z. B. muss "Register for events" ausgeschaltet sein, damit Event-ACLs greifen). Gebündelte Rechte ("Profile listings and forms") sind unübersichtlich. Man kann sich selbst aussperren (mindestens eine Rolle muss Zugriffskontrolle verwalten dürfen).
- **easyVerein:** "Erlaubnis schlägt Verbot" bei mehreren Gruppen ist unintuitiv. Adminzahl durch Lizenz begrenzt. Die Admin-Person muss erst als Mitglied existieren (auch wenn sie keins ist). Abteilungen als getrennte Instanzen = zwei Logins, getrennte Module.
- **Baserow/Planning Center:** Mehrere Ebenen (Workspace / DB / Tabelle, Team / Einzel) erzeugen Vorrangregeln, die Laien schwer nachvollziehen.
- **SportMember:** Rollenverwaltung nur am PC, feste Rollen nicht änderbar.
- **Lizenz-/Paketgrenzen:** Rechte-Features hängen oft am Tarif (easyVerein Pakete, Baserow Advanced). Das ist ein Ärgernis, das hier nur aus Doku-Hinweisen folgt.
- Für echte Forenbeschwerden (Reddit, Vereinsforen) gab die Suche nichts Belastbares her. Das ist eine offene Recherchelücke.

## 5. DSGVO- und Vereinspraxis

- **Verantwortung:** Der Vorstand (§ 26 BGB) legt Zuständigkeiten für den Datenschutz fest (Sachsen-Anhalt LfD FAQ).
- **Zugriff nach Aufgabe** (dr-datenschutz.de): Vorstand und Personen in der Mitgliederverwaltung brauchen Zugriff auf die Mitgliederdatenbank. Trainer, Riegenführer und Abteilungsleiter kontaktieren die Mitglieder *ihrer* Gruppe/Abteilung. Einfache Mitglieder erhalten grundsätzlich keine Adressen anderer Mitglieder. Ausnahmen gibt es in Streitfällen nach Interessenabwägung (Gerichtsurteile, z. B. für Einberufung einer Mitgliederversammlung). Rechtsgrundlage Mitgliederverwaltung: Art. 6 Abs. 1 lit. b DSGVO, Herausgabe an Mitglieder: lit. f.
- **Datensparsamkeit/Zweckbindung** (Art. 5 Abs. 1 lit. b, c; bayerisches LDA lt. Suchergebnis): Nur für den Zweck nötige Daten, Mitgliederdaten nur für Mitgliederverwaltung.
- **TOM-Beispiel:** Ein Praxisbeispiel (vibss) nennt Passwortschutz, Schulungen, klare Zugriffsregeln, teils nur der geschäftsführende Vorstand mit Zugriff auf die Mitgliederliste.
- **Produktpraxis:** DLRG trennt Finanzdaten der Mitglieder nach Ebene und trennt Bankkontenpflege von Beitragsverwaltung (Vier-Augen). easyVerein sperrt Kontakt-/Bankdaten in Abteilungs-Instanzen standardmäßig. verein360: Abteilungsleiter sehen Mitgliederlisten nur im Rahmen ihrer eigenen Abteilung (lt. Matrix-Auszug, nur teilweise lesbar).
- **Nicht gefunden:** Ein offizielles Muster-Berechtigungskonzept mit Rollen und Löschfristen. Bayerisches LDA und LfDI Bremen bieten Muster, die ich nicht lesen konnte. Rechtliche Details sind keine Rechtsberatung.

## Übertragbare Muster

1. **Zwei Achsen statt einer Liste:** Geltungsbereich (Verein / Abteilung / Team) x Befugnis (nichts / lesen / schreiben je Bereich). Das entspricht verein360, easyVerein-Module und DLRG-Hierarchie.
2. **Funktion als Paket:** Der Mensch wählt "Kassenwart von Abteilung Fußball", das System leitet daraus Rechte ab. Rechte lassen sich bei Bedarf einzeln anpassen ("Ausnahme") und das wird sichtbar markiert.
3. **Vorlagen mit Standardnamen** (verein360, SportMember). Mitgliederverwaltung ohne Finanzrechte, Finanzrechte ohne Mitgliederbearbeitung (DLRG-Trennung).
4. **Rechte in Aufgabensprache** wie bei DLRG ("zu beantragen für: wer ...") mit "Beinhaltet"-Liste, statt technischer Begriffe.
5. **Mitglied zuerst, Zugang optional:** Person wird als Mitglied/Kontakt erfasst, Login ist ein zusätzlicher Schalter mit E-Mail-Einladung (easyVerein, Nextcloud). Passwort setzt immer die Person selbst.
6. **Delegation je Gruppe:** Abteilungsleitung darf in ihrer Abteilung Leute einladen/ändern, aber nicht Systemeinstellungen (Nextcloud Gruppenadmins).
7. **Einfache Vorrangregel:** höchstens eine, und sichtbar (Baserow: engere Ebene gewinnt; easyVerein: Erlaubnis gewinnt). Besser: Rechte nur *addieren*, nie verbieten, damit Vorrangfragen entfallen.
8. **Vorschau "Was sieht Max?"** (Lücke bei fast allen; Planning Center bietet die Gegenrichtung "Personen nach Stufe"). Mit Beispielansicht oder Aufzählung in Alltagssätzen.
9. **Sicherheitsnetze:** nie den letzten Admin aussperren (CiviCRM), Vier-Augen-Prinzip für kritische Kombinationen (DLRG), Hinweis bei Rechten mit Finanz-/Bankdaten.
10. **Anträge nachvollziehbar:** Vergabe protokollieren, optional Freigabe durch Vorsitz (DLRG-Antragsprozess).
11. **Ämter sichtbar, Rechte unsichtbar:** Alle dürfen sehen, wer Kassenwart ist (SportMember), aber nicht, was dieser technisch darf.
12. **Automatische Wechsel** (easyVerein Altersgruppen) und Ablaufdatum für Funktionen (Amtszeit) sparen manuelle Pflege. Letzteres ist eine Ableitung und nicht belegt.

## Standardrollen im Verein (Vorschlag)

Abgeleitet aus verein360/SportMember/DLRG und den DSGVO-Hinweisen. Das ist ein Vorschlag, keine Rechtsberatung. Die Spalte "Geltungsbereich" gilt ganzer Verein (V), eigene Abteilung (A), eigenes Team (T).

| Funktion | Bereich | Mitgliederdaten | Finanzen | Sonstiges |
|---|---|---|---|---|
| Vorsitz / Stellv. (Vorstand) | V | lesen, bearbeiten | lesen | Struktur, Funktionen und Zugänge verwalten, Mitgliederliste |
| Kassenwart | V | nur nötige Felder (Name, Beitrag, Bankdaten), kein volles Profil | lesen+schreiben | Beitragseinzug; Bankkonten nach Vier-Augen-Prinzip |
| Schriftführer / Mitgliederverwaltung | V | lesen+schreiben | keine | Ein-/Austritte, Import/Export, Statistik |
| Webmaster / Öffentlichkeitsarbeit | V | keine | keine | Website, Termine, Aushänge |
| Abteilungsleiter (+ Stellvertretung) | A | eigene Abteilung lesen (+ begrenzt bearbeiten) | eigene Abteilungskasse lesen | Teams, Termine, Funktionäre der Abteilung |
| Abteilungskassier | A | minimal | Abteilungsfinanzen lesen+schreiben | – |
| Jugendwart / Beisitzer | A | lesen eigene Gruppe | keine | Termine, Kommunikation |
| Teammanager | T | eigenes Team lesen | keine | Termine, Teamverteiler |
| Trainer / Co-Trainer / Betreuer | T | Kontakt der eigenen Gruppe (Name, Erreichbarkeit, Gesundheits-/Notfallhinweis nur falls nötig) | keine | Anwesenheit, Termine, Nachrichten an die Gruppe |
| Mitglied | – | nur eigene Daten | eigene Beiträge | Termine, eigene Gruppen, Vereinsinfos |
| Datenschutzbeauftragte/r bzw. Datenschutz-Ansprechperson | V | Verzeichnis- und Protokolleinsicht, kein Standardzugriff auf Inhalte | keine | Auskunft/Löschung anstoßen |
| System-Admin (technisch) | V | Zugriff auf Konfiguration, nicht standardmäßig auf Inhalte | – | Zugänge, Backup; getrennt von Vorstand |

## Quellen

- easyVerein: [Mitglieds- und Administratorgruppen](https://hilfe.easyverein.com/en/articles/408834), [Administratoren bestimmen](https://hilfe.easyverein.com/en/articles/375554), [Gruppen (Admin-Funktion)](https://hilfe.easyverein.com/en/articles/982850), [Mehrspartenlösung](https://hilfe.easyverein.com/en/articles/757698), [Mitgliederzugriff](https://hilfe.easyverein.com/en/articles/1343618)
- verein360: [Leitfaden Rollen und Rechte (PDF, 02/2024)](https://verein360.de/wp-content/uploads/2024/02/LF-verein360-manager-Rollen-und-Rechte-02-2024.pdf) (Matrix nur teilweise lesbar)
- DLRG Manager: [Berechtigungsgruppen v7.0](https://wu.dlrg.de/fileadmin/groups/14000000/Mitgliederverwaltung/DLRG_Manager_Definition_von_Berechtigungsgruppen_Version_7.0_Maerz_2024.pdf)
- SportMember: [Vereinsstab](https://sportmember.de/en/faq/club/club-overview/what-is-a-club-staff)
- CiviCRM: [Permissions and access control](https://docs.civicrm.org/user/en/stable/initial-set-up/permissions-and-access-control/)
- Nextcloud: [Benutzerverwaltung](https://docs.nextcloud.com/server/latest/admin_manual/configuration_user/user_configuration.html)
- Baserow: [Role levels](https://baserow.io/user-docs/set-permission-level), [Permissions overview](https://baserow.io/user-docs/permissions-overview), [Teams-Rollen](https://baserow.io/user-docs/assign-roles-to-teams-at-workspace-level)
- Odoo: [Access rights](https://www.odoo.com/documentation/latest/applications/general/users/access_rights.html), [Members](https://www.odoo.com/documentation/16.0/applications/sales/members.html)
- Discourse: [Roles und Berechtigungen](https://meta.discourse.org/t/understanding-user-statuses-roles-and-permissions/35171), [Trust-Level-Referenz](https://meta.discourse.org/t/trust-level-permissions-reference/224824)
- Planning Center: [Permissions in People](https://help.planningcenter.com/en/permissions-in-people.html) (nur über Suchergebnis, Seite selbst nicht gelesen)
- Campai/ClubDesk (Werbetexte, Drittseiten): [trusted.de Campai](https://trusted.de/campai), [OMR ClubDesk](https://omr.com/de/reviews/product/clubdesk/all/2), [OMR WISO MeinVerein](https://omr.com/en/reviews/product/wiso-meinverein-web/all)
- Vereinsflieger (Drittquelle, 2023): Handbuch-PDF „01_vereinsflieger2023-04D.pdf“ als Anhang im öffentlichen Mailinglisten-Archiv der Akaflieg Darmstadt (Link entfernt, weil die Adresse die E-Mail-Adresse der Liste enthält)
- DSGVO/Verein: [dr-datenschutz.de Mitgliederlisten](https://www.dr-datenschutz.de/konflikt-im-verein-datenschutz-der-mitgliederlisten/), [LfD Sachsen-Anhalt FAQ](https://datenschutz.sachsen-anhalt.de/fileadmin/Bibliothek/Landesaemter/LfD/Informationen/Internationales/Datenschutz-Grundverordnung/FAQs_zum_Datenschutz_in_Vereinen.pdf), [LDA Bayern Info](https://www.lda.bayern.de/media/info_bw_verein.pdf) (nicht lesbar, nur über Suchergebnis), [vibss Pflichten der Vereine](https://www.vibss.de/vereinsmanagement/recht/datenschutz-internet/datenschutz/pflichten-der-vereine?type=123)
- Nicht verifiziert/nicht gefunden: NaMi (DPSG), DOSB-Verbandssoftware, DFBnet-Rechte (nur Handbuch-Titel in Trefferliste, z. B. [DFBnet Vereinsadministration](https://www.shfv-kiel.de/wp-content/uploads/2023/06/DFBnet_Anleitung_Vereinsadministration.pdf)), Forgejo-Teams.
