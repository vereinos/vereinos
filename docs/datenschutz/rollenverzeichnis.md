# Verarbeitungsverzeichnis: Rollenverzeichnis für Module (Kern)

**Zweck:** Zusammenarbeit im Verein über die Module, die der Verein installiert hat. Ein Modul soll Gruppen an Rollen des Vereins binden können, damit Listen sich aus den Rollen ergeben statt aus Handpflege: etwa eine Chat-Gruppe „Alle Trainer“, in die neue Trainerinnen von selbst kommen und aus der Trainer ohne die Rolle von selbst gehen. Dafür liest das Modul über den Rückweg (`GET http://core:8080/api/v1/module/roles`, siehe [sdk/kern-erreichen.md](../../sdk/kern-erreichen.md#rollenverzeichnis)) die Rollen und ihre aktiven Inhaber. Im Verzeichnis des Kerns steht das als `role_directory` ([Verzeichnis](verzeichnis.md)).

**Betroffene:** Personen mit einem aktiven Konto in VereinOS, die eine Rolle haben, die der Verein angelegt hat. Gesperrte, ausgetretene und gelöschte Konten sind nicht enthalten, Personen ohne Konto ebenso.

**Datenarten:**

| Daten | Zweck | Frist im Kern |
| --- | --- | --- |
| Kennung (`id`) und Name der Rollen, die der Verein angelegt hat | Bindung einer Gruppe an eine Rolle (über die feste Kennung), Anzeige des Namens | nicht neu gespeichert; der Kern liest sie aus den Rollen ([Rollen](../rollen.md)) |
| Pseudonyme Kennung `sub` je Modul der aktiven Inhaber einer Rolle (dieselbe wie im ID-Token und im [Mitgliederverzeichnis](mitgliederverzeichnis.md)) | Mitglieder einer Gruppe aus der Rolle ableiten | nicht gespeichert, bei jedem Abruf neu berechnet |

Die Zuordnung „Person hat Rolle“ ist ein personenbezogenes Datum: Sie kann etwas über Ämter, Aufgaben oder Verantwortung im Verein sagen.

**Nicht** weitergegeben: eingebaute Rollen (`admin`), also wer die Installation verwaltet; Rechte der Rollen; Anzeigenamen (die liefert nur das [Mitgliederverzeichnis](mitgliederverzeichnis.md)); Konto- und Mitglieds-ID; Zeitpunkt der Vergabe; Rollen gesperrter oder ausgetretener Konten und der Grund, warum jemand fehlt. Rollen sind nach `id`, Inhaber nach `sub` sortiert; die Reihenfolge verrät nicht, wann eine Rolle vergeben wurde.

**Empfänger:** nur Module, die die Administration installiert hat und deren gespeichertes Manifest die Berechtigung `core.roles.read` enthält. Der Installationsdialog zeigt sie als „Rollen und ihre Vergabe sehen“; mit der Installation (frische Bestätigung) oder `vos-core oidc-client set` ist sie erteilt.

**Schutz:**

- Wie beim Mitgliederverzeichnis zwei Schlüssel: nur über den Rückweg des Moduls (öffentliche Adresse: `404`) und nur mit dem Secret seines OIDC-Clients; die Client-Daten eines anderen Moduls gelten am fremden Rückweg nicht (`401`).
- Ratenbegrenzung und Größengrenzen des Rückwegs gelten auch hier.
- Der Kern speichert nichts Neues: keine Tabelle, keine Migration, keine Kopie der Liste.
- Logs nennen nur Modul-ID bzw. die angegebene `client_id`, Grund, Zahl der Rollen und Zuordnungen und Status, nie `sub`, Rollen-ID, Rollenname, Anzeigename oder Konto-ID.

**Prüfprotokoll:** Die Erteilung steht wie beim Mitgliederverzeichnis als `oidc.client_set` mit dem Detail `permissions` im [Prüfprotokoll](pruefprotokoll.md). Einzelne Abrufe kommen nicht hinein (Begründung: [Mitgliederverzeichnis](mitgliederverzeichnis.md)).

**Pflichten des Moduls:** Es speichert höchstens die Rollen-`id` an eigenen Daten (etwa an einer Gruppe), nicht Rollennamen oder Inhaber, und nennt das unter `/vos/records`. Was es aus der Rolle ableitet (etwa Mitgliedschaften), folgt der Rolle: Fehlt ein `sub`, endet die abgeleitete Zuordnung beim nächsten Abgleich. `/vos/erase` gilt weiter. Das Modul ruft höchstens alle 5 Minuten oder bei Bedarf ab und nutzt dafür das `ETag`.

**Rechtsgrundlage:** Art. 6 Abs. 1 lit. f DSGVO. Berechtigtes Interesse des Vereins, dass Gruppen in seinen Modulen den Aufgaben im Verein folgen, ohne dass jemand Listen von Hand pflegt.

**Auskunft (Art. 15) und Löschung:** Der Kern hält keine eigenen Daten dazu; welche Rollen eine Person hat, zeigt die Auskunft über das Konto. Was ein Modul aus dem Verzeichnis gespeichert hat, nennt sein Verarbeitungsverzeichnis (`/vos/records`) und löscht es über `/vos/erase`. Wird eine Rolle entzogen, ein Konto gesperrt oder gelöscht, fehlt es ab dem nächsten Abruf.
