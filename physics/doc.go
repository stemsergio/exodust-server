// Package physics is Isaac, the game server's physics engine: generic,
// deterministic 3D physics that knows nothing about Exodust.
//
// Milestone M0 (written 2026-12-04, plan step 2) is the math everything else
// stands on:
//
//   - Fixed: a number with 16 fraction bits (Q48.16), for positions, lengths
//     and speeds. One metre is One; the smallest step is 1/65 536 m.
//   - Unit: a number in [-1, 1] with 30 fraction bits (Q30), for sines,
//     cosines and the parts of a direction.
//   - Angle: a uint32 where a full turn is 2³², so it wraps by itself.
//   - Vec3 (Fixed parts) and Dir3 (Unit parts: a unit vector).
//
// Why integers and not float64: floats can round differently depending on the
// order of the operations, the compiler and the processor, so two machines
// running the same ticks could slowly drift apart. Integers give the same
// answer everywhere. Every helper rounds toward zero, so a value and its
// negative always round to mirror images ("The classic fixed-point bug" in
// PHYSICS.md).
//
// Axes: X east, Y north, Z up. Headings work like a compass: 0 points to +Y,
// a quarter turn to +X (../COORDINATES.md).
package physics
