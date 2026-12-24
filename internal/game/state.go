package game

import (
	"math"
	"sync"

	"wangcheng/internal/data"
)

// 规则常量
const (
	MaxPlayers  = 4
	MaxLevel    = 10
	MaxGroups   = 6
	MaxRounds   = 20
	StartSilver = 3000.0
	StartGrain  = 3000.0
	StartPop    = 2000.0
)

var playerColors = []string{"#b5362a", "#2f5d8a", "#3d7a5a", "#7a4a9a"}

// OwnedChar 已招募的人物
type OwnedChar struct {
	CharID int   `json:"c"`
	Troops int   `json:"t"` // 当前兵力
	Group  int64 `json:"g"` // 所属队伍，0 为待命
	Slot   int   `json:"s"` // 队内位置 0-2 前排，3-5 后排
}

// Group 六人军团
type Group struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	CityID   int    `json:"city"` // 驻地
	Slots    [6]int `json:"slots"`
	Marching bool   `json:"marching,omitempty"`
}

// Player 玩家
type Player struct {
	ID      int                   `json:"id"`
	Name    string                `json:"name"`
	Token   string                `json:"token"`
	Color   string                `json:"color"`
	Silver  float64               `json:"silver"`
	Grain   float64               `json:"grain"`
	Pop     float64               `json:"pop"`
	Chars   map[int]*OwnedChar    `json:"chars"`
	Groups  []*Group              `json:"groups"`
	Alive   bool                  `json:"alive"`
	Wins    int                   `json:"wins"`
	Losses  int                   `json:"losses"`
	JoinAt  int64                 `json:"joinAt"`
	ElimAt  int64                 `json:"elimAt,omitempty"`
	Online  bool                  `json:"online,omitempty"`
	clients map[chan []byte]bool
}

// City 城池动态状态
type City struct {
	ID       int   `json:"id"`
	Owner    int   `json:"owner"` // 0 为无主
	SL       int   `json:"sl"`    // 银两坊等级
	GL       int   `json:"gl"`    // 农田等级
	PL       int   `json:"pl"`    // 民居等级
	DL       int   `json:"dl"`    // 城防等级
	Garrison int64 `json:"garrison"`
}

// March 出征
type March struct {
	ID     int64 `json:"id"`
	PID    int   `json:"pid"`
	GID    int64 `json:"gid"`
	From   int   `json:"from"`
	To     int   `json:"to"`
	Start  int64 `json:"start"`
	Arrive int64 `json:"arrive"`
}

// Room 房间（一局游戏）
type Room struct {
	mu        sync.Mutex
	Code      string          `json:"code"`
	Status    string          `json:"status"` // waiting / playing / finished
	HostID    int             `json:"hostId"`
	Players   []*Player       `json:"players"`
	Cities    map[int]*City   `json:"cities"`
	Marches   []*March        `json:"marches"`
	Reports   []int64         `json:"reports"`
	NextID    int64           `json:"nextId"`
	Winner    int             `json:"winner"`
	CreatedAt int64           `json:"createdAt"`
	StartedAt int64           `json:"startedAt"`
	EndedAt   int64           `json:"endedAt,omitempty"`
	dirty     bool
	saveAt    int64
	reportsDb map[int64]*Report
}

func cityTier(id int) int {
	if c := data.CityByID(id); c != nil {
		return c.Tier
	}
	return 1
}

// 驻守城池的谋士/武将带来的产出加成
func (r *Room) govBonus(c *City) (trade, farm, people float64) {
	if c.Garrison == 0 {
		return
	}
	p := r.playerByID(c.Owner)
	if p == nil {
		return
	}
	g := p.groupByID(c.Garrison)
	if g == nil {
		return
	}
	for _, cid := range g.Slots {
		if cid == 0 {
			continue
		}
		ch := data.CharByID(cid)
		if ch == nil || ch.PassiveKey == "" {
			continue
		}
		v := data.Passives[ch.PassiveKey].Value
		switch ch.PassiveKey {
		case "trade":
			trade += v
		case "farm":
			farm += v
		case "people":
			people += v
		}
	}
	return
}

// 城池每秒产出
func (r *Room) cityRates(c *City) (silver, grain, pop, popCap float64) {
	t := float64(cityTier(c.ID))
	trade, farm, people := r.govBonus(c)
	silver = 4 * t * float64(c.SL) * (1 + trade)
	grain = 4 * t * float64(c.GL) * (1 + farm)
	pop = 8 * t * float64(c.PL) * (1 + people)
	popCap = 3000 * t * float64(c.PL)
	return
}

var upgradeBase = map[string]float64{"silver": 300, "grain": 300, "pop": 250, "def": 400}

// UpgradeCost 升级所需银两
func UpgradeCost(kind string, lv, tier int) int {
	return int(math.Round(upgradeBase[kind]*float64(tier)*math.Pow(float64(lv), 1.6)/10)) * 10
}

// MilitiaTroops 城防等级对应的守城兵（每队）
func MilitiaTroops(defLv, tier int) int {
	return (200 + 80*defLv) * tier
}

// GarrisonBonus 驻军协防带来的额外兵力（每名人物）
func GarrisonBonus(defLv, tier int) int {
	return 80 * defLv * tier
}

// DefBonus 城防加成：守方攻击倍率、承伤倍率
func DefBonus(defLv int) (atkMul, takenMul float64) {
	atkMul = 1 + 0.05*float64(defLv)
	takenMul = math.Max(0.6, 1-0.03*float64(defLv))
	return
}

// MarchSeconds 行军耗时（秒）
func MarchSeconds(dist float64) int64 {
	s := int64(6 + dist/45)
	if s < 8 {
		s = 8
	}
	if s > 24 {
		s = 24
	}
	return s
}

// TroopCost 募兵消耗（每兵）
const (
	TroopSilver = 1.0
	TroopGrain  = 1.0
	TroopPop    = 1.0
)

func (r *Room) playerByID(id int) *Player {
	for _, p := range r.Players {
		if p.ID == id {
			return p
		}
	}
	return nil
}

func (p *Player) groupByID(id int64) *Group {
	for _, g := range p.Groups {
		if g.ID == id {
			return g
		}
	}
	return nil
}

func (p *Player) groupOfChar(cid int) *Group {
	oc := p.Chars[cid]
	if oc == nil || oc.Group == 0 {
		return nil
	}
	return p.groupByID(oc.Group)
}

func (p *Player) cityCount(r *Room) int {
	n := 0
	for _, c := range r.Cities {
		if c.Owner == p.ID {
			n++
		}
	}
	return n
}

// 一支队伍的总兵力
func (r *Room) groupTroops(p *Player, g *Group) int {
	n := 0
	for _, cid := range g.Slots {
		if cid != 0 {
			n += p.Chars[cid].Troops
		}
	}
	return n
}

// 队伍是否满员且人人有兵
func (r *Room) groupReady(p *Player, g *Group) bool {
	for _, cid := range g.Slots {
		if cid == 0 || p.Chars[cid].Troops <= 0 {
			return false
		}
	}
	return true
}
