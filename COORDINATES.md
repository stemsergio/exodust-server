# Coordinates and angles

> **Authorship**
> - Text: Claude, 2026-12-03.
> - Decisions: Sergio, 2026-12-03 (X east, Y north, Z up; headings like a compass), on Claude's
>   options. The 65 536 units per turn below is Claude's first proposal; Claude later proposed
>   `uint32` angles for sniper precision, which Sergio accepted on 2026-12-04 (to be applied in
>   plan step 1).

The one place that defines them. Every other file points here instead of repeating it.

## World axes

Right-handed, **Z up**, like Blender and like a map:

| Axis | Points to | Notes |
|---|---|---|
| +X | east | right on a map |
| +Y | north | up on a map; the map editor's top row |
| +Z | up | height; gravity will point to −Z |

Units: metres in design data and messages; fixed-point Q48.16 inside `sim` (see `Isaac/PHYSICS.md`).
On the floor everything is 2D: (x, y).

Used as-is by: `sim` (Go), the WebSocket messages (`cmd/server/protocol.go`), the map documents
(exodustWeb `Models/MapDocument.cs`) and Blender.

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

## Angles (headings)

Like a compass: **0 = north, 90° = east, 180° = south, 270° = west, clockwise**.
Inside `sim` (when facing and mouse-look arrive): an integer of 65 536 units per full turn, so
16 384 = east; wrapping past a full turn is free with 16-bit arithmetic.

A heading `h` points along `(x, y) = (sin h, cos h)`: north `(0, 1)`, east `(1, 0)`.
(The usual maths angle starts at east and turns anticlockwise; this one does not.)
