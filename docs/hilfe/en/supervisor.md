# Connecting the supervisor

## Check {#pruefen}

The **supervisor** is the program that starts and stops the modules on the server. VereinOS asks it through a file on the server, a so-called socket. While it is not connected, **Administration → Modules** only shows the modules registered for sign-in, with the state “unknown”. With the Debian package it runs as the service `vos-supervisor` under the user `vereinos-supervisor`, and the socket is registered already. You check this in the terminal of the server (how: [Changing a setting](/hilfe/konfiguration#config-set)), one command per line:
```
systemctl status vos-supervisor
sudo systemctl start vos-supervisor
sudo vos-core config get supervisor_socket
```
The first should show “active (running)”; otherwise the second starts it. The third should show `/run/vereinos-supervisor/supervisor.sock`. Reload **Administration → Modules** afterwards; if it says “State not available right now”, the supervisor is not running, or VereinOS may not open the socket.

## Start by hand {#von-hand}

Only without the package do you start the supervisor yourself and register the socket (`vereinos-supervisor` and `vereinos` are the users of the supervisor and of VereinOS; if they have other names on your server, use those). In the block below, the second command runs until you end it; type the last two in a second terminal:
```
sudo install -d -m 0750 -o vereinos-supervisor -g vereinos /run/vereinos-supervisor
sudo -u vereinos-supervisor vos-supervisor serve --socket /run/vereinos-supervisor/supervisor.sock --socket-group vereinos
sudo vos-core config set supervisor_socket /run/vereinos-supervisor/supervisor.sock
sudo systemctl restart vos-core
```
