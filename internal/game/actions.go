package game

import (
	"errors"
	"math"
	"time"

	"wangcheng/internal/data"
)

func (r *Room) playing() error {
	if r.Status != "playing" {
		return errors.New("对局尚未开始或已结束")
	}
	return nil
}

func (r *Room) actor(pid int) (*Player, error) {
	p := r.playerByID(pid)
	if p == nil {
		return nil, errors.New("玩家不存在")
	}
	if !p.Alive {
		return nil, errors.New("你已出局")
	}
	return p, nil
}

func hasEmpty(g *Group) bool {
	for _, c := range g.Slots {
		if c == 0 {
			return true
		}
	}
	return false
}

// Recruit 花费银两招募人物
func (r *Room) Recruit(pid, charID int) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.playing(); err != nil {
		return err
	}
	p, err := r.actor(pid)
	if err != nil {
		return err
	}
	ch := data.CharByID(charID)
	if ch == nil {
		return errors.New("人物不存在")
	}
	if _, ok := p.Chars[charID]; ok {
		return errors.New(ch.Name + "已在你麾下")
	}
	if p.Silver < float64(ch.Cost) {
		return errors.New("银两不足")
	}
	p.Silver -= float64(ch.Cost)
	oc := &OwnedChar{CharID: charID}
	for _, g := range p.Groups {
		if g.Marching || !hasEmpty(g) {
			continue
		}
		for i, c := range g.Slots {
			if c == 0 {
				g.Slots[i] = charID
				oc.Group, oc.Slot = g.ID, i
				break
			}
		}
		break
	}
	p.Chars[charID] = oc
	r.dirty = true
	return nil
}

// CreateGroup 新建一支六人军团
func (r *Room) CreateGroup(pid int) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.playing(); err != nil {
		return err
	}
	p, err := r.actor(pid)
	if err != nil {
		return err
	}
	if len(p.Groups) >= MaxGroups {
		return errors.New("最多编成 6 支军团")
	}
	names := []string{"第一军", "第二军", "第三军", "第四军", "第五军", "第六军"}
	g := &Group{ID: r.NextID, Name: names[len(p.Groups)]}
	r.NextID++
	p.Groups = append(p.Groups, g)
	r.dirty = true
	return nil
}

// SetSlot 调整队内站位（0-2 前排，3-5 后排）；cid 为 0 表示移出队伍
func (r *Room) SetSlot(pid int, gid int64, slot, cid int) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.playing(); err != nil {
		return err
	}
	p, err := r.actor(pid)
	if err != nil {
		return err
	}
	g := p.groupByID(gid)
	if g == nil {
		return errors.New("军团不存在")
	}
	if g.Marching {
		return errors.New("军团正在出征中")
	}
	if slot < 0 || slot > 5 {
		return errors.New("站位无效")
	}
	if cid == 0 {
		if old := g.Slots[slot]; old != 0 {
			oc := p.Chars[old]
			oc.Group, oc.Slot = 0, 0
			g.Slots[slot] = 0
		}
		r.dirty = true
		return nil
	}
	oc := p.Chars[cid]
	if oc == nil {
		return errors.New("尚未招募该人物")
	}
	og, os := oc.Group, oc.Slot
	if og == gid && os == slot {
		return nil
	}
	var g2 *Group
	if og != 0 {
		g2 = p.groupByID(og)
		if g2 == nil {
			return errors.New("原军团不存在")
		}
		if g2.Marching {
			return errors.New("该人物所在军团正在出征中")
		}
	}
	other := g.Slots[slot]
	if og == gid {
		g.Slots[slot], g.Slots[os] = cid, other
		oc.Slot = slot
		if other != 0 {
			p.Chars[other].Slot = os
		}
	} else {
		if g2 != nil {
			g2.Slots[os] = 0
		}
		g.Slots[slot] = cid
		oc.Group, oc.Slot = gid, slot
		if other != 0 {
			o2 := p.Chars[other]
			if g2 != nil {
				g2.Slots[os] = other
				o2.Group, o2.Slot = og, os
			} else {
				o2.Group, o2.Slot = 0, 0
			}
		}
	}
	r.dirty = true
	return nil
}

// FillTroops 募兵：补满指定人物（gid=0 且 cid>0）或整支军团的兵力
func (r *Room) FillTroops(pid int, gid int64, cid int) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.playing(); err != nil {
		return 0, err
	}
	p, err := r.actor(pid)
	if err != nil {
		return 0, err
	}
	var list []*OwnedChar
	if cid > 0 {
		oc := p.Chars[cid]
		if oc == nil {
			return 0, errors.New("尚未招募该人物")
		}
		if oc.Group != 0 && p.groupByID(oc.Group).Marching {
			return 0, errors.New("军团正在出征中")
		}
		list = []*OwnedChar{oc}
	} else {
		g := p.groupByID(gid)
		if g == nil {
			return 0, errors.New("军团不存在")
		}
		if g.Marching {
			return 0, errors.New("军团正在出征中")
		}
		for _, c := range g.Slots {
			if c != 0 {
				list = append(list, p.Chars[c])
			}
		}
	}
	need := 0
	for _, oc := range list {
		if hp := data.CharByID(oc.CharID).HP; hp > oc.Troops {
			need += hp - oc.Troops
		}
	}
	if need == 0 {
		return 0, errors.New("兵力已满")
	}
	afford := need
	if v := int(p.Silver / TroopSilver); v < afford {
		afford = v
	}
	if v := int(p.Grain / TroopGrain); v < afford {
		afford = v
	}
	if v := int(p.Pop / TroopPop); v < afford {
		afford = v
	}
	if afford <= 0 {
		return 0, errors.New("人口、银两或粮草不足")
	}
	left := afford
	for _, oc := range list {
		hp := data.CharByID(oc.CharID).HP
		n := hp - oc.Troops
		if n > left {
			n = left
		}
		if n > 0 {
			oc.Troops += n
			left -= n
		}
	}
	p.Silver -= float64(afford) * TroopSilver
	p.Grain -= float64(afford) * TroopGrain
	p.Pop -= float64(afford) * TroopPop
	r.dirty = true
	return afford, nil
}

// Upgrade 升级城池：silver 银两坊 / grain 农田 / pop 民居 / def 城防
func (r *Room) Upgrade(pid, cityID int, kind string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.playing(); err != nil {
		return err
	}
	p, err := r.actor(pid)
	if err != nil {
		return err
	}
	c := r.Cities[cityID]
	if c == nil {
		return errors.New("城池不存在")
	}
	if c.Owner != p.ID {
		return errors.New("只能升级自己的城池")
	}
	var lv *int
	switch kind {
	case "silver":
		lv = &c.SL
	case "grain":
		lv = &c.GL
	case "pop":
		lv = &c.PL
	case "def":
		lv = &c.DL
	default:
		return errors.New("升级类型无效")
	}
	if *lv >= MaxLevel {
		return errors.New("已达最高等级")
	}
	cost := UpgradeCost(kind, *lv, cityTier(cityID))
	if p.Silver < float64(cost) {
		return errors.New("银两不足")
	}
	p.Silver -= float64(cost)
	*lv++
	r.dirty = true
	return nil
}

// Garrison 调遣军团驻守自己的城池
func (r *Room) Garrison(pid int, gid int64, cityID int) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.playing(); err != nil {
		return err
	}
	p, err := r.actor(pid)
	if err != nil {
		return err
	}
	g := p.groupByID(gid)
	if g == nil {
		return errors.New("军团不存在")
	}
	if g.Marching {
		return errors.New("军团正在出征中")
	}
	c := r.Cities[cityID]
	if c == nil || c.Owner != p.ID {
		return errors.New("只能驻守自己的城池")
	}
	if g.CityID == cityID {
		return nil
	}
	old := g.CityID
	if other := c.Garrison; other != 0 && other != g.ID {
		if g2 := p.groupByID(other); g2 != nil {
			g2.CityID = old
		}
	}
	if old != 0 && r.Cities[old] != nil && r.Cities[old].Garrison == g.ID {
		r.Cities[old].Garrison = c.Garrison
		if c.Garrison == g.ID {
			r.Cities[old].Garrison = 0
		}
	}
	c.Garrison = g.ID
	g.CityID = cityID
	r.dirty = true
	return nil
}

// March 出征：只能攻打与驻地有栈道相连的城池
func (r *Room) March(pid int, gid int64, target int) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.playing(); err != nil {
		return err
	}
	p, err := r.actor(pid)
	if err != nil {
		return err
	}
	g := p.groupByID(gid)
	if g == nil {
		return errors.New("军团不存在")
	}
	if g.Marching {
		return errors.New("军团正在出征中")
	}
	if g.CityID == 0 || r.Cities[g.CityID] == nil || r.Cities[g.CityID].Owner != p.ID {
		return errors.New("军团需先驻守自己的城池")
	}
	tc := r.Cities[target]
	if tc == nil {
		return errors.New("城池不存在")
	}
	if tc.Owner == p.ID {
		return errors.New("该城池已是你的领地")
	}
	if !data.IsNeighbor(g.CityID, target) {
		return errors.New("两城之间没有栈道相连")
	}
	if !r.groupReady(p, g) {
		return errors.New("军团需满 6 人且人人有兵")
	}
	dist := 0.0
	if a, b := data.CityByID(g.CityID), data.CityByID(target); a != nil && b != nil {
		dx, dy := a.X-b.X, a.Y-b.Y
		dist = math.Sqrt(dx*dx + dy*dy)
	}
	now := time.Now().Unix()
	m := &March{ID: r.NextID, PID: p.ID, GID: g.ID, From: g.CityID, To: target, Start: now, Arrive: now + MarchSeconds(dist)}
	r.NextID++
	g.Marching = true
	r.Marches = append(r.Marches, m)
	r.dirty = true
	return nil
}
