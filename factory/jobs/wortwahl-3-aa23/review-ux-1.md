# UX-Review Runde 1

Geprüft: Diff `main...HEAD` (Locales, Go-Texte der Datenschutz-Verzeichnisse), build.md. Keine Browserchecks.

## Befunde
1. [niedrig] spenden `roleHint` (de) – „an die Funktion mit der Kennung „vorstand““ ist genau und passt zur Hilfe. Für Laien klingt „Kennung“ technisch, aber das Feld verlangt tatsächlich eine Kennung; „vorstand“ als Beispiel genügt. → Kein Handlungsbedarf; optional „Kennung (z. B. „vorstand“)“ im Feldlabel.
2. [niedrig] chat Datenschutz-Text „Leitung oder Mitglied“ (records.go) – Es geht um die Rolle in der Gruppe. „Leitung“ kann mit der Vereinsleitung verwechselt werden. Es ist ein Text für das Verzeichnis, kein Bedienelement. → Akzeptabel, optional „Gruppenleitung oder Mitglied“.
3. [niedrig] imkerei „Seite der Teilung (Muttervolk oder Ableger)“ – verständlicher als „Rolle“, der Klammerzusatz erklärt es. Nur im Verzeichnis, nicht in der Bedienung. → OK.
4. [niedrig] Englisch behält „role“/„account“ wie der Kern, während Deutsch „Funktion“/„Zugang“ sagt. Das ist bewusst und mit dem Kern abgestimmt. → Kein Handlungsbedarf.
5. [niedrig] chat Kurzlabel „Gruppe für eine Funktion“ (aria-label) – länger, aber verständlich; laut Build bei 360 px unauffällig. → OK.

Bestätigt:
- Bank- und DATEV-Konten bleiben „Konto“ („Konto erloschen“, „Mitglied, dem das Konto gehört“, DATEV-Konten). Anmeldekonten heißen durchgängig „Zugang“. Das ist korrekt und eindeutig.
- „Unter Mein Zugang → Meine Helfer“ entspricht den Menünamen im Kern (`auth.account.title` = „Mein Zugang“, „Meine Helfer“).
- „frag die Administration deines Vereins“ statt „Vorstand“ ist in spenden und beitraege einheitlich. Die Fehlermeldungen sagen, was zu tun ist.
- Imkerei-Warteschlange: „anderer Zugang“ ist durchgehend, Handlungsanweisung („mit dem vorigen Zugang anmelden“) bleibt klar. „Freigabe von {{name}}“ ist verständlich und kommt aus dem Kern.
- Chat: „Funktion“ ist durchgängig in Liste, Verlauf, Fehlern und Leerzustand („Du hast gerade keine Funktion …“).
- Zustände (leer, nicht verfügbar, ohne Recht) sind weiterhin mit Text abgedeckt. Es sind keine neuen Abläufe oder Assistenten betroffen.

Urteil: OK
