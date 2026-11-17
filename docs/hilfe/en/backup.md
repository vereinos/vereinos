# Backups

Every night VereinOS backs up the core (members, accounts, mailbox) and the databases of the modules, encrypted. For that it needs a key, once. Without it, VereinOS backs up nothing.

## Create the key {#schluessel}

Type in the terminal of the server (how: [Changing a setting](/hilfe/konfiguration#config-set)):

```
sudo vos-core backup keygen
```

The command puts the public key into `/etc/vereinos/backup-recipients.txt`. The server encrypts with it. The secret key, the **identity**, it shows only once on the screen. It starts with `AGE-SECRET-KEY-PQ-1`.

Everyone must be able to read the file (mode `644`), because the core and the supervisor read it as users of their own. If VereinOS reports that the key file cannot be read, this helps:

```
sudo chmod 644 /etc/vereinos/backup-recipients.txt
```

## Keep the identity {#aufbewahren}

Only the identity opens the backups. Keep it **right away** in two places: in the password manager of the club and on paper with the board.

**Never on the server**, never in an email. So even someone who takes over the server cannot read the backups. Without the identity, all backups are worthless.

## Nightly schedule {#zeitplan}

The core is backed up every night between 3 and 4 am, the modules between 3:30 and 4:30 am (time of the server). If the server was off at that time, it catches up at the next start. Backups older than 14 days are deleted; the 3 newest always stay. A stopped module is skipped and keeps its last backups.

## Back up now {#jetzt-sichern}

You back up a single module or all modules under **Administration → Modules** with **Back up** or **Back up all modules**, see [Start, stop and back up](/hilfe/module#starten-anhalten). The core itself and everything together you back up in the terminal of the server, for example before a bigger change:

```
sudo systemctl start vos-core-backup vos-supervisor-backup
```

The command returns when both backups are done. That can take a few minutes.

## Check the state {#stand}

```
systemctl list-timers 'vos-*'
sudo journalctl -u vos-core-backup -u vos-supervisor-backup
```

The first line shows when the next backup runs and when the last one ran. The journal names every file that was created and every error. “backups are off” means: there is no key yet.

## Restore {#wiederherstellen}

How to check a backup, copy it off site and restore it is in the guide [Backup and restore](https://codeberg.org/oerm/vereinos/src/branch/main/docs/backup.md) (German). Best check one backup a month with the identity: only a checked backup is a backup.
