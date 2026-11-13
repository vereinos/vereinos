# Supervisor verbinden

## Prüfen {#pruefen}

Der **Supervisor** ist das Programm, das die Module auf dem Server startet und anhält. VereinOS fragt ihn über eine Datei auf dem Server, einen sogenannten Socket. Ist er nicht verbunden, zeigt **Verwaltung → Module** nur die Module, die für die Anmeldung eingetragen sind, mit dem Zustand „unbekannt“. Mit dem Debian-Paket läuft er als Dienst `vos-supervisor` unter dem Benutzer `vereinos-supervisor`, und der Socket ist schon eingetragen. Prüfen kannst du das im Terminal des Servers (wie das geht: [Eine Einstellung ändern](/hilfe/konfiguration#config-set)), ein Befehl pro Zeile:
```
systemctl status vos-supervisor
sudo systemctl start vos-supervisor
sudo vos-core config get supervisor_socket
```
Der erste soll „active (running)“ zeigen; sonst startet ihn der zweite. Der dritte soll `/run/vereinos-supervisor/supervisor.sock` zeigen. Lade **Verwaltung → Module** danach neu; steht dort „Zustand gerade nicht abrufbar“, läuft der Supervisor nicht, oder VereinOS darf den Socket nicht öffnen.

## Von Hand starten {#von-hand}

Nur ohne das Paket startest du den Supervisor selbst und trägst den Socket ein (`vereinos-supervisor` und `vereinos` sind die Benutzer von Supervisor und VereinOS; heißen sie bei dir anders, nimm diese Namen). Im Block darunter läuft der zweite Befehl, bis du ihn beendest; die letzten beiden tippst du in einem zweiten Terminal:
```
sudo install -d -m 0750 -o vereinos-supervisor -g vereinos /run/vereinos-supervisor
sudo -u vereinos-supervisor vos-supervisor serve --socket /run/vereinos-supervisor/supervisor.sock --socket-group vereinos
sudo vos-core config set supervisor_socket /run/vereinos-supervisor/supervisor.sock
sudo systemctl restart vos-core
```
