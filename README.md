# Bills Must Be Paid — unofficial save editor

A local, offline Windows editor for **Bills Must Be Paid** by **Rike Games**. Edit money, upgrades, your card hand, collectible coins, rings, bracelets, gadgets, pigs and hammers. Every write requires a recovery backup and a review of the changes.

![The editor with a fictional campaign](docs/screenshots/editor-desktop.png)

## Download and start

Requires 64-bit Windows 10 or later and a current browser (Edge, Chrome or Firefox). The operating-system floor follows the [Go runtime requirements](https://go.dev/wiki/MinimumRequirements#operating-systems); native execution and in-game acceptance are not yet verified for this preview.

1. Open this repository's **Releases** page and choose **Latest**. Download `bills-editor-windows-amd64.zip` for most Intel/AMD PCs, or `bills-editor-windows-arm64.zip` for Windows on ARM.
2. Extract the ZIP into a normal folder. Run `BillsMustBePaidEditor.exe`. No installation, account, administrator rights, or development tools are needed. Keep the console window open while editing.
3. Close the game and wait for Steam Cloud to finish syncing. Select a save, make changes, then choose **Review changes**. Confirm that the game is closed and syncing has finished before saving.
4. Use **Quit editor** when finished, then start the game. Closing the browser tab alone does not stop the editor.

These preview binaries are unsigned. Windows may show an unknown-publisher warning. Obtain them from the project's release page and compare the ZIP's SHA-256 with `SHA256SUMS.txt`; do not disable antivirus protection. In PowerShell: `Get-FileHash .\bills-editor-windows-amd64.zip -Algorithm SHA256`.

The preview supports **save version 5**. Automated checks do not establish that a particular game build accepts edits. Test a small change first and keep your backups. Marketing version and save-format version are different; see [compatibility details](docs/SAVE_FORMAT.md).

## Supported editing

The following describes normal mode. The optional experimental mode is explained below.

- **Balance:** whole-dollar money, with the game's large-number and legacy representations updated together. Large balances retain their exact digits.
- **Hammers:** seven named rows with unlock switches, equipment choices and effect descriptions. Unlock in any order, or use **Unlock all**. Only one hammer can be equipped. Equip a replacement before locking your current hammer. Basic Hammer is always restored by the game; unknown IDs are preserved.
- **Upgrades:** all 211 configured nodes as on/off controls, ordered with prerequisites first. **Complete prerequisites** follows a path back to its base; **Complete branch** also enables its descendants and their required parents. Turning a node off also turns off dependent nodes. **All** enables 199 regular upgrades plus 12 King upgrades if your proposed hand contains a King Piggy card. **None** turns off all 211. These actions stage changes for review and include filtered-out nodes.
- **Cards:** add or subtract levels in your hand. Each card has a verified limit of 1–3; no separate hand-size cap is enforced by this build. Any of the three King Piggy cards opens the King upgrades. Remove those upgrades before removing your last King card. Of 67 card types, 63 are editable; Grace Period, Greedy, Bill Rush and Loot Pressure remain read-only because they also change active bills. Finish a pending card choice in the game before editing your hand.
- **Coins:** ten named collectible coins with unlock switches. Historical drop and run counters are preserved.
- **Rings & bracelets:** 22 prestige-shop items with **Not owned**, **Owned · unequipped** and **Equipped** choices. No equipment-slot cap is imposed by this shop. Equipping grants ownership; removing ownership also unequips. Early-payment meter changes appear in the review.
- **Gadgets:** six named ownership switches, available after discovering the gadget shop in the game. Adding Moai sets its first-run guarantee; removing it clears that flag. Item edits do not charge or refund currency.
- **Pigs:** 15 pig types with game-level sliders up to **10**, in verified unlock order, plus Gambolito and Trophy unlock switches. Setting an optional pig to **0** locks it and later pigs; unlocking a later pig also unlocks the earlier ones. **All** unlocks the sequence and keeps saved XP; **None** locks optional pigs while preserving XP and lifetime history. The **All pigs level** slider stages a shared level for every levelled pig. Paid-bill gates apply to new unlocks.
- **Progress:** available cycle, prestige-point, run and lifetime-smash values are shown for context, without changing progression.

Each card, upgrade, coin, shop item, hammer and pig has a short effect description, including known drawbacks. These are summaries of the verified configuration, not a prediction of your fully combined stats. Search by name, ID or effect. Technical details are hidden until requested. Reset a single field, **Undo last action**, discard all changes, filter to owned/unlocked or changed fields, or review the before/after values. An existing unusual value is preserved during unrelated edits; selecting an allowed value explicitly replaces it.

A pig can be unlocked at game level 0. The editor labels that state **Unlocked · base level (0)** and offers **Unlock at base** for locked pigs. The slider uses 0 to lock optional pigs and 1–10 for their game levels. Normalito cannot be locked: its 0 means base level. Choosing a different positive level sets its minimum XP; unchanged levels retain exact XP. Gambolito and Trophy have no XP levels. The trophy switch does not grant achievements or play finale events.

**Live dangerously** at the top disables known gameplay prerequisite checks for this tab: skill paths and King-card requirements, card dependencies and pending choices, pig order/bill gates, gadget discovery, and item ownership/equipment safeguards. It also exposes the four bill-changing cards. It does **not** recalculate active bills, pending card offers or early-payment meters. Invalid combinations may be ignored by the game, break progression, or prevent loading. Turning it off revalidates the draft under normal rules; reloading the page turns it off. Review clearly marks experimental saves. Types, known IDs, verified bounds, file compatibility, authentication, backups, conflict detection and the close-game confirmation remain mandatory.

![Pig unlocks and levels](docs/screenshots/pigs.png)

![Hammer ownership and differences](docs/screenshots/hammers.png)

![Upgrade paths](docs/screenshots/upgrades.png)

![Card hand and King requirements](docs/screenshots/cards.png)

![Rings and bracelets](docs/screenshots/shop.png)

![Review before saving](docs/screenshots/review.png)

## Finding saves

The editor discovers this verified Windows folder using the Windows LocalLow known-folder location:

```text
%USERPROFILE%\AppData\LocalLow\Rike Games\Bills Must Be Paid\FullGame
```

It checks the selected folder and its immediate 17-digit Steam account subfolders. Slot 1 is `save.json`, slot 2 is `save2.json`, and slot 3 is `save3.json`. Accounts and file modification times appear in the sidebar, newest first. Legacy saves directly in `FullGame` are also shown. Account IDs are identifiers, not Steam display names.

Use **Choose folder…** or **Paste a folder path** for a relocated copy. Select `FullGame` or one account's folder. The editor does not search elsewhere after you choose a folder. There is no recursive scan of your drive and no Steam login.

## Backup and recovery

Before writing, the editor checks the primary save and its `.bak`, `.tmp` and `.heal` companions for changes since loading. It stores and verifies a complete snapshot outside the save directory, then replaces the primary file. A normal edit leaves the game's `.bak` untouched. Pending `.tmp` or `.heal` files block editing: let the game finish its recovery, close it, wait for sync, and reload.

Permanent editor backups are under:

```text
%LOCALAPPDATA%\BillsMustBePaidEditor\Backups
```

Keep this location outside cloud-sync services. In **Backups**, preview the changed values and files, then restore. A new safety backup of the current state is required first. Corrupt or mismatched backups cannot be restored. A damaged primary can be recovered from a verified backup for that same file; unsupported future formats and pending game recovery files block restore.

Backups are grouped by the selected folder. Reopen the same folder used when the backup was made. Backups are never automatically deleted. Each JSON backup stores file bytes as base64 with their pairing and SHA-256 fingerprint. Copy the entire backup directory when archiving it. Integrity checks detect damage, not malicious rewriting by someone with access to your computer.

Replacement of one file uses the operating system's replacement operation. Restoring several files is sequential, with rollback on reported errors; it is **not** one atomic filesystem transaction. If power is lost during restore, keep the game closed and recover the entire file family from one backup. A stale lock error identifies the lock file: close all editor instances before removing that lock and retrying. Never mix files from different backups.

## Options

```text
BillsMustBePaidEditor.exe --version
BillsMustBePaidEditor.exe --folder "C:\My saves\Bills Must Be Paid"
BillsMustBePaidEditor.exe --no-browser
BillsMustBePaidEditor.exe --port 49160
BillsMustBePaidEditor.exe --demo
```

`--folder` locks discovery to that folder and its immediate account subfolders for the session. `--port` is optional; the default chooses an available port. `--no-browser` prints a local launch-shortcut path: open that HTML file to connect securely. The plain printed HTTP address alone does not authorize a fresh browser session. The shortcut expires when the editor quits. `--demo` creates fictional campaigns and temporary backups, all removed on clean exit; it cannot be combined with `--folder`.

## Privacy and security

The executable contains the whole interface. It listens only on `127.0.0.1`, with a random launch secret exchanged for an HttpOnly session cookie. The fragment containing that secret is removed immediately from the current history entry. Requests require the exact local Host and Origin. There are no analytics, remote fonts, advertisements, update checks, CDNs or automatic internet requests. Game and developer links connect only when clicked.

Your saves, backups and account information stay on your computer. The editor does not include game code, artwork or player saves. Screenshots and the demo use fictional data. Do not share launch shortcuts or backups publicly.

## Troubleshooting

- **No saves:** run and save the game once, close it, then choose the `FullGame` folder or its account subfolder. The three game slots may not all exist yet.
- **Read-only:** the file has an unsupported format, missing required data, an unknown slot filename, or an incomplete/corrupt save family. The message explains the detected condition. Do not rename or remove game recovery files blindly.
- **Files changed:** Steam, the game or another tool changed a tracked file. Reload and review again; the editor will not overwrite the conflict.
- **Backup failed:** check free space and permissions in the displayed backup location. No save is written without a verified backup.
- **Browser did not open / not connected:** use the launch-shortcut path printed in the editor console. Do not use a shortcut from an earlier session.
- **Pig controls unavailable:** the paired ID/XP or unlock/run-counter arrays are missing, duplicated, or malformed. Load and save in the game first. New unlocks may also require more paid bills in the current cycle; the row shows that requirement.
- **Upgrade unavailable:** use **Complete prerequisites**. King upgrades also need a King Piggy card; **Manage King cards** opens your hand. Unrecognized skill IDs prevent removals because their dependencies are unknown.
- **Card or ring read-only:** finish a pending card choice, or load and save in the game to populate missing structures. Four bill-changing cards remain protected in normal mode. Early-payment rings require recognizable meter, hand and equipment data; the displayed explanation identifies what is missing.
- **Changes disappear in the game:** close the game, let cloud synchronization finish, and compare the selected account/slot. Avoid concurrent edits on other devices. The editor does not override Steam Cloud or change timestamps to force an upload.

## Credits and license

[Bills Must Be Paid](https://store.steampowered.com/app/4421010/Bills_Must_Be_Paid/) is developed and published by [Rike Games](https://store.steampowered.com/developer/RikeGames). Please support the original game. This project is unofficial and is not affiliated with or endorsed by Rike Games or Valve.

Original editor code and original interface artwork are available under the [MIT license](LICENSE). Game names and trademarks belong to their respective owners.
