# Verlauf einer Rücklage

Zu jeder [Rücklage](/hilfe/finanzen-ruecklagen) gibt es eine Seite mit ihrem Verlauf über alle Jahre. Ansehen kann sie jede Person mit dem Recht **Lesen**, eine Teilkasse nicht.

## Verlauf {#verlauf}

Tippst du in der Liste der Rücklagen auf den **Namen** einer Rücklage, öffnet sich ihr Verlauf:
- oben Art, Name, Zweck, geplantes Jahr und der **Stand nach allen Bewegungen**,
- je Jahr vom ersten bis zum letzten Jahr mit Bewegung **Stand 1.1.**, **Zuführungen**, **Auflösungen** und **Stand 31.12.**, auch für ein Jahr ohne Bewegung dazwischen,
- darunter alle Bewegungen nach Jahr mit Tag, Gremium, Fundstelle, Gegeneintrag und Grund.

Jedes Jahr führt zur Liste dieses Jahres, **Rücklagen …** oben führt zurück. Die Seite ist nur zum Lesen, auch mit dem Recht **Abschließen**: Bewegungen und Gegeneinträge trägst du in der Liste des Jahres ein. **Drucken** druckt den Verlauf mit Zweck, Fundstelle und Grund wie die Liste.

Hat die Rücklage eine Bewegung, lädt **Bewegungen als CSV** neben **Drucken** eine Datei `ruecklage-….csv` für Tabellenprogramme, immer auf Deutsch. Sie hat je Bewegung eine Zeile mit Jahr, Art, Betrag, Beschlusstag, Gremium und „ja“ in der Spalte „Nach Prüfvermerk eingetragen“, am Ende den **Stand**. Die Beträge der Bewegungen stehen immer positiv, die Richtung steht in der Spalte „Art“. Name, Zweck, Fundstelle und Grund fehlen, weil die Datei weitergegeben wird. Der Dateiname nennt nur den Anfang der internen Nummer der Rücklage.

## Nach dem Prüfvermerk eingetragen {#nach-pruefung}

Manche Bewegungen tragen in der Liste, im Verlauf und in deren Druck das Kennzeichen **nach Prüfung eingetragen**. Das ist **kein Fehler**, und du musst nichts berichtigen. Es bedeutet: Die Kassenprüfung hat diese Bewegung nicht gesehen, weil sie erst eingetragen wurde, nachdem der Prüfvermerk ihres Jahres gespeichert war.

Es zählt der Zeitpunkt des **Eintragens**, nicht der Tag des Beschlusses. Ein Beispiel:
- Der Vorstand beschließt am 15.02.2027 eine Zuführung für 2026.
- Am 20.02.2027 wird der Prüfvermerk für 2026 gespeichert.
- Du trägst die Zuführung erst am 01.03.2027 ein.

Die Zuführung trägt das Kennzeichen, obwohl der Beschluss vor der Prüfung lag: Die Prüfer konnten sie in der Kasse noch nicht sehen.

Was zu tun ist:
- Sag den Kassenprüfern Bescheid oder leg ihnen die Bewegung bei der nächsten Kassenprüfung vor.
- Das Kennzeichen bleibt stehen. Kassenbericht und Druck der Jahresübersicht nennen solche Bewegungen nicht einzeln, sondern sagen in einem Satz: „Nach dem Prüfvermerk vom … wurden Bewegungen eingetragen.“ Das Datum ist der Prüftag, wie er auf dem Prüfvermerk steht.
- In der CSV der Rücklagen steht dafür „ja“ in der Spalte „Bewegungen nach Prüfvermerk“ (siehe [Liste und Drucken](/hilfe/finanzen-ruecklagen#drucken)), in der CSV der Bewegungen in der Spalte „Nach Prüfvermerk eingetragen“.
