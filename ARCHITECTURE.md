# Exodust — Architecture

> **Authorship**
> - Text: Claude, 2026-12-04 (plan step 1); M0's status in sections 9 and 12 updated by Claude the
>   same day (plan step 2), the "Today" marks of sections 2, 4, 5, 8, 9 and 11 (plan step 3), and
>   of sections 6, 7 and 9 with two rows of the decision log (plan step 4); on 2026-12-05, the
>   Mover and the yaw in section 4, protocol v3 in section 11 and the step 5 defaults (plan step 5);
>   the same day, the game maker in sections 1, 2, 5 and 7 and the step 6 defaults (plan step 6),
>   and the brains in section 10 with three rows of the decision log and the step 7 defaults (plan
>   step 7); the step 8 defaults (plan step 8); the network at scale in sections 3, 11 and 12, four
>   rows of the decision log and the step 9 defaults (plan step 9); on 2026-12-06, model names in
>   sections 2, 4, 5 and 13, and later that day pieces, the game maker's models and protocol v5 in
>   sections 2, 5, 7, 9, 11 and 13 (leak 2 of Claude's review that day, built on Sergio's choices
>   of that day); the same day, the product in English in section 13 (Sergio's decision); on
>   2026-12-09, the "Today" marks of sections 5, 9, 10 and 11 (Sergio's first run: he edited a map
>   and played it) and the game page and map editor in sections 5 and 13 (Sergio's requests that
>   day, Claude's layout); on 2026-12-10, the committed jump and the new order of the plan in
>   section 13 (Sergio's decisions that day, after Claude's research on skills, buffs and jumps),
>   and later that day protocol v6 in section 11 (plan step 12, written by Claude); on 2026-12-11,
>   writing the fixes of exodustWeb's known bugs 1 to 6 (Sergio's reports that day, in
>   `KNOWN_BUGS.md`): the endless walls in section 7, the game maker's page in section 5, protocol
>   v7 in section 11, and their rows of the decision log and defaults in section 13; the options
>   for map documents version 3 went to `MAPS.md`, for Sergio to choose. Later that day, once
>   Sergio chose the layered grid: map documents version 3 in sections 2, 5, 7 and 9, protocol v8
>   in section 11, and their rows of the decision log and defaults in section 13. Then the landing
>   styles of known bug 21 (Sergio asked for both, Classic and Dynamic, to test): protocol v9 in
>   section 11, and its row of the decision log and defaults in section 13. On 2026-12-15, Sergio's
>   decision that the grid stays in the map editor (the built map) in section 5 and the decision
>   log; Claude's review of the code against it, and the options, in `MAPS.md`. Later that day,
>   once Sergio chose convex solids first, the built map as written in sections 2, 5, 7, 9 and 11,
>   a row of the decision log and its defaults in section 13; then half cells (Sergio: go on with
>   the diagonals) in section 5 and their defaults in section 13. On 2026-12-23, the first
>   animation (Sergio asked for Keshin's run in the game and the wiki): animations in section 5,
>   with where clips live and their names (settled by Claude once Sergio said each playable will
>   have about a dozen), and two rows of the decision log and defaults in section 13. The same
>   day, in the chat Game Editor, plan step 21's game maker part: powers, characters and the
>   game's settings in sections 2 and 5, four rows of the decision log (Sergio's choices that day,
>   on Claude's options) and their defaults in section 13.
>   On 2026-12-28, in the chat Game Design Implementation, ten rows of the decision log for plan
>   step 22 (Sergio's choices that day, and Claude's defaults for parts 5 to 7; the design is in
>   `GAMEPLAY.md`), and runs in section 5.
> - Decisions: each section says who proposed what and who decided it; section 13 lists them all
>   with dates. Since 2026-12-04 Sergio is the architect and chooses; Claude proposes options with
>   pros, cons and a recommendation, and writes the code.

How the game is put together: the programs, the words we use, how an instance runs a tick, and the
contracts between the pieces. It describes the **target**. What exists already is marked
**Today**; the rest names the plan step that builds it (the plan of 2026-12-04, kept in the code
folder's `CLAUDE.md`).

Each definition lives in one place: coordinates and angles in `COORDINATES.md`; physics math, costs
and milestones in `physics/PHYSICS.md`; combat rules in `GameDesign/core-combat.md` (OneDrive).

## 1. Programs

| Program | Owns |
|---|---|
| **exodustWeb** (ASP.NET Core) | Accounts, login, the database, the game maker (the map and prefab editors), the browser game's files |
| **exodust-server** (Go) | The live world. One process per realm; inside it, one loop per instance |
| **The browser game** (Three.js, in exodustWeb's `wwwroot/game/`) | Nothing. It sends inputs and draws snapshots |

1. The player logs in to exodustWeb and gets a short-lived signed token.
2. The browser opens a WebSocket to the realm's game server, shows the token, then sends inputs.
3. The game server ticks 30 times a second and sends snapshots back.
4. The game server reads maps, with the prefabs they use, from exodustWeb's internal API with a
   shared key, and will report results there. It never touches the database.

## 2. Words

Standard English game-engine words (Sergio asked for them on 2026-12-04; the choice of words is
Claude's).

| Word | Meaning |
|---|---|
| **Realm** | A world, WoW style. One game-server process runs one realm |
| **Map** | A level's design document, made in exodustWeb's map editor: a grid of floor cells (the walls come from it), spawn points and placed entities (since step 6), pieces (since 2026-12-06); since version 3 (2026-12-11, `MAPS.md`) each cell's level, wall runs and areas; later, diagonal half cells, ramps and wall types. Since 2026-12-15 the game plays it **built** (`MAPS.md`, "The built map"): exodustWeb turns it into world geometry, solids, and the server and browsers never see a cell |
| **Instance** | One running copy of a map, with its own loop, state and players. A realm has one open-world instance; dungeons, events and matches will be more |
| **Prefab** | A template for entities (Unity's word; a scene in Godot): which components, their starting values, and the name of the model clients draw it as |
| **Entity** | One thing in an instance, spawned from a prefab: an id plus its components. A map may place an entity and override some of its prefab's values |
| **Component** | Flat data about one aspect of an entity (section 4) |
| **System** | A function that runs every tick over the entities that have certain components |
| **Character** | The prefab family players drive. The first one draws keshin-chibi. Since 2026-12-23 (plan step 21) an account owns characters, each of a **species**: a prefab that can be played (section 5) |
| **Power** | A skill or the basic attack a character uses (plan step 21, 2026-12-23): one of the game maker's list, named by prefabs; what it does comes with the effects core (plan step 13) |
| **NPC** | An entity driven by a brain instead of a player |
| **Prop** | A physical object nobody drives, like the garden chair |
| **Piece** | A static prop a map is built from (a block, a wall, a tree, a house): a prefab placed among the map's pieces, which the server bakes into the static world. It never moves or changes and costs nothing per tick; Source calls them static props (section 5, since 2026-12-06) |
| **Player** | A logged-in account. It drives one Character with its inputs |
| **Brain** | Code outside the tick that reads snapshots and sends inputs for what it drives: NPC AI, bots, an event director (section 10) |
| **World rule** | A system inside the tick that always applies: doors, damage zones, the ghost rule, the world edge (section 10) |

**Today** (step 3, 2026-12-04) every player drives a Character drawn with keshin-chibi (Sergio's
choice of 2026-12-04), and a garden chair stands on the map as a Prop. The word "chair" no longer
names the player's body anywhere in the code.

## 3. Inside the game server

```
cmd/server  ───►  sim  ───►  physics
network,          the game:  Isaac, the generic engine;
instances,        entities,  knows nothing about Exodust
brains            rules
    │
    ▼
protocol  ◄───  cmd/loadbot
the messages,   fake players,
for every       for load tests
client
```

- Imports flow only that way. Go refuses import cycles, so `physics` can never import `sim`;
  `physics` imports only the standard library, and game rules reach it through hooks (section 9).
  `protocol` imports nothing from the project either, so any client can use it.
- `cmd/server` runs the realm: accounts, instances, WebSocket tabs, map polling and, from step 7,
  brains. `cmd/loadbot` (step 9) connects many fake players to it and measures what they get.
- **One owner per instance.** Its loop goroutine is the only code that reads or writes its state.
  Tabs and brains hand it inputs; it ticks and hands snapshots out. Every send to a loop goes
  through a `select` with the instance's `done` channel, so nothing waits forever on an instance
  that has ended.

**Today** realm, instances and accounts already work this way (`cmd/server/README.md`).

## 4. Entities and components

> Components and switches: proposed by Claude (2026-12-03). Switching each aspect on or off, never
> "physics off": Sergio's idea (2026-12-04). Storage: decision B. Built in plan step 3.

An entity is an id plus the components it has. Components are flat data: numbers, no pointers, no
strings. Systems are functions over them. A new mechanic is a new component plus a new system.

| Component | Holds | Switches |
|---|---|---|
| Transform | position x, y, z (Q48.16) and heading (`uint32`) | — |
| Body | mode (static, kinematic or dynamic), inverse mass, velocity, gravity scale | gravity |
| Collider | shape (capsule, box or sphere) and size; layer and mask (section 6) | active; zone (detects, does not push) |
| Control | who drives it (a player or a brain), held keys, where its driver looks (yaw), press buffer, disconnect tick | — |
| Life | health, team | — |
| Visual | that clients draw it, as its prefab's model | visible |
| Mover | how it walks: top speed, acceleration, deceleration, turn rate, how it jumps (air control: unused since 2026-12-11, every fall is committed), how long a press of Space waits, how it lands (Classic or Dynamic, and bracing: since 2026-12-11, known bug 21); whether it stood on something last tick, whether it is in the air, when it last landed, and whether it is braking | — |

- **Switches, never "physics off".** Each aspect turns on or off by itself. A switch says "this
  does not apply", where a 0 looks like a tuned value. A switch and a 0 cost the same, about 1 ns
  per body; the real saving is never visiting a body at all: static and sleeping bodies are stored
  apart (`physics/PHYSICS.md` 2.16).
- **Storage (decision B): one array per component.** Each array holds only the entities that have
  that component, packed, with an index from entity to row. A system walks only the arrays it
  needs: the physics reads bodies without pulling health and keys through the cache, and a new
  component type does not make every entity bigger. The price is more code: indexes to keep, and a
  system that needs two components crosses two arrays.
- **Ids:** a slot plus a generation counter, so a stale id never reaches the next entity that
  reuses its slot (Claude's default, step 3).
- The ghost rule's relations are not a component: they are pairs of players, kept by the rule
  itself (section 12).

**Today** (step 3) the arrays exist for Transform, Body, Collider, Control and Visual
(`sim/entity.go`, `sim/components.go`). Life comes with damage.

## 5. Prefabs and the game maker

> Sergio, 2026-12-04: prefabs live in exodustWeb's database, "turning exodustWeb into a game
> maker". Claude had recommended starting with prefabs in Go code. Built in plan steps 3 and 6.

- A prefab is a versioned JSON document in exodustWeb's database, edited by SuperAdmins like the
  maps: a name, its components with their starting values, and its model (step 6).
- Until then, the first prefabs are written in Go (`sim/prefab.go`, **today**): a Character that
  draws keshin-chibi, and the garden chair as a Prop, placed in the middle of the map's last floor
  cell.
- Map documents version 2 (step 6) place entities (prefab, position, heading, the values they
  override), add spawn points and wall types, and drop today's per-map collisions switch, which
  breaks the rule that solid walls always block.
- The game server fetches prefabs the way it fetches maps (internal API, shared key, ETag) and
  checks them against its own limits: it never trusts what it receives.
- The browser learns the prefabs it needs in the welcome message and draws each entity with its
  prefab's model.
- **A model is a name, never a file** (Sergio, 2026-12-06, on leak 1 of Claude's review that
  day). It says what a thing is drawn as: `keshin-chibi`, `garden-chair`, later `red-apple`.
  Where its file is, the file's version and its detail grades belong to each client; the browser
  gets its list from exodustWeb (`GameController.Models`, since the uploads below). MMOs work this way (WoW's server sends a
  display id, and the client's own tables pick the files), which is how they renew their art
  without touching the server. It costs the server nothing at run time: the names travel once
  per connection, in the welcome, and snapshots carry only the prefab's number. The tick never
  reads a model name, so rules (and later quests) count prefabs: two prefabs may share a model,
  and new art changes no rule. Replacing a model's file changes no prefab, so no map reloads:
  players get the new art on their next page load. (A piece's new collision is the exception
  below: that one is gameplay.)
- **Pieces are baked into the map** (leak 2 of Claude's review of 2026-12-06: maps had no art
  layer; baking is Sergio's choice that day, on Claude's options). A piece is a static prop the
  map is built from. It has no physics (it never moves, nothing pushes it, gravity never pulls
  it), only collisions, which the server decides, and a model the browsers draw. The map lists its
  pieces apart from its entities; at load the server adds their boxes to the static world, next
  to the grid's walls, so they cost no entity slot, no work per tick and no snapshot bytes, and the
  browser gets them once, in the welcome, and draws each model's pieces as one instanced mesh.
  Source does the same with its static props. Whatever must ever change (a door, a chest) stays
  an entity.
- **A piece is a kind of prefab** (Sergio's choice of 2026-12-06, on Claude's options; like
  Unity, where scenery is prefabs marked static). A prefab can be a piece when nothing in it can
  change: no Control, no Mover, a static body (or none), and a collider (or none) of boxes on the
  world layer that blocks. On the world layer it blocks every solid body, like a wall. The map
  editor puts such prefabs among the pieces when you place them. Physics boxes never turn, so a
  piece faces north, east, south or west.
- **A piece collides as its model** (Sergio's choice of 2026-12-06, on Claude's options):
  Unreal's convention, the meshes named `UBX_` (or `UCP_`, `USP_`, `UCX_`, each counting as the box
  around it) in the `.glb` are its collision; a file without them collides as the box around it.
  exodustWeb reads them on upload (`Models/GlbFile.cs`) and copies them into every piece prefab
  drawn as that model whose collider is "the model's boxes", raising its revision, so the maps
  that use it reload with the new shape. Only the game maker's official upload sets collision:
  a client's art never changes it.
- **Uploaded models live in a blob store** (Sergio's idea of 2026-12-06, with Claude's two
  changes, chosen by Sergio that day): an interface (`IModelStore` in exodustWeb), a folder outside
  the repo today, Azure Blob Storage or S3 behind a CDN later, by configuration. Uploads never go
  into `wwwroot`: the repo may be public, and uploads are data. `wwwroot/game/assets` keeps the
  default pack that ships with the code, and the browser falls back on it when an uploaded file
  fails, then on the magenta box. Each upload gets a name that says its version
  (`stone-block/3-0a1b2c3d.glb`) and never changes, so browsers and CDNs keep it forever. The
  database keeps the list: name, version, collision, file key. The game server still only knows
  names.
- **Making the whole game without art** (Sergio, 2026-12-06): "creating all the game with no art
  nor scripts, yes; replacing Blender from the web, not yet". The prefab editor makes a box of
  any size as a new piece and its model (grey, the blockout look level designers use, with its
  collision as a `UBX_` box inside); download it, shape it in Blender, upload it, and every map
  that places it takes the new look and shape.
- **Animations belong to the client, like models** (leak 3 of Claude's review of 2026-12-06,
  Sergio's decision: snapshots carry states as meaning, never animations; built for Keshin's run
  on 2026-12-23, Sergio's request that day; the design is Claude's, for Sergio to confirm). Each
  browser picks an entity's clip from what the server says it does (its state: airborne,
  braking; later casting a skill, stunned) and what it sees (how fast it crosses the floor
  between two snapshots). Locomotion comes from that speed, as Unreal's
  and Unity's locomotion blends read the body's velocity: it costs no byte, works for every entity
  (players, NPCs, a body something pushes) and gives the playback rate that keeps the feet
  planted. So the states leak 3 still has to bring are the ones a browser can't see (casting,
  stunned), and "walking" only if a pushed body must not look like it runs. Clips are found by
  name, so the server, the protocol and the prefabs never name one, and a new clip is new art, not
  new code.
- **A model's clips live in its own file** (2026-12-23). Each playable character will have about a
  dozen (Sergio, that day: idle, run, sprint, jump, attack, interact, its four powers and a couple
  of emotes); the hundreds are across the game's characters, not in one. Claude had read
  "hundreds" as per character and recommended clip files shared per set of bones (Unreal's
  animations per skeleton); with a dozen, that costs more than it saves, so Claude settled it on
  Sergio's leave to proceed as it saw fit: one file per model, from one Blender script, nothing new
  in `models.json`, the game maker or uploads. The 0.32 s run weighs 11 KB and a clip of a second
  about 35 KB, so a character's dozen is a few hundred KB, downloaded only when that character
  shows up. Worth looking again only if a model's file passes about 1 MB, or many models come to
  share the same bones.
- **The clips' names** (Claude's, from Sergio's list): `idle`, `run`, `sprint` (and `walk` for slow
  NPCs; these carry `metresPerSecond`), `jump` (played while airborne, a fall too), `brace`.
  Attack, interact, the powers and emotes get their names with the server states that say when
  they happen (leak 3, and the abilities of plan steps 13 and 15).

**Today** (step 6, 2026-12-05; Sergio ran it on 2026-12-09: he edited a map and played it, and it
works; tests not run yet) all of the above but the wall types:
- Map documents version 3 (2026-12-11, written by Claude on the layered grid Sergio chose that day;
  not run yet): each cell's level, wall runs and areas, described in `MAPS.md`. The map editor has a
  Height brush and sections to draw walls and areas; the server plays raised cells as solid blocks
  and wall runs as boxes, with today's physics (section 7); the browser draws them (protocol v8,
  section 11). Diagonal half cells and ramps are part of the format; half cells are played since
  2026-12-15 (written by Claude, not run yet: triangles of floor, endless walls along their cuts,
  `MAPS.md`), ramps refused until the game plays them. Sergio decided on 2026-12-15 that the grid
  stays in the editor, and the game plays the map
  built into one piece of world geometry: written by Claude the same day on convex solids, Sergio's
  choice (not run yet). exodustWeb's `Models/BuiltMap.cs` builds a map when the game server asks
  for it; the server plays its solids (section 7) and the browser draws them (protocol v10,
  section 11).
- Since 2026-12-11 (Sergio, known bug 5) the maps and the prefabs are listed together on one page,
  the game maker (`/GameMaker`, one entry in the site's menu), with a button for each kind of thing
  to create (a map, a prefab, a box piece); each form is a page of its own. The server settings
  (which map each realm plays) are a section of `/Options`.
- exodustWeb has a `Prefabs` table and an editor (`/Prefabs`): one fieldset per component (body,
  collider, control, visual, mover), in metres, kilograms, seconds and degrees with at most three
  decimals. A prefab's name never changes, since maps name it; players spawn as `character`.
- Map documents version 2 have spawn points and entities (prefab, x, y, z, heading, and overrides
  of the switches visible, active and gravity); the map editor places, chooses, moves and removes
  them. Version 1 maps are upgraded when read. Since 2026-12-09 (Sergio's requests that day, after
  his run; Claude's layout) the editor fills the window, with a side panel of sections that open
  and close (the selection and its properties, a cell's too; the floor; entities and pieces; spawn
  points; the map's settings; the view), each with its own tools and hints, and it draws every
  entity and piece as its model seen from above, with its collider's outline on top.
- The game server gets the map and the prefabs it uses in one answer (`cmd/server/mapsource.go`,
  `content.go`), reads every number exactly as whole thousandths, and `sim.NewContent`
  (`sim/spec.go`) checks it all against its own limits before playing it. Without exodustWeb it
  plays the built-in Z, with the same two prefabs exodustWeb seeds.

**Today** (2026-12-06; Sergio wrote the migration of the `Models` table, `mgrmodels`, the same day,
and exodustWeb builds; on 2026-12-09 he ran the site and played a map, one without pieces, so the
pieces themselves are not tried yet) the pieces and the models:
- Map documents (still version 2: an optional field) have `pieces`: prefab, x, y, z, a heading of
  0, 90, 180 or 270, and the switches visible and active. Prefab documents (still version 1) may
  have a collider of shape `"boxes"`, filled by exodustWeb from the model, for pieces only.
- The game server bakes them in `sim/pieces.go`: the static world is the level and the pieces'
  boxes, indexed by cells (each box handed over once per lookup; the level's cells until
  2026-12-15, cells of 4 m of its own since); the welcome lists the visible pieces (section 11).
- exodustWeb: a `Models` table (`Models/GameModel.cs`), the store (`Services/ModelStore.cs`), the
  catalog (`Services/ModelCatalog.cs`: names, the browser's list, uploads, the default pack, seeded
  on startup), the `.glb` reader and box writer (`Models/GlbFile.cs`), uploads at
  `/Models/Upload`, and "new box" in `/Prefabs`. The prefab editor downloads and uploads a
  prefab's model; the map editor places pieces (outlined brown), apart from entities (blue).
- The browser (`wwwroot/game/models.js`, `main.js`, `pieces.js`) reads its list from
  `/Game/Models`, falls back on the default pack, hides the collision meshes, and draws the pieces
  instanced. Since 2026-12-09 the map editor loads the models the same way (`models.js`, with the
  list in the map's answer) to draw them.

**Today** (2026-12-23, written by Claude for Keshin's run; JS parses, and `models.js` and
`animation.js` passed a throwaway check in Node with the real file; not run in a browser) the first
animation. `keshin-chibi` is drawn by `keshin-hurt-animated.glb`. `models.js` keeps a model's clips
and gives each copy bones of its own (`copyModel`). `animation.js` turns an entity's state and speed
into an animation state (idle, locomotion, airborne, brace) and plays the model's clip for it
(`idle`, `jump`, `brace`; for locomotion `walk`, `run` or `sprint`, the one made for the nearest
speed, at the body's speed over the clip's: `metresPerSecond`, in the clip's glTF extras); the rest
pose when the model has no such clip. The wiki's Keshin runs through the same code. Nothing changed
on the server or the wire.

**Powers, characters and the game's settings** (plan step 21, `GameDesign/controls-powers-and-
progression.md` in the OneDrive folder; Sergio's four choices of 2026-12-23, on Claude's options,
section 13; written by Claude the same day in the chat Game Editor):
- **Powers are a list in the game maker**, like prefabs: each a versioned JSON document in
  exodustWeb's `Powers` table (what players read, basic attack or skill, a cooldown, named base
  values), its name never changing. A prefab names its powers in an optional `powers` field (1 to
  3 base powers and the one playing it unlocks; prefab documents stay version 1, and this server
  skips the field). What a power does comes with the effects core (plan step 13), as new fields of
  its document; Unreal's abilities are data assets the same way.
- **Since 2026-12-28 accounts have runs** (Sergio, plan step 22, `GAMEPLAY.md` "K"): a run is a
  playthrough, never copied, with its own party, gold and progress; the characters below are a
  run's party, the token names the run, and the game server reads `/internal/runs/{id}`. The two
  points below describe step 21 as it was written on 2026-12-23.
- **Accounts own characters**: exodustWeb's `Characters` table, one row per character, per account,
  the same characters in every realm; each of a species (a prefab that can be played: a dynamic
  body, a collider that pushes, a control and a mover) and with a hidden level that multiplies its
  base powers' values from x0.8 to x1.2. The account names the one it plays. Each character will
  keep its own power slots, which start as its prefab's, so replacement powers need no prefab
  change.
- **The token names the character, and the game server reads its sheet** from exodustWeb's
  internal API, with the shared key, as it reads maps: the token stays small, and the sheet can
  grow (stats, gear) without touching it. The token's claim `character` is the character's id;
  `GET /internal/characters/{id}` answers its account (to check against the token's `sub`), its
  prefab, its hidden level and factor (thousandths), and its powers' names. The world map's answer
  carries every prefab that can be played and the powers its prefabs name, so the server has what
  any character needs. Without the claim (an account that owns none) the player spawns as
  `character`, as before.
- **Maps have a kind**, a column of exodustWeb's `Maps` table: Story, Instance, PvP, World (a
  realm's open world) or Custom; story maps have an order number, the next being the smallest
  number above. Moving players from map to map needs this server to open story instances: later.
- **The game's settings** are versioned JSON documents in exodustWeb's `GameSettings` table, one
  per key, edited in the game maker's Settings page with the map each realm plays. The first is
  `new-players`: the starting map, the characters a new account gets (hidden level fixed or rolled)
  and the one it plays first, given the first time the account enters the game.

**Today** (2026-12-23; exodustWeb compiles and its rules passed a throwaway check; Sergio's
migration and a run in a browser are to come) exodustWeb's half is written: the tables, the
editors and the Settings page, the token's claim, `/internal/characters/{id}`, and the world map's
answer. This server's half was written on 2026-12-28 (Claude, chat Game Design Implementation, plan
step 22's part 1; not run yet): it reads the claim, fetches the sheet (`cmd/server/characters.go`)
and spawns each player as its character's prefab (the `Join` input names it); the keys of step
21's second part are still to come.

## 6. Collisions: layers, masks and the pair filter

> Layers and masks: proposed by Claude (2026-12-03), accepted by Sergio (2026-12-04). Built in plan
> step 4 (physics M5).

- Each collider is on one layer and has a mask of the layers it collides with. A pair collides
  only if each one's layer is in the other's mask:
  `a.Layer&b.Mask != 0 && b.Layer&a.Mask != 0`. Symmetric by construction, as rule 7 of
  `CLAUDE.md` demands.
- First layers: World, Character, NPC, Prop, Projectile, Zone. A `uint32` leaves room for 32.
- **World is in every mask, and nothing can take it out.** The loader adds it whatever the data
  says, so solid walls always block.
- After the layers, `sim` can still refuse a pair through the pair filter: the ghost rule and
  immunity. A refused pair passes through each other, both ways.
- The default masks for each kind of entity: the matrix in `physics/PHYSICS.md` 2.8.
- **Today** (step 4): physics checks layers and masks for every pair (`physics/broad.go`), `sim`
  adds World to every mask when it spawns an entity, and the pair filter is a hook that `sim`
  leaves empty until the ghost rule.

## 7. Walls and the world edge

> Decision A, hybrid: Claude's recommendation, chosen by Sergio (2026-12-04). Sergio's input: for
> now walls only collide; later some should let things through; the map's border should be safer
> than a plain wall.

Three parts, as engines do it (Unity's tilemap colliders, Unreal's kill Z):

1. **Walls from the map.** Every edge between floor and empty is a wall. Since 2026-12-15
   exodustWeb's builder makes them, merged along each line into runs, as solids of the built map
   (until then the server derived them from the grid, kept per cell); the server keeps them in an
   index of 4 m cells, so a lookup only reads the cells around a body. Each wall will have a
   **wall type**, painted in the editor. The only type is "solid"; later ones may add a material
   or damage, or let things through. **Today** the walls exist and always block; wall types
   don't: step 6 left them out while "solid" is the only one, because a choice with one option
   changes nothing (Claude's default). They come with the second type. They are the map's edges,
   and since 2026-12-11 they have no end (Sergio, known bug 2: characters left the map over them):
   from 1 m below the world edge's floor to 1 m above its ceiling, so nothing jumps, climbs or is
   pushed over them, and nothing reaches an empty cell to fall through. The browser draws a kerb
   0.5 m high where each stands, a solid of the built map that only shows.
2. **Special walls are entities**: doors, destructible walls, one-way walls. They are few, so they
   can afford components.
3. **The world edge is a rule of the instance**, neither a wall nor an entity, and nothing can
   switch it off. Whatever ends a tick outside the map's box (plus a margin) is dealt with: a
   Character goes back to a spawn point, anything else is removed (Claude's default). **Today**
   (step 4): `sim/rules.go`, with the map's box grown by 1 m on every side, 10 m below the floor
   and 1 km above it. Since the walls have no end it is the net under them (Sergio, 2026-12-11:
   "the respawn stays"), for what doesn't collide and what a map places outside its floor.

The floors are part of the static world too. From step 4 to 2026-12-15 they were a flat plane at
z = 0 under every floor cell, a height under each point; since then they are solids like the
walls: slabs the builder merges from the cells of one level, from 5 cm under the ground plane up
to their level, so a raised one's sides are cliffs (map documents version 3, 2026-12-11,
`MAPS.md`). Nothing is under an empty cell, so whatever falls into one meets the world edge (since
the walls have no end, nothing that collides can reach one). Since 2026-12-06 the map's pieces
join the static world as well (section 5): their boxes stop bodies like the walls, and a body can
stand on one. Wall runs, the walls a designer draws along the grid's lines, are boxes rising their
height above the higher floor beside them, or endless. Every solid of a map is a box so far, swept
exactly as before; physics plays solids at any angle too (hulls, since 2026-12-15), which the
editor's diagonals and ramps will use next.

## 8. The tick

> Phases: proposed by Claude (2026-12-03), changed the same day when brains moved out of the tick
> (Sergio's idea). Updating in place: decision C. Built in plan step 3.

Thirty times a second, the same phases in the same order:

1. **Inputs → Control**: joins, leaves, held keys, presses. Players' and brains' inputs alike.
2. **Intent → target velocity**: the character controller (physics M4, step 5).
3. **`physics.Step`**: integrate, broadphase, layers and pair filter, narrowphase, solve. It gives
   back the contacts.
4. **Contacts → game rules**: damage, zones, wall effects, ghost relations.
5. **World rules**: the world edge, doors, timers.
6. **Life cycle**: spawn, despawn, reconnect windows.

Then the loop builds the snapshot from the state. Brains are not a phase: they run outside the
tick, and their inputs arrive in phase 1 like anyone's.

- **In place (decision C).** The tick changes the state where it lives instead of copying it: with
  some 20 000 entities, a copy per tick would move megabytes 30 times a second, per instance.
  Nothing races, because only the instance's loop touches the state. `Clone()` exists, on purpose,
  for tests and replays.
- **Still deterministic.** The same state and the same inputs give the same next state: no
  randomness without a seed kept in the state, no clock, no unsorted map iteration. Inputs are
  recorded, so replaying them replays the game.

**Today** (step 3) `sim.Tick` runs these phases in place; phases 4 and 5 are still empty.

## 9. The contract between `sim` and `physics`

> Proposed by Claude (2026-12-03). Since 2026-12-04 Claude writes both sides. The names get fixed
> in plan steps 2 to 4.

`physics` is a world that advances one whole step at a time, like Box2D's `world.Step` or Unity's
physics step. With collisions, one body cannot be moved alone: where A ends depends on B, and B on
A.

What `sim` hands over every tick:
- **The bodies**, one flat array: position, velocity, inverse mass, gravity switch and scale,
  shape, layer, mask. A body's index in the array is how both sides name it.
- **The static world**, through an interface: "which solids are near this box?". `sim` implements
  it with the built map's solids that collide (`sim/world.go`) and, since 2026-12-06, the boxes of
  the map's pieces, in an index of 4 m cells (`sim/pieces.go`). Until 2026-12-15 it also answered
  the ground's height under a point; floors are solids now, like the walls.
- **The pair filter**, `func(a, b int) bool`, which must be symmetric. `sim` plugs in the ghost
  rule and immunity.

What `physics` gives back:
- The bodies, moved.
- **The contacts** of the step: which two bodies, or which body and which wall; the normal; the
  impulse. `sim` turns them into damage, zone effects and ghost relations.

Outside the step, queries: a ray ("what does this beam hit first?", physics M6) and an area ("what
is in this zone?").

The math library (physics M0, step 2) serves both packages: Q48.16 numbers, Q30 unit directions,
`uint32` angles, vectors, an interpolated sin/cos table and an exact integer square root.
**Today** it is written (2026-12-04; it runs in the game Sergio played on 2026-12-09; its tests
not run yet) and has replaced `sim/fixed.go`.

**Today** (step 4, physics M1, M3 and M5, written 2026-12-04; Sergio played on it on 2026-12-09;
tests not run yet) the contract is
`physics/body.go`, and `sim/move.go` uses it every tick:

```go
type Body struct {
	Kind                  BodyKind // Static, Kinematic or Dynamic
	Pos, Vel              Vec3     // Q48.16: metres, metres per tick
	Shape                 Shape    // a standing capsule or a box
	InvMass, GravityScale Fixed    // 1/kg; One = full gravity, 0 = none (the game's switch)
	Friction, Restitution Fixed
	Layer, Mask           uint32
	Solid, Zone           bool // collides; only detects
}

type StaticWorld interface {
	SolidsNear(area Box, into []Solid) []Solid // the solids that could touch area: boxes, or hulls at any angle
}

type Contact struct {
	A, B    int   // body indices; B = NoBody when A hit the static world
	Normal  Dir3  // Q30 unit vector, from B towards A
	Depth   Fixed // overlap; negative: the gap left
	Impulse Fixed // the push, kg·m per tick
}

func (sp *Space) Step(bodies []Body, world StaticWorld, cfg Config, filter PairFilter) []Contact
```

`Space` is the engine's work space, kept between steps so that stepping allocates nothing; `sim`
keeps one per instance, outside the world's state. Two choices inside it are Sergio's, on Claude's
options of 2026-12-04 (option A both times): walls stop bodies by an exact sweep of their square
footprint, so no speed tunnels through one and nothing catches at the joints between wall pieces;
and the floor is a flat plane under the floor cells, with no seams (`physics/PHYSICS.md` 2.13).
Since 2026-12-15 floors are slabs, and slabs that only touch don't catch either; near a solid
that is not a box, a body moves along its step to the first face and slides along it instead (as
in Quake and Unreal), stopping 0.12 mm short of faces not square to the axes.
Between bodies, capsules are round, and the solver pushes by mass: players block each other. `sim`
passes no pair filter yet, and drops the contacts until damage needs them (M7).

## 10. Brains and world rules

> Brains outside the tick: Sergio's idea (2026-12-03). World rules inside the tick, and brains in
> Go: Claude (2026-12-03), accepted with the plan (2026-12-04). Built in plan step 7.

Engines call two different things "scripts". On an authoritative server they go to different
places.

**Brains decide: outside the tick.** NPC AI ("chase the nearest", "patrol"), bots, an event
director.
- A brain reads a copy of the state (the latest snapshot) and sends **inputs**: the same inputs a
  player sends, by the same path. `sim` cannot tell a person from a brain.
- So `sim` stays small. A brain may be slow (decide every 5 ticks, search a path) or crash without
  taking the world down. Its inputs are recorded like a player's, so replays stay exact. An NPC
  cannot cheat: it obeys the same rules as a player.
- The cost: a brain reacts one tick late (33 ms), like a player. Fine for game AI.
- Brains run next to their instance in `cmd/server` (a package of their own once there are
  several) and are written in Go. An embedded language (Lua, Starlark) pays off only when people
  who don't write Go write behaviours; since brains live outside the tick, that change would not
  touch it.

**World rules happen no matter what: inside the tick.** A plate that opens a door, a zone that
hurts while you stand in it, a respawn timer, the ghost rule, the world edge.
- They are laws, not decisions: same tick, same order, every time. As inputs, a slow brain could
  skip or delay them.
- They are systems in `sim`, configured from data by name ("plate opens door X").

The border between the two: anything that must react within the same tick (a parry) is a rule, not
a brain.

**Today** (step 7, 2026-12-05; written, not tried yet: Sergio's run of 2026-12-09 left the guard
out), with Sergio's three choices of that day, on Claude's options:
- **Addressed by entity.** A brain's Hold input names the entity it drives (`sim.Input.Entity`),
  where a player's names the player; it does the same either way. sim accepts it only for an
  entity with a Control that no player drives, so a brain can never take a player's Character,
  not even while its player is away. NPCs take no player seats.
- **One brain host per instance**, a goroutine next to the loop (`cmd/server/brains.go`). After
  every tick the loop hands it a frame (where each brain's entity stands, from `sim.State.View`);
  a frame it hasn't taken yet is replaced. Each brain leaves what it asks for (keys and yaw) in an
  atomic value, as a tab does, and the loop turns changes into inputs at the next tick. A brain
  that panics is switched off and its NPC stops.
- **Configured on the placed entity**, in the map: `"brain": {"kind": "wander", "radius": 5,
  "wait": 2}` or `{"kind": "patrol", "route": [...], "loop": true, "wait": 1}`. The map editor
  draws the circle or the route and edits them. A brain on an entity that can't walk (no Body,
  Control or Mover) is left alone, so saving a prefab never breaks a map.
- The two first brains walk straight at their target (yaw towards it, W held): a wanderer to
  random points within its radius of home, over the floor; a patrol along its route, round in a
  circle or back and forth, standing still for its wait at each point.

## 11. Network

> Protocol version and input sequence numbers: asked for by the OneDrive `Shared/protocol` notes
> (Claude's proposal of 2026-10-08, accepted by Sergio). Protocol v2: plan step 3. Interest
> management, deltas and binary: decision F, step 9,
> with Sergio's four choices of 2026-12-05 (on Claude's options; section 13).

- Every message carries the protocol version.
- Inputs carry a sequence number, so the server can acknowledge them and the browser can later
  predict its own movement.
- Snapshots carry entities (id, prefab, position, heading), not chairs.
- Until step 9 (protocol v3): JSON snapshots with every visible entity, to every player, 30 times
  a second. Fine for a few players, hopeless for 1024 (section 12).
- **Today** (protocol v4, step 9, 2026-12-05; Sergio played on it on 2026-12-09; the load bot not
  run yet). The messages are defined once,
  in the package `protocol`, which the server, the browser (`wwwroot/game/snapshot.js`) and the
  load bot follow:
  - The token, the welcome and the inputs stay JSON text: few, and small. The welcome now says
    how many snapshots come per second.
  - **Interest management:** a tab hears only about the entities within 100 m of its Character
    (the camera draws up to 100 m); one it already sees leaves its view beyond 110 m, so nothing
    flickers at the border. The server sorts the visible entities into a grid of 110 m cells once
    per snapshot, and each tab looks at the 3 x 3 cells around it (`cmd/server/interest.go`).
  - **Deltas** against the last snapshot sent to that tab (TCP neither loses nor reorders): what
    came into view (24 bytes each; 25 since v6), what moved or turned (13 to 19 bytes; 20 since
    v6), what left (4). When
    the server must drop a snapshot for a connection too slow to keep up, the next one is a
    keyframe with everything in view.
  - **Binary**, a format of our own (`protocol/snapshot.go`): little-endian, positions in whole
    millimetres, headings in 65 536ths of a turn. 30 snapshots a second, one per tick, in a
    constant that the load bot's numbers can change later.
  - **The load bot** (`cmd/loadbot`) connects N fake players, makes them wander, checks that every
    delta adds up, and prints what they receive every second.
- **Today** (protocol v5, 2026-12-06; Sergio played on it on 2026-12-09, on a map without pieces):
  the welcome's map lists the pieces
  clients draw, once per connection, as `[prefab, x, y, z, turns]` (millimetres; quarter turns
  from north). They never come in snapshots. The server encodes that part once per map, since a
  map with thousands of pieces is over a megabyte of JSON and every player who joins (all of them
  after a map change) gets it.
- **Today** (protocol v6, 2026-12-10, plan step 12, written by Claude, not run yet): the jump. The
  input has a "jump" key (Space), counted once per press by the press latch and the input buffer.
  Every entity carries a state, as meaning, never as an animation: 0 (nothing to tell) or 1
  (jumping); it costs a byte only when it changes. It is the first piece of leak 3, which brings
  the other states and the tick each began. The welcome gives each prefab that jumps its
  `airAim`, so the browser keeps its camera within the same limit the server keeps the aim in.
- **Today** (protocol v7, 2026-12-11, written by Claude for exodustWeb's known bugs 1, 3 and 4,
  not run yet): the same messages with new meanings. On the ground a body turns to face its
  driver's yaw, keys or not, so the camera stays behind it, and A, D and S walk sideways and back
  (bug 4: the camera went round the body freely; Claude's reading, to confirm). A phone, whose
  camera always looks north, sends the way its stick points as its yaw, with forward held, so
  there the body faces where it walks. State 1 is "airborne", a fall as much as a jump (bug 3).
  The yaw sim keeps is always the driver's own: limits on the aim are worked out from it (bug 1:
  writing the air's limit over it left a phone walking askew after a jump, since a phone sends its
  yaw again only when the stick moves). A page sends nothing until its Character shows up, then
  starts its camera and its yaw where the Character faces; a new entity's yaw starts where it
  faces too, so nothing turns before its driver asks.
- **Today** (protocol v8, 2026-12-11, map documents version 3, written by Claude, not run yet): the
  welcome's map carries each cell's level (rows like the floor's) and the wall runs (corners and
  height in millimetres, 0 for endless); pieces' z counts from the ground plane. The browser draws
  raised cells with their cliffs, and its camera follows the floor under your Character, gliding,
  not its jumps.
- **Today** (protocol v10, 2026-12-15, the built map, written by Claude, not run yet): the
  welcome's map is the map as built, never its cells: its bounds, and the solids browsers draw,
  each a box or a hull's corners and faces with a look (ground, edge, fence). The endless walls
  stay on the server. The browser draws one mesh per look, a line every metre on the floor, and
  takes the floor under a Character from the floors' tops at or below its feet.
- **Today** (protocol v9, 2026-12-11, the landing styles of known bug 21, written by Claude, not
  run yet): the input has a "brace" key (Ctrl or C), held; state 2 is "braking", braced on the
  ground and still sliding, and the browser digs marks into the floor for it
  (`wwwroot/game/marks.js`: where, how they look and how long they last are the browser's); the
  welcome says which prefabs brace, so a phone shows its Brace button only to them.
- Later, if the bot says so: fewer snapshots for far entities, a cap per snapshot for crowds,
  confirmed deltas if the game moves to UDP.

## 12. Scale: what 1024 players mean

> Cap: Sergio, 2026-12-04. Ambition: "as if we were the future GTA 6 Online killer" (Sergio,
> 2026-12-04). The numbers are Claude's; **est.** means estimated.

- **Cap.** Each map says how many players one instance of it holds: 1 to 1024, 100 by default.
  exodustWeb checks it (`MapRules.MaxPlayersLimit`), and so does the game server
  (`sim.MaxPlayersPerInstance`). More players than that means more instances, not a bigger one.
- **Ghost rule.** One bit per other player: a 1024-bit set per player (16 `uint64`, 128 bytes),
  128 KB for a full instance; checking a pair reads one word and one bit. Expiry times live in a
  short list sorted by tick, because relations are few (Claude's default).
- **Physics.** About 1 200 characters (1024 players plus NPCs) is 4 to 5 times the scenario
  measured in `physics/PHYSICS.md` section 4. The grid keeps the cost about linear: est. 0.7 ms
  per tick when spread out, about 7 ms with four big brawls at once, against a 33 ms budget.
  Measured for real in physics M10.
- **Bandwidth is the real limit.** Even with interest management, binary and 20 snapshots a
  second, a full 1024 instance sends est. 20 MB/s (~160 Mbit/s). Hence decision F: step 9 comes
  before any test with many players. With step 9's format (section 11): a tab that sees 50
  entities, 30 of them walking, gets about 400 bytes per snapshot, est. 12 KB/s at 30 a second,
  about 12 MB/s for 1024 such tabs. A crowd where everyone sees everyone is the worst case (est.
  15 KB per snapshot each): the load bot will tell when the measures listed in section 11 are
  needed.
- **Precision.** Positions are Q48.16 (0.015 mm) and multiply through 128 bits, so a product only
  overflows past ~1.4 × 10¹⁴, and lengths are exact up to 32 km per axis (physics M0). The math
  still multiplies relative vectors, to keep numbers small. Maps are at most 1 km per side today. A
  GTA-sized world (10 km and more) will need zones with their own local origin, for streaming and
  interest management more than for the math: later, and it is the MMO path. Aiming: `uint32`
  angles and Q30 directions keep a 500 m shot within ~0.03 mm, where a head is ~200 mm.
- **Processes.** One process per realm, one goroutine per instance, everything in memory (rule 8
  of `CLAUDE.md`). Instances share nothing, so they can later spread over processes or machines
  without touching `sim`, once a real problem asks for it.

## 13. Decision log

| Date | Decision | Proposed by | Decided by |
|---|---|---|---|
| 2026-11-06 | The browser game lives only in exodustWeb; `Clients/` waits for a possible Godot game 2 | — | Sergio |
| 2026-12-02 and 03 | Maps as versioned JSON documents in exodustWeb's database, edited by SuperAdmins; one map per realm, changed live | Claude (options) | Sergio |
| 2026-12-03 | Axes: X east, Y north, Z up; headings like a compass | Claude (options) | Sergio |
| 2026-12-03 | Brains outside the tick, sending inputs; world rules inside it, as systems | Sergio (brains), Claude (rules) | Sergio, 2026-12-04 |
| 2026-12-04 | Roles: Sergio is the architect, Claude programs everything, physics included | Sergio | Sergio |
| 2026-12-04 | Standard English words: prefab, entity, component, system, instance | Sergio (standard words), Claude (which ones) | Sergio |
| 2026-12-04 | Prefabs in exodustWeb's database: a game maker | Claude (options; recommended Go code first) | Sergio |
| 2026-12-04 | Each aspect switches on or off; there is no "physics off" | Sergio | Sergio |
| 2026-12-04 | Collision layers and masks, World in every mask | Claude | Sergio |
| 2026-12-04 | Players are keshin-chibi Characters; "chair" leaves the code | Claude (options) | Sergio |
| 2026-12-04 | Up to 1024 players per instance | Sergio | Sergio |
| 2026-12-04 | Precision for a 500 m sniper: `uint32` angles, Q30 directions, interpolated sin/cos table | Sergio (the goal), Claude (the formats) | Sergio |
| 2026-12-04 | A. Walls: hybrid (grid walls with types, special walls as entities, a world-edge rule) | Claude | Sergio |
| 2026-12-04 | B. One array per component | Claude | Sergio |
| 2026-12-04 | C. The tick updates the state in place, in phases | Claude | Sergio |
| 2026-12-04 | D. Folder and package `physics`; "Isaac" is the engine's name | Claude | Sergio |
| 2026-12-04 | E. Physics order: M0 → M1 → M3 + M5 → M4 → M6; M2 and M7 later | Claude | Sergio |
| 2026-12-04 | F. Network at scale after the physics, before any test with many players | Claude | Sergio |
| 2026-12-04 | The 9-step plan | Claude | Sergio |
| 2026-12-04 | Walls stop bodies by an exact sweep of their square footprint; between bodies, round capsules and a solver | Claude (options A and B; recommended A) | Sergio: A |
| 2026-12-04 | The floor is a flat plane under the floor cells until physics M2 | Claude (options A and B; recommended A) | Sergio: A |
| 2026-12-05 | Step 6 built as planned (prefabs and maps v2 in exodustWeb, read by the game server), with the defaults below; wall types postponed | Claude | Sergio accepted the plan; the defaults are to confirm |
| 2026-12-05 | A brain's inputs name the entity it drives; sim refuses them for anything a player drives | Claude (options: by entity, or by driver numbers like players'; recommended by entity) | Sergio: by entity |
| 2026-12-05 | One goroutine per instance runs its brains, beside the loop; their wishes go through atomic values | Claude (options: one per instance, inside the loop, one per brain; recommended one per instance) | Sergio: one per instance |
| 2026-12-05 | What a brain does is configured on the placed entity, in the map | Claude (options: on the placed entity, or on the prefab with the route in the map; recommended the entity) | Sergio: on the entity |
| 2026-12-05 | Snapshot deltas are taken against the last snapshot sent to the tab; a dropped one makes the next a keyframe | Claude (options: last sent, or last confirmed by the client; recommended last sent) | Sergio: last sent |
| 2026-12-05 | Snapshots in a binary format of our own; the rest stays JSON | Claude (options: our own, Protocol Buffers, MessagePack; recommended our own) | Sergio: our own |
| 2026-12-05 | 30 snapshots a second, one per tick, in a constant to change after measuring | Claude (options: 30 or 15; recommended 30) | Sergio: 30 |
| 2026-12-05 | The load bot lives in `exodust-server/cmd/loadbot` and shares the package `protocol` with the server | Claude (options: there, or `Tools/loadbot` as its own module; recommended the server's module) | Sergio: `cmd/loadbot` |
| 2026-12-06 | A model is a name of what a thing is drawn as; where its file is, its version and its detail belong to each client | Claude (leak 1 of its review that day) | Sergio |
| 2026-12-06 | The word stays `model`, not `look`: it is the word engines and art mods already use, and keeping it changes neither the protocol nor the stored prefabs | Claude (options: keep `model`, or rename it `look`; recommended `model`) | Claude, on Sergio's criteria: the project may stop, and standards help a sale or community art mods |
| 2026-12-06 | Fix leak 2 with an art layer: static props with no physics, only collisions the server decides, drawn by the browser; basic geometry made in the editor (a box, so far), reshaped in Blender and uploaded, its placed copies taking the new collision; mods later, with Sergio's art always the default | Claude (leak 2 of its review) | Sergio |
| 2026-12-06 | Pieces are baked into the map (the static world), not entities | Claude (options: baked, or entities; recommended baked) | Sergio: baked |
| 2026-12-06 | A piece collides as its model's `UBX_` boxes, or else the box around it | Claude (options: `UBX_` or bounding box, bounding box only, boxes drawn in the editor; recommended the first) | Sergio: `UBX_` or bounding box |
| 2026-12-06 | A piece is a kind of prefab | Claude (options: a kind of prefab, or its own kind; recommended prefab) | Sergio: prefab |
| 2026-12-06 | Uploaded models go to a blob store behind an interface: a local folder outside the repo now, a CDN later; `wwwroot` keeps only the default pack, which the browser falls back on | Sergio (a blob system with a fallback to wwwroot, a CDN later), Claude (uploads never in `wwwroot`; versioned names; options: local folder now or Azure Blob now; recommended the folder) | Sergio: local folder now, CDN later |
| 2026-12-06 | The whole product in English (pages, editors, the game, every message), even when Sergio and Claude talk in Spanish; other languages later, as a feature. It replaces "player-facing text in Colombian Spanish" | Sergio | Sergio |
| 2026-12-09 | The game page is the game: the scene fills the window and nothing scrolls or zooms the page; the text has its own size, with magnifier buttons, and the game's boxes keep theirs; Space is kept for jumping; the console is one button on the bottom edge that opens upwards; the pad tutorial lasts 10 s, twice as long | Sergio (after his first run), Claude (how) | Sergio |
| 2026-12-09 | The map editor gets a side panel of sections that open and close, each with its own tools and hints; making and removing floor apart from making and removing entities; a chosen entity or cell shows its properties there | Sergio (after his first run), Claude (the layout) | Sergio |
| 2026-12-09 | Placed things are told apart by their models: the map draws each as its model seen from above, and the list you place from shows each prefab's model as its icon (initials when it has no model) | Sergio (an icon for each prefab, or the model itself on the map) | Claude, on Sergio's leave ("if needed"): the model, which also gives the icons |
| 2026-12-09 | Times are stored and sent in UTC, and each browser shows them in its own time zone | Claude (the usual standard), on Sergio's report that the lists showed a time that wasn't his | Claude; for Sergio to confirm |
| 2026-12-10 | Skills, talents and buffs will share one effects core, in the style of Unreal's Gameplay Ability System (effects with modifiers and tags), built after the jump; the jump comes first, for a social media video | Claude (the research and the core), Sergio (the order) | Sergio |
| 2026-12-10 | The committed jump: you jump only from the ground and have no control until you land, wherever physics leaves you, so a jump is a bet that a ground attack can punish with a skillshot; jumps are slightly unpredictable by a seeded die whose spread depends on the kind of character (a prefab stat), and later on a jump skill (Sergio chose the die over Claude's "state plus die"); the first video shows the jump alone; bodies only turn about the vertical and never tip over; in the air the aim turns at most a set angle from the body, per prefab (30° to 90°, an owl 180°), and on landing the body faces halfway between the aim and itself. Rejected: a fully rigid body that tumbles (it can fall and not get up) | Sergio ("disruptive": not the jump every game has) | Sergio |
| 2026-12-11 | Known bugs go in exodustWeb's `KNOWN_BUGS.md`, which the public bug list (plan step 16) first reads hardcoded | Sergio | Sergio |
| 2026-12-11 | The map's edges are endless walls, and no one falls under the ground; the world edge's respawn stays (bug 2) | Sergio | Sergio |
| 2026-12-11 | Every fall is committed like a jump; moves in the air may come later, as abilities (bug 3). It overrules Claude's reading of 2026-12-10 that a fall keeps its air control | Sergio | Sergio |
| 2026-12-11 | The camera stays tied to the character (bug 4), read as: on the ground the body faces where its driver looks, so W, S, A and D walk forward, back and sideways; on a phone the stick's direction is where it looks | Sergio (the bug), Claude (the reading) | Claude, on Sergio's leave that day to ask nothing; for Sergio to confirm |
| 2026-12-11 | The site's menu: no Home or Game; the maps and prefabs together in one page, the game maker, whose buttons open each form on its own page; the server settings inside Options (bug 5) | Sergio | Sergio; the page's name and layout are Claude's |
| 2026-12-11 | The prefab editor shows the jump's launch speed, worked out as the server does (bug 6) | Sergio | Sergio |
| 2026-12-11 | Map documents version 3: the layered grid (each cell's level, cliffs, 45° half cells, ramps, wall runs with heights, areas), with its smaller choices (quarter-metre levels in one character per cell, numpad names for half cells and ramps, 5 m cells, version 2 read as level 0); 45° first for geometry not square to the axes; built in the order: format and server, editor and browser, diagonals, ramps and steps (`MAPS.md`) | Claude (options: layered grid, blockout brushes, terrain heightfield; recommended the layered grid) | Sergio ("yes, build it") |
| 2026-12-11 | Sections that open and close (`<details>`) stay as the user left them | Sergio | Sergio; kept in the browser, and only the user's own clicks count: Claude's |
| 2026-12-11 | Known bug 21 (a jump pressed just before landing kept the speed, jump after jump): two landings, both built to test and switched per prefab and from Options: Classic, a short stand on the ground before the next jump; Dynamic, a jump at once after a burst of what the legs and the ground would do, plus a brace (Ctrl, the future crouch) that brakes hard, marks the floor and will cost health; how long a press of Space waits becomes a setting too. One may go after Sergio's test | Claude (Classic), Sergio (Dynamic and the brace) | Sergio: build both and test |
| 2026-12-15 | The grid's limits (5 m cells, levels, 45° half cells) are the map editor's alone: the game, server and browser, plays the map built into one piece of world geometry, like any game's map, against future technical limits rather than for the player. It overrules "45° first" in physics (2026-12-11). exodustWeb builds it (Claude's reading, to confirm); its shapes in `MAPS.md` | Sergio | Sergio |
| 2026-12-15 | The built map's shapes: convex solids first, boxes and hulls at any angle, with a sweep that slides along their faces; triangle meshes may join later as a second kind of shape, as may terrain heights | Claude (options: convex solids, a triangle mesh; recommended convex solids; and that the two can live together) | Sergio ("sólidos primero") |
| 2026-12-23 | Animations are the browser's: it picks each entity's clip by name from the server's state and the speed it sees the body cross the floor at; locomotion comes from that speed, so nothing new goes on the wire; the clip names (`idle`, `walk`, `run`, `sprint`, `jump`, `brace`) and `metresPerSecond` in a clip's extras are the convention | Claude (Sergio asked for Keshin's run in the game and the wiki, with whatever architecture the game's animations need) | Claude, on that leave; for Sergio to confirm |
| 2026-12-23 | A model's clips live in its own file: about a dozen per playable character, the hundreds being across characters. It replaces Claude's recommendation of clip files shared per set of bones, made on reading "hundreds" as per character | Sergio (the dozen: idle, run, sprint, jump, attack, interact, four powers, a couple of emotes), Claude (the call) | Claude, on Sergio's leave that day to proceed as it saw fit |
| 2026-12-23 | Powers are a list in the game maker, each a versioned document like a prefab; prefabs name their powers | Claude (options: a list in the game maker, a fixed list in code until the effects core, inside each prefab; recommended the list) | Sergio: the list |
| 2026-12-23 | Accounts own characters in a `Characters` table, per account, the same characters in every realm | Claude (options: a table per account, a table per realm as in WoW, one document per account; recommended per account) | Sergio: per account |
| 2026-12-23 | The token names the character a player plays; the game server reads its sheet from exodustWeb's internal API | Claude (options: the token names it and the API serves it, or all in the token; recommended the first) | Sergio: token and API |
| 2026-12-23 | Map kinds and story order are columns of the `Maps` table; the kinds are Story, Instance, PvP, World and Custom; the starting map is any map | Sergio (the three kinds and the order), Claude (options: columns with World, columns with three kinds, in the map document; recommended columns with World) | Sergio: columns with World, and PvP added |
| 2026-12-28 | Plan step 22, the game design's base (`GAMEPLAY.md`): this chat (Game Design Implementation) builds each part end to end, step 21's game-server half included | Claude (options: end to end, or split across the chats' roles) | Sergio: end to end |
| 2026-12-28 | Scripts are data ("when, who, if, do", a fixed vocabulary, forms in the editors) and live on what sets them off (placed entities and areas; prefabs give defaults); areas' events are known bug 9's first option (membership in the state, events worked out from its changes) | Claude (options: data, an embedded language, node graphs; on what sets them off, one list per map, prefabs only) | Sergio: Claude's recommendations |
| 2026-12-28 | Travel to another map by reconnecting, never reloading the page; copies of maps by kind (World and PvP and Custom shared, Story and Instance one per player); a player connects where it was saved | Claude (options: reconnecting, or moving the tab inside the server; by kind, all shared, all private) | Sergio: Claude's recommendations, "as long as you don't refresh the tab" |
| 2026-12-28 | Saving: results (facts once, states newest-wins) journaled on the game server's disk every tick, then applied once by exodustWeb (ids), states every 10 s and at every leave, travel and stop; play sessions, the newest login winning | Claude (after researching how AAA MMOs save, on Sergio's request: WoW-style periodic saves, EVE's database, the research on MMO persistence) | Sergio: Claude's recommendation |
| 2026-12-28 | Stats in the database and in code; growth like Skyrim's skills crossed with Pokémon's effort values; perks, buffs, passives and gear as effects | Sergio (the direction), Claude (the design, `GAMEPLAY.md` "H", to confirm) | Sergio |
| 2026-12-28 | Loot stays on the mob's body: the first to get its aggro 50 %, the rest by damage; a countdown from 50 to 0 over 25 s opens it by share, then 15 s for anyone | Sergio | Sergio; one pool, first come, is Claude's reading, to confirm |
| 2026-12-28 | Death: half the carried gold lost, half to the bank; spending takes carried gold first; a bag of slots with a max stack per item, no item weight | Sergio | Sergio; later that day the lost half became loot on the body, and the bank the run's; later still, thirds (below) |
| 2026-12-28 | Death's gold in thirds: dropped as loot (never for its player or his faction), lost, banked; WarTokens, a currency of each run's own, never transferred; the smaller faction online gets a bonus on looted gold and WarTokens, up to 2x at 80-20, which the realm works out and hands to its instances as a sim input; loot made instant later, not now | Sergio | Sergio (the bonus beyond two factions and what counts as online: Claude's readings, `GAMEPLAY.md` J to N) |
| 2026-12-28 | The game maker's stats, effects and items are tables of named documents like powers, edited as JSON with their fields described (one editor for the three); effects in sim are an array per entity; loot pools on bodies, bags on the ground for a player's lost gold; protocol 12 ("you" messages, state dead) | Claude (on Sergio's "H", "I" and "J") | Claude's defaults, to confirm (`GAMEPLAY.md`, "How parts 5 to 7 were built") |
| 2026-12-28 | Accounts have runs, not characters: playthroughs never copied, each with its own party (which the story grows), gold, bank and progress; the most per account a game maker setting; the token names the run | Sergio | Sergio; the setting on the game maker's Settings page (Runs) is Claude's reading of "my general options" |

Defaults Claude chose while writing this, for Sergio to confirm or change:
- Entity ids carry a generation counter (section 4).
- At the world edge a Character goes back to a spawn point, and anything else is removed
  (section 7).
- Ghost-relation expiry times are kept in a sorted list (section 12).
- Angles travel as `uint32` in messages and are written in degrees in design data
  (`COORDINATES.md`).
- The game server checks the 1024 cap again, as `sim.MaxPlayersPerInstance`.
- This file lives in `exodust-server/`, next to `COORDINATES.md`.
- Step 3: the Character's box is a 0.50 m square around keshin-chibi, 0.52 m high; Characters
  spawn facing south, towards the camera, until they face where they walk (step 5; since
  2026-12-11, where their player looks); walls are 0.5 m high on the server, as the browser draws
  them (endless on the server since 2026-12-11, Sergio's bug 2); the garden chair stands in the middle of
  the map's last floor cell; an input with "seq" 0 counts as not numbered (typed by hand); a page
  that speaks another protocol version is closed with 4003 and asked to reload.
- Step 4: Characters are 60 kg dynamic capsules with no friction (walking is the controller's
  job); the arrows keep setting their speed across the floor every tick until the controller
  (step 5), so a push from someone else lasts one tick; the garden chair is a static body (wood,
  friction 0.5) that blocks Characters; the world edge's margins (1 m out, 10 m down, 1 km up)
  and the spawn a Character returns to (picked by its slot); the physics settings in
  `sim/move.go` (`physicsConfig`).
- Step 5: Characters walk at 2 m/s, reach it in 4 ticks, stop in 3, keep 30 % control in the
  air and turn 720° per second; ground is a contact at least 45° steep; the arrow keys work like
  W A S D; the camera tilts between 15° and 75° (45° to start, and always on a phone), 0.0025
  radians per pixel of mouse; a player's yaw comes from their newest tab; the browser sends the
  yaw at most once per tick.
- Step 6 (2026-12-05):
  - Players spawn as the prefab named `character`, which can't be deleted and must keep a Control.
    Choosing it per map (as Unreal's game modes choose a default pawn) can come later as an
    optional field.
  - A prefab's name never changes once created, since maps place entities by it; a prefab some
    map places can't be deleted.
  - Design numbers are metres, kilograms, seconds and degrees with at most three decimals; the
    game server reads them as exact whole thousandths (mm, g, thousandths of a degree), never
    through a float. Acceleration and deceleration are given in m/s², the turn rate in °/s.
  - Limits: 1024 spawn points and 10 000 entities per map, placed 0 to 1 km above the floor; mass
    0.1 kg to 1 t; capsule radius 1 cm to 10 m and height up to 100 m; boxes reaching up to
    100 m; friction 0 to 2; speed up to 40 m/s; acceleration 0.1 to 1000 m/s²; turn rate up to
    3600° per second.
  - A placed entity may switch its prefab's visible, active and gravity; switching a component
    its prefab doesn't have changes nothing (so saving a prefab can never break a map).
  - Spawn points must be over the floor. A map without any makes players appear in the middle of
    the floor cells, facing south, as before.
  - Box colliders turn with their entity by the nearest quarter turn, exactly: physics boxes never
    turn. Prefabs are measured facing south, like the models.
  - One answer carries the map and the prefabs it uses. Its label (ETag) covers every prefab, so
    exodustWeb never reads the map to answer 304; the game server reloads only when the map or
    one of its prefabs has a new revision.
  - Wall types wait for a second type (section 7).
  - Maps from the database no longer get a garden chair by themselves: the editor places
    entities. The built-in Z keeps its chair. Version 1 maps are upgraded when read: no spawn
    points, no entities, and their collisions switch is gone (walls on).
  - exodustWeb seeds `character` whenever it is missing, and `garden-chair` only into an empty
    table. The models offered were the `.glb` files in `wwwroot/game/assets`; since 2026-12-06,
    the names in its `models.json`.
- Step 7 (2026-12-05):
  - Brains: a wanderer's radius 0.5 to 100 m, a wait of 0 to 60 s, a route of 2 to 64 points,
    each over the floor; a patrol loops unless told not to.
  - A brain is there within 0.4 m of its point; one that gets no 10 cm closer in 2 s gives the
    point up, as if it had arrived. A wanderer tries 8 random points over the floor, then stands
    at home.
  - Brains think on every frame the loop hands over (about once per tick). Their randomness is
    seeded from the map's id and revision and the entity's place in it.
  - An NPC that leaves the map is a driven entity: the world edge brings it to a players' spawn
    point (section 7), not to its home.
  - The map editor starts a patrol's route at the entity's own position, and opens it for drawing.
  - The prefab editor can create a prefab as a copy of another; exodustWeb seeds a `guard` (the
    character on the "npc" layer, walking at 1.5 m/s and turning 360° per second) into an empty
    table.
- Step 8 (2026-12-05), Sergio's requests of 2026-12-02 built in the browser, with no change to
  the server or the messages:
  - A phone or tablet is a browser that can't take the mouse (`look.canLock` false). There the
    stick replaces the pad, at the bottom left; the camera keeps looking north at 45°, and a page
    held upright gets a 3:4 game area instead of 16:9.
  - The stick turns where it points into one of 8 directions, the same keys W A S D would hold
    relative to north. Its middle 30 % asks for nothing; to change direction it must point 6° past
    the border, so the keys don't flicker. One thumb at a time; the knob follows it, and the
    notch of the direction held lights up.
  - The compass is a strip at the top of the scene, as many 3D games have, rather than a round
    one: it shows 150° at a time, the points (N, NE, E, SE, S, SW, W, NW; in Spanish until the
    product went all English on 2026-12-06), a tick every 15°, and the heading in degrees under
    the needle. It shows where the camera looks, which is where W walks. Only on computers: on a
    phone up is always north.
- Step 9 (2026-12-05):
  - A tab's view: 100 m to come in, 110 m to leave, centred on its Character, or where it was
    last seen while it isn't; your own Character is always in it. Grid cells of 110 m.
  - Snapshot positions in whole millimetres (rounded toward zero) and headings in 65 536ths of a
    turn; an entity whose millimetres and heading didn't change is left out. A snapshot is sent
    even when nothing changed (13 bytes): it keeps the browser's timing.
  - The package that holds the messages is called `protocol`, at `exodust-server/protocol`, and
    the token's issuer and audience moved there too.
  - The load bot signs its own tokens with `GAME_TOKEN_SECRET` as accounts `loadbot-N`, joins at
    50 bots a second, changes direction every 1 to 3 s (with `-walk 2s`), and counts a run as
    broken at the first snapshot that doesn't add up.
- Models (2026-12-06; the word `model` itself is settled in the decision log):
  - `wwwroot/game/assets/models.json` was the browser's list; since the uploads, later that day,
    it lists the default pack: `{"garden-chair": {"file": "garden-chair.glb", "version": 1}}`.
    The version goes into the file's address (`?v=1`): replacing a file of the pack means adding
    1 to it. Detail grades will go into the same entries when a model has a second one.
  - A name the list doesn't have, or a model none of whose files loads, is drawn as a magenta box
    40 cm a side, so nothing you can bump into is invisible; reloading the page tries again.
  - The prefab editor offers the names the catalog has (the `Models` table and the default pack),
    and refuses others when saving.
- Pieces and uploaded models (2026-12-06, leak 2):
  - At most 50 000 pieces per map (about 1.5 MB of welcome), 64 collision boxes per model, and
    4 million cells covered by all the pieces' boxes together (the static world's index). Pieces
    stand 0 to 1 km above the floor, like entities.
  - The map editor needs no separate tool: placing a prefab that can be a piece puts it among the
    pieces, facing the nearest quarter turn; any other goes among the entities. Pieces are drawn
    brown, entities blue (since 2026-12-09, the outlines over their models); a piece switched off
    (not active) has a dashed edge.
  - Only visible pieces reach the browser; invisible ones (switched off, or without a Visual: an
    invisible wall, like Source's player clips) still collide.
  - A model's collision meshes are named as in Unreal: `UBX_` boxes, and `UCP_`, `USP_` and `UCX_`,
    which count as the box around them; their names only need to start that way. Boxes are read
    from the positions' minimum and maximum (glTF requires them), in metres, rounded outwards to
    the millimetre; a rotated one counts as the box around it. Compressed positions (quantized)
    are refused.
  - The store: `ModelStore:LocalPath` in configuration, `%LOCALAPPDATA%\Exodust\models` when unset;
    served at `/game/store` with a year's cache. A key is `<model>/<version>-<8 hex of its
    SHA-256>.glb`, so a retried upload rewrites nothing. Uploads up to 32 MB, SuperAdmin only.
  - "New box": 0.05 to 200 m wide and long, 0.05 to 100 m tall, standing on its origin, light
    grey; its `UBX_` box is see-through orange in Blender. The model and the prefab share the name.
  - The default pack's models get rows on startup, with the collision of their files; a pack
    file that can't be read gets no boxes (and a log line).
  - An upload is refused while the prefab editor has unsaved changes: it may change that prefab.
    An upload under a new name gives the model to the prefab being edited, to save.
- All English (2026-12-06): the map editor's tool keys follow the English names, F floor, E erase,
  P place, S spawn, and V select (as in most editors); they were P, B, E, A and S, after the
  Spanish ones. Since 2026-12-09 X removes entities and pieces too.
- The game page and the map editor after Sergio's first run (2026-12-09):
  - The game and the map editor are "app pages": they fill the window under the site's navigation
    bar, with no footer, and the page itself never scrolls (`_Layout.cshtml`, `site.css`).
  - The game's text goes from 25 % to 300 % (Sergio's range, the same day), in Chrome's zoom
    steps, kept in the browser (`page.js`); 100 % is a quarter bigger than the site's text, since
    Sergio found the first one too small. The page ignores Ctrl + the wheel, Ctrl + plus or minus,
    and a pinch (the viewport tag, `touch-action`, and Safari's gesture events); Ctrl + 0 still
    puts the browser back at 100 %. The connection message sits above the pause menu, not under
    it. A screen taller than wide sees at most 85° from
    top to bottom, about what the old 3:4 game area gave; it sees less to the sides instead.
  - Space does nothing on the game page but in text boxes, and sends nothing until there is a jump
    (physics M2). The bar along the bottom holds the console (counting the lines that came while
    it was closed), the level, XP and "+10 XP", and the text size. The free plan's ad strip sits
    between the scene and the bar.
  - The map editor's panel is on the right, 22 rem wide (under the map on screens narrower than
    768 px); the browser remembers which sections are open. It starts on Select. Removing spawn
    points has its button only; Space + drag moves the view, as in most editors; Delete on a
    chosen cell erases its floor. It zooms in to 100 pixels per metre (it was 16), and walls are
    drawn at most 8 px thick.
  - Models are drawn from above at up to 200 pixels per metre and 512 a side, and icons at 96
    pixels, with the game's lights; on screen, a model under 6 px is drawn as its colour instead.
    While placing, a see-through copy shows where a click puts it; Select and Remove outline and
    name what is under the mouse. A chosen cell lists up to 40 things that stand on it.
  - Times read year-month-day and hours 0 to 23 (`2026-12-09 15:45`), the same in every language;
    their tooltip names the time zone.
- The fixes of known bugs 1 to 6 (2026-12-11, written by Claude while Sergio asked not to be
  asked anything; not run yet):
  - Endless walls reach from 1 m below the world edge's floor (-11 m) to 1 m above its ceiling
    (1 001 m); beyond either, a body is already gone. No see-through barrier is drawn above the
    0.5 m kerb.
  - A body that gravity doesn't pull (switched off, or not dynamic) never falls: it walks wherever
    it is, with full control, as on the ground.
  - A new entity starts standing and looking the way it faces; a Character the world edge brings
    back stands at its spawn point. On landing, the turn halfway to the aim is that tick's turn; the
    body turns on towards the aim from the next tick.
  - Walking back and sideways is as fast as forward.
  - The phone's stick keeps its 8 directions and sends them as the yaw, with forward held; let go,
    the body keeps facing the last one.
  - The protocol went to version 7 although no message changed shape: their meaning did, and a page
    from before must reload.
  - The game maker's page is `/GameMaker`; `/Maps`, `/Prefabs` and `/Server` lead to it or to
    Options. Privacy stays in the menu (the bug didn't mention it).
  - The launch speed shows in m/s with two decimals, "(it can't jump)" at 0 m.
- Map documents version 3 (2026-12-11, written by Claude after Sergio chose the layered grid):
  - A raised cell is a solid block from the ground plane up; the browser draws it as a 5 cm tile at
    its level on a cliff block. A level on an empty cell means nothing, and the editor writes 0.
  - Wall runs are 5 cm thick, centred on their line, and reach 2.5 cm past their ends; each piece
    rises its height above the higher of the two cells beside it. Endless ones are drawn like the
    map's edges, a kerb 0.5 m above their floor; walls with a height at their height, in brown.
  - An entity's or piece's z counts from the floor under it (the docs always said "above the
    floor"); the world's ceiling is 1 km above the ground plane, whatever the level.
  - The camera follows the floor under your Character, gliding most of the way in about a third
    of a second, so steps don't jolt it and jumps don't shake it.
  - The editor: the Height brush paints in quarter metres (H); walls are drawn by dragging from a
    corner along one line of the grid (W) and are never dragged once drawn; areas are dragged out
    (A) and named after their kind, `goal-1`, editable; Select reaches walls and areas only when
    no thing is under the mouse.
  - Up to 10 000 wall runs and 1 000 areas per map.
- The landing styles (2026-12-11, known bug 21, written by Claude; not run yet):
  - Both styles' numbers are stats of the prefab's mover, so each kind of character can land its
    own way and no migration is needed; Options edits the players' prefab, `character`, saved
    like the prefab editor saves it, so the game servers reload it within seconds.
  - Defaults: Dynamic; a classic landing of 0.1 s; a dynamic grip of 0.2 s; bracing brakes at
    60 m/s² (from 10 m/s to a walk in about 4 ticks); a press of Space waits 0.2 s, as the input
    buffer always did. Times round to the nearest tick; a buffer of 0 still counts a press on its
    own tick. Limits: up to 1 s for the landing and the grip, 0.5 s for the buffer, 1 000 m/s² for
    the brace.
  - The grip is the ticks of the grip less those already stood since landing, each one the
    legs' and the ground's usual tick (`Walk`), all at once before the jump. A Classic character
    walks during its landing; a waiting press jumps as soon as it ends, if still in the buffer.
  - Bracing is the Dynamic landing's only: a Classic character ignores the key. Braced, the body
    still turns towards where its driver looks, but neither walks nor jumps; a press of Space
    waits in the buffer. It is "braking" while it still slides faster than 0.5 m/s, whatever
    threw it (a run, a push, later a hit), so standing braced leaves no marks, and the small
    speeds of bodies pressed together don't count. At 60 m/s² a slide is short: from 8 m/s about
    40 cm, two or three strips of marks; a softer brace slides further.
  - The brace is held on both Ctrl keys and C: Ctrl + W, the browser's "close the tab", can't be
    stopped by a page, so while the game has the mouse the page asks before it goes. On phones, a
    Brace button beside the Jump button.
  - Marks: two 7 cm grooves 20 cm apart, a strip per 15 cm slid, fading over 20 s, at most 400 on
    screen.
- The built map (2026-12-15, written by Claude after Sergio chose convex solids; not run yet):
  - exodustWeb builds a map each time the game server asks for a new version of it, storing
    nothing (no migration). The built map has a version of its own, 1; the server reads only it,
    and tells an older exodustWeb, which sends the document, to update.
  - Floors: cells of one level merged into rectangles, as wide as they go, then as deep; slabs
    from 5 cm under the ground plane. Edges: runs along each line while the floor beside stays at
    one level, each an endless wall that isn't drawn plus a kerb 0.5 m high that doesn't collide; a
    run along X that ends at an outside corner reaches 5 cm further, where the browser used to draw
    a post. Wall runs with a height are fences from 5 cm under the ground plane. A map without
    spawn points gets one in the middle of every floor cell, as the server used to give it.
  - Looks: "ground", "edge" and "fence"; a look a client doesn't know is drawn plain grey. The
    welcome sends only the solids that are drawn.
  - Every height in the built map is as it is; the server takes spawn points, entities and pieces
    from 10 m under the ground plane up to the world's ceiling, and no longer checks that a spawn
    point is over the floor (the editor checks it).
  - Physics: up to 4 faces slid along in one step; a body stops 8 raw units (0.12 mm) short of a
    face not square to the axes, and what is left of its step points that much away from it; the
    sweep along the axes, exact, whenever only boxes are near. At most 200 000 solids per map, a
    hull of up to 64 corners and 64 faces.
  - The server's index of the static world has cells of 4 m, its own. Brains choose wander points
    over any solid but the endless walls (its box around it, for a hull).
  - The browser: one mesh per look, a floor texture with a line every metre in world coordinates
    (it was one tile per cell), and the floor under a Character is the highest floor top at or
    below its feet, 5 cm of slack.
- Half cells (2026-12-15, written by Claude when Sergio said to go on with the diagonals; not run
  yet):
  - Paint puts down the shape the Floor section chooses, or the keys 5 (whole), 7, 9, 1 and 3 (a
    half, by the corner it keeps, as on a numpad); a chosen cell's properties change its shape.
    Erase and Height work on them as on whole cells; a half cell counts half a cell of floor.
  - The wall along a cut is 7 cm along the sides of the empty half (5 cm across the cut), so its
    corners are whole millimetres. A neighbour's wall beside an empty half is cut along the
    diagonal; cuts lined up corner to corner make one wall unless floor beyond their shared
    corner reaches it. Where a cut meets a straight wall the kerbs may leave a notch of a few
    centimetres: only a look, since bodies never get near it.
  - A half cell's spawn point, for a map without any, is the middle of the circle that fits in it.
    A point on a cut counts as on the floor.
- The first animation (2026-12-23, written by Claude for Keshin's run; not run in a browser):
  - A body slower than 0.25 m/s across the floor stands; one clip gives way to the next over 0.1 s
    (Keshin's README: no jerk), but a thing that just came into view starts in its clip at once.
  - Airborne and braced come before speed. A locomotion clip without `metresPerSecond` counts as
    made for 2 m/s, the Character's speed; among several, the nearest speed wins by ratio (1 m/s is
    as far from 2 as 4 is).
  - Every entity on screen plays its clips every frame, seen or not; fewer updates for far or
    hidden ones wait for a crowd that needs it.
  - The wiki's Keshin runs at 2 m/s on the spot while the pedestal turns; his old breath is gone
    (the run moves him). For players who ask for less motion he stands still at 0.15 s of his run,
    one foot 69 mm above the other, the most.
- Plan step 21's game maker part (2026-12-23, written by Claude in the chat Game Editor; compiles,
  not run):
  - A power's document: what players read, its kind (basic attack or skill), a description, a
    cooldown (0 to 600 s, never multiplied) and up to 16 named values (the ones the hidden level
    multiplies). Keshin's three are seeded when the table is empty, with 2 s cooldowns as
    placeholders, and `character` gets them if it names no powers.
  - A prefab names 1 to 3 base powers and at most one it unlocks, all different; powers need a
    Control.
  - A prefab can be played (a species) with a dynamic body, a collider that isn't a zone, a control
    and a mover; there is no "playable" switch. A species new players get must stay playable, and
    one that new players get or that accounts own can't be deleted, nor a power a prefab names,
    nor the starting map.
  - The hidden level goes from 0 to 100, and the factor in a straight line from x0.8 to x1.2 (50 is
    the prefab's own values), each level 0.004, so it is exact in thousandths. Rolled once when a
    character is given, every level as likely, unless the setting fixes it; whether it then grows
    by playing (the Level stat, hidden) is still Sergio's to say.
  - The starting account is given the first time an account enters the game owning no character
    (the game page or a token), so accounts made before get it too, once; the account's choice of
    character is checked like a revision, so two tabs can't both give it.
  - The game's settings are one table of keyed documents (`GameSettings`); a key never saved reads
    as its defaults (new players get one `character`, its hidden level rolled).
  - Story numbers go from 1 to 1 000 000, unique among story maps; maps made before are Custom.
  - The map each realm plays moved from Options to the game maker's Settings page, next to the
    new players' setting; Options keeps the landing test.
  - The world map's answer carries every prefab that can be played, whether the map uses it or not;
    saving any of them changes what the server plays, so it reloads the map (today the same
    happens for `character`).
