# Changing the configuration

VereinOS reads its settings when it starts. You change them on the server in the terminal with a command. You do not need to edit a file in a text editor.

## Changing a setting {#config-set}

Three commands are enough:

```
sudo vos-core config get public_url
sudo vos-core config set public_url https://verein.example
sudo vos-core config unset addr
```

- `get` shows the current value, or the default if nothing is set.
- `set` sets a new value. VereinOS checks it first. If it is not valid, nothing changes and you see why.
- `unset` removes your setting, then the default applies again.

`sudo` is needed because the settings belong to the server's administrator. The command asks for your password on the server.

## The public address {#public-url}

`public_url` is the address at which you open VereinOS in the browser, e.g. `https://verein.example`.

- It must start with `https://` and contain a name, not an IP address like `192.168.1.5`. Signing in with a passkey only works with a name.
- Passkeys are valid for exactly this name. Whoever changes the address later needs new passkeys.
- The domain must point to the server in the DNS, see [DNS records](/hilfe/domain#dns).

## When a change has no effect {#umgebung}

Some servers also set settings through environment variables, such as `VOS_PUBLIC_URL`. Such a variable **overrides** the value from the configuration.

`vos-core config` warns you when this is the case. Remove the variable where it is set (usually in the systemd service settings), or change it there.

## Restarting {#neustart}

A changed setting only takes effect after a restart:

```
sudo systemctl restart vereinos
```

If the service has another name on your server, use that name. If VereinOS does not start afterwards, the log names every invalid setting. You can fix it right away with `config set` or `config unset`.
