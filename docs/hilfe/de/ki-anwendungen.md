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
- Aus aktiven Modulen (etwa der Imkerei): was das Modul als lesendes Werkzeug anbietet und du mit deinen Rechten dort sehen darfst. Die Seite „Verbinden“ zeigt diese Werkzeuge nach Modul. Steht dort „Gibt personenbezogene Daten an die Anwendung weiter“, liest die Anwendung auch Angaben zu Personen, etwa Namen in Notizen.

Aktiviert die Administration später ein weiteres Modul oder bekommst du ein neues Recht, kann eine verbundene Anwendung auch dessen lesende Werkzeuge nutzen, ohne dass VereinOS noch einmal fragt. Willst du das nicht, trenne die Verbindung.

Jeder Aufruf steht im Prüfprotokoll, ohne Inhalte. Was die Anwendung liest, geht an sie und an ihren Anbieter, möglicherweise außerhalb der EU.

## Trennen {#trennen}

Unter „Sicherheit“ siehst du alle verbundenen Anwendungen. „Trennen“ beendet den Zugang sofort. Nutzt du eine Verbindung 30 Tage nicht, endet sie von selbst.
