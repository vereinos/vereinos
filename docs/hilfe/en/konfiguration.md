# Changing the configuration

VereinOS reads its settings when it starts. You change them on the server with a command in the terminal. You do not need to edit a file in a text editor.

If someone else looks after the server, pass this page on to them.

## Changing a setting {#config-set}

A **terminal** is a window where you type commands. You open it in the customer menu of your server provider under "Console" or "Web console", or you connect via SSH (an encrypted connection to the server). Type the command and press Enter.

Three commands are enough:

```
sudo vos-core config get public_url
sudo vos-core config set public_url https://verein.example
sudo vos-core config unset addr
```

- `get` shows the current value, or the default if nothing is set.
- `set` sets a new value. VereinOS checks it first. If it is not valid, nothing changes and you see why.
- `unset` removes your setting, then the default applies again.

`sudo` at the start means: run as the administrator of the server, because only the administrator may change the settings. The server then asks for your password. **Nothing appears while you type, not even asterisks.** That is normal: type it anyway and press Enter.

## The public address {#public-url}

`public_url` is the address at which you open VereinOS in the browser, e.g. `https://verein.example`.

- It must start with `https://` and contain a name, not an IP address (numbers like `192.168.1.5`). Signing in with a passkey (with fingerprint, face or PIN instead of a password) only works with a name.
- Passkeys are valid for exactly this name. Whoever changes the address later needs new passkeys.
- The domain must point to the server in the DNS, see [DNS records](/hilfe/domain#dns).

## When a change has no effect {#umgebung}

This mostly concerns servers that someone else has set up. Some servers also set settings through environment variables (values the server hands to the program when it starts), such as `VOS_PUBLIC_URL`. Such a variable **overrides** the value from the configuration.

`vos-core config` warns you when this is the case. Remove the variable where it is set, or change it there. Usually that is the service settings of systemd (the part of the server that starts programs like VereinOS).

## Restarting {#neustart}

A changed setting only takes effect after a restart:

```
sudo systemctl restart vereinos
```

If the service has another name on your server, use that name. If VereinOS does not start afterwards, the log (the messages VereinOS writes when it starts, shown with `sudo journalctl -u vereinos`) names every invalid setting. You can fix it right away with `config set` or `config unset`.
