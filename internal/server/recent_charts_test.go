package server

import (
	"testing"

	"github.com/Pimeng/gooophira-mp/internal/config"
)

// TestRecordRecentChart_KeepsLastFive 验证环形缓冲只保留最近 5 条，且按游玩先后顺序排列。
func TestRecordRecentChart_KeepsLastFive(t *testing.T) {
	r := NewRoom("room1", 1, 8, false)
	for i := 1; i <= 7; i++ {
		r.RecordRecentChart(&config.Chart{ID: i, Name: "c", Difficulty: float64(i)})
	}
	got := r.RecentCharts()
	if len(got) != maxRecentCharts {
		t.Fatalf("len = %d, want %d", len(got), maxRecentCharts)
	}
	for i, c := range got {
		want := i + 3 // 最早的 1、2 应被挤出，剩 3..7
		if c.ID != want || c.Difficulty != float64(want) {
			t.Errorf("entry %d = %+v, want ID=%d", i, c, want)
		}
	}
}

// TestRecordRecentChart_AllowsDuplicates 验证同一谱面连续游玩会被重复记录（不去重）。
func TestRecordRecentChart_AllowsDuplicates(t *testing.T) {
	r := NewRoom("room1", 1, 8, false)
	for range 3 {
		r.RecordRecentChart(&config.Chart{ID: 9, Difficulty: 12.5})
	}
	if got := r.RecentCharts(); len(got) != 3 {
		t.Fatalf("len = %d, want 3 (duplicates must be kept)", len(got))
	}
}

// TestRecordRecentChart_NilChartIgnored 验证未选谱（nil）不写入记录。
func TestRecordRecentChart_NilChartIgnored(t *testing.T) {
	r := NewRoom("room1", 1, 8, false)
	r.RecordRecentChart(nil)
	if got := r.RecentCharts(); len(got) != 0 {
		t.Fatalf("nil chart should not be recorded, got %+v", got)
	}
}

// TestRecentCharts_ReturnsCopy 验证返回副本，外部改动不会污染房间内部状态。
func TestRecentCharts_ReturnsCopy(t *testing.T) {
	r := NewRoom("room1", 1, 8, false)
	r.RecordRecentChart(&config.Chart{ID: 1})
	got := r.RecentCharts()
	got[0].ID = 999
	if again := r.RecentCharts(); again[0].ID != 1 {
		t.Errorf("RecentCharts must return a copy, got ID=%d", again[0].ID)
	}
}

// TestStartPlaying_RecordsRecentChart 验证开赛时把当前谱面（含数值定数）写入最近游玩记录。
func TestStartPlaying_RecordsRecentChart(t *testing.T) {
	h := newHarness()
	r := NewRoom("room1", 1, 8, false)
	r.Chart = &config.Chart{ID: 7, Name: "g.r.i.s", Difficulty: 15.6}
	h.addUser(1, "alice")

	r.State = StateWaitForReady{Started: map[int]struct{}{1: {}}}
	r.CheckAllReady(h.lifecycle())
	if _, ok := r.State.(StatePlaying); !ok {
		t.Fatalf("should transition to Playing, got %T", r.State)
	}

	got := r.RecentCharts()
	if len(got) != 1 {
		t.Fatalf("recent charts after start = %+v", got)
	}
	if got[0].ID != 7 || got[0].Name != "g.r.i.s" || got[0].Difficulty != 15.6 {
		t.Errorf("recent chart = %+v, want ID=7 Name=g.r.i.s Difficulty=15.6", got[0])
	}
}
