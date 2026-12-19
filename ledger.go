package main

import (
	"encoding/json"
	"math/big"
	"os"
	"sort"
	"strings"
	"sync"
	"time"
)

type LedgerEvent struct {
	At       string `json:"at"`
	Day      string `json:"day"`
	Kind     string `json:"kind"` // play | claim | sweep | fund | gas
	Category string `json:"category,omitempty"`
	Accounts int    `json:"accounts"`
	AmountFT string `json:"amountFT"`
	TxHash   string `json:"txHash,omitempty"`
	Note     string `json:"note"`
}

type AccountLedger struct {
	Address     string `json:"address"`
	BaselineWei string `json:"baselineWei"`
	CurrentWei  string `json:"currentWei"`
	NetFT       string `json:"netFT"`
	RoundsTotal int    `json:"roundsTotal"`
	ExtraTotal  int    `json:"extraTotal"`
	ClaimedWei  string `json:"claimedWei"`
	ClaimedFT   string `json:"claimedFT"`
}

type DailyLedger struct {
	Day          string `json:"day"` // YYYY-MM-DD (UTC, resets at 08:00 UTC+8)
	StartWei     string `json:"startWei"`
	CurrentWei   string `json:"currentWei"`
	NetDeltaFT   string `json:"netDeltaFT"`
	BaseRounds   int    `json:"baseRounds"`
	ExtraRounds  int    `json:"extraRounds"`
	ClaimedWei   string `json:"claimedWei"`
	ClaimedFT    string `json:"claimedFT"`
	ActiveBanners int   `json:"activeBanners"`
}

type LedgerData struct {
	UpdatedAt string                    `json:"updatedAt"`
	Days      map[string]*DailyLedger   `json:"days"`
	Accounts  map[string]*AccountLedger `json:"accounts"`
	Events    []LedgerEvent             `json:"events"`
}

type LedgerSummary struct {
	TodayDay       string          `json:"todayDay"`
	TodayNetFT     string          `json:"todayNetFT"`
	TodayClaimedFT string          `json:"todayClaimedFT"`
	TodayBase      int             `json:"todayBase"`
	TodayExtra     int             `json:"todayExtra"`
	TotalClaimedFT string          `json:"totalClaimedFT"`
	TotalNetFT     string          `json:"totalNetFT"`
	Days           []DailyLedger   `json:"days"`
	Accounts       []AccountLedger `json:"accounts"`
	Events         []LedgerEvent   `json:"events"`
}

type LedgerStore struct {
	mu   sync.Mutex
	path string
	data LedgerData
}

func utcDayString(t time.Time) string {
	return t.UTC().Format("2006-01-02")
}

func LoadLedger(path string) *LedgerStore {
	ls := &LedgerStore{
		path: path,
		data: LedgerData{
			Days:     map[string]*DailyLedger{},
			Accounts: map[string]*AccountLedger{},
			Events:   []LedgerEvent{},
		},
	}
	b, err := readPrivateFile(path)
	if err != nil || os.IsNotExist(err) {
		return ls
	}
	var loaded LedgerData
	if err := json.Unmarshal(b, &loaded); err == nil {
		if loaded.Days == nil {
			loaded.Days = map[string]*DailyLedger{}
		}
		if loaded.Accounts == nil {
			loaded.Accounts = map[string]*AccountLedger{}
		}
		ls.data = loaded
	}
	return ls
}

func (l *LedgerStore) saveLocked() {
	l.data.UpdatedAt = time.Now().Format("2006-01-02 15:04:05")
	b, err := json.MarshalIndent(l.data, "", "  ")
	if err != nil {
		return
	}
	_ = atomicPrivateWrite(l.path, b)
}

func parseBigOrZero(s string) *big.Int {
	if s == "" {
		return big.NewInt(0)
	}
	v, ok := new(big.Int).SetString(s, 10)
	if !ok {
		return big.NewInt(0)
	}
	return v
}

func fmtSignedUnits(v *big.Int) string {
	if v == nil || v.Sign() == 0 {
		return "0"
	}
	if v.Sign() < 0 {
		return "-" + fmtUnits(new(big.Int).Neg(v))
	}
	return "+" + fmtUnits(v)
}

func (l *LedgerStore) ObserveSnapshot(rows []*Pulse) {
	if len(rows) == 0 {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()

	today := utcDayString(time.Now())
	totalWei := big.NewInt(0)
	baseRounds := 0
	extraRounds := 0
	activeBanners := 0

	for _, r := range rows {
		if r == nil {
			continue
		}
		acctTotal := new(big.Int)
		if r.Total != nil {
			acctTotal.Set(r.Total)
		}
		totalWei.Add(totalWei, acctTotal)

		m := int(r.MatchesToday)
		if m > baseDailyCap {
			baseRounds += baseDailyCap
			extraRounds += m - baseDailyCap
		} else {
			baseRounds += m
		}
		activeBanners += int(r.ActiveBanners)

		key := strings.ToLower(r.Who.Hex())
		al := l.data.Accounts[key]
		if al == nil {
			al = &AccountLedger{
				Address:     r.Who.Hex(),
				BaselineWei: acctTotal.String(),
				ClaimedWei:  "0",
			}
			l.data.Accounts[key] = al
		}
		al.CurrentWei = acctTotal.String()
		diff := new(big.Int).Sub(acctTotal, parseBigOrZero(al.BaselineWei))
		al.NetFT = fmtSignedUnits(diff)
	}

	dl := l.data.Days[today]
	if dl == nil {
		dl = &DailyLedger{
			Day:        today,
			StartWei:   totalWei.String(),
			ClaimedWei: "0",
		}
		l.data.Days[today] = dl
	}
	dl.CurrentWei = totalWei.String()
	dl.NetDeltaFT = fmtSignedUnits(new(big.Int).Sub(totalWei, parseBigOrZero(dl.StartWei)))
	dl.BaseRounds = baseRounds
	dl.ExtraRounds = extraRounds
	dl.ActiveBanners = activeBanners
	dl.ClaimedFT = fmtUnits(parseBigOrZero(dl.ClaimedWei))

	l.saveLocked()
}

func (l *LedgerStore) RecordEvent(kind, category string, accounts int, amountWei *big.Int, txHash, note string) {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := time.Now()
	today := utcDayString(now)
	if amountWei == nil {
		amountWei = big.NewInt(0)
	}

	if kind == "claim" && amountWei.Sign() > 0 {
		dl := l.data.Days[today]
		if dl == nil {
			dl = &DailyLedger{Day: today, StartWei: "0", CurrentWei: "0", ClaimedWei: "0"}
			l.data.Days[today] = dl
		}
		newClaimed := new(big.Int).Add(parseBigOrZero(dl.ClaimedWei), amountWei)
		dl.ClaimedWei = newClaimed.String()
		dl.ClaimedFT = fmtUnits(newClaimed)
	}

	ev := LedgerEvent{
		At:       now.Format("01-02 15:04:05"),
		Day:      today,
		Kind:     kind,
		Category: category,
		Accounts: accounts,
		AmountFT: fmtUnits(amountWei),
		TxHash:   txHash,
		Note:     note,
	}
	l.data.Events = append([]LedgerEvent{ev}, l.data.Events...)
	if len(l.data.Events) > 200 {
		l.data.Events = l.data.Events[:200]
	}
	l.saveLocked()
}

func (l *LedgerStore) ResetBaseline(rows []*Pulse) {
	l.mu.Lock()
	defer l.mu.Unlock()
	today := utcDayString(time.Now())
	totalWei := big.NewInt(0)
	for _, r := range rows {
		if r == nil || r.Total == nil {
			continue
		}
		totalWei.Add(totalWei, r.Total)
		key := strings.ToLower(r.Who.Hex())
		l.data.Accounts[key] = &AccountLedger{
			Address:     r.Who.Hex(),
			BaselineWei: r.Total.String(),
			CurrentWei:  r.Total.String(),
			NetFT:       "0",
			ClaimedWei:  "0",
			ClaimedFT:   "0",
		}
	}
	l.data.Days[today] = &DailyLedger{
		Day:        today,
		StartWei:   totalWei.String(),
		CurrentWei: totalWei.String(),
		NetDeltaFT: "0",
		ClaimedWei: "0",
		ClaimedFT:  "0",
	}
	l.saveLocked()
}

func (l *LedgerStore) Summary() LedgerSummary {
	l.mu.Lock()
	defer l.mu.Unlock()

	today := utcDayString(time.Now())
	out := LedgerSummary{
		TodayDay:       today,
		TodayNetFT:     "0",
		TodayClaimedFT: "0",
		TotalClaimedFT: "0",
		TotalNetFT:     "0",
		Events:         append([]LedgerEvent(nil), l.data.Events...),
	}

	totalClaimed := big.NewInt(0)
	days := make([]DailyLedger, 0, len(l.data.Days))
	for _, d := range l.data.Days {
		days = append(days, *d)
		totalClaimed.Add(totalClaimed, parseBigOrZero(d.ClaimedWei))
		if d.Day == today {
			out.TodayNetFT = d.NetDeltaFT
			out.TodayClaimedFT = d.ClaimedFT
			out.TodayBase = d.BaseRounds
			out.TodayExtra = d.ExtraRounds
		}
	}
	sort.Slice(days, func(i, j int) bool { return days[i].Day > days[j].Day })
	if len(days) > 30 {
		days = days[:30]
	}
	out.Days = days
	out.TotalClaimedFT = fmtUnits(totalClaimed)

	totalNet := big.NewInt(0)
	accts := make([]AccountLedger, 0, len(l.data.Accounts))
	for _, a := range l.data.Accounts {
		accts = append(accts, *a)
		diff := new(big.Int).Sub(parseBigOrZero(a.CurrentWei), parseBigOrZero(a.BaselineWei))
		totalNet.Add(totalNet, diff)
	}
	sort.Slice(accts, func(i, j int) bool { return accts[i].Address < accts[j].Address })
	out.Accounts = accts
	out.TotalNetFT = fmtSignedUnits(totalNet)
	return out
}
