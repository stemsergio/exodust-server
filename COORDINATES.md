# Coordinates and angles

> **Authorship**
> - Text: Claude, 2026-12-03; "Angles" rewritten by Claude on 2026-12-04 (plan step 1).
> - Decisions: Sergio, 2026-12-03 (X east, Y north, Z up; headings like a compass), on Claude's
>   options. Angles as `uint32`, replacing Claude's first proposal of 65 536 units per turn:
>   Claude's proposal for a 500 m sniper, accepted by Sergio on 2026-12-04. Degrees in design data
>   and `uint32` in messages: Claude's defaults (2026-12-04), for Sergio to confirm.
> - The paragraph on models facing south: Claude, 2026-12-04 (plan step 3), from how the models
>   were made. The bullet on the yaw: Claude, 2026-12-05 (plan step 5). Prefabs measured facing
>   south, boxes turned by quarter turns, and design numbers with three decimals: Claude's defaults,
>   2026-12-05 (plan step 6). The compass and the stick in the yaw bullet: Claude, 2026-12-05 (plan
>   step 8, on Sergio's requests of 2026-12-02). The paragraph on collision read from models:
>   Claude, 2026-12-06 (pieces; Sergio chose Unreal's `UBX_` boxes that day).

The one place that defines them. Every other file points here instead of repeating it.

## World axes

Right-handed, **Z up**, like Blender and like a map:

| Axis | Points to | Notes |
|---|---|---|
| +X | east | right on a map |
| +Y | north | up on a map; the map editor's top row |
| +Z | up | height; gravity will point to −Z |

Units: metres in design data and messages; fixed-point Q48.16 inside `sim` and `physics` (see
`physics/PHYSICS.md`). On the floor everything is 2D: (x, y). Design data (prefab and map
documents) keeps at most three decimals, so the game server reads it exactly, as millimetres
(`cmd/server/content.go`).

Used as-is by: `sim` and `physics` (Go), the WebSocket messages (`cmd/server/protocol.go`), the map
documents (exodustWeb `Models/MapDocument.cs`) and Blender.

## Maps

A map is a grid of rows of text. **Row 0 is the north edge**, column 0 the west edge, and the grid
is centred on the origin. So a cell's y goes *down* as its row number goes up:
`maxY = north edge - row * cellSize`.

## Drawing (the only conversion)

Three.js and glTF are Y-up with −Z pointing "into the screen". The browser converts in exactly one
place, `wwwroot/game/coords.js` in exodustWeb:

```
world (x, y, z)  ->  Three.js (x, z, -y)
```

No other client file thinks in Three.js axes. Blender is already Z-up with +Y north; its glTF
exporter does the same conversion on export, so models arrive already in Three.js axes.

One more reader of glTF axes, on the server side of the game maker: exodustWeb reads a piece's
collision boxes from its `.glb` (`Models/GlbFile.cs`, since 2026-12-06) and turns glTF (x, y, z)
into the world's (x, −z, y), facing south: west and east are glTF's x, bottom and top its y,
south its largest z and north its smallest, negated. It writes the boxes of new pieces the other
way round. Collision only; drawing still converts only in `coords.js`.

Models are made facing south (−Y in Blender), towards the default camera: keshin-chibi and the
garden chair both do. To draw an entity with heading `h`, `faceHeading` in `coords.js` turns its
model about the vertical axis by `π − h` (h in radians): heading south leaves the model as it is.
Three.js turns counter-clockwise seen from above, compass headings go clockwise: hence the minus.

Prefabs are measured the same way: a prefab's collider is given with the entity facing south, and
an entity placed facing elsewhere turns it. A capsule is round and needs nothing. Physics boxes
never turn (they stay aligned with the axes), so a box turns by the quarter turn nearest to the
entity's heading: facing east, its south side becomes its east side (`facing` in `sim/spec.go`;
the map editor draws it the same way).

## Angles (headings)

Like a compass: **0 = north, 90° = east, 180° = south, 270° = west, clockwise**.

| Where | Unit |
|---|---|
| `sim`, `physics` and the messages | `uint32`, 2³² units per full turn: north 0, east 2³⁰ (1 073 741 824), south 2³¹, west 3 × 2³⁰ |
| Design data (editors, documents) | degrees, converted once when the data loads |
| The browser | radians, converted only in `coords.js` |

- Wrapping past a full turn is free: `uint32` arithmetic wraps by itself, so `0 - 1` is the unit
  just west of north.
- Why 2³²: one unit is 1.5 × 10⁻⁹ rad, so aim at 500 m moves in steps of 0.0007 mm. With 65 536
  units per turn the steps were 4.8 cm: too coarse for a 500 m sniper.
- A `uint32` is exact in JSON and in JavaScript numbers.
- From an angle to a direction: the sin/cos table of `physics/PHYSICS.md` section 0. Directions are
  Q30 unit vectors.
- Where a player looks travels the same way: the browser turns the camera's yaw (radians, a
  compass) into a `uint32` with `radiansToHeading` in `coords.js`, and sends it as "yaw". W walks
  along it, D a quarter turn clockwise from it. On a computer the compass strip shows it in
  degrees (`radiansToDegrees`, also in `coords.js`); on a phone or tablet it is always 0, north,
  so the stick's up walks north (plan step 8).

A heading `h` points along `(x, y) = (sin h, cos h)`: north `(0, 1)`, east `(1, 0)`.
(The usual maths angle starts at east and turns anticlockwise; this one does not.)
