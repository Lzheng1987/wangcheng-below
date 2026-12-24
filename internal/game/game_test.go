package game

import (
	"math"
	"math/rand"
	"path/filepath"
	"testing"

	"wangcheng/internal/data"
)

func TestData(t *testing.T) {
	if len(data.Chars) < 200 {
		t.Fatalf("人物不足 200：%d", len(data.Chars))
	}
	if len(data.Cities) < 100 {
		t.Fatalf("城池不足 100：%d", len(data.Cities))
	}
	seen := map[int]bool{1: true}
	queue := []int{1}
	for len(queue) > 0 {
		c := queue[0]
		queue = queue[1:]
		for _, n := range data.CityByID(c).Neighbors {
			if !seen[n] {
				seen[n] = true
				queue = append(queue, n)
			}
		}
	}
	if len(seen) != len(data.Cities) {
		t.Fatalf("地图不连通：%d/%d", len(seen), len(data.Cities))
	}
	minD := math.MaxFloat64
	for i := range data.Cities {
		if len(data.Cities[i].Neighbors) < 2 {
			t.Errorf("%s 只有 %d 条栈道", data.Cities[i].Name, len(data.Cities[i].Neighbors))
		}
		for j := i + 1; j < len(data.Cities); j++ {
			a, b := data.Cities[i], data.Cities[j]
			d := math.Hypot(a.X-b.X, a.Y-b.Y)
			if d < minD {
				minD = d
			}
		}
	}
	t.Logf("人物 %d，城池 %d，栈道 %d，最近两城间距 %.0f", len(data.Chars), len(data.Cities), len(data.Edges), minD)
	if minD < 40 {
		t.Errorf("有两座城池过近：%.0f", minD)
	}
}

func randomGroup(rng *rand.Rand, side int) []*BUnit {
	us := make([]*BUnit, 0, 6)
	for slot := 0; slot < 6; slot++ {
		ch := &data.Chars[rng.Intn(len(data.Chars))]
		us = append(us, makeUnit(ch, ch.HP, side, slot/3, slot%3))
	}
	return us
}

func TestBattle(t *testing.T) {
	rng := rand.New(rand.NewSource(7))
	wins, rounds, stalled := 0, 0, 0
	for i := 0; i < 400; i++ {
		att := randomGroup(rng, 0)
		var def []*BUnit
		if i%2 == 0 {
			def = DefendersOf(1+i%5, 1+i%3)
		} else {
			def = randomGroup(rng, 1)
		}
		rep := RunBattle(att, def, i%6, rng)
		if rep.Winner == 0 {
			wins++
		}
		rounds += rep.Rounds
		if rep.Rounds >= MaxRounds {
			stalled++
		}
		if len(rep.Events) < 3 || rep.Rounds < 1 {
			t.Fatalf("战报异常：%d 事件 %d 回合", len(rep.Events), rep.Rounds)
		}
		if rep.AttLoss > rep.AttTotal || rep.DefLoss > rep.DefTotal {
			t.Fatalf("损失异常")
		}
	}
	t.Logf("400 场随机对战，攻方胜 %d 场，平均 %.1f 回合，打满回合 %d 场", wins, float64(rounds)/400, stalled)
}

func TestGameFlow(t *testing.T) {
	store, err := OpenStore(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	hub := NewHub(store)
	defer store.Close()
	room, p1 := hub.CreateRoom("甲")
	if _, _, err := hub.JoinRoom(room.Code, "乙"); err != nil {
		t.Fatal(err)
	}
	if err := hub.StartGame(room, p1); err != nil {
		t.Fatal(err)
	}
	room.mu.Lock()
	me := room.Snapshot(p1.ID)
	city := me.Me.Groups[0].CityID
	if room.Cities[city].Owner != p1.ID {
		t.Fatal("开局未获得城池")
	}
	gid := me.Me.Groups[0].ID
	target := 0
	for _, n := range data.CityByID(city).Neighbors {
		if room.Cities[n].Owner == 0 {
			target = n
			break
		}
	}
	room.mu.Unlock()
	if target == 0 {
		t.Fatal("起始城池周围没有无主城池")
	}
	if err := room.March(p1.ID, gid, target); err != nil {
		t.Fatal(err)
	}
	room.mu.Lock()
	room.Marches[0].Arrive = 0
	room.mu.Unlock()
	hub.Tick()
	room.mu.Lock()
	owner := room.Cities[target].Owner
	nrep := len(room.Reports)
	room.mu.Unlock()
	if nrep != 1 {
		t.Fatalf("应产生 1 份战报，实际 %d", nrep)
	}
	rep := room.Report(room.Reports[0])
	t.Logf("攻占 %s（%d 级城防）：归属 %d，%d 回合，攻方 %d 损 %d，守方 %d 损 %d",
		data.CityByID(target).Name, rep.DefLv, owner, rep.Rounds, rep.AttTotal, rep.AttLoss, rep.DefTotal, rep.DefLoss)
	// 募兵、升级、招募
	if n, err := room.FillTroops(p1.ID, gid, 0); err != nil && err.Error() != "兵力已满" {
		t.Logf("募兵：%v", err)
	} else {
		t.Logf("募兵 %d 人", n)
	}
	if err := room.Upgrade(p1.ID, city, "silver"); err != nil {
		t.Fatal(err)
	}
	if err := room.Upgrade(p1.ID, city, "grain"); err != nil {
		t.Fatal(err)
	}
	p1.Silver += 100000
	if err := room.Recruit(p1.ID, data.CharByID(1).ID); err != nil {
		t.Fatal(err)
	}
	if err := room.Recruit(p1.ID, data.CharByID(2).ID); err != nil {
		t.Fatal("重复招募应失败")
	}
}
