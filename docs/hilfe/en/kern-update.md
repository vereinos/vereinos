# Updating the core

If a transport needs a newer core, the core comes first. This page explains how the core update runs and what happens if it fails. The transport itself is described under [Transport](/hilfe/transport).

## How it runs {#ablauf}

Only the new VereinOS package brings the new module versions. That is why the core comes first, and you transport the modules afterwards in a second run. The section **Core update** in the plan names “from → to” and the source the server downloads the signed packages from. **Update the core** asks for your passkey (or the code of your authenticator app), as for the release.

Then the server works on its own: it downloads the packages of the new and of the installed version, checks their signature, makes a backup, copies the database of the core, installs the new package and restarts the core. The core cannot be reached for a few minutes meanwhile. The page shows **The core is restarting …** and keeps asking; only after 10 minutes without an answer does it report an error, then asks every 30 seconds only and offers **Check again**. You can close the page, the update continues. If the plan shows a warning about the backup, the key for backups is missing ([Create the key](/hilfe/backup#schluessel)): the update then runs without a backup first, but the way back is there all the same.

Once the new core is healthy, the page shows **Core updated**. **On to the transport of the modules** reloads the page, so that your browser uses the interface of the new core, and then plans again with the same file. You stay signed in. If this installation cannot update its core by itself, for example because it does not come from the Debian package, the section says so. Then the person looking after the server installs the package by hand, see the [installation guide](https://codeberg.org/oerm/vereinos/src/branch/main/docs/installation.md#update), and you choose the file again afterwards.

## When the core update fails {#rueckweg}

If the new core does not start, does not report within two minutes or restarts by itself afterwards, the server goes back to the old version on its own, with the database from before the update. The page then shows a card in the colour of an error with the reason. Until someone chooses **Got it**, it is also on the start page of the administration. If the server refuses the update earlier, for example because a signature does not match or space is missing, nothing has changed; that card is not red.
- **Log:** **Show log** unfolds what the server did, **Download log** saves it as a file for the person looking after the server. It holds only versions, steps and the output of the package manager, no names.
- **Erasures:** What happened after the copy of the database is gone with the way back. VereinOS erases members and accounts erased since then once more; the card names the number and leads to **Administration → Erasures**. Please delete documents deleted since then once more by hand.
- **Way back failed:** Then the core stays stopped, and the interface cannot be reached. On the server, `sudo vos-upgrade status` shows the log with the commands for the work by hand.
