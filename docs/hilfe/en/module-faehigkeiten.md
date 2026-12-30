# What a module may do in addition

## Allow {#erlauben}

Some modules need more than VereinOS allows them by itself. There are two such permissions at the moment:

- **Offline mode:** the module keeps working without internet, such as beekeeping at the apiary.
- **WebAssembly:** fast program parts, for example to show PDF files or maps.

Both carry the same risk: your browser then runs parts of the module. VereinOS cannot check these parts when they load. That is why VereinOS asks you first when you add or update a module.

If the module is not from the VereinOS catalogue, the dialog warns clearly. **Allow** then only works once you tick the box. The dialog says why:

- **Another publisher:** it is named. Only allow it if you trust that publisher.
- **Installed by hand on the server:** VereinOS cannot check who built the module. Ask the person who runs the server where it comes from.
- **Origin cannot be checked:** VereinOS does not know where this version comes from. This happens with modules that were installed some time ago. After the next update of the module from the VereinOS catalogue, the origin is known.

With **Do not allow** the module still runs. It just may not do more than other modules.

## Switch off {#ausschalten}

In the module view, **What the module may do in addition** shows what the module wants and what you have allowed. There you can switch a permission off at any time (**Switch off**, after you confirm). Or you allow it later (**Allow**).

If you switch offline mode off, the module only starts with internet. Entries made on a device without internet stay there. They are sent as soon as the module is opened there with internet again.

If you allowed something for a module from the VereinOS catalogue, it only counts while the module comes from there. If the module is later replaced by hand on the server, VereinOS takes the permission back. The same happens if you go back to a version that was installed by hand. You can then allow it again, with the warning.

You confirm with your passkey. Every change is in the audit log.

## After the core update {#uebernahme}

**The usual case:** [Membership fees](/hilfe/beitraege), [Club treasury](/hilfe/finanzen), [Beekeeping](/hilfe/imkerei) and [Donations](/hilfe/spenden) from the VereinOS catalogue keep their offline mode. VereinOS does not ask you anything about it. The result of the update says which modules this applies to.

**If the check does not work:** after the update VereinOS checks where these modules come from. If that does not work right away, offline mode keeps working for up to 24 hours. The top of the module list says until when. If the check still does not work by then, VereinOS switches offline mode off and tells you. You can then allow it in the module view if you trust the module.

**Installed by hand:** if one of these modules was not installed from the VereinOS catalogue but by hand on the server, offline mode is off. It stays off until you allow it. The same applies if VereinOS cannot check where the module comes from. Only allow it if you know where the module comes from.

**Version too new:** if a module needs a newer version of VereinOS, its card says so. The link there leads to the guide for the [update of VereinOS](/hilfe/kern-update#einzelner-server).

## Members in imported lists {#einlesen}

If a module accepts [lists from a table](/hilfe/import#listen) in which members occur, its page has the section **Members in imported lists**. There you allow, for each list, that the module receives an identifier for these members, or withdraw that. **Withdraw permission** takes effect with the next import; what has already been imported stays in the module. If it says “Not allowed” although you allowed it, VereinOS cannot check at the moment where the module comes from: look again in a few minutes. After a backup has been restored, the permissions of that time apply again.
