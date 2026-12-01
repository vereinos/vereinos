# Freigaben

Mit dem **Vier-Augen-Prinzip** wirken ein Storno in der [Vereinskasse](/hilfe/finanzen#storno), ein [Jahresabschluss](/hilfe/finanzen-abschluss), das Öffnen und Schließen einer [Festkasse](/hilfe/finanzen-festkasse), fünf Änderungen an Konten und das Ausschalten des Prinzips selbst erst, wenn eine zweite Person sie bestätigt. Bis dahin ist es eine **Freigabe**: Es ändert sich noch nichts. Eingeschaltet wird das Prinzip unter **Einrichten** ([Vier-Augen-Prinzip](/hilfe/finanzen-einrichten#vier-augen)). Was genau darunter fällt und was nicht, steht unter [Was steht unter Vier-Augen?](#umfang)

So kommst du hin: Im **Kassenbuch** steht oben „… Freigaben warten …“ mit dem Link **Zu den Freigaben**, sobald etwas offen ist. Eine Buchung mit offener Freigabe trägt „Storno wartet auf Freigabe“, statt „Stornieren“ steht dort **Zur Freigabe**. Jede Person sieht die Freigaben, die sie entscheiden darf, und ihre eigenen; Teilkassen nur Stornos auf ihren eigenen Konten.

| Freigabe | Beantragt, wer … | Bestätigen oder ablehnen darf, wer … |
| --- | --- | --- |
| Storno | **Buchen** hat | **Buchen** oder **Bestätigen** hat |
| Vier-Augen-Prinzip ausschalten | **Kasse einrichten** hat | **Bestätigen** oder **Kasse einrichten** hat (nicht **Buchen** allein) |
| Jahresabschluss | **Abschließen** hat | **Abschließen** oder **Bestätigen** hat |
| Festkasse öffnen, Kasse schließen | **Kasse einrichten** und **Buchen** hat | **Bestätigen** hat, oder **Kasse einrichten** und **Buchen** zusammen (nicht **Buchen** allein) |
| Kontoänderung (siehe unten) | **Kasse einrichten** hat | **Bestätigen** oder **Kasse einrichten** hat (nicht **Buchen** allein) |

## Was steht unter Vier-Augen? {#umfang}

- **Braucht eine zweite Person:** Storno, Jahresabschluss, Festkasse öffnen und Kasse schließen, das Ausschalten des Prinzips und diese fünf Kontoänderungen: ein Konto anlegen (Girokonto oder Barkasse), ein Konto deaktivieren, die Kassenart ändern, Rollen einer Teilkasse zuordnen und den Anfangsbestand von Hand setzen.
- **Wirkt sofort, ohne zweite Person:** Buchungen, Zählungen samt Kassendifferenz, Name, Bereich und IBAN-Ziffern eines Kontos, ein Konto wieder aktivieren, Kategorien, Kostenstellen, der Haushaltsplan und die übrigen Einstellungen – auch die Rolle für Benachrichtigungen.

## Beantragen {#beantragen}

Ist das Prinzip eingeschaltet, sagt der Storno-Dialog: „Eine zweite Person muss das Storno binnen 7 Tagen bestätigen …“ Du gibst Tag und Grund an wie sonst und tippst **Storno beantragen**. Danach meldet das Kassenbuch „Storno … beantragt“ mit einem Link zu den Freigaben und sagt, wer davon erfährt ([Wer bekommt Bescheid?](#bescheid)). Je Buchung (bei einer Umbuchung je Paar) wartet höchstens ein Antrag.

Genauso beim **Ausschalten** unter Einrichten („Ausschalten beantragt – wartet auf Freigabe“) und beim **Jahresabschluss** („Abschluss … beantragt – wartet auf Freigabe“; das Jahr bleibt bis zur Bestätigung offen). Ebenso **Festkasse öffnen** und **Kasse schließen** („… beantragt – wartet auf Freigabe“; bis dahin gibt es die neue Kasse nicht, die alte bleibt offen). Unter **Einrichten → Konten** heißen die Knöpfe dann **Anlegen beantragen**, **Deaktivieren beantragen**, **Kassenart beantragen**, **Zuordnung beantragen** und **Anfangsbestand beantragen**; änderst du zugleich Name, Bereich oder IBAN-Ziffern, speichert die Kasse diese sofort und beantragt nur die Kassenart. Je Jahr, Kürzel, Kasse, Konto und für das Ausschalten wartet höchstens ein Antrag.

## Wer bekommt Bescheid? {#bescheid}

Die **Rolle für Benachrichtigungen** (Einrichten → Einstellungen, Vorgabe Vorstand) bekommt beim Antrag eine Nachricht „Freigabe wartet“ in VereinOS: dass und bis wann etwas wartet, beim Abschluss das Jahr, bei einer Kasse ihr Kürzel – keine Namen, Beträge oder Gründe. Ein Tipp darauf führt zu den Freigaben. Die Kasse sagt dann: „Wer die Rolle für Benachrichtigungen hat, bekommt eine Nachricht.“ **Tipp:** Wähle eine Rolle, deren Mitglieder bestätigen dürfen. Abschalten kann jedes Konto die Art „Freigabe wartet“ in seinen Einstellungen.

Kam die Nachricht nicht an, sagt die Kasse: „Sag ihr Bescheid – sie bekommt keine Nachricht.“ Dann sag der zweiten Person selbst Bescheid; sie sieht den Antrag, sobald sie Kassenbuch oder Freigaben öffnet. Steht der Satz dauerhaft da, fehlt meist ein Handgriff nach dem Update auf 2026.11.51 – für die **Administration**: Ein Update über **Verwaltung → Module** fragt nach Zustimmung zur neuen Art; stimme zu. Wer das Modul auf der Kommandozeile registriert hat, ruft `vos-core oidc-client set --manifest …` erneut auf (siehe README der Vereinskasse).

## Entscheiden {#entscheiden}

Jede Karte zeigt, wann beantragt wurde und bis wann die Freigabe läuft. Ein **Storno** zeigt die Buchung (Belegnummer, Konto, Betrag, Tag, Text), den **Tag des Stornos** und den **Grund**. **Jahresabschluss {Jahr}** nennt die Zahl der Kontoauszüge und Übertragskorrekturen; der Dialog zeigt jeden Betrag und Grund. **Festkasse {Kürzel} öffnen** nennt Name, Bereich, Herkunft und Betrag des Wechselgelds und den Tag, **Kasse {Kürzel} schließen** Zielkonto, Tag der Zählung und Bestand. **Konto {Kürzel}: {Feld}** zeigt „vorher → nachher“ (Rollen mit Namen, Beträge in Euro, beim Deaktivieren den Bestand). Kennt die Seite eine Freigabe nicht, steht dort **Unbekannte Freigabe** mit ihrem Code und ohne „Bestätigen“.

- **Dein eigener Antrag** trägt „Von dir beantragt“. Bestätigen muss eine andere Person; du kannst ihn nur **Zurückziehen**.
- **Ein fremder Antrag**: Mit dem passenden Recht (Tabelle oben) tippst du **Bestätigen** oder **Ablehnen**. Der Dialog zeigt noch einmal genau, was geschieht. Bestätigt wirkt es sofort, im Namen der Person, die es beantragt hat.
- Fehlt dir das Recht, sagt die Karte, wer entscheidet. Eine **Teilkasse** allein entscheidet nie.

Hat sich inzwischen etwas geändert – jemand anderes hat entschieden, die Freigabe ist abgelaufen oder ihr Inhalt passt nicht mehr –, ändert die Kasse nichts, lädt die Liste neu und sagt, was geschah. Lässt sich die Freigabe beim Bestätigen nicht ausführen (ein Storno etwa, weil der Tag gezählt ist; ein Abschluss, weil seit dem Antrag gebucht wurde), bleibt sie offen und die Seite nennt den Grund. Beim Abschluss heißt das meist: Die zweite Person **lehnt ab** und sagt der anfragenden Person Bescheid; diese prüft die Prüfliste und **stellt einen neuen Antrag**. Wurde eine Kasse nach dem Antrag auf Schließen neu gezählt oder auf ihr gebucht, **lehnt die zweite Person ab** oder bittet die anfragende Person, den Antrag **zurückzuziehen, neu zu zählen und neu zu beantragen**. Hat sich ein Konto seit dem Antrag geändert (etwa eine neue Buchung vor dem Deaktivieren), gilt dasselbe: ablehnen oder um einen neuen Antrag bitten. Merkt die anfragende Person selbst, dass sich etwas geändert hat, zieht sie ihren Antrag zurück und stellt ihn neu.

## Zustände {#zustaende}

- **Wartet** – noch nicht entschieden.
- **Bestätigt** – es ist geschehen: das Storno gebucht, das Prinzip aus, das Jahr abgeschlossen, die Kasse geöffnet bzw. geschlossen oder das Konto geändert.
- **Abgelehnt** – eine zweite Person hat abgelehnt, alles bleibt, wie es war.
- **Zurückgezogen** – die beantragende Person hat den Antrag zurückgenommen.
- **Abgelaufen** – nach **7 Tagen** ohne Entscheidung verfällt der Antrag.

In den drei letzten Fällen geschieht nichts; ein neuer Antrag ist möglich. Unter **Erledigt** stehen die 20 neuesten, **Mehr anzeigen** zeigt je 20 weitere. Freigaben werden nach **1 Jahr** gelöscht; die Seite nennt keine Namen, nur „Von dir beantragt“. Gründe (auch einer Übertragskorrektur) sind Freitext – nenne darin **keine Namen**.

## Nur eine Person darf bestätigen? {#eine-person}

Die Kasse prüft nicht, ob es eine zweite Person gibt. Darf außer dir niemand bestätigen, kannst du das Prinzip nicht allein ausschalten, und deine Anträge verfallen nach 7 Tagen. Das ist Absicht: So kann niemand die Kontrolle allein umgehen. Der Weg: Wer in VereinOS Rollen verwaltet (meist die Administration), gibt unter **Verwaltung → Rollen** einer Rolle das Recht „Freigaben als zweite Person bestätigen“ (kurz **Bestätigen**) und vergibt sie unter **Verwaltung → Konten** einem zweiten Konto ([Rollen](/hilfe/rollen)). Danach stellst du den Antrag zum Ausschalten, und die Person mit dem zweiten Konto bestätigt ihn unter **Freigaben**.
