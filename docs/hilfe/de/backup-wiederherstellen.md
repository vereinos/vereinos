# Backup wiederherstellen

Mit einem Backup setzt du die Vereinsdaten in VereinOS auf einen früheren Stand zurück: Mitglieder, Zugänge, Funktionen, Einstellungen und Postfach. Das hilft nach einem schweren Fehler oder auf einem neuen Server. Die Module behalten ihre Daten.

## Bevor du anfängst {#vorher}

- Du brauchst einen Computer. Auf dem Handy zeigt VereinOS nur einen Hinweis.
- Wiederherstellen darf, wer Module **und** Zugänge verwalten darf, also die Administration.
- Halte die **Identität** bereit. Das ist der geheime Schlüssel, den du beim [Einrichten der Backups](/hilfe/backup#einrichten) gespeichert hast. Sie beginnt mit `AGE-SECRET-KEY-`.
- Sag den anderen Bescheid: Alle müssen sich danach neu anmelden.

Willst du nur Mitglieder aus einer Tabelle ergänzen, nimm **Daten importieren**. Das ersetzt nichts.

## So geht es {#ablauf}

1. Öffne **Verwaltung → Backup** und wähle **Backup wiederherstellen**.
2. Wähle ein Backup auf diesem Server, meist das neueste. Ein Backup von der Kopie außer Haus lädst du erst auf deinen Computer und dann mit **Datei hochladen** hoch.
3. Füge die Identität ein oder lies sie aus der Datei, dann **Prüfen**. Der Server entschlüsselt und prüft das Backup. Das dauert je nach Größe einige Minuten.
4. **Was passiert** zeigt Datum und Alter des Backups, die Version, den Verein und die Zahlen. Lies das in Ruhe.
5. **Wiederherstellen** fragt nach deinem Passkey. Erst jetzt ändert sich etwas.
6. Der Server legt vorher ein Backup des jetzigen Stands an, hält VereinOS an, setzt die Daten ein und startet neu. Die Seite zeigt die Schritte und wartet. Danach siehst du „Fertig, das Backup ist eingespielt“. Melde dich mit **Zur Anmeldung** neu an. Du landest wieder auf **Backup**, oben steht das Ergebnis.

**Später** schließt den Assistenten. Ein geprüftes Backup wartet dann bis zu 60 Minuten auf der Seite **Backup** unter **Fortsetzen**. **Jetzt nicht** verwirft es.

## Was sich ändert {#folgen}

- **Alles seit dem Backup wird ersetzt.** Neue Mitglieder, Zugänge, Funktionen und Einstellungen seitdem fehlen danach.
- Auch was du seitdem beendet hast, kehrt zurück: gesperrte Zugänge sind wieder offen, widerrufene Einladungen und Links für Gäste gelten wieder. Prüfe das danach unter **Verwaltung → Personen** (auch **Weitere Zugänge**), und sperre oder widerrufe es noch einmal.
- Mitglieder und Zugänge, die seit dem Backup gelöscht wurden, löscht VereinOS von selbst noch einmal. Gelöschte Dokumente lösche bitte von Hand erneut.
- Alle Anmeldungen enden. Passkeys und Authenticator-Apps bleiben gültig.
- Der vorige Stand bleibt 7 Tage gesichert auf dem Server, dann löscht VereinOS ihn.

Die Karte mit dem Ergebnis oben auf der Seite **Backup** erinnert an diese Prüfung. Bis du dort **Verstanden** wählst, zeigt auch die Übersicht der **Verwaltung** eine Zeile dazu.

## Identität {#identitaet}

VereinOS nutzt die Identität nur für die Prüfung und speichert sie nicht. Hast du den Verdacht, dass jemand Fremdes Zugriff auf den Server hatte, richte danach einen neuen Schlüssel ein ([Backup einrichten](/hilfe/backup#einrichten)). Ohne Identität lässt sich kein Backup öffnen, von niemandem.

**Identität verloren?** Dann bleiben die Backups mit diesem Schlüssel für immer zu, auch für VereinOS. Richte gleich einen neuen Schlüssel ein ([Backup einrichten](/hilfe/backup#einrichten)), damit sich die nächsten Backups wieder öffnen lassen.

## Wenn es nicht klappt {#probleme}

- **Identität passt nicht:** Gibt es mehrere, etwa nach einem Wechsel, versuche die andere.
- **Backup beschädigt:** Nimm ein anderes, älteres Backup.
- **Neuere Version:** Das Backup stammt von einem neueren VereinOS. Aktualisiere zuerst ([Kern aktualisieren](/hilfe/kern-update)).
- **Anderer Server:** Das Backup stammt von einer anderen Installation. Im Browser geht das nur auf einem frisch eingerichteten Server; dort tippst du zur Sicherheit den Namen des Vereins ab. Soll es auf diesen Server, gib das der Person, die den Server betreut: Sie richtet VereinOS neu ein oder spielt das Backup nach der Anleitung [Backup und Wiederherstellung](https://codeberg.org/oerm/vereinos/src/branch/main/docs/backup.md#kern) ein.
- **Niemand könnte sich anmelden:** Im Backup hat niemand Administration mit Passkey oder Authenticator-App. Dann ist die Wiederherstellung gesperrt.
- **Gerade läuft schon etwas anderes:** Ein Kern-Update, ein Transport oder ein Auftrag für die Module läuft. Warte, bis er fertig ist, und versuche es noch einmal. Dasselbe gilt für das Ergebnis „Gleichzeitig lief ein Update von VereinOS“: Es hat sich nichts geändert.
- **Auftrag nicht übernommen:** Auf dem Server fehlt der Dienst dafür, etwa in einer Testumgebung. Es hat sich nichts geändert.

Das Ergebnis steht danach oben auf der Seite **Backup**. „**Wiederherstellung abgelehnt, nichts geändert**“ sagt es schon. „**Wiederherstellung zurückgenommen**“ heißt: Es ging etwas schief, und VereinOS ist von selbst zum vorigen Stand zurückgekehrt. „**Wiederherstellung gescheitert – VereinOS braucht Hilfe**“ heißt: Auch das Zurückkehren ist gescheitert. Lade dann das Protokoll herunter und gib es der Person, die den Server betreut. Für sie steht der Weg in der Anleitung [Backup und Wiederherstellung](https://codeberg.org/oerm/vereinos/src/branch/main/docs/backup.md#im-browser). Der vorige Stand ist nicht verloren.
