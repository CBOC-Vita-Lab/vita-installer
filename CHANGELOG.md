# What's New

## Version 2.4 — December 28, 2026

**Your game doesn't have to be on the list.** Drop a Vita homebrew app, release ZIP or folder into the installer. Or paste a GitHub link, even just `owner/repo`.

- **Choose the right build.** If a developer publishes several VPKs or release ZIPs, pick the one you want by filename and size. Recent GitHub projects stay on this computer for next time.
- **Add game data separately.** Open a standalone VPK and select **Add folder**. Check the file count, size and destination under `ux0:data/` before installing. Change the folder name to match the port's instructions if needed.
- **Keep your saves.** Manually attached data and data bundled without an install recipe only fill in missing files. Existing files stay put. If a ZIP contains several apps, ambiguous data isn't copied to all of them.
- **Queue more games.** Browse the catalog and recent projects without removing the game you just added.

**Missing a game or an update?** If GitHub temporarily limits release searches, the installer now checks CBOC's public release downloads and verifies them against the published checksums.

For other projects, direct VPK and ZIP links still work when repository search is unavailable.

Coming from 2.2 or earlier? This includes 2.3's smaller downloads, direct disc transfers and new game support. If your old installer can't find the update, download the file for your computer below.

## Version 2.3 — December 28, 2026

**Smaller downloads and fewer repeat transfers.** When a supported release includes a verified app and matching setup file, **Get** can skip the full source ZIP. The installer checks cached downloads before using them again.

- **Melee HD:** A standard USA 1.02 ISO can go straight to the Vita. The installer also recognizes an existing full-size ISO in the current and older Melee folders.
- **GameCube:** New game setups accept a disc image or extracted folder, check the game ID, and only send the game files the port expects. Compatible compressed images stay compressed.
- **Xbox 360 Arcade:** Choose a supported base package or original extracted folder. The installer checks the layout before copying. The Vita handles first-time setup.
- **Infected:** The standalone VPK now gets the same USA 1.02 disc check as the desktop builder.
- **More reliable updates:** Switching Vitas clears old file checks. Queued installs keep the files you selected, and downloads, installs and shader setup no longer start over one another.

New catalog entries appear as their public releases become available. Restart the installer to refresh the list. You don't need to uninstall any games.

## Version 2.2 — December 28, 2026

**Only seeing the shader compiler for Super Mario Galaxy?** Update the installer and open the game again. You can now choose your Wii disc and optional HD textures even when the release only has a VPK, as happened with Galaxy 3.2.3.

- **Disc selection:** Standalone Melee HD and Mario Strikers Charged VPKs get their game file controls too. When a game is already on your Vita, you can choose a disc image or an extracted folder instead of just a folder.
- **VitAdhoc:** Add NES, WonderSwan and Sega cartridge games alongside Game Boy and SNES games.
- **Infected:** Choose **Get** for the desktop build from your own US 1.02 PSP ISO. The installer asks before running the builder.
- **Wi-Fi:** If the Vita refuses an extra connection, the installer finishes the remaining files on a working connection. If VitaShell doesn't confirm an install, check LiveArea before retrying. The installer no longer sends the install command over and over.
- **Folder drops:** Interrupted or rejected folder uploads no longer leave partial copies behind on your computer.

Already running the installer? Click **Update now** when it appears, or download the file for your computer below. No need to uninstall your games.

## Version 2.1 — November 7, 2026

Your games' artwork stays up to date, on its own.

- **Artwork refreshes by itself.** When your Vita connects, the installer checks each game it put there and brings its home screen bubble and LiveArea pictures up to date from the game's own screenshots, and, for Super Mario Galaxy, the title picture the game saves the first time you play it. You don't have to install the game again. Restart your Vita (or use Refresh LiveArea in VitaShell) to see the new pictures.
- **Quick and careful.** Nothing is sent when nothing has changed. Only the picture files are written; your games, saves and settings are never touched. The pictures they replace are kept once, in `ux0:data/cboc-installer/art-backup/`.
- **Your choice comes first.** A game whose artwork you chose in the installer is left as you set it, and so is any bubble you changed yourself on the Vita (in VitaShell or with another tool). Only pictures the installer put there are ever replaced automatically.
- **Ready for the newest games.** Super Mario Galaxy 2.1 and VitAdhoc 1.3, with its new SNES games slot, install as they should.
- **You're in control.** Turn **Refresh artwork automatically** off, or press **Refresh artwork** to do it now, in the window you use to connect your Vita. It only works over Wi-Fi.

## Version 2.0.1 — November 6, 2026

A little steadier.

- **Choosing files while your Vita is being checked is now safe.** The installer re-checks your Vita in the background, and if you picked a disc or file at that exact moment, a game's status could briefly show the wrong thing. That can't happen any more.

## Version 2.0 — November 6, 2026

Games built from your own disc, a smarter shader compiler check, artwork from your Vita, and Bowser fixed.

**New: games built from your own disc**

- **Games built from your own disc.** Some games can't be shared ready-made, so the installer now builds them on your computer. Choose your own disc, press **Install**, and it builds the game for your Vita and installs it. No terminal, no tools to set up. The first build takes about 10 minutes (the game says how long before you start) and needs about 1 GB of free disk space.
- **Your disc is checked right away.** The moment you choose it, the game says whether it is the right version, a damaged copy, or a CSO or PBP file (those aren't supported). Nothing is downloaded and nothing is built until the disc is right.
- **Prepare your Vita.** If your Vita is missing the shader compiler, one click installs ShaRKBR33D, a free Vita app that gets it for you. Open it once on your Vita, then press **Check again**. You can still choose the file yourself, or a ZIP or folder that has it. Infected doesn't need it: without it, a few rarely used effects are skipped.
- **Tells you early.** If a game can't be built on your computer (Windows 32-bit or ARM, Linux ARM, a Mac older than macOS 14), the game says so before anything is downloaded, and you can choose an `.vpk` built on another computer instead.
- **Already built it?** Choose a built `.vpk` to skip the build.
- **You decide first.** The installer asks you to **Allow** it, and says what it will do. Nothing from your disc is uploaded; everything stays on your computer and your Vita.
- **Downloaded only when needed.** The build tools are fetched when you start the build, checked for damage, and kept for next time. Just looking at a game downloads nothing big.
- **Only built once.** If an install is interrupted, or you install again, the finished game is reused. You can press **Stop** during a build.
- **Clear messages.** A wrong disc version or too little free space shows a plain explanation on the game.
- **Artwork** for a built game can be chosen once it has been built for the first time.

**Better: the shader compiler**

- **Found where games look.** The installer now checks both `ur0:data/` and `ur0:data/external/`, the two places games load the shader compiler from, so a Vita that has it in `external/` is no longer told it's missing.
- **Damaged copies are spotted.** An empty or cut-short `libshacccg.suprx` used to count as "there", and the game then said it was missing. The installer now calls it damaged and offers to get it again.

**New: artwork from your Vita**

- A new **Your Vita** tab in Artwork offers the screenshots you took in that game (PS + Start) and, for Super Mario Galaxy 1.2, the title screen the game saves of itself on its first start. Pick one for the bubble or the background. Needs Wi-Fi.

**Fixes**

- **Bowser moves the way he should in Super Mario Galaxy.** Eight of the game's longest animations, including Bowser's three battle intros, were converted with part of their data the wrong way round, so his model twisted and spun while he talked. Already installed? Install Galaxy again and only the four corrected files are sent. Checked on a real disc: all 2,365 converted files match.
- **A full memory card is explained.** When the Vita stops taking files because its card is full (or it fell asleep), the game now says so in plain words instead of showing an FTP code.

For port authors: releases can build their app on the player's computer, check the disc's version with `check`, and say which macOS the build tools need. VitAdhoc releases can ask for SNES games with the new `snes-roms` kind. See [Release format](docs/release-format.md).

## Version 1.7 — October 25, 2026

Works with more Vita setups.

- **Fixes installs that stopped right after creating a folder.** Some Vita FTP setups (seen with an sd2vita and a Vita 1001 on firmware 3.60) answer "folder created" in their own way, and the installer mistook that for a failure. Any success reply is now accepted when creating, removing or renaming files and folders.

## Version 1.6 — October 24, 2026

Clearer when something goes wrong.

- **Errors stay on screen.** If an install stopped part-way, the reason used to disappear a moment later. It now stays on the game until you press Install again, so you can see (and tell us) exactly what happened.

## Version 1.5 — October 23, 2026

HD textures for Strikers and Galaxy.

- **Strikers and Galaxy HD packs.** Both games get an optional **HD textures** slot. Choose your `hdtex.pack` and it goes where the game looks for it.
- **Any shape works.** Choose the pack itself, a ZIP with it inside, the folder it's in, or the first of its split pieces (`.part00`, `.001`). It's unpacked or joined for you. Infected's HD packs work the same way.
- **Known by what's inside.** A renamed pack is still found, and a pack in a format the game can't read is turned away before it reaches your Vita.
- File slots now have a **Folder** button too.

## Version 1.4 — October 23, 2026

Your games, your artwork.

**New: Artwork**

- **Choose the look of every game.** Each game has an **Artwork** button for its home-screen bubble, LiveArea background and logo.
- **See it first.** A live preview shows exactly how the bubble and LiveArea will look on your Vita before you install.
- **Your own pictures.** Drop in a PNG or JPEG, or choose one. It's cropped and converted for the Vita automatically.
- **libretro-thumbnails.** Search box art, title screens and screenshots with no account. The installer guesses the system from the game.
- **SteamGridDB.** Icons, wide backgrounds and logos from its community, with your own free API key (kept on your computer).
- **Kept for updates.** Your choice is remembered and put back every time the game is updated.

**Under the hood**

- Pictures are written as 8-bit indexed PNGs at the Vita's exact sizes: 128×128 bubble, 840×500 background, 280×158 start image, and pic0 when the game has one. Only pictures the game already has are replaced.
- A game with new artwork counts as a new build, so it's installed again even if nothing else changed.

## Version 1.3 — October 23, 2026

Smarter about files.

**Easier**

- **Any file name works.** Apps and release files are recognised by what's inside them, so a renamed download installs just the same.
- **Always the right download.** On GitHub it picks the complete release, or the app plus its release file, matched by checksum. It skips source-code ZIPs.
- **Checked on arrival.** Every download from GitHub is checked against GitHub's own checksum, so a damaged file is caught before it reaches your Vita.

**Your games**

- **VitAdhoc:** the optional games slot now only offers the file types VitAdhoc reads (.gba, .gb, .gbc).

**Under the hood**

- **Self-update** finds this computer's download even if its name changes, and can check it with GitHub's checksum when a release has no checksum list.
- **A damaged app** next to its release file is never installed on its own.

## Version 1.2 — October 23, 2026

The installer now keeps itself up to date.

**Easier**

- New versions download in the background and are checked against the release's checksums before anything changes.
- Click **Update now** to switch straight away, or just open the installer next time: it's already on the new version.
- The page you have open reconnects to the new version by itself.
- If an update can't be installed on your computer, it says why and offers the download instead.

**Under the hood**

- The new version must start and report the right version number before it replaces the old one.
- Windows downloads now carry the right version number in their file details.

## Version 1.1 — October 23, 2026

The everything-better update. The installer has been rebuilt from the ground up.

**Works on more computers**

- Intel and Apple Silicon Macs back to macOS 10.13, Windows 7 to 11 (64-bit, 32-bit and ARM) and Linux. The old version only ran on Apple Silicon Macs.
- About 7 MB instead of 150 MB, with nothing else to install.

**Faster and easier**

- Finds your Vita by itself over Wi-Fi, USB or a memory card reader.
- Sends several files at once, skips what's already there, and picks up by itself after a Wi-Fi drop.
- Installs over Wi-Fi with nothing to press on the Vita, and launches the game with Vita Companion.
- CBOC games are one click on the start screen, and any GitHub link works too.

**Your games**

- Wii, GameCube and PSP games as disc images or extracted folders, checked and copied to the right place.
- Super Mario Galaxy: your disc is converted for the Vita on your computer, every file is checked, and the movies come out about half the size.
- Infected: optional slots for your own HD texture packs.
- Smart updates: shows **Update** when a new version is out, sends only what changed, and never touches your saves.

**Under the hood**

- A record of each install on the Vita, so updates catch every changed file.
- Release ZIPs with simple file names are preferred over a bare VPK.
- Release authors can describe extra steps in a `vita-install.json` file ([release format](docs/release-format.md)).

## Earlier versions

- **1.0.0 to 1.0.5** (October 23, 2026): the first releases of the rebuilt installer, which added everything above step by step.
- **0.1.x**: the original Apple Silicon preview.
