# Verarbeitungsverzeichnis: Löschung über Kern und Module (Kern)

Wird ein Konto oder ein Mitglied endgültig gelöscht, gibt der Kern die Löschung an die Module weiter und sorgt dafür, dass die gelöschten Daten auch aus seinen eigenen Dateien verschwinden (Art. 17 DSGVO). Module kennen keine Konto-ID, sondern nur die paarweise Kennung (`sub`), die der Kern für jedes Modul aus der Konto-ID ableitet ([Anmeldung an Modulen](anmeldung.md)). Module mit `core.memberships.read`, `core.register.read` oder einer [Import-Liste mit Mitgliedsfeld](../../sdk/pflicht-endpunkte.md#import-von-listen-optional) kennen außerdem Mitglieder, auch ohne Konto, unter einem Pseudonym je Modul ([Rückweg der Mitgliederdaten](rueckweg-mitglieder.md)). Nach dem Löschen könnte niemand mehr an diese Daten heran; deshalb ruft der Kern `/vos/erase` der Module selbst auf, bevor diese Zuordnung verloren ist.

## Wann wird gelöscht?

| Auslöser | Was gelöscht wird | Grund im Prüfprotokoll |
|----------|-------------------|------------------------|
| Die Administration löscht ein Konto (`DELETE /api/v1/accounts/{id}`, Rückfrage „Konto endgültig löschen?“) | Konto im Kern, Daten des Kontos in allen Modulen, die sie haben können (siehe Ablauf); bei einem Gast enden zuerst alle Beziehungen zu seinen Gastgebern (`helper.remove`, Grund `account_deleted`, siehe [Gäste](gaeste.md)) | `admin` |
| Die tägliche Bereinigung löscht das gesperrte Konto eines gelöschten Mitglieds | wie oben | `member_erased` |
| Die tägliche Bereinigung löscht ein Mitglied nach Ablauf der Frist ([Löschfrist](../mitglieder.md#löschfrist)) | Mitglied im Kern und seine Daten in den Modulen, die Mitglieder kennen (Pseudonym); sein Konto folgt als eigene Löschung | `retention` |
| Die Verwaltung löscht ein Mitglied auf Antrag (`POST /api/v1/members/{id}/erase`, [Löschen auf Antrag](../mitglieder.md#löschen-auf-antrag)), mit Recht `core.privacy.manage` und frischer Bestätigung | Mitglied und sein Konto sofort, in derselben Transaktion; zwei Löschungen (Mitglied: Kern und Module, die Mitglieder kennen; Konto: Kern und Module) | `request` |
| Der Kern startet nach einer Wiederherstellung (`vos-core backup restore`) und löscht erneut, was die ersetzte Datenbank nach dem Backup gelöscht hatte (siehe [Nach einer Wiederherstellung](#nach-einer-wiederherstellung)) | wie oben, je nach Art | `restore` |

Der Austritt allein löst nichts aus, erst die Löschung nach der Frist oder auf Antrag. Auch das Konto eines aktiven Mitglieds verliert beim Löschen durch die Administration seine Daten in den Modulen; das sagt die Rückfrage in der Oberfläche. Was ein Modul aus gesetzlicher Pflicht aufbewahren muss (Art. 17 Abs. 3 DSGVO), bleibt dort; das Modul meldet nur die Kennungen dieser Verarbeitungen.

## Ablauf

1. **Einreihen:** In derselben Transaktion, die das Konto oder Mitglied löscht, legt der Kern eine Löschung mit ihren Teilen an: den Teil `core` und einen Teil je Modul, das Daten des Kontos bzw. des Mitglieds haben kann. Bei einem **Mitglied** sind das die Module in `erasure_member_modules`: Ein Trigger trägt jedes Modul ein, dessen Manifest `core.memberships.read` oder `core.register.read` anfordert oder unter `provides.imports` ein Feld `type: member` hat (Migration 0058), und der Eintrag bleibt, auch wenn die Berechtigung entzogen, das Feld weggefallen oder das Modul ohne „Daten löschen“ entfernt wird; nur ein erfolgreiches Entfernen mit Daten streicht ihn. Der Teil hält das Pseudonym des Mitglieds bei diesem Modul (`subject_kind` `member`), nicht die Mitglieds-ID; auch ein Modul ohne Route bekommt seinen Teil und wartet. Ein Mitglied mit Konto ergibt zwei Löschungen: das Konto mit seinem `sub`, das Mitglied mit seinem Pseudonym, oft im selben Modul. Bei einem **Konto** sind das die Module mit Route (Installation über den Kern bzw. `vos-core ingress set`) und die Module, deren Route verschwunden ist, ohne dass der Kern vom Löschen ihrer Daten weiß: entfernt ohne „Daten löschen“, eine gescheiterte Installation oder `vos-core ingress remove`. Diese merkt sich der Kern in `erasure_kept_modules`; ein Trigger trägt jedes Modul ein, sobald seine Route gelöscht wird, auf welchem Weg auch immer. Für jedes Modul speichert er die paarweise Kennung, nicht die Konto-ID. Scheitert das Einreihen, wird nichts gelöscht. Später installierte Module bekommen nichts: Ein gelöschtes Konto kann sich dort nie angemeldet haben. Ein Anmelde-Client ohne Route (etwa eine fremde Anwendung, die nur die Anmeldung des Kerns nutzt) bekommt keinen Teil, denn der Kern kann dort nicht löschen.
2. **Abarbeiten:** Ein einziger Hintergrundprozess im Kern arbeitet die fälligen Teile nacheinander ab, höchstens 50 je Lauf. Er startet mit dem Kern, läuft sofort nach jedem Einreihen und sonst jede Minute.
   - Teil Modul: `POST /vos/erase?subject=…` an das Modul, für ein Mitglied mit `&subject_kind=member`, mit einem Aufruf-Token des Kerns, ohne Cookies, ohne Weiterleitungen, höchstens 30 Sekunden ([Pflicht-Endpunkte](../../sdk/pflicht-endpunkte.md#mitglieder-ohne-konto)). Erfolg heißt `200` mit einer gültigen Antwort `vos-erase.v1`, deren `module` das gerufene Modul ist; für ein Mitglied muss sie `"subject_kind":"member"` zurückmelden, sonst gilt sie als `invalid_response`, damit ein Modul, das das Pseudonym für ein `sub` hält, nicht „gelöscht“ meldet, ohne etwas zu löschen. Alles andere ist ein Fehlversuch, auch `401`, eine Zeitüberschreitung oder eine Antwort über 64 KiB.
   - Speichert der Kern gerade einen [Import in das Modul](../import.md#speichern), wartet der Teil, ohne als Fehlversuch zu zählen: Sonst könnten die Zeilen, die noch unterwegs sind, die gelöschte Person zurückbringen. Er kommt sofort nach einem klaren Ergebnis dran, sonst sofort, wenn die Sperre 40 Sekunden nach dem Beginn endet (Test `TestErasureAtTheEndOfTheLock`). Die Löschung selbst kann später als nach 40 Sekunden laufen, wenn der Kern gerade in einem anderen Modul löscht oder genau dann ein neues Speichern beginnt; die gelöschte Person kommt dadurch nicht zurück. Eine Umstellung der Uhr ändert daran nichts. Die Sperre steht auch in der Datenbank (`module_import_saves`, Migration 0059); nach einem Neustart gilt ihr Rest, höchstens 40 Sekunden ab dem Start. Unabhängig davon wartet ein Teil, der schon eingereiht war, wenn die Uhr zurückgestellt wird, bis sie seinen Zeitpunkt wieder erreicht.
   - Teil `core`: ein vollständiger WAL-Checkpoint (`wal_checkpoint(TRUNCATE)`). Erst danach gilt die Löschung im Kern als erledigt; zusammen mit `secure_delete` sind die gelöschten Zeilen dann aus Datenbankdatei und Write-Ahead-Log verschwunden. Lesen gerade andere Zugriffe, ist der Checkpoint unvollständig; das zählt als Fehlversuch (`checkpoint_busy`).
3. **Abschließen:** Ein erledigter Teil wird sofort gelöscht, mit seiner Kennung; mit dem letzten Teil auch die Löschung. Nach jedem erledigten Modulteil folgt ein weiterer Checkpoint, damit auch die Kennung das Write-Ahead-Log verlässt, auch wenn andere Teile noch offen sind. Ist er unvollständig, versucht der Kern es im selben Lauf nicht noch einmal; der nächste Checkpoint holt es nach.

**Modul ohne Route:** Hat ein Modul keine Route (mehr), wartet sein Teil: kein Aufruf, kein Fehlversuch, keine wachsende Pause. Wird das Modul wieder installiert, holt der Kern den Aufruf mit dem nächsten Lauf nach. Als `removed` endet ein Teil nur, wenn der Kern weiß, dass die Daten des Moduls gelöscht sind: wenn ein Auftrag „Entfernen mit Daten löschen“, den er selbst gestartet hat, erfolgreich beendet ist. Dann schließt er alle Teile des Moduls, die bis zum Ende des Auftrags eingereiht wurden (frühestens bis zu dem Zeitpunkt, an dem er den Auftrag gestartet und die Route entfernt hat), und streicht das Modul aus `erasure_kept_modules` und `erasure_member_modules` (aus `erasure_member_modules` nur, wenn das Manifest vor der Sekunde gespeichert wurde, in der der Auftrag endete: Eine Neuinstallation in derselben Sekunde behält ihren Eintrag). Ein `vos-supervisor remove --purge` auf der Kommandozeile erfährt der Kern nicht; die Teile warten dann, bis das Modul wieder installiert ist.

## Wiederholung

- Nach einem Fehlversuch wartet der Kern 1 Minute, danach jedes Mal doppelt so lange, höchstens 6 Stunden. Er gibt nie auf; offene Teile überstehen Neustarts.
- **Circuit-Breaker:** Ist ein Teil eines Moduls gescheitert, sind alle Teile dieses Moduls bis zum Ende seiner Pause nicht fällig. Danach prüft genau ein Teil, ob das Modul wieder antwortet; die Pause wächst mit jedem Fehlversuch des Moduls, gleich welcher Teil ihn hatte. So belegen die wartenden Teile eines gestörten Moduls keine Plätze im Lauf, und die anderen Module und die Teile `core` kommen sofort dran. Ein gestörtes Modul kann den Kern weder blockieren noch zum Absturz bringen; ein Fehler im Hintergrundprozess wird abgefangen und geloggt.
- Gespeichert wird nur die Fehlerklasse: `unreachable`, `timeout`, `status_4xx`, `status_5xx`, `invalid_response`, für den Teil `core` `checkpoint_busy`. Antworttexte der Module speichert und loggt der Kern nicht.
- **Hinweise auf dem Schreibtisch:** Alle mit `core.accounts.manage` sehen unter „Neu“, mit Link auf *Verwaltung → Module* und ohne Personen zu nennen:
  - „Löschung ist nicht abgeschlossen“, wenn ein Teil seit mehr als einer Stunde offen ist und sein Modul (oder der Kern) gescheitert ist, mit der Zahl der Löschungen und den Modul-IDs. Der Text rät, unter Module nachzusehen, ob sie laufen; läuft ein Modul und die Meldung bleibt, liegt ein Fehler im Modul vor, der dem Anbieter gemeldet werden sollte.
  - „Löschung wartet auf ein entferntes Modul“, wenn ein Teil seit mehr als einer Stunde auf ein Modul ohne Route wartet. Der Text rät, das Modul wieder zu installieren und es, wenn es nicht mehr gebraucht wird, danach mit seinen Daten zu entfernen.

  Beide Hinweise verlinken auf das Löschprotokoll (*Verwaltung → Löschungen*).

## Löschprotokoll

Unter *Verwaltung → Löschungen* (`/verwaltung/loeschungen`, Recht `core.accounts.manage`) sehen Admins:

- **Offen:** jede offene Löschung mit Kennung, Art und ID des Gelöschten, Grund und Zeitpunkt, und je Teil den Zustand: `due` (wird als Nächstes versucht), `failing` (gescheitert, mit Fehlerklasse, Zahl der Versuche und nächstem Versuch) oder `waiting` (wartet auf ein Modul ohne Route). Gezeigt werden höchstens die ältesten 200 Löschungen, dazu die Gesamtzahl.
- **Verlauf:** die Einträge `erasure.*` aus dem Prüfprotokoll, neueste zuerst, mit Aktion, Zeit, Ziel und Details, darunter die Kennungen `retained`, die ein Modul aus gesetzlicher Pflicht behält.
- **„Jetzt erneut versuchen“:** macht alle offenen Teile des Kerns und der Module mit Route sofort fällig und weckt den Hintergrundprozess. Die Zahl der Versuche bleibt, die Pause nach dem nächsten Fehlversuch wächst also weiter. Teile von Modulen ohne Route warten weiter. Ein zweiter Klick innerhalb einer Minute wird abgelehnt (`429 too_soon`). Eine frische Bestätigung ist nicht nötig, denn der Knopf löscht nichts Neues.

Die API dazu:

| Aufruf | Ergebnis |
|--------|----------|
| `GET /api/v1/erasures?before=<seq>&limit=50` | `{"open": [...], "open_total": n, "history": [...]}`; `history` blättert mit `before` = kleinste `seq` der vorigen Seite, `limit` höchstens 200 |
| `POST /api/v1/erasures/retry` | `200 {"parts": n}`, Prüfprotokoll `erasure.retry`; innerhalb von 60 Sekunden nach dem letzten Aufruf `429 too_soon` mit `Retry-After` |

Ein offener Teil in `open[].parts[]`: `part`, `state`, `attempts`, `last_error` (Fehlerklasse oder `null`), `next_attempt_at`. Ein Eintrag in `history[]`: `seq`, `action`, `at`, `target` (`{"type", "id"}` oder `null`), `details`. Die paarweise Kennung (`subject`) gibt die API nie aus, Namen auch nicht.

## Nach einer Wiederherstellung

Ein Backup enthält, was seit seiner Erstellung gelöscht wurde. Damit eine Wiederherstellung des Kerns gelöschte Personen nicht zurückbringt, holt der Kern diese Löschungen nach:

1. `vos-core backup restore` öffnet nach dem Einspielen die ersetzte Datenbank `before-restore-<zeit>/core.db` nur lesend, falls es sie gibt. Daraus übernimmt es jede Löschung (`member.erase`, `account.delete`), die ab der Sekunde der Erstellung des Backups protokolliert wurde, in die Tabelle `erasure_replays`, schreibt `erasure.replay_queued` und gibt die Zahl aus. Die Sekunde der Erstellung zählt mit, weil Backup-Zeit und Prüfprotokoll nur ganze Sekunden kennen und die Datenbankkopie erst nach dieser Zeit entsteht; eine Löschung, die schon im Backup steckt, wird dabei höchstens ein zweites Mal eingereiht und ändert nichts. Gibt es keine ersetzte Datenbank (Wiederherstellung in ein leeres Datenverzeichnis), ändert sich nichts.
2. Beim nächsten Start arbeitet der Kern die Tabelle ab, bevor der Hintergrundprozess das erste Mal läuft, als `system/erasure` mit Grund `restore`, zuerst die Konten:
   - Konto noch vorhanden: Rollen entziehen, Konto löschen, Löschung einreihen (`account.delete` mit `reason=restore`).
   - Konto nicht mehr vorhanden: nur die Löschung einreihen, damit die Module löschen.
   - Mitglied noch vorhanden: löschen wie auf Antrag, samt Konto (`member.erase` mit `reason=restore`).
   - Mitglied nicht mehr vorhanden: nur die Löschung einreihen, damit die Module, die Mitglieder kennen, unter dem Pseudonym löschen; dafür braucht der Kern die Zeile des Mitglieds nicht.
3. Eine erledigte Zeile wird gelöscht, mit der eingereihten Löschung in derselben Transaktion. Ist das Konto das letzte mit `admin`, bleibt die Zeile (und das Mitglied des Kontos) stehen; das Protokoll meldet das ohne ID, und der nächste Start versucht es erneut, sobald ein anderes Konto `admin` hat.

Andere Löschungen seit dem Backup (etwa Dokumente im Postfach) holt der Kern nicht nach; `vos-core backup restore` weist darauf hin. Der Ordner `before-restore-<zeit>/` bleibt wie bisher Aufgabe der Administration ([Backup](../backup.md)).

## Verarbeitung

**Zweck:** Nachweis und Durchsetzung der Löschung (Art. 5 Abs. 2, Art. 17, Art. 19 DSGVO).

**Betroffene:** Personen, deren Konto oder Mitgliedschaft endgültig gelöscht wird, auch erneut nach einer Wiederherstellung.

**Datenarten:** Tabelle `erasures`: zufällige Kennung, Art und Kennung des Gelöschten (`account` mit Konto-ID oder `member` mit Mitglieds-ID), Grund, Zeitpunkt. Tabelle `erasure_parts`: Teil (`core` oder Modul-ID), paarweise Kennung des Kontos bzw. Pseudonym des Mitglieds beim Modul mit seiner Art (`subject_kind`: `account` oder `member`), Zahl der Versuche, nächster Versuch, Fehlerklasse und Zeitpunkt des ersten Fehlversuchs. Tabelle `erasure_kept_modules`: Modul-ID und Zeitpunkt, zu dem seine Route verschwand (keine personenbezogenen Daten). Tabelle `erasure_member_modules`: Modul-ID und Zeitpunkt, zu dem ein Manifest mit `core.memberships.read`, `core.register.read` oder einem Mitgliedsfeld in `provides.imports` zuletzt gespeichert wurde (keine personenbezogenen Daten; bleibt, bis die Daten des Moduls gelöscht sind). Tabelle `erasure_replays`: Art (`account` oder `member`) und ID des nach dem Backup Gelöschten und der Zeitpunkt der Löschung, nur nach einer Wiederherstellung. Keine Namen, keine Inhalte aus den Modulen.

**Rechtsgrundlage:** Art. 6 Abs. 1 lit. c DSGVO (Pflicht zur Löschung und zum Nachweis).

**Frist:** bis zur Erledigung. Jeder Teil wird gelöscht, sobald er erledigt ist, die Löschung mit ihrem letzten Teil. Die Tabelle ist im Normalfall leer. Eine Zeile in `erasure_replays` wird gelöscht, sobald ihre Löschung eingereiht ist (beim nächsten Start nach der Wiederherstellung); nur die des letzten Kontos mit `admin` bleibt bis dahin. Wartet ein Teil auf ein entferntes Modul, bleibt seine Kennung, bis das Modul wieder installiert oder mit seinen Daten entfernt ist; solange liegen auch die Daten der Person dort.

**Empfänger:** die installierten Module, nur die paarweise Kennung des Kontos bzw. das Pseudonym des Mitglieds bei genau diesem Modul.

**Technik:** Migrationen `0028_erasure.sql` und `0029_erasure_replays.sql`, Paket `core/internal/erasure`, Aufrufe über `core/internal/modcall`.

## Prüfprotokoll

Die Einträge `erasure.start`, `erasure.part` und `erasure.done` haben den Auslöser `system/erasure` und als Ziel `account/<konto-id>` bzw. `member/<mitglieds-id>`. Kennungen und Pseudonyme bei Modulen, Namen oder Adressen der Module stehen nie darin, auch nicht `subject_kind`: Die Art des Ziels sagt schon, ob ein Konto oder ein Mitglied gelöscht wurde.

| Aktion | Details |
|--------|---------|
| `erasure.start` | `reason` (`admin`, `member_erased`, `retention`, `request`, `restore`), `modules` = Zahl der Module; in derselben Transaktion wie das Löschen |
| `erasure.part` | `part` (`core` oder Modul-ID), `result` = `erased`, `failed` oder `removed` (nur nach einem erfolgreichen Entfernen des Moduls mit seinen Daten); bei `erased` eines Moduls `retained` = Kennungen aus `/vos/records`, deren Daten aus gesetzlicher Pflicht bleiben, kommagetrennt (leer, wenn nichts bleibt; eine lange Liste geht in `retained_2` … `retained_5` weiter, darüber hinaus nur die Zahl in `retained_more`); bei `failed` `error` = Fehlerklasse. `failed` wird nur beim ersten Fehlversuch eines Teils geschrieben, nicht bei jeder Wiederholung |
| `erasure.done` | keine; alle Teile sind erledigt |
| `erasure.retry` | Auslöser `user/<konto-id>`, kein Ziel; `parts` = Zahl der fällig gemachten Teile („Jetzt erneut versuchen“) |
| `erasure.replay_queued` | Auslöser `system/cli`, Ziel `backup/<datei>`; `count` = Zahl der nach der Wiederherstellung erneut einzureihenden Löschungen |

Die Einträge bleiben bis zum Ende der Frist des [Prüfprotokolls](pruefprotokoll.md), wie `account.delete`.

## Grenzen

- **Backups** enthalten gelöschte Daten bis zum Ende ihrer eigenen Frist ([Backup](backup.md)). Nach einer Wiederherstellung des Kerns holt der Kern gelöschte Konten und Mitglieder selbst nach ([Nach einer Wiederherstellung](#nach-einer-wiederherstellung)), aber nur, wenn die ersetzte Datenbank im Ordner `before-restore-<zeit>/` liegt. Nach der **Wiederherstellung eines Moduls** (`vos-supervisor backup restore`) holt niemand die Löschungen seit dessen Backup nach; die Administration muss die Konten aus den Einträgen `account.delete` seit diesem Zeitpunkt selbst ermitteln.
- **Daten im Browser** (etwa die Offline-Warteschlange der Imkerei) erreicht der Kern nicht.
- **Den Antrag auf Löschung** stellt heute die Verwaltung für das Mitglied, nicht das Mitglied selbst unter „Meine Daten“. Welche Daten ein Modul aus gesetzlicher Pflicht behält, sieht die Rückfrage vorher nicht (dafür müsste sich `/vos/records` ändern); das Löschprotokoll zeigt es danach als `retained`.
- Ein Modul, das dauerhaft nicht antwortet, behält die Daten, bis es wieder antwortet oder mit seinen Daten entfernt wird. Der Hinweis auf dem Schreibtisch macht das sichtbar.
- **Vor dieser Version entfernte Module:** Die Migration übernimmt jedes Modul ohne Anmeldung, zu dem ein Antrag `module.remove_requested` im Prüfprotokoll steht. Ausgelassen wird es nur, wenn nach dem letzten Antrag ein Auftrag „Entfernen mit Daten löschen“ erfolgreich beendet wurde (`module.job_finished`); ein gescheiterter oder nicht gemeldeter Auftrag kann Daten hinterlassen haben. Ist dieser Eintrag schon gelöscht (Frist des Prüfprotokolls) oder wurde das Modul nur auf der Kommandozeile entfernt, kennt der Kern es nicht; Löschungen erreichen es erst wieder, wenn es installiert ist.
- Das Ende eines Auftrags „Entfernen mit Daten löschen“ erfährt der Kern nur, solange er läuft und die Oberfläche die Aufträge abfragt. Startet er dazwischen neu, warten die Teile des Moduls weiter (der sichere Fall); erneutes Entfernen mit Daten oder eine Neuinstallation schließt sie.
- Antwortet ein Modul mit `200`, verlässt sich der Kern darauf, dass es gelöscht hat; prüfen kann er das nicht. Module im Repository werden dazu mit `sdk/vosconform/conformtest` getestet.
