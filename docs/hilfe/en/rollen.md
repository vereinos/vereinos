# Roles and rights

A role is a task in the club, for example treasurer. In VereinOS nobody gets rights directly: a **role** such as “Treasurer” bundles rights, and people with an account get roles. Without a role an account can neither see nor change anything. You find the roles under **Administration → Roles**. To create, change and delete them you need the right “Give, take and manage roles”; without it the page is read only. You give and take roles on the **Accounts** page.

## Create a role {#anlegen}

**Create role** opens a page of its own with three steps: **Name**, **Rights** and **Summary**. **Next** and **Back** move between the steps; only **Save** in the last step creates the role. **Cancel** asks first if you have changed something. In the first step you enter a name. The name is shown everywhere; you can change it later. Under **Details** is the identifier VereinOS uses for the role internally. It is suggested from the name, for example `uebungsleitung-jugend` for “Übungsleitung Jugend”; usually you need not touch it. You can change it until you save; after that it is fixed. It has 2 to 32 characters: lowercase letters, digits and dashes, starting with a letter. If it is taken already, VereinOS opens the details and the field says so.

## Choose rights {#rechte}

The rights come in areas: first **Club (core)**, then one area per installed module with the name of the module. The areas are folded at first; their header says how many rights are chosen. Each right has a short title and below it what it allows. Choose only what the task needs. **Edit rights** opens the same page for an existing role; there you can also change the name, the identifier stays. Whoever has the role gets the new rights as soon as you save. If a module gives no name for a right, it shows as “Another right (under “Details”)”. The technical identifiers of the rights are at the end of each area under **Details**, for whoever needs them. Rights of a module that is no longer installed are listed under **Rights of removed modules**. They stay stored and take effect again when the module comes back.

The built-in role **Administration** has all rights, also those of modules installed later, except “Connect AI applications”. It can neither be changed nor deleted.

## Rights that need others {#voraussetzungen}

Some rights only make sense together with another: whoever may edit members must also be able to read them. Below such a right it says “Needs: …”. When you tick it, VereinOS chooses the needed rights as well; the summary marks them as “added automatically”. If you want to remove a right that other chosen rights need, VereinOS asks first and names them: you can remove them too or cancel. A right brings nothing hidden along; the role has exactly the rights you see. Modules decide themselves which of their rights belong together.

Older roles may have a right without the one it needs. They keep working as before. When you open such a role, VereinOS adds the missing rights and tells you; **Save** takes them over. VereinOS does not allow a new gap, not in a [transport](/hilfe/transport) either.

## Nobody grants more than they have {#ausweitung}

So that nobody can give themselves more rights, you can only give a role rights you have yourself, or take them away. Other rights are greyed out with “You do not have this right yourself” next to them. A role with rights you do not have can neither be changed, renamed nor deleted by you; the buttons are off and give the reason. Whoever has the administration may do everything. You confirm every change with a passkey or code if you signed in more than ten minutes ago. What counts is always the check in the core; the page only explains it.

## Suggested roles {#vorgeschlagene-rollen}

Modules can suggest roles when you add or update them (see [Suggested roles](/hilfe/module#vorgeschlagene-rollen)). What you choose there, VereinOS creates here, or it adds the rights of the module to an existing role; after that they are ordinary roles you can rename, change and delete. The same rules apply as by hand, and nobody is assigned a role by this. The audit log marks such roles with the module that suggested them. If you remove the module, the roles stay.

## Roles through groups {#gruppen}

A role can be connected to a [group](/hilfe/gruppen), for example “Coaching” to the group “Football coaches”. Then every account of a member who is in the group today holds the role, without you giving it one by one. Whoever joins the group gets the role; whoever leaves it loses it. It ends on the day of leaving the club, like any other role.

**Connect and disconnect.** Open the role with **Edit rights** and unfold the section **Groups** in the step **Rights**. It lists the connected groups with their kind and “applies to N people”: that many accounts the role reaches through this group today or later. **Add group** with **Connect** connects another group, **Disconnect** removes the connection. Both take effect at once, without **Save**, and like every change to roles need a fresh confirmation. New roles get groups only after they were saved once. The administration cannot be connected to a group; it is always given directly. Without the right “View groups” you only see how many groups the role is connected to, and cannot connect one. The same rules as for giving roles apply: only someone who holds every right of the role can connect and disconnect it.

**Confirming the reach.** If the role has the right “Manage roles” or a right for accounts, and the group is a group by rule, VereinOS asks in a dialog highlighted in red: “This role will then apply to N people”, with the rights it is about. Only **Grant to N people** connects the role. The same holds when such a right is newly added to a role already connected to a group by rule. The reason: a rule grows without anyone choosing a person. If the number changes while the dialog is open, it shows the new number. **Cancel** changes nothing. A [transport](/hilfe/transport) cannot confirm this and refuses; add the right here instead.

**Origin.** Under **Accounts**, **Why does … have these roles?** unfolds every role of an account with “directly”, “through group …” or both. The page of a member shows the same under **Account**. Without the right “View groups” it only says “through a group”. The role chips under accounts still show only the roles given directly. If you take away a direct role the account also has through a group, the question tells you that it stays through the group.

## Role for one department only {#abteilung}

A role can also be given **for one department only**, for example “Department lead” only for “Football”. It then applies to the department and its sub-departments (“Football / Youth”).

**What it allows.** With the right “Read members” the person sees under **Members** only the members of these departments; at the top it says “You see the members of: …”. The way there is the app grid at the top: **Apps → Administration → Members**. Members of other departments, former members, groups and dates of birth stay hidden. With “Edit members” they add and edit members of their departments, but not members with an account or with another department, see [As a department leader](/hilfe/abteilungen#abteilungsleitung).

**What only works club-wide.** Only roles that contain nothing but “Read members”, “Edit members”, “Send club mail” and “Send mandatory notices” can be given for one department. “Send mandatory notices”, together with “Send club mail” for the same department, allows notices under the statutes or department rules that also reach members who unsubscribed from club mail (see [Club mail](/hilfe/rundmail#pflicht)). VereinOS gives this right to no role by itself; give it deliberately. Unsubscribing from club mail applies to all club mail of the club, including the club mail of other departments. Every other right – such as managing roles, viewing groups, accounts or rights of modules – always applies to the whole club. Administration is never given for one department only. Once a role is given for a department, it cannot get such a right; take it away there first.

**How to give it.** Under **Accounts** choose **Give role**, then the role, **Only for one department (with sub-departments)** and the department. After confirming with a passkey or code, the account shows “Department lead · Football”; the cross next to it takes it away again, after asking. In the role editor, **Given for departments** shows who holds the role for which department.

**Who may give it.** Someone who may manage roles and holds **every right of the role for the whole club** themselves. Otherwise a department lead could give themselves more departments. If you may not see departments, the choice is missing and given entries show “Department (not visible)”.

## Delete a role {#loeschen}

Before deleting, VereinOS asks and says how many accounts have the role. These accounts lose the role and every right no other of their roles gives. If you have the role yourself, an extra notice warns you; after deleting, your rights are loaded again. The audit log records the deletion and every removal. It cannot be undone: create the role again if needed and give it out again.
