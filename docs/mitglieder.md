# Mitglieder

Der Kern führt das Mitgliederverzeichnis des Vereins. Er speichert nur, was jeder Verein braucht. Rollen, Anmeldung, CLI und Oberfläche bauen später darauf auf. Zu welchen [Abteilungen](abteilungen.md) ein Mitglied gehört, steht auf seiner Seite im Abschnitt „Abteilungen“; die Mitgliederliste filtert nach Abteilung (`?abteilung=<id>`, `&unter=0` ohne Unterabteilungen) oder nach [Gruppe](rollen.md#gruppen) (`?group=<id>`, nur mit `core.groups.read`; wer eines wählt, verliert das andere), und „Mitglied anlegen“ trägt auf Wunsch gleich eine Abteilung ab dem Eintrittsdatum ein (ein zweiter Aufruf `POST /api/v1/members/{id}/departments` nach dem Anlegen; scheitert nur er, öffnet sich die Seite des neuen Mitglieds mit einem Hinweis).

> **Nur mit Anmeldung:** Die Mitglieder-API beantwortet jede Anfrage ohne gültige Sitzung mit `401 Unauthorized` und ohne das nötige Recht mit `403 Forbidden`, auch wenn der Kern im Netz erreichbar ist (Security by Default). Wie das erste Konto entsteht, steht unter [Konfiguration – Erste Einrichtung](konfiguration.md#erste-einrichtung); es erhält dabei die Rolle `admin`. Welche Rolle welche Rechte hat, steht unter [Rollen und Rechte](rollen.md).

## Felder und Zweck

| Feld | Inhalt | Zweck |
|------|--------|-------|
| `id` | zufällige UUID (Version 4) | eindeutiger, nicht erratbarer Schlüssel; später das pseudonyme Kennzeichen (`subject`), unter dem Module ein Mitglied kennen |
| `given_name` | Vorname | die Person erkennen (Mitgliederliste, Versammlung) |
| `family_name` | Nachname | die Person erkennen, Liste sortieren |
| `joined_on` | Eintrittsdatum `JJJJ-MM-TT` | Nachweis der Mitgliedschaft (Stimmrecht, Beitragspflicht, Fristen) |
| `left_on` | Austrittsdatum `JJJJ-MM-TT` oder leer | Nachweis der Mitgliedschaft, Beginn der Löschfrist |

Dazu kommen intern Anlage- und Änderungszeitpunkt (UTC) für Betrieb und Support.

**Import und Export:** Eine bestehende Mitgliederliste lässt sich als CSV-Datei übernehmen (Verwaltung → Import, Recht `core.members.write`, siehe [Import](import.md)): mit Zuordnung der Spalten, Vorschau aller Fehler und Duplikate und ganz oder gar nicht. Bereits vorhandene Mitglieder (gleicher Vorname, Nachname und Eintritt) werden übersprungen, Personen mit abgelaufener Löschfrist abgewiesen; jedes importierte Mitglied steht mit `member.create` und `source=import` im Prüfprotokoll. Eine korrigierte Export-Datei ändert die Mitglieder, die sie an ihrer ID erkennt (`member.update` und `member.leave` mit `source=import`, siehe [Aktualisieren](import.md#vorhandene-mitglieder-aktualisieren)). Herunterladen lässt sich die Liste unter Verwaltung → Export ([Export](export.md)).

**Auskunft:** Alle Daten eines Mitglieds aus Kern und Modulen gibt es als ZIP-Datei mit Bericht, für die Person selbst unter *Meine Daten* und für die Administration im Abschnitt *Datenauskunft* der Mitgliedsseite (Recht `core.privacy.manage`, siehe [Auskunft](datenschutz/auskunft.md)).

Mitgliedsnummer, E-Mail, Telefon, Anschrift und Geburtsdatum sind **aus**, bis die Administration sie einschaltet (siehe [Angaben zu Mitgliedern](#angaben-zu-mitgliedern)). Bewusst **nicht** gespeichert: Bankdaten; sie kommen mit dem Beitragsmodul und eigener Begründung und Frist.

Regeln:

- Namen werden vorn und hinten von Leerzeichen befreit und müssen danach 1 bis 100 Zeichen lang sein. Steuerzeichen, Zeilentrenner und Zeichen zur Umkehr der Schreibrichtung sind nicht erlaubt.
- Daten haben die Form `JJJJ-MM-TT` und müssen existieren (kein 30. Februar).
- Der Austritt darf nicht vor dem Eintritt liegen, aber in der Zukunft (Kündigung zum Jahresende).
- **Austritt zurücknehmen:** Ein künftiger Austritt lässt sich bis zum Vortag zurücknehmen (`DELETE …/leave`, etwa wenn sich jemand beim Datum vertan hat oder eine Kündigung zurückzieht); `left_on` ist danach leer. Ab dem Austrittstag ist der Austritt wirksam und bleibt (`409 member_left`): Das Konto ist dann endgültig gesperrt, ein Zurücknehmen ließe ein aktives Mitglied mit gesperrtem Konto zurück. Ein falsches Datum in der Vergangenheit lässt sich weiter ändern (`POST …/leave`). In der Oberfläche steht dafür „Austritt zurücknehmen“ im Abschnitt „Austritt“ eines aktiven Mitglieds; die Rückfrage („Abbrechen“ hat den Fokus) nennt das Datum und die Folge, das Konto aber nur, wenn das Mitglied eines hat und die Person Konten sehen darf (`core.accounts.read`).
- **Status** wird nicht gespeichert, sondern berechnet: `active`, solange kein Austritt eingetragen ist oder der Austritt nach heute liegt; ab dem Austrittstag `left`. „Heute“ richtet sich nach der Zeitzone des Servers.

## Angaben zu Mitgliedern

Unter *Verwaltung → Verein → Angaben zu Mitgliedern* schaltet die Administration (`core.club.write`) einzeln ein, was der Verein zusätzlich braucht. Ab Werk ist **jedes Feld aus** (Privacy by Default, Migration 0045); was aus ist, zeigt der Kern nirgends und speichert es nicht. Jedes Feld ist optional; leer heißt `null`.

| Feld | Regel | Zweck |
|------|-------|-------|
| `member_number` | 1–20 Zeichen aus Buchstaben, Ziffern, `-`, `.`, `/`; eindeutig ohne Unterschied von Groß- und Kleinschreibung (`a-1` = `A-1`) | das Mitglied in Listen, auf Papier und in Schreiben eindeutig finden |
| `email` | höchstens 254 Zeichen, genau ein `@` mit etwas davor und danach, keine Leer- oder Steuerzeichen; die Domain wird klein gespeichert | Einladungen (z. B. zur Mitgliederversammlung, auch der Einladungslink zum eigenen Konto, siehe [E-Mail](e-mail.md#einladungen)) und Mitteilungen |
| `phone` | höchstens 30 Zeichen aus Ziffern, Leerzeichen und `+-/()`, mindestens eine Ziffer | bei kurzfristigen Änderungen erreichen |
| `street`, `city` | wie Namen: 1–100 Zeichen, mindestens ein Buchstabe, keine Steuer- oder unsichtbaren Zeichen | Briefe |
| `postal_code` | höchstens 10 Zeichen aus Buchstaben, Ziffern, Leerzeichen und `-` | Briefe |
| `country` | ISO 3166-1 alpha-2, groß gespeichert (`de` wird `DE`); die Oberfläche bietet eine Auswahl | Briefe ins Ausland |
| `birth_date` | `JJJJ-MM-TT`, nicht in der Zukunft, nicht nach `joined_on` (`after_joined`); nur mit dem Recht `core.members.birthdate` | Jugend- und Altersgruppen, Ehrungen |

**Rechte:** Kontakt- und Anschriftsfelder lesen alle mit `core.members.read`, schreiben alle mit `core.members.write`. Das **Geburtsdatum** braucht zusätzlich `core.members.birthdate` ([Rollen](rollen.md)): ohne das Recht fehlt `birth_date` in jeder Antwort, auch in der Liste; ein `POST` oder `PATCH` mit `birth_date` gibt `403 forbidden` mit `rights`. Ebenso ein `PATCH`, das `joined_on` früher setzt als bisher, solange das Geburtsdatum eingeschaltet ist – gleich, ob und welches Geburtsdatum gespeichert ist. Sonst ließe sich das Datum über `after_joined` Tag für Tag erfragen. Ein späterer Eintritt bleibt ohne das Recht möglich, er kann die Regel nie verletzen. Beim Anlegen gibt es noch kein Geburtsdatum, das sich verraten könnte. Name, Anschrift und Geburtsdatum zusammen sind der klassische Datensatz für Identitätsmissbrauch, und das Alter verrät mehr als nötig: Übungsleitung oder Kasse brauchen Kontaktdaten, kein Geburtsdatum.

**Ausschalten löscht:** Wer ein Feld ausschaltet, leert es in derselben Transaktion bei **allen** Mitgliedern (SQLite `secure_delete`, danach ein WAL-Checkpoint wie beim Löschen). Das braucht eine frisch bestätigte Sitzung (`403 reauth_required`); `PUT …/fields` mit `"dry_run": true` nennt vorher die Zahl der betroffenen Mitglieder (`affected`). Einschalten braucht keine Bestätigung. Eintrag im Prüfprotokoll: `member.fields_set` mit Ziel `club/member_fields` und den Details `enabled`, `disabled` (Feldnamen) und `erased` (Zahl der Mitglieder) – nie Werte.

**Frist:** wie das Mitglied ([Löschfrist](#löschfrist)); Backups enthalten die Werte bis zu 14 Tage länger. Im [Verarbeitungsverzeichnis](datenschutz/verzeichnis.md) steht je eingeschaltetem Feld bzw. Feldgruppe (Mitgliedsnummer, E-Mail, Telefon, Anschrift, Geburtsdatum) eine eigene Verarbeitung, siehe [Angaben zu Mitgliedern im Datenschutz](datenschutz/mitglieder-angaben.md). Die [Auskunft](datenschutz/auskunft.md) enthält gesetzte Felder in `core/person.json` und nennt ihre Verarbeitungen im Bericht.

**Module** bekommen keines der Felder; das [Mitgliederverzeichnis](datenschutz/mitgliederverzeichnis.md) bleibt bei Kennung und Anzeigename. Import, Export, Spaltenwahl, Suche und Filter in der Liste kommen in Teil 2.

**Hinweis auf der Mitgliederliste:** Wer `core.club.write` hat, sieht über der Liste „Welche Angaben braucht euer Verein?“ mit **Einrichten** (zur Einstellungsseite), **Später** (bis zur nächsten Anmeldung ausgeblendet; der Kern merkt sich `later`, der Browser-Tab, dass es verschoben ist) und **Jetzt nicht** (`dismissed`, dauerhaft). Speichern der Felder setzt ihn auf `done`, außer er war `dismissed`.

## Löschfrist

Nach dem Austritt löscht der Kern ein Mitglied **nach Ablauf von `member_retention_years` vollen Kalenderjahren nach dem Austrittsjahr**, Standard **3**, einstellbar von 0 bis 10 ([Konfiguration](konfiguration.md)).

Gelöscht wird, wenn gilt: Jahr des Austritts + Frist < aktuelles Jahr.

| Austritt | Frist | bleibt bis einschließlich | gelöscht ab |
|----------|-------|---------------------------|-------------|
| 30.06.2023 | 3 | 31.12.2026 | 01.01.2027 |
| 31.12.2023 | 3 | 31.12.2026 | 01.01.2027 |
| 30.06.2026 | 0 | 31.12.2026 | 01.01.2027 |

Die API zeigt bei ausgetretenen Mitgliedern den letzten Aufbewahrungstag als `erase_after`.

**Warum 3 Jahre?** Mit dem Austritt entfällt der Zweck der Mitgliederverwaltung (Art. 5 Abs. 1 lit. b und e DSGVO). Behalten darf der Verein die Daten, solange noch gegenseitige Ansprüche möglich sind, etwa Beitragsrückstände oder der Nachweis, dass jemand Mitglied war. Dafür gilt die regelmäßige Verjährung von 3 Jahren, die am Ende des Jahres beginnt (§§ 195, 199 BGB). Die steuerlichen Aufbewahrungsfristen nach § 147 AO (10 Jahre für Bücher, 8 Jahre für Buchungsbelege) betreffen Buchhaltungsunterlagen, nicht das Mitgliederverzeichnis. Diese Unterlagen führt später das Modul Beiträge getrennt und mit eigener Frist, so wie es die Datenschutzbehörden für getrennte Zwecke empfehlen. Wer die Daten länger braucht, stellt bis zu 10 Jahre ein.

**Wie wird gelöscht?**

- Der Kern prüft beim Start und danach alle 24 Stunden. Abgelaufene Mitglieder werden in einem Schritt gelöscht. Gelöschte Inhalte überschreibt SQLite in der Datenbankdatei (`secure_delete`). In derselben Transaktion reiht der Kern je Mitglied eine Löschung ein (`erasure.start` mit `reason=retention`); ihr Teil `core` leert danach das Write-Ahead-Log (`wal_checkpoint(TRUNCATE)`) und wird wiederholt, bis das vollständig gelingt (siehe [Löschung über Kern und Module](datenschutz/loeschung.md)). Erst dann gilt das Mitglied im Kern als gelöscht. Module mit `core.memberships.read` oder `core.register.read` kennen Mitglieder auch ohne Konto; sie bekommen dieselbe Löschung unter dem Pseudonym des Mitglieds ([Rückweg der Mitgliederdaten](datenschutz/rueckweg-mitglieder.md)). Daten anderer Module gehen mit dem Konto des Mitglieds (siehe unten). Das Löschen ist endgültig.
- Der Kern liest die Frist nur beim Start. Eine geänderte Frist gilt erst nach einem Neustart von `vos-core`, ohne Neustart löschen die Läufe weiter nach der alten Frist. Nach dem Neustart gilt eine kürzere Frist gleich beim ersten Lauf, auch für alle früher Ausgetretenen; auch `erase_after` folgt dann der neuen Frist.
- Das Protokoll nennt nur die Anzahl, nie Namen: `INFO members purge erased=2`.
- **Transport:** Ein [Transport](stand.md#transport-planen) von einer Test-Installation bringt `member_retention_years` als Schritt `config_set` mit, aber nur als Befehl für die Administration (`sudo vos-core config set member_retention_years <jahre>`, dann `sudo systemctl restart vos-core`); der Kern schreibt seine Konfiguration nie selbst. Ist die Frist im Ziel kürzer, markiert der Plan das als Warnung (`retention_shorter`): Nach dem Neustart löscht der Kern sofort alle Mitglieder, deren kürzere Frist abgelaufen ist, endgültig. Darum ist der erste Befehl des Schritts dann `sudo -u vereinos vos-core backup create` (das Kern-Backup; den Schritt `backup` des Plans führt bei `config_set` niemand aus); nur aus diesem Backup kommen sie zurück (innerhalb seiner Frist, siehe unten). Bei der Frist 0 nennt die Warnung alle Ausgetretenen. Der Plan nennt nur den Schlüssel und die beiden Zahlen, keine Mitglieder und keine Anzahl.
- **Konto und Einladung:** Hat das Mitglied ein Konto (siehe [Konten einladen](datenschutz/anmeldung.md)), wird beim Löschen des Mitglieds zuerst die Verknüpfung leer (`member_id`). Mit dem Austritt (ab dem Austrittsdatum) sperrt der Kern das Konto und entzieht ihm alle Rollen (siehe [Konten sperren und löschen](datenschutz/anmeldung.md)); ein wegen Austritts gesperrtes Konto lässt sich nicht entsperren. Weil der Kern dabei als `system/accounts` handelt, prüft er schon beim Eintragen des Austritts (auch beim Ändern des Datums) die Regeln von `RemovePrincipal` wie beim Sperren über die Konten-API: Wer nicht jede Rolle des Kontos selbst entziehen dürfte, bekommt `403 forbidden`, und es wird nichts gespeichert und nichts protokolliert. `core.members.write` allein genügt also nur für Mitglieder ohne Konto, mit einem Konto ohne Rollen oder mit dem eigenen Konto; den Austritt eines Kontos mit `admin` trägt nur die Administration ein. Hat die Administration das Konto gesperrt, macht der Austritt die Sperre endgültig und verwirft die gemerkten Rollen; dafür muss man diese Rollen selbst vergeben dürfen. Die Antwort sagt nicht, ob das Recht fehlt oder das Konto Rollen hat. Geprüft wird gegen die Rollen beim Eintragen; damit am Austrittstag keine später vergebene Rolle ungeprüft endet, erhält das Konto ab dem Eintragen keine neue Rolle mehr, auch nicht beim Entsperren (`400 member_leaving`, siehe [Rollen](rollen.md)). Austritte, die vor dieser Prüfung eingetragen wurden, prüft der Kern nicht nach; wer das klären will, sichtet im Prüfprotokoll die Einträge `member.leave`. Dieselbe Prüfung gilt beim Zurücknehmen eines künftigen Austritts, weil es verhindert, dass die Rollen enden: ohne das Recht dazu `403 forbidden`, ohne zu verraten, ob Rollen bestehen. Das eigene Konto ist wie beim Eintragen ausgenommen (den eigenen Austritt hätte man ohnehin durch ein späteres Datum ersetzen können); das Prüfprotokoll zeigt es. Danach kann das Konto wieder Rollen bekommen. Wird das Mitglied gelöscht, löscht der Kern im selben Lauf auch dieses Konto und lässt die Module die Daten des Kontos löschen (`/vos/erase`, siehe [Löschung über Kern und Module](datenschutz/loeschung.md)). Ist das Konto die letzte wirksame Administration, lässt sich kein Austritt eintragen (`409 last_admin`, auch für die Person selbst und für den Kern), siehe [Immer ein Admin](rollen.md#immer-ein-admin). Nur in Installationen von vor dieser Regel kann das letzte Konto mit `admin` noch zu einem ausgetretenen Mitglied gehören: Es bleibt dann aktiv, bis ein anderes Konto `admin` hat, und die Startseite weist alle mit `core.accounts.read` darauf hin. Wird das Mitglied in dieser Zeit gelöscht, steht das im Prüfprotokoll (`account.member_erased`), und das Konto wird gesperrt und gelöscht, sobald ein zweites Konto `admin` hat. Eine offene Einladung des Mitglieds wird mit gelöscht, ihr Link gilt danach nicht mehr. Schon mit dem Austritt lässt sich eine Einladung nicht mehr annehmen und keine neue erzeugen.
- **Helfer und Gäste:** Ein Mitglied kann Helfer einladen, auch Menschen ohne Mitgliedschaft ([Gäste und Helfer](datenschutz/gaeste.md)). Das Eintragen eines Austritts (auch beim Import) widerruft in derselben Transaktion die offenen Gast-Links des Mitglieds (`guest.link_revoke`, Grund `host_leaving`); ab dem Austrittsdatum enden mit der Sperre des Kontos alle Beziehungen, in denen das Mitglied Gastgeber ist (`helper.remove`, Grund `host_left`, auch ohne Konto im täglichen Lauf). Vor dem Löschen eines Mitglieds – nach Frist wie auf Antrag – beendet der Kern seine Beziehungen als Gastgeber (Grund `host_erased`), bevor die Zeile verschwindet. Ein Gast ohne Gastgeber wird gesperrt und 7 Tage später gelöscht. Haben mehrere Mitglieder denselben Gast als Helfer, sehen die weiteren Gastgeber den Namen des Haupt-Gastgebers und erfahren, welcher Gastgeber einen neuen Anmeldelink erzeugt hat. Gäste sind keine Mitglieder: Sie stehen nie in der Mitgliederliste, und `POST /api/v1/members/self` legt für ein Gastkonto kein Mitglied an.
- **Backups** haben eine eigene, kurze Frist: Standard 14 Tage (`--keep-days`, die 3 neuesten bleiben immer). Bis dahin steht ein gelöschtes Mitglied noch in den verschlüsselten Backups. Nach einer Wiederherstellung müssen Löschungen seit dem Zeitpunkt des Backups erneut ausgeführt werden (siehe [Backup und Wiederherstellung](backup.md) und [Verarbeitungsverzeichnis Backup](datenschutz/backup.md)).

## Prüfprotokoll

Jede Änderung am Mitgliederbestand schreibt genau einen Eintrag ins [Prüfprotokoll](datenschutz/pruefprotokoll.md): wer (pseudonyme Konto-ID), wann, was, an welchem Mitglied (Ziel `member/<id>`). Änderung und Eintrag werden gemeinsam gespeichert. Kann der Kern den Eintrag nicht schreiben, wird auch die Änderung verworfen und die API antwortet `500` (Sicherheit vor Verfügbarkeit). Lesen geht weiter.

| Aktion | Auslöser | Details |
|--------|----------|---------|
| `member.create` | angemeldete Person | keine; beim [Import](import.md) `source` = `import`; mit Geltungsbereich `scope` = `department` |
| `member.update` | angemeldete Person | `fields`: Namen der tatsächlich geänderten Felder, sortiert und kommagetrennt, z. B. `family_name,joined_on`; mit Geltungsbereich `scope` = `department` |
| `member.leave` | angemeldete Person | keine; `replaced=true`, wenn ein schon eingetragenes Austrittsdatum ersetzt wird |
| `member.leave_cancel` | angemeldete Person | keine (auch kein Datum): ein künftiger Austritt wurde zurückgenommen |
| `member.erase` | System (`system/members`) | `reason=retention`: Löschung nach Ablauf der Frist, ein Eintrag je gelöschtem Mitglied |
| `member.erase` | angemeldete Person | `reason=request`: Löschen auf Antrag (siehe unten) |
| `member.erase` | System (`system/erasure`) | `reason=restore`: nach einer Wiederherstellung des Kerns erneut gelöscht ([Backup](backup.md)) |

- **Keine Werte:** Das Protokoll enthält nie Namen oder Daten, auch nicht alte oder neue Werte, nur Feldnamen. Es ist nicht änderbar und wird länger aufbewahrt als manches Mitglied; sonst wäre es eine zweite, nicht berichtigbare Kopie des Verzeichnisses. Nach der Löschung des Mitglieds sind die Einträge praktisch anonym.
- Ein `PATCH`, der keinen Wert ändert (z. B. derselbe Name noch einmal), speichert nichts, protokolliert nichts und lässt den Änderungszeitpunkt unverändert. Ebenso `DELETE …/leave` bei einem Mitglied ohne Austrittsdatum.
- Abgelehnte Anfragen (`400`, `401`, `403`, `404`, `409`) und Lesezugriffe werden nicht protokolliert.
- Die Einträge folgen der Frist des Prüfprotokolls (Standard 1 Jahr), nicht der des Mitglieds.

## Löschen auf Antrag

Verlangt ein Mitglied die Löschung seiner Daten (Art. 17 DSGVO), muss der Verein nicht bis zum Ende der Aufbewahrungsfrist warten. Auf der Seite des Mitglieds gibt es dafür den Abschnitt „Löschen auf Antrag“, nur für Konten mit dem Recht `core.privacy.manage` (wie die [Auskunft](datenschutz/auskunft.md)). Ob das Mitglied aktiv oder ausgetreten ist, spielt keine Rolle.

1. **Rückfrage:** Die Oberfläche fragt `erase-preview` ab und nennt, was gelöscht wird: das Mitglied im Kern, sein Konto (falls es eines hat) und seine Daten in den genannten Modulen: denen, die Mitglieder kennen, auch ohne Konto, und mit Konto allen, die Daten des Kontos haben können. Sie nennt auch, was bleibt: was ein Modul gesetzlich aufbewahren muss (etwa das Bestandsbuch der Imkerei; das Modul meldet nur die Kennungen, sie stehen danach im [Löschprotokoll](datenschutz/loeschung.md#löschprotokoll)) und die Einträge im Prüfprotokoll ohne Namen. Die Löschung ist endgültig. „Abbrechen“ hat den Fokus.
2. **Frische Bestätigung:** Danach verlangt der Kern eine Bestätigung aus den letzten 10 Minuten (Passkey oder Authenticator-App), wie bei Rollen und beim Löschen eines Kontos.
3. **Prüfung:** Hat das Mitglied ein Konto, gelten dieselben Regeln wie beim [Löschen eines Kontos](datenschutz/anmeldung.md): nicht das eigene Konto (`409 self`), keine Rolle, die man nicht selbst entziehen darf (`403 forbidden`; bei einem gesperrten Konto gilt das auch für die gemerkten Rollen, die mit der Löschung endgültig verfallen), nicht das letzte Konto mit `admin` (`409 last_admin`). Ist alles erlaubt, entzieht der Kern dem Konto zuerst alle Rollen.
4. **Löschen:** Eine Transaktion löscht das Konto (`account.delete` mit `reason=request`), die Einwilligung zur digitalen Zustellung und das Mitglied (`member.erase` mit `reason=request`, Auslöser `user/<konto-id>`) und reiht je eine Löschung für Konto und Mitglied ein. Scheitert dabei etwas, bleiben Mitglied und Konto bestehen; nur die Rollen sind dann schon entzogen (Sicherheit vor Verfügbarkeit, wie beim Löschen eines Kontos). Die Module löschen die Daten des Kontos und des Mitglieds danach im Hintergrund ([Löschung über Kern und Module](datenschutz/loeschung.md)).

Nach dem Erfolg geht die Oberfläche zur Mitgliederliste und meldet „Mitglied gelöscht“. Auf der Kommandozeile: `vos members erase <id> --yes`; ohne `--yes` sagt der Befehl, was gelöscht wird, und endet mit Exit 2, ohne etwas zu tun. Verlangt der Kern eine frische Bestätigung, fragt `vos` den Code der Authenticator-App ab.

## API

Alle Pfade unter `/api/v1/members`. Lesen braucht das Recht `core.members.read`, Schreiben `core.members.write`; das Löschen auf Antrag und seine Vorschau brauchen stattdessen `core.privacy.manage` (geprüft vor dem Routing und noch einmal in der Route selbst). Der Kern prüft das Recht vor allem anderen; ohne Anmeldung kommt immer `401`, ohne Recht `403`, ohne Hinweis, ob es eine `id` gibt. Wer `core.members.read` nur mit Geltungsbereich hat, liest Liste und einzelne Mitglieder nur in seinem Bereich, außerhalb antwortet der Kern wie „gibt es nicht“. Mit `core.members.write` nur im Bereich legt man Mitglieder nur mit einer Abteilung im Bereich an und ändert nur Mitglieder, die ausschließlich im Bereich sind und kein Konto haben; alle anderen Schreibaufrufe brauchen das Recht vereinsweit (siehe [Schreiben mit Geltungsbereich](rollen.md#schreiben-mit-geltungsbereich)).

| Aufruf | Recht | Ergebnis |
|--------|-------|----------|
| `GET /api/v1/members?status=active\|left\|all&department=&subtree=1&group=&include=departments&limit=&offset=` | read | Liste; Standard `status=active`, `limit=100` (höchstens 500), sortiert nach Nachname, Vorname, `id`. Mit `department=<id>` nur Mitglieder mit einer heute wirksamen Zugehörigkeit zu dieser Abteilung, mit `subtree=1` auch zu ihren Unterabteilungen (kombinierbar mit `status`; siehe [Abteilungen](abteilungen.md#wirksamkeit)). Mit `group=<id>` nur die Mitglieder der Gruppe heute, genau wie `groups.MembersOf` (kombinierbar mit `status`, nicht mit `department`); braucht zusätzlich `core.groups.read`, sonst `403` mit `rights`. Mit `include=departments` hat jedes Mitglied `departments: [<id>…]`, die Abteilungen seiner heute wirksamen Zugehörigkeiten (eine Abfrage je Seite); wer nur im Bereich liest, bekommt nur Abteilungen im Bereich. Andere Werte von `include` → `400`, `fields.include = invalid` |
| `GET /api/v1/members/{id}` | read | ein Mitglied. Wer `core.members.write` nur im Bereich hat, bekommt zusätzlich `"editable": bool`: wahr, wenn ein `PATCH` erlaubt wäre (Mitglied nur im Bereich und ohne Konto, dieselbe Prüfung wie beim Schreiben), ohne Grund. Vereinsweit und nur lesend fehlt das Feld |
| `POST /api/v1/members` `{"given_name", "family_name", "joined_on", "department_id"?, "fee_type_id"?}` und eingeschaltete [Angaben](#angaben-zu-mitgliedern) | write | `201` mit dem neuen Mitglied, `Location`-Header. Mit `department_id` entsteht in **derselben** Transaktion eine Zugehörigkeit zu dieser [Abteilung](abteilungen.md) ab `joined_on`, mit `fee_type_id` dieser Beitragsart (über dieselbe Dienstfunktion wie `POST /api/v1/members/{id}/departments`, Wächter eingeschlossen). Scheitert sie, gibt es auch kein Mitglied; die Fehlerfelder heißen dann `department_id` bzw. `fee_type_id` wie dort. `fee_type_id` ohne `department_id`: `fields.department_id = required`. Mit Geltungsbereich ist `department_id` Pflicht und muss im Bereich liegen |
| `POST /api/v1/members/self` `{"given_name", "family_name", "joined_on"}` | write | `201` mit dem neuen Mitglied: legt es an wie `POST /api/v1/members` und bindet in derselben Transaktion das **eigene** Konto der Sitzung daran (nie eine Konto-ID aus dem Inhalt). Gedacht für die erste Person nach der Einrichtung, die ein Konto, aber kein Mitglied hat (Schritt „Du im Verein“ des [Einrichtungsassistenten](verein.md#einrichtungsassistent)). Nur mit einer Sitzung im Browser: mit `Authorization`-Header (CLI) `403 session_required`. Hat das Konto schon ein Mitglied, ist es gesperrt oder wurde sein Mitglied gelöscht, `409 account_has_member`, und es bleibt kein Mitglied übrig. Prüfprotokoll: `member.create` und `account.member_link` (Ziel das Konto, Detail `member` = Mitglieds-ID, keine Namen) |
| `PATCH /api/v1/members/{id}` mit einem oder mehreren dieser drei Felder und der eingeschalteten [Angaben](#angaben-zu-mitgliedern) | write | geändertes Mitglied; `null` oder `""` löscht eine Angabe |
| `GET /api/v1/members/next-number` | write | `{"number": "11"}`: größte rein numerische Mitgliedsnummer + 1, ohne Nummern `1`; `""`, wenn die nächste länger als 20 Zeichen wäre. Die Oberfläche trägt ihn bei „Mitglied anlegen“ vor |
| `GET /api/v1/members/fields` | read oder `core.club.write` | `{"fields": ["email", …], "birth_date_allowed": true}`: die eingeschalteten Felder in Formular-Reihenfolge und ob das Konto das Geburtsdatum sehen darf |
| `PUT /api/v1/members/fields` `{"fields": [...], "dry_run"?}` | `core.club.write` | `{"fields", "enabled", "disabled", "affected", "dry_run"}`; schaltet genau diese Felder ein. Ausschalten löscht die Werte und braucht eine frische Bestätigung (`403 reauth_required`), außer mit `dry_run`. Unbekanntes Feld: `400` mit `fields.fields.<n> = invalid` |
| `POST /api/v1/members/fields/enable` `{"fields": [...]}` | `core.club.write` | `{"fields", "enabled"}`; schaltet diese Felder zusätzlich ein und nie eines aus, auch wenn der Aufrufer einen alten Stand kennt. So schaltet der [Import](import.md#rückfragen) Angaben ein |
| `GET`/`PUT /api/v1/members/fields/wizard` `{"state"}` | `core.club.write` | Stand des Hinweises: `open`, `later`, `dismissed`, `done`; nicht im Prüfprotokoll |
| `POST /api/v1/members/{id}/leave` `{"left_on"}` | write | Austritt eingetragen; ein erneuter Aufruf ändert das Datum. Hat das Mitglied ein Konto mit Rollen, die man nicht selbst entziehen darf, `403 forbidden` (siehe [Konto und Einladung](#löschfrist)) |
| `DELETE /api/v1/members/{id}/leave` | write | `200` mit dem Mitglied (`left_on: null`): künftiger Austritt zurückgenommen; ohne Austrittsdatum ändert sich nichts. Ab dem Austrittstag `409 member_left`. Dieselbe Prüfung der Kontorollen wie beim Eintragen (`403 forbidden`); keine frische Bestätigung |
| `GET /api/v1/members/{id}/erase-preview` | privacy | `{"account": true, "modules": ["chat", "imkerei"]}`: ob das Mitglied ein Konto hat und welche Module dann die Löschung bekommen (ohne Konto keine); keine Namen |
| `POST /api/v1/members/{id}/erase` (ohne Inhalt) | privacy | `200 {"erasure": "<id>"}`: Mitglied und Konto sofort gelöscht, Löschungen eingereiht (siehe [Löschen auf Antrag](#löschen-auf-antrag)); braucht eine frische Bestätigung (`403 reauth_required`) |

Ein Mitglied in der Antwort:

```json
{
  "id": "4b1d0c3e-8f0a-4c6e-9d2b-0a7f5e3c1b28",
  "given_name": "Erika",
  "family_name": "Mustermann",
  "joined_on": "2020-01-01",
  "left_on": "2026-12-31",
  "status": "active",
  "erase_after": "2029-12-31"
}
```

`left_on` ist `null`, solange kein Austritt eingetragen ist; `erase_after` fehlt dann. Eingeschaltete [Angaben](#angaben-zu-mitgliedern) stehen mit ihrem Namen daneben (`"email": "erika@example.org"`, ohne Wert `null`); ausgeschaltete fehlen, ebenso `birth_date` ohne `core.members.birthdate`. Bei einer Installation ohne eingeschaltete Angaben sieht die Antwort aus wie vor Migration 0045. Die Liste kommt als `{"members": [...], "limit": 100, "offset": 0}`.

Anfragen mit Inhalt brauchen `Content-Type: application/json`, sind höchstens 16 KiB groß und dürfen nur die genannten Felder enthalten.

### Fehler

Fehlermeldungen wiederholen nie, was eingegeben wurde.

| Status | Antwort | Bedeutung |
|--------|---------|-----------|
| 400 | `{"error":"invalid","fields":{"<feld>":"<code>"}}` | Eingabe ungültig, Codes siehe unten |
| 400 | `{"error":"invalid_body"}` | kein gültiges JSON-Objekt, unbekanntes Feld oder falscher Typ |
| 401 | `{"error":"unauthenticated"}` | nicht angemeldet |
| 403 | `{"error":"forbidden","rights":[…]}` | angemeldet, aber ohne das nötige Recht; `rights` nennt es ([Antwort bei fehlendem Recht](rollen.md#antwort-bei-fehlendem-recht)) |
| 403 | `{"error":"forbidden"}` | beim Austritt und beim Löschen auf Antrag: Das Konto des Mitglieds hat Rollen, die man nicht entziehen darf (ohne `rights`). Beim Anlegen mit Abteilung: die Zugehörigkeit brächte eine Rolle über eine Gruppe, die man nicht vergeben darf. Mit Geltungsbereich bei `PATCH`: das Mitglied hat eine Zugehörigkeit außerhalb des Bereichs oder ein Konto |
| 403 | `{"error":"reauth_required"}` | Löschen auf Antrag: die Sitzung ist nicht frisch bestätigt |
| 403 | `{"error":"session_required"}` | `POST …/self` mit `Authorization`-Header statt Sitzung im Browser |
| 404 | `{"error":"not_found"}` | kein Mitglied mit dieser `id` |
| 409 | `{"error":"account_has_member"}` | `POST …/self`: das Konto hat schon ein Mitglied, ist gesperrt oder sein Mitglied wurde gelöscht |
| 409 | `{"error":"member_left"}` | Austritt zurücknehmen: der Austrittstag ist erreicht, der Austritt ist wirksam |
| 409 | `{"error":"self"}` | Löschen auf Antrag: das Konto des Mitglieds ist das eigene |
| 409 | `{"error":"last_admin"}` | Austritt eintragen oder Löschen auf Antrag: das Konto des Mitglieds ist die letzte (wirksame) Administration, siehe [Immer ein Admin](rollen.md#immer-ein-admin) |
| 413 | `{"error":"too_large"}` | Inhalt größer als 16 KiB |
| 415 | `{"error":"unsupported_media_type"}` | Inhalt nicht als `application/json` gesendet |

Eine Abteilungsleitung, deren Rolle nur für einige Abteilungen gilt, legt neue Mitglieder nur mit einer dieser Abteilungen an; daher die Codes zu `department_id` und `fee_type_id` unten. Was bei Ablehnungen zu tun ist: [Meldungen und was zu tun ist](rollen.md#schreiben-mit-geltungsbereich).

| Code | Feld | Bedeutung |
|------|------|-----------|
| `required` | Namen, Daten | fehlt oder leer |
| `too_long` | Namen | mehr als 100 Zeichen |
| `invalid_chars` | Namen | enthält Steuerzeichen, Zeilentrenner oder unsichtbare Formatzeichen (z. B. Schreibrichtungszeichen, Leerzeichen ohne Breite, weiches Trennzeichen) oder keinen einzigen Buchstaben; die Verbinder U+200C und U+200D sind erlaubt |
| `invalid_date` | Daten | nicht `JJJJ-MM-TT` oder kein echtes Datum |
| `before_joined` | `left_on` | Austritt vor dem Eintritt |
| `after_left` | `joined_on` | geänderter Eintritt läge nach dem eingetragenen Austritt |
| `after_department_start` | `joined_on` | geänderter Eintritt läge nach dem Beginn einer Zugehörigkeit zu einer Abteilung |
| `invalid` | `status`, `limit`, `offset`, `department`, `subtree`, `group` | unbekannter Status, `limit` kleiner 1, `offset` negativ oder keine Zahl, `department` oder `group` keine Kennung, `subtree` nicht `1`/`0` |
| `unknown` | `department`, `group` | keine Abteilung oder Gruppe mit dieser Kennung |
| `required` | `department_id` | `POST` mit Geltungsbereich ohne Abteilung, oder `fee_type_id` ohne `department_id` |
| `unknown` | `department_id`, `fee_type_id` | `POST` mit Abteilung: keine Abteilung (oder keine im Bereich) bzw. keine Beitragsart mit dieser Kennung |
| `other_department` | `fee_type_id` | `POST` mit Abteilung: die Beitragsart gehört zu einer anderen Abteilung (mit Geltungsbereich: zu einer anderen Abteilung im Bereich; eine Beitragsart außerhalb ergibt `unknown`) |
| `conflict` | `group` | `group` zusammen mit `department` |
| `invalid`, `too_long`, `invalid_chars`, `invalid_date` | [Angaben](#angaben-zu-mitgliedern) | Regel des Felds verletzt (siehe Tabelle dort) |
| `taken` | `member_number` | ein anderes Mitglied hat diese Nummer schon (ohne Unterschied von Groß- und Kleinschreibung) |
| `disabled` | Angaben | das Feld ist ausgeschaltet; gilt auch für `null` |
| `after_joined` | `birth_date` | Geburtsdatum nach dem Eintritt, auch wenn ein geänderter Eintritt davor läge |

## Grenzen

- Module greifen nie direkt auf die Mitglieder zu, sondern später nur über die Kern-API mit dem Recht `core.members.read`.
- Noch nicht enthalten: der Antrag auf Löschung durch das Mitglied selbst unter „Meine Daten“ (heute löscht die Verwaltung auf Antrag), eine Vorschau je Modul, *welche* Daten aus gesetzlicher Pflicht bleiben, Export (Art. 20), einen schon wirksamen Austritt korrigieren (Konto löschen und neu einladen, geführt), Austritt zurücknehmen über die CLI `vos`, Ereignisse wie `member.created`, Suche.
- Die Sortierung folgt den Unicode-Codepunkten. Namen mit Umlaut am Anfang (z. B. „Özdemir“) stehen daher hinter „Z“. Eine sprachgerechte Sortierung folgt mit der Oberfläche.
