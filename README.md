# Sky Skill Editor

A Windows app for changing skill and quartz values in the Steam version of *Trails in the Sky 1st Chapter*. It is a single `.exe` with nothing to install.

Click a skill to open its sliders. For every party member's normal attack, crafts and S-Crafts, and for all arts, you can edit:

- power, CP/EP cost, cast time, recovery time and stun
- ailment chances, such as Burn or Seal
- buffs and debuffs: chance, turns and strength
- delay on enemies, healing, regen, shields, revive, CP gain and similar effects

Under **Quartz**, you can set how much of each element every quartz gives, which decides the arts it unlocks.

The app changes effects a skill already has. It does not add, swap or remove them.

## Use it

1. Close the game.
2. Run `SkySkillEditor.exe`. It finds the game through Steam, or asks for the folder.
3. Change some values and choose **Apply to game**.
4. Start the game.

**Restore originals** puts everything back. The first time the app sees a game version, it saves that version's skill table as the original, so start from unmodded files.

A game update or Steam's file check can remove your edits. The app notices and offers to load them again.

## Good to know

- Built against game version 1.06.3. If a later version changes the layout of the skill table, the app refuses to edit it.
- Arts are shared by the whole party. Enemies and guest characters have their own copies of every skill they use, so they are not affected.
- To make your arts instant, open **All skills**, choose **Arts**, and set **cast time** to 0% at the bottom.
- Buff and debuff strength has three steps: 15, 30 and 45% (2, 4 and 6 for MOV). The game shares those percentages with enemies, so the app does not change them.
- The rank letter shown in the game follows the power you set. Anything above 350 stays SS, the game's highest rank.
- Quartz element values can go from 0 to 99. No art needs more than 5 of an element.
- Turns set to 0 use the game's default length.
- Edits are written to all five language files.
- The app is not signed, so Windows may show an "unknown publisher" warning.
- **Settings** shows the game folder, the game and app versions, and the backups folder. You can point the app at another copy of the game there.
- Settings, presets and backups are kept in `%APPDATA%\SkySkillEditor`.

## Build it

You need Go 1.22 or newer. There are no other dependencies.

```
go test ./...
go build -trimpath -ldflags "-s -w -H windowsgui" -o SkySkillEditor.exe .
```

GitHub Actions builds every push to `main`. Pushing a tag such as `v1.0.0` also publishes a release with the `.exe` attached.

## How it works

- `table.go` finds the skill and quartz tables inside the `table*.pac` archives, changes values in place, reads them back to check, and handles backups.
- `quartz.go` reads and edits the element values in `t_orbment.tbl`.
- `main.go` serves the interface on a random localhost port, protected by a token that changes on every run, and opens it in an Edge or Chrome app window.
- `ui/` is plain HTML, CSS and JavaScript.

To work on it without opening a window, set `SKYEDIT_NOOPEN=1` and open the address it prints. Set `SKYEDIT_GAME` to use a copy of the game folder instead of the real one.

## Credits

[KuroTools](https://github.com/nnguyen259/KuroTools) and [kuro_dlc_tool](https://github.com/eArmada8/kuro_dlc_tool) document the table and archive formats.

## License

The code is under the [MIT License](LICENSE). The Alegreya fonts in `ui/fonts` have their own license, the [SIL Open Font License](ui/fonts/LICENSE.txt).

This is an unofficial fan tool, not affiliated with Nihon Falcom or the game's publishers. It contains no game files.
