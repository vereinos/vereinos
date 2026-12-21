# What a module may do in addition

## Allow {#erlauben}

Some modules need more than VereinOS allows them by itself. There are two such capabilities at the moment: **Offline mode** (the module keeps working without internet, such as beekeeping at the apiary) and **WebAssembly** (fast program parts, for example to show PDF files or maps). Both have the same catch: your browser then runs parts of the module without VereinOS being able to check them when they load. That is why VereinOS asks you when you add or update a module before it allows a capability. If the module is not from the VereinOS project, the dialog warns clearly, and **Allow** only works once you tick the box. With **Do not allow** the module still runs, just without this capability.

## Switch off {#ausschalten}

On the detail page of the module, **What the module may do in addition** shows what it asks for and whether it is allowed. There you switch a capability off at any time (**Switch off**, with a question first) or allow it later (**Allow**). If you switch offline mode off, the module only starts with internet. Entries made on a device without internet stay there and go out as soon as the module is opened there with internet again. You confirm with your passkey; every change is in the audit log.

## After the core update {#uebernahme}

Membership fees, Club treasury, Beekeeping and Donations from the catalogue of the project keep their offline mode at the core update without a question. After the update the result says which modules this applies to. If VereinOS cannot check where they come from shortly after the update, offline mode keeps working for up to 24 hours, and the top of the module list says until when. If the check does not work by then, VereinOS switches offline mode off and tells you; you can allow it on the detail page if you trust the module. If one of these modules was not installed from the catalogue but by hand on the server, offline mode is off until you allow it. If a module needs a newer version of VereinOS, its card says so with a link to the guide for the [core update](/hilfe/kern-update).
