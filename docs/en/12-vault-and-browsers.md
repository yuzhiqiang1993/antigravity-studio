[← Previous: Connect the four clients](02-overview-and-hosts.md) · [Find a chapter](README.md) · [Next: What is left on each account →](04-accounts-and-quotas.md)

# A password book, and a browser per account

Even if you only use one or two accounts, and you never turn automatic switching on, these two are the part of Studio you will open most often.

A handful of Google accounts, and the annoying part is rarely the quota. The password is in a note. The 2FA code is on the phone. A dozen accounts share one Chrome, and one wrong click lands you in the wrong one. A verification mail or an appeal link opens the default browser, which is signed in as someone else.

Studio puts a **password book on this machine** and **separate browser profiles** together under **Account management**. You stop jumping between apps for the daily stuff.

## Where to open it

- On **Accounts**, click **Account management** in the top bar. Once you are on the page, **Pin to sidebar** in the top bar (or **Settings → General → Customize sidebar**) keeps it in the left nav, one click away.
- On Account management, the top bar switches between **Passwords** and **Browser Profiles**.
- On any account card under Accounts, right-click or open the `…` menu, then browser and proxy, then **Passwords**. If this account already has an entry, a popover opens on the card and starts its browser. A globe on the bottom of the card starts or stops the bound browser on its own.

## Use it as a password book

![The password book on this machine](../../img/en/account_vault.png)

**Passwords** lists the accounts you have already added to Studio. **Add entry** records an account that is not signed in to Studio yet. If you later remove an account from Studio, the password-book row stays at the end of the list. It is not deleted with the account.

Each row can hold:

- **Sign-in.** Email, password, and the TOTP secret. Paste a Base32 secret or an `otpauth://totp` link. A 6-digit code is generated on a 30-second countdown. Click it to copy. When you move an authenticator, you can confirm and then copy the setup secret.
- **Recovery, status, and a note.** Phone, recovery email, a status you write yourself (such as "appealed" or "resting the account"; old statuses can be reused), and a note. If the same email is also on Accounts, the note is shared. Edit it in either place and the other updates.
- **The browser proxy, and spare proxies.** On the row or in the detail you can see the proxy node and port the bound profile is using, change the browser proxy in place, and store up to 64 **alternative proxies** for that account, encrypted. You can import proxy ports scanned on this machine in one click.
- **A cooldown.** You just changed region, just passed a check, or the account is new and you want a few quiet days. Set a start time and a number of days. Later, when you are about to open that account's browser from the Passwords page or from the popover on the account card, you get a warning first. Confirm, and the timer starts again from this successful launch. The cooldown only warns you about opening the browser. Quota refresh and scheduling are not affected.

### Locked, and cleared

Everything in the password book is encrypted on this machine. Nothing is uploaded.

- **Seeing the password.** **Access password** in the top bar sets a master password for this machine. If you do not want to type one every time, skip the master password and use the system keychain.
- **The clipboard, and locking.** 30 seconds after you copy a password or a code, the clipboard is cleared. Hide the main window, lock the screen, or let the machine sleep, and it locks and immediately clears what you just copied. Minimize the main window and it locks at once and hides the page data. The in-place preview popover also clears the clipboard at once when the window is hidden or minimized. Before a screenshot, the eye at the top right masks the values in place.
- **Do not send the password to an assistant.** Even if you let an assistant set up the browser and the proxy, type the password and the 2FA secret yourself in **Add entry** or edit. Do not put them in the chat.

## One browser per account

![Separate browser profiles](../../img/en/browser_profiles.png)

With more than a couple of accounts, the stable setup is **one profile each**. Cookies, cache, and sign-in stay apart. The exit proxy and the profile settings stay apart too, so the accounts do not leak into each other.

Open **Account management → Browser Profiles**. The top bar sets the **Global Default Browser**, **Test Open**, and a chain icon that shows bindings and a wrong-account state, per account. Three tabs under that:

- **Managed Profiles.** Isolated browser folders that Studio manages. Each one has its own profile data, proxy, time zone, language, and fingerprint. This is the one to use when you have several accounts. You can clear the cache and keep the cookies and the sign-in, change the folder where Studio keeps them, and mount a folder that is already on this machine. Deleting the record does not delete the files on disk.
- **Detected Profiles.** Studio scans Chrome, Edge, Brave, Vivaldi, Opera, Chromium, Firefox, Zen Browser, LibreWolf, and the profiles they already have. You can bind one of those and use it. Arc on macOS uses its own Spaces, not the usual profile path, so it shows up under **Browsers** and is used as a normal browser.
- **Browsers.** The browser programs that were found, and whether they are running. A portable build, or one installed outside the default path, can be registered here by hand.

### A new separate profile

**New Profile** at the top right. These are the fields that matter:

1. **Name and engine.** A name you will recognize. When you bind an account, the default is the part of the email before the `@`. Pick a Chromium-family or Firefox engine that is already on the computer.
2. **Which account.** Pick an account you already have. Browser actions for that account then use this profile.
3. **Proxy, 4 modes.** **Follow System**, **Use Account Proxy**, **Use Global Proxy**, and **Custom Proxy**. A custom address scans common local ports from Clash, FlClash, Verge, and the like, and shows whether the port answers and which time zone that implies. Only a Chromium engine, and only a proxy with no username or password, can receive the proxy as a launch argument. Firefox and other Gecko engines only support **Follow System**.
4. **Region, time zone, and fingerprint (Chromium).** 15 built-in region presets set the time zone, the language, and the location coordinates together. The fingerprint can follow this machine, or an isolated mode that builds stable hardware values from a seed: WebGL, CPU cores, memory, and window size. You can randomize, go back to automatic, or type an override.
5. **Startup URLs.** Open the startup-URL bar. Up to 8 addresses. Built-in presets cover the Google home page, Gmail, an IP exit check, and the Google account page. Any URL is fine. They open every time the profile starts.

On Windows, a managed Chromium profile using the machine's native fingerprint follows the system time zone in automatic mode. Only a custom time zone enables a local debugging port to apply the time zone and any selected language. Hardware and location settings stay unchanged. Close the profile and reopen it from Studio after a change. To follow the proxy region automatically, use an isolated fingerprint. A region inferred from a Clash listener name is only a hint.

### Once it is bound

These then use that account's own browser:

- The account shows **needs verification**, **service banned**, or **region not supported**. From that dialog, verify, appeal, or change the linked region, and the browser that opens is the one bound to this account. You will not land in the wrong sign-in. If a system profile's local signed-in email does not match the account, you get a **wrong-account** warning.
- **Google Quick Links** (18 entries for the subscription, the region, and security) open in the bound profile.
- Adding an account through Google OAuth: pick the target browser and check auto-bind. Sign in once and it is remembered. If a proxy or a remote desktop blocks the callback, **Copy authorization link** is still there.
- The top of the page shows how many browser instances are running. **Close All (N)** quits the managed profiles and the running browsers that are bound or are the default. The confirm dialog says which ones.

## Let an assistant set up the browsers

Both **Passwords** and **Browser Profiles** have **Ask AI to Set Up** in the top bar.

Click it, paste the prompt to an assistant that can already talk to Studio, and it first checks which browsers are installed, which profiles exist, and which proxy ports are open. It gives you a plan for bindings and proxies and waits for a yes before it does anything. It does not change your global proxy on its own.

### Manage alternative proxies with the CLI or MCP

Choose **Manage alternative browser proxies** in the AI assistant guide, or use these independent examples. Substitute your own account IDs and local ports. Check the old address before editing or deleting.

```bash
studioctl browser proxy-candidates list --account ACCOUNT_A --account ACCOUNT_B --json
studioctl browser proxy-candidates add --account ACCOUNT_A --account ACCOUNT_B --proxy 7900 --proxy 7898 --json
studioctl browser proxy-candidates update --account ACCOUNT_A --from 7900 --proxy socks5://127.0.0.1:7897 --confirm --json
studioctl browser proxy-candidates delete --account ACCOUNT_B --proxy 7898 --confirm --json
```

Call `studio_browser_proxy_candidates_list` with an `accounts` array to query saved alternatives. For writes, call `studio_browser_proxy_candidates_manage` with arguments such as `{"action":"add","accounts":["ACCOUNT_A","ACCOUNT_B"],"proxies":["7900","7898"]}`. Use `action=update` with `from` and a single replacement, or `action=delete` with the addresses to remove. Both require `confirm=true`.

- Specify Studio account IDs or emails. The same change applies to each account. Appending skips duplicates. Updates keep the original position. A missing target, duplicate replacement or more than 64 entries per account stops the entire batch.
- A port alone uses HTTP on 127.0.0.1. Only credential-free loopback HTTP and SOCKS5 addresses are accepted. Other addresses are preserved and counted in `other_count`. The first addition can create a record with alternatives only. Removing the last alternative removes the empty record only if it contains no other data.
- Check `changed` for each account and list `candidates` again. Active browser proxies, account proxies and the gateway stay unchanged. Reopen the password book if it was already on screen.
- Studio uses the system keychain by default. For a protected book, use `--book-password-env` or MCP `book_password_env` with the name of a `STUDIO_SYNC_` variable already available in the calling process.

## Take it to another computer

On **Backup & Sync**, check the password book and **Browser profiles, the full set**. They travel with the encrypted sync:

- The password book merges by email, and you can choose whether login passwords and 2FA secrets are exported.
- Browser profiles sync the profile settings, the account bindings, the global default target, the startup URLs, and the dedicated proxies. Cookies, sign-in state, history, cache, and extra launch arguments stay on the old machine. The first time you open that profile on the new computer, sign in again. See [Moving to another machine](11-backup-and-sync.md).

---

[← Previous: Connect the four clients](02-overview-and-hosts.md) · [Find a chapter](README.md) · [Next: What is left on each account →](04-accounts-and-quotas.md)
