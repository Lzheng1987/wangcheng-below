package game

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	mathrand "math/rand"
	"sort"
	"strings"
	"sync"
	"time"

	"wangcheng/internal/data"
)

func jsonMarshal(v any) ([]byte, error) { return json.Marshal(v) }

// Hub 房间管理
type Hub struct {
	mu    sync.Mutex
	rooms map[string]*Room
	store *Store
	rng   *mathrand.Rand
}

// NewHub 创建房间管理器并恢复未结束的牌局
func NewHub(store *Store) *Hub {
	h := &Hub{
		rooms: map[string]*Room{},
		store: store,
		rng:   mathrand.New(mathrand.NewSource(time.Now().UnixNano())),
	}
	for _, r := range store.LoadRooms() {
		r.init()
		r.reportsDb = store.LoadReports(r.Code)
		h.rooms[r.Code] = r
	}
	return h
}

func (r *Room) init() {
	for _, p := range r.Players {
		if p.clients == nil {
			p.clients = map[chan []byte]bool{}
		}
		if p.Chars == nil {
			p.Chars = map[int]*OwnedChar{}
		}
	}
	if r.Cities == nil {
		r.Cities = map[int]*City{}
	}
}

func randToken() string {
	b := make([]byte, 16)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func (h *Hub) newCode() string {
	const chars = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	for {
		b := make([]byte, 4)
		for i := range b {
			b[i] = chars[h.rng.Intn(len(chars))]
		}
		code := string(b)
		if _, ok := h.rooms[code]; !ok {
			return code
		}
	}
}

func cleanName(name string) string {
	name = strings.TrimSpace(name)
	rs := []rune(name)
	if len(rs) > 12 {
		rs = rs[:12]
	}
	if len(rs) == 0 {
		name = "无名氏"
	} else {
		name = string(rs)
	}
	return name
}

func (h *Hub) addPlayer(r *Room, name string) *Player {
	id := 1
	for _, p := range r.Players {
		if p.ID >= id {
			id = p.ID + 1
		}
	}
	p := &Player{
		ID: id, Name: cleanName(name), Token: randToken(),
		Color: playerColors[(id-1)%len(playerColors)],
		Chars: map[int]*OwnedChar{}, Alive: true, JoinAt: time.Now().Unix(),
		clients: map[chan []byte]bool{},
	}
	r.Players = append(r.Players, p)
	return p
}

// CreateRoom 创建房间
func (h *Hub) CreateRoom(name string) (*Room, *Player) {
	h.mu.Lock()
	defer h.mu.Unlock()
	r := &Room{
		Code: h.newCode(), Status: "waiting", NextID: 1,
		CreatedAt: time.Now().Unix(), Cities: map[int]*City{},
	}
	r.init()
	p := h.addPlayer(r, name)
	r.HostID = p.ID
	h.rooms[r.Code] = r
	h.store.SaveRoom(r)
	return r, p
}

// JoinRoom 加入房间
func (h *Hub) JoinRoom(code, name string) (*Room, *Player, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	r, ok := h.rooms[strings.ToUpper(strings.TrimSpace(code))]
	if !ok {
		return nil, nil, errors.New("房间不存在")
	}
	if r.Status != "waiting" {
		return nil, nil, errors.New("该房间已开局")
	}
	if len(r.Players) >= MaxPlayers {
		return nil, nil, errors.New("房间已满（最多 4 人）")
	}
	p := h.addPlayer(r, name)
	h.store.SaveRoom(r)
	r.Push()
	return r, p, nil
}

// Find 按令牌查找玩家
func (h *Hub) Find(token string) (*Room, *Player) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, r := range h.rooms {
		for _, p := range r.Players {
			if p.Token == token {
				return r, p
			}
		}
	}
	return nil, nil
}

// RoomBrief 大厅房间摘要
type RoomBrief struct {
	Code   string `json:"code"`
	Host   string `json:"host"`
	Count  int    `json:"count"`
	Status string `json:"status"`
}

// ListRooms 等待中的房间
func (h *Hub) ListRooms() []RoomBrief {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := []RoomBrief{}
	for _, r := range h.rooms {
		if r.Status != "waiting" {
			continue
		}
		b := RoomBrief{Code: r.Code, Count: len(r.Players), Status: r.Status}
		for _, p := range r.Players {
			if p.ID == r.HostID {
				b.Host = p.Name
			}
		}
		out = append(out, b)
	}
	return out
}

// StartGame 房主开局：每人随机占领一座城池
func (h *Hub) StartGame(r *Room, p *Player) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.Status != "waiting" {
		return errors.New("游戏已经开始")
	}
	if r.HostID != p.ID {
		return errors.New("只有房主可以开始游戏")
	}
	h.startLocked(r)
	h.store.SaveRoom(r)
	return nil
}

func (h *Hub) startLocked(r *Room) {
	rng := h.rng
	// 城池初始化
	for _, c := range data.Cities {
		dl := 1
		if c.Tier == 2 {
			dl = 3
		} else if c.Tier == 3 {
			dl = 5
		}
		r.Cities[c.ID] = &City{ID: c.ID, SL: 1, GL: 1, PL: 1, DL: dl}
	}
	// 随机起始城池：尽量彼此拉开距离
	order := make([]int, len(data.Cities))
	for i := range order {
		order[i] = i
	}
	rng.Shuffle(len(order), func(i, j int) { order[i], order[j] = order[j], order[i] })
	starts := []int{}
	for _, minDist := range []float64{520, 380, 260, 0} {
		for _, idx := range order {
			if len(starts) >= len(r.Players) {
				break
			}
			c := &data.Cities[idx]
			ok := true
			for _, s := range starts {
				if !farEnough(c, data.CityByID(s), minDist) {
					ok = false
					break
				}
			}
			if ok && !contains(starts, c.ID) {
				starts = append(starts, c.ID)
			}
		}
	}
	// 起始军团：3 武将前排，后排 2 谋士 1 武将
	gen, str := []int{}, []int{}
	for _, ch := range data.Chars {
		if ch.Rarity != 1 {
			continue
		}
		if ch.Kind == data.G {
			gen = append(gen, ch.ID)
		} else {
			str = append(str, ch.ID)
		}
	}
	for i, p := range r.Players {
		p.Silver, p.Grain, p.Pop = StartSilver, StartGrain, StartPop
		p.Alive = true
		p.Chars = map[int]*OwnedChar{}
		p.Groups = nil
		cityID := starts[i]
		g := &Group{ID: r.NextID, Name: "第一军", CityID: cityID}
		r.NextID++
		pick := func(pool []int) int {
			return pool[rng.Intn(len(pool))]
		}
		g.Slots[0], g.Slots[1], g.Slots[2] = pick(gen), pick(gen), pick(gen)
		g.Slots[3], g.Slots[4], g.Slots[5] = pick(str), pick(gen), pick(str)
		for slot, cid := range g.Slots {
			p.Chars[cid] = &OwnedChar{CharID: cid, Troops: data.CharByID(cid).HP, Group: g.ID, Slot: slot}
		}
		p.Groups = append(p.Groups, g)
		r.Cities[cityID].Owner = p.ID
		r.Cities[cityID].Garrison = g.ID
	}
	r.Status = "playing"
	r.StartedAt = time.Now().Unix()
	r.Winner = 0
	r.Marches = nil
	r.dirty = true
}

func farEnough(a, b *data.City, d float64) bool {
	dx, dy := a.X-b.X, a.Y-b.Y
	return dx*dx+dy*dy >= d*d
}

func contains(list []int, v int) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

// Restart 房主重开一局
func (h *Hub) Restart(r *Room, p *Player) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.HostID != p.ID {
		return errors.New("只有房主可以重开")
	}
	if r.Status != "finished" {
		return errors.New("对局尚未结束")
	}
	for _, pl := range r.Players {
		pl.Alive = true
		pl.Wins, pl.Losses = 0, 0
		pl.Chars = map[int]*OwnedChar{}
		pl.Groups = nil
		pl.Silver, pl.Grain, pl.Pop = 0, 0, 0
	}
	r.Status = "waiting"
	r.Winner = 0
	r.EndedAt = 0
	r.Cities = map[int]*City{}
	r.Marches = nil
	r.Reports = nil
	r.reportsDb = map[int64]*Report{}
	h.store.ClearRoom(r.Code)
	h.store.SaveRoom(r)
	return nil
}

// —— 状态快照 ——

type playerInfo struct {
	ID     int    `json:"id"`
	Name   string `json:"name"`
	Color  string `json:"color"`
	Alive  bool   `json:"alive"`
	Cities int    `json:"cities"`
	Wins   int    `json:"wins"`
	Losses int    `json:"losses"`
	Online bool   `json:"online"`
}

type roomInfo struct {
	Code      string       `json:"code"`
	Status    string       `json:"status"`
	HostID    int          `json:"hostId"`
	Winner    int          `json:"winner"`
	Total     int          `json:"total"`
	StartedAt int64        `json:"startedAt"`
	Players   []playerInfo `json:"players"`
}

type groupInfo struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	CityID   int    `json:"city"`
	Slots    [6]int `json:"slots"`
	Troops   [6]int `json:"troops"`
	Total    int    `json:"total"`
	Ready    bool   `json:"ready"`
	Marching bool   `json:"marching"`
	MarchTo  int    `json:"marchTo,omitempty"`
}

type charInfo struct {
	T int   `json:"t"`
	G int64 `json:"g"`
	S int   `json:"s"`
}

type ratesInfo struct {
	Silver int `json:"silver"`
	Grain  int `json:"grain"`
	Pop    int `json:"pop"`
}

type meInfo struct {
	ID     int               `json:"id"`
	Name   string            `json:"name"`
	Color  string            `json:"color"`
	Silver int               `json:"silver"`
	Grain  int               `json:"grain"`
	Pop    int               `json:"pop"`
	PopCap int               `json:"popCap"`
	Rates  ratesInfo         `json:"rates"`
	Groups []groupInfo       `json:"groups"`
	Chars  map[int]charInfo  `json:"chars"`
}

type cityInfo struct {
	ID       int     `json:"id"`
	Owner    int     `json:"owner"`
	SL       int     `json:"sl"`
	GL       int     `json:"gl"`
	PL       int     `json:"pl"`
	DL       int     `json:"dl"`
	Garrison int64   `json:"garrison"`
	Troops   int     `json:"troops"`
	Silver   int     `json:"silver"`
	Grain    int     `json:"grain"`
	Pop      int     `json:"pop"`
	Cap      int     `json:"cap"`
	Bonus    [3]int  `json:"bonus"` // 驻守加成百分比：银两、粮草、人口
}

type marchInfo struct {
	ID     int64 `json:"id"`
	PID    int   `json:"pid"`
	GID    int64 `json:"gid"`
	From   int   `json:"from"`
	To     int   `json:"to"`
	Start  int64 `json:"start"`
	Arrive int64 `json:"arrive"`
	Troops int   `json:"troops"`
}

type reportBrief struct {
	ID       int64  `json:"id"`
	Time     int64  `json:"time"`
	CityID   int    `json:"cityId"`
	CityName string `json:"cityName"`
	AttPID   int    `json:"attPid"`
	AttName  string `json:"attName"`
	DefPID   int    `json:"defPid"`
	DefName  string `json:"defName"`
	Winner   int    `json:"winner"`
	Rounds   int    `json:"rounds"`
	AttLoss  int    `json:"attLoss"`
	DefLoss  int    `json:"defLoss"`
}

type snapshot struct {
	Room    roomInfo      `json:"room"`
	Me      *meInfo       `json:"me"`
	Cities  []cityInfo    `json:"cities"`
	Marches []marchInfo   `json:"marches"`
	Reports []reportBrief `json:"reports"`
	Now     int64         `json:"now"`
}

// Snapshot 生成某位玩家视角的完整状态
func (r *Room) Snapshot(pid int) *snapshot {
	s := &snapshot{Now: time.Now().UnixMilli(), Cities: make([]cityInfo, 0, len(r.Cities))}
	s.Room = roomInfo{
		Code: r.Code, Status: r.Status, HostID: r.HostID, Winner: r.Winner,
		Total: len(data.Cities), StartedAt: r.StartedAt,
		Players: make([]playerInfo, 0, len(r.Players)),
	}
	for _, p := range r.Players {
		s.Room.Players = append(s.Room.Players, playerInfo{
			ID: p.ID, Name: p.Name, Color: p.Color, Alive: p.Alive,
			Cities: p.cityCount(r), Wins: p.Wins, Losses: p.Losses, Online: len(p.clients) > 0,
		})
	}
	for _, c := range r.Cities {
		ci := cityInfo{ID: c.ID, Owner: c.Owner, SL: c.SL, GL: c.GL, PL: c.PL, DL: c.DL, Garrison: c.Garrison}
		sv, gr, pp, cap := r.cityRates(c)
		ci.Silver, ci.Grain, ci.Pop, ci.Cap = int(sv), int(gr), int(pp), int(cap)
		tr, fm, pe := r.govBonus(c)
		ci.Bonus = [3]int{int(tr * 100), int(fm * 100), int(pe * 100)}
		if c.Garrison != 0 {
			if p := r.playerByID(c.Owner); p != nil {
				if g := p.groupByID(c.Garrison); g != nil {
					ci.Troops = r.groupTroops(p, g)
				}
			}
		} else {
			ci.Troops = 6 * MilitiaTroops(c.DL, cityTier(c.ID))
		}
		s.Cities = append(s.Cities, ci)
	}
	sort.Slice(s.Cities, func(i, j int) bool { return s.Cities[i].ID < s.Cities[j].ID })
	for _, m := range r.Marches {
		mi := marchInfo{ID: m.ID, PID: m.PID, GID: m.GID, From: m.From, To: m.To, Start: m.Start, Arrive: m.Arrive}
		if p := r.playerByID(m.PID); p != nil {
			if g := p.groupByID(m.GID); g != nil {
				mi.Troops = r.groupTroops(p, g)
			}
		}
		s.Marches = append(s.Marches, mi)
	}
	for i := len(r.Reports) - 1; i >= 0 && len(s.Reports) < 30; i-- {
		rep := r.reportsDb[r.Reports[i]]
		if rep == nil {
			continue
		}
		s.Reports = append(s.Reports, reportBrief{
			ID: rep.ID, Time: rep.Time, CityID: rep.CityID, CityName: rep.CityName,
			AttPID: rep.AttPID, AttName: rep.AttName, DefPID: rep.DefPID, DefName: rep.DefName,
			Winner: rep.Winner, Rounds: rep.Rounds, AttLoss: rep.AttLoss, DefLoss: rep.DefLoss,
		})
	}
	if p := r.playerByID(pid); p != nil {
		me := &meInfo{
			ID: p.ID, Name: p.Name, Color: p.Color,
			Silver: int(p.Silver), Grain: int(p.Grain), Pop: int(p.Pop),
			Chars: map[int]charInfo{},
		}
		for _, c := range r.Cities {
			if c.Owner == p.ID {
				sv, gr, pp, cap := r.cityRates(c)
				me.Rates.Silver += int(sv)
				me.Rates.Grain += int(gr)
				me.Rates.Pop += int(pp)
				me.PopCap += int(cap)
			}
		}
		for cid, oc := range p.Chars {
			me.Chars[cid] = charInfo{T: oc.Troops, G: oc.Group, S: oc.Slot}
		}
		for _, g := range p.Groups {
			gi := groupInfo{ID: g.ID, Name: g.Name, CityID: g.CityID, Slots: g.Slots, Marching: g.Marching, Ready: r.groupReady(p, g)}
			for i, cid := range g.Slots {
				if cid != 0 {
					gi.Troops[i] = p.Chars[cid].Troops
					gi.Total += p.Chars[cid].Troops
				}
			}
			for _, m := range r.Marches {
				if m.GID == g.ID {
					gi.MarchTo = m.To
				}
			}
			me.Groups = append(me.Groups, gi)
		}
		s.Me = me
	}
	return s
}

// Report 取战报详情
func (r *Room) Report(id int64) *Report {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.reportsDb[id]
}

func (h *Hub) saveReport(r *Room, rep *Report) {
	if r.reportsDb == nil {
		r.reportsDb = map[int64]*Report{}
	}
	r.reportsDb[rep.ID] = rep
	r.Reports = append(r.Reports, rep.ID)
	if len(r.Reports) > 60 {
		old := r.Reports[0]
		r.Reports = r.Reports[1:]
		delete(r.reportsDb, old)
	}
	h.store.SaveReport(rep)
}

func (h *Hub) saveRoom(r *Room) { h.store.SaveRoom(r) }

// —— 实时推送 ——

// Subscribe 订阅某玩家的状态推送
func (r *Room) Subscribe(p *Player, ch chan []byte) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if p.clients == nil {
		p.clients = map[chan []byte]bool{}
	}
	p.clients[ch] = true
}

// Unsubscribe 取消订阅
func (r *Room) Unsubscribe(p *Player, ch chan []byte) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(p.clients, ch)
}

// Push 把当前状态推送给所有在线玩家
func (r *Room) Push() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.pushLocked()
}

func (r *Room) pushLocked() {
	for _, p := range r.Players {
		if len(p.clients) == 0 {
			continue
		}
		b, err := jsonMarshal(r.Snapshot(p.ID))
		if err != nil {
			continue
		}
		for ch := range p.clients {
			select {
			case ch <- b:
			default:
			}
		}
	}
}

func (h *Hub) roomList() []*Room {	h.mu.Lock()
	defer h.mu.Unlock()
	out := make([]*Room, 0, len(h.rooms))
	for _, r := range h.rooms {
		out = append(out, r)
	}
	return out
}

func errf(format string, a ...any) error { return fmt.Errorf(format, a...) }

// SaveAll 保存全部房间（退出前调用）
func (h *Hub) SaveAll() {
	for _, r := range h.roomList() {
		r.mu.Lock()
		h.saveRoom(r)
		r.dirty = false
		r.mu.Unlock()
	}
}
