# Roles and rights

In VereinOS nobody gets rights directly. A **role** such as “Treasurer” bundles rights, and accounts get roles. Without a role an account can neither see nor change anything. You find the roles under **Administration → Roles**. To create, change and delete them you need the right “Give, take and manage roles” (`core.roles.write`); without it the page is read only. You give and take roles on the **Accounts** page.

## Create a role {#anlegen}

**Create role** asks for a name and an identifier. The name is shown everywhere; you can change it later with **Rename**. VereinOS suggests the identifier from the name, for example `uebungsleitung-jugend` for “Übungsleitung Jugend”. You can change it until you save; after that it is fixed. It has 2 to 32 characters: lowercase letters, digits and dashes, starting with a letter. If it is taken already, the field says so.

## Choose rights {#rechte}

The rights come in groups: first **Club (core)**, then one group per installed module with the name of the module. Groups can be folded. Choose only what the task needs. **Edit rights** changes the rights of an existing role; whoever has the role gets the new rights at once. If a module gives no name for a right, its identifier is shown. Rights of a module that is no longer installed are listed under **Rights of removed modules**. They stay stored and take effect again when the module comes back.

The built-in role **Administration** has all rights, also those of modules installed later, except “Connect AI applications”. It can neither be changed nor deleted.

## Nobody grants more than they have {#ausweitung}

So that nobody can give themselves more rights, you can only give a role rights you have yourself, or take them away. Other rights are greyed out with “You do not have this right yourself” next to them. A role with rights you do not have can neither be changed, renamed nor deleted by you; the buttons are off and give the reason. Whoever has the administration may do everything. You confirm every change with a passkey or code if you signed in more than ten minutes ago. What counts is always the check in the core; the page only explains it.

## Suggested roles {#vorgeschlagene-rollen}

Modules can suggest roles when you add or update them (see [Suggested roles](/hilfe/module#vorgeschlagene-rollen)). What you choose there, VereinOS creates here, or it adds the rights of the module to an existing role; after that they are ordinary roles you can rename, change and delete. The same rules apply as by hand, and nobody is assigned a role by this. The audit log marks such roles with the module that suggested them. If you remove the module, the roles stay.

## Delete a role {#loeschen}

Before deleting, VereinOS asks and says how many accounts have the role. These accounts lose the role and every right no other of their roles gives. If you have the role yourself, an extra notice warns you; after deleting, your rights are loaded again. The audit log records the deletion and every removal. It cannot be undone: create the role again if needed and give it out again.
