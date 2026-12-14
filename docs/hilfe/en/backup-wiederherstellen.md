# Restore a backup

With a backup you set the club data in VereinOS back to an earlier state: members, accounts, roles, settings and the inbox. This helps after a serious mistake or on a new server. The modules keep their data.

## Before you start {#vorher}

- You need a computer. On a phone VereinOS only shows a note.
- Whoever may manage modules **and** accounts may restore, that is the administration.
- Have the **identity** at hand. It is the secret key you saved when you [set up the backups](/hilfe/backup#einrichten). It starts with `AGE-SECRET-KEY-`.
- Tell the others: everyone has to sign in again afterwards.

If you only want to add members from a table, use **Import data**. It replaces nothing.

## How it works {#ablauf}

1. Open **Administration → Backup** and choose **Restore a backup**.
2. Choose a backup on this server, usually the newest. A backup from the off-site copy you first download to your computer and then upload with **Upload a file**.
3. Paste the identity or read it from its file, then **Check**. The server decrypts and checks the backup. Depending on its size this takes a few minutes.
4. **What happens** shows the date and age of the backup, the version, the club and the numbers. Read it calmly.
5. **Restore** asks for your passkey. Only now does anything change.
6. The server first backs up the current state, stops VereinOS, puts the data in place and starts again. The page shows the steps and waits. Then you see “Done, the backup is in place”. Sign in again with **To the sign-in**. You come back to **Backup**, with the result at the top.

**Later** closes the assistant. A checked backup then waits up to 60 minutes on the **Backup** page under **Continue**. **Not now** discards it.

## What changes {#folgen}

- **Everything since the backup is replaced.** New members, accounts, roles and settings since then are missing afterwards.
- What you ended since then comes back too: locked accounts are open again, revoked invitations and links for guests are valid again. Check this afterwards under **Administration → People** (also **Other accounts**), and lock or revoke them again.
- Members and accounts erased since the backup are erased again by VereinOS itself. Please delete documents deleted since then again by hand.
- All sign-ins end. Passkeys and authenticator apps stay valid.
- The state from before stays on the server for 7 days, then VereinOS deletes it.

The card with the result at the top of the **Backup** page reminds you of these checks. Until you choose **Got it** there, the overview of the **Administration** shows a line about it as well.

## Identity {#identitaet}

VereinOS uses the identity only for the check and does not store it. If you suspect that a stranger had access to the server, set up a new key afterwards ([Set up backups](/hilfe/backup#einrichten)). Without the identity nobody can open a backup.

**Identity lost?** Then the backups made with this key stay closed for good, for VereinOS as well. Set up a new key right away ([Set up backups](/hilfe/backup#einrichten)), so that the next backups can be opened again.

## If it does not work {#probleme}

- **Identity does not match:** If there are several, for example after a change, try the other one.
- **Backup damaged:** Take another, older backup.
- **Newer version:** The backup comes from a newer VereinOS. Update first ([Update the core](/hilfe/kern-update)).
- **Other server:** The backup comes from another installation. In the browser that works only on a freshly set up server; there you type the name of the club to be safe. Should it go onto this server, hand it to the person who looks after the server: they set up VereinOS anew or bring the backup back as the guide [Backup and restore](https://codeberg.org/oerm/vereinos/src/branch/main/docs/backup.md#kern) (German) says.
- **Nobody could sign in:** In the backup nobody has the administration with a passkey or an authenticator app. Then the restore is locked.
- **Something else is running:** A core update, a transport or a job for the modules is running. Wait until it is done and try again. The same goes for the result “An update of VereinOS ran at the same time”: nothing changed.
- **Order not taken:** The service for it is missing on the server, for example in a test environment. Nothing changed.

The result then shows at the top of the **Backup** page. “**Restore refused, nothing changed**” says it already. “**Restore taken back**” means: something went wrong, and VereinOS went back to the state from before by itself. “**Restore failed – VereinOS needs help**” means: going back failed as well. Then download the log and give it to the person who looks after the server. The way for them is in the guide [Backup and restore](https://codeberg.org/oerm/vereinos/src/branch/main/docs/backup.md#im-browser) (German). The state from before is not lost.
