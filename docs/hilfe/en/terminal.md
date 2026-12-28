# Terminal

The **terminal** under **Administration → Terminal** is a window you type commands into. It is meant for experts. You do not need it for the daily work in the club: everything important also works on the normal pages.

## What it is for {#wofuer}

With the terminal you ask VereinOS with short commands, for example when someone helps you to find a fault. It runs in a sealed-off area without internet and only knows commands for VereinOS, not for the server itself. You are signed in there already and may do exactly what your account may do elsewhere. Only type commands that you understand or trust.

## Leaving {#verlassen}

- **End it:** type `exit` and press Enter, or choose **End** below the terminal. It ends by itself after 15 minutes without input and after 60 minutes at the latest.
- **On to the page with the keyboard only:** press Esc and right after it Tab. The terminal keeps running.
- **A command does not stop:** press Ctrl and C together.

Files you create in the terminal are gone after it ends.

## The most important commands {#befehle}

Type the command and press Enter. These commands only show something and change nothing:

- `vos version` shows which version is running.
- `vos system health` shows the state of the server like **Administration → System**.
- `vos members list` shows the member list.
- `vos departments list` shows the departments.
- `vos groups list` shows the groups.
- `vos roles list` shows the roles with their rights.
- `vos-supervisor list` shows the modules with version and state.
- `vos-supervisor backup list` shows the backups of the modules.

This command starts something; you then confirm it in the browser next to the terminal:

- `vos-supervisor backup create --all` backs up all modules with data of their own.

Whether a command works depends on your rights.

## All commands {#alle}

`vos help` shows all commands with a short explanation, `vos-supervisor help` those for modules. This help and the output of the commands are in English only.
