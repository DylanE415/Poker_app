# Deploying the poker app on a new computer

How to go from a blank computer to a live site at `https://anglepoker.win`, using a Cloudflare Tunnel.

- Instructions are given for **Linux** (Raspberry Pi or another Debian-based system) and **Windows**.
- Replace anything in `CAPITALS`, such as `YOUR_USER`.
- **Never save a tunnel token, `users.json` password hashes or login links in this file.**

## How it fits together

    visitor -> Cloudflare -> tunnel -> cloudflared on your server -> poker app (localhost:8080)

- **Poker app:** one Go program. It serves the pages in `static/` and always listens on port 8080.
- **cloudflared:** connects your server out to Cloudflare. You don't need port forwarding or a public IP address.
- **DNS record:** decides which tunnel, and so which server, gets visitors.

The app's folder looks like this on a server:

    poker/
      server/server        Linux program (Windows: poker-server.exe in poker/)
      static/              web pages, cards, sounds
        ledger.json        LIVE DATA: everyone's winnings and losses
      users/
        users.json         LIVE DATA: accounts

The app must be started **from the `poker` folder**, because it looks for `static/` and `users/` there.

## Before you start

You need:
- the new computer, with internet access and set to not sleep
- access to the Cloudflare account that has `anglepoker.win`
- access to the GitHub repo: https://github.com/DylanE415/Poker_app
- if you are moving from another server, its `users/users.json` and `static/ledger.json`

**If you are moving servers:** have everyone leave the tables, stop the old app, and only then copy those two files. This way nothing changes after you copy them. The copies in Git are old; don't use them for a live site.


## 1. Install Git and Go
You need Go **1.24 or newer**.

**Linux:** the version from `apt` may be too old. Download the archive for your computer from https://go.dev/dl/ (`linux-arm64` for a 64-bit Pi, `linux-amd64` for most PCs). Run `uname -m` if unsure: `aarch64` means arm64.

    sudo apt update && sudo apt install -y git curl
    sudo rm -rf /usr/local/go
    sudo tar -C /usr/local -xzf go*.linux-*.tar.gz
    echo 'export PATH=$PATH:/usr/local/go/bin' >> ~/.profile
    source ~/.profile
    go version

**Windows (PowerShell):** then open a new window.

    winget install --id Git.Git
    winget install --id GoLang.Go
    go version


## 2. Get the code

    git clone -b BRANCH https://github.com/DylanE415/Poker_app.git
    cd Poker_app
    git log --oneline -3

Use the branch with the latest code. As of November 2026 that is `test`; `main` is older. Check that the newest changes you expect are listed. Work that hasn't been committed **and pushed** from your main computer won't be there.


## 3. Create the app folder

### Linux
Run from inside `Poker_app`:

    mkdir -p ~/poker/server ~/poker/users
    cp -r dev/static ~/poker/static
    (cd dev && CGO_ENABLED=0 go build -trimpath -o ~/poker/server/server .)
    echo '{"ledger":[]}' > ~/poker/static/ledger.json

### Windows (PowerShell)
Run from inside `Poker_app`:

    $app = "$HOME\Desktop\projects\Poker_live"
    New-Item -ItemType Directory -Force "$app\users" | Out-Null
    robocopy dev\static "$app\static" /E /XF ledger.json
    go -C dev build -o "$app\poker-server.exe" .
    Set-Content "$app\static\ledger.json" '{"ledger":[]}' -Encoding ascii

If `$app` already holds a live site, **don't run these**; see "Updating the app".


## 4. Add accounts and the ledger
The app **won't start** without at least one account in `users/users.json`.

### Moving from another server
Copy the old server's `users/users.json` and `static/ledger.json` into the same places in the new folder, replacing the empty ledger. For example, from the computer that has the files:

    scp users.json YOUR_USER@SERVER_ADDRESS:~/poker/users/users.json
    scp ledger.json YOUR_USER@SERVER_ADDRESS:~/poker/static/ledger.json

### Starting fresh
Create a password hash. From `Poker_app`:

    cd users
    go run .

Type a password, press Enter and copy the line that starts with `$2a$`. Then create `users/users.json` **in the app folder** (not in `Poker_app`):

    {
      "users": [
        {
          "id": "01",
          "username": "YOUR_NAME",
          "password_hash": "PASTE_HASH_HERE",
          "display_name": "YOUR_NAME"
        }
      ]
    }

Everyone else can use the site's sign-up page. On Windows, save the file as UTF-8 **without** a BOM (VS Code does this by default).


## 5. Test on the server itself

**Linux:**

    cd ~/poker
    ./server/server

**Windows:** create `start.cmd` in the app folder with these lines, then double-click it:

    @echo off
    cd /d "%~dp0"
    poker-server.exe
    pause

You should see `Server on :8080`. Open http://localhost:8080/login (on a server without a screen, run `curl -I http://localhost:8080/login` in a second terminal and look for `200`). Press Ctrl+C when done.


## 6. Make the app start automatically

### Linux (systemd)
Run `whoami` to find your username. Then create the service file:

    sudo nano /etc/systemd/system/poker.service

Paste this, replacing `YOUR_USER` in all three places:

    [Unit]
    Description=Poker app
    After=network-online.target
    Wants=network-online.target

    [Service]
    User=YOUR_USER
    WorkingDirectory=/home/YOUR_USER/poker
    ExecStart=/home/YOUR_USER/poker/server/server
    Restart=on-failure
    RestartSec=5

    [Install]
    WantedBy=multi-user.target

Then:

    sudo systemctl daemon-reload
    sudo systemctl enable --now poker
    systemctl status poker
    curl -I http://localhost:8080/login

That user must own the app folder, because the app writes to `users/` and `static/`. To see the app's messages: `journalctl -u poker -f`.

### Windows
The simplest way is to double-click `start.cmd` whenever you want to host, and leave the window open. Closing it stops the game.

To start it when you sign in, press Win+R, enter `shell:startup`, and put a **shortcut** to `start.cmd` in that folder. It won't start until someone signs in.

Also set Windows power settings so the computer never sleeps while plugged in.


## 7. Set up the Cloudflare Tunnel
**Give every server its own tunnel.** If two servers run the same tunnel, visitors can be sent to either one, each with different games and money records.

1. In the Cloudflare dashboard, open **Tunnels** (often under **Zero Trust -> Networks**; menu names change).
2. **Create a tunnel** and name it after the server, such as `poker-pi` or `poker-pc`.
3. Write down its **Tunnel ID**. The ID isn't secret.
4. Choose your operating system. Cloudflare shows the install commands.

The command containing the long **token** is secret. Anyone with it can run your tunnel and receive your visitors, including their passwords. Don't paste it into chats, screenshots or Git. If it leaks, rotate the token or replace the tunnel.

**Linux:** run the commands Cloudflare shows for Debian and your processor. The last one is like `sudo cloudflared service install TOKEN`. Then:

    sudo systemctl enable --now cloudflared
    systemctl status cloudflared

**Windows:** install the program, open a **new** PowerShell window **as Administrator**, and run the install command:

    winget install --id Cloudflare.cloudflared
    cloudflared.exe service install TOKEN

Wait until the dashboard shows the tunnel as **Healthy**.

On Windows the service starts automatically at boot. If you'd rather start it yourself (run as Administrator):

    Set-Service cloudflared -StartupType Manual
    Start-Service cloudflared
    Stop-Service cloudflared
    Get-Service cloudflared | Select-Object Status, StartType


## 8. Point the domain at the new server
**This switches the live site.** If another server is live, have everyone leave its tables first.

### Add the published application
In the new tunnel, open its routes tab (**Published applications**, **Public Hostnames** or **Routes**) and add:

| Field | Value |
|---|---|
| Subdomain | empty |
| Domain | `anglepoker.win` |
| Path | empty |
| Service URL | `http://localhost:8080` |

Type the URL with no spaces and no `/` at the end. Grey example text such as `www` or `^/blog` is not needed.

### Check the DNS record
Adding the route to a domain that already has a record may **not** change that record, so always check. Go to **anglepoker.win -> DNS -> Records** and find the record named `anglepoker.win` (or `@`). It must be:

| Field | Value |
|---|---|
| Type | `CNAME` |
| Target | `NEW_TUNNEL_ID.cfargotunnel.com` |
| Proxy status | Proxied (orange cloud) |

**Before editing, write down the old target.** That is how you switch back. Then change the target and save.

If Cloudflare says the record already exists when you add the route, remove the route from the old tunnel (keep the tunnel itself), delete only that DNS record, and add the route again.

### Optional: www
`www.anglepoker.win` only works if you add it too: a second published application with subdomain `www`, with its own DNS record pointing to the same tunnel.


## 9. Test the live site
Use a phone with Wi-Fi turned off.

- [ ] `https://anglepoker.win/login` loads the login page.
- [ ] You can log in and see **Choose a table**.
- [ ] Two accounts can join a table, sit in and play a hand.
- [ ] After the hand, the **Ledger** page updates and totals 0.
- [ ] After restarting the server computer, the site comes back (Linux), or comes back once you start `start.cmd` and the tunnel (Windows).

If pages look old or broken, clear Cloudflare's cache (**Caching -> Configuration -> Purge Everything**) and refresh with Ctrl+F5.


## 10. Secure the server (Linux)
The tunnel only makes outgoing connections, so the server doesn't need port 80 or 8080 open. Keep SSH open:

    sudo apt install -y ufw
    sudo ufw default deny incoming
    sudo ufw default allow outgoing
    sudo ufw allow 22
    sudo ufw enable
    sudo ufw status

Run `sudo ufw allow 22` **before** `enable`, or you may lock yourself out. This also stops other devices on your network reaching port 8080 directly. Use SSH keys or a strong password.

On Windows, if the firewall asks whether to allow the poker app, you don't need to allow it for the tunnel to work.

### Known risks in the app
Details are in the to-do list in [CLAUDE.md](CLAUDE.md).
- **Anyone who finds the site can create an account.**
- The login and sign-up attempt limits can likely be bypassed.
- The session cookie isn't marked `Secure`. In Cloudflare, turn on **Always Use HTTPS**.
- Logging out doesn't end the session.
- The ledger file can be read without logging in.


## 11. Remote access with Tailscale (optional)
This lets you reach the server when you're away.

**Linux:**

    curl -fsSL https://tailscale.com/install.sh | sh
    sudo systemctl enable --now tailscaled
    sudo tailscale up

Open the link it prints and sign in. Then, on https://login.tailscale.com/admin/machines, open the server's **...** menu and choose **Disable key expiry**. Otherwise its login eventually expires and you lose remote access. Remove the machine from your account if it's lost or stolen.

From your own computer, with Tailscale on:

    tailscale status
    ssh YOUR_USER@SERVER_TAILSCALE_IP

Tailscale is only for managing the server. The public site uses the Cloudflare Tunnel.


## Updating the app
Do this when no one is playing. A restart logs everyone out and clears the tables.

**Never overwrite the live `users/users.json` or `static/ledger.json`.** Back them up first. Don't use `build.py` output as a whole: it includes development copies of both files.

### Linux
Run from `Poker_app`:

    git pull
    sudo systemctl stop poker
    tar -czf ~/poker-backup-$(date +%F-%H%M).tgz -C ~ poker
    (cd dev && CGO_ENABLED=0 go build -trimpath -o ~/poker/server/server .)
    tar -C dev --exclude=ledger.json -cf - static | tar -C ~/poker -xf -
    sudo systemctl start poker
    curl -I http://localhost:8080/login

If the build fails, nothing was replaced; run `sudo systemctl start poker` to bring the old version back.

### Windows
1. Press Ctrl+C in the `start.cmd` window.
2. Back up the live `users` folder and `static\ledger.json`.
3. In `Poker_app`, run `git pull` if the code comes from another computer.
4. If the app folder has `update.cmd` (the original `Poker_live` does), double-click it. Otherwise run, from `Poker_app`:

       $app = "$HOME\Desktop\projects\Poker_live"
       go -C dev build -o "$app\poker-server.exe" .
       robocopy dev\static "$app\static" /E /XF ledger.json

5. Start `start.cmd` again.

`update.cmd` expects `Poker_app` and `Poker_live` to be in the same folder.


## Backups
The two files that can't be recreated are `users/users.json` and `static/ledger.json`. Git doesn't back up the live copies. Copy them somewhere off the server regularly:

    scp YOUR_USER@SERVER_ADDRESS:~/poker/users/users.json .
    scp YOUR_USER@SERVER_ADDRESS:~/poker/static/ledger.json .


## Switching between servers
1. Have everyone leave the tables on the live server.
2. Stop both apps.
3. Copy the live server's `users.json` and `ledger.json` to the other server, after backing up the files already there.
4. Start the app and tunnel on the other server, and check that its tunnel is **Healthy**.
5. Change the DNS target to the other server's `TUNNEL_ID.cfargotunnel.com`. Make sure that tunnel has the published application.
6. Test the site, then stop the tunnel on the server you left.

To retire a server for good, run `cloudflared service uninstall` on it (with `sudo` on Linux), then delete its tunnel in Cloudflare once no DNS record points to it.


## Troubleshooting

| Problem | Likely cause and what to check |
|---|---|
| **Error 1033** | The tunnel the DNS points to isn't connected. Check that the DNS target is the ID of the tunnel running on your server, and that `cloudflared` is running. |
| **502 Bad Gateway** | The tunnel works but can't reach the app. Start the app, and check that the service URL is `http://localhost:8080`. |
| **404 from the tunnel** | The tunnel has no published application for that exact hostname. |
| **"Invalid service URL format"** | Remove spaces, and type `http://localhost:8080`. |
| **DNS record already exists** | Edit the existing record's target, or remove it and add the route again. |
| **`www` doesn't load** | Add `www` separately (step 8). |
| **Old or broken pages** | Clear Cloudflare's cache and press Ctrl+F5. |
| **App says `no users in users.json`** | Add an account (step 4). |
| **App can't open `users.json`** | You started it from the wrong folder. |
| **`address already in use` on 8080** | Another copy of the app is running. |
| **Sign-up or ledger doesn't save** | The user running the app can't write to `users/` or `static/`. |

Useful checks on Linux:

    systemctl status poker cloudflared
    journalctl -u poker -n 50
    journalctl -u cloudflared -n 50
    curl -I http://localhost:8080/login

Useful checks on Windows:

    Get-Service cloudflared
    Invoke-WebRequest http://localhost:8080/login -UseBasicParsing
    (Invoke-WebRequest http://127.0.0.1:20241/ready -UseBasicParsing).Content

The last one asks `cloudflared` whether it's connected (`readyConnections` above 0). It may use a different port, such as 20242.

Before sharing any log or screenshot, hide tokens and login links.
