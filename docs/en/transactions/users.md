# Maintain users (SU01)

[Deutsch](../../transactions/benutzer.md) · **English**

**As of:** 2026-12-26, version 0.7.0. General operation of the screens: [TRANSACTIONS.md](../TRANSACTIONS.md).

## Purpose

`SU01` finds users of your own client, creates them, assigns or removes roles, blocks and unblocks
users and resets passwords.

## Operation

### Search

1. Start `SU01`. The list shows the users alphabetically.
2. Enter part of the user name, then “Search” or `ENTER`. Upper and lower case do not matter.
3. Double-click a row to open the user.

The list shows at most 200 users. If there are more, a notice appears; then narrow the search.

### Create

1. Choose “Create” in the list.
2. Enter user name, password and repetition.
3. For the roles you want, choose “Yes” in the “Assigned” column. Without the permission to assign roles, the
   table is missing and the user is created without roles.
4. “Save” (Ctrl+S). The new user is then open.

`ENTER` does not save. After `ENTER` and after every error message, the password fields are empty and must be filled in again.

### Change roles

1. Open the user, choose “Change roles”. Assigned roles are at the top.
2. Set “Assigned” to “Yes” or clear it. Rows cannot be added or removed.
3. “Save”. “Back” discards the selection.

Expired assignments count as not existing and can be granted again; they then apply immediately and
without a time limit. Future assignments count as existing. If a role stays on “Yes”, its time limit stays too.

### Template roles

Every new client receives these roles. In an existing client, the `bootstrap` command only creates missing roles, and only in the
client in `TALVIX_BOOTSTRAP_TENANT`. An existing role stays unchanged, even if transactions are added. What to do after an update:
[Permissions after the update](../INSTALLATION.md#permissions-after-the-update).

| Role | Task | Transactions |
|---|---|---|
| `PURCHASING` | purchasing | `ME21N`–`ME23N`, `MM01`–`MM03`, `ZLABEL`, `MMBE`, `MB51`, `ME11`, `ME13` |
| `SALES` | sales | `VA01`–`VA03`, `VF01`, `MM03`, `MMBE`, `VK11`, `VK13` |
| `WAREHOUSE` | warehouse | `MIGO`, `VL01N`, `MMBE`, `MB51`, `MM03`, `ME23N`, `VA03`, `ZRET`, `ZSCAN`, `ZLABEL` |
| `WAREHOUSE_LEAD` | warehouse management | like `WAREHOUSE`, plus `MB1C` and `MB1A`: postings without a purchase or sales order |
| `ACCOUNTING` | accounting | `FB50`, `FBL3N`, `FC10`, `MIRO`, `BP`, `F150`, `FF_5`, payments and open items, `ZKASSE`, plus `ME23N`, `VA03`, `MB51` |
| `ACCOUNTING_LEAD` | accounting lead | like `ACCOUNTING`, plus `OB52`, `FAGLGVTR`, `OBY6`, `FTXP`, `ZDATEV`, `ZGOBD`, `FOTV` and `ZIMPORT` |
| `DISPLAY` | display only | `ME23N`, `VA03`, `MM03`, `MMBE`, `MB51`, `FBL3N`, `FC10`, open items, `ME13`, `VK13`, `CS03`, `CO03` |
| `PRODUCTION` | production | `CS01`–`CS03`, `CO01`–`CO03`, `CO11N`, `MM03`, `MMBE`, `MB51` |

No template role may manage users, roles or clients. Ordering and paying are in separate roles; but TALVIX does not
check whether someone has both at the same time. Invoice and payment are together in `ACCOUNTING`: if you need a four-eyes
principle here, create your own roles for it.

### Block and unblock

Open the user, choose “Block” or “Unblock”. Both take effect immediately and without asking. Blocking ends all
sessions of the user.

### Reset password

1. Open the user, choose “Reset password”.
2. Enter the new password twice, “Save”.

All sessions of the user are ended. A blocked user stays blocked.

## Fields

| Field | Required | Note |
|---|---|---|
| User name | yes | 3 to 64 characters, no spaces or control characters; cannot be changed after creation |
| Password | yes | minimum length according to the server setting (`TALVIX_PASSWORD_MIN_LENGTH`), at most 72 bytes; umlauts and special characters count more than once |
| Repeat password | yes | must match exactly, leading and trailing spaces also count |
| Assigned | no | “Yes” or “No” |
| Role, Description | – | display |
| Valid from, Valid to | – | display; empty “Valid to” means no time limit |
| Status | – | active, blocked or deleted |
| Last logon | – | see limits |
| 2FA | – | yes if two-factor authentication is active |
| Created on, Changed on | – | display |

## Messages

| Message | Meaning |
|---|---|
| User … already exists | choose another user name |
| Password: at least … characters / Password is too long | adjust the length |
| The passwords do not match | fill in both fields again |
| Role … does not exist | the role does not exist in this client; reopen the screen |
| … is currently being edited by another user | try again later |
| The user has been changed in the meantime | go back and reopen the user; nothing was saved |
| You cannot remove your own roles | another administrator has to do this |
| No authorization (…) | the permission named is missing |

## Permissions

`transaction/SU01 execute` and, for everything in `SU01`, `user/* display` are required. In addition:

| Function | Permission | Audit entry |
|---|---|---|
| Create | `user/* create`, with roles also `role/* change` | `create` |
| Change roles | `role/* change` | `assign_user`, `unassign_user` per role |
| Block, unblock | `user/* lock` | `lock`, `unlock` |
| Reset password | `user/* change` | `reset_password` |

Functions without permission are not offered; the server checks again when executing. Passwords are never in the
audit log, in messages or in screens returned.

**Far-reaching permissions:**

- `user/* change` allows setting the password of every other user of the client, including that of an administrator. Whoever
  has it can then log on as this user, provided 2FA is not active. `bootstrap` gives it to the role
  `FULL_ACCESS`.
- `role/* change` allows assigning any role, including `FULL_ACCESS` and also to oneself.

Grant both permissions only to administrators.

## Limits

- Nobody can block themselves, remove their own roles or reset their own password here. Everyone changes their own
  password under “System → Change password” (audit entry `change_password`).
- Users with the status “Deleted” can only be displayed. Deleting, renaming and resetting 2FA are not possible.
- Validity periods of roles are displayed but cannot be entered.
- The role table shows at most 500 roles.
- “Last logon” only records logons with a password without 2FA. For a logon with 2FA, OIDC or LDAP the value
  stays unchanged.
- A newly set password also applies to users who otherwise log on through OIDC or LDAP; they can then
  additionally log on with a password.
- API keys of a user stay valid when the password is reset.
- `SU01` does not trigger webhooks (`user.created`, `user.locked`, `user.unlocked`); only the REST interface does.
