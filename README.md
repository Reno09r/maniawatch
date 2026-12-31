# maniawatch

[Русский](README.ru.md)

Automatic osu!mania score analysis on your own computer. Finish a map, and half a minute later a page shows where you lost accuracy, why, and what to train.

> **Alpha, 0.0.2.** Checked on a Mac with osu!lazer and 7K, and by one tester on Windows. If something is wrong on your computer, please [say so](#if-something-goes-wrong).

![A score: accuracy, PP and the whole map with the misses in white](docs/score.en.webp)

## What makes it different

- **Nothing to export.** The program reads the replays and maps the game already keeps, and picks up new scores by itself. It does not use the osu! API and sends nothing to the internet. The game's files are only read.
- **It counts like the game.** Judgements are recounted from the replay and the map by the game's own rules, mods included, so every miss gets a time, a column and a probable cause.
- **A replay player.** Your replay with the song, the sound of your presses and the early/late scale. Accuracy and note density run above it, and one click jumps to a problem spot.
- **Skills by Prism.** The rating of [Mania Tracker](https://mania-tracker.com) (Chordstream, Bracket, Jack, Technical, Delay, LN), worked out on your computer, with charts by week.
- **Advice with proof.** What to work on: a weak column, a pattern, the speed you hold, the offset, fatigue. Every piece comes with its numbers, and with unplayed maps from your own library where they help.

![The replay player: accuracy and density above, presses and judgements on the field, problem spots on the right](docs/player.en.webp)

![Advice: a weak column, a weak pattern with maps to play, the density to work at](docs/advice.en.webp)

![Maps from the library, slightly harder than usual, with the expected accuracy](docs/maps.en.webp)

There is also PP by day, a 7K dan estimate, a comparison with your previous attempt and a guide to 7K patterns. The page is in English or Russian and has two styles. All of it is described in the [guide](docs/guide.md).

## Download and run

Take the archive for your system from the [releases page](https://github.com/Reno09r/maniawatch/releases) and unpack it. The page opens in the browser by itself; if it does not, go to http://127.0.0.1:50500. The first look through the game's files can take a few minutes.

### Windows

1. Unpack `maniawatch-windows-amd64.zip` (`arm64` is for ARM laptops).
2. Start `maniawatch.exe`. The file is not signed, so Windows may show a blue SmartScreen window: press **More info**, then **Run anyway**.
3. An icon appears next to the clock, perhaps under the arrow. A right click on it gives Open and Quit.

osu!lazer and osu!stable are both found by themselves. If stable is not, start it from a terminal as `maniawatch.exe -stable "D:\Games\osu!"`.

### Mac

1. Unpack `maniawatch-darwin-arm64.tar.gz` (Apple silicon) or `maniawatch-darwin-amd64.tar.gz` (Intel).
2. The program is not signed, so macOS blocks a downloaded copy. In a terminal, go to the unpacked folder, allow it and start it:

   ```sh
   xattr -c maniawatch
   ./maniawatch
   ```

Ctrl+C stops it. Only osu!lazer is found by itself; a folder on an external drive is found too.

### Linux

`maniawatch-linux-amd64.tar.gz` or `arm64`, then `./maniawatch`. Only the automatic tests have been run there.

## What is not there yet

- **4K.** The breakdown of a score, the player and PP work. There is no skill rating and no dan estimate for 4K, so advice and map predictions are rougher. This is next.
- **Maps from other modes** (converts) are not analysed.
- **Signed programs**, hence the warnings above.
- **Safari and Firefox** have not been checked with the player; Chrome has.

More in [Limitations](docs/guide.md#limitations).

## If something goes wrong

Open an [issue](https://github.com/Reno09r/maniawatch/issues) and say what system it is, lazer or stable, and what you see on the page. The log helps: on Windows it is `%APPDATA%\osu-mania-analyzer\maniawatch.log`, on a Mac and Linux it is in the terminal. It has the paths of your folders in it, so look through it first.

What changed from version to version is in the [changelog](CHANGELOG.md). Building from source is in the [guide](docs/guide.md#building-and-releases).

## Licence

Copyright © 2026 Reno09r. The licence is [PolyForm Noncommercial 1.0.0](LICENSE). You may use, change and share the program and its code for noncommercial purposes: for yourself, study, hobby projects, and in noncommercial organisations. Commercial use is not allowed. A copy has to come with the licence text and its `Required Notice` line.

The source is open to read and change, but this is not open source in the OSI sense, because commercial use is restricted (source-available).

What comes from others:

- The star and PP formulas, note order and mod behaviour are ported from [osu!](https://github.com/ppy/osu) (MIT, © ppy Pty Ltd; the original formulas stay under MIT). The Random and sorting algorithms follow [.NET](https://github.com/dotnet/runtime) (MIT).
- Prism in `internal/prism/prism.wasm` and the rules for adding up plays are from [Mania Tracker](https://github.com/aleju03/mania-tracker) (MIT, © aleju03).
- The fonts Dela Gothic One, DotGothic16, Press Start 2P and Sofia Sans have their own licence, SIL OFL 1.1; the ban on commercial use does not apply to them.
- The Go libraries are under MIT and BSD licences, the Windows tray one ([systray](https://github.com/fyne-io/systray)) and the WebAssembly one ([wazero](https://github.com/tetratelabs/wazero)) under Apache 2.0.
- The map in `testdata` is only for the tests: AO-∞ [Hyper], mapped by Arzenvald, music by Seiryu. The rights belong to its authors, and the project's licence does not cover it.

The licence texts are collected in [THIRD_PARTY_LICENSES.txt](THIRD_PARTY_LICENSES.txt).

This is an unofficial project, not affiliated with osu! or ppy Pty Ltd.
