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

**Nicht** weitergegeben: E-Mail, Telefon, Anschrift, Geburtsdatum, Mitglieds- und Konto-ID im Kern, Rollen, Gruppen.

**Empfänger:** nur Module, die die Administration installiert hat und deren gespeichertes Manifest `core.register.read` (Installationsdialog: „Mitgliederregister lesen: Namen, Ein-/Austritt und Mitgliedsnummer aller Mitglieder“) bzw. `core.memberships.read` („Abteilungszugehörigkeiten der Mitglieder lesen …“) enthält. Jedes Modul sieht nur sein eigenes Pseudonym; zwei Module können Mitglieder darüber nicht zusammenführen. `core.departments.read` allein gibt keine Personendaten heraus.

**Rechtsgrundlage:** Art. 6 Abs. 1 lit. b DSGVO: Durchführung der Mitgliedschaft nach der Satzung, etwa die Erhebung der Beiträge.

**Frist:** Im Kern wird nichts Neues zu einer Person gespeichert. Was ein Modul davon speichert, nennt es unter `/vos/records` mit eigener Frist. Der Kern merkt sich nur, **welche** Module eine der Berechtigungen je hatten (Tabelle `erasure_member_modules`, Migration 0048, ohne Personenbezug), und zwar bis die Daten des Moduls gelöscht sind (Entfernen mit „Daten löschen“).

**Löschung (Art. 17):** Wird ein Mitglied gelöscht (nach der Frist, auf Antrag oder erneut nach einer Wiederherstellung), ruft der Kern bei jedem Modul aus `erasure_member_modules` `POST /vos/erase?subject=<pseudonym>&subject_kind=member` auf, auch wenn die Berechtigung inzwischen entzogen oder das Modul ohne „Daten löschen“ entfernt wurde; ein Modul ohne Route bekommt den Aufruf, sobald es wieder installiert ist. Das Pseudonym liegt nur in `erasure_parts` und geht mit dem erledigten Teil. Ein Mitglied mit Konto wird zusätzlich als Konto gelöscht (mit `sub`). Ablauf, Wiederholung und Protokoll: [Löschung](loeschung.md).

**Auskunft (Art. 15):** Die Auskunft für ein Mitglied, mit oder ohne Konto, fragt jedes installierte Modul aus `erasure_member_modules` mit dem Pseudonym und `subject_kind=member` und legt die Antwort getrennt vom Teil des Kontos unter `modules/<id>/member/` ab ([Auskunft](auskunft.md)).

**Rückmeldung:** Ein Modul muss `"subject_kind":"member"` in der Antwort zurückmelden ([Pflicht-Endpunkte](../../sdk/pflicht-endpunkte.md#mitglieder-ohne-konto)). Sonst gilt die Löschung als gescheitert und wird wiederholt, und die Auskunft zeigt den Teil als Fehler. So kann kein Modul ein Pseudonym als `sub` deuten und „gelöscht“ melden, ohne etwas gelöscht zu haben.

**Schutz:** wie beim [Mitgliederverzeichnis](mitgliederverzeichnis.md): nur am Rückweg des Moduls mit dem Secret seines OIDC-Clients, Ratenbegrenzung und Größengrenzen des Rückwegs, keine Kopie im Kern. Logs nennen nur Modul-ID, Grund, Anzahl und Status, nie ein Pseudonym, einen Namen, ein `sub`, eine ID oder einen Cursor; Pseudonyme stehen auch nie im Prüfprotokoll.

**Prüfprotokoll:** Jede Erteilung steht als `oidc.client_set` mit dem Detail `permissions` im [Prüfprotokoll](pruefprotokoll.md). Einzelne Abrufe kommen nicht hinein. Löschungen stehen als `erasure.*` mit dem Ziel `member/<mitglieds-id>` darin, ohne Pseudonym.
