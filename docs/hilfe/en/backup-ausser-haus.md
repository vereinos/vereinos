# Off-site copy

Against disk failure, theft or fire, the server copies the backups every morning between 5 and 6 am to storage at another place: a Nextcloud, a Hetzner Storage Box or a NAS with WebDAV. The files stay encrypted; the provider cannot read them. With a provider you still need a data processing agreement.

## Set up {#einrichten}

For now, setting up works only in the terminal of the server. If you have no access there, give this page to the person who looks after your server. An assistant here in the interface is planned.

First create the folder on the storage, best with a user or app password of its own just for this. In the command, replace ADDRESS and USER:

```
read -rs PW && printf '%s\n' "$PW" | sudo vos-core backup offsite setup --url ADDRESS --user USER --password-stdin; unset PW
```

The ADDRESS is the folder, for example:

- Nextcloud: `https://cloud.example.org/remote.php/dav/files/USER/vereinos-backups/`
- Hetzner Storage Box (WebDAV switched on): `https://u12345.your-storagebox.de/vereinos-backups/`
- NAS, such as Synology with WebDAV over HTTPS: `https://nas.example.org:5006/vereinos-backups/`

`sudo` first asks for your password on the server, then `read` waits for the password of the storage; neither appears on the screen. The command checks the connection and only then saves; "the connection works" means it worked. Copies older than 30 days are deleted on the storage by the server; the 3 newest always stay. Give another period with `--keep-days 60`, a changed setup with `--replace`.

## Check the state {#stand}

Under **Administration → Backup**, the section "Off-site copy" shows when the last upload worked, or why the last one failed. To upload now and look:

```
sudo systemctl start vos-backup-offsite
sudo journalctl -u vos-backup-offsite
```

## If it does not work {#probleme}

The log names a code:

- `auth`: user or password wrong, or the user may not write. Set up the copy again with `--replace`.
- `not_found`, `redirect`: the address is wrong. Create the folder or set up the copy again with the right address.
- `unreachable`, `tls`: the storage cannot be reached or its certificate is invalid. Check the address and the certificate with the provider.
- `quota`: the storage is full. Make room or lower the period with `--replace --keep-days`.
- `timeout`, `server`, `size_mismatch`: mostly passing; the next run tries again. If it stays, ask the provider.
- `remote_conflict`: the storage already holds a backup of the same name with another size. The server never replaces anything. Have someone check whether the backups on the server were changed; only then move the file on the storage by hand.
- `config_invalid`: the settings file is broken. Set up the copy again with `--replace`.
- `local_read`, `failed`: the server could not read its backups, or something else went wrong. `journalctl` (above) shows the details.

## Switch off {#abschalten}

`sudo rm /etc/vereinos/backup-offsite.json` switches the copy off. What is already on the storage stays there; delete it there by hand once you no longer need it.

## Protection against deletion {#schutz}

Whoever has root on the server can delete the off-site copies too. Whoever takes over the server can push them out of the period with useless backups. So switch on the trash bin, versioning or snapshots on the storage.
