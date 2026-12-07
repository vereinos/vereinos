# Modules

Modules extend VereinOS with features for your club, for example beekeeping or the cash book. Under **Administration → Modules** you see three tabs: **Installed** shows your modules as cards, **Add** the catalogue, **Updates** new versions. With the right “Install and remove modules” you add, start, stop, back up, update and remove modules there. Changes work only on a computer; on a phone you can read everything.

## Connect the module management {#verbinden}

The **module management** is the program that starts and stops the modules on the server. While it is not connected, the page only shows the modules registered for sign-in, with “State unknown”. How the person who runs the server checks this is described under [Connecting the supervisor](/hilfe/supervisor).

## Card and detail page {#zustaende}

Each card names the module, its state and in one sentence what it is for. “Not from VereinOS” appears only for modules of other publishers. At most one hint line says what to do, the most important first: failing, state unknown, sign-in missing, update available, settings open. The icon with the circular arrow at the top reloads the state; after a change the state can take up to 10 seconds. In the card's menu (⋮), **Details** leads to the module's page: what it may do in VereinOS, which roles it suggests, after an update the **Previous version** and, under **Care**, start, stop, back up and remove.
- **running:** The module works normally. **starting:** It is being started, mostly only seconds. **stopped:** Someone stopped it. It then needs no memory.
- **failing:** It keeps crashing, its database does not run, or its interface did not answer several times. The other modules keep running.
- **State unknown:** VereinOS does not know right now, for example because the module management is not connected.

## Memory and computing time {#verbrauch}

On the detail page, **Technical details** (to unfold) list version, date, publisher, database, internet access and memory and computing time. The bar shows the memory in use compared with the module's fixed limit; a database of its own counts too. The computing time is the share of processor cores the module may use.

## Add a module {#installieren}

The tab **Add** shows each module of the catalogue as a card, with its publisher and one sentence on its purpose; **Details** unfolds limits, database, internet access, rights and suggested roles. **Add** opens an assistant with a few steps: first **what the module may do**, in everyday words, with its publisher and, for other publishers, a warning (see [Modules of other publishers](/hilfe/module-anbieter)). If the module suggests roles, you choose them in the step **Roles**. The **Summary** names what is added; **Add** asks you to confirm with your passkey. IDs of rights and roles are only under **Details**. Adding mostly takes one or two minutes; the assistant and then a bar above the tabs show since when it runs. **Close**, leaving the page or reloading it stops nothing. If it takes longer than five minutes, the page says so; you need not do anything. If there is still no result after a quarter of an hour, ask the person who runs the server to look. Only one task runs at a time. If it fails, the reason is given in everyday words, technical details under “For the person who runs the server”, and **Try again** opens the assistant anew. If it says the module could not be downloaded, the server needs internet; if it says this version is not available (yet), try again after the next update of VereinOS.

Some modules, such as “Donations” for donation receipts, want to read the postal address of single members: street, postal code, city and country. For this there is a tick of its own when adding, updating and with **Set up**; only then does the button work. No module gets a list of all addresses, and every call is recorded with its count in the audit log. If the consent is missing (for example after a move of the server), the module keeps running without addresses; you give it with the next **Set up** or update. If a module offers the cash book booking suggestions, the section **Booking suggestions for the cash book** names each kind; “Personal data” means: no names, but amounts of single transactions can be read from it.

## Suggested roles {#vorgeschlagene-rollen}

Some modules suggest roles, beekeeping for example “Beekeeper” and “View beekeeping”. They appear when adding and updating under **Suggested roles**, each with a box. A new role is already selected. If the role exists already, the row is highlighted and not selected: it would get additional rights, at once for everyone who has it. If a row is greyed out, the reason is below it, mostly because you do not have all of its rights yourself (see [Nobody grants more than they have](/hilfe/rollen#ausweitung)). VereinOS creates the roles only once adding has worked; **nobody is assigned them by this**. If taking them over fails, the module stays installed and the page leads you to the roles.

## After adding {#nach-dem-installieren}

VereinOS sets up the address and sign-in of the module by itself. At the end it says “… is ready.” with the **next steps**, each ticked once done: **Configure settings** (only if the module has any), **Give the roles to people** (only with roles taken over; at first nobody has them, you give them under **Accounts** or bind them to a group) and **Open**. **Later** keeps the steps on the card: “Next steps (1 of 3 done)” opens them again, and once all are done the hint goes. **Not now** hides it; the page of the module still shows the steps. Only this browser remembers either. The new module stays on top of **Installed** until the page is loaded again. If the card says “Sign-in not set up”, choose **Set up** and confirm with your passkey; the module restarts briefly for this. If the address does not open, the DNS entry for the module addresses (`*.` before your domain) is usually missing.

## For me {#fuer-mich}

Some modules have a page for each member, such as “My donations”. Members find it under **Apps → For me** and in the tile **For me**, even without a right in the module; the page shows only their own data. Guests and accounts without a member do not see it. If an update brings such a page, it needs your consent, because all members then see that the module is installed.

## Settings of the module {#einrichtungs-assistent}

Some modules need settings before their first use, Fees for example the creditor ID, the club account and the fee rates. The card then says “Not fully set up yet” with the button **Settings**, and the desk shows the card “Set up {module}” under “Open assistants”. In the assistant you can choose **Later** at any time and continue there; **Not now** hides the desk card. Right after adding it can take a few seconds until the assistant is ready.

## Set up sign-in {#anmeldung}

If the card says “Sign-in not set up”, **Set up** is enough, see [After adding](/hilfe/module#nach-dem-installieren). The person who runs the server needs the terminal only for a module without an interface of its own or when VereinOS runs under an IP address: `sudo -u vereinos vos-core oidc-client set --manifest modules/<id>/module.json --redirect-uri /callback`, then give the printed `client_secret` to the module and [restart](/hilfe/konfiguration#neustart).

## Start, stop and back up {#starten-anhalten}

These actions are in the card's menu (⋮) and on the detail page under **Care**; you confirm with your passkey. **Stop** asks first: members cannot reach the module until you start it again. **Back up** creates an encrypted backup of the module (see [Back up now](/hilfe/backup#jetzt-sichern)); some modules are briefly unreachable meanwhile, up to about a minute depending on the data; then the page asks first. A module without data of its own has no **Back up**. **Back up all modules** is under **Administration → Backup** (see [Back up now](/hilfe/backup#jetzt-sichern)); the menu ⋮ at the top of the module page leads there. Only one task runs at a time; while one runs, the actions are locked and a short sentence says why. If an update is not finished or a module waits for its backup to be restored, start, back up and update do not work, stop does; you take back an unfinished update under **Previous version** (see [Back to the previous version](/hilfe/module#vorige-version)), a backup is restored by the person who runs the server. If a task cannot start, the reason is on the card or below the buttons; if it fails later, it is shown at the top. If the key for backups is missing, see [Create the key](/hilfe/backup#schluessel).

## Update a module {#aktualisieren}

If there is a newer version, the tab **Updates** counts it, and the card says “Version … available” with **To the update**. **View** or **To the update** opens the comparison: which rights the module gains or loses, whether it may use the internet, whether its address changes, whether it offers VereinOS anything else (rights, notifications, tiles, counters, exports, pages for all members, booking suggestions) and whether the program comes from another source. You confirm **Agree and update** (without such changes **Update now**) with your passkey; the consent holds for this version only. A module with data of its own is backed up first; if the update fails, the previous version comes back. If it takes longer than five minutes, the page says so; if there is still no result after a quarter of an hour, ask the person who runs the server to take a look. **Later** closes the comparison. **Not now** puts the update aside on this device: it is then in the tab **Updates** under “Put aside”, and an even newer version shows the hint again. If the new version needs another database or changes whether there is an interface, the comparison explains it; such versions are installed by the person who runs the server.

## Back to the previous version {#vorige-version}

If a module does not work as it should after an update, you can reset it to the version before for one week. The detail page has the section **Previous version** with **Reset to …** and the day and time until which this is possible. The page asks before resetting: if the module has data of its own, it gets back its data from before the update. Everything entered or changed in this module since then is lost; the dialog names day and time. What was deleted in it since then, for example a booking or an appointment, is back. Members and accounts deleted since then are deleted in this module again afterwards. You confirm **Reset** with your passkey; **Not now** closes the dialog. While resetting, the module is unavailable for a few minutes; afterwards the top of the page says which version runs again. The next update, removing the module or the end of the week ends the possibility. If an update did not finish, for example because the server restarted in the middle, the button is called **Take back update**, also on the card of the module; afterwards the version from before runs again. If the update is still running on the server, this works only once it has finished. If the module waits for its backup from before the update to be restored, this cannot be done in the browser: the person who runs the server restores the backup (see [Restore](/hilfe/backup#wiederherstellen)). Every rollback is recorded in the audit log.

## Remove a module {#entfernen}

In the card's menu (⋮) or on the detail page choose **Remove**. With **Keep data** the module finds its data again if you add it later. **Delete data irrevocably** also removes all data of the module, including details about members; for this you type the module ID. Back up first with **Back up**, see [Start, stop and back up](/hilfe/module#starten-anhalten). If the module may send emails, its waiting emails no longer go out. VereinOS deletes sign-in and address by itself. Every task is recorded in the audit log.
