# Modules

Modules extend VereinOS, for example with beekeeping. Under **Administration → Modules** you see which modules run and how much memory and computing time they use. With the right “Install and remove modules” you also add and remove modules there.

## Connect the supervisor {#verbinden}

The **supervisor** is the program that starts and stops the modules on the server. VereinOS asks it through a file on the server, a so-called socket. While it is not connected, the page only shows the modules registered for sign-in, with the state “unknown”. To connect it, you type commands in the terminal of the server (how: [Changing a setting](/hilfe/konfiguration#config-set)). Here `vos-supervisor` is the user the supervisor runs as, `vereinos` the one of VereinOS. If they have other names on your server, use those.

```
sudo install -d -m 0750 -o vos-supervisor -g vereinos /run/vereinos-supervisor
sudo -u vos-supervisor vos-supervisor serve --socket /run/vereinos-supervisor/supervisor.sock --socket-group vereinos
```

The second command runs until you end it. Leave it running and enter the socket in a second terminal:

```
sudo vos-core config set supervisor_socket /run/vereinos-supervisor/supervisor.sock
sudo systemctl restart vereinos
```

Then reload the page. If it says “State not available right now”, the supervisor is not running, or VereinOS may not open the socket.

## What the states mean {#zustaende}

- **running:** The module works normally.
- **starting:** It is being started. That usually takes only seconds.
- **stopped:** Someone stopped it, for example with `vos-supervisor stop`. It then uses no memory.
- **disturbed:** It keeps crashing, its database is not running, or its surface did not answer several times. The other modules keep running.
- **unknown:** VereinOS does not know right now, for example because the supervisor is not connected.

The supervisor checks at most every 10 seconds. After a change it can take a moment until “Refresh” shows the new state.

## Memory and computing time {#verbrauch}

Every module comes with fixed limits. The bar shows how much memory it uses right now, compared with its limit. If the module has its own database, that counts too. Computing time is the share of the processor cores the module may use. If a value is not known right now, only the limit is shown.

## Set up sign-in {#anmeldung}

If a module says “Sign-in not set up yet”, members cannot sign in to it with their VereinOS account yet. You catch up on that in the terminal:

```
sudo -u vereinos vos-core oidc-client set --manifest modules/<id>/module.json --redirect-uri /callback
```

`<id>` is the short name of the module. Then restart VereinOS, see [Restarting](/hilfe/konfiguration#neustart).

## Install a module {#installieren}

**Add module** shows the modules that come with VereinOS, with their limits, their database and the rights they get in VereinOS. “Needs the internet” means the module may connect to the outside. After **Install** you confirm with your passkey. The supervisor then downloads the module and starts it; this mostly takes one or two minutes. You may leave the page meanwhile. Only one task runs at a time.

## After installing {#nach-dem-installieren}

VereinOS sets up the module's address and sign-in by itself. As soon as the job is done, the card shows **Open**, without a restart. If it says “Sign-in not set up”, for example because the module was installed in the terminal, choose **Set up** and confirm with your passkey; the module restarts briefly for that. If the address does not open in the browser, the DNS entry for the module addresses (`*.` in front of your domain) is usually missing.

## Remove a module {#entfernen}

In the menu of the card (⋮) choose **Remove**. With **Keep the data** the module finds its data again if you install it later. **Delete the data irrevocably** also removes all data of the module, including details about members; for that you type the module ID. There is no backup beforehand yet. Sign-in and address stay registered in the core until you remove them with `vos-core oidc-client remove <id>` and `vos-core ingress remove <id>`. Every task is recorded in the audit log.
