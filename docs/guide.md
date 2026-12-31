# maniawatch guide

[Русский](guide.ru.md) · [Back to the README](../README.md)

Everything the program does, how it counts, and all the settings.

## What is on the page

- **Scores**: sessions (breaks under 30 minutes), the last session against the five before it, accuracy and UR charts, steady weak spots over the last 10 scores, and the PP gained today. Every score shows whether it is better or worse than the previous attempt on the same map.
- **Profile**: the last 60 scores on your main key count. The density you can hold, misses by column, causes of misses, which patterns are harder for you and at what speed, transitions between columns, hands, what happens after a miss, hold notes by length, a ranking of columns with reasons, systematic shifts by column, and fatigue over a session. Also the PP total, PP by day, best scores and results by star rating.
- **Maps**: maps you have played, with progress, and a selection of unplayed ones from your library, slightly harder than usual and heavy on your weak pattern. How they are chosen is described below and on the page itself.
- **Score breakdown**: a summary in words, accuracy, density, the error of every press and the whole map by column on one time axis, the three hardest places close up, causes of misses, patterns, attempts on this map and all the tables. Also PP and which judgements it was lost on, a comparison with the previous attempt section by section, the start, middle and end, hands, and speed.
- **Patterns**: a 7K guide. Each pattern has a diagram on seven columns, a short explanation and what the program calls these notes. The breakdown tables link to it.

The breakdown is the same as on the page for a single replay. On the AO-∞ [Hyper] replay it matches the game to the note: MAX 578, 300 454, 200 193, 100 65, 50 33, miss 54.

The grade follows accuracy: S from 95%, A from 90%, B from 80%, C from 70%, D below that. The score cover is drawn from the map itself, with misses in white. There are two styles, switched at the top right; the choice is remembered in the browser:

- **Poster** (default): large fields of colour, where the colour is the grade.
- **Synth**: a pixel instrument in osu! pink. The worse the judgement of a note, the stronger its contrast, and the knobs under the keys show the average error of the column: left is early, right is late. The whole style is in `internal/web/templates/synth.html`.

The page is in English or Russian. The switch is next to the style one and is remembered too. English is the default; `-lang ru` changes that.

The light or dark theme follows the system. The fonts Dela Gothic One, Sofia Sans, Press Start 2P and DotGothic16 are built into the program (OFL licence, texts in `internal/web/static`).

## PP and stars

The program works out stars and PP itself with the osu! formulas (ported from [ppy/osu](https://github.com/ppy/osu), MIT licence):

```
PP = 8 × (stars − 0.15)^2.2 × (5 × accuracy − 4) × (1 + 0.1 × notes/1500)
```

Accuracy here is a separate one: MAX is worth 320 and 300 is worth 300, so the share of MAX matters. Below 80% accuracy there is no PP, combo has no effect, and the bonus for notes is at most 10%. NF multiplies the result by 0.75, EZ by 0.5.

The stars of 1110 maps (normal speed and DT) and the PP of 226 scores were checked against the osu!lazer 2026.1223.1 calculator, with no differences. If the game changes the formula, the numbers will differ until it is updated here (`internal/analysis/pp.go`).

The profile total is counted the way the osu! server does it ([code](https://github.com/ppy/osu-queue-score-statistics), MIT): one best score per ranked map, each next one by PP weighs 95% of the previous, plus a bonus for the number of maps, `416.7 × (1 − 0.995^maps)`. **PP for a day** is this total after the day minus the total before it. The scores page shows which maps made the gain, the profile has a table by day. A day is a calendar day, from midnight.

Both numbers are approximate: they only include scores whose replays are on this computer. If you played some elsewhere, the total on the site is higher and the gain for a day is usually smaller, because an old score may already stand in place of a "new" map. Ranked maps come from the `online.db` file that lazer keeps; the program only reads it. A very new map may be missing from that list, in which case it is marked as unranked.

## Mods

Mods are taken from the replay together with the settings lazer recorded, and are applied to the map the same way the game does it. The whole analysis then works on the changed map.

| Mod | What is taken into account |
|---|---|
| DT, NC, HT, DC, including a custom speed (1.1x, 1.2x…) | windows, stars, PP, density, pattern speed, milliseconds |
| HR, EZ, Difficulty Adjust | windows; for EZ also half the PP |
| Mirror, Random | column layout: statistics by column and hand refer to the keys under your fingers |
| Hold Off, Invert, No Release | the notes themselves and the release rules |
| Classic and replays from osu!stable | windows as in stable; stable replays also use its hold note rules |
| NF | PP × 0.75 |
| Wind Up, Wind Down, Adaptive Speed | judgements are exact, density and milliseconds are approximate, because the speed changes within the map |
| HD, FI, CO, FL, SD, PF, Constant Speed and others | no effect on the calculations, only shown |

Stars, windows and note layout were checked against the installed game on 23 sets of mods with 60 maps each, with no differences. Only Mirror and DT were checked on real replays.

PP with unranked mods is shown but does not count towards the profile total. These are HR, Random, Difficulty Adjust, Hold Off, Invert, No Release, and DT or HT with a custom speed. Attempts on one map with different mods or speeds are compared separately. The accuracy prediction and fatigue leave out scores where a mod changed the windows. Maps are suggested for play without mods. Session averages do not tell mods apart.

## Shift and fatigue

**Column ranking.** A column's place is the difference between its accuracy and that of the other columns on the same notes, meaning the same pattern at the same speed. This shows that the finger is weaker, not that the column gets harder notes. A column is called weak if it is at least 1 percentage point behind and this holds from score to score. The reasons are listed with it: which misses, the shift and spread of presses, on which pattern and after which column it falls behind, and stray presses.

**Shift by column.** The average error of presses in a column is taken for each score, then averaged over the last 60 scores. A column is marked if the shift is at least 4 ms, does not look like chance and stands out against the other columns. The offset moves all columns at once, so advice about it uses only the calm sections of the last 20 scores, where neither speed nor a single finger spoils the picture. The direction is the same as in lazer's own hint: new offset = current offset − average error. The program remembers the global audio offset from lazer's settings: once you change it, the advice counts only the scores played after that and waits until there are 10 of them. It does not see changes of the offset in stable or of a single map's offset.

**Fatigue.** The accuracy of each map is compared with what is expected for its density and with the average of the same session. The program looks for the map number after which accuracy drops the most, then shuffles the maps within sessions 1000 times to see how often such a drop comes up by chance. Advice to take a break appears only if that is less than 5% of the time, and then it is also shown on the scores page while the session lasts. Abandoned maps are not included: they leave no replay.

## Dan estimate

The profile has a "7K dan estimate" section: an overall level, and jacks, tech, speed, stamina and hold notes separately. It is an estimate from ordinary maps, not a passed course.

- **Ladder.** The star ratings of the songs in Jinjin's 7K dan courses, from the [ryoon.moe](https://ryoon.moe/dans/7k/) catalogue, written down in `internal/web/dan.go`. The program does not open these sites when it runs.
- **Accuracy.** Recounted by the course rules: MAX and 300 are equal, with OD 8 windows (OD 5 for hold note maps).
- **Credit.** The pass mark of the courses themselves is 96%, or 95% for hold notes. A pass at the mark gives the full stars of the map, below it there is a deduction (92% costs 1.25 dans), below 91% (90% for hold notes) there is no credit, and above it there is an extra. The table is taken from Mania Tracker.
- **Level.** The average of the five best credits, one per map. The margin of error is the spread of the same calculation over 300 random sets of maps. The estimate never goes above what has been played.
- **Skills.** A map counts towards a skill if the skill is more pronounced in it than in 70% of library maps of the same difficulty. The jack rule recognises 14 of the 15 maps in 7K Regular Dan Jack Practice; there was nothing to check the other skills on.

The split by skill and the credit table come from [Mania Tracker](https://mania-tracker.com/dan-estimates); the code is our own.

## Replay player

The score page plays the replay: notes fall in the colours of a 7K skin, misses are crossed out, and while a key is down its column lights up in the colour of the judgement, with a line that shows the press from key down to key up. The last judgement is in the middle, and a scale of early and late presses is below the rings. The strip above is the accuracy over the whole map, with the misses and the problem spots highlighted: miss streaks, the break of the longest combo and the hardest sections. A legend below it names the marks, and pointing at one says what happened there. A click on a spot in the list, on the strip or on "Watch" under a picture jumps there; the list and the button start two seconds before the spot. Speed from 0.25×; Space is play and pause, the arrows move by a second. The song of the map plays along, slowed down or sped up with the notes; it is taken from the game's folder, in lazer through its database, which is only read. Maps whose sound is in the notes themselves have no song. Every press clicks, duller if it hit no note; the song and the presses have their own volume, and zero turns them off. The notes are circles or bars.

## Prism skills

For 6K, 7K and 8K the profile shows the skill rating of [Mania Tracker](https://mania-tracker.com): Chordstream, Bracket, Jack, Technical, Delay and LN, and an overall number, the average of the four strongest. The numbers come from Prism, the site's own calculator. It is written in Rust, so it is built into the program as a WebAssembly module and runs on this computer; nothing is sent to the site.

- **What counts.** The best play on every map and speed with a ScoreV2 accuracy above 90%, at most two speeds of one map.
- **What differs from the site.** Plays with Invert are not rated, and the site's check for maps passed by vibrating the keys is left out. The site can also have scores that are not on this computer.
- **By week.** Charts show the overall rating and every skill at the end of each week, from all the plays up to then, for the last 26 weeks. The rating adds plays up, so in the first weeks it also grows because maps pile up.
- **Updating Prism.** Change the commit in `internal/prism/wasm/build.sh`, run it (this takes Rust) and raise `analysis.Version`. An ordinary build takes no Rust.

## What to work on

The profile starts with advice, and every piece comes with the numbers behind it. First the offset if it is off, then what the scores prove: a weak column, the least accurate pattern and the speed it holds, presses that shift on dense sections, the map after which accuracy drops. Prism skills that are low for you come with maps from your library.

- **When a skill is low.** The skills have different scales, so each is compared with its usual share in the maps of your library. It is called a weakness only if at least ten maps of that skill went worse than expected for their difficulty; otherwise the page says it has hardly been played.
- **Which maps are suggested.** Only unplayed ones from your library that at 95% are worth no more than your strongest play.
- **What was checked and is fine** is listed under the advice, and so is what there is too little data for.

## Where miss streaks start

The score page marks the start of each streak (three or more misses with gaps of up to a second) and the break of the longest combo. For each place you can see the column and cause of the first miss, and what happened in the two seconds before it: the pattern, the map speeding up, presses drifting, accuracy dropping, a hold note in the hand. If there were no signs, it says so.

## How maps are chosen

1. Maps from your library on your main key count are taken, without those that already have a replay.
2. Prism, the calculator of Mania Tracker, rates how hard each map is at 95% accuracy. A line drawn through the maps of your last 60 scores shows how your accuracy falls as this rating grows, and gives a prediction for every other map. Maps harder than the hardest of those are dropped: a prediction there would be a guess.
3. Maps where the prediction is 0.5–4 percentage points below your average accuracy stay.
4. Those with the most notes in your weakest pattern come first. One difficulty per song, up to 12 maps in all.

The prediction is rough; its error on your own scores is written on the page. Prism does not rate 4K, 5K and 9K, and a line needs ten maps played without mods. Until then the prediction goes by density: the map is cut into sections of about 10 seconds, and each gets your average accuracy at that density. Density is less accurate and takes some hard maps for easy ones, and stars are less accurate too; this was checked on real scores.

## Running on Windows

Run `maniawatch.exe`: the page opens in the browser by itself, and an icon appears next to the clock (Windows may hide it under the arrow). A click on it opens the page, a right click gives the menu with Open and Quit. The file is not signed, so Windows may show a SmartScreen warning.

There is no console window: when started with a double click the program closes it at once and writes its log to `%APPDATA%\osu-mania-analyzer\maniawatch.log`. If something goes wrong, start it from a terminal (`.\maniawatch.exe` in PowerShell): it then stays in that window and logs there.

The program finds the folders by itself:

- **osu!lazer**: `%APPDATA%\osu`, or, if the data was moved, the folder named in `storage.ini` there.
- **osu!stable**: from the registry entry the game leaves, otherwise `%LOCALAPPDATA%\osu!`. Replays come from `Data\r`, maps from `Songs` or from the folder set in the game's settings (`BeatmapDirectory`).

If stable was not found, give the folder that contains `Songs` and `Data`:

```bat
maniawatch.exe -stable "D:\Games\osu!"
```

A score that is in both stable and lazer is shown once. The `-stable` flag works on other systems too, for example for stable under Wine.

## Running on a Mac

Start `./maniawatch` in a terminal. The page opens in the browser by itself; Ctrl+C in the terminal stops the program. There is no menu bar icon on a Mac. The first pass looks at every file in the storage, which can take a few minutes on an external drive. After that the program checks the folder every 30 seconds and analyses only new files. Finish a map, and half a minute later the breakdown is on the page.

macOS may ask once whether Terminal can read files on the external drive. Allow it.

## Data on an external drive

When the storage location is changed in lazer, the standard folder `~/Library/Application Support/osu` keeps a `storage.ini` file with a `FullPath = …` line. The program reads it and finds the folder on the external drive by itself. The folder it found is written on the page.

If it was not found, give the path by hand. It has to be the folder that contains `files`:

```sh
./maniawatch -data "/Volumes/DriveName/osu"
```

If the drive is disconnected, the page says so. There is no need to restart the program: once the drive is connected, it is picked up at the next check.

## Settings

| Flag | Variable | Default | What it is |
|---|---|---|---|
| `-data` | `OSU_DATA` | from `storage.ini` | lazer data folder (the one with `files`) |
| `-stable` | `OSU_STABLE` | found by itself on Windows | osu!stable folder (the one with `Songs` and `Data`) |
| `-db` | `MANIAWATCH_DB` | `~/Library/Application Support/osu-mania-analyzer/maniawatch.db`, on Windows `%APPDATA%\osu-mania-analyzer\maniawatch.db` | database with the results |
| `-addr` | `MANIAWATCH_ADDR` | `127.0.0.1:50500` | page address |
| `-interval` | | `30s` | how often to check the folder |
| `-lang` | `MANIAWATCH_LANG` | `en` | language of the page until it is switched there, and of the `analyze` command: `en` or `ru` |
| `-no-browser` | | off | do not open the page in the browser at start |
| `-player` | `OSU_PLAYER` | the player with the most scores | whose scores to show first |
| `-version` | | | print the version and exit |

If lazer has other people's replays (downloaded from a leaderboard, say), they are analysed too. The page then offers a choice of player, and shows the one with the most scores by default.

Other commands:

```sh
./maniawatch scan                        # one pass over the folder, then exit
./maniawatch analyze replay.osr map.osu  # analyse a pair of files and print the result
```

JSON with all scores for your own charts: http://127.0.0.1:50500/api/scores

## Starting at login

`contrib/com.maniawatch.plist` is a template for launchd. Put the full path to `maniawatch` in it, then:

```sh
cp contrib/com.maniawatch.plist ~/Library/LaunchAgents/
launchctl load ~/Library/LaunchAgents/com.maniawatch.plist
```

The log goes to `/tmp/maniawatch.log`. To turn it off: `launchctl unload ~/Library/LaunchAgents/com.maniawatch.plist`.

## How it works

lazer keeps everything in the `files` folder, under SHA-256 hashes and without extensions (`files/a/ab/ab12…`). The program opens each new file and tells what it is from the first bytes. A replay starts with an `.osr` header that has the MD5 of the map, and a map starts with the line `osu file format`. The MD5 of every map is computed, so a replay finds its map without lazer's database. If the map is not there yet, the score waits and is analysed when it appears.

The hit windows are taken from lazer: MAX at OD 0, 5 and 10, for example, is 22.4, 19.4 and 13.9 ms, rounded as `floor + 0.5`. The tail of a hold note is judged with windows 1.5 times wider, and if the hold was broken, the tail gives 50 at most.

**osu!stable.** Maps are in `Songs` under ordinary names, replays in `Data/r`. For a hold note stable gives one judgement, from the press and the sum of the press and release errors, and there are no late 50s. The rules are from the [osu! wiki](https://github.com/ppy/osu-wiki/blob/master/wiki/Gameplay/Judgement/osu%21mania/en.md). Two things are missing there and were derived from replays: a press earlier than the 100 window does not count (for an ordinary note inside the miss window it is a miss), and a release is accepted from the miss window on. On five real stable replays the recount differs from the game on 16 notes of 24,529; on the three with few or no hold notes, on 0, 0 and 2. There was nothing to check these two rules on except the same replays.

```
cmd/maniawatch     start-up, flags, browser, the Windows tray icon
internal/osr       reading .osr
internal/beatmap   reading .osu
internal/analysis  recounting judgements, statistics, the summary in words
internal/lang      the two languages: both texts sit next to each other in the code
internal/lazer     finding the lazer and stable folders, watching for files
internal/prism     Prism, the Mania Tracker calculator, as WebAssembly
internal/store     SQLite (pure Go, no cgo)
internal/web       the page, on chi
testdata           a replay and a map, AO-∞ [Hyper], for the tests
```

Tests: `go test ./...`. They check reading a replay, that the recount, stars and PP match the game, map selection, finding fatigue, shifts and weak columns on made-up data, that no page mixes the languages, and the whole way from a folder on an "external drive" through `storage.ini` to a finished analysis, including a map that appears later than its replay.

## Limitations

- Converts (maps from other modes) are not analysed; they are marked on the page.
- Stable scores have no separate release accuracy for hold notes, because there is one judgement. The Random mod from stable cannot be analysed: the layout is not recorded in the replay. Stable replays with ScoreV2 have not been checked.
- In about every fifth score one or two notes on the edge of a window get the neighbouring judgement: time in a replay is rounded to a millisecond.
- The ranked status of maps is known only from lazer's file. With stable alone it is not shown.
- Accuracy is counted as in lazer for all scores (MAX is worth slightly more than 300), so for stable scores it differs a little from what the game shows.
- The program cannot see scores that are not among the game's files.

## Building and releases

Go 1.26 or newer builds the program, nothing else is needed: `go build -o maniawatch ./cmd/maniawatch`, on Windows `go build -o maniawatch.exe ./cmd/maniawatch`.

`.github/workflows/release.yml` runs the tests on Windows, macOS and Linux on every push. A ready `maniawatch.exe` from the latest build is on that build's page in the Actions tab, under Artifacts.

To release: set `version` in `cmd/maniawatch/main.go`, add a section with that number to `CHANGELOG.md`, and push a tag like `v0.0.1`. The build checks that the three agree, makes the programs for all systems and publishes them with the text of that section. Versions below 1.0 are marked as pre-releases.
