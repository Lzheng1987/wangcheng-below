package game

import (
	"math/rand"

	"wangcheng/internal/data"
)

// BUnit 参战单位（6v6，前排 3 人后排 3 人）
type BUnit struct {
	UID     int    `json:"uid"`
	Side    int    `json:"side"` // 0 攻方 1 守方
	Row     int    `json:"row"`  // 0 前排 1 后排
	Col     int    `json:"col"`  // 0-2
	CharID  int    `json:"charId"`
	Name    string `json:"name"`
	Kind    string `json:"kind"`
	Rarity  int    `json:"rarity"`
	ATK     int    `json:"atk"`
	DEF     int    `json:"def"`
	SPD     int    `json:"spd"`
	Troops  int    `json:"troops"`
	Max     int    `json:"max"`
	Rage    int    `json:"rage"`
	Skill   string `json:"skill"`
	SkillD  string `json:"skillDesc"`
	Passive string `json:"passive"`
	PassD   string `json:"passiveDesc"`
	Militia bool   `json:"militia,omitempty"`

	atk, def float64
	alive    bool
	shield   int
	st       []bStatus
	skillDef *data.Skill
	power    float64
	passive  *data.Passive
}

type bStatus struct {
	kind string
	val  float64
	dur  int
}

// BEvent 战报事件（客户端按序回放）
type BEvent struct {
	T     string `json:"t"`
	Round int    `json:"r,omitempty"`
	UID   int    `json:"uid,omitempty"`
	Name  string `json:"name,omitempty"`
	Dst   []int  `json:"dst,omitempty"`
	N     int    `json:"n,omitempty"`
	HP    int    `json:"hp,omitempty"`
	SH    int    `json:"sh,omitempty"`
	Kind  string `json:"k,omitempty"`
	Text  string `json:"x,omitempty"`
	Dur   int    `json:"d,omitempty"`
	Win   int    `json:"w,omitempty"`
}

// Report 战报
type Report struct {
	ID        int64    `json:"id"`
	Time      int64    `json:"time"`
	Room      string   `json:"room"`
	CityID    int      `json:"cityId"`
	CityName  string   `json:"cityName"`
	AttPID    int      `json:"attPid"`
	AttName   string   `json:"attName"`
	DefPID    int      `json:"defPid"` // 0 为守军
	DefName   string   `json:"defName"`
	DefLv     int      `json:"defLv"`
	Winner    int      `json:"winner"` // 0 攻方胜 1 守方胜
	Rounds    int      `json:"rounds"`
	AttLoss   int      `json:"attLoss"`
	DefLoss   int      `json:"defLoss"`
	AttTotal  int      `json:"attTotal"`
	DefTotal  int      `json:"defTotal"`
	Units     []*BUnit `json:"units"`
	Events    []BEvent `json:"events"`
	AttColor  string   `json:"attColor"`
	DefColor  string   `json:"defColor"`
	DefGained string   `json:"defGained,omitempty"`
}

// atkBase 攻击力换算为伤害的基数
const atkBase = 4.5

type hitOpt struct {
	siege, first, execT, execB float64
	noCounter                  bool
}

type battle struct {
	units  []*BUnit
	ev     []BEvent
	rng    *rand.Rand
	round  int
	atkMul float64 // 守方造成伤害倍率
	wall   float64 // 守方承受伤害倍率
}

func (b *battle) emit(e BEvent) { b.ev = append(b.ev, e) }

func makeUnit(ch *data.Char, troops, side, row, col int) *BUnit {
	u := &BUnit{
		CharID: ch.ID, Name: ch.Name, Kind: ch.Kind, Rarity: ch.Rarity,
		ATK: ch.ATK, DEF: ch.DEF, SPD: ch.SPD,
		Troops: troops, Max: troops, Skill: ch.SkillName, SkillD: ch.SkillDesc,
		Passive: ch.PassiveName, PassD: ch.PassiveDesc,
		Side: side, Row: row, Col: col,
	}
	u.skillDef = data.Skills[ch.SkillKey]
	u.power = ch.SkillPower
	u.passive = data.Passives[ch.PassiveKey]
	u.alive = true
	return u
}

func makeMilitia(name string, troops, side, row, col int) *BUnit {
	return &BUnit{
		Name: name, Kind: "守军", ATK: 50, DEF: 45, SPD: 50,
		Troops: troops, Max: troops, Side: side, Row: row, Col: col,
		Militia: true, alive: true,
	}
}

var militiaNames = [2][3]string{
	{"刀盾兵", "长枪兵", "刀盾兵"},
	{"弓手", "谋士", "弓手"},
}

// DefendersOf 守城方队伍：无驻军时为城防兵
func DefendersOf(defLv, tier int) []*BUnit {
	us := make([]*BUnit, 0, 6)
	for row := 0; row < 2; row++ {
		for col := 0; col < 3; col++ {
			us = append(us, makeMilitia(militiaNames[row][col], MilitiaTroops(defLv, tier), 1, row, col))
		}
	}
	return us
}

// 被动开场生效
func (u *BUnit) initPassive() {
	u.atk, u.def = float64(u.ATK), float64(u.DEF)
	if u.passive == nil {
		return
	}
	v := u.passive.Value
	switch u.passive.Key {
	case "brave", "fierce":
		u.atk *= 1 + v
	case "tough", "bulwark":
		u.def *= 1 + v
	case "troops", "host":
		n := int(float64(u.Max) * (1 + v))
		u.Troops += n - u.Max
		u.Max = n
	case "swift":
		u.SPD += int(v)
	case "ardor":
		u.Rage = int(v)
	case "vanguard":
		if u.Row == 0 {
			u.def *= 1 + v
		}
	}
}

func (u *BUnit) has(k string) bool {
	for _, s := range u.st {
		if s.kind == k {
			return true
		}
	}
	return false
}

func (u *BUnit) sum(k string) float64 {
	v := 0.0
	for _, s := range u.st {
		if s.kind == k {
			v += s.val
		}
	}
	return v
}

func (u *BUnit) ratio() float64 {
	if u.Max <= 0 {
		return 0
	}
	return float64(u.Troops) / float64(u.Max)
}

func (b *battle) atkMod(u *BUnit) float64 {
	m := 1 + u.sum("atk_up") - u.sum("atk_down")
	if u.passive != nil && u.passive.Key == "laststand" && u.ratio() < 0.5 {
		m += u.passive.Value
	}
	if m < 0.3 {
		m = 0.3
	}
	return m
}

func (b *battle) defMod(u *BUnit) float64 {
	m := 1 + u.sum("def_up") - u.sum("def_down")
	if m < 0 {
		m = 0
	}
	return m
}

func (b *battle) enemies(u *BUnit) []*BUnit {
	out := []*BUnit{}
	for _, x := range b.units {
		if x.alive && x.Side != u.Side {
			out = append(out, x)
		}
	}
	return out
}

func (b *battle) allies(u *BUnit) []*BUnit {
	out := []*BUnit{}
	for _, x := range b.units {
		if x.alive && x.Side == u.Side {
			out = append(out, x)
		}
	}
	return out
}

// 普通攻击选目标：嘲讽优先，其次前排同列，再邻近列
func (b *battle) pickFront(u *BUnit) *BUnit {
	es := b.enemies(u)
	if len(es) == 0 {
		return nil
	}
	for _, x := range es {
		if x.has("taunt") && x.Row == 0 {
			return x
		}
	}
	for _, x := range es {
		if x.has("taunt") {
			return x
		}
	}
	pick := func(row int) *BUnit {
		var best *BUnit
		bd := 99
		for _, x := range es {
			if x.Row != row {
				continue
			}
			d := x.Col - u.Col
			if d < 0 {
				d = -d
			}
			if d < bd {
				bd, best = d, x
			}
		}
		return best
	}
	if t := pick(0); t != nil {
		return t
	}
	return pick(1)
}

func (b *battle) pickBack(u *BUnit) *BUnit {
	var best *BUnit
	bd := 99
	for _, x := range b.enemies(u) {
		if x.Row != 1 {
			continue
		}
		d := x.Col - u.Col
		if d < 0 {
			d = -d
		}
		if d < bd {
			bd, best = d, x
		}
	}
	if best != nil {
		return best
	}
	return b.pickFront(u)
}

func (b *battle) lowest(list []*BUnit) *BUnit {
	var best *BUnit
	for _, x := range list {
		if best == nil || x.Troops < best.Troops {
			best = x
		}
	}
	return best
}

func (b *battle) kill(src, dst *BUnit) {
	dst.Troops = 0
	dst.alive = false
	dst.st = nil
	dst.shield = 0
	b.emit(BEvent{T: "die", UID: dst.UID})
	if src != nil && src.passive != nil && src.passive.Key == "slayer" {
		src.Rage += int(src.passive.Value)
		if src.Rage > 100 {
			src.Rage = 100
		}
	}
}

// 造成伤害
func (b *battle) hit(src, dst *BUnit, mult float64, kind string, o hitOpt) int {
	if !dst.alive {
		return 0
	}
	dmg := src.atk * atkBase * mult * b.atkMod(src) * (0.45 + 0.55*src.ratio())
	dmg *= 150 / (150 + dst.def*b.defMod(dst))
	if src.Side == 1 {
		dmg *= b.atkMul
	}
	if dst.Side == 1 {
		dmg *= b.wall
		if o.siege > 0 {
			dmg *= 1 + o.siege
		}
	}
	crit := false
	if src.passive != nil {
		v := src.passive.Value
		switch src.passive.Key {
		case "first":
			if b.round == 1 {
				dmg *= 1 + v
			}
		case "strategist":
			if src.Row == 1 {
				dmg *= 1 + v
			}
		case "siege":
			if dst.Side == 1 {
				dmg *= 1 + v
			}
		case "crit":
			if b.rng.Float64() < v {
				dmg *= 1.5
				crit = true
			}
		}
	}
	if o.first > 0 && b.round == 1 {
		dmg *= 1 + o.first
	}
	if o.execT > 0 && dst.ratio() < o.execT {
		dmg *= 1 + o.execB
	}
	if dst.passive != nil && dst.passive.Key == "guard" {
		dmg *= 1 - dst.passive.Value
	}
	dmg *= 0.92 + b.rng.Float64()*0.16
	n := int(dmg)
	if n < 1 {
		n = 1
	}
	abs := 0
	if dst.shield > 0 {
		abs = n
		if abs > dst.shield {
			abs = dst.shield
		}
		dst.shield -= abs
		n -= abs
	}
	dst.Troops -= n
	if dst.Troops < 0 {
		dst.Troops = 0
	}
	k := kind
	if crit {
		k += "|crit"
	}
	b.emit(BEvent{T: "dmg", UID: src.UID, Dst: []int{dst.UID}, N: n, HP: dst.Troops, SH: dst.shield, Kind: k})
	if dst.Troops == 0 {
		b.kill(src, dst)
		return n
	}
	dst.Rage += 12
	if dst.Rage > 100 {
		dst.Rage = 100
	}
	if !o.noCounter && kind != "counter" && kind != "dot" {
		chance := dst.sum("counter")
		if dst.passive != nil && dst.passive.Key == "riposte" {
			chance += dst.passive.Value
		}
		if chance > 0 && b.rng.Float64() < chance {
			b.emit(BEvent{T: "attack", UID: dst.UID, Dst: []int{src.UID}, Kind: "counter"})
			b.hit(dst, src, 0.8, "counter", hitOpt{noCounter: true})
		}
	}
	return n
}

var negStatus = map[string]bool{
	"stun": true, "silence": true, "confuse": true, "burn": true, "poison": true,
	"atk_down": true, "def_down": true,
}

func (b *battle) addStatus(dst *BUnit, kind string, val float64, dur int) {
	for i := range dst.st {
		if dst.st[i].kind == kind {
			if val > dst.st[i].val {
				dst.st[i].val = val
			}
			if dur > dst.st[i].dur {
				dst.st[i].dur = dur
			}
			b.emit(BEvent{T: "st", UID: dst.UID, Kind: kind, Dur: dst.st[i].dur})
			return
		}
	}
	dst.st = append(dst.st, bStatus{kind, val, dur})
	b.emit(BEvent{T: "st", UID: dst.UID, Kind: kind, Dur: dur})
}

func (b *battle) applyEffect(src, t *BUnit, ef data.Effect) {
	if !t.alive && ef.Kind != "revive" {
		return
	}
	chance := ef.Chance
	if chance <= 0 {
		chance = 1
	}
	switch ef.Kind {
	case "stun", "silence", "confuse":
		if b.rng.Float64() >= chance {
			return
		}
		if t.passive != nil && t.passive.Key == "steady" && b.rng.Float64() < t.passive.Value {
			b.emit(BEvent{T: "resist", UID: t.UID, Kind: ef.Kind})
			return
		}
		b.addStatus(t, ef.Kind, 0, ef.Dur)
	case "taunt", "counter", "burn", "poison", "atk_up", "atk_down", "def_up", "def_down":
		if b.rng.Float64() >= chance {
			return
		}
		b.addStatus(t, ef.Kind, ef.Value, ef.Dur)
	case "shield":
		n := int(float64(t.Max) * ef.Value)
		t.shield += n
		b.emit(BEvent{T: "shield", UID: t.UID, N: n, SH: t.shield})
	case "heal":
		n := int(float64(t.Max) * ef.Value)
		if n < 1 {
			n = 1
		}
		if t.Troops+n > t.Max {
			n = t.Max - t.Troops
		}
		t.Troops += n
		b.emit(BEvent{T: "heal", UID: src.UID, Dst: []int{t.UID}, N: n, HP: t.Troops})
	case "cleanse":
		kept := t.st[:0]
		for _, s := range t.st {
			if !negStatus[s.kind] {
				kept = append(kept, s)
			} else {
				b.emit(BEvent{T: "st", UID: t.UID, Kind: s.kind, Dur: -1})
			}
		}
		t.st = kept
	case "rage":
		t.Rage += int(ef.Value)
		if t.Rage > 100 {
			t.Rage = 100
		}
		b.emit(BEvent{T: "rage", UID: t.UID, N: t.Rage})
	case "rage_down":
		t.Rage -= int(ef.Value)
		if t.Rage < 0 {
			t.Rage = 0
		}
		b.emit(BEvent{T: "rage", UID: t.UID, N: t.Rage})
	case "revive":
		if t.alive {
			return
		}
		t.alive = true
		t.st = nil
		t.shield = 0
		t.Troops = int(float64(t.Max) * ef.Value)
		b.emit(BEvent{T: "revive", UID: src.UID, Dst: []int{t.UID}, HP: t.Troops})
	case "convert":
		if t.ratio() < float64(ef.Dur)/100 && b.rng.Float64() < chance {
			b.emit(BEvent{T: "convert", UID: src.UID, Dst: []int{t.UID}})
			b.kill(src, t)
		}
	}
}

func (b *battle) cast(u *BUnit) {
	s := u.skillDef
	targets := []*BUnit{}
	hits := s.Hits
	if hits < 1 {
		hits = 1
	}
	switch s.Target {
	case "enemy_one":
		targets = []*BUnit{b.pickFront(u)}
	case "enemy_back":
		targets = []*BUnit{b.pickBack(u)}
	case "enemy_low":
		targets = []*BUnit{b.lowest(b.enemies(u))}
	case "enemy_row":
		t := b.pickFront(u)
		if t != nil {
			for _, x := range b.enemies(u) {
				if x.Row == t.Row {
					targets = append(targets, x)
				}
			}
		}
	case "enemy_col":
		t := b.pickFront(u)
		if t != nil {
			for _, x := range b.enemies(u) {
				if x.Col == t.Col {
					targets = append(targets, x)
				}
			}
		}
	case "enemy_all":
		targets = b.enemies(u)
	case "ally_low":
		targets = []*BUnit{b.lowest(b.allies(u))}
	case "allies":
		targets = b.allies(u)
	case "self":
		targets = []*BUnit{u}
	case "ally_dead":
		for _, x := range b.units {
			if x.Side == u.Side && !x.alive {
				targets = append(targets, x)
				break
			}
		}
		if len(targets) == 0 {
			targets = []*BUnit{b.lowest(b.allies(u))}
		}
	}
	dst := make([]int, 0, len(targets))
	for _, t := range targets {
		if t != nil {
			dst = append(dst, t.UID)
		}
	}
	b.emit(BEvent{T: "skill", UID: u.UID, Name: u.Skill, Text: u.SkillD, Dst: dst})

	var opt hitOpt
	for _, ef := range s.Effects {
		switch ef.Kind {
		case "siege":
			opt.siege += ef.Value
		case "first":
			opt.first += ef.Value
		case "execute":
			opt.execT, opt.execB = float64(ef.Dur)/100, ef.Value
		case "wallbreak":
			if u.Side == 0 {
				b.wall *= 1 - ef.Value
			}
		}
	}
	total := 0
	if s.Mult > 0 {
		mult := s.Mult * u.power
		if s.Target == "enemy_random" {
			for h := 0; h < hits; h++ {
				pool := b.enemies(u)
				if s.Back {
					back := []*BUnit{}
					for _, x := range pool {
						if x.Row == 1 {
							back = append(back, x)
						}
					}
					if len(back) > 0 {
						pool = back
					}
				}
				if len(pool) == 0 {
					break
				}
				t := pool[b.rng.Intn(len(pool))]
				targets = append(targets, t)
				total += b.hit(u, t, mult, "skill", opt)
			}
		} else {
			for _, t := range targets {
				if t != nil && t.alive {
					total += b.hit(u, t, mult, "skill", opt)
				}
			}
		}
	}
	for _, ef := range s.Effects {
		switch ef.Kind {
		case "siege", "first", "execute", "wallbreak":
			continue
		case "lifesteal":
			if total > 0 && u.alive {
				n := int(float64(total) * ef.Value)
				if u.Troops+n > u.Max {
					n = u.Max - u.Troops
				}
				u.Troops += n
				b.emit(BEvent{T: "heal", UID: u.UID, Dst: []int{u.UID}, N: n, HP: u.Troops, Kind: "lifesteal"})
			}
			continue
		}
		var ts []*BUnit
		switch ef.To {
		case "self":
			ts = []*BUnit{u}
		case "allies":
			ts = b.allies(u)
		case "enemies":
			ts = b.enemies(u)
		default:
			ts = targets
		}
		for _, t := range ts {
			if t != nil {
				b.applyEffect(u, t, ef)
			}
		}
	}
}

func (b *battle) normal(u *BUnit) {
	t := b.pickFront(u)
	if t == nil {
		return
	}
	b.emit(BEvent{T: "attack", UID: u.UID, Dst: []int{t.UID}})
	b.hit(u, t, 1.0, "normal", hitOpt{})
}

func (b *battle) tick(u *BUnit) {
	kept := u.st[:0]
	for _, s := range u.st {
		s.dur--
		if s.dur <= 0 {
			b.emit(BEvent{T: "st", UID: u.UID, Kind: s.kind, Dur: -1})
			continue
		}
		kept = append(kept, s)
	}
	u.st = kept
}

func (b *battle) act(u *BUnit) {
	b.emit(BEvent{T: "turn", UID: u.UID})
	// 持续伤害
	for _, s := range u.st {
		if s.kind != "burn" && s.kind != "poison" {
			continue
		}
		n := int(u.atk*atkBase*s.val*(0.92+b.rng.Float64()*0.16)) + 1
		if u.shield > 0 {
			abs := n
			if abs > u.shield {
				abs = u.shield
			}
			u.shield -= abs
			n -= abs
		}
		u.Troops -= n
		if u.Troops < 0 {
			u.Troops = 0
		}
		b.emit(BEvent{T: "dmg", UID: u.UID, Dst: []int{u.UID}, N: n, HP: u.Troops, SH: u.shield, Kind: "dot"})
		if u.Troops == 0 {
			b.kill(nil, u)
			return
		}
	}
	if u.has("stun") {
		b.emit(BEvent{T: "skip", UID: u.UID})
		b.tick(u)
		return
	}
	if u.has("confuse") {
		pool := []*BUnit{}
		for _, x := range b.allies(u) {
			if x != u {
				pool = append(pool, x)
			}
		}
		if len(pool) > 0 {
			t := pool[b.rng.Intn(len(pool))]
			b.emit(BEvent{T: "attack", UID: u.UID, Dst: []int{t.UID}, Kind: "confuse"})
			b.hit(u, t, 1.0, "normal", hitOpt{noCounter: true})
		}
		u.Rage += 34
	} else if u.Rage >= 100 && u.skillDef != nil && !u.has("silence") {
		u.Rage = 0
		b.cast(u)
	} else {
		b.normal(u)
		u.Rage += 34
	}
	if u.Rage > 100 {
		u.Rage = 100
	}
	if u.alive && u.passive != nil && u.passive.Key == "medic" {
		n := int(float64(u.Max) * u.passive.Value)
		if u.Troops+n > u.Max {
			n = u.Max - u.Troops
		}
		if n > 0 {
			u.Troops += n
			b.emit(BEvent{T: "heal", UID: u.UID, Dst: []int{u.UID}, N: n, HP: u.Troops, Kind: "medic"})
		}
	}
	if u.alive {
		b.tick(u)
	}
}

func (b *battle) alive(side int) int {
	n := 0
	for _, u := range b.units {
		if u.alive && u.Side == side {
			n++
		}
	}
	return n
}

// RunBattle 执行一场 6v6 对战并返回战报
func RunBattle(att, def []*BUnit, defLv int, rng *rand.Rand) *Report {
	b := &battle{rng: rng}
	b.atkMul, b.wall = DefBonus(defLv)
	uid := 0
	for _, u := range att {
		u.UID = uid
		uid++
		b.units = append(b.units, u)
	}
	for _, u := range def {
		u.UID = uid
		uid++
		b.units = append(b.units, u)
	}
	rep := &Report{Units: b.units, DefLv: defLv}
	for _, u := range b.units {
		u.initPassive()
		if u.Side == 0 {
			rep.AttTotal += u.Troops
		} else {
			rep.DefTotal += u.Troops
		}
	}
	b.emit(BEvent{T: "start"})
	winner := -1
	for b.round = 1; b.round <= MaxRounds; b.round++ {
		b.emit(BEvent{T: "round", Round: b.round})
		order := make([]*BUnit, 0, len(b.units))
		for _, u := range b.units {
			if u.alive {
				order = append(order, u)
			}
		}
		// 速度高的先手，速度相同守方先行动（守城优势）
		for i := 1; i < len(order); i++ {
			for j := i; j > 0 && (order[j].SPD > order[j-1].SPD ||
				(order[j].SPD == order[j-1].SPD && order[j].Side > order[j-1].Side)); j-- {
				order[j], order[j-1] = order[j-1], order[j]
			}
		}
		for _, u := range order {
			if u.alive {
				b.act(u)
			}
			if b.alive(0) == 0 || b.alive(1) == 0 {
				break
			}
		}
		if b.alive(0) == 0 || b.alive(1) == 0 {
			break
		}
	}
	if b.alive(0) > 0 && b.alive(1) > 0 {
		winner = 1 // 久攻不下，守方胜
	} else if b.alive(1) == 0 {
		winner = 0
	} else {
		winner = 1
	}
	rep.Rounds = b.round
	rep.Winner = winner
	for _, u := range b.units {
		loss := u.Max - u.Troops
		if u.Side == 0 {
			rep.AttLoss += loss
		} else {
			rep.DefLoss += loss
		}
	}
	b.emit(BEvent{T: "end", Win: winner})
	rep.Events = b.ev
	return rep
}
