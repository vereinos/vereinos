# Rollen und Rechte

In VereinOS bekommt niemand Rechte direkt. Eine **Rolle** wie „Kassenwart“ bündelt Rechte, und Konten bekommen Rollen. Wer keine Rolle hat, kann nichts sehen oder ändern. Du findest die Rollen unter **Verwaltung → Rollen**. Zum Anlegen, Ändern und Löschen brauchst du das Recht „Rollen vergeben, entziehen und verwalten“ (`core.roles.write`); ohne es ist die Seite nur zu lesen. Vergeben und entziehen kannst du Rollen bei den **Konten**.

## Rolle anlegen {#anlegen}

**Rolle anlegen** fragt nach einem Namen und einer Kennung. Den Namen siehst du überall, du kannst ihn später mit **Umbenennen** ändern. Die Kennung schlägt VereinOS aus dem Namen vor, etwa `uebungsleitung-jugend` für „Übungsleitung Jugend“. Du kannst sie bis zum Speichern ändern, danach ist sie fest. Sie hat 2 bis 32 Zeichen: Kleinbuchstaben, Ziffern und Bindestriche, am Anfang ein Buchstabe. Ist sie schon vergeben, steht das am Feld.

## Rechte wählen {#rechte}

Die Rechte stehen in Gruppen: zuerst **Verein (Kern)**, dann je installiertem Modul eine Gruppe mit dem Namen des Moduls. Gruppen lassen sich zuklappen. Wähle nur, was für die Aufgabe nötig ist. **Rechte bearbeiten** ändert die Rechte einer bestehenden Rolle; wer die Rolle hat, bekommt die neuen Rechte sofort. Hat ein Modul für ein Recht keinen Namen, steht dort seine Kennung. Rechte eines Moduls, das nicht mehr installiert ist, stehen unter **Rechte entfernter Module**. Sie bleiben gespeichert und wirken wieder, wenn das Modul zurückkommt.

Die eingebaute Rolle **Administration** hat alle Rechte, auch die künftig installierter Module, außer „KI-Anwendungen verbinden“. Sie lässt sich weder ändern noch löschen.

## Niemand vergibt mehr, als er selbst hat {#ausweitung}

Damit sich niemand selbst mehr Rechte verschaffen kann, gilt: Du kannst einer Rolle nur Rechte geben oder nehmen, die du selbst hast. Andere Rechte sind ausgegraut, daneben steht „Du hast dieses Recht selbst nicht“. Eine Rolle mit Rechten, die du nicht hast, kannst du weder ändern noch umbenennen oder löschen; die Knöpfe sind aus und nennen den Grund. Wer die Administration hat, darf alles. Jede Änderung musst du mit Passkey oder Code bestätigen, wenn deine letzte Anmeldung länger als zehn Minuten her ist. Entscheidend ist immer die Prüfung im Kern; die Seite erklärt sie nur.

## Vorgeschlagene Rollen {#vorgeschlagene-rollen}

Module können beim Hinzufügen oder Aktualisieren Rollen vorschlagen (siehe [Vorgeschlagene Rollen](/hilfe/module#vorgeschlagene-rollen)). Was du dort auswählst, legt VereinOS hier an oder ergänzt eine bestehende Rolle um die Rechte des Moduls; danach sind es ganz normale Rollen, die du umbenennen, ändern und löschen kannst. Es gelten dieselben Regeln wie von Hand, und niemand bekommt eine Rolle dabei zugewiesen. Das Prüfprotokoll vermerkt solche Rollen mit dem Modul, das sie vorgeschlagen hat. Entfernst du das Modul, bleiben die Rollen.

## Rolle löschen {#loeschen}

Vor dem Löschen fragt VereinOS nach und nennt, wie viele Konten die Rolle haben. Diese Konten verlieren die Rolle und damit alle Rechte, die keine andere ihrer Rollen gibt. Hast du die Rolle selbst, warnt ein zusätzlicher Hinweis; nach dem Löschen werden deine Rechte neu geladen. Das Prüfprotokoll hält das Löschen und jedes Entziehen fest. Rückgängig machen geht nicht: Lege die Rolle bei Bedarf neu an und vergib sie wieder.
