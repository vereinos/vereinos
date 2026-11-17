# Verarbeitungsverzeichnis: Mitgliederverzeichnis für Module (Kern)

**Zweck:** Zusammenarbeit im Verein über die Module, die der Verein installiert hat. Ein Modul soll Personen auswählen können, die nicht gerade selbst angemeldet sind: etwa ein Direktgespräch im Chat mit jedem Konto beginnen oder in der Imkerei Halter und Helfer eintragen. Dafür liest das Modul über den Rückweg (`GET http://core:8080/api/v1/module/members`, siehe [sdk/kern-erreichen.md](../../sdk/kern-erreichen.md#mitgliederverzeichnis)) die Liste aller aktiven Konten.

**Betroffene:** alle Personen mit einem aktiven Konto in VereinOS (mit oder ohne verknüpftes Mitglied), also alle, die sich an einem Modul anmelden können. Gesperrte, ausgetretene und gelöschte Konten sind nicht enthalten.

**Datenarten** (je Konto, nur diese beiden):

| Daten | Zweck | Frist im Kern |
| --- | --- | --- |
| Pseudonyme Kennung `sub` je Modul (HMAC-SHA256 aus Kontokennung und Modul-ID mit einem Schlüssel aus `core.key`, dieselbe wie im ID-Token des Moduls) | Zuordnung zu den Personen, die sich am Modul anmelden; zwei Module können Personen darüber nicht zusammenführen | nicht gespeichert, bei jedem Abruf neu berechnet |
| Anzeigename (selbst gewählt, darf ein Pseudonym sein; Claim `name`) | Auswahl der Person in der Oberfläche des Moduls | nicht neu gespeichert; der Kern liest ihn aus dem Konto (Frist dort: [Anmeldung](anmeldung.md)) |

**Nicht** weitergegeben: Vor- und Nachname aus der Mitgliederverwaltung, E-Mail-Adresse, Anschrift, Mitglieds- und Konto-ID, Rollen, Rechte je Modul, Ein- und Austrittsdaten, der Grund, warum ein Konto fehlt (eine Sperre kann etwa eine Ordnungsmaßnahme sein). Die Liste ist nach `sub` sortiert und verrät damit weder Anlagezeit noch alphabetische Reihenfolge. Rollen gibt nur das [Rollenverzeichnis](rollenverzeichnis.md) heraus, mit eigener Berechtigung. Gäste stehen nie darin; wer mit wem als Helfer zusammenarbeitet, auch Beziehungen zwischen Mitgliedern, gibt nur das [Helferverzeichnis](gaeste.md#helferverzeichnis-für-module) heraus, mit eigener Berechtigung `core.helpers.read`.

**Empfänger:** nur Module, die die Administration installiert hat und deren gespeichertes Manifest die Berechtigung `core.members.read` enthält. Der Installationsdialog zeigt sie als „Mitglieder lesen“; mit der Installation (frische Bestätigung) oder `vos-core oidc-client set` ist sie erteilt.

**Schutz:**

- Zwei Schlüssel: Der Endpunkt hängt nur am Rückweg (Socket bzw. Port je Modul, der das Modul benennt), nicht an der öffentlichen Adresse; dort antwortet der Kern `404`. Dazu meldet sich das Modul mit dem Secret seines OIDC-Clients an. Die Client-Daten eines anderen Moduls gelten am fremden Rückweg nicht (`401`). Ein geleaktes Secret allein reicht aus dem Internet also nicht.
- Ratenbegrenzung und Größengrenzen des Rückwegs gelten auch hier.
- Der Kern speichert nichts Neues: keine Tabelle, keine Migration, keine Kopie der Liste.
- Logs nennen nur Modul-ID bzw. die angegebene `client_id`, Grund, Anzahl und Status, nie `sub`, Anzeigename oder Konto-ID.

**Prüfprotokoll:** Jede Erteilung steht als `oidc.client_set` im [Prüfprotokoll](pruefprotokoll.md), mit Zeitpunkt, Auslöser und dem Detail `permissions`: den Kern-Berechtigungen des Moduls, sortiert und mit Komma getrennt (bei einer langen Liste fortgesetzt in `permissions_2` …). So lässt sich innerhalb der Frist des Prüfprotokolls belegen, ab wann ein Modul `core.members.read` hatte, auch wenn eine spätere Installation das gespeicherte Manifest überschrieben hat. Fehlt die Berechtigung in einem späteren `oidc.client_set` oder folgt `oidc.client_remove`, endet sie dort. Einzelne Abrufe kommen nicht hinein: Ein Modul darf mit der Berechtigung jederzeit abrufen, ein Eintrag je Abruf (etwa alle 5 Minuten je Modul) würde das langlebige Protokoll füllen, ohne bei einem Vorfall etwas zu belegen.

**Pflichten des Moduls:** Fehlt beim nächsten Abgleich ein `sub`, löscht das Modul den gespeicherten Namen dazu, außer es hat einen eigenen, dokumentierten Zweck, den es unter `/vos/records` ausweist (etwa Beiträge, die stehen bleiben). `/vos/erase` gilt weiter. Das Modul ruft höchstens alle 5 Minuten oder bei Bedarf ab und nutzt dafür das `ETag`.

**Rechtsgrundlage:** Art. 6 Abs. 1 lit. f DSGVO. Berechtigtes Interesse des Vereins an der Zusammenarbeit seiner Mitglieder über die Module, die er installiert hat. Weitergegeben wird nur, was die Person selbst als Anzeigenamen gewählt hat und was das Modul bei ihrer Anmeldung ohnehin bekommt.

**Auskunft (Art. 15) und Löschung:** Der Kern hält keine eigenen Daten dazu; die Auskunft über Anzeigename und Konto gibt die [Anmeldung](anmeldung.md). Was ein Modul aus dem Verzeichnis gespeichert hat, nennt sein Verarbeitungsverzeichnis (`/vos/records`) und löscht es über `/vos/erase`. Wird ein Konto gesperrt oder gelöscht, fehlt es ab dem nächsten Abruf.
