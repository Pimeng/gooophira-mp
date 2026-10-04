package httpapi

import (
	"math"
	"net/http"
	"sort"
	"strconv"
	"time"

	"github.com/Pimeng/gooophira-mp/internal/protocol"
	"github.com/Pimeng/gooophira-mp/internal/server"
)

const roomListCacheTTL = 2 * time.Second

type roomListResponse struct {
	Rooms []roomEntry `json:"rooms"`
	Total int         `json:"total"`
}

type roomEntry struct {
	RoomID  string       `json:"roomid"`
	Cycle   bool         `json:"cycle"`
	Lock    bool         `json:"lock"`
	Host    idName       `json:"host"`
	State   string       `json:"state"`
	Chart   *chartInfo   `json:"chart"`
	Players []playerInfo `json:"players"`
	// RecentAvgDifficulty 是房间最近游玩的最多 5 个谱面的平均难度（Phira 数值定数，
	// 保留两位小数）。房间尚无游玩记录、或所有记录定数未知时为 null。
	RecentAvgDifficulty *float64 `json:"recent_avg_difficulty"`
}

type idName struct {
	Name string `json:"name"`
	ID   string `json:"id"`
}

type chartInfo struct {
	Name string `json:"name"`
	ID   string `json:"id"`
}

type playerInfo struct {
	Name string `json:"name"`
	ID   int    `json:"id"`
}

func roomStateString(st server.InternalRoomState) string {
	switch st.(type) {
	case server.StatePlaying:
		return "playing"
	case server.StateWaitForReady:
		return "waiting_for_ready"
	default:
		return "select_chart"
	}
}

// handleRoomList 返回公开房间列表（2s 缓存）。以 `_` 开头的房间 id 视为私有，过滤掉。
func (s *Service) handleRoomList(w http.ResponseWriter, _ *http.Request) {
	s.roomCacheMu.Lock()
	if s.roomCache != nil && time.Since(s.roomCacheAt) < roomListCacheTTL {
		cached := s.roomCache
		s.roomCacheMu.Unlock()
		s.writeRaw(w, cached)
		return
	}
	s.roomCacheMu.Unlock()

	resp := s.snapshotRooms()
	buf := s.encode(resp)

	s.roomCacheMu.Lock()
	s.roomCache = buf
	s.roomCacheAt = time.Now()
	s.roomCacheMu.Unlock()

	s.writeRaw(w, buf)
}

// snapshotRooms 在 state.Mu + room.Mu 下快照房间数据（不在锁内做序列化/IO）。
func (s *Service) snapshotRooms() roomListResponse {
	s.state.Mu.Lock()
	rooms := make(map[protocol.RoomID]*server.Room, len(s.state.Rooms))
	for id, room := range s.state.Rooms {
		rooms[id] = room
	}
	s.state.Mu.Unlock()

	resp := roomListResponse{Rooms: make([]roomEntry, 0, len(rooms))}
	for id, room := range rooms {
		roomid := string(id)
		if len(roomid) > 0 && roomid[0] == '_' {
			continue // 私有房间不公开
		}
		room.Mu.Lock()
		hostID := room.HostID
		userIDs := room.UserIDs()
		cycle := room.Cycle
		locked := room.Locked
		state := room.State
		var chart *chartInfo
		if room.Chart != nil {
			chart = &chartInfo{Name: room.Chart.Name, ID: strconv.Itoa(room.Chart.ID)}
		}
		recentCharts := room.RecentCharts()
		room.Mu.Unlock()

		hostName := strconv.Itoa(hostID)
		s.state.Mu.Lock()
		if u := s.state.Users[hostID]; u != nil {
			hostName = u.Name
		}
		s.state.Mu.Unlock()

		players := make([]playerInfo, 0, len(userIDs))
		s.state.Mu.Lock()
		for _, uid := range userIDs {
			name := strconv.Itoa(uid)
			if u := s.state.Users[uid]; u != nil {
				name = u.Name
			}
			players = append(players, playerInfo{Name: name, ID: uid})
		}
		s.state.Mu.Unlock()
		resp.Total += len(players)

		resp.Rooms = append(resp.Rooms, roomEntry{
			RoomID:              roomid,
			Cycle:               cycle,
			Lock:                locked,
			Host:                idName{Name: hostName, ID: strconv.Itoa(hostID)},
			State:               roomStateString(state),
			Chart:               chart,
			Players:             players,
			RecentAvgDifficulty: averageDifficulty(recentCharts),
		})
	}
	sort.Slice(resp.Rooms, func(i, j int) bool { return resp.Rooms[i].RoomID < resp.Rooms[j].RoomID })
	return resp
}

// averageDifficulty 返回最近游玩谱面的平均定数（保留两位小数）。
// 定数 ≤0 视为未知（Phira 默认值为 10.0），不参与平均；无有效样本时返回 nil。
func averageDifficulty(charts []server.RecentChart) *float64 {
	var sum float64
	var n int
	for _, c := range charts {
		if c.Difficulty <= 0 {
			continue
		}
		sum += c.Difficulty
		n++
	}
	if n == 0 {
		return nil
	}
	avg := math.Round(sum/float64(n)*100) / 100
	return &avg
}
