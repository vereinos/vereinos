# Versionen, Zyklus und Sicherheitsupdates

Verbindliche Regeln dafür, wann ein neuer Kern erscheint, wie lange eine Version Sicherheitsupdates bekommt und wann sich die Verträge in `sdk/` ändern dürfen. Beschlossen vom Maintainer am 2026-12-10, gültig ab dem ersten veröffentlichten Release 2026.12.5. Alle Zahlen auf dieser Seite sind Entscheidungen des Maintainers: Er kann sie ändern, eine Änderung steht dann hier und in den Release-Notizen. Was heute noch nicht so funktioniert, ist als **noch nicht umgesetzt** gekennzeichnet.

## Für Vereine in Kürze

- VereinOS selbst bekommt zweimal im Jahr neue Funktionen, im April und im Oktober. Dazwischen ändert sich am Kern nichts an der Bedienung.
- Wird eine ernste Sicherheitslücke bekannt, kommt ein Sicherheitsupdate auch zwischendurch. Es behebt nur diese Lücke.
- Die Module (etwa Beiträge oder Imkerei) können jederzeit neue Versionen bekommen. Die Administration entscheidet, wann sie sie einspielt.
- Nach einer neuen Version des Kerns habt ihr 3 Monate Zeit für das Update. So lange gibt es für die vorige Version des Kerns noch Sicherheitsupdates.
- Vor jedem Update legt der Server eine Sicherung an, wenn ein Schlüssel für Sicherungen eingerichtet ist. Ein Modul lässt sich eine Woche lang im Browser auf die Version davor zurücksetzen.
- Von Sicherheitsupdates erfahrt ihr auf der öffentlichen Seite mit den neuen Versionen auf GitHub, ohne Zugang. Eine Nachricht in VereinOS gibt es dafür noch nicht.

## Versionsschema

Versionen haben die Form `YYYY.M.N` (Jahr, Monat ohne führende Null, laufende Nummer).

- Ein Kern-Release mit neuen Funktionen ist `YYYY.M.0`. `M` ist der Monat des Erscheinens, zum Beispiel `2027.5.0`. Vorher steht die Nummer nicht fest: Meilensteine tragen Namen nach Inhalt („Umsteigen“, „Schnittstellenmanagement“, „Tiefe Anbindungen“) und bekommen die Nummer erst beim Erscheinen.
- Sicherheitsupdates zählen `N` hoch und behalten Jahr und Monat des Releases, auf dem sie aufsetzen: Auf `2027.5.0` folgt `2027.5.1`, auch wenn es im Juni erscheint (wie Ubuntu 24.04.1). So sieht man an der Version, zu welchem Release sie gehört.
- Das erste veröffentlichte Release 2026.12.5 folgt diesem Schema noch nicht; sein Monat ist der Monat des Erscheinens. Sicherheitsupdates darauf heißen nach diesem Schema `2026.12.7`, `2026.12.8` und so weiter. Das Umsteige-Release trägt keine dieser Nummern: Es bekommt seine Nummer beim Erscheinen nach der Regel oben, bei einem Erscheinen im März also zum Beispiel `2027.3.0`. `2026.12.6` ist die einmalige Ausnahme vom Zyklus: Es bringt einen Umbau vor der Verbreitung (eigenes SDK-Modul, Modulvertrag 1, Katalogformat 2, Ersatzschlüssel, Absicherung der Modul-Seiten) und ist kein reines Sicherheitsupdate (siehe [Wunschliste und Zyklus](#wunschliste-und-zyklus)).

Die Prüfungen passen dazu: `scripts/release` verlangt `^20[0-9]{2}\.([1-9]|1[0-2])\.(0|[1-9][0-9]*)$`, das automatische Kern-Update (`vos-upgrade`) `^20\d\d\.(1[0-2]|[1-9])\.(0|[1-9]\d{0,2})$`. Beide verbieten führende Nullen und erlauben die Monate 1 bis 12. Die strengere Prüfung von `vos-upgrade` lässt `N` bis 999 zu; mehr Sicherheitsupdates auf einer Linie braucht es nicht.

## Release-Fenster

Ein Vorschlag, den der Maintainer ändern kann:

- **Kern-Releases etwa zweimal im Jahr**, bevorzugt außerhalb der Zeit der Mitgliederversammlungen und Beitragseinzüge (Januar bis März), nicht vor dem Jahresabschluss (Dezember) und nicht in den Sommerferien. Vereine haben dann Zeit und Leute für ein Update. Das nächste nach „Umsteigen“ heißt „Schnittstellenmanagement“ und erscheint zwischen Frühjahr und Sommer 2027.
- **Funktionsstopp 4 Wochen vorher.** Danach kommen nur noch Fehlerkorrekturen und die [Abnahme](abnahme-debian-vm.md). Begründung: Vier Wochen reichen für Korrekturen und mindestens eine vollständige Abnahme mit Wiederholung, ohne dass Funktionen lange liegen bleiben.
- **Verschieben ja, ausfallen nein.** Scheitert die Abnahme, verschiebt sich das Release, denn Stabilität geht vor (Leitplanke 1 in der [Architektur](architektur.md#1-leitplanken-in-dieser-reihenfolge)). Es fällt aber nicht aus, sondern erscheint notfalls mit weniger Funktionen: Was nicht fertig ist, wartet auf das nächste Halbjahr.

## Wunschliste und Zyklus

Neue Wünsche für den Kern, auch die des Maintainers, kommen in [`factory/backlog.md`](../factory/backlog.md) und landen im nächsten Release, das noch keinen Funktionsstopp hat. Zwischen zwei Releases gibt es für den Kern keine neuen Funktionen und keine „kleinen Extras“. Fehler ohne Sicherheitsbezug werden im nächsten Release behoben. So bleiben Sicherheitsupdates klein und lassen sich ohne weitere Änderungen einspielen (Cyber Resilience Act, siehe [`SECURITY.md`](../SECURITY.md)).

Einmalige Ausnahme: `2026.12.6` erscheint außerhalb des Zyklus und bringt neben Korrekturen einen Umbau, der später schwer durchzusetzen wäre, weil dann schon fremde Module und Kataloge darauf aufbauen (Entscheidung des Maintainers vom 2026-12-16, [Projektführung](projektfuehrung.md#feste-regeln)). Zweite Ausnahme: „Umsteigen“ erscheint voraussichtlich im März 2027, also in der Zeit der Mitgliederversammlungen. Es ist ein Umsteige-Release (Mitgliederimport, Module von Fremden, Oberflächen-Paket) und soll Vereinen den Einstieg erleichtern. Kein Verein muss es in dieser Zeit einspielen: Bis zum Schnittstellen-Release gibt es für die Linie 2026.12 nur Sicherheitsfixes. Danach gilt der Zyklus ohne Ausnahme; das nächste Release mit neuen Funktionen nach „Umsteigen“ ist „Schnittstellenmanagement“.

## Stabilität der `sdk/`-Verträge

Gemeint sind die Verträge in `sdk/contracts/*.vN.json`, das Manifest-Schema `sdk/module.schema.json` und die Go-Pakete in `sdk/` (`vosauth`, `vosconform`, `vosdatakey`, `vostable`).

- Innerhalb einer Hauptversion ändern sie sich nur **additiv** (neue optionale Felder, neue Werte, wo der Vertrag sie zulässt), und das nur mit einem Release.
- Ein Bruch kommt als neue Vertragsversion `vN+1`. Die alte Version bleibt mindestens **zwei Releases und mindestens 12 Monate** gültig (was später endet) und wird in den Release-Notizen spätestens ein Release vorher als „läuft aus“ angekündigt. Begründung: Ein Modulanbieter, der nur einmal im Jahr arbeitet, hat so mindestens ein Jahr Zeit für eine Umstellung, auch wenn die Releases dichter aufeinander folgen.
- Vorbild sind `vos-records.v1` und `vos-records.v2`, die heute nebeneinander gelten ([Formen der Antworten](../sdk/pflicht-endpunkte.md#formen-der-antworten)).
- **Ausnahme Sicherheit:** Lässt sich eine Lücke nur mit einem Bruch schließen, geht die Sicherheit vor (Leitplanke 2), auch in einem Sicherheitsupdate. Die Release-Notizen begründen das.

## Update ohne Datenverlust

**Ein Release darf übersprungen werden.** Ein Verein muss nicht jedes Release einspielen. Er kann direkt auf das übernächste gehen. Beispiel: Auf „Umsteigen“ folgt „Schnittstellenmanagement“. Ein Verein auf `2026.12.6` geht direkt auf „Schnittstellenmanagement“ und lässt „Umsteigen“ aus. Wer mehr als ein Release verpasst hat, geht über ein Zwischenrelease. Sicherheitsupdates (`YYYY.M.N`) zählen dabei nicht als Release. Begründung: Ein Verein muss nicht jedes Release mitmachen. Was 2027 gilt: Es erscheinen drei Releases („Umsteigen“, „Schnittstellenmanagement“, „Tiefe Anbindungen“). Wer nur einmal im Jahr aktualisiert, kommt 2027 deshalb nicht immer auf die neueste Version, sondern muss je nach Ausgangsstand über ein Zwischenrelease gehen. Ein Verein auf `2026.12.6`, der erst Ende 2027 aktualisiert, geht zum Beispiel erst auf „Schnittstellenmanagement“ und dann auf „Tiefe Anbindungen“. Sobald wieder etwa zwei Releases im Jahr erscheinen, kommt ein Verein mit einem Update im Jahr wieder direkt auf die neueste Version.

**Noch nicht umgesetzt:** Das Überspringen eines Releases ist bisher weder automatisch noch in der Abnahme geprüft. Die [Abnahme](abnahme-debian-vm.md) enthält den Punkt ab jetzt; ein automatischer Test fehlt (siehe [Später](#später)).

Was heute gilt:

- **Nur vorwärts.** Migrationen der Datenbank laufen nur vorwärts. Ein älterer Kern startet nicht mit einer neueren Datenbank (`ErrSchemaTooNew` in `core/internal/store/migrate.go`).
- **Backup vor jedem Update.** Beim Paket sichert `preinst` Kern und Module, bevor `apt-get` etwas austauscht. Ist noch kein Backup-Schlüssel eingerichtet, läuft das Update mit Warnung ohne Backup weiter ([Installation, Update](installation.md#update)). Bei Modulen legt der Supervisor vor jedem Update ein Backup und einen Schnappschuss an; ohne Schlüssel lehnt er das Update ab ([Supervisor, Update](supervisor.md#update)).
- **Rückweg beim Kern.** Einen automatischen Rückweg gibt es nur beim Kern-Update über den Transport und nur, wenn der neue Kern nicht gesund wird: Dann installiert `vos-upgrade` das alte Paket und setzt die Kopie der Datenbank wieder ein ([Installation, Automatisch mit Rückweg](installation.md#automatisch-mit-rückweg), [Stand, Kern-Update](stand.md#kern-update)). Ein von Hand mit `apt-get` eingespieltes Update hat diesen Rückweg nicht.
- **Nach einem gelungenen Kern-Update** geht es nur über das Backup zurück, und das per Befehl: das ältere Paket einspielen und das Backup von vor dem Update wiederherstellen ([Backup, Wiederherstellen](backup.md#kern)). Alles, was seit dem Backup geändert wurde, fehlt dann. **Noch nicht umgesetzt:** ein Rückweg nach einem gelungenen Kern-Update ohne Backup oder im Browser.
- **Rückweg bei Modulen.** Scheitert ein Modul-Update, setzt der Supervisor sofort selbst zurück. Nach einem gelungenen Update lässt sich ein Modul **7 Tage** lang im Browser zurücksetzen, unter *Verwaltung → Module* auf der Seite des Moduls unter „Vorige Version“ ([Supervisor, Rückbau](supervisor.md#rückbau)).

## Support-Fenster

- Die jeweils **neueste Linie** bekommt alle Sicherheitsupdates, die erscheinen. Nach den Stufen unten sind das die Lücken der Stufen kritisch und hoch; mittlere und niedrige behebt das nächste Release.
- Die **vorige Linie** bekommt nach Erscheinen der neuen noch **3 Monate** Sicherheitsupdates der Stufen kritisch und hoch für das **Kern-Paket**. Begründung: Ein Verein hat so ein Quartal Zeit für das Update. Der einzelne, ehrenamtliche Maintainer pflegt in der Regel höchstens zwei Linien. Genauer: Es sind nach dem Schnittstellen-Release drei Monate lang drei: 2026.12 (bleibt geschützt, damit „Umsteigen“ übersprungen werden kann), „Umsteigen“ und „Schnittstellenmanagement“. Danach sind es wieder zwei.
- **Ältere Linien** bekommen nichts mehr.
- Bis zum Erscheinen von „Umsteigen“ ist 2026.12 die neueste Linie (Sicherheitsupdates `2026.12.7` usw.). Sie bekommt Sicherheitsupdates bis **3 Monate nach dem Schnittstellen-Release**, weil Vereine „Umsteigen“ überspringen dürfen.

**Module auf der vorigen Linie:** Die Zusage für die vorige Linie gilt nur für das Kern-Paket. Ein Katalog nennt je Modul nur eine Version. Eine Sicherheitskorrektur für ein Modul kommt deshalb in seiner nächsten Version, zusammen mit den Funktionen, die seit seiner letzten Version dazugekommen sind. Auf der vorigen Linie kommt sie nur an, solange diese Modulversion ohne neueren Kern läuft; braucht sie einen neueren Kern, kommt sie dort erst mit dem Kern-Update ([Module](#module)). Dass `packaging/catalog-floor` während des Support-Fensters nicht steigt, ist nicht zugesagt.

Die Untergrenze in `packaging/catalog-floor` sagt nur, dass ältere Installationen einen signierten Modul-Katalog weiter annehmen und betrieben werden können. Sie verspricht keine Sicherheitsupdates (wie in [CONTRIBUTING.md](../CONTRIBUTING.md)).

## Sicherheitsupdates – Einstufung und Fristen

Eingestuft wird mit **CVSS 4.0**, ergänzt um eine Regel für VereinOS:

| Stufe | Wann | Behoben |
| --- | --- | --- |
| **Kritisch** | CVSS ≥ 9,0 oder aktiv ausgenutzt | Sicherheitsupdate, Ziel höchstens **72 Stunden** |
| **Hoch** | CVSS 7,0–8,9, oder Unbefugte können personenbezogene Daten von Mitgliedern lesen oder ändern, Rechte ausweiten oder Code auf dem Server ausführen, unabhängig vom Wert | Sicherheitsupdate, Ziel höchstens **7 Tage** |
| **Mittel**, **niedrig** | alles andere | im nächsten Release |

- Die Fristen zählen ab der bestätigten Einstufung und sind **Ziele, keine Garantie**: VereinOS betreut ein Maintainer ehrenamtlich. Begründung der Zahlen: 72 Stunden lassen bei einer kritischen Lücke ein Wochenende für Fix, verkürzte Abnahme und Signatur; 7 Tage reichen bei einer hohen für dieselben Schritte neben Beruf und Alltag.
- Die **Eingangsbestätigung** einer Meldung kommt innerhalb einer Woche, wie bisher.
- Die eigene Regel für „hoch“ gibt es, weil ein Verein vor allem Daten seiner Mitglieder schützt: Eine Lücke, die an diese Daten heranführt, ist ernst, auch wenn ihr CVSS-Wert niedriger ausfällt.
- **Abhängigkeiten** (Go, npm, Basis-Images) werden genauso eingestuft, und zwar danach, wie sich die Lücke in VereinOS auswirkt, nicht nach dem Wert beim Hersteller.
- **Meldeweg** wie in [`SECURITY.md`](../SECURITY.md#lücken-melden).

## Hotfix-Weg

Für den Maintainer: So entsteht ein Sicherheitsupdate `YYYY.M.N` auf einer Linie.

1. **Sperrfrist:** Bis zur Veröffentlichung bleiben Fix, Branch `release/YYYY.M` und ein etwaiger Fabrik-Job lokal oder in einem privaten Repository. Nichts davon kommt vorher auf GitHub, denn aus einem öffentlichen Diff lässt sich ein Angriff ableiten, bevor ein signiertes Paket da ist.
2. Der Branch `release/YYYY.M` entsteht lokal vom **neuesten Tag der Linie** (falls es ihn noch nicht gibt), also vom Stand, den die Vereine heute haben. Ein älterer Tag wie `vYYYY.M.0` wäre falsch: Ihm fehlten die früheren Sicherheitsupdates der Linie. Bei der Linie 2026.12 gibt es keinen Tag `v2026.12.0`, der neueste Tag ist `v2026.12.6`. Der Fix entsteht dort und lokal auch für `main` (Cherry-Pick in die Richtung, die weniger Anpassung braucht).
3. Der Fix enthält nur die Korrektur: keine Funktionen und keine Migration, außer der Fix braucht sie unbedingt.
4. `./scripts/check`, dann die verkürzte [Abnahme](abnahme-debian-vm.md): Installation, Update von der vorigen Version der Linie, der betroffene Ablauf.
5. `./scripts/release YYYY.M.N` auf dem Branch und `scripts/release-sign`, Bau und Signatur wie unter [Release bauen](installation.md#release-bauen-maintainer).
6. **Veröffentlichung, alles zusammen:** Push von `main` und `release/YYYY.M`, das Tag `vYYYY.M.N` und das GitHub-Release mit dem Hinweis „Sicherheitsupdate“: Stufe und betroffene Versionen, aber keine Einzelheiten zur Ausnutzung vor der Offenlegung. Ein Eintrag in `factory/backlog.md` kommt erst danach, ebenfalls ohne Einzelheiten zur Ausnutzung.
7. Betrifft der Fix nur ein Modul, gibt es eine neue Modulversion über den signierten Katalog (`scripts/catalog-sign`, siehe [Neue Modul-Versionen ohne neues Paket](installation.md#neue-modul-versionen-ohne-neues-paket)) und kein Kern-Paket. Sperrfrist und Veröffentlichung gelten genauso. Weil der Katalog je Modul nur eine Version nennt, bringt die neue Modulversion auch die Funktionen seit der letzten mit (siehe [Support-Fenster](#support-fenster)); neue Funktionen kommen deshalb möglichst nicht in eine Modulversion, solange eine Sicherheitskorrektur aussteht.

**Noch nicht umgesetzt:** Signaturen an den Images (cosign), ein apt-Repository und eine automatische Benachrichtigung der Vereine über Sicherheitsupdates. Ein Verein erfährt von einem Sicherheitsupdate über die [Release-Seite auf GitHub](https://github.com/vereinos/vereinos/releases).

## Module

- Module haben eigene Versionen `YYYY.M.N` und erscheinen **jederzeit** über den signierten Katalog, unabhängig vom Kern-Zyklus. Bei ihnen ist `M` der Monat des Erscheinens, nicht das Release.
- Neue Manifest-Felder und Verträge kommen nur mit Kern-Releases (siehe [Stabilität der `sdk/`-Verträge](#stabilität-der-sdk-verträge)).
- **Kompatibilität heute:** Ein signierter Katalog passt zu jeder Kernversion ab der Untergrenze in `packaging/catalog-floor`. Ein Modul, dessen neues Manifest einen neueren Kern braucht, lässt der Maintainer im signierten Katalog weg; auf einem älteren Kern kommt es, auch mit seinen Sicherheitskorrekturen, erst nach dem Kern-Update ([Installation, Neue Modul-Versionen ohne neues Paket](installation.md#neue-modul-versionen-ohne-neues-paket)).
- **Noch nicht umgesetzt:** Einen ausdrücklichen Bereich wie „passt zu Kern X bis Y“ im Manifest gibt es nicht (siehe [Später](#später)).
- **Module anderer Anbieter** folgen eigenen Regeln. Worauf sie bei älteren Kernen achten, steht in [Module anbieten, Updates herausgeben](module-anbieten.md#updates).

## Später

- Feld im Manifest für den Kernbereich (etwa `core: {"min": …}`) samt Prüfung im Supervisor.
- Automatischer Test für den Sprung über zwei Releases (Datenbank von `vYYYY.M.0` migrieren).
- Hinweis „Sicherheitsupdate verfügbar“ in der Verwaltung, `govulncheck` in `./scripts/check`.
- Hilfeseite „Updates und Versionen“ mit Link aus *Verwaltung → System*.
