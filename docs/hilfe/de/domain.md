# Domain und Zertifikate

Damit Mitglieder VereinOS im Browser unter einer eigenen Adresse öffnen können, braucht es drei Dinge: eine Domain, die auf euren Server zeigt, ein Zertifikat für die verschlüsselte Verbindung und etwas Geduld beim ersten Mal. Die Seite „Domain und Zertifikate“ in den Einstellungen zeigt euch, wie weit ihr seid.

## DNS-Einträge {#dns}

Die Domain kauft ihr bei einem Anbieter (z. B. IONOS, STRATO, Hetzner, netcup). Im Kundenmenü des Anbieters legt ihr Einträge an, die sagen: „Diese Domain gehört zu diesem Server.“

- Ein **A-Eintrag** zeigt auf die IPv4-Adresse des Servers, ein **AAAA-Eintrag** auf die IPv6-Adresse.
- Ihr braucht die Einträge zweimal: für die Domain selbst (z. B. `verein.example`) und für alle Namen darunter (`*.verein.example`). Unter diesen Namen laufen später die Module.
- Die genauen Werte zeigt VereinOS auf der Seite „Domain und Zertifikate“ zum Kopieren an.

Hat der Server keine eigene öffentliche IPv4-Adresse (etwa zu Hause hinter einem Router), steht die Adresse beim Internet- oder Server-Anbieter.

## Warten auf die Einträge {#warten}

Neue oder geänderte Einträge sind nicht sofort überall bekannt. Meist dauert es ein paar Minuten, manchmal bis zu einer Stunde.

- Die Prüfung in VereinOS zeigt, ob die Einträge schon stimmen. Ihr könnt sie jederzeit erneut starten.
- Steht dort eine fremde Adresse, ist der alte Eintrag noch gespeichert oder es gibt einen zweiten Eintrag mit demselben Namen. Löscht doppelte Einträge beim Anbieter.
- Zwischen zwei Prüfungen liegen mindestens 10 Sekunden. Die Oberfläche sagt euch, wann es wieder geht.

## Das Zertifikat {#zertifikat}

Das Zertifikat sorgt für das Schloss im Browser. VereinOS holt es selbst bei Let's Encrypt, kostenlos, und erneuert es rechtzeitig. Dafür muss in der Konfiguration `tls` auf `acme` stehen:

```
sudo vos-core config set tls acme
```

Damit Let's Encrypt euren Server prüfen kann, müssen **Port 80 und 443** von außen offen sein, auch in der Firewall im Kundenmenü des Anbieters. Port 80 bleibt dauerhaft nötig, denn jede Erneuerung wird dort geprüft.

Wie ihr eine Einstellung ändert und wann sie gilt, steht unter [Konfiguration ändern](/hilfe/konfiguration#config-set).

## Wenn der Zustand „pausiert“ zeigt {#pausiert}

Nach drei Fehlversuchen in Folge bei Let's Encrypt hört VereinOS auf, es selbst zu versuchen. So wird euer Konto bei Let's Encrypt nicht gesperrt. Ein noch gültiges Zertifikat bleibt in Betrieb.

1. **Erst die Ursache beheben.** Der Grund steht neben dem Host. Häufig sind es ein falscher DNS-Eintrag, ein geschlossener Port 80 oder eine falsche Uhrzeit des Servers.
2. **Dann neu versuchen**, auf dem Server im Terminal:

```
sudo -u vereinos vos-core tls retry verein.example
```

Ohne Behebung scheitert der nächste Versuch wieder und der Host ist bald erneut pausiert.
