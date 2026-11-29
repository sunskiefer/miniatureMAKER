# miniatureMAKER

Makes miniatures of images to display with the plugins you create for the MPC OS. Also use it to transfer them directly to its folder.

On the Force / MPC **Sounds > INSTRUMENTS** page every plugin can show a small picture (a "tile" or miniature) instead of a plain folder.
miniatureMaker (the program in this repo) turns any picture into a tile of the right size and copies it straight into the plugin's folder on your Force over SSH. Drag a picture onto a plugin, done.

Free. Licence: [PolyForm Noncommercial 1.0.0](LICENSE.md): free to use, not for sale.

## Get it

Nothing to install: no Python, no pip, no libraries. One program.

Download from the **[download](download/)** folder of this repo (click the zip, then the download button):

| You have | Download | Run |
|---|---|---|
| Windows | [`miniatureMaker-Windows.zip`](download/miniatureMaker-Windows.zip) | unzip, double-click `miniatureMaker.exe` |
| Mac (Apple chip M1/M2/M3...) | [`miniatureMaker-Mac-Linux.zip`](download/miniatureMaker-Mac-Linux.zip) | `miniatureMaker-mac-apple-silicon` |
| Mac (Intel) | [`miniatureMaker-Mac-Linux.zip`](download/miniatureMaker-Mac-Linux.zip) | `miniatureMaker-mac-intel` |
| Linux / Chromebook with Linux | [`miniatureMaker-Mac-Linux.zip`](download/miniatureMaker-Mac-Linux.zip) | `miniatureMaker-linux-amd64` (or `-arm64`) |
| Windows on ARM | [`miniatureMaker-Mac-Linux.zip`](download/miniatureMaker-Mac-Linux.zip) | `miniatureMaker-windows-arm64.exe` |

A black window opens and a page opens in your browser. It runs on **your own computer only** (address `127.0.0.1`); close the window to stop it.

You need your Force on the same network, with **SSH turned on**, and its IP address and password.

## How to use

1. **Connect.** Type the Force's IP address and its password, press **Test connection**, then **Scan for plugins**. The scan lists every plugin folder on the Force that has a `Plugin Skins` folder, each with its current tile.
2. **Drag a picture onto a plugin.** Drop any image on a plugin's card. It is cropped to fill the tile, made the right size, and copied to the right place on the Force straight away.
3. **See it.** Reopen **Sounds > INSTRUMENTS** on the Force. Tiles are read when the page is drawn, so no restart is needed.

Extras:

- **Several at once:** drop many pictures named after the plugins (`GAIAXXL.png`, `MS20XXL.jpg` ...) on the empty space. Each goes to the plugin whose name matches. Or use the **Batch** box at the bottom.
- **Adjust the crop:** click a plugin instead of dropping. Choose *Crop to fill*, *Fit whole picture (bars)* or *Stretch*, drag the picture to move it, use the slider to zoom, check the live preview (it shows how it will look in the picker), then press **Copy tile to the Force**.
- **Undo:** **Restore the original tile** puts back what was there before. The first time a tile is replaced, the old one is backed up on the Force next to it as `soundsmode.png.lcronx-orig` (or a marker file `soundsmode.png.lcronx-none` if there was no tile). Nothing else on the Force is touched.

### What it does on the Force

For each plugin it writes one file: `<plugin folder>/Plugin Skins/browser_images/soundsmode.png`. This is the file the MPC OS reads for the INSTRUMENTS tile (found and documented by [Open MPC](https://github.com/open-mpc/mpc-vst-plugins), `docs/NOTES.md`; verified there on a Key 37, MPC OS 3.9.1.2).

- **Size.** If the plugin already has a tile, miniatureMaker uses that tile's exact size, so it follows whatever your MPC OS shows. With no tile yet it uses **270 x 110**.
- **Safe copy.** The picture is sent to a temporary file, its size is checked, and only then moved into place. If anything fails, the old tile is untouched.
- **Password.** Kept in the program's memory only, sent only to the Force, never saved. Only your own computer can reach the page (a secret token in the address, localhost only).

## Troubleshooting

**Windows says "Windows protected your PC".** The program is not code-signed. Click **More info**, then **Run anyway**.

**Mac says it cannot be opened / is from an unidentified developer.** Right-click the file, choose **Open**, then **Open**. Or in Terminal: `xattr -d com.apple.quarantine miniatureMaker-mac-apple-silicon` and then `chmod +x miniatureMaker-mac-apple-silicon`.

**Linux says permission denied.** Run `chmod +x miniatureMaker-linux-amd64` first.

**The browser did not open.** Copy the address printed in the black window (it looks like `http://127.0.0.1:PORT/?t=...`) into your browser. The whole address, including the part after `?t=`, is needed.

**"Could not reach the Force".**
- Check the IP address (on the Force or in your router's list of devices) and that the Force and your computer are on the same network.
- SSH must be on, on the Force's side. If another program (for example an SSH client) can't connect either, the problem is the Force's SSH, not this tool.
- Firewalls or VPNs on your computer can block it; try turning the VPN off.

**"The Force refused the user name or password."** Check the password (typos, caps lock). The tool logs in as `root`, so the Force's SSH must accept `root` with that password. Check for typos and caps lock.

**Scan finds no plugins (or too few).**
- Only plugin folders that contain a `Plugin Skins` folder are listed. A plugin installed without a skin won't show.
- The scan searches the whole Force and can take a minute or more, especially with a big drive attached. Wait for the message at the top.
- If the login user can't read the plugin folders, it can't see them: log in as a user that can.

**The tile does not change on the Force.**
- Close and reopen **Sounds > INSTRUMENTS** (the picture is read when the page is drawn).
- Check the message at the top of the page said **Done**.
- The tile is only used for plugins. Akai's own instruments use pictures inside the firmware, which this tool cannot change.
- Other MPC OS versions and models than the one Open MPC verified (Key 37, 3.9.1.2) are not yet confirmed. If it does not show on yours, press **Restore the original tile** and open an issue with your model and OS version.

**The tile shows but tapping it does nothing.** The MPC OS only opens a plugin from its tile when the plugin has a preset file (`Presets/*.xpl` in its folder). The plugin's card shows *no preset* when there is none. miniatureMaker does not create presets: that has to come from the plugin.

**"The tile must be ... pixels".** The picture sent was not the size this plugin's tile needs. This should not happen when you drop pictures; if it does, press **Scan** again and retry.

**"Writing to the Force failed" / "Could not create the folder".** The folder may be read-only or the drive full or write-protected. Check free space on the Force and that the drive (SSD) is mounted writable.

**"The file did not arrive whole".** The connection dropped mid-copy. The old tile is untouched; try again.

**"Not connected" or "Lost the connection".** The Force or your computer went to sleep, or the network dropped. Press **Test connection** and **Scan** again.

**Restore says "no backup".** Nothing was ever replaced by miniatureMaker for that plugin, so there is nothing to put back.

**Port already in use.** Start the program from a terminal with `--port 8090` (any free number).

**Want it to stop touching things?** Close the window. Nothing is written to the Force except when you drop a picture or press **Copy tile to the Force** / **Restore**.

If something is still wrong, open an issue and include: your device (Force, MPC One, Live, X, Key), the MPC OS version, your computer (Windows/Mac/Linux), and the exact message shown at the top of the page.

## Command line options

```
miniatureMaker --no-browser     do not open the browser automatically
miniatureMaker --port 8090      use this port instead of any free one
miniatureMaker --scan-root /media   only search this folder on the Force
```

## Build from source

Needs [Go](https://go.dev/dl/) 1.21 or newer. The SSH library is included in `vendor/`, so no network is needed.

```
go build -mod=vendor -o miniatureMaker .
```

Cross-build, for example for Windows: `GOOS=windows GOARCH=amd64 go build -mod=vendor -o miniatureMaker.exe .`

## Credits

- The tile mechanism was found and documented by Open MPC.
- Uses `golang.org/x/crypto/ssh` and `golang.org/x/sys` (BSD 3-Clause, in `vendor/`), which belong to their authors under their own licence.
