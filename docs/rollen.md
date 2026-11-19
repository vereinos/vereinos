# Rollen und Rechte

Der Kern entscheidet bei jedem API-Aufruf, ob die angemeldete Person das nötige Recht hat. Rechte werden nie direkt an Personen vergeben, sondern über **Rollen**: Eine Rolle wie „Kassenwart“ bündelt Rechte, und Personen erhalten Rollen (Vorbild hitobito): direkt oder über eine [Gruppe](#rollen-über-gruppen) ihres Mitglieds.

`vos-core` prüft Mitglieder-, Rollen-, Konten- und Vereins-API mit `roles.NewAuthorizer`: Die [Anmeldung](datenschutz/anmeldung.md) sagt, welches Konto die Anfrage stellt, die Rollen dieses Kontos entscheiden über das Recht. Der Rechtekatalog enthält vorerst nur die Kern-Rechte; Rechte aus Modul-Manifesten kommen mit dem Supervisor dazu.

## Rechtemodell

**Grundsatz: Alles ist verboten, was nicht erlaubt ist.** Wer keine Rolle hat, hat kein Recht. Scheitert die Prüfung selbst (z. B. Datenbankfehler), antwortet der Kern mit `500` und gibt nie etwas frei.

**Rechtekatalog.** Vergeben werden können nur Rechte aus dem Katalog:

| Recht | erlaubt |
|-------|---------|
| `core.members.read` | Mitglieder lesen |
| `core.members.write` | Mitglieder anlegen, ändern, Austritt eintragen |
| `core.roles.read` | Rollen, Rechtekatalog und Zuweisungen lesen |
| `core.roles.write` | Rollen anlegen, ändern, löschen, zuweisen und entziehen (nach den Regeln unten) |
| `core.accounts.read` | Konten und offene Einladungen lesen (`GET /api/v1/accounts`, siehe [Konten einladen](datenschutz/anmeldung.md)) |
| `core.accounts.invite` | Einladungen für Mitglieder erzeugen und widerrufen; **nur für die Administration empfohlen** (siehe unten) |
| `core.accounts.manage` | Konten sperren, entsperren und löschen (siehe [Konten sperren und löschen](datenschutz/anmeldung.md)); **nur für die Administration empfohlen** (siehe unten) |
| `core.club.write` | Name und Farbe des Vereins ändern, Einrichtungsassistent lesen und setzen (siehe [Verein](verein.md)); Name und Farbe lesen braucht kein Recht |
| `core.system.read` | Domain und Zertifikate ansehen und prüfen: Soll-Einträge im DNS mit den öffentlichen Adressen des Servers, Zertifikatsstand je Host und der begrenzte Selbsttest der Einträge (siehe [TLS](tls.md#in-der-oberfläche)). Zusammen mit `core.roles.read` auch den [Stand](stand.md) der Installation. Ändert nichts |
| `core.inbox.manage` | Postfach verwalten: Druckliste mit Namen, Postversand vermerken, Zustellprotokoll und PDF eines Dokuments (jeder PDF-Abruf steht im Prüfprotokoll), Einwilligung in die digitale Zustellung vom Papierformular erfassen (siehe [Postfach](postfach.md)) |
| `core.modules.manage` | Module aus dem Katalog installieren und Module entfernen, auf Wunsch mit ihren Daten, über den Supervisor (siehe [Supervisor](supervisor-schnittstelle.md#verwaltung-im-kern)). Jeder Auftrag braucht eine frische Bestätigung und steht im Prüfprotokoll; die Übersicht der Module zeigt es auch ohne `core.system.read`. **Nur für die Administration empfohlen:** Gelöschte Moduldaten lassen sich nicht wiederherstellen |
| `core.privacy.manage` | Datenschutzanfragen bearbeiten: die Auskunft nach Art. 15 DSGVO für ein Mitglied anfordern, ihren Stand sehen, die ZIP-Datei mit allen Daten aus Kern und Modulen herunterladen und löschen (siehe [Auskunft](datenschutz/auskunft.md)). Außerdem das [Verarbeitungsverzeichnis](datenschutz/verzeichnis.md) ansehen und herunterladen und die Angaben zum Verantwortlichen (Anschrift, Vertretung, Kontakt, Datenschutzbeauftragter) pflegen. `core.members.read` genügt dafür nicht; jeder Schritt steht im Prüfprotokoll |
| `core.ai.manage` | KI einrichten: Anbieter, Modell, freigegebene Aufgaben und Ort der Verarbeitung festlegen, die Verbindung testen und die Einrichtung entfernen (siehe [KI-Gateway](datenschutz/ki.md)). Jede Änderung, jeder Test und das Entfernen brauchen eine frische Bestätigung und stehen im Prüfprotokoll; der API-Schlüssel ist nie zu sehen. `core.club.write` genügt dafür nicht, weil die Einrichtung festlegt, wohin Daten des Vereins gehen. **Nur für die Administration empfohlen** |
| `core.terminal.use` | Das [Web-Terminal](supervisor.md#terminal) öffnen: eine Shell mit `vos` in einem Wegwerf-Container. Der Start braucht eine frische Bestätigung und denselben Origin; jede Sitzung steht mit Start, Ende, Dauer, Grund und Byte-Zahlen im Prüfprotokoll, Eingaben und Ausgaben nie. In der Shell gelten nur die API-Rechte des Kontos und nie eine frische Bestätigung, Änderungen wie Rollen von Admins, Module oder KI gehen darüber also nicht. Abmelden, Sperren des Kontos oder Entzug des Rechts beenden eine laufende Sitzung binnen 15 Sekunden. **Nur für die Administration empfohlen** |
| `core.mcp.use` | KI-Anwendungen (Claude, ChatGPT, IDE) über das [MCP-Gateway](mcp.md) mit dem eigenen Konto verbinden: Die Anwendung liest mit den Rechten des Kontos (Vereinsname, eigener Name und eigene Rechte, mit `core.members.read` auch Mitgliederzahlen). Zustimmen braucht eine frische Bestätigung; jeder Aufruf steht im Prüfprotokoll, Inhalte nie. **Explizit:** Die Rolle `admin` hat es nicht von selbst, ab Werk hat es niemand; es kommt nur über eine Rolle, die es enthält |
| `core.transport.apply` | Einen [Transport](stand.md#transport-anwenden) anwenden: den Plan vom eigenen Stand zu einer Stand-Datei ansehen, seine Rollen-Schritte anwenden (nur nach den Regeln gegen Rechteausweitung, siehe [Transport](#transport)) und seine Modul-Updates über den Supervisor einspielen, nach einem Backup aller Module. Jede Freigabe braucht eine frische Bestätigung im Browser (aus dem Web-Terminal immer im Browser daneben) und steht mit Ergebnis im Prüfprotokoll; damit lässt sich auch der Fortschritt unter `GET /api/v1/modules/jobs` lesen. **Nur für die Administration empfohlen** |
| `core.departments.write` | Abteilungen und Beitragsarten verwalten: Abteilungen anlegen, umbenennen, verschieben und löschen, Beitragsarten anlegen, ändern und löschen, den Assistenten „Abteilungen einrichten“ lesen und setzen (siehe [Abteilungen](abteilungen.md), Datenschutz: [Abteilungen im Verarbeitungsverzeichnis](datenschutz/abteilungen.md)). Die Liste der Abteilungen lesen geht auch mit `core.members.read`; Zugehörigkeiten von Mitgliedern brauchen `core.members.read` bzw. `core.members.write`, nicht dieses Recht. Jede Änderung steht im Prüfprotokoll. **Nur für Vorstand und Administration empfohlen:** Die Abteilungen bestimmen später, wofür Abteilungsleitungen Rechte haben |
| `core.guests.invite` | Gäste und Helfer einladen: Einmal-Links für Menschen mit oder ohne Mitgliedschaft erzeugen, die dann in Modulen mitarbeiten, und einem Gast als Haupt-Gastgeber einen neuen Anmeldelink senden (siehe [Gäste und Helfer](datenschutz/gaeste.md)). Zusätzlich muss das Konto zu einem Mitglied ohne Austrittsdatum gehören, die Administration Gäste zugelassen haben (*Verein → Einstellungen*) und jedes Erzeugen frisch bestätigt sein. Lesen, Zugang zurücksetzen und Entfernen der eigenen Helfer geht auch ohne das Recht. Wird es entzogen, enden die offenen Links des Mitglieds sofort (`guest.link_revoke`, Grund `right_revoked`). Wirkt nur vereinsweit, nie für einen Teil des Vereins (`scopable=false`, siehe [Vereinsstruktur](konzept-vereinsstruktur.md)). Typisch über eine Rolle wie „Imker“ |
| `core.groups.read` | Gruppen und ihre Mitglieder sehen: die Liste der Gruppen mit Regel und Zahl der Mitglieder, die Mitglieder einer Gruppe an einem Tag (mit Namen) und die Gruppen eines Mitglieds (siehe [Gruppen](#gruppen), Datenschutz: [Gruppen im Verarbeitungsverzeichnis](datenschutz/gruppen.md)). Setzt `core.members.read` voraus, weil Namen von Mitgliedern erscheinen |
| `core.groups.write` | Gruppen verwalten: Gruppen anlegen, umbenennen und löschen, die Regel einer Regelgruppe ändern und Mitglieder in Gruppen von Hand aufnehmen und entfernen. Setzt `core.groups.read` voraus. Jede Änderung steht im Prüfprotokoll |
| `<modul>.…` | Rechte, die ein Modul in seinem Manifest unter `provides.rights` anmeldet, z. B. `imkerei.staende.lesen` |

**`core.accounts.invite` legt fest, welchem Mitglied ein Konto gehört.** Eine Einladung vergibt keine Rolle direkt. Das neue Konto hat aber sofort jede Rolle, die an eine Gruppe seines Mitglieds gebunden ist ([Rollen über Gruppen](#rollen-über-gruppen)). Deshalb prüft der Kern beim Erzeugen, dass die einladende Person jede dieser Rollen selbst vergeben dürfte (sonst `403 forbidden` ohne `rights`), und beim Einlösen noch einmal gegen dieselbe Person, weil sich Gruppen inzwischen geändert haben können (sonst `409 invite_rights_changed`, es entsteht kein Konto). Ohne Gruppenrollen bleibt das neue Konto ohne Recht. Wer das Recht missbraucht, kann aber ein Konto für eine fremde Person anlegen und den Link selbst annehmen; Module erfahren über OIDC, welches Konto angemeldet ist. Darum braucht das Erzeugen eine frische Bestätigung mit Passkey oder Code und steht im Prüfprotokoll. Das Recht ist getrennt von `core.accounts.manage`, weil Sperren und Löschen jemandem den Zugang nimmt.

**Gäste bekommen keine Rolle.** Ein Gastkonto (`kind = 'guest'`) erhält keine Rolle, auch nicht `admin` durch den Kern selbst; der Trigger `role_assignments_no_guest` (Migration 0042) setzt das in der Datenbank durch, `AssignAs` und `Assign` antworten vorher mit `400 invalid` (`principal: guest`).

**`core.accounts.manage` nimmt einem Konto den Zugang und alle Rollen.** Dafür gelten zusätzlich die Regeln gegen Rechteausweitung von `RemovePrincipal` (unten): Wer eine Rolle des Kontos nicht entziehen dürfte, kann es weder sperren noch löschen (`403 forbidden`, es ändert sich nichts); das gilt auch für Rollen über Gruppen, die mit der Sperre wegfallen. Wer nicht `admin` hat, kann also kein Konto mit `admin` sperren oder löschen. Dasselbe gilt für den Austritt: Weil er das Konto des Mitglieds sperrt, trägt ihn nur ein, wer jede Rolle dieses Kontos entziehen dürfte, sonst `403 forbidden` (siehe [Mitglieder](mitglieder.md#löschfrist)). Beim Entsperren mit gemerkten Rollen gelten die Regeln fürs Vergeben: Jede angeforderte Rolle muss man selbst vergeben dürfen. Das eigene Konto lässt sich nicht sperren oder löschen (`409 self`). Jeder Schritt braucht eine frische Bestätigung und steht im Prüfprotokoll. Das Recht ist nur der Administration zu empfehlen.

Module bringen ihre Rechte im Manifest mit, vergeben werden sie zentral im Kern (Vorbild Home Assistant, YunoHost). Wer die Manifeste lädt, entscheidet der Aufrufer von `roles.NewCatalog` (heute #5, später der Supervisor). Ist ein Recht doppelt angemeldet, gibt `NewCatalog` einen Fehler zurück.

**Bezeichnungen der Rechte.** Für die Kern-Rechte bringt die Oberfläche übersetzte Bezeichnungen mit (i18n-Schlüssel `roles.right.<Kennung mit _ statt .>`, z. B. `roles.right.core_members_read`). Ein Modul gibt seinen Rechten im Manifest unter `provides.right_names` Namen in `de` und `en` (je 1–64 Zeichen, nicht nur Leerzeichen, ohne Steuer- und Formatzeichen, wie der Modulname `name`; jeder Schlüssel muss in `provides.rights` stehen, siehe [Namen der Rechte](../sdk/pflicht-endpunkte.md#namen-der-rechte-optional)). Der Katalog merkt sich je Modul-Recht Modul-Kennung, Modulnamen (`name` des Manifests) und Rechtenamen und liefert sie unter `groups` (siehe [API](#api)). Ein Recht ohne Namen ist erlaubt; die Oberfläche zeigt dann die Kennung. Bei einem benannten Modul-Recht steht die Kennung als zweite Zeile darunter, und die Überschrift der Gruppe nennt neben dem Modulnamen die Modul-Kennung (z. B. „Imkerei (Modul imkerei)“), damit ein Modul seine Rechte nicht als Kern-Rechte ausgeben kann. Die Namen sind Text aus dem Manifest, die Oberfläche gibt sie nie als HTML aus. Installation und Update aus dem Katalog lehnen ein Manifest mit Namen ab, die diese Regeln verletzen. Ein Modul, das schon vorher installiert war, läuft weiter: Beim Start und beim Neuladen der Module lässt der Kern (ebenso der Supervisor) nur die verletzenden Namen weg – der Modulname wird zur Modul-Kennung, das Recht zeigt seine Kennung – und warnt im Log mit Modul-Kennung und betroffenem Feld (`name`, `provides.right_names`), ohne die Namen selbst (`manifest.ParseInstalled`). Alle übrigen Regeln gelten unverändert; ein gespeichertes Manifest ohne englischen Namen bleibt ungültig.

**Die Rolle `admin`** („Administration“) ist eingebaut. Sie hat **jedes** Recht des Katalogs, auch Rechte künftig installierter Module, ohne dass eine Migration nötig ist – außer den **expliziten** Rechten (heute nur `core.mcp.use`): Die kommen nur über eine Rolle, die sie ausdrücklich enthält, auch für Personen mit `admin` (`access.Explicit`). `GET /api/v1/me/rights` nennt sie für `admin` nur dann. Sie kann nicht umbenannt, geändert oder gelöscht werden (`409 builtin`). Die erste Person erhält sie bei der Ersteinrichtung durch den Kern (`Assign`, im Prüfprotokoll als `system/roles`). Hat kein Konto mehr `admin`, erhält ein Konto sie auch beim Einlösen eines Links von `vos-core recover` (siehe [Zugang wiederherstellen](konfiguration.md#zugang-wiederherstellen)). Ist für das Mitglied des Kontos inzwischen ein Austritt eingetragen, gelingt das Einlösen ohne `admin`; der Kern vergibt dann nichts und warnt im Log ohne Kennung.

**Eigene Rollen** haben eine feste Kennung (`id`: 2–32 Zeichen, Kleinbuchstaben, Ziffern und `-`, beginnt mit einem Buchstaben; `rights` ist reserviert), die sich nicht ändern lässt, und einen frei wählbaren Namen (1–64 Zeichen ohne Steuerzeichen).

**Personen** werden über die pseudonyme Kennung ihres Kontos angesprochen (`principal`, vergeben von der Anmeldung, #5): 1–64 Zeichen aus `A`–`Z`, `a`–`z`, `0`–`9`, `.`, `_` und `-`. Andere Zeichen ergeben `400` mit `fields.principal = invalid`. Rollen erhalten nur **existierende Konten** (Vorbild hitobito: eine Rolle hängt immer an einer Person). Eine Kennung im richtigen Format, zu der es kein Konto gibt, ergibt beim Zuweisen `400` mit `fields.principal = unknown_account`; es entsteht keine Zuweisung und kein Protokolleintrag. Das gilt auch für den Kern selbst (`Assign`), der `admin` bei der Ersteinrichtung und beim Wiederherstellen erst vergibt, wenn das Konto gespeichert ist.

**Altbestand.** Datenbanken von vor Migration `0007` können Zuweisungen an Kennungen ohne Konto enthalten. Die Migration löscht sie nicht, weil sie dabei keinen Eintrag ins Prüfprotokoll schreiben könnte. Solche Zuweisungen wirken nicht (die Anmeldung liefert nur Konten), zählen nie für die letzte Administration, erscheinen weiter unter `GET …/principals` und lassen sich mit `DELETE /api/v1/roles/{id}/principals/{principal}` entfernen; Entziehen und `RemovePrincipal` nehmen deshalb weiter jede Kennung im richtigen Format an.

**Entfernte Module.** Rechte eines später entfernten Moduls bleiben an der Rolle gespeichert, wirken aber nicht mehr. Kommt das Modul wieder, wirken sie wieder. Beim Ändern der Rechte einer Rolle dürfen solche Rechte stehen bleiben, neu vergeben werden können nur Rechte aus dem Katalog.

**Voraussetzungen.** Manche Rechte ergeben nur mit einem anderen Sinn: „Mitglieder ändern“ ohne „Mitglieder lesen“ hilft niemandem. Ein Recht kann deshalb andere **voraussetzen**. Für den Kern legt `access.Requires` das fest: `core.members.write` → `core.members.read`, `core.roles.write` → `core.roles.read`, `core.accounts.invite` und `core.accounts.manage` → `core.accounts.read`, `core.groups.write` → `core.groups.read` → `core.members.read`; Module verknüpfen eigene Rechte im Manifest unter `provides.right_requires` (siehe [Voraussetzungen der Rechte](../sdk/pflicht-endpunkte.md#voraussetzungen-der-rechte-optional)), nie mit Rechten des Kerns oder anderer Module. Eine Voraussetzung ist eine Regel für die **Definition** einer Rolle, kein zusätzliches Recht: `HasRight`, `admin` und `access.Explicit` bleiben unverändert, eine Rolle wirkt genau mit den Rechten, die sie hat. Anlegen, Rechte setzen und `ApplyDefinitions` (Transport, vorgeschlagene Rollen) prüfen gemeinsam die Regel **„keine neue Lücke“**: Fehlt einem Recht der neuen Rechtemenge eine Voraussetzung, ist das nur erlaubt, wenn genau diese Lücke (Recht, Voraussetzung) schon in der gespeicherten Rolle bestand; sonst `400` mit `fields.rights = missing_requirement`. So laufen Rollen von vor dieser Regel unverändert weiter – es gibt keine Migration und keine Datenkorrektur –, und der Editor ergänzt die Lücken beim nächsten Speichern. Eine Voraussetzung außerhalb des Katalogs (Modul entfernt) zählt nicht. Der Kern ergänzt nie selbst; der Schutz vor Rechteausweitung prüft wie immer die ganze Rechtemenge, ergänzte Voraussetzungen eingeschlossen.

## Schutz vor Rechteausweitung

Wer Rollen verwalten darf, könnte sich sonst selbst mehr Rechte geben. Deshalb gilt wie bei Kubernetes RBAC: **Niemand vergibt mehr, als er selbst hat.** Die Regeln gelten im Kern-Dienst selbst, nicht nur in der API.

Für alle, die **nicht** die Rolle `admin` haben:

1. Sie brauchen `core.roles.write`.
2. Sie können `admin` weder vergeben noch entziehen.
3. Sie können eine Rolle nur anlegen, umbenennen, löschen, zuweisen oder entziehen, wenn sie **alle** Rechte dieser Rolle selbst haben.
4. Sie können einer Rolle nur Rechte geben oder nehmen, die sie selbst haben, auch ihrer eigenen.

Jeder Verstoß ergibt `403 forbidden` ohne `rights` (siehe [Antwort bei fehlendem Recht](#antwort-bei-fehlendem-recht)); es ändert sich nichts und es entsteht kein Protokolleintrag. Nur Personen haben Rollen; Module und andere Systemaufrufe erhalten über diese Wege keine Rechte.

**Frische Bestätigung.** Jede schreibende Anfrage der Rollen-API (anlegen, umbenennen, Rechte setzen, löschen, zuweisen, entziehen) braucht zusätzlich zu `core.roles.write` eine Anmeldung oder Bestätigung mit Passkey oder Code aus den letzten 10 Minuten, auch für `admin`, wie bei Einladungen und Sperren. Sonst kommt `403 reauth_required`, noch bevor Pfad und Inhalt gelesen werden; es ändert sich nichts und es entsteht kein Protokolleintrag. So kann niemand an einem unbeaufsichtigten, noch angemeldeten Rechner Rollen verteilen. Lesen braucht keine Bestätigung. Aufrufe des Kerns selbst (Ersteinrichtung, `recover`, Austritt) laufen ohne Sitzung und damit ohne Bestätigung; Sperren, Entsperren und Löschen prüfen sie selbst.

Beim Sperren und beim Löschen eines Kontos (`RemovePrincipal`) entfallen alle Rollen der Person; beim Austritt des Mitglieds sperrt der Kern das Konto als `system/accounts`; die Regeln prüft er dafür schon beim Eintragen des Austritts gegen die eintragende Person. Löscht die Person ihr eigenes Konto oder der Kern selbst, ist dafür kein Recht nötig; löscht jemand anderes, muss er jede dieser Rollen nach den Regeln oben entziehen dürfen. Ein Konto mit Rollen lässt sich erst sperren oder löschen, wenn `RemovePrincipal` gelaufen ist (Trigger aus den Migrationen 0007 und 0009); so steht jedes Ende einer Zuweisung im Prüfprotokoll, und ein gesperrtes Konto zählt nie als Administration. Ein gesperrtes Konto erhält keine Rolle: `PUT …/principals/{principal}` ergibt `400` mit `fields.principal = account_disabled`, ohne Protokolleintrag.

**Keine neue Rolle nach eingetragenem Austritt.** Hat das Mitglied eines Kontos ein Austrittsdatum (vergangen, heute oder künftig), erhält das Konto keine neue Rolle: `400` mit `fields.principal = member_leaving`, ohne Protokolleintrag; das gilt auch für den Kern selbst (`Assign`). Grund: Die Regeln prüft der Kern beim Eintragen des Austritts gegen die Rollen, die das Konto dann hat. Am Austrittstag entzieht er sie als `system/accounts` ohne weitere Prüfung. Ohne diese Sperre könnte jemand mit nur `core.members.write` einen künftigen Austritt für ein Konto ohne Rollen eintragen, dem später die Administration `admin` vergibt; am Stichtag wäre dann ein Konto mit `admin` gesperrt, ohne dass eine Person mit `admin` zugestimmt hat. Schon gehaltene Rollen bleiben bis zum Austrittstag und lassen sich weiter entziehen. Die Prüfung liest `left_on` der Mitglieder in derselben Transaktion wie die Zuweisung; der Trigger `role_assignments_no_leaving_member` (Migration 0026) sichert sie in der Datenbank ab. Soll die Person doch eine Rolle bekommen, muss zuerst der Austritt weg: Bis zum Vortag lässt er sich zurücknehmen (`DELETE /api/v1/members/{id}/leave`, siehe [Mitglieder](mitglieder.md#api)), mit derselben Prüfung wie beim Eintragen, denn auch das Zurücknehmen entscheidet, ob die Rollen enden. Danach ist `left_on` leer und das Konto kann wieder Rollen bekommen; der Trigger lässt sie dann von selbst wieder zu. Ab dem Austrittstag ist der Austritt wirksam und lässt sich nicht mehr zurücknehmen (`409 member_left`). Die Prüfung beim Eintragen gilt für die Rechte der Rollen **zum Zeitpunkt des Eintragens**: Bekommt eine dieser Rollen später mehr Rechte, entzieht der Kern sie am Austrittstag trotzdem ohne neue Prüfung. Diese Sperre (Trigger `role_assignments_no_leaving_member`, Migration 0026) gilt nur für **direkte** Zuweisungen. Rollen über Gruppen wirken bis zum Vortag des Austritts und enden am Austrittstag; wer den Austritt einträgt, ändert oder zurücknimmt, muss sie verwalten dürfen (siehe [Rollen über Gruppen](#rollen-über-gruppen), Weg 3).

**Gemerkte Rollen.** Sperrt die Administration ein Konto, merkt sich der Kern vorher dessen Rollen (Tabelle `account_locked_roles`, nur Konto- und Rollen-Kennung), damit sie beim Entsperren niemand aus dem Gedächtnis oder dem Prüfprotokoll zusammensuchen muss. Die Regeln fürs Entziehen werden vor dem Merken geprüft, ohne etwas zu ändern: Eine abgelehnte Sperre (`403`, `409 last_admin`) merkt nichts. `GET /api/v1/accounts` zeigt sie als `locked_roles`, bei aktiven Konten immer `[]`; `POST /api/v1/accounts/{id}/unlock {"restore_roles": [...]}` vergibt die gewählten wieder, als die entsperrende Person und nach den Regeln oben (`role.assign` je Rolle). Danach ist die Liste leer. Hat das Mitglied ein künftiges Austrittsdatum, gibt es keine Rollen zurück: Eine nicht leere Auswahl ergibt nach der Rechteprüfung `400` mit `fields.restore_roles = member_leaving`, das Konto bleibt gesperrt und die Liste bleibt; ohne Auswahl lässt es sich entsperren (siehe „Keine neue Rolle nach eingetragenem Austritt“). Wird eine Rolle gelöscht, fällt sie aus der Liste. Beim Austritt wird nichts gemerkt: Mit dem Austritt enden die Rollen endgültig. Gemerkt werden nur direkte Rollen; Rollen über Gruppen gelten wieder, sobald das Konto entsperrt ist. Deshalb prüft das Entsperren zusätzlich, dass die entsperrende Person jede Rolle vergeben dürfte, die das Mitglied über Gruppen erreicht (sonst `403 forbidden`, das Konto bleibt gesperrt).

**Letzte Administration.** Die Rolle `admin` kann dem letzten **Konto**, das sie hat, nicht entzogen werden, auch nicht von der Person selbst und auch nicht beim Löschen ihres Kontos (`409 last_admin`). Erst muss ein zweites Konto `admin` erhalten. Zuweisungen ohne Konto (Altbestand) zählen dabei nicht mit, denn mit ihnen kann sich niemand anmelden. Eine solche Zuweisung lässt sich entziehen, solange ein Konto `admin` behält. Zusätzlich bleibt wie bisher die allerletzte `admin`-Zuweisung überhaupt bestehen. Strenger gilt außerdem: Es bleibt immer eine **wirksame** Administration, siehe [Immer ein Admin](#immer-ein-admin).

## Antwort bei fehlendem Recht

Fehlt einer angemeldeten Person ein Recht, nennt der Kern es in der Antwort, damit Oberfläche und `vos` sagen können, worum man die Administration bitten muss. Das gilt für die Kern-API unter `/api/v1/*` und die übrigen Pfade des Kerns, nicht für den Fehlervertrag der Module (`/vos/*`, `sdk/contracts/vos-error.v1.json`):

```json
403 {"error": "forbidden", "rights": ["core.modules.manage", "core.system.read"], "any": true}
```

- `rights` sind nur die **fehlenden** Rechte, sortiert und ohne Doppelte, nie die vorhandenen.
- `"any": true` heißt, dass eines davon genügt (etwa die Modulliste: `core.system.read` oder `core.modules.manage`). Fehlt `any`, braucht es alle (etwa der [Stand](stand.md): `core.system.read` und `core.roles.read`; fehlen beide, stehen beide da).
- An den Pfaden für Module (`/api/v1/module/*`) steht dort die fehlende Berechtigung aus dem Manifest, etwa `core.counters.write`.

**Wann die Antwort nackt bleibt.** `{"error": "forbidden"}` ohne `rights` kommt bei den Regeln gegen Rechteausweitung (oben: Rollen vergeben und entziehen, Sperren, Entsperren und Löschen von Konten, Austritt, Löschen auf Antrag und Import mit Austrittsdatum bei einem Konto mit Rollen, die man nicht entziehen darf, und jede Datenpflege, die eine Rolle über eine Gruppe brächte, siehe [Rollen über Gruppen](#rollen-über-gruppen)) und beim Assistenten des Exports, den irgendein Recht einer Datenart öffnet. Sonst verriete die Antwort etwas über das Zielkonto, etwa dass es `admin` hat.

**Was preisgegeben wird.** Nur Namen von Rechten, die der Kern fest im Code prüft, also die Rechte oben oder Berechtigungen aus dem bestätigten Manifest eines Moduls; sie stehen ohnehin in dieser Dokumentation. Nie Werte aus der Anfrage, Rollen, Konten, Objekte oder personenbezogene Daten. Die Reihenfolge der Prüfungen bleibt: Anmeldung (`401`, nie mit Rechten) → Recht (`403` mit `rights`) → Objekt. Wer das Recht nicht hat, erfährt also nichts über das Objekt; für fremde oder unbekannte Objekte bleibt es bei `404`. Logs und Prüfprotokoll nennen die fehlenden Rechte nicht.

## Immer ein Admin

Seit Migration `0036` lehnt der Kern jeden Weg ab, auf dem der Verein ohne handlungsfähige Verwaltung dastünde.

**Begriff.** Eine wirksame Administration ist ein Konto, das nicht gesperrt ist, dessen Mitglied nicht gelöscht ist, das `admin` hat und das entweder zu keinem Mitglied gehört (etwa das Konto der Ersteinrichtung) oder zu einem Mitglied **ohne** Austrittsdatum. Jedes eingetragene Austrittsdatum zählt, auch ein künftiges: Wer austritt, gilt ab dem Eintragen nicht mehr als wirksame Administration, auch wenn das Konto bis zum Austrittstag aktiv bleibt und `admin` behält. Der Begriff steht in der Datenbank genau an einer Stelle, der View `effective_admins`.

**Abgelehnte Wege.** Ist ein Konto die einzige wirksame Administration, lehnt der Kern mit `409 last_admin` ab (in Go `ErrLastAdmin`):

- einen Austritt für sein Mitglied einzutragen, egal mit welchem Datum und egal wer ihn einträgt: eine andere Person mit dem Recht dazu, die Person selbst oder der Kern als System. Es wird nichts gespeichert und nichts protokolliert. Wer den Austritt gar nicht eintragen darf, bekommt wie bisher zuerst `403 forbidden` und erfährt so nicht, dass das Konto Administration hat;
- `admin` zu entziehen, auch sich selbst und auch dann, wenn ein anderes Konto mit Austrittsdatum `admin` noch hat;
- das Konto zu sperren oder zu löschen, auch durch den Kern (`DeleteAccountAs` nach einer Wiederherstellung);
- das Mitglied auf Antrag sofort zu löschen (DSGVO). Die Löschung wird damit nur aufgeschoben, bis jemand anderes die Administration hat (Art. 12 Abs. 3 DSGVO: Frist von einem Monat).

Das eigene Konto sperren oder löschen geht wie bisher nicht (`409 self`). Ein Austritt lässt sich jederzeit zurücknehmen (bis zum Vortag), denn das kann nur eine Administration hinzufügen. Ein schon eingetragenes Datum zu ändern ist erlaubt. Zwei Konten mit `admin` können also nicht beide austreten: Der erste Austritt klappt, der zweite wird abgelehnt.

**In der Datenbank.** Zwei Trigger sichern die Regel ab: `role_assignments_keep_effective_admin` verhindert, dass die letzte wirksame Administration ihre Zuweisung `admin` verliert, `members_leave_keeps_admin` verhindert, dass ihr Mitglied ein Austrittsdatum bekommt. Sperren, Löschen und DSGVO-Löschung entziehen vorher alle Rollen, deshalb genügt der Trigger auf den Zuweisungen. Die Trigger laufen in der schreibenden Transaktion, und SQLite schreibt immer nur eine Transaktion zugleich. Zwei gleichzeitige Austritte gehen deshalb nicht beide durch. Der Kern prüft vorher selbst und antwortet mit `409 last_admin`, statt mit einem rohen Datenbankfehler abzubrechen.

**Altbestand.** Installationen von vor Migration `0036` können schon ohne wirksame Administration sein, etwa wenn das einzige Konto mit `admin` einen Austritt eingetragen hat. Die Migration repariert nichts und der Kern startet trotzdem. Beim Start steht dann im Log immer, auch bei `log_level: error`, ohne Konto-Kennung und ohne Namen:

```
WARN msg="vos-core: no effective administrator; run `vos-core recover`, then cancel the leaving date or give admin to another account"
```

Außerdem zeigt die Startseite allen mit `core.accounts.read` einen Hinweis mit Link zu den Konten (`GET /api/v1/accounts/notices`, `last_admin_left`). Er lässt sich nicht wegklicken. Ausweg:

1. Wer kein Konto mit `admin` mehr nutzen kann, stellt es auf dem Server mit `vos-core recover --account <kennung>` wieder her (siehe [Konfiguration](konfiguration.md)).
2. Danach entweder den Austritt zurücknehmen (geht bis zum Vortag des Austritts) oder einem anderen Konto ohne Austrittsdatum `admin` geben.

Warnung und Hinweis verschwinden von selbst, sobald es wieder eine wirksame Administration gibt. Liegt der Austritt schon zurück, sperrt der tägliche Lauf das alte Konto erst dann (bis dahin `account.lock_skipped` im Prüfprotokoll).

## Transport

Ein [Transport](stand.md#transport-anwenden) bringt eigene Rollen von der Test-Installation in die Produktion: Rollen nur im Ziel legt er an (`role_create`), bei Rollen auf beiden Seiten gleicht er Name und Rechte an (`role_update`). Wie bei hitobito oder OpenJVerein trennt VereinOS dabei die **Definition** einer Rolle (Name, Rechte) von der **Zuordnung** an Konten: Transportiert werden nur Definitionen.

- **Nie betroffen:** Zuweisungen an Konten, eingebaute Rollen (auch `admin`) und Rollen, die nur in der Produktion stehen; gelöscht wird keine Rolle. Unterschiede dort zeigt der Plan nur als Hinweis (`role_builtin`, `role_only_current`). Weil `effective_admins` nur an `admin` und den Zuweisungen hängt, kann ein Transport die Regel [Immer ein Admin](#immer-ein-admin) nicht verletzen.
- **Wegfallende Rechte** zeigt der Plan getrennt und hervorgehoben, mit der Zahl der Konten, die die Rolle haben („verlieren diese Rechte, wenn keine andere Rolle sie gibt“). Nur die Zahl verlässt den Kern, keine Konten.
- **Gleiche Regeln wie von Hand:** Der Kern wendet alle Rollen-Schritte eines Transports in **einer** Transaktion an (`ApplyDefinitions`), mit denselben Prüfungen wie Anlegen, Umbenennen und Rechte setzen: Rechte nur aus dem Katalog, die [Regeln gegen Rechteausweitung](#schutz-vor-rechteausweitung) mit der freigebenden Person als Handelnder, keine eingebaute Rolle. Hat diese Person `core.transport.apply`, aber nicht `admin`, darf sie also nur Rollen anlegen oder ändern, deren Rechte sie alle selbst hat. Ist ein einziger Schritt unzulässig, ändert sich keine Rolle (`403 roles_forbidden` oder `409 plan_changed`).
- **Ein Recht, das die Produktion nicht kennt** (Modul fehlt oder ist älter), lehnt schon der Plan ab (`unknown_right`): erst das Modul aktualisieren.
- **Eine fehlende Voraussetzung** ([Voraussetzungen](#rechtemodell)) findet erst das Anwenden: Es wendet keinen Rollen-Schritt an und antwortet `409 missing_requirement`; die Rolle wird in der Test-Installation ergänzt und der Stand neu geholt. Der Transport ergänzt nichts von selbst.
- **Prüfprotokoll:** dieselben Einträge `role.*` wie unten, mit der freigebenden Person und `source=transport`; dazu `transport.apply` und `transport.finished` ([Stand](stand.md#transport-anwenden)).
- **Gruppen und Bindungen** (Teil 3b-i, [Vereinsstruktur anwenden](stand.md#vereinsstruktur-anwenden)): Der Transport bringt auch Gruppen mit ihrer Regel und die Bindungen Rolle → Gruppe, auf Wunsch (`--with-departments`) auch Abteilungen und Beitragsarten, abgeglichen nur über `key`, in derselben Transaktion wie die Rollen. Er bindet nie `admin` oder eine eingebaute Rolle (Hinweis `binding_admin`; der Trigger aus 0044 lehnt es zusätzlich ab) und entfernt keine Bindung. Jede Bindung läuft wie `BindGroup` mit der freigebenden Person als Handelnder: Sie muss die Rolle vergeben dürfen, sonst `403 roles_forbidden`. Der Plan des Kerns nennt je Bindung, je `group_update` einer gebundenen Gruppe und je sensiblem `role_update` an einer Regelgruppe die Reichweite („wirkt für N Personen“, `reach`); angewendet wird nur mit `confirm_reach` je Schritt und `confirm_structure`, sonst `409 confirmation_required` mit `reach`. Die Bestätigung in der Oberfläche folgt mit Teil 3b-ii; bis dahin endet ein solcher Plan dort mit `confirmation_required`.

## In der Oberfläche

**Zwei Bereiche.** Die Oberfläche hat einen Bereich für alle Mitglieder (Schreibtisch `/`, Benachrichtigungen) und die **Verwaltung** unter `/verwaltung`. Die Verwaltung ist eine eigene App im Raster der oberen Leiste („Verwaltung“ direkt nach „Verein“) und im Einstellungsmenü. Beide Einträge erscheinen nur, wenn das Konto mindestens ein Verwaltungsrecht hat: eines der Kern-Rechte oben (`access.AdminRights`), `admin` hat alle; Modul-Rechte zählen nicht. Die Navigation der Verwaltung zeigt Übersicht, Mitglieder (`core.members.read`), Postfach (`core.inbox.manage`), Konten (`core.accounts.read`), Verein (`core.club.write` oder `core.system.read`) und Rollen (`core.roles.read`), jeweils nur mit dem Recht. Die Leiste links (ab 600 px) zeigt alle erlaubten Ziele, die Leiste unten (darunter) höchstens fünf; ist ein weiteres Ziel gerade offen, steht es dort an fünfter Stelle. Ruft jemand eine Seite ohne das Recht direkt auf, oder antwortet die API beim Laden mit `403 forbidden`, steht dort „Dafür fehlt dir die Berechtigung“ mit dem Rat, jemanden aus dem Vorstand zu fragen, und dem Knopf „Zum Schreibtisch“. Die Trennung dient nur der Bedienung; jede API prüft ihr Recht weiter selbst.

**Eigene Rechte.** Welche Kern-Rechte das eigene Konto hat, liest die Oberfläche aus `GET /api/v1/me/rights` (siehe [API](#api)), neu bei Anmeldung, Abmeldung und Kontowechsel, außerdem, sobald das Fenster wieder sichtbar wird und sobald „Dafür fehlt dir die Berechtigung“ erscheint (auch nach einem `403` einer API). So folgen Navigation und Wächter einer geänderten Rolle ohne Neuladen. Dabei bleiben die bekannten Rechte stehen, bis die Antwort da ist, und auch, wenn sie ausbleibt. Konnten die Rechte gar nicht geladen werden, oder bleibt auf der Startseite der Verwaltung keine Kachel übrig, zeigt sie das mit „Erneut versuchen“. Ein Link „Zum Schreibtisch“ am Ende der Startseite führt zurück in den Mitgliederbereich; der Menüpunkt der oberen Leiste in Modulen heißt ebenso.

**Konten** (`/verwaltung/konten`): Wer `core.roles.read` hat, sieht bei jedem Konto dessen Rollen als Chips; ein Konto ohne Rolle trägt den Hinweis „Keine Rolle – kann nichts sehen oder ändern“. Ohne das Recht erscheinen die Konten wie bisher, ohne Rollen und ohne Fehlermeldung. Mit `core.roles.write` kommen „Rolle vergeben“ (Auswahl der Rollen, die das Konto noch nicht hat) und je Chip „Entziehen“ dazu. Rollen, die man nach den Regeln oben nicht vergeben oder entziehen darf (`admin` ohne eigene Administration, Rollen mit Rechten, die man selbst nicht hat), sind deaktiviert und tragen die Begründung. Die Oberfläche erklärt die Regeln nur; entscheidend bleibt die Prüfung im Kern. Bei einem gesperrten Konto sind die Rollen nur zu sehen.

**Rückfragen.** Entziehen fragt immer nach („Abbrechen“ hat den Fokus). Wer `admin` vergibt, sieht vorher den Hinweis, dass die Person alle Rechte erhält, auch die künftig installierter Module. Wer sich selbst eine Rolle entzieht, wird gewarnt, dass er die Rechte sofort verliert; danach lädt die Seite neu. Alle Änderungen laufen über die frische Bestätigung mit Passkey oder Code, sobald der Kern sie verlangt (`403 reauth_required`).

**Meldungen.** Statt Fehlercodes erscheinen verständliche Texte: `409 last_admin` („erst einem zweiten Konto vergeben“), `400` mit `unknown_account` (Konto gibt es nicht mehr, Liste wird neu geladen), `400` mit `member_leaving` („Für diese Person ist ein Austritt eingetragen“, keine Wiederholung), `403` (Erklärung „Niemand vergibt mehr, als er selbst hat“), `404` (Rolle gibt es nicht mehr, Anzeige wird neu geladen), sonst ein allgemeiner Fehler mit „Erneut versuchen“. Damit `member_leaving` gar nicht erst auftritt, ist „Rolle vergeben“ bei einem aktiven Konto mit Austrittsdatum (`member_left_on`, siehe [Anmeldung](datenschutz/anmeldung.md)) vorab deaktiviert; darunter steht der Grund samt Datum, mit dem der Knopf verbunden ist (`aria-describedby`). Chips und „Entziehen“ bleiben. Bei gesperrten Konten erscheint nur der Hinweis zur Sperre.

**Sperren, Entsperren, Löschen.** Gesperrte Konten tragen „Gesperrt seit <Datum>“ und den Grund („von der Administration“ oder „Mitglied ausgetreten“). Wer `core.accounts.manage` hat (und `core.roles.read`, sonst sind die eigenen Rechte unbekannt), sieht bei aktiven Konten „Sperren“ und „Löschen“, bei gesperrten „Entsperren“ und „Löschen“. Jede Aktion fragt nach („Abbrechen“ hat den Fokus) und läuft über dieselbe frische Bestätigung wie die Rollen. Die Rückfrage beim Sperren nennt die Folgen (Rollen werden entzogen und gemerkt, Anmeldungen enden, Anmelden geht nicht mehr); beim Löschen sagt sie „endgültig“ und zählt auf, was verschwindet (Passkeys, Authenticator-App, Anmeldungen, Rollen samt gemerkten). Beim Entsperren stehen die gemerkten Rollen als Auswahl da: vorausgewählt, was man vergeben darf; Rollen, die man nach den Regeln oben nicht vergeben darf, sind deaktiviert und begründet; gelöschte Rollen fehlen. Gesendet wird genau die Auswahl, auch eine leere. Vorab deaktiviert und begründet ist, was der Kern sicher ablehnt: das eigene Konto, Entsperren nach Austritt, Sperren oder Löschen eines Kontos mit einer Rolle, die man nicht entziehen darf, und des einzigen aktiven Kontos mit `admin`. Fehler (`409 self`, `409 last_admin`, `409 member_left`, `403`, `404`, `400 restore_roles=not_locked`, `400 restore_roles=member_leaving`) erscheinen als Text, der sagt, was zu tun ist (bei `member_leaving`: ohne Rollen entsperren); bei `404` und `not_locked` lädt die Liste neu. Die Anmeldeseite unterscheidet gesperrte und unbekannte Konten nicht, sie verweist nur allgemein an den Vorstand.

**Laden.** Die Seite liest alle Rollen, dann je Rolle ihre Konten (parallel) und dazu die eigenen Rollen: Rollen + 2 Aufrufe, unabhängig von der Zahl der Konten. Gespeichert wird im Browser nichts.

**Rollen** (`/verwaltung/rollen`): zeigt jede Rolle mit Name, Kennung und ihren Rechten; Kern-Rechte mit Bezeichnung, Modul-Rechte mit dem Namen aus dem Manifest (sonst und bei Rechten entfernter Module die Kennung), `admin` mit dem Kennzeichen „Eingebaut – alle Rechte“ und „Alle Rechte, auch die künftig installierter Module“. Die Seite liest dafür Rollen, Katalog mit `groups` und die eigenen Rollen (`GET /api/v1/roles?principal=`). Ohne `core.roles.read` steht dort „Dafür fehlt dir die Berechtigung“, wie auf den Konten ohne `core.accounts.read`. Oben verlinkt sie die Hilfe [Rollen und Rechte](hilfe/de/rollen.md).

Mit `core.roles.write` kommen „Rolle anlegen“ und je eigener Rolle „Rechte bearbeiten“, „Umbenennen“ und „Löschen“ dazu; `admin` bleibt immer nur lesend. Ohne das Recht ist die Seite nur zu lesen. Auf den Karten stehen die Kern-Rechte mit ihrem Kurztitel (`roles.rightShort.*`).

- **Eigene Rechte** wie auf den Konten: bei `admin` alles, sonst die Vereinigung der Rechte der eigenen Rollen, soweit sie im Katalog stehen (wie `grantsOf` im Kern). Das deckt auch Modul-Rechte ab, die `GET /api/v1/me/rights` nicht liefert.
- **Rollen-Editor** als eigene Seite (`web/app/src/pages/role-edit.tsx`): `/verwaltung/rollen/neu` zum Anlegen, `/verwaltung/rollen/<Kennung>` zum Bearbeiten (die Rolle mit der Kennung `neu` unter `/verwaltung/rollen/neu?bearbeiten`); beide brauchen `core.roles.write`. Ein Formular in drei Schritten, kein Assistent, deshalb „Zurück“, „Weiter“ und „Abbrechen“ statt „Später“/„Jetzt nicht“; „Abbrechen“ fragt bei ungespeicherten Änderungen nach. **1. Name:** beim Anlegen auch die Kennung, aus dem Namen vorgeschlagen (Kleinbuchstaben, ä→ae, ö→oe, ü→ue, ß→ss, andere Akzente fallen weg, alles andere wird `-`; führende Ziffern wandern ans Ende, „2. Vorsitz“ → `vorsitz-2`; höchstens 32 Zeichen, nie `rights`), bis zum Speichern änderbar, danach fest. **2. Rechte:** je Bereich („Verein (Kern)“ und je Modul mit dem Modulnamen in der aktuellen Sprache, sonst `en`, sonst Kennung) ein zugeklappter Abschnitt, per Tastatur auf- und zuklappbar (`aria-expanded`), im Kopf „N von M ausgewählt“; eine Änderung des Zählers wird angesagt. Je Recht stehen Titel und Erklärung (Kern: `roles.rightShort.*` und `roles.right.*`; Modul: der Name aus `provides.right_names` und die Kennung) und bei Voraussetzungen „Benötigt: …“. Ankreuzen wählt die Voraussetzungen mit (transitiv, `web/app/src/lib/roles.ts`); wer eine Voraussetzung abwählt, die angekreuzte Rechte brauchen, wird gefragt und kann diese mit abwählen oder abbrechen. Hat eine gespeicherte Rolle Lücken, ergänzt der Editor sie beim Öffnen und sagt es. **3. Zusammenfassung:** Name, Kennung und die Rechte je Bereich, automatisch ergänzte markiert, dann „Speichern“ (`POST`, beim Bearbeiten `PUT …/rights` und bei geändertem Namen `PATCH`). Gespeicherte Rechte außerhalb des Katalogs stehen nur lesend unter „Rechte entfernter Module“ und werden beim Speichern unverändert mitgeschickt. Die Seitenhülle (`components/editor-page.tsx`) ist die eine Stelle für eine spätere Bedingung wie „nur am Computer“.
- **Gegen Rechteausweitung** (nur Erklärung, entscheiden tut der Kern): Rechte, die man selbst nicht hat, sind ausgegraut (`disabled`) mit dem Grund „Du hast dieses Recht selbst nicht“ daneben; `admin` darf jedes Recht vergeben, auch `core.mcp.use`. Rechte bearbeiten, Umbenennen und Löschen sind bei Rollen mit Rechten, die man nicht hat, deaktiviert und nennen den Grund – der Kern verlangt dafür alle Rechte der Rolle (`mayManage`).
- **Umbenennen**: kleiner Dialog mit dem Namen (`PATCH`).
- **Löschen**: Rückfrage (Fokus auf „Abbrechen“) mit der Zahl der Konten, die die Rolle haben (`GET …/principals`, nur die Zahl wird gezeigt), und dem Hinweis, dass diese Konten ihre Rechte verlieren, wenn keine andere Rolle sie gibt. Bei einer eigenen Rolle warnt ein zusätzlicher Hinweis; nach dem Löschen lädt die Seite eigene Rollen und Rechte neu (ebenso nach jeder Änderung einer eigenen Rolle).
- **Bestätigung**: Alle Schreibaufrufe laufen über `useReauth`; `403 reauth_required` öffnet die Bestätigung wie auf den Konten, danach wird der Aufruf einmal wiederholt. Abbrechen ändert nichts.
- **Fehler** über i18n, nie als Code: `409 exists` am Feld Kennung (zurück zu Schritt 1), `400 invalid` je Feld (`unknown_right` lädt den Katalog neu, `missing_requirement` bittet, die Auswahl zu prüfen), `403 forbidden` („Niemand vergibt mehr, als er selbst hat“), `404` („Diese Rolle gibt es nicht mehr“, die Liste wird neu geladen), `409 builtin`, sonst ein allgemeiner Fehler mit „Erneut versuchen“.

Im Browser wird nichts gespeichert. Zuweisen und Entziehen bleiben auf der Kontenseite.

## API

Alle Pfade unter `/api/v1/roles`. Lesen (`GET`) braucht `core.roles.read`, alles andere `core.roles.write`. Das Recht wird vor allem anderen geprüft; ohne Anmeldung kommt `401`, ohne Recht `403`. Schreibende Aufrufe brauchen danach eine frische Bestätigung (siehe oben), sonst `403 reauth_required`. Antworten werden nicht zwischengespeichert (`Cache-Control: no-store`). Anfragen mit Inhalt brauchen `Content-Type: application/json`, sind höchstens 16 KiB groß und dürfen nur die genannten Felder enthalten.

| Aufruf | Ergebnis |
|--------|----------|
| `GET /api/v1/roles` | alle Rollen `{"roles": [...]}`, nach `id` sortiert |
| `GET /api/v1/roles?principal=<principal>` | die Rollen, die diese Person heute hat, direkt und über Gruppen; je Rolle zusätzlich `origins`: `["direct"]`, `["group:<id>"]` oder beides |
| `POST /api/v1/roles` `{"id", "name", "rights": [...]}` | `201` mit der neuen Rolle, `Location`-Header |
| `GET /api/v1/roles/rights` | Rechtekatalog `{"rights": [...], "groups": [...]}`, siehe unten |
| `GET /api/v1/roles/{id}` | eine Rolle |
| `PATCH /api/v1/roles/{id}` `{"name"}` | umbenannte Rolle |
| `DELETE /api/v1/roles/{id}` | `204`; Rechte und Zuweisungen der Rolle werden mit gelöscht |
| `PUT /api/v1/roles/{id}/rights` `{"rights": [...], "confirm_reach"?: N}` | Rolle mit genau diesen Rechten; `confirm_reach` siehe [Rollen über Gruppen](#rollen-über-gruppen) |
| `GET /api/v1/roles/{id}/principals` | Personen mit dieser Rolle `{"principals": [...]}` |
| `PUT /api/v1/roles/{id}/principals/{principal}` | `204`, Rolle zugewiesen (mehrfach aufrufbar) |
| `DELETE /api/v1/roles/{id}/principals/{principal}` | `204`, Rolle entzogen (mehrfach aufrufbar) |
| `GET /api/v1/roles/{id}/groups` | Gruppen, an die die Rolle gebunden ist: `{"groups": [{"group_id", "kind", "reach"}]}`, siehe [Rollen über Gruppen](#rollen-über-gruppen) |
| `PUT /api/v1/roles/{id}/groups/{group}` optional `{"confirm_reach": N}` | `204`, Rolle an die Gruppe gebunden (mehrfach aufrufbar) |
| `DELETE /api/v1/roles/{id}/groups/{group}` | `204`, Bindung gelöst (mehrfach aufrufbar) |

Eine Rolle in der Antwort:

```json
{
  "id": "kassenwart",
  "name": "Kassenwart",
  "builtin": false,
  "rights": ["core.members.read", "core.members.write"],
  "created_at": "2026-10-22T09:30:00Z",
  "updated_at": "2026-10-22T09:30:00Z"
}
```

Bei `admin` ist `builtin` `true` und `rights` leer, weil die Rolle alle Rechte implizit hat.

**Rechtekatalog.** `rights` ist die Liste aller Kennungen wie bisher (`vos` und `stand` lesen sie). `groups` ordnet dieselben Rechte in Katalogreihenfolge nach Herkunft: zuerst der Kern (`"module": "core"`, ohne `name`), dann je Modul mit Rechten dessen Kennung, der Modulname aus dem Manifest und je Recht der Name aus `provides.right_names`. `name` fehlt, wenn es keinen gibt. `requires` nennt je Recht seine direkten [Voraussetzungen](#rechtemodell) (Kern aus `access.Requires`, Modul aus `provides.right_requires`), immer als Array, `[]` ohne welche.

```json
{
  "rights": ["core.members.read", "…", "imkerei.staende.lesen"],
  "groups": [
    {"module": "core", "rights": [{"id": "core.members.read"}, "…"]},
    {"module": "imkerei", "name": {"de": "Imkerei", "en": "Beekeeping"},
     "rights": [{"id": "imkerei.staende.lesen", "name": {"de": "Stände und Völker ansehen", "en": "View apiaries and hives"}}]}
  ]
}
```

Fehler kommen als `{"error": "<code>", "fields": {...}}`; `fields` gibt es nur bei `invalid`. Fehlermeldungen wiederholen nie, was eingegeben wurde.

| Status | `error` | Bedeutung |
|--------|---------|-----------|
| 400 | `invalid` | ungültige Eingabe; `fields` nennt je Feld einen Code, siehe unten |
| 400 | `invalid_body` | kein gültiges JSON-Objekt, unbekanntes Feld, falscher Typ oder Daten nach dem Objekt |
| 400 | `admin_not_allowed` | `admin` lässt sich nicht an eine Gruppe binden |
| 401 | `unauthenticated` | nicht angemeldet |
| 403 | `forbidden` | angemeldet, aber ohne das nötige Recht (`rights` nennt es), oder Rechteausweitung (ohne `rights`, siehe [Antwort bei fehlendem Recht](#antwort-bei-fehlendem-recht)) |
| 403 | `reauth_required` | schreibender Aufruf ohne Bestätigung mit Passkey oder Code in den letzten 10 Minuten |
| 404 | `not_found` | Rolle oder Gruppe gibt es nicht (auch bei einer Kennung im Pfad, die nicht dem Format entspricht) |
| 409 | `exists` | Kennung schon vergeben |
| 409 | `builtin` | eingebaute Rolle kann nicht geändert werden |
| 409 | `last_admin` | letzte Person mit `admin` |
| 409 | `confirmation_required` | ein sensibles Recht käme über eine Regelgruppe; die Antwort nennt `reach`, die Zahl, die als `confirm_reach` mitkommen muss |
| 413 | `too_large` | Inhalt größer als 16 KiB |
| 415 | `unsupported_media_type` | Inhalt nicht als `application/json` gesendet |
| 500 | `internal` | Fehler im Kern, z. B. in der Datenbank; nichts wurde geändert, Einzelheiten stehen nur im Server-Log |

| Code | Feld | Bedeutung |
|------|------|-----------|
| `required` | `id`, `name` | fehlt oder leer |
| `invalid` | `id`, `principal` | entspricht nicht dem Format (siehe „Eigene Rollen“ und „Personen“) |
| `reserved` | `id` | `rights` ist für den Pfad des Rechtekatalogs reserviert |
| `too_long` | `name` | mehr als 64 Zeichen |
| `invalid_chars` | `name` | enthält Steuerzeichen, Zeilentrenner oder unsichtbare Formatzeichen; die Verbinder U+200C und U+200D sind erlaubt |
| `unknown_right` | `rights` | mindestens ein Recht steht nicht im Katalog |
| `missing_requirement` | `rights` | einem Recht fehlt eine [Voraussetzung](#rechtemodell), und diese Lücke hatte die gespeicherte Rolle nicht (beim Anlegen: jede Lücke) |
| `unknown_account` | `principal` | beim Zuweisen: zu dieser Kennung gibt es kein Konto |
| `account_disabled` | `principal` | beim Zuweisen: das Konto ist gesperrt |
| `member_leaving` | `principal` | beim Zuweisen: für das Mitglied des Kontos ist ein Austritt eingetragen |
| `too_many` | `group` | beim Binden: die Gruppe gibt schon 10 Rollen |
| `confirmation_required` | `rights` | nur bei vorgeschlagenen Rollen: ein sensibles Recht käme über eine Regelgruppe, das lässt sich dort nicht bestätigen (der Transport bestätigt mit `confirm_reach`, siehe [Transport](#transport)) |

**Reihenfolge der Prüfungen.** Zuerst prüft der Handler das Recht (`401`/`403`), bei schreibenden Aufrufen dann die frische Bestätigung (`403 reauth_required`), dann Format und Inhalt der Anfrage (`415`, `413`, `400`). Danach gilt im Dienst: Eingaben (`400`) → Rolle vorhanden (`404`) → eingebaute Rolle (`409 builtin`) → Rechteausweitung (`403`) → letzte Administration (`409 last_admin`). Drei Ausnahmen:

- **Anlegen** (`POST /api/v1/roles`): Die Rechteausweitung (`403`) wird **vor** der Frage geprüft, ob die Kennung schon vergeben ist (`409 exists`). So erfährt niemand, der die Rolle nicht anlegen dürfte, welche Kennungen es gibt.
- **Rechte setzen** (`PUT …/rights`): `unknown_right` (`400`) wird erst nach der Rollensuche geprüft, weil bereits gespeicherte Rechte entfernter Module stehen bleiben dürfen.
- **Zuweisen** (`PUT …/principals/{principal}`): Format der Kennung (`400 invalid`) → Rolle vorhanden (`404`) → Rechteausweitung (`403`) → Konto vorhanden (`400 unknown_account`) → nicht gesperrt (`400 account_disabled`) → kein Austritt eingetragen (`400 member_leaving`). Wer die Rolle nicht zuweisen darf, erfährt so nicht, welche Konten es gibt.

### Eigene Rechte: `GET /api/v1/me/rights`

Die Kern-Rechte des angemeldeten Kontos, für die Oberfläche: `{"admin": false, "rights": ["core.members.read"], "roles": [{"id": "trainer", "origins": ["group:<id>"]}]}`. Rechte und Rollen zählen direkte Rollen und Rollen über Gruppen; `roles` nennt je Rolle die Herkunft wie `GET /api/v1/roles?principal=`. `rights` ist sortiert und enthält nur Kern-Rechte (`core.*`), nie Modul-Rechte; bei `admin` ist `admin` `true` und `rights` enthält alle Kern-Rechte. Der Aufruf braucht nur eine Anmeldung, kein Recht: `GET /api/v1/roles?principal=` verlangt `core.roles.read`, damit könnte ein Konto mit nur `core.members.read` seine eigenen Rechte nicht lesen. Ohne Anmeldung `401 unauthenticated`, andere Methoden `405`. Die Antwort trägt `Cache-Control: no-store` und **keine** CORS-Header, auch nicht für Modul-Hosts: Module können sie nicht lesen. Lesezugriffe werden nicht protokolliert.

## Vorgeschlagene Rollen aus Modulen

Ein Modul kann im Manifest Rollen vorschlagen (`provides.role_hints`, siehe [Pflicht-Endpunkte](../sdk/pflicht-endpunkte.md#vorgeschlagene-rollen-optional)), etwa die Imkerei „Imker“, „Imkerei ansehen“ und „Imkerei-Helfer“ (nur `imkerei.helfen`, für Mitglieder, die nur bei anderen mithelfen). Vorbild sind Home-Assistant-Add-ons und das YunoHost-Manifest: Die App erklärt, die Administration bestätigt bei der Installation.

- **Wo:** Im Dialog *Modul hinzufügen* und im Update-Dialog unter *Verwaltung → Module* steht unter den Berechtigungen der Abschnitt „Vorgeschlagene Rollen“. Jede Zeile hat ein Kontrollkästchen. Eine neue Rolle ist vorausgewählt; eine bestehende Rolle zu **ergänzen** ist hervorgehoben, nicht vorausgewählt und sagt, für wie viele Personen es wirkt („Rolle *X* bekommt zusätzlich 2 Rechte – wirkt für 3 Personen“). Eine Rolle, die schon alle Rechte hat, erscheint nicht. Nichts auszuwählen heißt: ohne Rollen fortfahren.
- **Wann:** erst wenn der Auftrag `install` oder `update` erfolgreich war, in einem eigenen Aufruf (`POST /api/v1/modules/{id}/role-hints`, siehe [Supervisor-Schnittstelle](supervisor-schnittstelle.md#vorgeschlagene-rollen)) mit frischer Bestätigung. Scheitert er, bleibt das Modul installiert; die Seite meldet es mit einem Link hierher. Hat sich eine Rolle inzwischen geändert oder schlägt das Modul nach einem Update andere Rechte vor als gezeigt (`409 changed`), zeigt die Seite die Vorschläge mit dem neuen Stand noch einmal.
- **Gleiche Regeln wie von Hand:** Wie beim [Transport](#transport) wendet der Kern alles in einer Transaktion mit `ApplyDefinitions` an, mit der bestätigenden Person als Handelnder: Sie darf eine Rolle nur anlegen oder ergänzen, wenn sie danach alle ihre Rechte selbst hat (Regeln 3 und 4 unter [Schutz vor Rechteausweitung](#schutz-vor-rechteausweitung)); wer das nicht erfüllt, sieht die Zeile deaktiviert mit Begründung. Name und Rechte nimmt der Kern aus dem gespeicherten Manifest, nie aus der Anfrage; Vorschläge enthalten nur Rechte des Moduls selbst. Zuweisungen und eingebaute Rollen ändern sich nie.
- **Voraussetzungen:** `missing` nennt neben den vorgeschlagenen Rechten auch deren [Voraussetzungen](#rechtemodell), die der Rolle fehlen; die Übernahme gibt sie mit, damit „ergänzen“ keine neue Lücke erzeugt. Die Vorschläge eines gültigen Manifests enthalten ihre Voraussetzungen ohnehin selbst.
- **Wer zählt:** `holders` ist die Zahl der Konten mit der Rolle, direkt oder über eine Gruppe (`HolderCounts`), jedes Konto einmal; Geltungsbereiche kommen mit Teil 4 der [Vereinsstruktur](konzept-vereinsstruktur.md).
- **Sensible Rechte:** Bekäme eine Rolle, die an eine Regelgruppe gebunden ist, `core.roles.write` oder ein `core.accounts.*`-Recht neu, lehnt die Übernahme ab (`confirmation_required`); bestätigen lässt sich das im Rollen-Editor mit der Reichweite (siehe [Rollen über Gruppen](#rollen-über-gruppen)) und beim Transport mit `confirm_reach` unter `role:<id>`. Vorschläge von Modulen enthalten nur Rechte des Moduls und treffen das nie.

## Gruppen

Gruppen fassen Mitglieder zusammen (Teil 2 der [Vereinsstruktur](konzept-vereinsstruktur.md)). Es gibt zwei feste Arten, die sich nicht ineinander umwandeln lassen:

- **Von Hand** (`kind: "manual"`): Mitglieder werden einzeln aufgenommen und entfernt, etwa „Übungsleiter“. An einem Tag zählen nur Mitglieder, die dann noch Mitglied sind (wie der Status des Mitglieds); der Eintrag eines ausgetretenen Mitglieds bleibt, ein zurückgenommener Austritt macht es wieder zum Mitglied der Gruppe.
- **Per Regel** (`kind: "rule"`): Die Regel hat 1–20 Zeilen aus Abteilung, „mit Unterabteilungen“ (`subtree`) und optional einer Beitragsart der Abteilung (dann ohne `subtree`). Ein Mitglied gehört an einem Tag dazu, wenn mindestens eine Zeile passt, also eine an diesem Tag wirksame [Zugehörigkeit](abteilungen.md) besteht. Die Mitglieder werden bei jedem Abruf berechnet, nie gespeichert: Eine neue Zugehörigkeit, ein Wechsel der Beitragsart oder das Verschieben einer Abteilung wirken sofort.

Name (1–64 Zeichen, eindeutig ohne Groß-/Kleinschreibung) und Kurzschlüssel (`a-z`, `0-9`, `-`, eindeutig, sonst aus dem Namen vorgeschlagen) wie bei Abteilungen; höchstens 200 Gruppen. An eine Gruppe lassen sich Rollen binden, siehe [Rollen über Gruppen](#rollen-über-gruppen). Die Oberfläche (Teil 2b) liegt unter **Verwaltung → Struktur → Gruppen** (`/verwaltung/gruppen`, Hilfe [Gruppen](hilfe/de/gruppen.md)).

| Aufruf | Recht | Ergebnis |
|--------|-------|----------|
| `GET /api/v1/groups` | `core.groups.read` | `{"groups": [{"id", "key", "name", "kind", "rule", "count"}]}`, nach Name sortiert; `rule` ist `null` bei Gruppen von Hand, sonst `[{"department_id", "subtree", "fee_type_id"}]`; `count` = Mitglieder heute |
| `POST /api/v1/groups` `{"name", "key"?, "kind", "rule"?}` | `core.groups.write` | `201` mit der Gruppe |
| `PATCH /api/v1/groups/{id}` `{"name"?, "key"?, "rule"?}` | `core.groups.write` | geänderte Gruppe; `kind` darf nur die bisherige Art wiederholen (`400`, `fields.kind = fixed`), `rule` nur bei Regelgruppen |
| `DELETE /api/v1/groups/{id}` | `core.groups.write` | `204`; Regel, Einträge und Bindungen an Rollen werden mit gelöscht (`group.delete` nennt die Rollen in `role_ids`); mit gebundenen Rollen nur, wenn man jede davon verwalten darf, sonst `403 forbidden` |
| `GET /api/v1/groups/{id}` | `core.groups.read` | die Gruppe wie in der Liste, dazu `role_ids`: die Kennungen der an sie gebundenen Rollen (keine Personendaten) |
| `GET /api/v1/groups/{id}/members?on=YYYY-MM-DD` | `core.groups.read` | `{"on", "members": [{"id", "given_name", "family_name", "source"}]}` am Tag `on` (Standard heute), nach Nachname und Vorname; `source` ist `manual` oder `rule` |
| `POST /api/v1/groups/{id}/members` `{"member_id"}` | `core.groups.write` | `204` (mehrfach aufrufbar); bei einer Regelgruppe `409 rule_group`; unbekanntes Mitglied `400` mit `fields.member_id = unknown`, ausgetretenes `left` |
| `DELETE /api/v1/groups/{id}/members/{mid}` | `core.groups.write` | `204`, Eintrag sofort gelöscht; bei einer Regelgruppe `409 rule_group` |
| `GET /api/v1/members/{id}/groups?on=YYYY-MM-DD` | `core.groups.read` | `{"on", "groups": [{"id", "key", "name", "kind"}]}`: die Gruppen des Mitglieds an dem Tag |
| `POST /api/v1/groups/preview` `{"rule"}` | `core.groups.write` | `{"count"}`: wie viele Mitglieder die Regel heute ergäbe, ohne zu speichern. Die Regel wird wie bei `POST /api/v1/groups` geprüft (`400 invalid` mit denselben Feldcodes), ausgewertet wie `MembersOf`; es wird nichts geschrieben und nichts protokolliert. Nur eine Zahl, keine Kennungen oder Namen; weil schon eine kleine Zahl etwas über Einzelne verrät, braucht sie `write` statt `read` |

Jeder Aufruf braucht `core.groups.read`, jeder schreibende zusätzlich `core.groups.write`; beides wird geprüft, bevor Pfad oder Inhalt gelesen werden. Fehler wie bei den [Abteilungen](abteilungen.md): `400 invalid` mit `fields` (Regelzeilen als `rule.<n>.department_id`, `rule.<n>.fee_type_id`, `rule.<n>.subtree`, eine doppelte Zeile als `rule.<n> = duplicate`), `404 not_found`, `409 exists` mit `fields.name` bzw. `fields.key`, `409 rule_group`. Eine Abteilung oder Beitragsart, die eine Regel nennt, lässt sich nicht löschen (`409 in_use`, Grund `group_rules`). Inhalt höchstens 16 KiB, `Cache-Control: no-store`.

Im Kern geht jede Änderung über `groups.Service` (eine Funktion je Art) mit einem Wächter (`SetGroupGuard`) in derselben Transaktion; dort prüft Teil 3 die Rechteausweitung (`rolereach.Checker.GroupGuard`). `groups.MembersOf` und `groups.GroupsOfMember` werten die Gruppen für einen Tag aus; die Vorschau (`Service.Preview`) und der Filter der Mitgliederliste (`GET /api/v1/members?group=`, siehe [Mitglieder](mitglieder.md)) nutzen dieselbe Auswertung.

**Navigation.** Abteilungen und Gruppen teilen sich in der Navigation der Verwaltung das Ziel **Struktur** (die Leiste ab 600 px hat nach Material 3 höchstens sieben Ziele); beide Seiten verlinken sich über Reiter, die Startseite der Verwaltung hat je eine Kachel. Wer nur eines der beiden sehen darf, kommt über „Struktur“ direkt dorthin und sieht keine Reiter.

## Rollen über Gruppen

Teil 3 der [Vereinsstruktur](konzept-vereinsstruktur.md): Eine Rolle lässt sich an eine [Gruppe](#gruppen) binden, etwa „Übungsleiter“ an die Regelgruppe „Übungsleiter Fußball“. Dann hat jedes **berechtigte Konto** eines Mitglieds, das heute in der Gruppe ist, die Rolle. Gespeichert wird nur die Bindung (Tabelle `role_group_assignments`), nie wer die Rolle dadurch hat: Der Kern berechnet es bei jeder Prüfung neu, mit derselben Auswertung wie die Gruppen (`groups.GroupsOfMember`). Vorbild hitobito: Rechte kommen über Rollen, die Gruppenzugehörigkeit löst sie aus.

- **Berechtigtes Konto** (Entscheidung 2026-11-19): ein reguläres Konto (`kind = 'regular'`), nicht gesperrt, dessen Mitglied nicht gelöscht ist. Rollen über Gruppen enden **am Austrittstag**, wie direkte Rollen und wie die Gruppenzugehörigkeit selbst, nicht schon beim Eintragen des Austritts: Am Tag `d` zählt das Mitglied, wenn kein Austrittsdatum eingetragen ist oder `d` davor liegt. Am Austrittstag sperrt der tägliche Lauf das Konto (`auth.LockLeftMembers`), die Rollen über Gruppen fallen ohnehin weg. Konten ohne Mitglied und Gäste bekommen Rollen nur direkt.
- **Herkunft.** `GET /api/v1/roles?principal=`, `GET /api/v1/me/rights` und die [Auskunft](datenschutz/auskunft.md) nennen je Rolle `origins`: `direct` und/oder `group:<id>`. Module sehen Rollen über Gruppen wie direkte, im [Rollenverzeichnis](datenschutz/rollenverzeichnis.md) und in den Rechten bei der Anmeldung, aber nie Gruppen oder Herkunft.
- **Nie `admin`.** `admin` lässt sich nicht binden (`400 admin_not_allowed`, dahinter Trigger der Migration 0044). Darum ändert sich an [Immer ein Admin](#immer-ein-admin) nichts: Der View `effective_admins` liest nur direkte Zuweisungen.
- **Binden und Lösen** (`PUT`/`DELETE /api/v1/roles/{id}/groups/{group}`, `core.roles.write` mit frischer Bestätigung): nach denselben Regeln wie Zuweisen und Entziehen, also nur, wer alle Rechte der Rolle selbst hat (sonst `403 forbidden` ohne `rights`). Unbekannte Rolle oder Gruppe `404`, höchstens 10 Rollen je Gruppe (`400`, `fields.group = too_many`). Eine Bindung wird nie geändert, nur angelegt und gelöscht (Trigger). Löschen von Rolle oder Gruppe löscht die Bindung mit.
- **Reichweite.** `GET /api/v1/roles/{id}/groups` nennt je Gruppe `kind` und `reach`: die Zahl der berechtigten Konten, deren Mitglied heute oder an einem späteren Tag in der Gruppe ist. Nur die Zahl, nie wer.
- **Hervorgehobene Bestätigung.** Hat die Rolle `core.roles.write` oder ein `core.accounts.*`-Recht und ist die Gruppe eine **Regel**gruppe, verlangt das Binden `{"confirm_reach": N}` mit genau der aktuellen Reichweite, sonst `409 {"error": "confirmation_required", "reach": N}`. Dasselbe gilt für `PUT …/rights`, wenn ein solches Recht neu an eine Rolle kommt, die an eine Regelgruppe gebunden ist; `reach` zählt dann die Konten über alle Gruppen der Rolle. Grund: Eine Regel wächst, ohne dass jemand eine Person auswählt. Transport und vorgeschlagene Rollen können das nicht bestätigen und lehnen ab (`confirmation_required`).

**Schutz vor Rechteausweitung über Datenpflege.** Wer eine Rolle nicht direkt vergeben dürfte, kann sie auch über Datenpflege nicht auslösen. Jeder der Wege aus [Abschnitt 6 des Konzepts](konzept-vereinsstruktur.md#6-schnittstellen-und-pflichten-kern-intern) prüft in seiner schreibenden Transaktion (Paket `core/internal/rolereach`), dass die handelnde Person jede Rolle, die ein Konto **neu erreicht**, nach den Regeln von `role.assign` vergeben dürfte. Sonst `403 forbidden` ohne `rights`, und die ganze Transaktion wird zurückgerollt. Im Zweifel lehnt der Kern ab: Ein Fehler bei der Berechnung lässt die Änderung scheitern, und eine Rechteprüfung, deren Berechnung scheitert, gibt nichts frei.

- **Erreicht** ist eine Rolle, wenn das Mitglied an **irgendeinem Tag ab heute** in einer ihrer Gruppen ist, nicht nur heute. Betrachtet werden heute, jeder spätere Beginn und jeder Tag nach dem Ende einer Zugehörigkeit; ab dem Austrittstag nichts mehr. So wird eine Zugehörigkeit, die erst nächsten Monat beginnt, schon beim Eintragen geprüft. *Wirksam* (für Rechteprüfungen) ist eine Rolle nur an den Tagen, an denen das Mitglied in der Gruppe ist.
- **Neu** heißt: nachher erreicht, vorher nicht. Wer jede erreichte Rolle vergeben darf, braucht keinen Vergleich.

| Weg | Was geprüft wird |
|-----|------------------|
| 1, 4: Zugehörigkeit anlegen, ändern, löschen, Beitragsart wechseln, neues Mitglied mit Abteilung, Import | Vorher/nachher je berechtigtem Konto des Mitglieds (Wächter `SetMembershipGuard`); Mitglied ohne Konto oder mit gesperrtem Konto: nichts |
| 2: Abteilung verschieben oder löschen, Beitragsart löschen | Der Stand vorher ist nach dem Schreiben unbekannt, deshalb vorsichtig: jede Rolle, die an eine Regelgruppe gebunden ist, deren Regel eine Abteilung auf dem alten oder neuen Weg nach oben nennt (`SetStructureGuard`) |
| 3: Austritt eintragen, ändern, zurücknehmen | Wer ihn einträgt oder ändert, muss jede Rolle über Gruppen verwalten dürfen, die das Konto bis zum Austrittstag erreicht, vorher oder nachher (die Person selbst und der Kern ausgenommen, wie bei direkten Rollen); was erst durch ein späteres Datum oder das Zurücknehmen erreicht wird, muss jede handelnde Person vergeben dürfen. Geprüft wird in der Transaktion, die das Datum schreibt (`SetLeaveCheckTx`), mit dem alten Datum als Stand vorher; eine gleichzeitig geschriebene Zugehörigkeit rutscht so nicht durch. Eine Änderung des Eintrittsdatums ändert nichts Erreichtes |
| 5: Gruppe von Hand ändern, Regel ändern, Gruppe löschen | Aufnahme und neue Regel vorher/nachher je berechtigtem Konto (`SetGroupGuard`); Entfernen ist frei; Löschen einer Gruppe mit gebundenen Rollen nur, wer jede davon verwalten darf |
| 6: Einladung erzeugen und einlösen, Konto entsperren, Konto an ein Mitglied binden, Konto löschen und neu einladen | Die einladende bzw. entsperrende Person muss **alle** Rollen vergeben dürfen, die das Mitglied über Gruppen erreicht. Beim Einlösen prüft der Kern erneut gegen die einladende Person (`invitations.invited_by`); ist sie gelöscht oder die Einladung älter als Migration 0044, gilt das wie „darf keine Rolle vergeben“. Scheitert das, `409 invite_rights_changed`, es entsteht kein Konto. Meldet die eingeladene Person diesen Fehler: Gruppen prüfen und neu einladen |
| 7: Rolle binden, Rechte einer gebundenen Rolle erweitern, Transport, vorgeschlagene Rollen | Regeln von Zuweisen bzw. Rechte setzen (wer erweitert, muss die Rolle danach verwalten dürfen), dazu die hervorgehobene Bestätigung |

**Oberfläche** (Teil 3-ii, Hilfe [Rollen über Gruppen](hilfe/de/rollen.md#gruppen)). Sie gewährt nichts; Rechte, Eskalationsschutz, frische Bestätigung und Reichweite prüft der Kern.

- **Rollen-Editor** (`pages/role-edit.tsx`, `components/role-groups.tsx`): Im Schritt „Rechte“ steht beim Bearbeiten einer bestehenden Rolle außer `admin` ein zugeklappter Bereich „Gruppen“, der bei „Alle aufklappen“ mitzählt. Er listet die Bindungen aus `GET …/groups` mit Art, „wirkt für N Personen“ (`reach`) und Link zur Gruppe; die Namen kommen aus `GET /api/v1/groups`. „Gruppe hinzufügen“ (Auswahl ohne schon gebundene Gruppen) und „Lösen“ (mit Rückfrage) laufen über `useReauth`, gelten sofort und laden die Bindungen neu. Ohne `core.groups.read` zeigt der Bereich nur die Zahl der Bindungen und einen Hinweis, Binden gibt es dann nicht. `admin_not_allowed`, `forbidden`, `not_found` und `fields.group = too_many` haben eigene Texte. Neue Rollen bekommen Gruppen erst nach dem ersten Speichern.
- **Hervorgehobene Bestätigung** (`components/reach-confirm-dialog.tsx`, `useReachConfirm`): Antwortet der Kern auf Binden oder `PUT …/rights` mit `409 confirmation_required`, öffnet sich ein modaler Dialog in `error-container` mit „Diese Rolle wirkt dann für N Personen“, den sensiblen Rechten der Rolle und den Knöpfen „Für N Personen freigeben“ und „Abbrechen“ (Fokus). Bestätigen schickt dieselbe Anfrage mit `confirm_reach` aus der 409-Antwort, nie mit einer Zahl des Clients; ein neues 409 zeigt die neue Zahl. Abbrechen schickt nichts. Eine Vorab-Rückfrage im Client gibt es nicht.
- **Herkunft** (`components/role-origins.tsx`): alle wirksamen Rollen eines Kontos aus `GET /api/v1/roles?principal=` mit „direkt“, „über Gruppe X“ (Link, nur mit `core.groups.read`, sonst „über eine Gruppe“) oder beidem. Auf der Kontenseite ein Aufklapper je Konto, der erst beim Öffnen lädt; auf der Mitgliedsseite unter „Zugang zur Verwaltung“ offen, wenn ein Konto besteht. Beides nur mit `core.roles.read`. Die Rollen-Chips bleiben die direkten Rollen. Hat ein Konto eine direkte Rolle auch über eine Gruppe und ist die Herkunft geladen, sagt die Rückfrage vor dem Entziehen, dass sie über die Gruppe bleibt. Die Herkunft lebt nur im Zustand der Seite, nie in `localStorage` oder Logs.
- **Gruppenseite** (`pages/admin-group.tsx`): „Rollen dieser Gruppe“ aus `role_ids` von `GET /api/v1/groups/{id}`, mit `core.roles.read` als Namen mit Link, sonst als Zahl; nur lesend. Auf dem Handy sperrt der Bereich `groups` bei Gruppen mit Rolle Regel, Mitglieder und Löschen ([Nur am Computer](nur-am-computer.md)).
- **Transport**: `confirmation_required` als Ablehnung im Plan und als Fehler beim Anwenden mit eigenem Text und Hilfe-Link `rollen#gruppen`.

**Messung.** Kein Cache: Jede Rechteprüfung berechnet die Gruppen des Mitglieds neu. Gemessen nach [Tests unter Last](tests-unter-last.md#rollen-über-gruppen-hasright) mit 5 000 Mitgliedern, 200 Abteilungen und 50 Regelgruppen: rund 0,17–0,21 ms je `HasRight` mit Bindungen, rund 8 µs ohne. Das ist unkritisch.

## Prüfprotokoll

Jede Änderung landet in derselben Transaktion im [Prüfprotokoll](datenschutz/pruefprotokoll.md). Eine abgelehnte oder gescheiterte Änderung und ein Aufruf ohne Wirkung (Rolle schon zugewiesen, gleicher Name) erzeugen keinen Eintrag.

| Aktion | Ziel | Details |
|--------|------|---------|
| `role.create` | `role/<id>` | – (dazu je Recht ein `role.right_grant`); aus [vorgeschlagenen Rollen](#vorgeschlagene-rollen-aus-modulen) `source`: `module_hint`, `module`: Modul-ID, ebenso bei `role.right_grant` |
| `role.rename` | `role/<id>` | – (der Name wird nicht protokolliert) |
| `role.delete` | `role/<id>` | `assignments`: Anzahl der entfallenen Zuweisungen |
| `role.right_grant`, `role.right_revoke` | `role/<id>` | `right`: je geändertem Recht ein Eintrag |
| `role.assign`, `role.unassign` | `principal/<id>` | `role`: Kennung der Rolle; beim Löschen einer Rolle zusätzlich `reason`: `role_deleted` |
| `role.group_bind`, `role.group_unbind` | `role/<id>` | `group`: Kennung der Gruppe. Fallen Bindungen weg, weil die Gruppe gelöscht wird, nennt `group.delete` sie in `role_ids` (bei vielen auch `role_ids_2` …); löscht man die Rolle, steht `role.delete` |

Weil Zuweisungen die Person als Ziel haben, findet eine Auskunft nach Art. 15 DSGVO sie über `ListBySubject`. Wird eine Rolle gelöscht, schreibt der Kern vor `role.delete` für jede Person, die sie hatte, ein `role.unassign` mit `reason: role_deleted`; so zeigt die Auskunft auch dieses Ende einer Zuweisung.

## Verarbeitungsverzeichnis: Rollenzuweisungen

**Zweck:** Zugriffssteuerung: Nur wer eine passende Rolle hat, darf Daten des Vereins lesen oder ändern (Art. 32 DSGVO).

**Betroffene:** Personen mit Zugang zur Verwaltung (Vorstand, Funktionsträger, Mitglieder mit Konto).

**Datenarten:** pseudonyme Kennung der Person (`principal_id`), Kennung der Rolle, Zeitpunkt der Zuweisung (UTC). Keine Namen oder Kontaktdaten. Rollen selbst (Kennung, Name, Rechte) sind keine personenbezogenen Daten.

**Rechtsgrundlage:** Art. 6 Abs. 1 lit. b DSGVO (Mitgliedschaft und Amt nach Satzung) und lit. f (berechtigtes Interesse an sicherer Verwaltung), Art. 32 DSGVO.

**Frist:** bis die Rolle entzogen oder gelöscht oder das Konto gelöscht wird. Beim Löschen eines Kontos entfernt der Kern vorher alle Zuweisungen der Person (`RemovePrincipal`, aufgerufen von der Kontoverwaltung, #5); die Datenbank lehnt das Löschen eines Kontos mit Zuweisungen ab. Die Protokolleinträge dazu folgen der Frist des Prüfprotokolls. Zuweisungen ohne Konto aus der Zeit vor Migration `0007` bleiben, bis jemand sie entzieht.

**Empfänger:** keine. Module sehen nur die Rechte-Strings aus ihrem Manifest, nie die Tabellen.

**Schutz:** Regeln gegen Rechteausweitung im Kern-Dienst. Eingebaute Rolle, letzte Administration und die Bindung an Konten sind zusätzlich in der Datenbank gesichert: Trigger gegen Ändern, Löschen und Ersetzen per `REPLACE`; Zuweisungen werden nie geändert, nur angelegt und gelöscht; neue Zuweisungen nur an Konten (auch bei `REPLACE` und Upsert); das letzte Konto mit `admin` behält die Rolle; die letzte wirksame Administration (View `effective_admins`) behält `admin` und ihr Mitglied bekommt kein Austrittsdatum (Migration 0036); ein Konto mit Zuweisungen lässt sich nicht löschen und keine Konto-Kennung ändern, damit keine Zuweisung verwaist. Dienst und Trigger prüfen in derselben Transaktion wie das Schreiben. Fremdschlüssel mit Löschweitergabe von der Rolle zu Rechten und Zuweisungen, keine Kennungen von Personen in Logs oder Fehlertexten. Datenbankdatei nur für den Kern lesbar (0600).

**Technik:** Tabellen `roles`, `role_rights`, `role_assignments` (Migration `0004_roles.sql`), Trigger zur Bindung an `accounts` (Migration `0007_role_accounts.sql`), Bindungen an Gruppen in `role_group_assignments` (Migration `0044_role_groups.sql`, ohne Personendaten: wer eine Rolle über eine Gruppe hat, berechnet der Kern bei jeder Prüfung), Pakete `core/internal/roles` und `core/internal/rolereach`. Das Paket liest von `accounts` nur die Spalte `id` und importiert `auth` nicht.
