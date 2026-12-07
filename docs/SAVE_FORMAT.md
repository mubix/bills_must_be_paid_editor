# Save format and compatibility

## Supported game and evidence

**Bills Must Be Paid**, Steam App ID **4421010**, developer/publisher **Rike Games**. The editor targets **SaveManager save version 5**, as established by the game's save definitions and loading/writing logic, and the active configuration in a Unity **6000.3.22f1** build. Configuration-derived identifiers and limits below are interoperability facts; no game code or assets are distributed.

This document describes editor **0.3.0-preview**. The editor version, serialized save version and game's marketing version are separate identifiers.

The [official Steam page](https://store.steampowered.com/app/4421010/Bills_Must_Be_Paid/) establishes identity and single-player support. [SteamDB cloud configuration](https://steamdb.info/app/4421010/ufs/) independently records the LocalLow folder and account-subfolder save patterns. [SteamDB patch history](https://steamdb.info/app/4421010/patchnotes/) provides public version history; it does not prove the marketing version of an installed copy. This editor does not infer compatibility from a storefront version number. The exact current installed marketing version is unverified.

Automated synthetic-file tests cover the documented transformations. They are not proof of in-game acceptance. Native Windows CI is provided, but a cross-compiled executable alone is not a native Windows test. Future game updates, mods and incomplete saves can require additional compatibility work.

## Location, slots and file family

The game's Windows persistent-data location is:

```text
%USERPROFILE%\AppData\LocalLow\Rike Games\Bills Must Be Paid\FullGame
```

The active account may have a 17-digit Steam ID subdirectory. Three slots are defined: `save.json`, `save2.json`, `save3.json`. Legacy files can be directly under `FullGame`. Discovery uses the Windows LocalLow known-folder API with the usual user-profile fallback, not a guessed Steam-library location. No Steam registry or installation scan is needed for this verified location.

| File | Role | Editor behavior |
| --- | --- | --- |
| `save*.json` | One campaign slot | Only the three known names can be edited |
| `<slot>.bak` | Game fallback copy | Fingerprinted, backed up, preserved on normal edits; included in restore |
| `<slot>.tmp`, `<slot>.heal` | Pending save/recovery stages | Presence blocks editing and restore |
| `.legacy-adopted` | Legacy adoption marker | Untouched |
| `steam_autocloud.vdf` | Steam Auto-Cloud metadata | Untouched |

There is no verified separate world file in this save family. All unlisted siblings are left untouched. There is no verified immutable campaign identifier: folder/filename pairing cannot establish that a `.bak` copied by hand belongs to the same playthrough. The game is single-player; multiplayer shared inventories, per-player capacity and co-op formulas do not apply to this supported structure.

The loader prefers a valid primary. Recovery logic can inspect `.tmp`, `.heal` and `.bak` when the primary is invalid, with timestamps involved in choosing recovery candidates. It does not require an editor to advance the valid primary's timestamp. The editor preserves `/timestamp` exactly. Steam synchronization is external: this tool cannot prove that sync finished and therefore requires the player's explicit confirmation before every write or restore.

## Serialization and preservation

The primary is plain **UTF-8 JSON**, produced by Unity JSON serialization. Version is the numeric integer `5`; timestamp is an RFC 3339-compatible string. No compression, encryption, wrapper checksum or separate save signature was found in the supported loading/writing path. Editor backup SHA-256 fingerprints are unrelated to the game's format.

The parser tracks scalar token positions and splices approved changes. Untouched regions remain byte-identical, including whitespace, field order, unknown objects, optional/mod data, large integers and floating-point spellings such as `1.230000e-7`. Editing membership or paired values can rebuild an affected array: its delimiters and whitespace may change, but retained entries keep their order and untouched value tokens. New entries are appended; removing a known entry removes only that entry and any explicitly paired value. The editor rejects invalid UTF-8, malformed JSON and duplicate object keys. It never runs a whole-save float64 decode/re-encode. Existing out-of-range values are preserved during unrelated edits; explicitly setting an allowed value replaces them.

Required structures are `skillTreeNodes` (array), and `shopData`, `billData`, `loanSaveData`, `streetSmartData`, `collectionData`, `piggyUnlockData`, `piggyLevelData`, `ftueSaveData`, `prestigeData`, `prestigeShopData` (objects). Missing parent structures are not fabricated. An editor resource limit of 8 MiB per family file and nesting depth 64 is a safety measure, not a game limit.

## Confirmed writable mappings

These rules describe normal mode. The table summarizes the [experimental-mode exceptions](#experimental-gameplay-prerequisites); neither mode bypasses file safety checks.

| Setting | Normal mode | Live dangerously |
| --- | --- | --- |
| Upgrades | Prerequisites and King-card requirement enforced; switching off cascades to dependents that lose support | Individual switches bypass prerequisites and do not cascade; All includes all 211 nodes |
| Cards | 63 editable types; four bill-changing types protected; pending choices and card dependencies checked | All 67 known types editable when the saved hand is structurally valid; existing bills and offers are not reconciled |
| Hammers | Unlock in any order; one owned hammer equipped; Basic Hammer cannot be locked | Unowned equipment and removal of Basic ownership allowed; the game can restore/fall back to Basic Hammer |
| Rings and bracelets | Three selectable ownership/equipment states; early-payment meter transitions handled | Fourth state permits equipped without ownership; early-payment meter checks and updates skipped |
| Gadgets | Ownership editable after shop discovery | Discovery requirement bypassed; Moai's saved first-run flag is still required and updated |
| Pigs | New unlocks require earlier entries and paid-bill gates; single-pig controls complete earlier unlocks or lock later entries | Order and bill gates bypassed; individual locks do not cascade |
| Bounds and recovery | Known IDs, valid types, verified edit limits, conflict checks, backups and confirmation required | Same requirements |

### Money

| Field | Serialized type | Meaning / rule |
| --- | --- | --- |
| `moneyBig` | JSON string of integer digits | Preferred arbitrary-precision money value |
| `money` | Signed 64-bit JSON integer | Legacy paired representation |

The game attempts to parse `moneyBig` as an invariant integer and falls back to `money` when parsing fails. On save it writes both representations, saturating positive `money` at **9223372036854775807**. The editor exposes one whole-dollar control and updates both together. Direct independent edits of `money` are rejected. It requires the existing pair and accepts nonnegative integers of up to **126 decimal digits**, an editor limit, not a discovered game maximum. No floating-point conversion is used. Other currencies, prestige points, loan and bill balances remain untouched because of their coupled progression rules.

### Hammer ownership and equipment

`shopData.unlockedHammers` is an integer-ID array and `equippedHammerId` is one integer. `ShopManager.TryPurchaseHammer` checks ownership and cost, then adds the purchased ID and equips it; there is no purchase-order prerequisite in the full-game configuration. `TryEquipHammer` requires an owned, nonzero hammer and changes the equipped ID without resetting upgrades. The loader always adds the configured default (Basic Hammer), and falls back to it when an equipped selection is empty or unowned.

The editor exposes separate unlock and single-equipment controls. Unlocking alone retains the equipped hammer and does not simulate a currency purchase. In the normal UI, unlock a hammer before selecting its Equip control. The backend can also grant ownership and equip it together in one compound request. Removing an equipped hammer requires choosing its replacement in the same draft. Unlock all keeps the equipped selection. Normal mode protects Basic Hammer from being locked. Unknown ownership IDs and optional data retain their exact tokens. Duplicate or malformed ownership arrays block edits through the hammer controls. Requests for more than one equipped hammer, or mixed virtual hammer edits and direct equipped-ID edits, are rejected atomically.

| ID | Name | Configured equipment differences |
| --- | --- | --- |
| 1 | Basic Hammer | No equipment stat bonuses; default ownership |
| 2 | Toy Hammer | +2 damage, faster attacks, wider hit radius |
| 3 | Cross Peen Hammer | +20 damage, faster attacks, reduced stamina drain |
| 4 | Ultra Crit | +4 damage, more critical chance/damage, faster attacks, smaller hit radius |
| 5 | Heavy Hammer | +44 damage, increased stamina drain |
| 6 | Golden Hammer | +150 damage, more critical chance/damage |
| 7 | Spiked Hammer | +89 damage, more critical damage, increased stamina drain |

These are individual equipment modifiers, not final combined combat stats. Zero is the empty equipped enum value, permitted only through experimental editing; the game's loader falls back to Basic Hammer. Experimental mode can write unowned equipment or remove Basic Hammer ownership, but the loader may undo those choices. Unknown equipped IDs remain visible as read-only context until explicitly replaced.

### Skill upgrades and King cards

`skillTreeNodes` is an array of objects with string `id` and numeric integer `level`. Runtime restoration defaults missing known nodes to level 0 and constrains loaded levels to the configured range. The game's writer includes purchased nodes. This confirms that the editor may append a missing, known node at level 1 inside an already-existing array. Existing entries retain extra fields; lowering an existing entry to 0 does not remove its object.

The active tree contains **211 nodes**, all configured with maximum level **1**. The exact type enum is **0: Upgrade**, **1: Unlock**, **2: Passive**. The 12 Unlock nodes activate effects; the 19 Passive nodes activate passive behavior. None of these 211 configurations has a piggy-type reference. Their effects are restored from node levels, so all 211 nodes are supported.

Group **1** is the 12-node King / limit-break group. `SkillTreeManager.IsLimitBreakUnlocked` requires any positive level of `street_smart_king_piggy_damage`, `street_smart_king_piggy_speed` or `street_smart_king_piggy_stamina` in the card hand. Despite its ID, the third card's configured display name is **King Piggy Crit**. All-of requirements must all be met; an any-of group requires at least one member. Card and skill changes are validated together regardless of request order. The last King card cannot be removed while King upgrades remain on; replacing one King card with another is allowed in one review.

The UI orders prerequisites before dependents, then shows the King group. Complete prerequisites enables a node and its ancestors. Complete branch also enables reachable descendants and their required ancestors. An already-satisfied OR alternative is retained; otherwise the first supported alternative by ID is selected. In normal mode, turning a node off cascades to dependents that lose prerequisite support. All enables 199 regular nodes and includes the 12 King nodes when a proposed King card is present; it does not automatically remove King nodes already present in an inconsistent save. In experimental mode, All includes all 211 and individual switches do not cascade. None disables all 211 in either mode; a separate action disables just the King group. Explicit complete-path actions include their prerequisites in both modes. All actions are drafts until reviewed and saved.

Existing invalid progression is preserved during unrelated edits. An unrecognized skill ID blocks removal because its dependencies cannot be checked. No purchase costs, refund totals, tutorial history or achievements are synthesized. Requirements below refer to node IDs at level 1; King rows additionally require any King card.

| Node ID | Name | Maximum | Group | Prerequisites |
| --- | --- | --- | --- | --- |
| `frenzy_speed_per_stamina_used` | Speed from Stamina | 1 | Regular | endurance_reserves_1 |
| `loot_per_destroy` | Loot per Destroy | 1 | Regular | loot_damage |
| `bridge_lucky_strike` | Lucky Strike | 1 | Regular | smash_critical_damage_5 |
| `bridge_attack_speed_drain_reduction` | Efficient Swings | 1 | Regular | frenzy_rapid_2 |
| `ignite_chance_1` | Ignite Chance | 1 | Regular | burn_unlock |
| `ignite_chance_2` | Ignite Chance | 1 | Regular | ignite_chance_1 |
| `burn_damage_1` | Fire Damage | 1 | Regular | burn_duration_1 |
| `burn_damage_2` | Fire Damage | 1 | Regular | burn_damage_1 |
| `burn_duration_1` | Fire Duration | 1 | Regular | ignite_chance_1 |
| `burn_spread` | Burning Chain | 1 | Regular | ignite_chance_2, burn_duration_2, burn_damage_2 |
| `burn_unlock` | Ignite | 1 | Regular | frenzy_speed_3 |
| `collateral_damage` | Collateral Damage | 1 | Regular | smash_hit_radius |
| `crowd_pleaser_1` | More Crowd Damage | 1 | Regular | crowd_pleaser |
| `crowd_pleaser` | Crowd Damage | 1 | Regular | damage_per_destroy |
| `crushing_force_1` | Shockwave Damage | 1 | Regular | smash_impact_wave_damage |
| `crushing_force_2` | Shockwave Damage | 1 | Regular | crushing_force_1 |
| `endurance_low_stamina_damage` | Low Stamina Damage | 1 | Regular | bridge_low_stamina_loot |
| `endurance_cost_1` | Grip Strength | 1 | Regular | endurance_stamina_2 |
| `endurance_cost_2` | Mega Grip | 1 | Regular | endurance_cost_1 |
| `endurance_second_wind_stamina` | Second Wind Boost | 1 | Regular | endurance_second_wind |
| `endurance_stamina_recovery_on_destroy` | Restore Chance | 1 | Regular | endurance_siphon_2 |
| `endurance_reserves_1` | More Stamina | 1 | Regular | endurance_stamina_3 |
| `endurance_reserves_2` | More Stamina | 1 | Regular | warm_up, frenzy_speed_per_stamina_used |
| `endurance_second_wind` | Second Wind | 1 | Regular | endurance_low_stamina_speed |
| `endurance_siphon_1` | Restore Chance | 1 | Regular | endurance_stamina_2 |
| `endurance_siphon_2` | Restore Chance | 1 | Regular | endurance_siphon_1 |
| `endurance_stamina_1` | Gym Membership | 1 | Regular | smash_damage_1 |
| `endurance_stamina_2` | Energy Drink | 1 | Regular | endurance_stamina_1 |
| `endurance_stamina_3` | More Stamina | 1 | Regular | endurance_stamina_2 |
| `endurance_second_wind_boost` | Second Wind Boost | 1 | Regular | endurance_second_wind_stamina |
| `first_hit_multiplier` | First Hit Multiplier | 1 | Regular | smash_damage_2 |
| `fortune_capstone` | Bright Start | 1 | Regular | fortune_golden_3 |
| `fortune_double_loot` | Double Loot | 1 | Regular | fortune_loot_3 |
| `fortune_golden` | Glowing Piggies | 1 | Regular | fortune_loot_3 |
| `fortune_golden_2` | More Glowing Chance | 1 | Regular | fortune_golden |
| `fortune_golden_3` | More Glowing Chance | 1 | Regular | fortune_golden_chain |
| `fortune_golden_chain` | Glowing Spread | 1 | Regular | fortune_golden_2, fortune_midas_1 |
| `fortune_golden_chain_2` | More Glowing Spread | 1 | Regular | fortune_midas_2 |
| `fortune_golden_chain_3` | More Glowing Spread | 1 | Regular | fortune_golden_chain_2 |
| `fortune_jackpot_1` | Double Loot | 1 | Regular | fortune_windfall_1 |
| `fortune_jackpot_2` | Double Loot | 1 | Regular | fortune_jackpot_1 |
| `fortune_loot_1` | Shake the Couch | 1 | Regular | smash_damage_1 |
| `fortune_loot_3` | More Loot | 1 | Regular | fortune_loot_1 |
| `fortune_luck_1` | Super Luck | 1 | Regular | fortune_luck_2 |
| `fortune_luck_2` | More Luck | 1 | Regular | fortune_luck_3 |
| `fortune_luck_3` | Born Lucky | 1 | Regular | fortune_loot_1 |
| `fortune_midas_1` | Glowing Bonus | 1 | Regular | fortune_golden |
| `fortune_midas_2` | More Glowing Bonus | 1 | Regular | fortune_midas_1 |
| `fortune_loot_per_piggy_type` | Loot per Piggy Type | 1 | Regular | fortune_windfall_2 |
| `fortune_windfall_1` | More Loot | 1 | Regular | fortune_loot_3 |
| `fortune_windfall_2` | More Loot | 1 | Regular | fortune_windfall_1 |
| `frenzy_blitz` | Lightning Strike | 1 | Regular | frenzy_speed_2 |
| `frenzy_blitz_2` | Lightning Chance | 1 | Regular | frenzy_blitz_proc |
| `frenzy_blitz_3` | Lightning Chance | 1 | Regular | frenzy_blitz_2 |
| `frenzy_blitz_chains` | More Lightning Targets | 1 | Regular | frenzy_blitz_upgrade_1 |
| `frenzy_blitz_damage` | Lightning Damage | 1 | Regular | frenzy_blitz |
| `frenzy_blitz_proc` | Lightning Chance | 1 | Regular | frenzy_blitz |
| `frenzy_blitz_upgrade_1` | More Lightning Targets | 1 | Regular | frenzy_blitz |
| `frenzy_blitz_upgrade_2` | Lightning Damage | 1 | Regular | frenzy_blitz_damage |
| `frenzy_high_combo_speed` | Combo Speed Bonus | 1 | Regular | frenzy_fury_2, endurance_low_stamina_combo_protection |
| `frenzy_combo` | Combo | 1 | Regular | frenzy_double_tap |
| `frenzy_combo_damage` | More Combo Damage | 1 | Regular | frenzy_combo |
| `frenzy_combo_damage_2` | More Combo Damage | 1 | Regular | frenzy_combo_damage |
| `bridge_low_stamina_loot` | Low Stamina Bonus | 1 | Regular | endurance_cost_2 |
| `frenzy_double_tap` | Double Hit | 1 | Regular | frenzy_speed_2 |
| `frenzy_fury_1` | More Combo Damage | 1 | Regular | frenzy_combo_damage_2 |
| `frenzy_fury_2` | More Combo Damage | 1 | Regular | frenzy_fury_1 |
| `frenzy_rage_mode` | Rage Mode | 1 | Regular | frenzy_speed_3 |
| `frenzy_rapid_1` | More Speed | 1 | Regular | frenzy_speed_3 |
| `frenzy_rapid_2` | More Speed | 1 | Regular | tantrum |
| `frenzy_speed_1` | Caffeine Addiction | 1 | Regular | smash_damage_1 |
| `frenzy_speed_2` | Sugar Rush | 1 | Regular | frenzy_speed_1 |
| `frenzy_speed_3` | More Speed | 1 | Regular | frenzy_speed_2 |
| `fresh_meat` | First Hit Damage | 1 | Regular | collateral_damage |
| `first_hit_damage_2` | More First Hit Damage | 1 | Regular | smash_might_2 |
| `endurance_low_stamina_speed` | Low Stamina Speed | 1 | Regular | bridge_low_stamina_loot |
| `coin_rain_growth_4` | More Coins | 1 | Regular | coin_rain_growth_3 |
| `coin_rain_growth_5` | More Coins | 1 | Regular | coin_rain_growth_4 |
| `coin_rain_growth_1` | More Coins | 1 | Regular | jackpotMeter |
| `coin_rain_growth_2` | More Coins | 1 | Regular | coin_rain_growth_1 |
| `coin_rain_growth_3` | More Coins | 1 | Regular | coin_rain_growth_2 |
| `jackpotMeter` | Coin Rain | 1 | Regular | fortune_windfall_1 |
| `last_stand` | Last Stand | 1 | Regular | endurance_low_stamina_damage |
| `last_stand_damage_1` | Parting Shot I | 1 | Regular | last_stand |
| `last_stand_damage_2` | Last Stand Damage | 1 | Regular | last_stand_damage_1 |
| `luck_ritual` | Lucky Crit | 1 | Regular | smash_critical_chance_4 |
| `luck_seven` | Lucky Seven | 1 | Regular | loot_per_destroy |
| `luck_seven_2` | Lucky Seven | 1 | Regular | luck_seven |
| `phantom_hand` | Phantom Hand | 1 | Regular | collateral_damage |
| `phantom_hand_chance_1` | Phantom Hand Chance | 1 | Regular | phantom_hand |
| `phantom_hand_chance_2` | Phantom Hand Chance | 1 | Regular | phantom_hand_chance_1 |
| `phantom_hand_chance_3` | Phantom Hand Chance | 1 | Regular | phantom_hand_chance_2 |
| `phantom_hand_chance_4` | Phantom Hand Chance | 1 | Regular | phantom_hand_chance_3 |
| `phantom_hand_damage_1` | Phantom Hand Damage | 1 | Regular | phantom_hand_chance_1 |
| `phantom_hand_damage_2` | Phantom Hand Damage | 1 | Regular | phantom_hand_damage_1 |
| `phantom_hand_damage_3` | Phantom Hand Damage | 1 | Regular | phantom_hand_damage_2 |
| `phantom_hand_hits_3` | More Targets | 1 | Regular | phantom_hand_chance_1 |
| `smash_low_health_damage` | Low HP Damage | 1 | Regular | smash_damage_3 |
| `piggy_spawn_amount` | More Piggies | 1 | Regular | None; any of: frenzy_speed_1, smash_hit_radius |
| `piggy_spawn_amount_2` | More Piggies | 1 | Regular | piggy_spawn_amount |
| `piggy_spawn_amount_3` | More Piggies | 1 | Regular | piggy_spawn_amount_4 |
| `piggy_spawn_amount_4` | More Piggies | 1 | Regular | piggy_spawn_amount_5 |
| `piggy_spawn_amount_5` | More Piggies | 1 | Regular | piggy_spawn_amount_2 |
| `piggy_spawn_amount_6` | More Piggies | 1 | Regular | piggy_spawn_amount_3 |
| `rage_speed_1` | Rage Speed | 1 | Regular | rage_speed |
| `rage_duration_1` | Rage Duration | 1 | Regular | frenzy_rage_mode |
| `rage_duration_2` | Rage Duration | 1 | Regular | rage_duration_1 |
| `rage_chance_1` | Rage Chance | 1 | Regular | frenzy_rage_mode |
| `rage_chance_2` | Rage Chance | 1 | Regular | rage_chance_1 |
| `rage_speed` | Rage Speed | 1 | Regular | rage_duration_1, rage_chance_1 |
| `endurance_low_stamina_combo_protection` | Combo Saver | 1 | Regular | frenzy_combo_damage_2 |
| `rockrain_damage` | Rock Rain Damage | 1 | Regular | rockrain_unlock |
| `rockrain_damage_2` | Rock Rain Damage | 1 | Regular | rockrain_damage |
| `rockrain_duration` | Bigger Blast | 1 | Regular | rockrain_unlock |
| `rockrain_duration_2` | Bigger Blast | 1 | Regular | rockrain_duration |
| `rockrain_proc_1` | Rock Rain Chance | 1 | Regular | rockrain_unlock |
| `rockrain_proc_2` | Rock Rain Chance | 1 | Regular | rockrain_proc_1 |
| `rockrain_rocks` | More Rocks | 1 | Regular | rockrain_unlock |
| `rockrain_rocks_2` | More Rocks | 1 | Regular | rockrain_rocks |
| `rockrain_unlock` | Rock Rain | 1 | Regular | crowd_pleaser_1 |
| `loot_damage` | Loot Bonus Damage | 1 | Regular | fortune_windfall_2 |
| `smash_brutal_1` | Crit Damage | 1 | Regular | smash_crit_chance |
| `smash_brutal_2` | More Crit Damage | 1 | Regular | smash_brutal_1 |
| `smash_brutal_3` | Crit Damage | 1 | Regular | smash_low_health_critical_chance |
| `smash_crit_chance` | Crit Chance | 1 | Regular | collateral_damage |
| `smash_critical_chance_3` | More Crit Chance | 1 | Regular | smash_low_health_critical_chance |
| `smash_critical_damage_4` | More Crit Damage | 1 | Regular | smash_brutal_3 |
| `smash_critical_damage_5` | More Crit Damage | 1 | Regular | smash_critical_damage_4 |
| `smash_critical_chance_2` | More Crit Chance | 1 | Regular | smash_brutal_1 |
| `smash_critical_chance_4` | More Crit Chance | 1 | Regular | smash_critical_chance_3 |
| `smash_low_health_critical_chance` | Low HP Crits | 1 | Regular | smash_brutal_2, smash_critical_chance_2 |
| `smash_damage_1` | Heavy Handed | 1 | Regular | None |
| `smash_damage_2` | More Damage | 1 | Regular | fresh_meat |
| `smash_damage_3` | More Damage | 1 | Regular | first_hit_multiplier |
| `smash_hit_radius` | Bigger Hammer | 1 | Regular | smash_damage_1 |
| `smash_hit_radius_1` | Bigger Hammer | 1 | Regular | smash_might_1 |
| `smash_hit_radius_2` | Bigger Hammer | 1 | Regular | smash_hit_radius_1 |
| `smash_hit_radius_4` | More Hit Radius | 1 | Regular | different_piggy_damage |
| `smash_impact_wave` | Shockwave | 1 | Regular | smash_might_1 |
| `smash_impact_wave_2` | Shockwave Chance | 1 | Regular | smash_impact_wave |
| `smash_impact_wave_damage` | Shockwave Damage | 1 | Regular | smash_impact_wave |
| `smash_impact_wave_proc` | Shockwave Chance | 1 | Regular | smash_impact_wave_2 |
| `smash_impact_wave_upgrade_1` | Shockwave Chance | 1 | Regular | smash_impact_wave_proc |
| `smash_might_1` | More Damage | 1 | Regular | smash_hit_radius |
| `smash_might_2` | More Damage | 1 | Regular | damage_per_destroy |
| `smash_might_3` | More Damage | 1 | Regular | first_hit_damage_2 |
| `smash_one_punch` | One Smash | 1 | Regular | smash_might_2 |
| `smash_one_punch_2` | One Smash Chance | 1 | Regular | smash_one_punch |
| `smash_one_punch_3` | One Smash Chance | 1 | Regular | smash_one_punch_2 |
| `smash_shockwave` | Piggy Shockwave | 1 | Regular | different_piggy_damage |
| `smash_shockwave_dmg_1` | Piggy Shockwave Damage | 1 | Regular | smash_shockwave |
| `smash_shockwave_dmg_2` | Piggy Shockwave Damage | 1 | Regular | smash_shockwave_dmg_1 |
| `smash_shockwave_dmg_3` | Piggy Shockwave Damage | 1 | Regular | smash_shockwave_dmg_2 |
| `smash_shockwave_proc_1` | Piggy Shockwave Chance | 1 | Regular | smash_shockwave |
| `smash_shockwave_proc_2` | Piggy Shockwave Chance | 1 | Regular | smash_shockwave_proc_1 |
| `smash_shockwave_proc_3` | Piggy Shockwave Chance | 1 | Regular | smash_shockwave_proc_2 |
| `smash_shockwave_radius` | Piggy Shockwave Radius | 1 | Regular | smash_shockwave |
| `smash_shockwave_radius_2` | Piggy Shockwave Radius | 1 | Regular | smash_shockwave_radius |
| `smash_shockwave_radius_3` | Piggy Shockwave Radius | 1 | Regular | smash_shockwave_radius_2 |
| `smash_sweep_2` | Bigger Hammer | 1 | Regular | smash_hit_radius_4 |
| `smite_capstone` | Divine Ray Chance | 1 | Regular | smite_proc_1 |
| `smite_damage_1` | Divine Ray Damage | 1 | Regular | smite_unlock |
| `smite_damage_2` | Divine Ray Damage | 1 | Regular | smite_damage_1 |
| `smite_proc_1` | Divine Ray Chance | 1 | Regular | smite_unlock |
| `smite_radius_1` | Divine Ray Radius | 1 | Regular | smite_unlock |
| `smite_strikes` | Divine Ray Strikes | 1 | Regular | smite_unlock |
| `smite_unlock` | Divine Ray | 1 | Regular | different_piggy_damage |
| `damage_per_destroy` | Damage per Destroy | 1 | Regular | smash_damage_2 |
| `spawn_on_death_1` | Respawn Chance | 1 | Regular | piggy_spawn_amount |
| `spawn_on_death_2` | Respawn Chance | 1 | Regular | spawn_on_death_5 |
| `spawn_on_death_3` | Respawn Chance | 1 | Regular | spawn_on_death_2 |
| `spawn_on_death_4` | Respawn Chance | 1 | Regular | spawn_on_death_1 |
| `spawn_on_death_5` | Respawn Chance | 1 | Regular | spawn_on_death_4 |
| `tantrum` | Tantrum | 1 | Regular | frenzy_rapid_1 |
| `tantrum_long_fuse` | Tantrum Duration | 1 | Regular | tantrum |
| `trickle_spawn` | Timed Spawn | 1 | Regular | piggy_spawn_amount |
| `trickle_spawn_1` | Faster Spawns | 1 | Regular | trickle_spawn |
| `different_piggy_damage` | Switch Damage | 1 | Regular | smash_hit_radius_2 |
| `warm_up` | Stacking Damage | 1 | Regular | endurance_reserves_1 |
| `fortune_free_loot` | Extra Loot | 1 | Regular | fortune_jackpot_2 |
| `fortune_el_gordo_unlock` | Super Jackpot | 1 | Regular | fortune_luck_1 |
| `fortune_el_gordo_chance_1` | Super Jackpot Chance | 1 | Regular | fortune_el_gordo_unlock |
| `fortune_el_gordo_chance_2` | Super Jackpot Chance | 1 | Regular | fortune_el_gordo_chance_1 |
| `fortune_el_gordo_chance_3` | Super Jackpot Chance | 1 | Regular | fortune_el_gordo_chance_2 |
| `smash_more_damage_2` | More Damage | 1 | Regular | smash_might_1 |
| `frenzy_blitz_forked_rays` | More Lightning Rays | 1 | Regular | frenzy_blitz_chains |
| `crushing_force_3` | Shockwave Damage | 1 | Regular | crushing_force_2 |
| `crushing_force_4` | Shockwave Damage | 1 | Regular | crushing_force_3 |
| `frenzy_blitz_upgrade_3` | Lightning Damage | 1 | Regular | frenzy_blitz_upgrade_2 |
| `fortune_free_loot_amount` | Extra Loot | 1 | Regular | fortune_free_loot |
| `fortune_free_loot_chance` | Extra Loot | 1 | Regular | fortune_free_loot |
| `fortune_free_loot_bonus` | Extra Loot | 1 | Regular | fortune_free_loot_amount, fortune_free_loot_chance |
| `smite_strikes_1` | More Divine Ray Strikes | 1 | Regular | smite_strikes |
| `smite_radius_2` | Divine Ray Radius | 1 | Regular | smite_radius_1 |
| `smite_strikes_2` | More Divine Ray Strikes | 1 | Regular | smite_strikes_1 |
| `burn_duration_2` | Fire Duration | 1 | Regular | burn_duration_1 |
| `piggy_spawn_amount_7` | More Piggies | 1 | Regular | piggy_spawn_amount_6 |
| `piggy_spawn_amount_8` | More Piggies | 1 | Regular | piggy_spawn_amount_7 |
| `piggy_spawn_amount_9` | More Piggies | 1 | Regular | piggy_spawn_amount_8 |
| `limit_break_damage_1` | More Damage | 1 | King card required | None |
| `limit_break_damage_2` | More Damage | 1 | King card required | limit_break_damage_1 |
| `limit_break_damage_3` | More Damage | 1 | King card required | limit_break_damage_2 |
| `limit_break_crit_chance_1` | More Crit Chance | 1 | King card required | None |
| `limit_break_crit_chance_2` | More Crit Chance | 1 | King card required | limit_break_crit_chance_1 |
| `limit_break_crit_chance_3` | More Crit Chance | 1 | King card required | limit_break_crit_chance_2 |
| `limit_break_crit_damage_1` | More Crit Damage | 1 | King card required | None |
| `limit_break_crit_damage_2` | More Crit Damage | 1 | King card required | limit_break_crit_damage_1 |
| `limit_break_crit_damage_3` | More Crit Damage | 1 | King card required | limit_break_crit_damage_2 |
| `limit_break_attack_speed_1` | More Speed | 1 | King card required | None |
| `limit_break_attack_speed_2` | More Speed | 1 | King card required | limit_break_attack_speed_1 |
| `limit_break_attack_speed_3` | More Speed | 1 | King card required | limit_break_attack_speed_2 |

### Card hand

`streetSmartData.perks` stores objects with string `id`, integer `level`, and integer `offerCount`. `StreetSmartManager.LoadSaveData` loads levels independently, bounded by each configuration's `maxLevel`. `ApplyReward` increments one level up to that cap; it has no total-hand-size check. Level zero is not owned. Existing objects and offer counts are preserved when levels change. A new card is appended only inside an existing perks array, with its requested level and default `offerCount: 0`. No pending offer, draft counter, previous-offer list or first-show state is synthesized.

In normal mode, a nonempty, missing or malformed `pendingOfferPerkIds` blocks hand edits until the player finishes that choice or saves valid offer data in the game. Per-card ownership dependencies (Critical Gold Coins → Crit Bonus, Berserk Start → Berserk, Frozen Stamina → Deep Freeze) are enforced on the proposed changes. Other configuration prerequisites govern which reward offers the game draws, including current stats, debt and gambling availability; the editor does not simulate reward draws or rewrite those systems. Saved card ownership itself is restored without those transient offer checks. The four cards with direct active-bill side effects are read-only in normal mode and editable in experimental mode. Experimental edits leave active bills and saved offer data unchanged.

The game migrates legacy IDs `street_smart_finale_damage`, `street_smart_finale_attack_speed` and `street_smart_finale_stamina` to the three corresponding King card types. The editor recognizes these aliases but keeps their existing serialized IDs. Duplicate IDs or a current ID plus its legacy alias block hand edits in both modes. Unknown cards and out-of-range levels remain unchanged during unrelated edits. In normal mode, unrecognized active cards block removal of known cards because their dependencies cannot be checked; experimental mode bypasses that dependency guard without changing the unknown card entries.

The editing column below describes **normal mode**. Every listed card permits add/remove-level edits in **Live dangerously**, subject to its listed maximum and valid existing hand structure. Setting an existing card to level 0 retains its serialized object and offer count; it is no longer an active card.

| Card ID | Display name | Maximum level | Normal-mode editing |
| --- | --- | --- | --- |
| `street_smart_berserk` | Berserk | 1 | Add/remove levels |
| `street_smart_first_smash_berserk` | Berserk Start | 1 | Add/remove levels |
| `street_smart_big_swing` | Big Swing | 1 | Add/remove levels |
| `street_smart_loot_per_bill` | Bill Bonus | 1 | Add/remove levels |
| `street_smart_bill_arrival_boost` | Bill Rush | 1 | Read-only: active bills |
| `street_smart_damage_for_stamina_and_critical_chance` | Brute Force | 1 | Add/remove levels |
| `street_smart_cashback` | Cashback | 1 | Add/remove levels |
| `street_smart_nearby_piggy_smash` | Chain Reaction | 1 | Add/remove levels |
| `street_smart_orbs` | Circling Orbs | 1 | Add/remove levels |
| `street_smart_coin_split` | Coin Splitter | 3 | Add/remove levels |
| `street_smart_coin_upgrade` | Coin to Gem | 3 | Add/remove levels |
| `street_smart_crit_coin` | Crit Bonus | 1 | Add/remove levels |
| `street_smart_critical_chance` | Crit Chance | 3 | Add/remove levels |
| `street_smart_crit_spree` | Crit Combo | 3 | Add/remove levels |
| `street_smart_critical_damage` | Crit Damage | 3 | Add/remove levels |
| `street_smart_critical_chance_for_critical_damage` | Crit Frequency | 1 | Add/remove levels |
| `street_smart_critical_damage_for_critical_chance` | Crit Power | 1 | Add/remove levels |
| `street_smart_critical_damage_for_loot` | Critical Damage for Loot | 1 | Add/remove levels |
| `street_smart_critical_gold_coins` | Critical Gold Coins | 1 | Add/remove levels |
| `street_smart_extra_loan_grace_runs` | Cut Free | 3 | Add/remove levels |
| `street_smart_damage_for_speed` | Damage for Speed | 1 | Add/remove levels |
| `street_smart_debt_damage` | Debt Damage | 1 | Add/remove levels |
| `street_smart_debt_starting_speed` | Debt Rush | 1 | Add/remove levels |
| `street_smart_debt_attack_speed` | Debt Speed | 1 | Add/remove levels |
| `street_smart_frozen_assets` | Deep Freeze | 1 | Add/remove levels |
| `street_smart_low_stamina_criticals` | Desperate Strikes | 1 | Add/remove levels |
| `street_smart_double_critical_hits` | Double Critical Hits | 1 | Add/remove levels |
| `street_smart_early_payment_refund` | Early Payment Refund | 1 | Add/remove levels |
| `street_smart_earthquake` | Earthquake | 1 | Add/remove levels |
| `street_smart_starting_piggies` | Extra Piggies | 3 | Add/remove levels |
| `street_smart_attack_speed` | Faster Swings | 3 | Add/remove levels |
| `street_smart_finisher` | Finisher | 1 | Add/remove levels |
| `street_smart_frozen_stamina` | Frozen Stamina | 1 | Add/remove levels |
| `street_smart_bill_grace_period` | Grace Period | 3 | Read-only: active bills |
| `street_smart_loot_for_bigger_bills` | Greedy | 1 | Read-only: active bills |
| `street_smart_damage_for_stamina_drain` | Heavy Swings | 1 | Add/remove levels |
| `street_smart_high_roller` | High Roller | 1 | Add/remove levels |
| `street_smart_house_never_wins` | House Never Wins | 1 | Add/remove levels |
| `street_smart_interest` | Interest Rate | 3 | Add/remove levels |
| `street_smart_king_piggy_stamina` | King Piggy Crit | 1 | Add/remove levels |
| `street_smart_king_piggy_damage` | King Piggy Damage | 1 | Add/remove levels |
| `street_smart_king_piggy_speed` | King Piggy Speed | 1 | Add/remove levels |
| `street_smart_liquidation` | Liquidation | 1 | Add/remove levels |
| `street_smart_loot_for_earlier_bills` | Loot Pressure | 1 | Read-only: active bills |
| `street_smart_loot_for_stamina` | Loot for Stamina | 1 | Add/remove levels |
| `street_smart_lower_loan_interest` | Lower Loan Interest | 2 | Add/remove levels |
| `street_smart_luck` | Lucky Charm | 3 | Add/remove levels |
| `street_smart_lost_bet_luck` | Lucky Loss | 1 | Add/remove levels |
| `street_smart_big_mallet` | Lucky Swing | 1 | Add/remove levels |
| `street_smart_magnet` | Magnet | 1 | Add/remove levels |
| `street_smart_midas_touch` | Midas Touch | 1 | Add/remove levels |
| `street_smart_damage` | More Damage | 3 | Add/remove levels |
| `street_smart_loot` | More Loot | 3 | Add/remove levels |
| `street_smart_stamina` | More Stamina | 3 | Add/remove levels |
| `street_smart_extra_piggy_chance` | Piggy Chance | 1 | Add/remove levels |
| `street_smart_loot_for_damage` | Profit over Power | 1 | Add/remove levels |
| `street_smart_stamina_recovery_bonus` | Recovery Bonus | 3 | Add/remove levels |
| `street_smart_all_in` | Risky Flip | 1 | Add/remove levels |
| `street_smart_speed_for_critical_damage` | Speed for Crit Damage | 1 | Add/remove levels |
| `street_smart_speed_for_damage` | Speed for Damage | 1 | Add/remove levels |
| `street_smart_drain_reduction` | Stamina Efficiency | 1 | Add/remove levels |
| `street_smart_stamina_for_damage` | Stamina for Damage | 1 | Add/remove levels |
| `street_smart_glass_cannon` | Strength Over Stamina | 1 | Add/remove levels |
| `street_smart_table_spikes` | Table Spikes | 1 | Add/remove levels |
| `street_smart_triple_damage_chance` | Triple Damage Chance | 1 | Add/remove levels |
| `street_smart_connoisseur` | Variety Bonus | 1 | Add/remove levels |
| `street_smart_wide_swing` | Wide Swing | 1 | Add/remove levels |

### Collectible coins

`collectionData.foundCoinIds` is a string-ID array. The ten configured coins are independent ownership flags; the game's loader rebuilds active coin effects from these IDs. The editor toggles membership and preserves unknown string tokens. `totalDropsEarned`, `runsSinceLastDrop`, `totalRunsCompleted` and `runWhenFirstPiggyUnlocked` are historical/drop-scheduling data, not an inventory count, and remain unchanged. An editor unlock is not recorded as an in-game drop.

| Coin ID | Display name |
| --- | --- |
| `fresh_start` | Boost Coin |
| `coins_interest` | Collection Coin |
| `heads_or_tails` | Double or Nothing |
| `crowd_surge` | Duo Coin |
| `first_impression` | First Swing Coin |
| `mega_hit` | Impact Coin |
| `fumble_fortune` | Lucky Miss Coin |
| `piggy_pinata` | Multiplier Coin |
| `staminaOn10thHit` | Recovery Coin |
| `first_blood` | Triple Coin |

### Rings and bracelets

These items belong to the **prestige shop**, separate from the legacy ordinary-shop accessory slots. `prestigeShopData.ownedItems` and `equippedItems` are string-ID arrays. The configured shop has 22 items. The game's purchase action grants ownership and equips the item; its equip action requires ownership. The equipped set has no fixed slot-count limit. The normal UI offers Not owned, Owned · unequipped and Equipped. Selecting Equipped adds ownership; removing ownership removes equipment too. Experimental mode adds Equipped without ownership. These states are virtual controls: saves still contain the two original arrays, never a new enum field. Unknown elements are preserved, including their original token spellings.

The three early-payment items are `early_payment_speed_ring`, `early_payment_damage_ring` and `extra_time_ring`. Their equipment callbacks start or reset `earlyPaymentData`'s meter. With no active meter, equipping the first one initializes `daysEarlyCollected` from nonnegative `billData.lastDaysPaidEarly` using single-precision conversion and sets `meterStarted`. Removing the last active one clears both values. Switching between these rings in one review preserves the meter. Pending loot/luck bonuses are untouched. The current card configurations contain no retired Stay Ahead modifiers; unknown active cards or equipped items therefore block these ring changes. Missing or malformed meter data also blocks them. Derived changes are shown in review, never applied during unrelated edits.

That meter handling applies to normal edits entering or leaving the owned-and-equipped state. Experimental mode bypasses both the meter checks and meter updates, including when the meter structure is absent. Returning to normal mode does not itself repair a meter or an equipped-without-ownership state created experimentally. In particular, removing an already unowned equipped ring does not run the normal meter transition. Restore a verified backup to recover the earlier paired state.

| Item ID | Configured display name | Shop price (prestige points) |
| --- | --- | --- |
| `damage_ring` | Damage Ring | 1 |
| `stamina_ring` | Stamina Ring | 4 |
| `critical_ring` | Crit Ring | 50 |
| `loot_ring` | Loot Ring | 30 |
| `speed_ring` | Speed Ring | 4500 |
| `damage_ring_2` | Damage Ring II | 200 |
| `loot_ring_2` | Loot Ring II | 950 |
| `damage_ring_3` | Damage Ring III | 1000 |
| `stamina_bracelet` | Stamina Bracelet | 10000 |
| `loot_bracelet` | Loot Bracelet | 22000 |
| `first_hit_shockwave_bracelet` | Shockwave Ring | 100000 |
| `first_smash_stamina_ring` | Recovery Ring | 250 |
| `early_payment_speed_ring` | Early Speed Ring | 75 |
| `bouncing_ball_ring` | Orb Ring | 30000 |
| `extra_time_ring` | Early Piggy Ring | 150 |
| `early_payment_damage_ring` | Early Smash Ring | 2500 |
| `starting_piggies_ring` | Piggy Ring | 15 |
| `damage_ring_4` | Impact Ring | 8500 |
| `speed_bracelet` | Speed Ring II | 25000 |
| `kiss_of_death` | Kiss of Death | 50000 |
| `one_hit_double_loot_ring` | Double Loot Ring | 1000000 |
| `first_hit_critical_ring` | First Hit Crit Ring | 175 |

### Gadgets

`gadgetData.ownedGadgets` is an array of integer `GadgetId` values. Normal mode permits ownership edits only when the existing boolean `isShopDiscovered` is true; otherwise it displays ownership as read-only. Experimental mode bypasses that discovery check without setting the discovery flag. Both modes require the ownership array to exist. Changing ID 1 from not owned to owned sets the existing boolean `laserFirstRunPending` to true, matching its purchase path; removing ID 1 clears that guarantee. An unchanged Moai ownership state does not re-arm it. Missing or malformed first-run flags block Moai changes in both modes. Discovery and `postFtueRunsCompleted` are preserved. Unknown IDs remain untouched; ID 2 has no active shop configuration and cannot be added. Prices are explanatory; editing never charges or refunds money or prestige points.

| Gadget ID | Configured name | Shop price (dollars) |
| --- | --- | --- |
| 3 | Incense Holder | 4500 |
| 1 | Moai | 145000 |
| 4 | Clover Pot | 400 |
| 5 | Table Spinner | 210000 |
| 6 | Piggy Timer | 2500 |
| 7 | Mini Slot Machine | 30000 |

## Pig unlocks and levels

The configured catalog has 15 levelled pig types. `PiggyFillUnlockConfig` defines a default pig and an ordered sequence of 16 optional unlocks; two sequence entries are unlock-only milestones. `PiggyLevelConfig`, `PiggyLevelManager` and `PiggyUnlockManager` establish the XP and unlock behavior below. These mappings were checked against a version-5 save with the complete sequence, including the trophy. In-game acceptance of editor output remains unverified.

| Order | ID | Name | Paid bills required for a new unlock |
| --- | --- | --- | --- |
| Default | `normalito` | Normalito | Always available |
| 1 | `el_gringo` | The Tourist | 0 |
| 2 | `woody` | Woody | 0 |
| 3 | `pinata` | Piñata | 2 |
| 4 | `angry` | Angry Piggy | 4 |
| 5 | `goblin` | Goblig | 5 |
| 6 | `brutalito` | Brotalito | 6 |
| 7 | `sentinel_shellgame` | Gambolito — unlock only | 7 |
| 8 | `rocky` | Rocky | 8 |
| 9 | `sgt._oink` | Sgt. Oink | 9 |
| 10 | `bomb` | Bomb Piggy | 10 |
| 11 | `spiky` | Spiky | 11 |
| 12 | `el_misterioso` | Rainbow Piggy | 12 |
| 13 | `Viking` | Viking | 13 |
| 14 | `schwarzgeld` | Toni's Pig | 14 |
| 15 | `goldie` | Goldie | 15 |
| 16 | `sentinel_trophy` | Trophy — unlock only | 0, plus earlier sequence entries |

The bill count comes from `prestigeData.billsPaidThisCycle`. New unlocks respect that gate in normal mode; a missing, negative or malformed count blocks new unlocks that require a positive count. Existing unlocks are not revoked just because the current count is lower. Experimental mode bypasses the paid-bill and sequence-order gates. The game reconstructs the next sequence position by scanning from the beginning until the first locked entry.

`piggyLevelData.piggyIds` and `xpValues` are paired arrays of string IDs and signed 32-bit integer XP. The configured per-level XP costs are `20, 35, 60, 100, 160, 250, 400, 600, 900, 1500`. They are **increments**, not absolute thresholds. Cumulative minimums for levels 0–10 are:

```text
Level:  0   1   2    3    4    5    6     7     8     9    10
XP:     0  20  55  115  215  375  625  1025  1625  2525  4025
```

Unlocked pigs with less than 20 XP are genuinely level 0. The UI shows their base-level state explicitly, with a separate Lock action; it does not silently renumber levels. For optional pigs, slider 0 means locked and 1–10 means game level. Normalito is always available, so its slider 0 means base level. A different requested level sets its cumulative minimum XP; requesting the same level preserves the exact XP. Negative saved XP is displayed and preserved until explicitly replaced. XP beyond level 10 is retained at level 10 rather than silently clamped.

`piggyUnlockData.unlockedPiggyIds` pairs with `runsSinceUnlock`. New unlocks append a run count of 0 and add the ID to `everUnlockedPiggyIds`. Newly unlocked real pigs are appended to `pendingForcedSpawnPiggyIds`; unlock-only milestones are never queued. Relocking removes the matching current unlock/run count and any queued appearance, but preserves XP and lifetime unlock history. Unknown IDs, raw tokens and optional properties remain untouched. Arrays must exist, be correctly paired, use valid types, and have unique nonempty IDs even in experimental mode.

Normal single-pig actions fill earlier prerequisites or cascade locks to later entries. All unlocks the complete sequence while retaining existing XP. None locks the optional sequence without erasing XP. The bulk slider sets all 15 real pig levels and turns both milestones on for a positive value; at 0 it locks optional pigs and returns Normalito to base level. Changing sequence membership resets `currentFill` to zero so progress for a different sequence position is not reused. Review includes that reset, XP changes, new run counters, first-appearance queue changes, and added lifetime records. Historical unlock records are never removed. No kills, achievements, finale events, currency costs or refunds are fabricated. The separate `sentinel_loan` and `boss_giant` entries remain outside this whitelist.

All and positive bulk levels can therefore be blocked by normal-mode bill gates; they do not alter the bill count. Unlock at base selects game level 0 and can lower retained XP from an earlier, higher level. All and automatic prerequisite completion instead retain that XP, and refuse to unlock a pig with negative retained XP until an explicit level is chosen. None preserves Normalito's level; bulk level 0 resets it to base level while retaining the locked optional pigs' XP. In experimental mode, individual edits act independently, while explicit All/None and bulk-level actions still apply to the complete supported sequence. Paired-array maintenance, first-appearance queues and fill resets still occur in both modes.

## Experimental gameplay prerequisites

Unless stated otherwise, editing rules in this document describe normal mode. **Live dangerously** is a per-request boolean that defaults to false; the browser resets it on reload. Reviews identify its use. It bypasses skill graph checks, King-card requirements, card ownership prerequisites and pending-offer restrictions, pig sequence and paid-bill gates, gadget-shop discovery, and equipment ownership restrictions. Individual skill/pig locks do not cascade in this mode; explicit complete-path actions still complete their requested paths.

All 67 known cards become editable when the saved hand is structurally valid, including the four normally protected bill cards. Existing bill amounts/deadlines, pending offer history and early-payment meter state are deliberately left unchanged in this mode; no safe compound outcome is promised. Prestige items gain an explicit equipped-without-ownership state. Hammers can likewise be equipped without ownership, although the verified loader falls back to Basic Hammer. Basic Hammer ownership is restored by the game's loader. Moai's verified first-run flag still follows ownership changes.

Experimental mode never expands the known-ID/field whitelist, fabricates missing parent structures, permits edits with invalid serialized types or values beyond verified limits, allows multiple equipped hammers, or bypasses authentication, format compatibility, file-family conflicts, backup integrity, locking, rollback or explicit closed-game/cloud-finished confirmation. Existing unsupported data remains preserved. Returning to normal mode does not erase or automatically repair the draft or saved file. The next review, plan or save uses normal validation for its proposed edits; unrelated pre-existing inconsistencies are preserved rather than globally repaired.

## Gameplay explanations

The interface includes original summaries for all 340 configured entries exposed across skills, cards, coins, prestige items, gadgets, pigs and hammers. They are based on the relevant configurations and describe effects and tradeoffs without reproducing game artwork or descriptive prose. Values describe individual configured bonuses; combined totals, stacking interactions and temporary run effects are not simulated. Descriptions remain visible for read-only cards. Search includes their text.

## Confirmed structure, deliberately read-only

- The ordinary shop has no configured accessories; its legacy `shopData.unlockedAccessories` and `equippedAccessoryIds` remain untouched. Usable rings and bracelets are mapped separately through the prestige shop above.
- Prestige progression, loans, active bill records, FTUE, achievements and world/story records are preserved. Pig unlocks and XP are supported in [Pig unlocks and levels](#pig-unlocks-and-levels); the separate boss and loan-story entries remain untouched. Editable upgrades, cards, unlocks and equipment can still change gameplay behavior; preserving these records does not promise that experimental combinations have no progression effects.
- Available `prestigeData.currentCycle`, `prestigeData.currentPP`, `billData.totalRunsPlayed` and `statsData.lifetimePiggiesSmashed` are displayed as read-only context. No score or achievement recalculation is attempted.
- No general resource-index or inventory-slot mapping is enabled. Empty-slot conventions for unrelated systems are not inferred from the hammer enum.

## Unverified / unsupported mappings

Exact installed marketing version, mod-specific schemas, additional save versions, unknown IDs and special progression transitions are unverified. Their values are preserved and cannot be written through the API whitelist. No inferred mappings from other games are used. A future mapping needs the relevant game definition, loader/writer behavior and configuration, or a controlled before/after save pair that isolates one action.

## Backup, conflicts and replacement

Snapshots include the exact primary and family bytes, including whether optional files were absent. The revision fingerprint covers that set. A fresh load, explicit close-game/cloud-finished confirmation, lock, durable verified external backup and a second conflict check precede replacement. File aliases are canonicalized; the same target shares a write lock within the editor's backup root even when reached through different folder selections. Symlink save entries and non-regular files are refused.

Backup manifests pair a selected folder and slot with the file set and SHA-256 revision. Restore checks that pairing and integrity, previews scalar differences and file replacements/removals, and backs up the current state first. Corrupt backups remain visible with an error and cannot be restored. Checksums detect accidental corruption rather than authenticate against a local attacker. Backup files are limited to 48 MiB by the editor.

A normal write replaces only the primary, keeping companion bytes unchanged. Windows replacement uses `MoveFileExW` with replace-existing and write-through flags. Multi-file restore is sequential and rolls back completed replacements on a reported error; power failure is not an atomic transaction. The safety backup and any retained lock support manual recovery. Cloud uploads, in-game loading and successful Steam conflict resolution are outside these filesystem guarantees.
