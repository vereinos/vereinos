# Transport

Wer eine Test-Installation und eine Produktion betreibt, probiert neue Modul-Versionen und Rollen erst im Test aus. Ein **Transport** bringt die Module der Produktion danach auf genau diese Versionen, mit einem Backup aller Module vorher, und übernimmt die eigenen Rollen des Vereins. Du brauchst dafür das Recht „Transport anwenden“ (`core.transport.apply`); die Rolle `admin` hat es. Den Assistenten findest du unter **Verwaltung → Transport**.

## Stand vorbereiten {#vorbereiten}

Der **Stand** ist eine kleine JSON-Datei mit den Versionen von Kern und Modulen, den Einstellungen ohne Geheimnisse und den Rollen. Personenbezogene Daten stehen nicht darin.
1. Öffne auf der **Test-Installation** **Verwaltung → Transport** und wähle **Stand dieser Installation herunterladen**. Dafür brauchst du dort die Rechte `core.system.read` und `core.roles.read`.
2. Öffne auf der **Produktion** **Verwaltung → Transport** und wähle diese Datei aus. Sie geht nur an die Produktion, die nichts davon speichert.

Die Datei darf höchstens 1 MiB groß sein. Wer lieber im Terminal arbeitet, holt sie mit `vos stand show --out test.json`.

## Den Plan lesen {#plan}

Die Produktion vergleicht die Datei mit ihrem eigenen Stand und zeigt den Plan. Noch ändert sich nichts.
- **Modul-Updates:** je Modul „von → nach“. Vor den Updates sichert der Supervisor alle Module.
- **Kern:** Braucht der Plan einen neueren Kern, steht das nur als Hinweis da, siehe [Kern-Update](#kern-update).
- **Hindernisse:** etwa eine ältere Version in der Datei (Zurückstufen geht nicht), ein Entwicklungsstand statt einer veröffentlichten Version oder ein Stand ohne Module, weil dort kein Supervisor läuft.
- **Rollen:** neue Rollen und geänderte Rollen, je mit den Rechten, die dazukommen. Rechte, die wegfallen, stehen getrennt und farbig hervorgehoben, zusammen mit der Zahl der Konten, die diese Rolle haben: Sie verlieren diese Rechte, wenn keine andere Rolle sie ihnen gibt. Wer welche Rolle hat, ändert der Transport nie.
- **Konfiguration (von Hand):** die Aufbewahrungsfrist der Mitglieder und der Speicherplatz des Postfachs, wenn sie sich unterscheiden, je mit „alt → neu“ und den Befehlen für den Server, siehe [Konfiguration von Hand](#konfiguration).
- **Hinweise:** andere Einstellungen, die sich unterscheiden (Werte dieser Installation wie die Adresse, die ein Transport nie überträgt), Rollen, die nur in der Produktion stehen (der Transport löscht nie eine Rolle), eingebaute Rollen wie `admin` (sie kommen mit der Version von VereinOS) und Module, die nur in der Produktion laufen. Der Transport ändert sie nicht und entfernt nie ein Modul.

Ist ein Modul neu, installiere es zuerst unter **Verwaltung → Module**, siehe [Modul installieren](/hilfe/module#installieren). Bekäme eine Rolle ein Recht, das die Produktion nicht kennt, fehlt dort das Modul dazu oder es ist älter: Aktualisiere zuerst das Modul. Steht da, es gebe nichts zu transportieren, hat die Produktion schon diese Versionen und Rollen.

## Freigeben {#freigeben}

Unter **Transport freigeben** steht noch einmal die Liste. **Transport starten** fragt nach deinem Passkey (oder dem Code deiner Authenticator-App). Zuerst passt VereinOS die Rollen an, alle auf einmal oder keine. Du kannst dabei nur Rechte vergeben oder wegnehmen, die du selbst hast; sonst ändert sich nichts, und die Seite sagt es dir. Hat sich die Produktion seit dem Plan geändert, etwa weil jemand ein Modul aktualisiert oder eine Rolle geändert hat, zeigt die Seite den neuen Plan, und du prüfst ihn noch einmal. Es läuft immer nur ein Vorgang des Supervisors; läuft schon einer, versuche es ein paar Minuten später. Starten die Modul-Updates nicht, bleiben die Rollen angepasst, und der neue Plan enthält nur noch die Module.

## Fortschritt {#fortschritt}

Die Seite zeigt zuerst **Rollen angepasst**, dann je Modul, ob es wartet, aktualisiert wird, fertig ist, fehlschlug oder übersprungen wurde. Du kannst sie schließen: Der Transport läuft auf dem Server weiter, und öffnest du **Verwaltung → Transport** wieder, siehst du ihn. Am Ende fragt die Seite den Plan noch einmal ab. Gibt es nichts mehr zu transportieren, steht dort **Transport bestätigt**. Jede Freigabe und ihr Ergebnis stehen im Prüfprotokoll. Darin hält VereinOS fest, wer wann eine Aktion in der Verwaltung ausgelöst hat, ohne Namen oder Inhalte. So lässt sich später nachweisen, wer den Transport freigegeben hat.

## Wenn etwas schiefgeht {#fehler}

Beim ersten Fehler hört der Supervisor auf. Das betroffene Modul setzt er selbst auf die alte Version zurück; die weiteren Module bleiben, wie sie waren, schon aktualisierte behalten die neue Version. Ein Modul mit eigener Datenbank wartet danach auf die Wiederherstellung seines Backups von vor dem Update, siehe [Starten, anhalten und sichern](/hilfe/module#starten-anhalten). Scheitert schon das Backup am Anfang, etwa weil der Schlüssel fehlt ([Schlüssel anlegen](/hilfe/backup#schluessel)), ändert sich nichts. Das Backup aller Module liegt im Backup-Ordner des Servers. Rollen sichert der Transport nicht vorher: Was sich an einer Rolle geändert hat, zeigt das Prüfprotokoll, zurücksetzen kannst du es unter **Verwaltung → Rollen**.

## Konfiguration von Hand {#konfiguration}

Zwei Einstellungen nimmt ein Transport mit: die **Aufbewahrungsfrist der Mitglieder** (`member_retention_years`, 0 bis 10 Jahre) und den **Speicherplatz des Postfachs** (`inbox_quota_mb`). Alle anderen gehören zu dieser Installation und bleiben, wie sie sind. Die Einstellungen stehen in einer Datei auf dem Server, die VereinOS selbst nicht ändert und nur beim Start liest. Darum steht im Plan „Diese Einstellungen ändert die Administration auf dem Server“, und es gibt kein „Transport starten“.

So geht es weiter:
1. Die Person, die den Server betreut, führt die Befehle aus dem Plan der Reihe nach aus, etwa `sudo vos-core config set member_retention_years 2 &&` und danach `sudo systemctl restart vos-core`. **Befehle kopieren** legt alle in die Zwischenablage. Das `&&` am Zeilenende verkettet sie: Eingefügt laufen sie als ein Befehl, und schlägt einer fehl, laufen die folgenden nicht.
2. Danach wählst du die Datei hier noch einmal. Der neue Plan hat diese Einstellungen nicht mehr und lässt sich freigeben, wenn es noch Module oder Rollen zu transportieren gibt.

**Kürzere Frist:** Ist die Aufbewahrungsfrist in der Datei kürzer, steht im Plan eine Warnung. Nach dem Neustart löscht VereinOS sofort alle ausgetretenen Mitglieder, deren kürzere Frist abgelaufen ist, und zwar endgültig, siehe [Mitglieder](https://codeberg.org/oerm/vereinos/src/branch/main/docs/mitglieder.md#löschfrist). Bei der Frist 0 sind das alle ausgetretenen Mitglieder. Darum ist der erste Befehl dann `sudo -u vereinos vos-core backup create`: Er sichert den Kern mit den Mitgliedern. Das Backup vor dem Transport sichert nur die Module, und bei einer Einstellung von Hand läuft es gar nicht. Endet das Backup mit Fehler, laufen die übrigen Befehle dank `&&` nicht; fehlt der Schlüssel für Backups, meldet der Befehl das ([Schlüssel anlegen](/hilfe/backup#schluessel)). Nur aus diesem Backup kommen gelöschte Mitglieder zurück.

## Kern-Update {#kern-update}

Den Kern aktualisiert der Transport nicht. Erst das neue Paket von VereinOS bringt die neuen Modul-Versionen mit; darum kommt es zuerst. Die Person, die den Server betreut, lädt das Paket der Version der Test-Installation herunter, prüft Signatur und Prüfsumme und spielt es mit `sudo apt-get install ./vereinos_<version>_<arch>.deb` ein. Die genauen Befehle stehen in der [Installationsanleitung](https://codeberg.org/oerm/vereinos/src/branch/main/docs/installation.md#update). Vorher sichern: `sudo systemctl start vos-core-backup vos-supervisor-backup`. Danach wählst du die Datei hier noch einmal.
