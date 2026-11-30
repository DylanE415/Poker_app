# Poker app

## Folders
- `dev/` - Go server source, tests, and the web files in `dev/static/`
  - `login/`, `signup/`, `play/`, `ledger/` - one folder per page, each with its own `.html`, `.css` and `.js`
  - `card_svgs/`, `chips/`, `sounds/`, `favicon.png`, `ledger.json` - shared files and data
- `users/` - `users.json` plus a small tool that hashes passwords
- `build/` - output of `build.py`. Don't edit it or run `go run` in it; it has no Go source for the server, and it is deleted on every build


## Run locally
From the project root:

    cd dev
    go run .

Then go to http://localhost:8080/login. Stop the server with Ctrl+C.

### Race detection (optional)

    go run -race .

`-race` needs a C compiler. Without one on Windows you get `-race requires cgo`. To set it up:
1. Install MSYS2: `winget install MSYS2.MSYS2`
2. In the **MSYS2 UCRT64** terminal: `pacman -S mingw-w64-ucrt-x86_64-gcc`
3. Add `C:\msys64\ucrt64\bin` to your Windows PATH
4. Open a new terminal (restart VS Code if you use its terminal) and check `gcc --version`

If `go env CGO_ENABLED` still shows `0`, run `$env:CGO_ENABLED=1` in that PowerShell window.


## Tests
    cd dev
    go test -v .

Run one test by name:

    go test -v -run TestCompare_TwoPlayers_KickersAndEdges .


## Register a new user
Players can sign up themselves at `/signup` (the login page links to it). **Anyone who can reach the site can create an account.** Usernames are 3-16 letters, numbers, `_` or `-`. Each IP address gets 3 attempts, then waits 2 minutes.

To add a user by hand instead:

    cd users
    go run .

Type a password and press Enter. Blank passwords are rejected, both here and at login. Copy the hash into a new entry in `users/users.json`. Each entry needs a unique `id` and `username`, plus `password_hash`.

Restart the server to load the new user.


**To set up a new server or put the site online, see [DEPLOY.md](DEPLOY.md).**

## Build for the Raspberry Pi
From the project root:

    python build.py

This deletes and recreates `build/`, with a Linux **arm64** server binary:

    build/
      server/server   # linux arm64 binary (won't run on Windows)
      static/         # copied from dev/static
      users/          # copied from users

Copy those three folders to the Pi. Then, on the Pi, from the folder that contains them:

    chmod +x server/server
    ./server/server

Start it from that folder, not from inside `server/`, because it looks for `static/` relative to where you start it. It listens on port 8080.

**Warning:** the server saves the ledger to `static/ledger.json`. A new build contains your local copy from `dev/static/ledger.json`, so back up the Pi's file before copying over it. **Don't copy `users/` over an existing install:** sign-ups are saved to the Pi's `users/users.json`, and replacing it deletes those accounts.

Public access goes through Cloudflare.


## Pi firewall and fail2ban
    sudo apt install fail2ban
    sudo apt install ufw      # uncomplicated firewall
    sudo ufw allow 22         # ssh
    sudo ufw allow 80         # app traffic
    sudo ufw enable

- The app listens on 8080, not 80. Which ports need to be open depends on how Cloudflare connects to the Pi.
- Installing fail2ban doesn't by itself block people guessing app passwords. That needs a filter that reads the app's login failures. The app has its own lockout: 5 failures locks that IP address for 2 minutes.


## Important notes
- card ranks are 2-14
- suits are "H", "C", "S", "D"


## Credits for card graphics
Vector Playing Cards 3.2
https://totalnonsense.com/open-source-vector-playing-cards/
Copyright 2011,2021 – Chris Aguilar – conjurenation@gmail.com
Licensed under: LGPL 3.0 - https://www.gnu.org/licenses/lgpl-3.0.html
