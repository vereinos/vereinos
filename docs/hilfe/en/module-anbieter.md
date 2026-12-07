# Modules of other publishers

Most modules come from VereinOS itself. Besides, the person who looks after the server can add publishers your club trusts, for example a service provider who builds a module for you. Their modules then appear under **Administration → Modules** in the tab **Add** next to those of VereinOS.

## Who publishes a module {#herausgeber}

Every card names the **publisher**: “VereinOS” or the short name of the publisher, for example `acme`. Modules of other publishers also carry the mark **Not from VereinOS**. The publisher belongs to the module for good: updates come only from it, never from another publisher and not from VereinOS either. If VereinOS offers a module with the same short name, the one of VereinOS counts; if only several other publishers offer it, it does not appear at all. An installed module stays with its publisher.

## What “not from VereinOS” means {#nicht-von-vereinos}

VereinOS has not checked such a module. It runs sealed off like every module, with the limits and rights it names when you install it, and cannot reach the data of other modules. With these rights, however, it can do anything its publisher has programmed, for example read details about members if it may “Read members”. So install it only if your club trusts the publisher, and read the rights in the dialog carefully. The dialog points this out when you install it and with every update. For every install and update, the audit log records which publisher the module came from.

## Adding a publisher {#vertrauen}

Which publishers the server trusts is decided only by the person who looks after the server: with the publisher's key in the file `/etc/vereinos/allowed_signers`, which only the server's administrator (root) can change. The publisher confirms the fingerprint of the key on a second channel, for example on the phone. It signs its catalog, and the supervisor takes it only with a valid signature:
```
sudo -u vereinos-supervisor vos-supervisor catalog import catalog.json
```
Nobody can add a publisher in the administration interface, not even with all rights. If the person deletes the publisher's line again, its modules keep running but get no more updates.

## Changing the publisher {#wechsel}

An installed module never changes its publisher, not even after **Remove** with **Keep the data**: the kept data stays bound to the previous publisher so that no other publisher gets it. If the same module is to come from another publisher in future, first back up what you want to keep. Then remove it with **Delete the data irrevocably** and install it again afterwards. If it was already removed without deleting the data, the person who looks after the server deletes the data in the terminal:
```
sudo -u vereinos-supervisor vos-supervisor remove <id> --purge
```
Without this step the install fails with the note that the module or its data belong to another publisher. Nothing is changed then.
