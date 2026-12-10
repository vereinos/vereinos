# Freigaben

Mit dem **Vier-Augen-Prinzip** wirken manche Schritte erst, wenn eine zweite Person sie bestätigt – welche, steht unter [Was steht unter Vier-Augen?](/hilfe/finanzen-vier-augen#umfang) Bis dahin ist es eine **Freigabe**: Es ändert sich noch nichts. Eingeschaltet wird das Prinzip unter **Einrichten** ([Vier-Augen-Prinzip](/hilfe/finanzen-einrichten#vier-augen)). **Tipp:** Richte zuerst Konten und Anfangsbestände ein und schalte das Prinzip danach ein ([Reihenfolge](/hilfe/finanzen-vier-augen#reihenfolge)). Darf außer dir niemand bestätigen, siehe [Nur eine Person](/hilfe/finanzen-vier-augen#eine-person).

So kommst du hin: Im **Kassenbuch** steht oben „… Freigaben warten …“ mit dem Link **Zu den Freigaben**, sobald etwas offen ist. Eine Buchung mit offener Freigabe trägt „Storno wartet auf Freigabe“, statt „Stornieren“ steht dort **Zur Freigabe**. Jede Person sieht die Freigaben, die sie entscheiden darf, und ihre eigenen; Teilkassen nur Stornos und Zählungen auf ihren eigenen Konten.

| Freigabe | Beantragt, wer … | Bestätigen oder ablehnen darf, wer … |
| --- | --- | --- |
| Storno | **Buchen** hat | **Buchen** oder **Bestätigen** hat |
| Vier-Augen-Prinzip ausschalten | **Kasse einrichten** hat | **Bestätigen** oder **Kasse einrichten** hat (nicht **Buchen** allein) |
| Jahresabschluss | **Abschließen** hat | **Abschließen** oder **Bestätigen** hat |
| Festkasse öffnen, Kasse schließen | **Kasse einrichten** und **Buchen** hat | **Bestätigen** hat, oder **Kasse einrichten** und **Buchen** zusammen (nicht **Buchen** allein) |
| [Kontoänderung](/hilfe/finanzen-vier-augen#umfang) | **Kasse einrichten** hat | **Bestätigen** oder **Kasse einrichten** hat (nicht **Buchen** allein) |
| [Zählung mit Differenz](/hilfe/finanzen-vier-augen#zaehlung) | **Buchen** hat, auch eine Teilkasse | **Buchen** oder **Bestätigen** hat (nie eine Teilkasse) |

## Beantragen {#beantragen}

Ist das Prinzip eingeschaltet, sagt der Dialog oben, dass eine zweite Person binnen 7 Tagen bestätigen muss, und der Knopf heißt „… beantragen“:

- **Storno:** Tag und Grund wie sonst, dann **Storno beantragen**.
- **Ausschalten** (unter Einrichten) und **Jahresabschluss:** Das Jahr bleibt bis zur Bestätigung offen.
- **Festkasse öffnen** und **Kasse schließen:** Bis dahin gibt es die neue Kasse nicht, die alte bleibt offen. **Zählung beantragen** (eine Differenz einer Kasse mit Einzelbuchungen): Bis dahin gilt die Kasse als nicht gezählt.
- **Einrichten → Konten:** **Anlegen beantragen**, **Deaktivieren beantragen**, **Wieder aktivieren beantragen**, **Kassenart beantragen**, **Zuordnung beantragen**, **Anfangsbestand beantragen**. Änderst du zugleich Name, Bereich oder IBAN-Ziffern, speichert die Kasse diese sofort und beantragt nur die Kassenart.

Danach meldet die Kasse „… beantragt – wartet auf Freigabe“ mit einem Link zu den Freigaben und sagt, wer davon erfährt ([Wer bekommt Bescheid?](#bescheid)). Je Buchung (bei einer Umbuchung je Paar), Jahr, Kürzel, Kasse, Konto und für das Ausschalten wartet höchstens ein Antrag.

## Wer bekommt Bescheid? {#bescheid}

Die **Funktion für Benachrichtigungen** (Einrichten → Einstellungen, Vorgabe Vorstand) bekommt beim Antrag eine Nachricht „Freigabe wartet“ in VereinOS: dass und bis wann etwas wartet, beim Abschluss das Jahr, bei einer Kasse ihr Kürzel – keine Namen, Beträge oder Gründe. Ein Tipp darauf führt zu den Freigaben. Die Kasse sagt dann: „Wer die Funktion für Benachrichtigungen hat, bekommt eine Nachricht.“ **Tipp:** Wähle eine Funktion, deren Inhaber bestätigen dürfen. Abschalten kann jede Person die Art „Freigabe wartet“ in ihren Einstellungen.

Kam die Nachricht nicht an, sagt die Kasse: „Sag ihr Bescheid – sie bekommt keine Nachricht.“ Dann sag der zweiten Person selbst Bescheid; sie sieht den Antrag, sobald sie Kassenbuch oder Freigaben öffnet. Steht der Satz dauerhaft da, fehlt meist ein Handgriff nach dem Update auf 2026.11.51 – für die **Administration**: Ein Update über **Verwaltung → Module** fragt nach Zustimmung zur neuen Art; stimme zu. Wer das Modul auf der Kommandozeile registriert hat, ruft `vos-core oidc-client set --manifest …` erneut auf (siehe README der Vereinskasse).

## Entscheiden {#entscheiden}

Jede Karte zeigt, wann beantragt wurde, bis wann die Freigabe läuft und was sich ändert:

- **Storno:** die Buchung (Belegnummer, Konto, Betrag, Tag, Text), **Tag des Stornos** und **Grund**.
- **Jahresabschluss {Jahr}:** die Zahl der Kontoauszüge und Übertragskorrekturen; der Dialog zeigt jeden Betrag und Grund.
- **Festkasse {Kürzel} öffnen:** Name, Bereich, Herkunft und Betrag des Wechselgelds, Tag. **Kasse {Kürzel} schließen:** Zielkonto, Tag der Zählung, Bestand.
- **Kasse {Kürzel}: Zählung mit Differenz:** Tag, Gezählt, Laut Kassenbuch, Differenz, Begründung, Bereich und Kategorie; der Dialog zeigt dazu die Stückelung.
- **Konto {Kürzel}: {Feld}:** „vorher → nachher“ (Funktionen mit Namen, Beträge in Euro, beim Deaktivieren und Aktivieren den Bestand).
- **Unbekannte Freigabe:** nur ihr Code, kein „Bestätigen“.

Wer entscheidet:

- **Dein eigener Antrag** trägt „Von dir beantragt“. Bestätigen muss eine andere Person; du kannst ihn nur **Zurückziehen**.
- **Ein fremder Antrag**: Mit dem passenden Recht (Tabelle oben) tippst du **Bestätigen** oder **Ablehnen**. Der Dialog zeigt noch einmal genau, was geschieht. Bestätigt wirkt es sofort, im Namen der Person, die es beantragt hat.
- Fehlt dir das Recht, sagt die Karte, wer entscheidet. Eine **Teilkasse** allein entscheidet nie. Entscheiden geht nur zusammen mit dem Recht, das Kassenbuch anzusehen ([Wer entscheiden darf](/hilfe/finanzen-vier-augen#wer-entscheidet)).

Hat sich inzwischen etwas geändert – jemand anderes hat entschieden, die Freigabe ist abgelaufen oder ihr Inhalt passt nicht mehr –, ändert die Kasse nichts, lädt die Liste neu und sagt, was geschah. Lässt sich die Freigabe nicht ausführen (ein Storno auf einem gezählten Tag, ein Abschluss oder eine Kontoänderung nach einer neuen Buchung, auf einer Kasse wurde seit dem Antrag einer Zählung gebucht oder neu gezählt), bleibt sie offen und die Seite nennt den Grund. Die zweite Person **lehnt ab** oder bittet die anfragende Person, den Antrag **zurückzuziehen** und neu zu stellen – beim Abschluss nach einem Blick in die Prüfliste, bei einer Kasse nach einer neuen Zählung.

## Zustände {#zustaende}

- **Wartet** – noch nicht entschieden.
- **Bestätigt** – es ist geschehen: das Storno gebucht, das Prinzip aus, das Jahr abgeschlossen, die Kasse geöffnet bzw. geschlossen, das Konto geändert oder die Zählung gespeichert.
- **Abgelehnt** – eine zweite Person hat abgelehnt, alles bleibt, wie es war.
- **Zurückgezogen** – die beantragende Person hat den Antrag zurückgenommen.
- **Abgelaufen** – nach **7 Tagen** ohne Entscheidung verfällt der Antrag.

In den drei letzten Fällen geschieht nichts; ein neuer Antrag ist möglich. Unter **Erledigt** stehen die 20 neuesten, **Mehr anzeigen** zeigt je 20 weitere. Freigaben werden nach **1 Jahr** gelöscht; die Seite nennt keine Namen, nur „Von dir beantragt“. Gründe (auch einer Übertragskorrektur) sind Freitext – nenne darin **keine Namen**.
