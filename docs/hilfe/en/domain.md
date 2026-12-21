# Domain and certificates

For members to open VereinOS in the browser under an address of your own, three things are needed: a domain that points to your server, a certificate for the encrypted connection, and a little patience the first time. The page "Domain and certificates" shows how far you are. You find it under "Administration → Club → Domain and certificates": the tile "Administration" in the app grid at the top left, then "Club" in its navigation.

## DNS records {#dns}

You buy the domain from a provider (e.g. IONOS, STRATO, Hetzner, netcup). In the provider's customer menu you add records that say: "This domain belongs to this server."

- An **A record** points to the server's IPv4 address (four numbers like `203.0.113.7`), an **AAAA record** to its IPv6 address (the longer, newer form with colons).
- You need the records twice: for the domain itself (e.g. `verein.example`) and for all names below it (`*.verein.example`). The modules will run under these names later.
- VereinOS shows the exact values for copying on the page "Domain and certificates".

If the server has no public IPv4 address of its own (at home behind a router, say), the address is with your internet or server provider.

## Waiting for the records {#warten}

New or changed records are not known everywhere at once. It usually takes a few minutes, sometimes up to an hour.

- The check in VereinOS shows whether the records are right yet. You can start it again at any time.
- If it shows an address that is not yours, the old record is still cached or there is a second record with the same name. Delete duplicate records at the provider.
- There are at least 10 seconds between two checks. The interface tells you when you can check again.

## The certificate {#zertifikat}

The certificate gives you the padlock in the browser. VereinOS gets it from Let's Encrypt by itself, free of charge, and renews it in time. For this, `tls` must be set to `acme` in the configuration. First check whether it already is:

```
sudo vos-core config get tls
```

If it says `acme`, there is nothing to do. Otherwise set it like this:

```
sudo vos-core config set tls acme
```

So that Let's Encrypt can check your server, **ports 80 and 443** (the entrances for web pages) must be open from outside, also in the firewall in the provider's customer menu. Port 80 stays necessary, as every renewal is checked there.

What a terminal is, how to change a setting and when it takes effect is under [Changing the configuration](/hilfe/konfiguration#config-set).

## Why a new module page only works after a few minutes {#modulseite}

Every module gets an internet address of its own (such as `termine-x7k2.verein.example`) and a certificate of its own. The certificate is the proof that the connection is protected. Without it your browser refuses the page, so that nobody can listen in. VereinOS gets the certificate automatically and free of charge from Let's Encrypt, a recognised authority. Let's Encrypt checks that the address really belongs to your server.

VereinOS only looks for new addresses every few minutes. So after adding a module it runs at once, but its page can only be reached after up to 5 minutes. Until then your browser may show an error message. That is normal and does no harm. The finish dialog after adding checks by itself. As soon as the certificate is there, it enables "Open" and "Configure settings now". If you close the dialog, "Open" on the card and on the page of the module waits as well until the certificate is there, and then becomes available by itself. Below it you read that the page is still being set up. This applies in the first 15 minutes after adding, and only for accounts that may manage modules. Anyone else may see the browser's error message during that time and simply reloads the page a little later. If the certificate is still missing after 15 minutes, the card enables "Open" anyway and says you can open it again. If the page does not load then, wait a moment or look for the reason under "Domain and certificates".

If the dialog says the address could not be set up, Let's Encrypt has refused the certificate several times. The reason is shown under "Administration → Club → Domain and certificates". What to do then is in the next section, [When the state says "paused"](#pausiert).

## When the state says "paused" {#pausiert}

After three failed attempts in a row at Let's Encrypt, VereinOS stops trying by itself. This keeps your account at Let's Encrypt from being blocked. A certificate that is still valid stays in use.

1. **Fix the cause first.** The reason is shown next to the host (the name, such as `verein.example`). Common ones are a wrong DNS record, a closed port 80 or a wrong clock on the server.
2. **Then try again**, on the server in the terminal (how: [Changing the configuration](/hilfe/konfiguration#config-set)):

```
sudo -u vereinos vos-core tls retry verein.example
```

Replace `verein.example` with the host that is paused. Without a fix, the next attempt fails again and the host is soon paused again.
