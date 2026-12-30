package interlude

import (
	"testing"
	"time"
)

func giranWorld(t *testing.T) (*worldTrio, *play, *play) {
	t.Helper()
	w, s, b := peerGearWorld(t)
	t.Setenv("L2SOLO_BARTZ_PEER", "")
	t.Setenv("L2SOLO_BARTZ_GIRAN", "1")
	tile, err := parseRegion(flatMap(-3464))
	if err != nil {
		t.Fatal(err)
	}
	w.g.geo = &region{tiles: map[[2]int32]*region{{22, 22}: tile}}
	for i, p := range w.members {
		p.selected.PosX, p.selected.PosY, p.selected.PosZ = 82000+int32(i)*80, 148600, -3464
	}
	w.campus.gates[0].point = position(s.selected)
	return w, s, b
}

func TestBartzGiranArea(t *testing.T) {
	if !giranCenter(point{84100, 148600, -3464}) || giranCenter(point{84101, 148600, -3464}) || giranCenter(point{82000, 148600, 0}) {
		t.Fatal("GiranMarket.center boundary")
	}
	now := time.Now()
	w, s, b := giranWorld(t)
	o := w.tradeOffer(now)
	if !o.giran || o.item != 6105 || o.price != 1800 || o.qty != 1 || !w.peerValid(o, now) {
		t.Fatal("independent Giran quote", o)
	}
	t.Setenv("L2SOLO_BARTZ_PEER", "1")
	w.campus.vendors = []vendorItem{{offer: offer{id: 6105, price: 1500}}}
	if w.peerValid(o, now) {
		t.Fatal("price exceeds NPC")
	}
	if got := w.tradeOffer(now); got.price != 1500 || !got.giran {
		t.Fatal("NPC ceiling", got)
	}
	w.campus.vendors[0].price = 1479
	if w.tradeOffer(now).buyer != nil {
		t.Fatal("below protected floor")
	}
	w.campus.vendors = nil
	b.selected.PosX = s.selected.PosX + 151
	if w.tradeOffer(now).buyer != nil {
		t.Fatal("remote purchase")
	}
	b.selected.PosX = s.selected.PosX + 80
	w.campus.gates = nil
	if w.tradeOffer(now).buyer != nil {
		t.Fatal("missing gatekeeper")
	}
	outside, _, _ := peerGearWorld(t)
	if got := outside.tradeOffer(now); got.giran || got.price != 1600 || got.qty != 1 {
		t.Fatal("ordinary peers outside Giran", got)
	}
	t.Setenv("L2SOLO_BARTZ_PEER", "")
	if outside.tradeOffer(now).buyer != nil {
		t.Fatal("Giran leaked outside its area")
	}
}

func TestBartzGiranQuotes(t *testing.T) {
	w, s, _ := giranWorld(t)
	l := w.giranLots(s, time.Now())[0]
	orders := giranOrders{asks: giranSide{1: 1}, bids: giranSide{2: 1}}
	base := orders.quote(l, 2000)
	if base != 1800 {
		t.Fatal("balanced", base)
	}
	orders.bids[3] = 1
	if orders.quote(l, 2000) <= base {
		t.Fatal("extra demand")
	}
	orders.asks[4] = 1
	if price := orders.quote(l, 2000); price >= base || price < base*98/100 {
		t.Fatal("symmetric competition", price)
	}
	delete(orders.bids, 3)
	if orders.quote(l, 2000) >= base*98/100 || orders.quote(l, 1479) != 0 {
		t.Fatal("oversupply or NPC floor")
	}
	orders.bids = nil
	if orders.quote(l, 2000) != 0 {
		t.Fatal("no buyer")
	}
}

func TestBartzGiranPotion(t *testing.T) {
	w, s, b := giranWorld(t)
	now := time.Now()
	w.g.defs[1060] = itemDef{slot: -1, stackable: true, price: 10, weight: 1, potion: &potionEffect{Power: 2}}
	s.bags[s.actor.id] = bag{peerPiece(s, 1060, 25, 80)}
	o := w.tradeOffer(now)
	if o.price != 9 || o.qty != 10 || o.item != 1060 || !w.peerValid(o, now) {
		t.Fatal("potions", o)
	}
	b.bag()[0].Quantity = 5044
	if w.peerValid(o, now) || w.tradeOffer(now).buyer != nil {
		t.Fatal("insufficient funds for five potions")
	}
	b.bag()[0].Quantity = 50000
	s.bag()[0].Quantity = 54
	if w.tradeOffer(now).buyer != nil {
		t.Fatal("seller reserve")
	}
	s.bag()[0].Quantity = 80
	b.bags[b.actor.id] = append(b.bag(), peerPiece(b, 1060, 22, 5))
	if w.tradeOffer(now).buyer != nil {
		t.Fatal("stocked buyer")
	}
	b.bag()[1].Quantity = 1
	w.peerTrade.bought = map[[2]int32]time.Time{{b.actor.id, 1060}: now.Add(30 * time.Minute)}
	if w.tradeOffer(now).buyer != nil || w.tradeOffer(now.Add(30*time.Minute)).qty != 10 {
		t.Fatal("repeat protection")
	}
	w.peerTrade.bought = map[[2]int32]time.Time{{s.actor.id, 1060}: now.Add(30 * time.Minute)}
	if w.tradeOffer(now).buyer != nil {
		t.Fatal("resale protection")
	}
}

func TestBartzGiranCharges(t *testing.T) {
	w, s, b := giranWorld(t)
	now := time.Now()
	w.g.defs[6701] = itemDef{slot: 7, ss: 3, sps: 2}
	weapon := peerPiece(b, 6701, 33, 1)
	weapon.EquippedSlot = 7
	b.bags[b.actor.id] = append(b.bag(), weapon)
	addHuntShot(s, 1835, 0, "", "SoulShots")
	addHuntShot(s, 2509, 0, "", "SpiritShot")
	s.bags[s.actor.id] = bag{peerPiece(s, 1835, 41, 3200), peerPiece(s, 2509, 42, 3200)}
	lots := w.giranLots(s, now)
	if len(lots) != 2 || lots[0].product.kind != giranSoul || lots[1].product.kind != giranSpirit {
		t.Fatal("shot categories", lots)
	}
	if got := w.tradeOffer(now); got.item != 1835 || got.qty != 99 || !w.peerValid(got, now) {
		t.Fatal("soulshot packs", got)
	}
	s.bag()[0].Quantity = 3002
	if w.tradeOffer(now).buyer != nil {
		t.Fatal("partial charge or wrong kind")
	}
	b.game.classes[12] = b.game.classes[0]
	b.selected.ClassID = 12
	if got := w.tradeOffer(now); got.item != 2509 || got.qty != 100 {
		t.Fatal("mage demand", got)
	}
	s.bag()[1].def.noTrade = true
	if w.tradeOffer(now).buyer != nil {
		t.Fatal("protected stack")
	}
}
