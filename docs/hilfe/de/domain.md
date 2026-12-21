# Domain und Zertifikate

Damit Mitglieder VereinOS im Browser unter einer eigenen Adresse öffnen können, braucht es drei Dinge: eine Domain, die auf deinen Server zeigt, ein Zertifikat für die verschlüsselte Verbindung und etwas Geduld beim ersten Mal. Die Seite „Domain und Zertifikate“ zeigt dir, wie weit du bist. Du findest sie unter „Verwaltung → Verein → Domain und Zertifikate“: im App-Raster oben links die Kachel „Verwaltung“, dort in der Navigation „Verein“.

## DNS-Einträge {#dns}

Die Domain kaufst du bei einem Anbieter (z. B. IONOS, STRATO, Hetzner, netcup). Im Kundenmenü des Anbieters legst du Einträge an, die sagen: „Diese Domain gehört zu diesem Server.“

- Ein **A-Eintrag** zeigt auf die IPv4-Adresse des Servers (vier Zahlen wie `203.0.113.7`), ein **AAAA-Eintrag** auf die IPv6-Adresse (die längere, neuere Form mit Doppelpunkten).
- Du brauchst die Einträge zweimal: für die Domain selbst (z. B. `verein.example`) und für alle Namen darunter (`*.verein.example`). Unter diesen Namen laufen später die Module.
- Die genauen Werte zeigt VereinOS auf der Seite „Domain und Zertifikate“ zum Kopieren an.

Hat der Server keine eigene öffentliche IPv4-Adresse (etwa zu Hause hinter einem Router), steht die Adresse beim Internet- oder Server-Anbieter.

## Warten auf die Einträge {#warten}

Neue oder geänderte Einträge sind nicht sofort überall bekannt. Meist dauert es ein paar Minuten, manchmal bis zu einer Stunde.

- Die Prüfung in VereinOS zeigt, ob die Einträge schon stimmen. Du kannst sie jederzeit erneut starten.
- Steht dort eine fremde Adresse, ist der alte Eintrag noch gespeichert oder es gibt einen zweiten Eintrag mit demselben Namen. Lösche doppelte Einträge beim Anbieter.
- Zwischen zwei Prüfungen liegen mindestens 10 Sekunden. Die Oberfläche sagt dir, wann es wieder geht.

## Das Zertifikat {#zertifikat}

Das Zertifikat sorgt für das Schloss im Browser. VereinOS holt es selbst bei Let's Encrypt, kostenlos, und erneuert es rechtzeitig. Dafür muss in der Konfiguration `tls` auf `acme` stehen. Prüfe zuerst, ob das schon so ist:

```
sudo vos-core config get tls
```

Steht dort `acme`, musst du nichts tun. Sonst stellst du es so ein:

```
sudo vos-core config set tls acme
```

Damit Let's Encrypt deinen Server prüfen kann, müssen **Port 80 und 443** (die Eingänge für Webseiten) von außen offen sein, auch in der Firewall im Kundenmenü des Anbieters. Port 80 bleibt dauerhaft nötig, denn jede Erneuerung wird dort geprüft.

Was ein Terminal ist, wie du eine Einstellung änderst und wann sie gilt, steht unter [Konfiguration ändern](/hilfe/konfiguration#config-set).

## Warum eine neue Modulseite erst nach einigen Minuten geht {#modulseite}

Jedes Modul bekommt eine eigene Internetadresse (etwa `termine-x7k2.verein.example`) und ein eigenes Zertifikat. Das Zertifikat ist der Nachweis, dass die Verbindung geschützt ist. Ohne es lehnt dein Browser die Seite ab, damit niemand mitlesen kann. VereinOS holt das Zertifikat automatisch und kostenlos bei Let's Encrypt, einer anerkannten Stelle. Dabei prüft Let's Encrypt, dass die Adresse wirklich zu deinem Server gehört.

VereinOS fragt nach neuen Adressen nur alle paar Minuten. Nach dem Hinzufügen läuft das Modul also sofort, seine Seite ist aber erst nach bis zu 5 Minuten erreichbar. Bis dahin kann dein Browser eine Fehlermeldung zeigen. Das ist normal und schadet nichts. Der Fertig-Dialog nach dem Hinzufügen schaut selbst nach. Sobald das Zertifikat da ist, gibt er „Öffnen“ und „Einstellungen jetzt vornehmen“ frei. Schließt du den Dialog, wartet auch „Öffnen“ auf der Karte und auf der Seite des Moduls, bis das Zertifikat da ist, und wird dann von selbst frei. Darunter steht, dass die Seite noch eingerichtet wird. Das gilt in den ersten 15 Minuten nach dem Hinzufügen und nur für Konten, die Module verwalten dürfen. Wer das nicht darf, sieht in dieser Zeit im Notfall die Fehlermeldung des Browsers und lädt die Seite einfach etwas später neu. Ist das Zertifikat nach 15 Minuten noch nicht da, gibt die Karte „Öffnen“ trotzdem frei und sagt dazu, dass es wieder möglich ist. Lädt die Seite dann nicht, warte kurz oder schau unter „Domain und Zertifikate“ nach dem Grund.

Meldet der Dialog, dass die Adresse nicht eingerichtet werden konnte, hat Let's Encrypt das Zertifikat mehrmals nicht ausgestellt. Unter „Verwaltung → Verein → Domain und Zertifikate“ steht der Grund. Was dann zu tun ist, steht im nächsten Abschnitt, [Wenn der Zustand „pausiert“ zeigt](#pausiert).

## Wenn der Zustand „pausiert“ zeigt {#pausiert}

Nach drei Fehlversuchen in Folge bei Let's Encrypt hört VereinOS auf, es selbst zu versuchen. So wird dein Konto bei Let's Encrypt nicht gesperrt. Ein noch gültiges Zertifikat bleibt in Betrieb.

1. **Erst die Ursache beheben.** Der Grund steht neben dem Host (dem Namen, etwa `verein.example`). Häufig sind es ein falscher DNS-Eintrag, ein geschlossener Port 80 oder eine falsche Uhrzeit des Servers.
2. **Dann neu versuchen**, auf dem Server im Terminal (so geht das: [Konfiguration ändern](/hilfe/konfiguration#config-set)):

```
sudo -u vereinos vos-core tls retry verein.example
```

Ersetze `verein.example` durch den Host, der pausiert ist. Ohne Behebung scheitert der nächste Versuch wieder und der Host ist bald erneut pausiert.
