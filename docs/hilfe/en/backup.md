# Backups

Every night VereinOS backs up the core (members, accounts, mailbox) and the databases of the modules, encrypted. For that it needs a key, once. Without it, VereinOS backs up nothing.

## Set up in the administration {#einrichten}

The easiest way is on a computer under **Administration → Backup** with **Set up backup**. The setup wizard of the club starts the same assistant in its last step **Secure the club**, without leaving the page. The assistant creates the key and shows you the **identity** once. Copy it into the club's password manager with **Copy**, save it as a file and print it.

The page cannot empty the clipboard afterwards. So copy something else into it right away, so the identity does not stay there.

Then you type its last 4 characters, so it is sure you have it. When you click the button **Enter** and confirm with your passkey, the server takes the public key. From the next night on, it backs up. If the server does not take the key within 30 seconds, wait a moment and reload the page. If it still says “Backups are off”, create the key in the terminal as described below. Then only the new identity the command shows counts. Delete the file you just saved and the printout, they no longer match.

**Later** closes the assistant in every step. If you have not yet confirmed the last 4 characters of the identity, it asks first, even if you already saved or printed it. If you close it before you click **Enter**, the identity is gone and nothing is entered. Then simply start again. The assistant remembers nothing; you can start it again any time under **Administration → Backup**. On the start page of the administration, a card reminds you to set it up until a key is entered. **Not now** hides it, but only in this browser; the warning on the **Backup** page stays. In the setup wizard, **Not now** only closes the assistant; the card keeps reminding you. You see the card on a phone, too, but setting up only works on a computer.

## Create the key in the terminal {#schluessel}

Without the administration, it works like this. Type in the terminal of the server (how: [Changing a setting](/hilfe/konfiguration#config-set)):

```
sudo vos-core backup keygen
```

The command puts the public key into `/etc/vereinos/backup-recipients.txt`. The server encrypts with it. The secret key, the **identity**, it shows only once on the screen. It starts with `AGE-SECRET-KEY-PQ-1`.

Everyone must be able to read the file (mode `644`), because the core and the module management read it as users of their own. If VereinOS reports that the key file cannot be read, this helps:

```
sudo chmod 644 /etc/vereinos/backup-recipients.txt
```

## Keep the identity {#aufbewahren}

Only the identity opens the backups. Keep it **right away** in two places: in the password manager of the club and on paper with the board. **Never on the server**, never in an email. So even someone who takes over the server cannot read the backups. Without the identity, all backups are worthless.

## Nightly schedule {#zeitplan}

The core is backed up every night between 3 and 4 am, the modules between 3:30 and 4:30 am (time of the server). If the server was off at that time, it catches up at the next start. Backups older than 14 days are deleted; the 3 newest always stay. A stopped module is skipped and keeps its last backups. How to set up the copy of the backups off-site is in [Off-site copy](/hilfe/backup-ausser-haus).

## Back up now {#jetzt-sichern}

You back up a single module under **Administration → Modules** in the menu of its card (⋮) with **Back up**, see [Start, stop and back up](/hilfe/module#starten-anhalten). **Back up all modules** is here on the page **Backup**: after a question you confirm with your passkey; on a phone and while another task of the module management runs, the button is locked. Stopped modules with their own database software are skipped; their last backups remain. The core itself and everything together you back up in the terminal of the server, for example before a bigger change. The command returns when both backups are done; that can take a few minutes:

```
sudo systemctl start vos-core-backup vos-supervisor-backup
```

## Check the state {#stand}

Under **Administration → Backup** you see for the core and each module with a database of its own whether the last run worked and how old the newest backup is. If one is older than 48 hours or the last run failed, the page warns. In the first 48 hours after the setup it does not warn yet. The terminal shows more:

```
systemctl list-timers 'vos-*'
sudo journalctl -u vos-core-backup -u vos-supervisor-backup
```

The first line shows when the next backup runs and when the last one ran. The log names every file that was created and every error. “backups are off” means: there is no key yet.

## Restore {#wiederherstellen}

You restore a backup of the core on a computer under **Administration → Backup** with **Restore a backup**, see [Restore a backup](/hilfe/backup-wiederherstellen). The assistant checks the backup with the identity before anything changes. Best check one backup like this every month and stop before confirming: only a checked backup is a backup.
