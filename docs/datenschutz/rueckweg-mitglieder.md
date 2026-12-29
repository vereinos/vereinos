# Verarbeitungsverzeichnis: Mitgliederregister und Zugehörigkeiten für Module (Kern)

**Kurz für den Vorstand:** Module wie eine Beitragsverwaltung dürfen nach Ihrer Freigabe Namen, Ein- und Austritt, Mitgliedsnummer und Abteilungen aller Mitglieder lesen, auch derer ohne Konto. Wird ein Mitglied gelöscht oder bittet es um Auskunft, fragt der Kern diese Module automatisch mit.

**Zweck:** Module, die mit allen Mitgliedern arbeiten, auch mit denen ohne Konto, etwa Beiträge oder eine Abteilungsverwaltung. Dafür liest ein Modul über den Rückweg das Mitgliederregister (`GET http://core:8080/api/v1/module/register`) und die Zugehörigkeiten zu Abteilungen (`GET http://core:8080/api/v1/module/memberships`), siehe [sdk/kern-erreichen.md](../../sdk/kern-erreichen.md#zugehörigkeiten). Eintrag im Verzeichnis: `member_register`.

**Betroffene:** alle Mitglieder im Register des Kerns, mit oder ohne Konto: aktive und ausgetretene innerhalb der [Löschfrist](../mitglieder.md#löschfrist). Ein gelöschtes Mitglied fehlt ab dem nächsten Abruf.

**Datenarten:**

| Daten | Wo | Frist im Kern |
| --- | --- | --- |
| Pseudonym des Mitglieds je Modul (HMAC-SHA256 aus Mitglieds-ID und Modul-ID mit einem Schlüssel aus `core.key`; nie gleich einem `sub`, für jedes Modul verschieden) | Register und Zugehörigkeiten | nicht gespeichert, bei jedem Abruf neu berechnet |
| Vor- und Nachname, Ein- und Austritt, Mitgliedsnummer | Register | nicht neu gespeichert; der Kern liest sie aus dem Mitglied ([Mitglieder](../mitglieder.md)) |
| Kennung des verknüpften Kontos (`sub`, dieselbe wie im ID-Token des Moduls), **auch eines gesperrten Kontos**, etwa nach dem Austritt; das Modul erfährt nicht, ob es gesperrt ist | Register | nicht gespeichert |
| Abteilung, Beitragsart, Beginn und wirksames Ende jeder Zugehörigkeit | Zugehörigkeiten | nicht neu gespeichert ([Abteilungen](abteilungen.md)) |

**Nicht** weitergegeben: E-Mail, Telefon, Anschrift (die nur einzeln und mit eigener Zustimmung, siehe [Anschrift für Belege](#anschrift-für-belege)), Geburtsdatum, Mitglieds- und Konto-ID im Kern, Rollen, Gruppen.

**Empfänger:** nur Module, die die Administration installiert hat und deren gespeichertes Manifest `core.register.read` (Installationsdialog: „Mitgliederregister lesen: Namen, Ein-/Austritt und Mitgliedsnummer aller Mitglieder“) bzw. `core.memberships.read` („Abteilungszugehörigkeiten der Mitglieder lesen …“) enthält. Jedes Modul sieht nur sein eigenes Pseudonym; zwei Module können Mitglieder darüber nicht zusammenführen. `core.departments.read` allein gibt keine Personendaten heraus.

**Import-Listen:** Ein Modul kann Pseudonyme auch ohne diese Rechte bekommen: Hat sein Manifest unter `provides.imports` eine Liste mit einem Feld `type: member`, schickt der Import-Dienst des Kerns zu jeder Zeile das Pseudonym des gefundenen Mitglieds, nie Name oder Mitgliedsnummer ([Import von Listen](../../sdk/pflicht-endpunkte.md#import-von-listen-optional)). Für Löschung und Auskunft zählt so ein Modul wie eines mit den Rechten. Vorher muss eine Person mit `core.modules.manage` für genau diese Liste zustimmen, auch bei schon installierten Modulen ([Zustimmung](../import.md#zustimmung-für-mitglieder)). Listen für Einsätze oder Daten gesuchter Personen sind nicht erlaubt; bei Modulen anderer Anbieter kann der Kern das nicht prüfen.

**Rechtsgrundlage:** Art. 6 Abs. 1 lit. b DSGVO: Durchführung der Mitgliedschaft nach der Satzung, etwa die Erhebung der Beiträge.

**Frist:** Im Kern wird nichts Neues zu einer Person gespeichert. Was ein Modul davon speichert, nennt es unter `/vos/records` mit eigener Frist. Der Kern merkt sich nur, **welche** Module eine der Berechtigungen oder eine Import-Liste mit Mitgliedsfeld je hatten (Tabelle `erasure_member_modules`, Migrationen 0048 und 0058, ohne Personenbezug), und zwar bis die Daten des Moduls gelöscht sind (Entfernen mit „Daten löschen“).

**Löschung (Art. 17):** Wird ein Mitglied gelöscht (nach der Frist, auf Antrag oder erneut nach einer Wiederherstellung), ruft der Kern bei jedem Modul aus `erasure_member_modules` `POST /vos/erase?subject=<pseudonym>&subject_kind=member` auf, auch wenn die Berechtigung inzwischen entzogen, die Liste weggefallen oder das Modul ohne „Daten löschen“ entfernt wurde; ein Modul ohne Route bekommt den Aufruf, sobald es wieder installiert ist. Das Pseudonym liegt nur in `erasure_parts` und geht mit dem erledigten Teil. Ein Mitglied mit Konto wird zusätzlich als Konto gelöscht (mit `sub`). Ablauf, Wiederholung und Protokoll: [Löschung](loeschung.md).

**Auskunft (Art. 15):** Die Auskunft für ein Mitglied, mit oder ohne Konto, fragt jedes installierte Modul aus `erasure_member_modules` mit dem Pseudonym und `subject_kind=member` und legt die Antwort getrennt vom Teil des Kontos unter `modules/<id>/member/` ab ([Auskunft](auskunft.md)).

**Rückmeldung:** Ein Modul muss `"subject_kind":"member"` in der Antwort zurückmelden ([Pflicht-Endpunkte](../../sdk/pflicht-endpunkte.md#mitglieder-ohne-konto)). Sonst gilt die Löschung als gescheitert und wird wiederholt, und die Auskunft zeigt den Teil als Fehler. So kann kein Modul ein Pseudonym als `sub` deuten und „gelöscht“ melden, ohne etwas gelöscht zu haben.

**Schutz:** wie beim [Mitgliederverzeichnis](mitgliederverzeichnis.md): nur am Rückweg des Moduls mit dem Secret seines OIDC-Clients, Ratenbegrenzung und Größengrenzen des Rückwegs, keine Kopie im Kern. Logs nennen nur Modul-ID, Grund, Anzahl und Status, nie ein Pseudonym, einen Namen, ein `sub`, eine ID oder einen Cursor; Pseudonyme stehen auch nie im Prüfprotokoll.

**Prüfprotokoll:** Jede Erteilung steht als `oidc.client_set` mit dem Detail `permissions` im [Prüfprotokoll](pruefprotokoll.md). Einzelne Abrufe von Register und Zugehörigkeiten kommen nicht hinein (anders als die [Anschrift](#anschrift-für-belege)). Löschungen stehen als `erasure.*` mit dem Ziel `member/<mitglieds-id>` darin, ohne Pseudonym.

## Anschrift für Belege

**Kurz für den Vorstand:** Ein Modul wie „Spenden“ darf die Anschrift einzelner Mitglieder lesen, wenn es einen Beleg ausstellt, etwa eine Zuwendungsbestätigung. Das geht nur, wenn jemand aus der Administration beim Installieren oder Aktualisieren ausdrücklich ein eigenes Häkchen gesetzt hat. Jeder Abruf steht mit Anzahl im Prüfprotokoll.

**Zweck:** Zuwendungsbestätigungen und andere Belege über Module. Das Modul fragt über den Rückweg `POST http://core:8080/api/v1/module/addresses` mit den Pseudonymen der Mitglieder, für die es einen Beleg ausstellt, siehe [sdk/kern-erreichen.md](../../sdk/kern-erreichen.md#anschrift). Eintrag im Verzeichnis: `module_member_address` (die ID `member_address` hat schon das Feld Anschrift der [Angaben zu Mitgliedern](mitglieder-angaben.md)).

**Betroffene:** Mitglieder, für die ein Modul einen Beleg ausstellt.

**Datenarten:** je angefragtem Mitglied Straße, PLZ, Ort und Land (`street`, `postal_code`, `city`, `country`), höchstens 100 je Abruf, nur gegen Pseudonyme, die das Modul schon kennt. Keine Liste aller Anschriften. **Nicht:** Name (den hat das Modul über das Register), E-Mail, Telefon, Geburtsdatum, Mitglieds- und Konto-IDs. Ob ein Mitglied gelöscht ist, lässt sich nicht von „Feld leer“ unterscheiden.

**Empfänger:** nur installierte Module mit `core.register.address` **und** gespeicherter Zustimmung (Tabelle `module_address_consents`, Migration 0053). Das Recht setzt `core.register.read` voraus; so gelten Löschung und Auskunft über `erasure_member_modules` schon. Der Installations- bzw. Update-Dialog zeigt dafür einen eigenen Kasten: „Anschriften von Mitgliedern lesen: Straße, PLZ, Ort und Land einzelner Mitglieder, wenn das Modul einen Beleg ausstellt (etwa eine Zuwendungsbestätigung). Jeder Abruf wird mit Anzahl im Prüfprotokoll festgehalten.“ mit dem Pflicht-Häkchen „Ich erlaube diesem Modul, Anschriften von Mitgliedern zu lesen.“ Beim Umzug oder über die CLI entsteht keine Zustimmung; das Modul bekommt dann `403` und fällt auf die Eingabe von Hand zurück.

**Rechtsgrundlage:** Art. 6 Abs. 1 lit. c DSGVO i. V. m. § 10b EStG, § 50 EStDV: Das amtliche Muster der Zuwendungsbestätigung verlangt die Anschrift des Zuwendenden. *Annahme, nicht geprüft; hilfsweise lit. b (Mitgliedschaft).*

**Frist:** Im Kern nicht gespeichert (Frist 0), bei jedem Abruf neu gelesen. Das Modul darf Anschriften nicht zwischenspeichern; es legt sie nur im Beleg ab (bei `spenden` im verschlüsselten Doppel) und nennt das unter `/vos/records`. Die Zustimmungszeile (Modul-ID, Zeitpunkt, Konto-ID der Person in der Administration, bis zum Gelingen der Auftrag; Verzeichnis `module_address_consents`) lebt so lange wie das Modul mit dem Recht: Sie geht beim Entfernen, mit dem OIDC-Client des Moduls (auch über die CLI), mit einem Update, das das Recht nicht mehr hat, und wenn der Installations- oder Update-Auftrag scheitert, mit dem sie kam. Scheitert die Anmeldung beim Installieren, entsteht sie gar nicht.

**Prüfprotokoll:** `module.address_consented` (Akteur die Person, Ziel `module/<id>`, Details `job`, `version`, `manifest_sha256`) beim Speichern der Zustimmung; je erfolgreichem Abruf `module.addresses_read` (Akteur und Ziel das Modul, Details `requested` und `delivered`, also Anzahlen). Pseudonyme, Namen und Anschriften stehen weder im Prüfprotokoll noch im Log. Ohne Eintrag geht keine Anschrift hinaus (`500`). Missbrauch, etwa alle Pseudonyme des Registers durchzuschleusen, sperrt der Kern nicht technisch, er ist aber als Folge von Abrufen mit Anzahlen sichtbar.

**Was tun, wenn die Zustimmung fehlt?** Nach einem Umzug oder einer Einrichtung über die CLI läuft das Modul weiter, nur ohne Anschriften; „Spenden“ fragt sie dann von Hand ab. Die Zustimmung gibt die Administration beim nächsten **Einrichten** auf der Karte des Moduls oder beim nächsten Update, jeweils mit dem Häkchen. Entfernen muss sie das Modul dafür nicht ([Hilfe: Modul installieren](/hilfe/module#installieren)).

**Schutz:** wie oben, dazu dieselbe Mindestdauer jeder angemeldeten Antwort wie bei der Modul-Mail, damit die Zeit nichts darüber verrät, ob ein Pseudonym ein Mitglied ist.
