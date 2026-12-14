# UX-Review Runde 1

Geprüft: Einladungsmail, Auskunftsbericht, Push-Text, Verarbeitungsverzeichnis (records.go, de), obere Leiste, recover-Hinweis. Es sind nur Texte geändert, keine Abläufe. Assistent, Zustände und CLI-Aufbau sind nicht betroffen.

## Befunde
1. [niedrig] web/topbar/src/locales/de.json `security` – Die obere Leiste sagt „Zugang und Sicherheit“. Der Menüpunkt in `settings-menu.tsx` darunter (`auth.account.security`) und die Seitenüberschrift (`security.title`) heißen nur „Sicherheit“. Das ist unter dem Abschnitt „Mein Zugang“ verständlich und nicht falsch. → Bei Gelegenheit angleichen, kein Blocker.
2. [niedrig] web/topbar/src/locales/en.json `security` – Das Englische sagt weiter „Account and security“. Die Regeln lassen „account“ im Englischen zu, das ist also gewollt. → Nichts zu tun.
3. [niedrig] core/internal/records/records.go – Einige Sätze behandeln „der Zugang“ wie eine Person, etwa „Nur der Zugang selbst.“, „Zugang, der das Update angefordert hat“ und „Hinweis an den Zugang“. Für Vereinsleitungen ist das noch lesbar. Die Sätze stehen im Verarbeitungsverzeichnis und gelten nur für Menschen, die es lesen wollen. → Bei einer späteren Überarbeitung „die Person mit dem Zugang“ nehmen. Das ändert den Inhalt nicht und ist kein Blocker.

## Prüfpunkte
- Menüpfad: „Mein Zugang → Meine Helfer“ stimmt mit `settings-menu.tsx` überein. Der Abschnitt heißt `auth.account.title` = „Mein Zugang“ und der Link darin `helpers.menu` = „Meine Helfer“. Der Link erscheint nur, wenn `account.member` gesetzt ist. Das passt zum Push-Text: Der Empfänger ist ein Gastgeber, also ein Mitglied. Die Hinweise in `recover.go` und in der Push-Mitteilung nennen denselben Pfad. Die „Konto“-Variante steht noch im Imkerei-Modul (`web/imkerei/.../noHelpers`). Das ist Etappe 3 und liegt außerhalb dieses Jobs.
- Einladungsmail: „deinen Zugang zu {{club}} einrichten“ ist klar und freundlich. Die Fassung ohne Verein ist ebenfalls stimmig.
- Auskunftsbericht: „Kein Zugang – nur Module, die Mitglieder auch ohne Zugang kennen …“, „Funktionen mit Geltungsbereich (Funktion und Abteilung)“ und „Kern: Grunddaten (Zugang, …)“ sind verständlich und nutzen dasselbe Vokabular wie die Oberfläche.
- Push-Text: Er sagt, was zu tun ist („setze den Zugang … zurück“) und nennt den Ort.
- Verarbeitungsverzeichnis: „Funktion“ und „Zugang“ werden einheitlich verwendet. „Administration“ steht für die eingebaute Funktion. „Vorstand“ bleibt nur dort, wo er Empfänger oder Erfasser ist. Ein „Konto“ oder eine „Rolle“ fiel in den geänderten Texten nicht mehr auf.
- Englisch: „administrators“ wird zu „administration“. Das passt zur Oberfläche.
- recover-Hinweis: Er ist englisch und für Betreiber gedacht. Der Menüpfad stimmt, die CLI-Wortwahl bleibt.

Urteil: OK
