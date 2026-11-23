# Off-site copy

Against disk failure, theft or fire, the server copies the backups every morning between 5 and 6 am to storage at another place: a Nextcloud, a Hetzner Storage Box or a NAS with WebDAV. The files stay encrypted; the provider cannot read them. With a provider you still need a data processing agreement.

## Set up {#einrichten}

First create the folder on the storage, best with a user or app password of its own just for this: a sub-account that sees only this folder on the Storage Box, an app password on the Nextcloud.

Then, under **Administration → Backup**, section "Off-site copy", choose **Set up off-site copy** (you need the right to manage modules):

1. **Target:** the address of the folder, such as `https://cloud.example.org/remote.php/dav/files/USER/vereinos-backups/` (Nextcloud), `https://u12345.your-storagebox.de/vereinos-backups/` (Hetzner Storage Box with WebDAV) or `https://nas.example.org:5006/vereinos-backups/` (NAS with WebDAV over HTTPS).
2. **Access:** user and password of the storage. Your password manager can fill them in.
3. **Test connection:** the server signs in to the storage and looks for the folder; it writes nothing. Below, you can change the retention (default 30 days; the 3 newest copies always stay).
4. **Save:** only after a successful test. You briefly confirm that it is you (for example with your passkey), then the server takes over the setting. "Saved" means it worked. The server never shows the password again, not even to you. **Change target** therefore asks for all entries again. "Later" keeps address and user in this browser tab, never the password; "Not now" hides the hint, and you can set it up here at any time.

### In the terminal {#terminal}

Without a browser, or if you do not want to give the server the password through the interface, the person who looks after your server sets up the copy in the terminal. Replace ADDRESS and USER:

```
read -rs PW && printf '%s\n' "$PW" | sudo vos-core backup offsite setup --url ADDRESS --user USER --password-stdin; unset PW
```

`sudo` first asks for the password on the server, then `read` waits for the password of the storage; neither appears on the screen. The command checks the connection and only then saves. At the end, it reports that the connection works. Give another period with `--keep-days 60`. You set up a new target with `--replace`:

```
read -rs PW && printf '%s\n' "$PW" | sudo vos-core backup offsite setup --url ADDRESS --user USER --password-stdin --replace; unset PW
```

### Lock {#sperre}

If nobody shall change or switch off the target through the interface, create a lock file in the terminal: `sudo touch /etc/vereinos/backup-offsite.lock`.

Then Administration → Backup shows no assistant, the server refuses every change from the browser, and only the terminal works. `sudo rm /etc/vereinos/backup-offsite.lock` lifts the lock.

## Check the state {#stand}

Under **Administration → Backup**, the section "Off-site copy" shows when the last upload worked, or why the last one failed. To upload now: `sudo systemctl start vos-backup-offsite`, to look: `sudo journalctl -u vos-backup-offsite`.

## If it does not work {#probleme}

The log names a code:

- `auth`, `not_found`, `redirect`: user, password or address are wrong, the folder is missing, or the user may not write. Create the folder and set up the copy again with **Change target** (or `--replace`).
- `address_refused`: the address points to the server itself or an internal address the copy must not reach. A tunnel to this server (127.0.0.1) is not accepted. Use the address of the storage in the club network (NAS) or over a VPN.
- `unreachable`, `tls`: the storage cannot be reached or its certificate is invalid. Check the address and the certificate with the provider.
- `quota`: the storage is full. Make room or lower the period with **Change target**. `config_invalid`: the settings file is broken; set up the copy again with **Change target**.
- `timeout`, `server`, `size_mismatch`: mostly passing; the next run tries again. If it stays, ask the provider.
- `remote_conflict`: the storage already holds a backup of the same name with another size or another checksum. The server never replaces anything. Have someone check whether the backups on the server were changed; only then move the file on the storage by hand.
- `local_read`, `failed`: the server could not read its backups, or something else went wrong. `journalctl` (above) shows the details.

## Switch off {#abschalten}

Under Administration → Backup choose **Switch off** and confirm. The server then deletes the access data. In the terminal: `sudo rm /etc/vereinos/backup-offsite.json /etc/vereinos/backup-offsite.target.json`. What is already on the storage stays there; delete it there by hand once you no longer need it.

## Protection against deletion {#schutz}

Whoever has root on the server can delete the off-site copies too. Whoever takes over the server can push them out of the period with useless backups, switch the target off or point it to their own; while you set it up in the browser, they would see the password too. So use an account just for the backup folder and switch on the trash bin, versioning or snapshots on the storage. To be entirely safe, set it up in the terminal and create the lock file (above).
