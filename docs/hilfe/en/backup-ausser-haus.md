# Off-site copy

Against disk failure, theft or fire, the server copies the backups every night between 5 and 6 am to storage at another place: a Nextcloud, a Hetzner Storage Box or a NAS with WebDAV. The files stay encrypted; the provider cannot read them. With a provider you still need a data processing agreement.

## Set up {#einrichten}

You set it up once in the terminal of the server. First create an empty folder on the storage, best with a user or app password of its own just for this. Then:

```
read -rs PW && printf '%s\n' "$PW" | sudo vos-core backup offsite setup --url https://cloud.example.org/remote.php/dav/files/verein/vereinos-backups/ --user verein --password-stdin; unset PW
```

`read` waits for the password; it does not appear on the screen. The command checks the connection and only then saves. Copies older than 30 days are deleted on the storage by the server; the 3 newest always stay. Give another period with `--keep-days 60`, a changed setup with `--replace`.

## Check the state {#stand}

Under **Administration → Backup**, the section "Off-site copy" shows when the last upload worked, or why the last one failed. To upload now and look:

```
sudo systemctl start vos-backup-offsite
sudo journalctl -u vos-backup-offsite
```

## Protection against deletion {#schutz}

Whoever has root on the server can delete the off-site copies too. So switch on the trash bin, versioning or snapshots on the storage.
