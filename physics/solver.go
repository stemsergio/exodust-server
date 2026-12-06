package physics

// The contact solver (step 3), "sequential impulses" (PHYSICS.md 2.9).

// makeContacts turns the pairs into contacts: the ones that touch, or will
// within this step at their speeds. Those still apart are "speculative"
// contacts: the solver lets them close the gap and no more, so a fast body
// can't pass through another.
func (sp *Space) makeContacts(bodies []Body, cfg Config) {
	for _, p := range sp.pairs {
		a, b := &bodies[p.a], &bodies[p.b]
		n, gap := touch(a, b)
		if a.Zone || b.Zone {
			// Zones only report what is inside them.
			if gap < 0 {
				sp.contacts = append(sp.contacts, Contact{A: p.a, B: p.b, Normal: n, Depth: -gap})
			}
			continue
		}
		rel := a.Vel.Sub(b.Vel)
		if gap >= rel.Length()+cfg.Slop {
			continue // too far apart to meet this step
		}
		c := Contact{A: p.a, B: p.b, Normal: n, Depth: -gap}
		if e := max(a.Restitution, b.Restitution); e > 0 {
			if vn := n.Dot(rel); vn < -cfg.BounceSpeed {
				c.bounce = -Mul(e, vn)
			}
		}
		sp.contacts = append(sp.contacts, c)
	}
}

// solve is step 3: Iterations passes over the contacts. In each pass, each
// contact changes its two bodies' speeds along its normal so that they close
// in no faster than their gap allows. The change is split by inverse mass,
// so the heavier body changes speed less, and momentum is kept. The impulse
// behind it only pushes, never pulls: what a contact has given in total
// never goes below zero. Then friction, up to μ times that push, against
// their sliding.
func (sp *Space) solve(bodies []Body, cfg Config) {
	for range cfg.Iterations {
		for k := range sp.contacts {
			c := &sp.contacts[k]
			a, b := &bodies[c.A], &bodies[c.B]
			if a.Zone || b.Zone {
				continue
			}
			ia, ib := invMass(a), invMass(b)
			if ia+ib == 0 {
				continue
			}
			// The speed along the normal they must reach at least: closing
			// exactly their gap if there is one, not closing at all if they
			// already overlap, parting at the bounce speed if they hit hard.
			target := max(min(c.Depth, 0), c.bounce)
			dv := target - c.Normal.Dot(a.Vel.Sub(b.Vel))
			j := Div(dv, ia+ib)
			if c.Impulse+j < 0 {
				// That would pull them together: give back what this contact
				// pushed so far, and no more.
				j = -c.Impulse
				dv = Mul(j, ia+ib)
			}
			c.Impulse += j
			da, db := split(dv, ia, ib)
			a.Vel = a.Vel.Add(c.Normal.Scale(da))
			b.Vel = b.Vel.Sub(c.Normal.Scale(db))

			friction(a, b, c, ia, ib)
		}
	}
}

// split divides amount between bodies a and b by their inverse masses: a
// gets amount·ia/(ia+ib), b exactly the rest, so nothing is lost to rounding.
// ia+ib must not be 0.
func split(amount, ia, ib Fixed) (Fixed, Fixed) {
	da := Fixed(int64(amount) * int64(ia) / int64(ia+ib))
	return da, amount - da
}

// friction slows a and b sliding along each other at contact c, as much as
// μ times the contact's push allows (Coulomb friction).
func friction(a, b *Body, c *Contact, ia, ib Fixed) {
	mu := pairFriction(a, b)
	if mu == 0 || c.Impulse == 0 {
		return
	}
	rel := a.Vel.Sub(b.Vel)
	slip := rel.Sub(c.Normal.Scale(c.Normal.Dot(rel))) // the sliding: rel without its part along the normal
	t, ok := slip.Normalize()
	if !ok {
		return
	}
	dv := min(slip.Length(), Mul(Mul(mu, c.Impulse), ia+ib)) // at most μ times the push
	da, db := split(dv, ia, ib)
	a.Vel = a.Vel.Sub(t.Scale(da))
	b.Vel = b.Vel.Add(t.Scale(db))
}

// pairFriction combines two bodies' μ the usual way: √(μa × μb).
func pairFriction(a, b *Body) Fixed {
	if a.Friction <= 0 || b.Friction <= 0 {
		return 0
	}
	return Fixed(Isqrt(uint64(a.Friction) * uint64(b.Friction)))
}
