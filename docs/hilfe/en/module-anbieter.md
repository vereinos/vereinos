# Modules of other publishers

Most modules come from VereinOS itself. Besides, you can add publishers your club trusts, for example a service provider who builds a module for you. Their modules then appear under **Administration → Modules** in the tab **Add** next to those of VereinOS. Above the lists in **Installed** and **Add** you choose with **All**, **VereinOS** or the short name of a publisher which origin you want to see; the choice appears as soon as there are modules from more than one origin.

## Who publishes a module {#herausgeber}

Every card names the **publisher**: “VereinOS” or the short name of the publisher, for example `acme`. Modules of other publishers also carry the mark **Not from VereinOS**. The publisher belongs to the module for good: updates come only from it, never from another publisher and not from VereinOS either. If VereinOS offers a module with the same short name, the one of VereinOS counts; if only several other publishers offer it, it does not appear at all. An installed module stays with its publisher. A publisher can never replace modules of VereinOS or sign for VereinOS.

## What “not from VereinOS” means {#nicht-von-vereinos}

VereinOS has not checked such a module. It runs sealed off like every module, with the limits and rights it names when you install it, and cannot reach the data of other modules. With these rights, however, it can do anything its publisher has programmed, for example read details about members if it may “Read members”. So install it only if your club trusts the publisher, and read the rights in the dialog carefully. The dialog points this out when you install it and with every update. For every install and update, the audit log records which publisher the module came from.

## Data protection {#datenschutz}

Your club stays responsible for its members' data, also when a module comes from another publisher. If the publisher receives details about members, for example because its module may go online and sends them to it, or because it looks after your server, it processes them on behalf of the club. This usually needs a data processing agreement under Art. 28 GDPR, which the publisher can name or offer. Clarify this before you add the publisher.

## Adding a publisher {#abonnieren}

Whoever may manage modules adds a publisher under **Administration → Modules** in the tab **Publishers**. Clarify with the publisher beforehand whether you need a data processing agreement, see [Data protection](#datenschutz). The assistant **Add publisher** asks for three details the publisher gives you:

- a **short name**, for example `beekeepers` (3 to 32 characters: lowercase letters, digits and hyphens, starting with a letter, not with `vereinos`),
- the **address** of its catalog, starting with `https://`,
- its **key**, one line starting with `ssh-ed25519`.

The assistant also shows the **fingerprint** of the key in groups of four. If the publisher gave you a fingerprint, for example on the phone, compare it; this is not required but protects against a slipped-in key. To add the publisher you confirm with your passkey; this is not possible at a club terminal. VereinOS then fetches the first catalog right away and shows whether it worked. Its modules then appear under **Add**, marked **Not from VereinOS**. Every addition is recorded in the audit log, and everyone who may manage modules gets a notification.

**Later** keeps the short name, address and key in this browser, for example when you first have to ask the publisher for the key. When you open the tab **Publishers** again, **Continue** goes on. **Not now** forgets the details. On a phone you see the list; adding and ending work on a computer.

If the first fetch fails, for example because of a typo in the address or a key that does not match, choose **Correct the details**: your details stay, and adding again replaces the subscription just created. If someone else changed it meanwhile, it stays, and the assistant tells you so. Later on it works like this: **End subscription** and add the publisher again with the right details. If the publisher only fixed its catalog, get it in the list with **Fetch now** instead of waiting for the next fetch.

From then on VereinOS fetches the catalog about every hour, and also when someone opens the modules page (then at most every 15 minutes). So new modules and updates show up within about an hour; **Fetch now** in the list gets them at once. With every fetch the publisher sees the address of your server and the time, no details about members. The catalog must be public on the internet: VereinOS does not fetch addresses in your own network (such as `192.168.…` or `10.…`). VereinOS only takes the catalog if it is signed with the publisher's key and not older than the previous one. The list shows for each publisher when the last fetch was and how it went.

## Ending a subscription {#abo-beenden}

**End subscription** in the list asks first and names the installed modules of the publisher. They keep running but get no more updates. With **Remove** next to each module you take it out entirely. Ending is also recorded in the audit log and reported to everyone who may manage modules.

## Key change {#schluesselwechsel}

A publisher can announce a replacement key in its catalog in advance. If it loses its key or the key is stolen, it signs with the replacement key, and VereinOS takes it over on its own; the old key no longer counts then. Everyone who may manage modules gets the notification **Publisher … changed its key** with the new fingerprint, and the change is recorded in the audit log. Compare the fingerprint with the publisher on a second channel, for example on its website or by phone. If it does not match, end the subscription. For publishers entered on the server the key does not change on its own; there the person who looks after the server enters the new key.

## Publishers on the server {#vertrauen}

The person who looks after the server can also enter a publisher on the server: with its key in the file `/etc/vereinos/allowed_signers`, which only the server's administrator (root) can change. They import its signed catalog there with a command:
```
sudo -u vereinos-supervisor vos-supervisor catalog import catalog.json
```
Such a publisher appears in the tab **Publishers** as **Entered on the server** and can only be removed there. If the person deletes its line again, its modules keep running but get no more updates.

## Changing the publisher {#wechsel}

An installed module never changes its publisher, not even after **Remove** with **Keep the data**: the kept data stays bound to the previous publisher so that no other publisher gets it. If the same module is to come from another publisher in future, first back up what you want to keep. Then remove it with **Delete the data irrevocably** and install it again afterwards. If it was already removed without deleting the data, the person who looks after the server deletes the data in the terminal:
```
sudo -u vereinos-supervisor vos-supervisor remove <id> --purge
```
Without this step the install fails with the note that the module or its data belong to another publisher. Nothing is changed then.

## Offering modules yourself {#anbieten}

If you want to offer modules to clubs yourself, for example as a service provider, the guide [Offering modules](https://github.com/vereinos/vereinos/blob/main/docs/module-anbieten.md) (German) has all steps from the manifest to the signed catalog. Clubs then add you as described above under [Adding a publisher](#abonnieren).
