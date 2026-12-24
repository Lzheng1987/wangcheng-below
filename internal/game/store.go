package game

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"
	"wangcheng/internal/data"
)

// Store SQLite 持久化（内嵌数据库，无 CGO）
type Store struct {
	db *sql.DB
}

// OpenStore 打开或创建数据库，并写入人物、城池基础数据
func OpenStore(path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	for _, q := range []string{
		"PRAGMA journal_mode=WAL",
		"PRAGMA busy_timeout=5000",
		"PRAGMA synchronous=NORMAL",
		`CREATE TABLE IF NOT EXISTS characters (
			id INTEGER PRIMARY KEY, name TEXT, courtesy TEXT, title TEXT, faction TEXT, kind TEXT,
			wu INTEGER, zhi INTEGER, tong INTEGER, hp INTEGER, rarity INTEGER, cost INTEGER,
			skill_name TEXT, skill_key TEXT, skill_power REAL, passive_name TEXT, passive_key TEXT)`,
		`CREATE TABLE IF NOT EXISTS cities (
			id INTEGER PRIMARY KEY, name TEXT, region TEXT, tier INTEGER, x REAL, y REAL, neighbors TEXT)`,
		`CREATE TABLE IF NOT EXISTS rooms (
			code TEXT PRIMARY KEY, status TEXT, state TEXT, created_at INTEGER, updated_at INTEGER)`,
		`CREATE TABLE IF NOT EXISTS reports (
			room TEXT, id INTEGER, time INTEGER, data TEXT, PRIMARY KEY (room, id))`,
	} {
		if _, err := db.Exec(q); err != nil {
			return nil, err
		}
	}
	s := &Store{db: db}
	if err := s.seed(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Store) seed() error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	cstmt, err := tx.Prepare(`INSERT OR REPLACE INTO characters
		(id,name,courtesy,title,faction,kind,wu,zhi,tong,hp,rarity,cost,skill_name,skill_key,skill_power,passive_name,passive_key)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`)
	if err != nil {
		return err
	}
	defer cstmt.Close()
	for _, c := range data.Chars {
		if _, err := cstmt.Exec(c.ID, c.Name, c.Courtesy, c.Title, c.Faction, c.Kind, c.Wu, c.Zhi, c.Tong,
			c.HP, c.Rarity, c.Cost, c.SkillName, c.SkillKey, c.SkillPower, c.PassiveName, c.PassiveKey); err != nil {
			return err
		}
	}
	ystmt, err := tx.Prepare(`INSERT OR REPLACE INTO cities (id,name,region,tier,x,y,neighbors) VALUES (?,?,?,?,?,?,?)`)
	if err != nil {
		return err
	}
	defer ystmt.Close()
	for _, c := range data.Cities {
		nb, _ := json.Marshal(c.Neighbors)
		if _, err := ystmt.Exec(c.ID, c.Name, c.Region, c.Tier, c.X, c.Y, string(nb)); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// Characters 从数据库读取全部人物
func (s *Store) Characters() []data.Char {
	rows, err := s.db.Query(`SELECT id,name,courtesy,title,faction,kind,wu,zhi,tong,hp,rarity,cost,skill_name,skill_key,skill_power,passive_name,passive_key FROM characters ORDER BY id`)
	if err != nil {
		return data.Chars
	}
	defer rows.Close()
	out := []data.Char{}
	for rows.Next() {
		var c data.Char
		if err := rows.Scan(&c.ID, &c.Name, &c.Courtesy, &c.Title, &c.Faction, &c.Kind, &c.Wu, &c.Zhi, &c.Tong,
			&c.HP, &c.Rarity, &c.Cost, &c.SkillName, &c.SkillKey, &c.SkillPower, &c.PassiveName, &c.PassiveKey); err != nil {
			return data.Chars
		}
		src := data.CharByID(c.ID)
		if src != nil {
			c.ATK, c.DEF, c.SPD = src.ATK, src.DEF, src.SPD
			c.SkillDesc, c.PassiveDesc = src.SkillDesc, src.PassiveDesc
		}
		out = append(out, c)
	}
	return out
}

// Cities 从数据库读取全部城池
func (s *Store) Cities() []data.City {
	rows, err := s.db.Query(`SELECT id,name,region,tier,x,y,neighbors FROM cities ORDER BY id`)
	if err != nil {
		return data.Cities
	}
	defer rows.Close()
	out := []data.City{}
	for rows.Next() {
		var c data.City
		var nb string
		if err := rows.Scan(&c.ID, &c.Name, &c.Region, &c.Tier, &c.X, &c.Y, &nb); err != nil {
			return data.Cities
		}
		json.Unmarshal([]byte(nb), &c.Neighbors)
		out = append(out, c)
	}
	return out
}

// Close 关闭数据库
func (s *Store) Close() error { return s.db.Close() }

// SaveRoom 保存房间状态
func (s *Store) SaveRoom(r *Room) {
	b, err := json.Marshal(r)
	if err != nil {
		return
	}
	s.db.Exec(`INSERT OR REPLACE INTO rooms (code,status,state,created_at,updated_at) VALUES (?,?,?,?,?)`,
		r.Code, r.Status, string(b), r.CreatedAt, time.Now().Unix())
}

// LoadRooms 读取全部房间
func (s *Store) LoadRooms() []*Room {
	rows, err := s.db.Query(`SELECT state FROM rooms ORDER BY created_at`)
	if err != nil {
		return nil
	}
	defer rows.Close()
	out := []*Room{}
	for rows.Next() {
		var b string
		if err := rows.Scan(&b); err != nil {
			continue
		}
		r := &Room{}
		if err := json.Unmarshal([]byte(b), r); err != nil || r.Code == "" {
			continue
		}
		out = append(out, r)
	}
	return out
}

// ClearRoom 清空房间战报
func (s *Store) ClearRoom(code string) {
	s.db.Exec(`DELETE FROM reports WHERE room=?`, code)
}

// SaveReport 保存战报
func (s *Store) SaveReport(rep *Report) {
	b, err := json.Marshal(rep)
	if err != nil {
		return
	}
	s.db.Exec(`INSERT OR REPLACE INTO reports (room,id,time,data) VALUES (?,?,?,?)`, rep.Room, rep.ID, rep.Time, string(b))
}

// LoadReports 读取房间战报
func (s *Store) LoadReports(code string) map[int64]*Report {
	out := map[int64]*Report{}
	rows, err := s.db.Query(`SELECT data FROM reports WHERE room=?`, code)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var b string
		if err := rows.Scan(&b); err != nil {
			continue
		}
		rep := &Report{}
		if err := json.Unmarshal([]byte(b), rep); err != nil {
			continue
		}
		out[rep.ID] = rep
	}
	return out
}
