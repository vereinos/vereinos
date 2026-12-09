# System state

## The traffic light {#ampel}

**Administration → System** shows how the server is doing. VereinOS checks five things every 15 minutes: **backup**, **certificates**, **disk space**, **modules** and **VereinOS update** (is there a new version of VereinOS?). Every check shows a symbol and a word:
- **fine** (tick): nothing to do.
- **warning** (triangle): act soon, such as a backup older than two days.
- **problem** (cross): act now, such as a module that is not running.
- **unknown** (question mark): VereinOS cannot check it right now. This does not turn the light yellow.

Under every row it says since when the state is so, with a link to where you fix it. **Check now** checks at once, at most once a minute; press it more often and it says “Checked just now”.

## Notifications {#benachrichtigungen}

When a check shows a warning or a problem, every person with the administration role gets a notification (the bell at the top right). The same state reports at most once a week, across restarts too. When a warning turns into a problem, a new one comes at once. When all is well again, no message comes. The messages name only the check and, for modules, the module, never server names, paths or people.

## Backup {#backup}

While there is no backup yet, the page shows a hint with **Set up backups** (opens the assistant under Administration → Backup), **Later** (the reminder on the start page of the administration stays) and **Not now** (hides the hint and the reminder on this device). More about the key is under [Backups](/hilfe/backup#schluessel). A warning after 48 hours without a backup, a problem after 7 days or when the last backup failed.

## Certificates {#zertifikate}

When a certificate ends in less than 14 days, there is a warning, under 3 days a problem. When VereinOS pauses ordering, that is always a problem: see [Domain and certificates](/hilfe/domain#pausiert). If another program on your server manages the certificates (your own reverse proxy), VereinOS does not check them; take care of renewing them there.

## Disk space {#speicher}

VereinOS checks its data folder and the one of Docker. A warning from 85 % used or under 2 GiB free, a problem from 95 % or under 500 MiB free. Then it helps to delete old files on the server, enlarge the disk at your provider or remove modules nobody uses. Backups are in `/var/backups/vereinos`; the 3 newest always stay.

## Modules {#module}

A module that is not running is a problem. A module that is just starting does not count yet; if it stays at starting for long, you see that under **Administration → Modules**. [Modules](/hilfe/module#zustaende) explains the states. If VereinOS cannot reach the service that starts the modules (the supervisor), see [Connecting the supervisor](/hilfe/supervisor#pruefen). An update for a module is a warning; update it under **Administration → Modules**.

## Error list {#fehlerliste}

Below are the last 100 events: when, which area and what happened, such as a refused [transport of the club structure](/hilfe/transport-struktur#hinweise). The list is kept in memory only and is empty after VereinOS restarts. It holds no names, paths or server names. How things are now is shown by the checks above.

## On the command line {#kommandozeile}

On the server, `vos system health` shows the same as a table once you are signed in with `vos login`. `--refresh` checks again at once (at most once a minute), `--json` prints the answer of the core unchanged, for your own monitoring for example. The command exits with 0 when all is well or unknown, and with 1 on a warning or a problem.
