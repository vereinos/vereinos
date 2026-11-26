# Modules

Modules extend VereinOS, for example with beekeeping. Under **Administration → Modules** you see which modules run and how much memory and computing time they use. With the right “Install and remove modules” you also add, start, stop, back up and remove modules there.

## Connect the supervisor {#verbinden}

The **supervisor** is the program that starts and stops the modules on the server. While it is not connected, the page only shows the modules registered for sign-in, with the state “unknown”. How you check this and start it by hand without the Debian package is described under [Connecting the supervisor](/hilfe/supervisor).

## What the states mean {#zustaende}

The supervisor checks at most every 10 seconds. After a change it can take a moment until “Refresh” shows the new state.
- **running:** The module works normally.
- **starting:** It is being started. That usually takes only seconds.
- **stopped:** Someone stopped it, for example with **Stop**. It then uses no memory.
- **disturbed:** It keeps crashing, its database is not running, or its surface did not answer several times. The other modules keep running.
- **unknown:** VereinOS does not know right now, for example because the supervisor is not connected.

## Memory and computing time {#verbrauch}

Every module comes with fixed limits. The bar shows how much memory it uses right now, compared with its limit. If the module has its own database, that counts too. Computing time is the share of the processor cores the module may use. If a value is not known right now, only the limit is shown.

## Install a module {#installieren}

**Add module** shows the modules that come with VereinOS and those of [other publishers](/hilfe/module-anbieter), each with its publisher, its limits, its database and the rights it gets in VereinOS. “Needs the internet” means the module may connect to the outside. After **Install** you confirm with your passkey. The supervisor then downloads the module and starts it; this mostly takes one or two minutes. You may leave the page meanwhile. Only one task runs at a time. If it then says the module could not be downloaded, check the internet connection of the server. If it says this version is not available (yet), the connection is not the problem: try again after the next update of VereinOS. Some modules, such as “Donations” for donation receipts, want to read the postal address of single members: street, postal code, city and country. The right alone is not enough. When installing, updating and with **Set up** there is a box of its own with a tick; the button works only once you set it. No module gets a list of all addresses, only those of the members it issues a document for right now, and every call is recorded with its count in the audit log. **What if the consent is missing?** After a move of the server, or if the person who runs the server set the module up by hand, it has no consent. It keeps running, just without addresses: in “Donations” you then type the address by hand. You give the consent with the next **Set up** or the next update of the module, each time with the tick. You do not need to remove the module for that. More in the record of processing activities under “Anschrift für Belege”.

## Suggested roles {#vorgeschlagene-rollen}

Some modules suggest roles, the beekeeping module for example “Beekeeper” and “View beekeeping”. When you add or update the module, they are listed below the rights in the section **Suggested roles**, each with a checkbox. A new role is already selected. If a role with this identifier exists already, the row is highlighted in colour and not selected: the role would get more rights, and that takes effect at once for everyone who has it; the row says for how many people. A role that has all rights already is not shown. If a row is greyed out, the reason is below it, mostly because you do not have all rights of the role yourself (see [Nobody grants more than they have](/hilfe/rollen#ausweitung)). If you clear every box, the module is installed without roles. VereinOS creates the chosen roles only once the installation has worked; **nobody is assigned them by this**, you do that afterwards on the accounts. If taking them over does not work, the module stays installed anyway and the page leads you to the roles. If a role has changed meanwhile, the page shows the suggestions with the new state once more; **Continue without roles** leaves everything as it is.

## After installing {#nach-dem-installieren}

VereinOS sets up the module's address and sign-in by itself. As soon as the job is done, the card shows **Open**, without a restart. If it says “Sign-in not set up”, for example because the module was installed in the terminal, choose the **Set up** button next to it and confirm with your passkey; the module restarts briefly for that. This button only sets up the sign-in, not the settings of the module (see [Settings of the module](/hilfe/module#einrichtungs-assistent)). If the address does not open in the browser, the DNS entry for the module addresses (`*.` in front of your domain) is usually missing.

## For me {#fuer-mich}

Some modules have a page for every member, for example “My donations”. Members with an account find it at the top under **Apps** in the section **For me** and on the desk in the tile **For me**, even without a right in the module. The page shows only their own data; the module itself does not appear among the apps because of it. Guests and accounts without a member do not see “For me”. If an update brings such a page or changes it, the comparison lists “pages for all members”, and the update needs your consent: all members then see that the module is installed and the name of the page. The tile can be hidden or moved under **Customize tiles**.

## Settings of the module {#einrichtungs-assistent}

Some modules need a few settings before their first use, the fees module for example the creditor ID, the club account and the fee rates. Such a module has a **setup wizard**. After adding it, **Configure settings now** appears below the message “… is installed”, the desk shows the card “Set up {module}” under “Open assistants”, and the card of the module here shows **Configure settings**. Right after adding, it may take a few seconds until the module runs and the wizard is ready. Only people who may set up the module see the buttons and the card; everyone who sees the module overview sees the note “Setup complete”. In the wizard you can choose **Later** at any time: the card stays on the desk and you continue where you left off. The card of the module then shows **Continue settings**. **Not now** hides the card; you can start the wizard here at any time with **Configure settings**. Once everything is set, the card of the module says “Setup complete”. If the module does not answer at the moment, card and button are missing until it runs again.

## Set up sign-in {#anmeldung}

If the card says “Sign-in not set up”, the **Set up** button next to it is enough, see [After installing](/hilfe/module#nach-dem-installieren); VereinOS does not need a restart for that. You only need the terminal for a module without its own surface, if the address of VereinOS is an IP address, or if you work without the administration surface: `sudo -u vereinos vos-core oidc-client set --manifest modules/<id>/module.json --redirect-uri /callback`. `<id>` is the short name of the module. Give the module the `client_secret` it prints, then restart VereinOS, see [Restarting](/hilfe/konfiguration#neustart).

## Start, stop and back up {#starten-anhalten}

Before the first task you confirm with your passkey. The page shows progress and result at the top, as when installing; you may leave it meanwhile.
- **Start / Stop:** The card shows **Start** when the module is stopped, disturbed or unknown, otherwise **Stop**. **Stop** asks first: members cannot reach the module afterwards until you start it again.
- **Back up:** creates an encrypted backup of the module, in the backup folder of the server and with its retention (see [Back up now](/hilfe/backup#jetzt-sichern)). The supervisor stops a module with an SQLite database for a short time for that, up to about a minute depending on the amount of data; that is why the page asks first. A module with PostgreSQL keeps running. A module without data of its own has no **Back up** button. **Back up all modules** backs up every module with data of its own, one after the other; the supervisor skips stopped modules with PostgreSQL, their last backups stay.
- **Locked:** Only one task runs at a time. While one runs, all buttons are locked, **Update to …** too, and the card says why. If an update of a module is unfinished or waits for its backup to be restored, start, back up and update do not work; stop still does. The person who runs the server finishes the update in the terminal of the server; `vos-supervisor start <id>` names the command needed for that.
- **Errors:** If a task cannot start, the reason shows below the buttons of the card, for **Back up all modules** below that button. If it fails later, the result at the top says so. If it says after a backup that the key is missing, see [Create the key](/hilfe/backup#schluessel).

## Update a module {#aktualisieren}

If the catalog offers a newer version, the card says “Version … available” and shows the button **Update to …** (**Refresh** at the top only reloads the page). It opens a comparison of the installed and the new version: which rights in VereinOS the module gets or loses, whether it may connect to the internet from now on or no longer, whether the address of its interface changes, whether it offers VereinOS something else (rights of its own, notifications, tiles, counters, exports, pages for all members) and whether the program comes from another source (name of the image); otherwise it says “Rights and internet access stay the same.” You confirm **Agree and update** (without such changes **Update now**) with your passkey; the consent applies to exactly the version shown. The supervisor first backs up a module with data of its own, encrypted. Then the new version starts, the module is unreachable for a short time, and new rights apply only once it runs; if that does not work, the previous version comes back. The page shows progress and result at the top, and every update is recorded in the audit log. If the catalog changed in the meantime, or it says the new version changes other things than you agreed to, open the comparison again and check it. **Later** closes the comparison; hint and button stay. **Not now** hides the hint for this version on this device; the button then sits in the menu of the card (⋮), and an even newer version shows the hint again. If the new version needs another database, or adds its own interface or no longer has one, an update cannot do that: the comparison explains it and only offers **Not now** and **Close**, and the installed version keeps running. The person who runs the server installs such versions.

## Remove a module {#entfernen}

In the menu of the card (⋮) choose **Remove**. With **Keep the data** the module finds its data again if you install it later. **Delete the data irrevocably** also removes all data of the module, including details about members; for that you type the module ID. Back up the data first with **Back up** on the card, see [Start, stop and back up](/hilfe/module#starten-anhalten). If the module may send emails, the dialog says that its emails still waiting no longer go out. VereinOS deletes the module's sign-in and address by itself; if you install it again later, it gets a new address. Every task is recorded in the audit log.
