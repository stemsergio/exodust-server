# Exodust — Gameplay: saving, interactions, scripts, travel, stats, effects and items (plan step 22)

> **Authorship**: written by Claude on 2026-12-28, in the chat Game Design Implementation, on
> Sergio's request that day: build the game design's base so that the game can be made from the
> editor ("the interactions between entities and the physics, stats and scripts" that result from
> them, the first script being a change of map, set off by doors and teleports he places in the
> editor), and save the game almost at once for everyone ("very important": "as a player I don't
> want to lose a rare drop because my internet shut down one second after I got it"). The review,
> the order and the options were Claude's. Later that day Sergio chose (section "Decided"): Claude's
> recommendations for A to G, with travel never reloading the page (D) and saving modelled on what
> AAA MMOs do or better (F, Claude's research); and his own designs for stats (H: in the database
> and in code, growing like Skyrim's skills crossed with Pokémon's effort values), loot (I:
> attached to the mob, by aggro and damage, on a countdown) and death (J: half the carried gold
> lost, half to the bank; a bag of slots). Where his words leave room, the readings are Claude's,
> marked "to confirm". The game's rules are Sergio's; the chat Game Design keeps them in
> `GameDesign/` in the OneDrive folder. Later on 2026-12-28 Sergio added runs ("K" below: accounts
> don't own characters, they have runs, each with its own party, gold and progress), confirmed the
> loot's reading, and made the gold lost on death lootable ("J"); Claude moved parts 1 and 2 onto
> runs the same day, then built parts 5 to 7 ("How parts 5 to 7 were built": Claude's defaults).
> Later still that day Sergio split the gold lost on death in thirds, closed a player's dropped
> gold to him and his faction (J), and added WarTokens (L), a bonus for the smaller faction online
> (M) and instant loot for later (N); Claude built J to M the same day, before Sergio's months away
> (a new side job). That night Sergio wrote and applied the migration (`gamebasis`), committed both
> repos and asked for a final check for unsolved issues: "Final check" below, by Claude.

## Where it stands

| Part | What | Status |
|---|---|---|
| 1. Characters in play | step 21's game-server half: each player plays the character its token names | written 2026-12-28 (Claude): go vet; Go tests written, not run; not run in a browser |
| 2. Saving | almost at once, whatever happens to the player's connection or to the server | written 2026-12-28 (Claude): the journal, the results, play sessions, states saved and restored; go vet, exodustWeb builds (a scratch copy); Go tests written, not run; waits for Sergio's migration |
| 3. Interactions | areas and zones that notice who comes and goes; E to interact | written 2026-12-28 (Claude): protocol 11, the prompt and the phone's Interact button; go vet, JS parses; Go tests written, not run |
| 4. Scripts and travel | "when, who, do" on the things of a map; doors and teleports to other maps | written 2026-12-28 (Claude): scripts in sim, copies of maps by kind, travel by reconnecting, the editors' Scripts sections; go vet, JS parses, exodustWeb builds; Go tests written, not run |
| 5. Stats | the stats table, each prefab's base, growth by use and by defeat, the bars on screen | written 2026-12-28 (Claude): the Stats list (seeded), prefabs' Stats, sim's Stats component, your bars on screen (protocol 12); growth not yet (it waits for the events that train stats: attacks, sprinting) |
| 6. Effects, health and death | the effects core (plan step 13), death with its gold rule, impact damage (physics M7), the damage ledger | written 2026-12-28 (Claude): the Effects list, scripts' "apply effect", instant, timed, infinite and repeating effects, statuses ("stunned" stops a body), death, respawn after 5 s, the dropped gold, impact damage, the ledger |
| 7. Items, gold and loot | a bag of slots, gold carried and banked, loot on the mob's body | written 2026-12-28 (Claude): the Items list, prefabs' Loot, pools that open by share over 25 s then 15 s for anyone, chests, the bag (saved as facts), your bag and gold on screen; later that day the thirds, WarTokens and the faction bonus (J, L, M); using consumables on keys 1 to 4 not yet |

**Sergio's one migration, done on 2026-12-28 as `gamebasis`** (the models: `Run.cs`,
`PartyCharacter.cs`, `AppliedResult.cs`, `UserProgress.cs`, `ApplicationDbContext.cs`):
- Step 21's: tables `Powers` and `GameSettings`; columns `Maps.Kind` and `Maps.StoryOrder`.
- Runs (since 2026-12-28): table `Runs` (`UserId`, cascade with the account; `Name`; `Gold`;
  `BankGold`; `WarTokens`, a `bigint`; `Faction`, a `tinyint`, 0 for none; `PlaySession`, a
  GUID, null; `State`, text, null; `StateUpdatedAtUtc`, null; the dates); table `Characters` per run (`RunId`, cascade with the run; `Prefab`; `HiddenLevel`;
  `PartyOrder`; the dates); column `UserProgress.ActiveRunId` (null, set to null when the run is
  deleted, a concurrency token).
- Saving: table `AppliedResults` (`Id`, a GUID, the key; `RunId`; `AppliedAtUtc`, indexed).
- Parts 5 to 7: tables `Stats`, `Effects` and `Items` (each: `Name`, unique; `Revision`, a
  concurrency token; `Content`; the dates; `Models/GameplayDocuments.cs`), and `RunItems` (`Id`, a
  GUID, the key; `RunId`, cascade with the run; `Item`; `Count`; `Slot`; `CreatedAtUtc`).

Sergio wrote it that night (`Migrations/20261229033034_gamebasis.cs`); Claude's final check found
it matches the models, with one path for deletions into `UserProgress` (SQL Server refuses two).

## The code before step 22 (Claude's review, 2026-12-28)

- **Nothing was saved.** A Character lived only in its instance's memory, and for 60 s after its
  player's last tab closed (`sim.ReconnectTicks`); the game server never reported to exodustWeb.
  So a player whose internet drops lost nothing while the server ran: what lost things was the
  server's side (that minute running out, a map saved in the editor, a crash, a restart).
- **Players spawned as `character`**: the token's `character` claim and
  `/internal/characters/{id}` (step 21) existed, and the server read neither.
- **The tick's phase 4, "contacts → game rules", was empty**; physics already reported a zone's
  overlaps as contacts that push nothing. Map areas were kept and unused (known bug 9).
- **No interact key; one instance per realm**; no stats, health, effects, items or inventory.

## The plan

Each part is built through every layer it needs (sim, the game server, exodustWeb's documents,
internal API and editors, the browser), with Go tests for Sergio to run, and ends in something to
try. Saving comes second, right after the server knows who plays, so everything after it is saved
from the day it exists.

### 1. Characters in play

- The server reads the token's `run` and `session` (until 2026-12-28's runs: `character`), fetches
  the run's sheet (`GET /internal/runs/{id}`: its party, gold and saved state), checks that its
  account is the token's, and the player spawns as its party's leader, the first of its party
  (`Join` names the prefab; the world map's answer already carries every playable prefab). With no
  claim (the load bot, an account with no run) it spawns `character`, as before, and nothing of it
  is saved.
- If exodustWeb can't give the sheet, the tab is closed with code 4005 ("your character can't be
  loaded: trying again") and the page tries again in 5 s, rather than playing a character that
  couldn't be saved (Claude's default).
- **Try it:** in the game maker's Settings, give new runs the `guard` (it can be played); start a
  new run from the game page's Runs button: you play it.

### 2. Saving

- The first thing saved is **where each run is**: its leader's map, position and facing. It comes
  back there after closing the browser for an hour, after a map saved in the editor, or after a
  server restart (Ctrl+C saves everyone first). Parts 5 to 7 add bars, effects, growth, items
  and gold to the same path. How it works: "F" below.
- exodustWeb: `POST /internal/results` (with the shared key), the sheet's saved state, play
  sessions opened with each token, all per run (Sergio writes the migration, above).
- **Try it:** walk somewhere, stop the server (Ctrl+C) and start it again, reconnect: you are
  there.

### 3. Interactions

- **The tick's events**: who **entered** and **left** each area and each zone entity, and who
  **interacted** with what, kept in the state for that tick, always in the same order. Bug 9's
  first option (`MAPS.md`): who is inside each area is kept in the state, and the events are
  worked out from what changed; zone entities the same way, from the overlaps physics reports.
  Something is inside when its origin, under its middle, is; only driven entities (Characters and
  NPCs) count (Claude's defaults in `MAPS.md`).
- **E interacts** (`controls-powers-and-progression.md`): a new key. Pressed on the ground, it
  reaches the nearest interactable entity within reach in front of the body. A prefab gets an
  **Interactable** section: the prompt players read ("Open", "Enter") and its reach; a placed
  entity can switch it off. The browser shows "E Open" when one is in reach (the welcome gives
  each prefab's prompt and reach); a phone gets an Interact button. Protocol version 11.

### 4. Scripts and travel

- A **script** is a world rule configured from data (`ARCHITECTURE.md` section 10): **when**
  something happens to a thing, **who** may set it off, **if** (conditions, later), **do** its
  actions in order. It runs inside the tick, deterministic. A door and a teleport in a map:

  ```json
  "entities":[{"prefab":"cave-door","x":10,"y":5,"z":0,"heading":180,
               "scripts":[{"when":"interact","do":[{"travel":{"map":12,"arrival":"from-town"}}]}]}],
  "areas":[{"name":"portal","kind":"trigger","shape":"circle","x":0,"y":0,"radius":1.5,
            "scripts":[{"when":"enter","who":"players","do":[{"travel":{"map":"next-story"}}]}]}]
  ```

- Events: `enter`, `leave`, `interact`. Who: `players` (the default), `npcs`, `anyone`. First
  action: **travel**, to a map (chosen by name in the editor, kept by its id, since maps can be
  renamed), arriving in one of its areas of kind spawn (which gain an optional facing), or at its
  spawn points; with no map, to this one: a teleport. `"next-story"` is the story map with the
  smallest number above this one's (from a map that is not a story map, the first story map),
  found when the traveller arrives. Only players' Characters travel to another map.
- A prefab may give its entities default scripts; a placed entity's own scripts replace them.
  Placed entities gain an optional name, unique in the map, for scripts that will reach other
  things (a lever and its door).
- The map and prefab editors get a Scripts section; exodustWeb checks scripts when a map or a
  prefab is saved (the map and its arrival exist) and refuses to delete a map that a script
  travels to (`ContentReferences`).
- The game server loads any map (`GET /internal/maps/{id}`, answered like the world map, with its
  kind), opens a copy of it when someone goes there (E below), closes it once its last Character
  is gone, and sends each player where it goes (D below). New players start in the starting map,
  which takes effect then.
- **Try it:** place a door (a prefab with a prompt) with a script to another map, press E by it,
  close the browser, come back: you are in the other map.

### 5. Stats (H below)

- The stats table, its game maker pages, each prefab's base values (a Stats section), a
  character's growth saved as facts, the Stats component in sim, and your bars on screen (others'
  health over their heads: a byte in snapshots). Weight is the body's mass.

### 6. Effects, health and death (J below)

- **The effects core** (plan step 13, in the shape of Unreal's Gameplay Ability System, decided on
  2026-12-10): effects in a game maker list (an `Effects` table, Sergio's migration), each
  instant, lasting a time or until removed, maybe repeating (damage over time), changing stats
  (add, multiply, override, in Unreal's order), giving statuses as tags (stunned, slowed,
  burning), stacking by its own rule. Scripts gain "apply effect": a fire field burns whoever
  enters it, a fountain heals. Perks, passive skills, buffs and gear bonuses are all effects.
- **Health, death and the damage ledger** (known bug 19): HP at 0 is death, an event scripts can
  use (`"when":"death"`); snapshots say who is dead (a state, never an animation). Every entity
  that can be hurt keeps who hurt it, how much and who was first: loot reads it now, aggro and the
  ghost rule later.
- **Impact damage** (physics M7, `physics/PHYSICS.md` 2.11): falls and slams hurt by the change of
  speed beyond a safe one (8 m/s: a fall of 3.3 m); the lighter body changes speed more.

### 7. Items, gold and loot (I and J below)

- **Items** in a game maker list (an `Items` table, Sergio's migration): what players read, kind,
  max stack, rarity, model, and what using one does (an effect). **A bag of slots per run, saved
  at once**: every change of a stack is one fact naming the stack by its id, so a rare item is
  never lost nor duplicated. (The bag shows it at once; a crash in the few milliseconds before the
  journal's flush would lose it: Claude's first plan, showing it only once flushed, is not built.)
- Loot tables on prefabs and placed entities, rolled with the server's die (deterministic, like
  the jump's); loot attached to the body; scripts gain "give item" and "roll loot". Keys 1 to 4 use
  favourite consumables; the browser gets the bag, the gold and the 1-to-4 bar.

After step 22, the plan's next steps: states in snapshots (14), the first abilities and
projectiles (15), the powers on their keys, aggro and factions (below), NPCs that chase (known
bugs 10, 14 and 17), spawners (15).

## Decided (Sergio, 2026-12-28)

**A. Which chat builds it: this chat, end to end** (Claude's recommendation): sim, the server,
exodustWeb's documents, internal API, game maker pages and editor sections, and the browser's keys
and screen, for these parts; and step 21's game-server half. It touches files of Game Editor (the
editors) and Three.js ART (`wwwroot/game/`) with new sections and small scoped edits, never their
art. Weighed: splitting each part across the chats' roles.

**B. Scripts are data** (Claude's recommendation): when, who, if and do, from a fixed vocabulary
the engine knows, edited as forms, like Source's entity inputs and outputs or Warcraft III's
triggers; deterministic and safe, and each new kind of event or action is Go code plus a field in
the editor. Weighed: an embedded language (Lua) in the tick; node graphs (Unreal's Blueprints),
which can come later on top.

**C. Scripts live on what sets them off** (Claude's recommendation): each placed entity and area
has its own, and a prefab gives defaults a placement replaces. Weighed: one list per map
(Warcraft III's); prefabs only.

**D. Travel by reconnecting, never reloading the page** (Claude's recommendation; Sergio: "as long
as you don't refresh the tab"): the server keeps where the player goes and saves it, then closes
the tab's connection with code 4004; the page opens a new connection at once, as it does after a
map change, and arrives there. The page itself, its models and its settings stay: only the
connection is renewed. One way in for every arrival (connecting, reconnecting, travel, a map
change), as MMOs hand a player from one server to another, so maps can later run in other
processes with travel unchanged. Weighed: moving the tab between instances inside the server.

**E. Which copy of a map a traveller lands in: by the map's kind** (Claude's recommendation): World
maps are shared (the realm's world map is its open world); Story and Instance maps get a copy per
player (per party later; `stats-and-party.md` keeps the story isolated); PvP and Custom maps are
shared, one copy per map. A player connecting appears where it was saved; a new character in the
starting map; and if a map is gone or fails to load, in the realm's open world (Claude's defaults).
Weighed: one shared copy per map; everything private but World.

**F. Saving: copied from AAA MMOs where they do well, better where they don't** (Sergio: "check how
AAA MMORPGs do it and copy them or come out with a better implementation if you can"). Claude's
research that day:
- WoW-style servers save each character every so often, on logout and on a few events: TrinityCore,
  an open source WoW server, saves every 15 minutes by default, plus trades and mail. A crash rolls
  back what happened since, and saving the two halves of an item's move apart is how its items
  get duplicated.
- EVE Online keeps the whole game in its SQL Server database, written through stored procedures as
  things happen.
- The research on MMO persistence (Zhang, Kemme and Denault, 2008; Cao and others, 2009) writes
  critical events (items, money) synchronously and atomically and batches movement; it recovers
  from a checkpoint plus a log; and it counts one item in two places as a correctness failure.

What Exodust does (Claude's design, recommended and chosen), and where it improves on them:
- **Facts and states.** A result is a fact (an item taken or used, gold, growth, a story map
  reached), always applied, in order, exactly once; or a state (where a character is, its bars and
  effects), the newest winning. Items and gold are facts and never part of a state, so no save of a
  state can lose or duplicate one. Every move of an item is one fact, applied in one transaction:
  never two halves.
- **Critical events durable in milliseconds, without the database in the tick** (better than both:
  WoW loses minutes, EVE waits on its database). sim's results go to a journal on the game
  server's disk, flushed once per tick with whatever that tick made (the log of the research), then
  to exodustWeb one batch at a time; exodustWeb applies a batch in one transaction and keeps the
  ids it applied, so a batch sent twice (after a crash, a timeout) changes nothing the second time.
  An item shows in the bag only once it is on the journal's disk.
- **States** are saved when a character travels, when its last tab closes, when it is removed
  after the 60 s, every 10 s while it plays (spread over the ticks), and for everyone before a map
  reloads or the server stops. A crash loses at most 10 s of walking, never an item.
- **The journal**: `JOURNAL_DIR`, by default `%LOCALAPPDATA%\Exodust\journal` (the folder of the
  model store's default), one file per realm, lines of JSON; on start, the server first sends what
  exodustWeb never confirmed. Without exodustWeb it keeps playing and journaling, retrying every few
  seconds.
Weighed: the same without a journal (lost if the server dies before exodustWeb confirms); periodic
saves only (WoW's rollbacks); the game server writing the database itself.

**G. One character in one place: play sessions** (Claude's recommendation): each token opens a new
session for its character, and the newest wins. States from an older session are refused, and the
server that sent them closes that tab ("opened elsewhere", 4000); facts always count. Weighed:
refusing a second login while one plays; nothing.

**H. Stats: in the database and in code, growing like Skyrim crossed with Pokémon** (Sergio: "I
thought it was going to be DB and code; base stats leveling like Skyrim x Pokémon EVs; the
perks, buffs, passive skills, bonuses, I don't know"). Claude's design on that, to confirm:
- **A `Stats` table in the game maker**, like `Powers` (Sergio's migration): each stat a document:
  its name (never changing: effects, powers and items name it), what players read, a description,
  attribute or resource bar (a value under a maximum), shown or hidden, its range, and how it
  grows. Seeded from `stats-and-party.md`: Weight, Strength, Agility, Aero, Special defense,
  Expertise, Regeneration, Level; HP, Stamina, Fuel and Venom as bars. Code gives meaning to the
  ones it knows by name (`hp`, `stamina`, `fuel`, `venom`, `weight` as the body's mass, `level`);
  the rest mean what effects, powers and items make of them.
- **A value has three layers**, as in Pokémon's formula and Unreal's attributes:
  1. **The species' base**: the prefab's Stats section, as a Pokémon species has base stats.
  2. **Growth**, points a character earns per stat, saved as facts:
     - **by use**, like Skyrim's skills: doing what trains a stat raises it. Claude's first list:
       taking hits trains HP, sprinting Stamina, physical damage dealt Strength, landing jumps and
       dodging Agility, being knocked flying and bracing Aero, critical hits Expertise, shrugging
       off statuses Regeneration, burning fuel Fuel. Each stat's document says how much.
     - **by defeat**, like Pokémon's effort values: each prefab yields points in some stats when
       defeated (a guard: Strength), shared among those who fought it by damage, as its loot is.
     - **with caps**, like effort values (252 a stat, 510 in all): a cap per stat in its document,
       a cap for all of a character's points in a setting, so a character specializes; every so
       many points (per stat) add 1 to its value.
  3. **Modifiers**: perks, passive skills, buffs and gear bonuses are all effects of the effects
     core (part 6). A buff ends; a passive skill never ends; a perk is a passive a character
     unlocks (Skyrim's perk trees); gear's bonus lasts while it is worn.
- **Level is worked out from all of a character's growth**, on a curve that flattens (Sergio's
  sketch: "no level, only stats; level is a stat"), the curve a setting; matchmaking's weighted
  sum of stats will read it later.
- The hidden level of step 21 keeps multiplying powers only: like a Pokémon's individual values,
  it differs between two characters of one species.
Weighed (Claude's first options): a settings document; a table; code only.

**I. Loot: attached to the mob's body, by aggro and damage, on a countdown** (Sergio's design):
- When an NPC dies, its loot (rolled from its loot table with the server's die) stays on its
  body, a corpse looted with E.
- Each fighter's share: the first to get its aggro gets 50 %, and the other 50 % is split by the
  damage each dealt, the first one included. Until aggro exists, the first is the first to hurt
  it (Claude's reading).
- From the death, a bar counts down from 50 to 0 over 25 s; whoever's share is at or above it may
  loot (the first at once, one with 10 % after 20 s); at 25 s every fighter may; then 15 s of
  public loot, for anyone; then the body goes (Claude's default).
- One pool that opens at a different time for each player, by first hit and share of the damage
  (Sergio confirmed this reading later that day); first come among those it has opened to. E
  takes everything you may take and can carry, and the rest stays. A chest works the same, the one
  who opens it first counting as its first (Claude's default).

**J. Death, gold and the bag** (Sergio's design):
- On death the carried gold goes in thirds (Sergio, later on 2026-12-28; it replaces "half lost,
  half to the bank", then "half looted"): **a third lies where the player fell, as loot** under the
  loot's rules (I), **a third is lost, a third goes to the run's bank**, a secure balance. Neither
  the player nor his faction may take his dropped gold (Sergio), even once it is open to anyone.
  Spending takes carried gold first, then the bank's. The bank is the run's, as all its gold is
  (K). What doesn't divide by three goes to the bank (Claude's default: 11 gold is 3 dropped, 3
  lost, 5 banked).
- Back after 5 s at the map's spawn point, bars full, effects gone, items kept (Claude's
  recommendation).
- **The bag has slots**, and each item has a max stack; items have no weight (Sergio). Claude's
  default: 30 slots; a full bag leaves the rest where it was.

**K. Runs** (Sergio, later on 2026-12-28: "accounts don't have characters, they have runs, not
duplicable; each run adds characters to its party as the story progresses; gold and progress are
per run; the most runs per account a setting of mine"):
- An account has runs (`Run`): playthroughs that are never copied, each with its own party (its
  characters, `PartyCharacter`, in order: the first is the one its player controls), its gold and
  bank, its saved place and later its bag and its story progress. The story adds characters to a
  run's party (a script action, later).
- The most runs an account may have is a setting (Claude's reading of "my superuser general
  options": the game maker's Settings page, its Runs section, with what each new run starts with;
  3 by default, Claude's).
- The game page's Runs button lists them: play one, start another (up to the most), delete one
  (asked first; it can't be undone). An account starts its first run the first time it enters the
  game. Choosing a run reloads the page: a run is like a save (travel never reloads it).
- The token names the run, the game server reads the run's sheet, play sessions and saves are per
  run, and the first character of its party is the body the player drives.

**L. WarTokens** (Sergio, later on 2026-12-28: "another currency, let's call it WarToken or
something", never transferable between runs or accounts, and subject to the factions' balance, M):
- A currency of each run's own (`Runs.WarTokens`): never dropped on death, never in a lootable
  bag, never traded. Prefabs' Loot drops them like gold (a least and a most), and the "you"
  message shows them.
- Readings to confirm (Claude): they come only from loot today, and are never lost; what they buy
  and how a battleground or a PvP kill gives them come with those.

**M. The smaller faction online gets a bonus** (Sergio, later on 2026-12-28: "proportionally to
the difference, up to 2x at an 80-20 imbalance"):
- On the gold and WarTokens a player takes as loot. With two factions: 1 + (the difference in
  points) / 60, so 50-50 none, 65-35 1.5x, 80-20 and beyond 2x, the larger faction none. With
  more factions (Claude's reading, to confirm): by how far a faction's share falls below an even
  share, over 0.6 of it (the same at two). Online means in the realm, its 60 s of reconnecting
  included; players of no faction count for none.
- Built (Claude): `sim.FactionBonus`, the realm counting who is online by faction and handing the
  bonuses to its instances (a `Balance` input), the run's faction on its sheet. Readings to
  confirm: the bonus makes the extra (it isn't taken from anyone), and it counts on chests' gold
  and on a player's dropped gold too.

**N. Instant loot: later, not now** (Sergio, later on 2026-12-28: "we will make loot instant
eventually, before people make an add-on for it"). Claude's reading, to confirm: the game gives
each player what he may take as soon as he may, with no E to press, so a script that presses E
the moment the bar allows gains nothing; how one pool is split then is to decide.

**Aggro and factions: later, prepared now** (Sergio):
- The widely used way is WoW's threat table: each NPC keeps a threat value per enemy (damage times
  a threat factor; healing adds threat too), attacks the highest, and changes target only when
  another passes 110 % of the current one's threat in melee, 130 % at range: the buffer Sergio
  described. His idea, damage times an aggro factor, is that; making a player deal less damage
  while being attacked would make tanking rotate, and the buffer keeps NPCs from flickering
  between targets.
- Prepared in step 22: the damage ledger (part 6) with who hit first, which threat will read; a
  run's faction (`Runs.Faction`, 0 for none until factions exist: a character's choice once the
  main story ends, as Sergio plans, all players starting in the same town), carried to its body
  (`Control.Faction`), which the dropped gold's lock (J) and the bonus (M) read.
- Not built: who may hurt whom (Claude's plan: one function, "players and NPCs are enemies;
  players hurt players only in PvP maps", that damage, loot and aggro all call). Nothing a player
  does hurts another yet, so it comes with attacks (plan step 15).

## How parts 5 to 7 were built (2026-12-28, Claude's defaults, to confirm)

- **The game maker's stats, effects and items are edited as JSON**, their fields described beside
  the box and checked by the server on saving (`GameDocumentsController`): one editor for the three
  lists; forms can come later. Stats are seeded from `stats-and-party.md` (`DbInitializer`).
- **What has stats**: a prefab that sets any, or has a Control (whatever is driven may fight). Bars
  start full; weight is the body's mass (an effect on weight doesn't change the mass yet).
- **Effects** live in sim as an array per entity (16 at most); a repeating one first repeats a
  period after it was applied. A script's effect is the world's: its damage counts for no one's
  share. A player's Character comes back after 5 s at a spawn point, bars full, effects gone.
- **Impact damage**: 1 HP per (m/s)² beyond 8 m/s (a 10 m fall: about 36 HP).
- **Loot**: a pool holds 32 stacks; it opens to its first hitter at once, to others as the bar falls
  (25 s), to anyone for 15 s more, then the body (or the bag on the ground) goes. A chest rolls
  its table when first opened, its opener counting as its only fighter, and stays (once per copy
  of the map). A player's dropped gold lies in a bag on the ground, the built-in prefab `loot-bag`,
  drawn as the model `loot-bag` (a placeholder box until there is one), closed to him and his
  faction (J).
- **Protocol 12**: the welcome lists the stats and items; a "you" message (ten times a second, when
  it changed) carries your stats, bars, statuses, bag and gold; state 3 is dead, and a dead body is
  looted with E ("Loot").
- **Not yet**: growth (by use and by defeat), using consumables on keys 1 to 4, others' health over
  their heads, a death clip (the chat Three.js ART's), and attacks (plan step 15), without which
  only chests, the world (scripts' effects, falls) and PvP's dropped gold give loot.

## Final check (2026-12-28, Claude, at Sergio's request)

After Sergio's migration, a review of all of step 22: the migration against the models, saving,
connections and travel, sim's scripts, effects, death and loot, exodustWeb's lists and API, and
the browser. Go vet passes, exodustWeb builds, the browser's scripts parse; the Go tests (the new
ones included) are written and not run, and nothing has run in a browser.

Fixed:
- **A save that would have held up every save.** A bag slot emptied (nothing does it yet:
  consumables will) is a result whose item has no name, which exodustWeb refused, and the game
  server sends a refused batch again forever. exodustWeb now takes it, and skips, with a warning,
  a stack that holds something but names no item.
- **Loot taken just before a door.** The new map read the bag from exodustWeb, which may not have
  saved the last loot yet (while saving retries after a hiccup, for instance): the loot vanished
  from the bag until the next load, and new loot could take its slot and hide one stack behind
  the other for good. Now the realm keeps the bag each run's Character left an instance with
  (a travel, a map reloading, its 60 s running out) for 2 minutes, as it keeps states, and reads
  it first; and a bag read from exodustWeb sends a stack whose slot is taken to the first free one.
- **Deleting an item players hold** made it vanish from their bags: the game maker now refuses,
  as it does for items prefabs drop.
- **A dead body set scripts off**: a dead player's body sliding through a door travelled, and came
  back to life on the other map. The dead set nothing off now.
- **Stopping the server** still took connections, and one arriving then knocked on the closed
  world forever: the server stops taking them first, then saves everyone.
- **The browser** showed "E Loot" over dead players' bodies (their gold lies in the bag beside
  them) and prompts while dead: "Loot" is now only over bodies no player drives, and none while
  dead.

Left, written down for later (none breaks the game today):
- Two realms saving one run's gold at the same moment could lose one change (exodustWeb reads,
  adds and writes it). Only with several realms; a row version on `Runs` (a migration) or one
  atomic update fixes it.
- `AppliedResults` grows forever; its index on `AppliedAtUtc` is there for a cleanup (results more
  than a week old can never be sent again).
- The kept bag and state assume one realm: a run played in another within 2 minutes comes back
  with the older one on screen (nothing saved is lost; the next load is right).
- A dead NPC that drops nothing still shows "Loot" (the welcome doesn't say which prefabs drop
  loot); a body whose loot isn't open to you yet shows it too.
- Areas are columns: a player on a bridge over a door's area sets it off.
- A placed entity can't turn its prefab's scripts off: none of its own means its prefab's.

## Claude's defaults inside the plan (to confirm)

- Interact: a reach of 2 m by default, origin to origin; in front is within 60° either side of
  where the body faces; the nearest wins, ties by entity number; never in the air (the jump is
  committed). E attacks once there is an attack and nothing to interact with.
- Arrival: the middle of the arrival area, facing its facing or as the body faced; a free spot
  inside it comes with spawn areas (known bug 15). Two travellers arriving at once are pushed apart
  by physics.
- A saved position is used again if the body fits there (nothing solid in its box); otherwise the
  map's spawn points (the map may have been edited since).
- Keys are two bytes inside sim: interact now; Shift, the powers and the consumables later.
- A travel's destination is kept in memory for 2 minutes for its player's next connection, and
  saved as its state, so a crash in between still lands it there.

## Game rules to confirm (for the chat Game Design to write into `GameDesign/`)

- The loot (I), death, gold and the bag (J), WarTokens (L), the factions' bonus (M), instant loot
  (N) and the stats' growth (H), as decided above.
- Chests: once per player (saved) or full again in each new copy of the map.
- What each stat does (`stats-and-party.md`'s "to confirm"); the level's curve.
