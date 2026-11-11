# KI-Anwendungen verbinden

Du kannst eine KI-Anwendung wie Claude, ChatGPT oder deine Entwicklungsumgebung mit deinem Konto verbinden. Sie fragt dann den Verein selbst, statt dass du Daten kopierst. Sie liest nur, ändern kann sie nichts, und sie darf nie mehr als dein Konto.

Dafür braucht dein Konto das Recht „KI-Anwendungen verbinden“. Ab Werk hat es niemand, auch die Administration nicht; vergeben wird es über eine Rolle.

## Einrichten {#einrichten}

1. Füge in der KI-Anwendung einen MCP-Server (auch „Connector“ oder „Integration“) hinzu.
2. Gib als Adresse die Adresse deines Vereins mit `/mcp` am Ende ein, etwa `https://verein.example/mcp`.
3. Die Anwendung schickt dich zur Anmeldung bei VereinOS. Danach zeigt VereinOS, welche Anwendung sich verbinden will und was sie lesen darf.
4. Prüfe die **Adresse der Anwendung** und wähle „Erlauben“. VereinOS fragt dafür noch einmal nach deinem Passkey oder Code.

## Was sie lesen kann {#werkzeuge}

- Name des Vereins und Version von VereinOS
- Deinen Anzeigenamen und deine Rechte
- Mit dem Recht „Mitglieder lesen“: die Zahl der Mitglieder – nur Zahlen, keine Namen
- Deine Termine aus dem Kalender (Titel, Ort, Zeit), höchstens 31 Tage auf einmal. Titel und Ort können Namen oder Adressen enthalten; die Seite „Verbinden“ weist darauf hin.
- Wie viele Benachrichtigungen du noch nicht gelesen und wie viele Dokumente im Postfach du noch nicht geöffnet hast – nur Zahlen
- Aus aktiven Modulen (etwa der Imkerei): was das Modul als lesendes Werkzeug anbietet und du mit deinen Rechten dort sehen darfst. Die Seite „Verbinden“ zeigt diese Werkzeuge nach Modul. Steht dort „Gibt personenbezogene Daten an die Anwendung weiter“, liest die Anwendung auch Angaben zu Personen, etwa Namen in Notizen.

So kannst du etwa fragen: „Welche Termine habe ich in den nächsten zwei Wochen?“ oder „Habe ich im Verein etwas Neues?“

Bekommst du später ein neues Recht oder aktiviert oder aktualisiert die Administration ein Modul, darf eine verbundene Anwendung auch das lesen, ohne dass VereinOS noch einmal fragt. Willst du das nicht, trenne die Verbindung.

Jeder Aufruf steht im Prüfprotokoll, ohne Inhalte. Was die Anwendung liest, geht an sie und an ihren Anbieter, möglicherweise außerhalb der EU.

## Trennen {#trennen}

Unter „Sicherheit“ siehst du alle verbundenen Anwendungen. „Trennen“ beendet den Zugang sofort. Nutzt du eine Verbindung 30 Tage nicht, endet sie von selbst.
