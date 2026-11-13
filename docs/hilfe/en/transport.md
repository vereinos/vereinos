# Transport

Whoever runs a test installation and a production tries new module versions and roles in the test first. A **transport** then brings the modules of production to exactly these versions, with a backup of all modules first, and takes over the club's own roles. You need the right “Apply a transport” (`core.transport.apply`) for it; the role `admin` has it. You find the wizard under **Administration → Transport**.

## Prepare the stand {#vorbereiten}

The **stand** is a small JSON file with the versions of core and modules, the settings without secrets and the roles. It holds no personal data.
1. On the **test installation**, open **Administration → Transport** and choose **Download the stand of this installation**. You need the rights `core.system.read` and `core.roles.read` there.
2. On **production**, open **Administration → Transport** and choose this file. It goes only to production, which stores nothing of it.

The file may be at most 1 MiB. If you prefer the terminal, get it with `vos stand show --out test.json`.

## Read the plan {#plan}

Production compares the file with its own stand and shows the plan. Nothing changes yet.
- **Module updates:** “from → to” per module. Before the updates the supervisor backs up all modules.
- **Core:** If the plan needs a newer core, there is the section “Core update”. The core comes first, the modules afterwards, see [Core update](#kern-update).
- **Obstacles:** for example an older version in the file (no downgrade), a development build instead of a published version, or a stand without modules because no supervisor runs there.
- **Roles:** new roles and changed roles, each with the rights they gain. Rights that go are listed apart and highlighted, together with the number of accounts holding the role: they lose these rights unless another role gives them. The transport never changes who holds which role.
- **Configuration (by hand):** the retention period of members and the storage of the inbox, if they differ, each with “old → new” and the commands for the server, see [Configuration by hand](#konfiguration).
- **Notes:** other settings that differ (values of this installation such as the address, which a transport never carries over), roles only in production (the transport never deletes a role), built-in roles such as `admin` (they come with the version of VereinOS) and modules that run only in production. The transport does not change them and never removes a module.

If a module is new, install it first under **Administration → Modules**, see [Install a module](/hilfe/module#installieren). If a role would get a right production does not know, the module for it is missing there or older: update the module first. If it says there is nothing to transport, production has these versions and roles already.

## Release {#freigeben}

**Release the transport** shows the list once more. **Start transport** asks for your passkey (or the code of your authenticator app). First VereinOS adjusts the roles, all of them at once or none. You can only grant or take away rights you hold yourself; otherwise nothing changes, and the page tells you. If production changed since the plan, for example because someone updated a module or changed a role, the page shows the new plan and you review it once more. The supervisor runs one task at a time; if one runs already, try again a few minutes later. If the module updates do not start, the roles stay adjusted, and the new plan has only the modules left.

## Progress {#fortschritt}

The page shows **Roles adjusted** first, then per module whether it waits, is being updated, is done, failed or was skipped. You may close it: the transport continues on the server, and when you open **Administration → Transport** again, you see it. At the end the page asks for the plan once more. If there is nothing left to transport, it says **Transport verified**. Every release and its result are in the audit log. There VereinOS records who started which administrative action and when, without names or contents. So you can show later who released the transport.

## When something goes wrong {#fehler}

At the first error the supervisor stops. It sets the module concerned back to the old version itself; the further modules stay as they were, modules updated already keep the new version. A module with a database of its own then waits for its backup from before the update to be restored, see [Start, stop and back up](/hilfe/module#starten-anhalten). If already the backup at the beginning fails, for example because the key is missing ([Create the key](/hilfe/backup#schluessel)), nothing changes. The backup of all modules is in the backup folder of the server. The transport does not back up roles first: what changed on a role is in the audit log, and you can set it back under **Administration → Roles**.

## Configuration by hand {#konfiguration}

A transport takes two settings along: the **retention period of members** (`member_retention_years`, 0 to 10 years) and the **storage of the inbox** (`inbox_quota_mb`). All others belong to this installation and stay as they are. The settings are in a file on the server that VereinOS does not change itself and reads only at start. That is why the plan says “The administration changes these settings on the server”, and there is no “Start transport”.

How to go on:
1. The person looking after the server runs the commands of the plan in order, for example `sudo vos-core config set member_retention_years 2 &&` and then `sudo systemctl restart vos-core`. **Copy commands** puts all of them on the clipboard. The `&&` at the end of a line chains them: pasted, they run as one command, and if one fails, the following ones do not run.
2. Then choose the file here again. The new plan no longer has these settings and can be released if there are still modules or roles to transport.

**Shorter period:** If the retention period in the file is shorter, the plan shows a warning. After the restart VereinOS at once erases all members who left and whose shorter period has ended, for good, see [Members](https://codeberg.org/oerm/vereinos/src/branch/main/docs/mitglieder.md#löschfrist). With a period of 0 these are all members who left. That is why the first command is then `sudo -u vereinos vos-core backup create`: it backs up the core with the members. The backup before the transport covers only the modules, and with a setting by hand it does not run at all. If the backup fails, the `&&` keeps the other commands from running; if the key for backups is missing, the command says so ([Create the key](/hilfe/backup#schluessel)). Only this backup brings erased members back.

## Core update {#kern-update}

Only the new VereinOS package brings the new module versions. That is why the core comes first, and you transport the modules afterwards in a second run. The section **Core update** in the plan names “from → to” and the source the server downloads the signed packages from. **Update the core** asks for your passkey (or the code of your authenticator app), as for the release.

Then the server works on its own: it downloads the packages of the new and of the installed version, checks their signature, makes a backup, copies the database of the core, installs the new package and restarts the core. The core cannot be reached for a few minutes meanwhile. The page shows **The core is restarting …** and keeps asking; only after 10 minutes without an answer does it report an error, then asks every 30 seconds only and offers **Check again**. You can close the page, the update continues. If the plan shows a warning about the backup, the key for backups is missing ([Create the key](/hilfe/backup#schluessel)): the update then runs without a backup first, but the way back is there all the same.

Once the new core is healthy, the page shows **Core updated**. **On to the transport of the modules** plans again with the same file. If this installation cannot update its core by itself, for example because it does not come from the Debian package, the section says so. Then the person looking after the server installs the package by hand, see the [installation guide](https://codeberg.org/oerm/vereinos/src/branch/main/docs/installation.md#update), and you choose the file again afterwards.

## When the core update fails {#kern-rueckweg}

If the new core does not start, does not report within two minutes or restarts by itself afterwards, the server goes back to the old version on its own, with the database from before the update. The page then shows a card in the colour of an error with the reason. Until someone chooses **Got it**, it is also on the start page of the administration. If the server refuses the update earlier, for example because a signature does not match or space is missing, nothing has changed; that card is not red.
- **Log:** **Show log** unfolds what the server did, **Download log** saves it as a file for the person looking after the server. It holds only versions, steps and the output of the package manager, no names.
- **Erasures:** What happened after the copy of the database is gone with the way back. VereinOS erases members and accounts erased since then once more; the card names the number and leads to **Administration → Erasures**. Please delete documents deleted since then once more by hand.
- **Way back failed:** Then the core stays stopped, and the interface cannot be reached. On the server, `sudo vos-upgrade status` shows the log with the commands for the work by hand.
