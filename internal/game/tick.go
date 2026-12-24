package game

import (
	"time"

	"wangcheng/internal/data"
)

// Tick 每秒调用一次：结算产出、处理到期的出征、存档并推送状态
func (h *Hub) Tick() {
	now := time.Now().Unix()
	for _, r := range h.roomList() {
		r.mu.Lock()
		if r.Status == "playing" {
			for _, p := range r.Players {
				if !p.Alive {
					continue
				}
				var sv, gr, pp, cap float64
				for _, c := range r.Cities {
					if c.Owner == p.ID {
						a, b, d, e := r.cityRates(c)
						sv += a
						gr += b
						pp += d
						cap += e
					}
				}
				p.Silver += sv
				p.Grain += gr
				p.Pop += pp
				if p.Pop > cap {
					p.Pop = cap
				}
			}
			for i := 0; i < len(r.Marches); {
				m := r.Marches[i]
				if m.Arrive <= now {
					r.Marches = append(r.Marches[:i], r.Marches[i+1:]...)
					h.resolveMarch(r, m)
				} else {
					i++
				}
			}
		}
		if r.dirty && now-r.saveAt >= 10 {
			h.saveRoom(r)
			r.dirty = false
			r.saveAt = now
		}
		r.pushLocked()
		r.mu.Unlock()
	}
}

func (r *Room) moveGroup(p *Player, g *Group, cityID int) {
	old := g.CityID
	if old != 0 && r.Cities[old] != nil && r.Cities[old].Garrison == g.ID {
		r.Cities[old].Garrison = 0
	}
	g.CityID = cityID
	r.Cities[cityID].Garrison = g.ID
}

func (r *Room) eliminate(p *Player) {
	p.Alive = false
	p.ElimAt = time.Now().Unix()
	p.Groups = nil
	p.Chars = map[int]*OwnedChar{}
	kept := r.Marches[:0]
	for _, m := range r.Marches {
		if m.PID != p.ID {
			kept = append(kept, m)
		}
	}
	r.Marches = kept
}

// resolveMarch 大军抵达：与守方进行 6v6 对战
func (h *Hub) resolveMarch(r *Room, m *March) {
	p := r.playerByID(m.PID)
	if p == nil || !p.Alive {
		return
	}
	g := p.groupByID(m.GID)
	if g == nil {
		return
	}
	g.Marching = false
	city := r.Cities[m.To]
	if city == nil {
		return
	}
	if city.Owner == p.ID { // 已被友军拿下，直接进驻
		r.moveGroup(p, g, m.To)
		r.dirty = true
		return
	}
	// 攻方
	att := make([]*BUnit, 0, 6)
	attOC := make([]*OwnedChar, 0, 6)
	for slot, cid := range g.Slots {
		if cid == 0 {
			continue
		}
		oc := p.Chars[cid]
		att = append(att, makeUnit(data.CharByID(cid), oc.Troops, 0, slot/3, slot%3))
		attOC = append(attOC, oc)
	}
	// 守方
	tier := cityTier(city.ID)
	bonus := GarrisonBonus(city.DL, tier)
	var def []*BUnit
	var defP *Player
	var defG *Group
	var defOC []*OwnedChar
	rep := &Report{ID: r.NextID, Time: time.Now().Unix(), Room: r.Code, CityID: city.ID, DefLv: city.DL, AttPID: p.ID, AttName: p.Name, AttColor: p.Color}
	r.NextID++
	if cc := data.CityByID(city.ID); cc != nil {
		rep.CityName = cc.Name
	}
	if city.Owner != 0 {
		defP = r.playerByID(city.Owner)
		rep.DefPID, rep.DefName, rep.DefColor = defP.ID, defP.Name, defP.Color
		if city.Garrison != 0 {
			if defG = defP.groupByID(city.Garrison); defG != nil {
				for slot, cid := range defG.Slots {
					if cid == 0 {
						continue
					}
					oc := defP.Chars[cid]
					u := makeUnit(data.CharByID(cid), oc.Troops, 1, slot/3, slot%3)
					u.Troops += bonus
					u.Max += bonus
					def = append(def, u)
					defOC = append(defOC, oc)
				}
			}
		}
	} else {
		rep.DefName = "守军"
		rep.DefColor = "#7a6a55"
	}
	if len(def) == 0 {
		def = DefendersOf(city.DL, tier)
		rep.DefGained = "城防兵"
	}
	b := RunBattle(att, def, city.DL, h.rng)
	rep.Winner, rep.Rounds = b.Winner, b.Rounds
	rep.AttLoss, rep.DefLoss = b.AttLoss, b.DefLoss
	rep.AttTotal, rep.DefTotal = b.AttTotal, b.DefTotal
	rep.Units, rep.Events = b.Units, b.Events
	// 写回兵力
	for i, u := range att {
		attOC[i].Troops = u.Troops
	}
	for i, u := range def {
		if i >= len(defOC) {
			break
		}
		left := u.Troops - bonus
		if !u.alive || left < 0 {
			left = 0
		}
		if left > defOC[i].Troops {
			left = defOC[i].Troops
		}
		defOC[i].Troops = left
	}
	if b.Winner == 0 {
		// 攻方占领城池
		if defG != nil {
			defG.CityID = 0
		}
		city.Owner = p.ID
		city.SL, city.GL, city.PL = 1, 1, 1
		city.DL = city.DL / 2
		if city.DL < 1 {
			city.DL = 1
		}
		city.Garrison = g.ID
		g.CityID = city.ID
		p.Wins++
		if defP != nil {
			defP.Losses++
			if defP.cityCount(r) == 0 {
				r.eliminate(defP)
			}
		}
		if p.cityCount(r) == len(r.Cities) {
			r.Status = "finished"
			r.Winner = p.ID
			r.EndedAt = time.Now().Unix()
		}
	} else {
		p.Losses++
		if defP != nil {
			defP.Wins++
		}
	}
	h.saveReport(r, rep)
	r.dirty = true
}
