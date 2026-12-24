package main

import (
	"embed"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"syscall"
	"time"

	"wangcheng/internal/data"
	"wangcheng/internal/game"
)

//go:embed all:web
var webFS embed.FS

type server struct {
	hub      *game.Hub
	store    *game.Store
	mapJSON  []byte
	charsRaw []data.Char
	addrs    []string
	port     int
}

func main() {
	var (
		port    = flag.Int("port", 10041, "监听端口")
		host    = flag.String("host", "0.0.0.0", "监听地址")
		dataDir = flag.String("data", "data", "数据目录（数据库）")
	)
	flag.Parse()

	// 数据目录跟随可执行文件
	if !filepath.IsAbs(*dataDir) {
		if exe, err := os.Executable(); err == nil {
			*dataDir = filepath.Join(filepath.Dir(exe), *dataDir)
		}
	}
	store, err := game.OpenStore(filepath.Join(*dataDir, "wangcheng.db"))
	if err != nil {
		log.Fatalf("打开数据库失败: %v", err)
	}
	hub := game.NewHub(store)

	s := &server{hub: hub, store: store, port: *port, addrs: lanAddrs()}
	s.mapJSON, _ = json.Marshal(map[string]any{
		"world":     map[string]float64{"w": data.WorldW, "h": data.WorldH},
		"cities":    store.Cities(),
		"edges":     data.Edges,
		"regions":   data.Regions,
		"rivers":    data.Rivers,
		"mountains": data.MountainRanges,
		"wall":      data.GreatWall,
		"coast":     data.Coast,
		"bohai":     data.Bohai,
	})

	go func() {
		t := time.NewTicker(time.Second)
		for range t.C {
			hub.Tick()
		}
	}()

	mux := http.NewServeMux()
	s.routes(mux)
	srv := &http.Server{Addr: net.JoinHostPort(*host, strconv.Itoa(*port)), Handler: mux}
	go func() {
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("监听失败: %v", err)
		}
	}()

	fmt.Println("王城之下 · 三国房间制对战")
	fmt.Printf("本机访问:   http://127.0.0.1:%d\n", *port)
	for _, a := range s.addrs {
		fmt.Printf("局域网访问: http://%s:%d\n", a, *port)
	}
	fmt.Printf("人物 %d 位，城池 %d 座，栈道 %d 条\n", len(data.Chars), len(data.Cities), len(data.Edges))

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, os.Interrupt, syscall.SIGTERM)
	<-quit
	fmt.Println("正在保存牌局并退出…")
	hub.SaveAll()
	srv.Close()
}

func lanAddrs() []string {
	out := []string{}
	ifaces, err := net.Interfaces()
	if err != nil {
		return out
	}
	for _, it := range ifaces {
		if it.Flags&net.FlagUp == 0 || it.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := it.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			if ipn, ok := a.(*net.IPNet); ok && ipn.IP.To4() != nil {
				out = append(out, ipn.IP.String())
			}
		}
	}
	return out
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, msg string) {
	writeJSON(w, 400, map[string]any{"ok": false, "error": msg})
}

func (s *server) routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/ping", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]any{"time": time.Now().UnixMilli(), "addrs": s.addrs, "port": s.port})
	})
	mux.HandleFunc("GET /api/rooms", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]any{"rooms": s.hub.ListRooms()})
	})
	mux.HandleFunc("GET /api/map", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Write(s.mapJSON)
	})
	mux.HandleFunc("GET /api/characters", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]any{"characters": s.store.Characters()})
	})
	mux.HandleFunc("POST /api/room/create", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Name string `json:"name"`
		}
		json.NewDecoder(r.Body).Decode(&req)
		room, p := s.hub.CreateRoom(req.Name)
		writeJSON(w, 200, map[string]any{"ok": true, "code": room.Code, "token": p.Token, "pid": p.ID})
	})
	mux.HandleFunc("POST /api/room/join", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Code string `json:"code"`
			Name string `json:"name"`
		}
		json.NewDecoder(r.Body).Decode(&req)
		room, p, err := s.hub.JoinRoom(req.Code, req.Name)
		if err != nil {
			fail(w, err.Error())
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true, "code": room.Code, "token": p.Token, "pid": p.ID})
	})
	mux.HandleFunc("GET /api/state", s.withPlayer(func(w http.ResponseWriter, r *http.Request, room *game.Room, p *game.Player) {
		writeJSON(w, 200, map[string]any{"ok": true, "state": room.Snapshot(p.ID)})
	}))
	mux.HandleFunc("GET /api/report", s.withPlayer(func(w http.ResponseWriter, r *http.Request, room *game.Room, p *game.Player) {
		id, _ := strconv.ParseInt(r.URL.Query().Get("id"), 10, 64)
		rep := room.Report(id)
		if rep == nil {
			fail(w, "战报不存在")
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true, "report": rep})
	}))
	mux.HandleFunc("POST /api/room/start", s.action(func(room *game.Room, p *game.Player, body []byte) (string, error) {
		return "对局开始", s.hub.StartGame(room, p)
	}))
	mux.HandleFunc("POST /api/room/restart", s.action(func(room *game.Room, p *game.Player, body []byte) (string, error) {
		return "已重开", s.hub.Restart(room, p)
	}))
	mux.HandleFunc("POST /api/recruit", s.action(func(room *game.Room, p *game.Player, body []byte) (string, error) {
		var req struct {
			CharID int `json:"charId"`
		}
		json.Unmarshal(body, &req)
		if err := room.Recruit(p.ID, req.CharID); err != nil {
			return "", err
		}
		return "招募成功", nil
	}))
	mux.HandleFunc("POST /api/group/create", s.action(func(room *game.Room, p *game.Player, body []byte) (string, error) {
		return "已新建军团", room.CreateGroup(p.ID)
	}))
	mux.HandleFunc("POST /api/group/slot", s.action(func(room *game.Room, p *game.Player, body []byte) (string, error) {
		var req struct {
			GID  int64 `json:"gid"`
			Slot int   `json:"slot"`
			CID  int   `json:"cid"`
		}
		json.Unmarshal(body, &req)
		return "已调整", room.SetSlot(p.ID, req.GID, req.Slot, req.CID)
	}))
	mux.HandleFunc("POST /api/troops", s.action(func(room *game.Room, p *game.Player, body []byte) (string, error) {
		var req struct {
			GID int64 `json:"gid"`
			CID int   `json:"cid"`
		}
		json.Unmarshal(body, &req)
		n, err := room.FillTroops(p.ID, req.GID, req.CID)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("募兵 %d 人", n), nil
	}))
	mux.HandleFunc("POST /api/upgrade", s.action(func(room *game.Room, p *game.Player, body []byte) (string, error) {
		var req struct {
			CityID int    `json:"cityId"`
			Kind   string `json:"kind"`
		}
		json.Unmarshal(body, &req)
		return "升级完成", room.Upgrade(p.ID, req.CityID, req.Kind)
	}))
	mux.HandleFunc("POST /api/garrison", s.action(func(room *game.Room, p *game.Player, body []byte) (string, error) {
		var req struct {
			GID    int64 `json:"gid"`
			CityID int   `json:"cityId"`
		}
		json.Unmarshal(body, &req)
		return "已调遣", room.Garrison(p.ID, req.GID, req.CityID)
	}))
	mux.HandleFunc("POST /api/march", s.action(func(room *game.Room, p *game.Player, body []byte) (string, error) {
		var req struct {
			GID    int64 `json:"gid"`
			CityID int   `json:"cityId"`
		}
		json.Unmarshal(body, &req)
		return "大军已出发", room.March(p.ID, req.GID, req.CityID)
	}))
	mux.HandleFunc("GET /api/events", s.events)

	sub, _ := fs.Sub(webFS, "web")
	mux.Handle("/", http.FileServer(http.FS(sub)))
}

func (s *server) withPlayer(fn func(http.ResponseWriter, *http.Request, *game.Room, *game.Player)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		room, p := s.auth(r)
		if p == nil {
			writeJSON(w, 401, map[string]any{"ok": false, "error": "登录已失效，请重新加入房间"})
			return
		}
		fn(w, r, room, p)
	}
}

func (s *server) action(fn func(*game.Room, *game.Player, []byte) (string, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		room, p := s.auth(r)
		if p == nil {
			writeJSON(w, 401, map[string]any{"ok": false, "error": "登录已失效，请重新加入房间"})
			return
		}
		body, _ := io.ReadAll(io.LimitReader(r.Body, 8192))
		msg, err := fn(room, p, body)
		if err != nil {
			fail(w, err.Error())
			return
		}
		room.Push()
		writeJSON(w, 200, map[string]any{"ok": true, "msg": msg, "state": room.Snapshot(p.ID)})
	}
}

func (s *server) auth(r *http.Request) (*game.Room, *game.Player) {
	token := r.Header.Get("X-Token")
	if token == "" {
		token = r.URL.Query().Get("token")
	}
	if token == "" {
		return nil, nil
	}
	return s.hub.Find(token)
}

// events SSE 实时推送
func (s *server) events(w http.ResponseWriter, r *http.Request) {
	room, p := s.auth(r)
	if p == nil {
		writeJSON(w, 401, map[string]any{"ok": false, "error": "登录已失效"})
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		fail(w, "不支持流式响应")
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	ch := make(chan []byte, 4)
	room.Subscribe(p, ch)
	defer room.Unsubscribe(p, ch)
	if b, err := json.Marshal(room.Snapshot(p.ID)); err == nil {
		fmt.Fprintf(w, "data: %s\n\n", b)
		flusher.Flush()
	}
	ctx := r.Context()
	for {
		select {
		case <-ctx.Done():
			return
		case b := <-ch:
			fmt.Fprintf(w, "data: %s\n\n", b)
			flusher.Flush()
		case <-time.After(15 * time.Second):
			fmt.Fprint(w, ": ping\n\n")
			flusher.Flush()
		}
	}
}
