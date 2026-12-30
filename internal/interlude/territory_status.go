package interlude

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"html"
	"slices"
	"time"
)

type territoryLord struct {
	leader, clan string
}

// CT0 0.1.27: guard pages with TerritoryStatus in the five starting
// spawn lists. Npc.getCastle prefers custom_town.taxById, then the
// nearest castle_siege polygon vertex, not the village merchant's castle.
type starterMarket struct {
	name    string
	centers []point
	shops   []int32
}

var darkMarket = starterMarket{"Деревне Тёмных Эльфов", []point{{12009, 15704, -4554}}, []int32{30135, 30136, 30137, 30138, 31415}}
var elfMarket = starterMarket{"Деревне Эльфов", []point{{44667, 46896, -2982}, {45443, 52041, -2792}}, []int32{30147, 30148, 30149, 30150, 31414}}
var dwarfMarket = starterMarket{"Деревне Гномов", []point{{116000, -180000, -1300}}, []int32{30516, 30517, 30518, 30519}}
var islandMarket = starterMarket{"Деревне Говорящего Острова", []point{{-85000, 242500, -3720}}, []int32{30001, 30002, 30003, 30004, 31413}}
var orcMarket = starterMarket{"Деревне Орков", []point{{-46397, -112935, -229}}, []int32{30558, 30559, 31424}}

// These shops spawn at Z=-194 above town 11024 (maxZ=-200).
var orcOutskirts = starterMarket{"лавках Уски и Папумы", []point{{-43910, -115518, -194}}, []int32{30560, 30561}}

func sentryTerritory(id int32) (int32, *starterMarket) {
	switch id {
	case 30224, 30355, 30356, 30357:
		return 4, &darkMarket
	case 30346, 30347, 30348, 30349:
		return 8, &darkMarket
	case 30216, 30217, 30218, 30219, 30220, 30221, 30284, 30285:
		return 4, &elfMarket
	case 30430, 30431:
		return 1, &elfMarket
	case 30541, 30542, 30543, 30544, 30545, 30546, 30547, 30548:
		return 9, &dwarfMarket
	case 30577, 30578, 30579, 30580, 30581, 30582:
		return 8, &orcMarket
	case 30583, 30584:
		return 9, &orcMarket
	case 30039, 30040, 30041, 30042, 30043, 30044, 30045, 30046:
		return 2, &islandMarket
	}
	return 0, nil
}

var starterCastles = map[int32]string{1: "Глудио, королевство Аден", 2: "Дион, королевство Аден", 4: "Орен, королевство Аден", 8: "Руна, королевство Эльмор", 9: "Шутгарт, королевство Эльмор"}

func (g *Game) territoryLord(ctx context.Context, castle int32) (territoryLord, error) {
	if g.db == nil {
		return territoryLord{}, errRefused
	}
	// The world connection selects the schema. Read both names in the same
	// snapshot. Missing castle rows and NULL lords have no registered owner.
	var lord territoryLord
	err := g.db.QueryRowContext(ctx, `SELECT p.name, k.name
FROM interlude_castles c
LEFT JOIN interlude_clans k ON k.leader=c.lord
LEFT JOIN interlude_characters p ON p.object_id=k.leader
WHERE c.castle=$1 AND c.lord IS NOT NULL`, castle).Scan(&lord.leader, &lord.clan)
	if errors.Is(err, sql.ErrNoRows) {
		return territoryLord{}, nil
	}
	return lord, err
}

// interlude_castles has no taxPercent and buyOffers charges only the
// merchant rate. Never attribute MerchantPriceConfig.baseTax to the ruler.
func (g *Game) marketTax(m *starterMarket) (int32, bool) {
	var rate int32
	var found, conflict bool
	for _, center := range m.centers {
		g.npcs.near(cellID(center), func(n *npc) {
			if n == nil || n.data == nil || n.data.Type != "Merchant" || !slices.Contains(m.shops, n.data.ID) {
				return
			}
			if tax, ok := g.tax[n.id]; ok {
				conflict = conflict || found && rate != tax
				rate, found = tax, true
			}
		})
	}
	return rate, found && !conflict
}

func (s *play) territoryStatus(cmd string, lookup func(context.Context, int32) (territoryLord, error)) error {
	n := s.visible[s.target]
	if n == nil || n.data == nil || n.data.Type != "Guard" || n.id != s.target || n != s.pageSource ||
		cmd != fmt.Sprintf("npc_%d_TerritoryStatus", n.id) || !hasBypass(s.page, cmd) ||
		!s.ownsCharacter() || s.serviceNPC() != n || n.health(s.commandTime(), 0) <= 0 {
		return s.send(packet{37})
	}
	castle, market := sentryTerritory(n.data.ID)
	region := starterCastles[castle]
	if castle == 0 {
		return s.send(packet{37})
	}
	ctx, cancel := context.WithTimeout(s.ctx, 2*time.Second)
	defer cancel()
	lord, err := lookup(ctx, castle)
	s.npcMenu = npcMenu{}
	if err != nil {
		return s.showPage(n, `<html><body>Сведения о территории временно недоступны. Попробуйте позже.<br><a action="bypass npc_%objectId%_Chat 0">Назад</a></body></html>`)
	}
	owner := "Замок не принадлежит ни одному клану."
	if lord.leader != "" {
		owner = fmt.Sprintf("Правитель: <font color=\"55FFFF\">%s</font><br>Клан: %s", html.EscapeString(lord.leader), html.EscapeString(lord.clan))
	}
	tax := "Сведения о торговом налоге недоступны."
	rate, ok := s.game.marketTax(market)
	if ok {
		tax = fmt.Sprintf(`Торговый налог в %s: <font color="55FFFF">%d%%</font>.`, market.name, rate)
	}
	if market == &orcMarket {
		if other, found := s.game.marketTax(&orcOutskirts); found && (!ok || other != rate) {
			tax += fmt.Sprintf(`<br>В %s: <font color="55FFFF">%d%%</font>.`, orcOutskirts.name, other)
		}
	}
	return s.showPage(n, `<html><body><font color="LEVEL">Сведения о территории</font><br><br>Замок: `+region+`<br>`+owner+
		`<br>Отдельный замковый налог не взимается.<br>`+tax+`<br><br><a action="bypass npc_%objectId%_Chat 0">Назад</a></body></html>`)
}
