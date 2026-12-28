[← Previous: Settings, shortcuts, the network, and fixes](10-settings-tray-and-faq.md) · [Find a chapter](README.md)

# Moving to another machine

![Backup and encrypted sync](../../img/en/backup_sync.png)

New computer, a reinstall, or the office machine and the one at home should share the same accounts, password book, separate browsers, and the models you added. Use **Backup & Sync** in the sidebar.

You do not have to quit the Antigravity clients. Before Studio writes anything from the remote side, or from an offline file, back onto this machine, it copies the old files into a rollback folder with a timestamp. If the merge was wrong, you can get them back.

## What syncs, and what stays on this machine

The left side is 4 modules. Check the ones you want. Secrets can be turned off on their own:

| Module (default) | What syncs | The useful detail |
| :--- | :--- | :--- |
| **Google account list** (on) | Account credentials (the refresh token), plan / note / tags, global tags, deletion records, and the list of accounts that should not be imported automatically | An account you delete on one computer does not come back on the other. Three switches under it: **Include account credentials (RT)** (on; off means the RT is not exported, a merge keeps credentials this machine already has, and a new computer skips an email it does not already have), **Sync per-account proxies** (off), and **browser config for those accounts** (off; only the binding and the matching profile for accounts you checked) |
| **Password book** (off) | Email, login password, 2FA secret, recovery email, phone, note, custom status, cooldown, alternative proxies, and the reference to the bound profile | Works with a master password or with the keychain, and merges by email. **Include login passwords and 2FA secrets** is on. Turn it off and only the email, recovery info, and note sync. A merge then leaves passwords already stored on this machine alone. If the password book on this machine is locked with a master password, sync, export, and import ask you to enter that password first. |
| **Browser profiles, the full set** (off) | Every separate browser profile, including ones not bound to an account, the bindings, the global default target, the default startup URLs, and proxies that belong to the browser | Browser cache, cookies, sign-in state, history, the program path, and extra launch arguments stay on this machine. They are not uploaded. |
| **BYOK models and strategy** (on) | Third-party and local providers, model bindings and variants, the context-compaction policy, disabled official models, the account-pool strategy, subagent and safety-review routing, and the model that generates session titles | The exclude list is matched by email. A Vertex service-account JSON file that points at a path on this disk usually breaks on the other machine. On Models, paste the JSON instead. |

A few things are tied to one computer and are **not** overwritten across machines: the primary account currently signed in on each device, the live quota cache, the local listen port, the global outbound proxy, where the clients are installed, and the window position.

## Restoring browser profiles

- **A separate profile.** On the new computer, Studio creates a clean isolated folder under the local browser-profile root. Open it once and sign in again. Later syncs keep using that folder. You can also mount a folder you already have, under Browser Profiles, and bind it.
- **A system profile, or a custom browser.** A profile of the same name in a browser already on this machine may be signed in as someone else. After the restore, open that account's browser settings, check them, and save once. A custom browser is marked as waiting to be linked to a browser on this machine. Register the program under **Browsers**, then link it. Accounts that share that profile do not each need the pick.
- **A shared profile that would clash.** If a profile is also bound to accounts that are not in the backup, and the restore would change settings for those accounts, Studio stops and lets you check. It does not overwrite them. If a remote sync finds that browser profiles were changed on both sides, you pick local or remote for all of them.

## Which place to sync to

Whatever you pick, the pieces land in an `Antigravity-Studio-Backup/` folder. If the path you chose already ends with that name, it is not nested again. Your cloud drive or the root of the repo stays tidy.

| Where | Who it fits | Default network |
| :--- | :--- | :--- |
| A local sync folder (the least setup) | The machine already has iCloud Drive, OneDrive, or Syncthing. Point at that folder and it works. | This disk |
| A private GitHub repo | Free, and you get history. A batch of changes becomes one commit. | Follows Studio's global proxy |
| A private Gitee repo | Easy to reach from inside China, and it costs nothing | Prefer direct |
| S3-compatible storage | Cloudflare R2 / AWS S3 (global proxy by default). Alibaba Cloud OSS / Tencent Cloud COS / self-hosted MinIO (prefer direct by default). | Chosen by the preset |
| WebDAV | Nutstore, Synology / fnOS NAS, Nextcloud, Alist | Prefer direct |

### A private GitHub or Gitee repo

- **GitHub.** Create a **Private** repo. A public repo is rejected, so the secrets do not land in the open. Create a fine-grained PAT that grants **Contents: Read and write** on that one repo only. If a direct connection is unstable, turn **prefer direct** off and it will use the global proxy.
- **Gitee.** Create a **private** repo and check **initialize with a README** so the default branch exists. The personal token needs the `projects` scope. Leave **prefer direct** on. Gitee's API has no batch write, so the first push of a few dozen accounts commits one file after another and takes a few seconds. After that, a normal change is one or two files and you will not notice it.

### WebDAV returns 401 on a Synology or fnOS NAS

The **Synology / fnOS NAS** preset turns on **WebDAV compatibility mode**. Other WebDAV servers can turn the same switch on under **Edit**. It forces one read or write at a time, turns Keep-Alive off, uses short HTTP/1.1 connections, and waits **320 ms** after each request before sending the next one. That avoids some NAS boxes answering 401 because they mishandle concurrent auth. If the last run only got halfway, keep the same folder and the same encryption passphrase and run **Check Diff** again to continue. If even **Test connection** returns 401, check the account, the app-specific password, and that the folder can be read and written.

## Encrypted, or plain files

When you set up the target, **Enable End-to-End Encryption** can be on or off:

- **On (this is the one to use).** The account refresh token, password-book secrets, and third-party API keys are encrypted on this machine with **Argon2id + XChaCha20-Poly1305** before they leave. The cloud drive and the git host never see the plaintext. Put the same sync passphrase on each computer and they can read each other. The passphrase and the repo token stay in a separate `0600` secrets file on this machine. They are not written into the main config, and they are not uploaded. To change the passphrase, check **Rotate vault passphrase**. That rewraps the key envelope. Existing shards are not uploaded again.
- **Off (plain).** It writes readable `.json` files, so there is no passphrase to remember. Only do this on a private repo you control, a local sync folder, or a NAS on a network you trust.

> The same remote folder cannot mix encrypted and plain. If the mode does not match, the connection test tells you to switch mode or to use a different folder prefix.

## Check the diff first, or take one file with you

- **Check Diff, then sync.** **Check Diff** only downloads a snapshot of the remote side and compares. It does not touch files on this machine. Read the added, updated, and removed lists, then click **Sync Now**. If both machines changed the BYOK config since the last sync, a dialog asks which side to keep.
- **One offline file (`.agysync`).** **Export File** and **Restore File** are at the bottom left. `studioctl` can do the same. Use it when the new machine is offline, or when you want a copy set aside. If encrypted cloud sync is already set up, you can check **use the sync encryption passphrase already configured**. You can also set a different passphrase, or export in the clear. An encrypted archive is gzip-compressed first, then encrypted. Restore merges. It does not wipe local accounts that are not in the backup. If the backup contains tombstones for accounts that were deleted, the page offers **Apply deletion records**, off by default, and you decide whether those accounts should be deleted here too.
- **The rollback copy.** Before any overwrite, the old `accounts.v1.json`, `config.v2.json`, and the password-book file `password-book.v1.enc` are copied into a rollback folder with a timestamp. After a sync or a restore, **Open Rollback Folder** shows up at the bottom left.

---

[← Previous: Settings, shortcuts, the network, and fixes](10-settings-tray-and-faq.md) · [Find a chapter](README.md)
