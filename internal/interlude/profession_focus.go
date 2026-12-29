package interlude

// CT0 Position.getPosition uses the same sectors as hitBonus.facing.
// Keep these factors separate from the unconditional critRate and blowRate.
type focusFactors struct {
	rate, damage [3]float64
}

func daggerFocus(id int32) bool { return id >= 355 && id <= 357 }

func focusWeapon(id int32, kind string) bool {
	return kind == "DAGGER" || (id == 356 || id == 357) && kind == "DUALDAGGER"
}

func positionFactor(values [3]float64, proximity float64) float64 {
	var i int
	switch proximity {
	case 1:
		i = 0
	case 1.1:
		i = 1
	case 1.2:
		i = 2
	default:
		return 1
	}
	if values[i] == 0 {
		return 1
	}
	return values[i]
}

func (t template) autoCritical(proximity float64, roll int32) bool {
	return float64(t.crit)*positionFactor(t.focus.rate, proximity) > float64(roll)
}

func (t template) criticalPosition(proximity float64) float64 {
	return positionFactor(t.focus.damage, proximity)
}

// Formulas.calcBlowDamage halves only the positional delta, before flat bonuses.
func (t template) blowPosition(proximity float64) float64 {
	return 1 + (t.criticalPosition(proximity)-1)/2
}

type focusCondition struct {
	Front  string `xml:"front,attr"`
	Behind string `xml:"behind,attr"`
}

func (op spiritOp) focusSector() int {
	switch {
	case len(op.Side) == 0 && op.Player.Front == "true" && op.Player.Behind == "":
		return 0
	case len(op.Side) == 2 && op.Player.Front == "" && op.Player.Behind == "" && op.Side[0] == (focusCondition{Front: "false"}) && op.Side[1] == (focusCondition{Behind: "false"}):
		return 1
	case len(op.Side) == 0 && op.Player.Front == "" && op.Player.Behind == "true":
		return 2
	}
	return -1
}
