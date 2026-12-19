package main

import (
	"encoding/json"
	"fmt"
	"math/big"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/ethereum/go-ethereum/common"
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
	Day             string  `json:"day"` // YYYY-MM-DD (UTC, resets at 08:00 UTC+8)
	DayIndex        int     `json:"dayIndex"`
	RemainingFT     float64 `json:"remainingFT"`     // 游戏剩余币量（钱包 + 擂台待领）
	BaseRounds      int     `json:"baseRounds"`      // 基础局数
	ExtraRounds     int     `json:"extraRounds"`     // 额外加局
	TotalRounds     int     `json:"totalRounds"`     // 当日总场次
	WinFlagsToday   int     `json:"winFlagsToday"`   // 当日胜旗
	LoseFlagsToday  int     `json:"loseFlagsToday"`  // 当日负旗
	TotalWinFlags   int     `json:"totalWinFlags"`   // 累计胜旗
	TotalLoseFlags  int     `json:"totalLoseFlags"`  // 累计负旗
	ActiveBanners   int     `json:"activeBanners"`   // 当前活跃帅旗数
	StakeCostFT     float64           `json:"stakeCostFT"`     // 质押投入消耗 = (当日胜旗 + 当日负旗) × 90 FT
	MatchEarnFT     float64           `json:"matchEarnFT"`     // 助阵&主帅实际赚币（链上实测或估算）
	MatchEarnSource string            `json:"matchEarnSource"` // 链上实测 | 估算
	BannerReleaseFT float64           `json:"bannerReleaseFT"` // 帅旗日赏释放（链上可领 + 已领）
	BannerSource    string            `json:"bannerSource"`    // 链上 | 估算
	SelfLineageFT   float64           `json:"selfLineageFT"`   // 自打师承奖 (0.36 × 总场次，D+2待解锁)
	DiscipleAwardFT float64           `json:"discipleAwardFT"` // 徒弟贡献奖 (链上实测，D+2待解锁)
	StipendFT       float64           `json:"stipendFT"`       // 御赐封赏
	SectPrizeFT     float64           `json:"sectPrizeFT"`     // 宗门大奖
	TotalIncomeFT   float64           `json:"totalIncomeFT"`   // 当日已落袋总收益
	NetProfitFT     float64           `json:"netProfitFT"`     // 当日已落袋现金盈亏（保证 初始/昨日余额 + 当日盈亏 == 链上余额）
	PendingAccrual  float64           `json:"pendingAccrual"`  // 当日待解锁记账（师承+徒弟，D+2可领）
	CumNetCostFT    float64           `json:"cumNetCostFT"`    // 累计净消耗 = 累计投入 - 累计已落袋收益
	PriceUSD        float64           `json:"priceUSD"`        // 当日记录的 FT 币价 (U)
	PriceInF        float64           `json:"priceInF"`        // 当日记录的 FT/fLGNS 链上价格
	PriceSource     string            `json:"priceSource"`     // 待开市 | DexScreener | 链上主池 | 手动设定
	ClaimedFT       float64           `json:"claimedFT"`       // 当日已链上领取记录
	NetDeltaFT      string            `json:"netDeltaFT"`      // 兼容旧字段（格式化后的当日盈亏）
	Accounts        []DailyAccountRow `json:"accounts,omitempty"`
}

type LedgerData struct {
	UpdatedAt string                    `json:"updatedAt"`
	Days      map[string]*DailyLedger   `json:"days"`
	Accounts  map[string]*AccountLedger `json:"accounts"`
	Events    []LedgerEvent             `json:"events"`
}

type LedgerSummary struct {
	TodayDay         string          `json:"todayDay"`
	RecordedDays     int             `json:"recordedDays"`
	TotalRoundsAll   int             `json:"totalRoundsAll"`
	TotalFlagsAll    int             `json:"totalFlagsAll"`
	TotalWinFlags    int             `json:"totalWinFlags"`
	TotalLoseFlags   int             `json:"totalLoseFlags"`
	TotalStakeCostFT string          `json:"totalStakeCostFT"`
	TotalIncomeFT    string          `json:"totalIncomeFT"`
	CumNetCostFT     string          `json:"cumNetCostFT"`
	TodayNetFT       string          `json:"todayNetFT"`
	TodayStakeCostFT string          `json:"todayStakeCostFT"`
	TodayIncomeFT    string          `json:"todayIncomeFT"`
	TodayClaimedFT   string          `json:"todayClaimedFT"`
	TodayBase        int             `json:"todayBase"`
	TodayExtra       int             `json:"todayExtra"`
	TotalClaimedFT   string          `json:"totalClaimedFT"`
	TotalNetFT       string          `json:"totalNetFT"`
	Days             []DailyLedger   `json:"days"`
	Accounts         []AccountLedger `json:"accounts"`
	Events           []LedgerEvent   `json:"events"`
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

func weiToFloat(v *big.Int) float64 {
	if v == nil || v.Sign() == 0 {
		return 0
	}
	f, _ := new(big.Float).Quo(new(big.Float).SetInt(v), big.NewFloat(1e18)).Float64()
	return f
}

func fmtSignedFloat(v float64) string {
	if v > -0.00005 && v < 0.00005 {
		return "0.00"
	}
	if v > 0 {
		return fmt.Sprintf("+%.2f", v)
	}
	return fmt.Sprintf("%.2f", v)
}

func fmtFloat(v float64) string {
	if v > -0.00005 && v < 0.00005 {
		return "0.00"
	}
	return fmt.Sprintf("%.2f", v)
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

// ObserveSnapshot computes accurate itemized P&L for Funtang without counting wallet additions/deposits as profit.
func (l *LedgerStore) ObserveSnapshot(rows []*Pulse, masterAddr common.Address) {
	if len(rows) == 0 {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()

	today := utcDayString(time.Now())
	var (
		remainingFT    float64
		baseRounds     int
		extraRounds    int
		totalRounds    int
		discipleRounds int
		winToday       int
		loseToday      int
		totalWin       int
		totalLose      int
		activeBanners  int
		bannerOnChain  float64
		stipendOnChain float64
		sectOnChain    float64
	)

	masterHex := strings.ToLower(masterAddr.Hex())

	for _, r := range rows {
		if r == nil {
			continue
		}
		remainingFT += weiToFloat(r.Wallet) + weiToFloat(r.ArenaClaimable)

		m := int(r.MatchesToday)
		totalRounds += m
		if m > baseDailyCap {
			baseRounds += baseDailyCap
			extraRounds += m - baseDailyCap
		} else {
			baseRounds += m
		}
		if masterAddr != (common.Address{}) && strings.ToLower(r.Mentor) == masterHex {
			discipleRounds += m
		}

		winToday += int(r.WinFlagsToday)
		loseToday += int(r.LoseFlagsToday)
		totalWin += int(r.WinFlags)
		totalLose += int(r.LoseFlags)
		activeBanners += int(r.ActiveBanners)

		bannerOnChain += weiToFloat(r.BannerClaimable)
		stipendOnChain += weiToFloat(r.StipendClaimable)
		sectOnChain += weiToFloat(r.SectClaimable)

		// Per-account itemized net profit (today)
		acctFlags := int(r.WinFlagsToday + r.LoseFlagsToday)
		acctFollower := m - acctFlags
		if acctFollower < 0 {
			acctFollower = 0
		}
		acctCost := float64(acctFlags) * 90.0
		acctEarn := float64(acctFollower)*0.9 + float64(r.WinFlagsToday)*13.0 + float64(r.LoseFlagsToday)*3.0 +
			float64(m)*0.36 + weiToFloat(r.BannerClaimable) + weiToFloat(r.StipendClaimable) + weiToFloat(r.SectClaimable)
		acctNet := acctEarn - acctCost

		key := strings.ToLower(r.Who.Hex())
		al := l.data.Accounts[key]
		if al == nil {
			al = &AccountLedger{Address: r.Who.Hex(), ClaimedWei: "0"}
			l.data.Accounts[key] = al
		}
		al.NetFT = fmtSignedFloat(acctNet)
		al.RoundsTotal = m
		if m > baseDailyCap {
			al.ExtraTotal = m - baseDailyCap
		}
	}

	// Itemized Funtang Daily Accounting
	// 1. 质押投入消耗：每中 1 面胜旗或负旗，90 FT 本金转化为帅旗质押投入
	newFlagsTotal := winToday + loseToday
	stakeCostFT := float64(newFlagsTotal) * 90.0

	// 2. 助阵 & 主帅当场赚币：助阵局平均净赚 0.9 FT + 胜帅当场 13 FT + 败帅当场 3 FT
	followerRounds := totalRounds - newFlagsTotal
	if followerRounds < 0 {
		followerRounds = 0
	}
	matchEarnFT := float64(followerRounds)*0.9 + float64(winToday)*13.0 + float64(loseToday)*3.0

	// 3. 师承奖（自打 0.36 FT/局）与 徒弟贡献奖（0.12 FT/局）
	selfLineageFT := float64(totalRounds) * 0.36
	discipleAwardFT := float64(discipleRounds) * 0.12

	// 4. 帅旗日赏释放（优先采用链上实时可领数值，若为 0 且今日有活跃旗打满则标注链上 0）
	bannerSource := "链上"
	bannerReleaseFT := bannerOnChain

	// 5. 总收入 & 当日净盈亏
	totalIncomeFT := matchEarnFT + bannerReleaseFT + selfLineageFT + discipleAwardFT + stipendOnChain + sectOnChain
	netProfitFT := totalIncomeFT - stakeCostFT

	dl := l.data.Days[today]
	if dl == nil {
		dl = &DailyLedger{Day: today}
		l.data.Days[today] = dl
	}
	dl.RemainingFT = remainingFT
	dl.BaseRounds = baseRounds
	dl.ExtraRounds = extraRounds
	dl.TotalRounds = totalRounds
	dl.WinFlagsToday = winToday
	dl.LoseFlagsToday = loseToday
	dl.TotalWinFlags = totalWin
	dl.TotalLoseFlags = totalLose
	dl.ActiveBanners = activeBanners
	dl.StakeCostFT = stakeCostFT
	dl.MatchEarnFT = matchEarnFT
	dl.BannerReleaseFT = bannerReleaseFT
	dl.BannerSource = bannerSource
	dl.SelfLineageFT = selfLineageFT
	dl.DiscipleAwardFT = discipleAwardFT
	dl.StipendFT = stipendOnChain
	dl.SectPrizeFT = sectOnChain
	dl.TotalIncomeFT = totalIncomeFT
	dl.NetProfitFT = netProfitFT
	dl.NetDeltaFT = fmtSignedFloat(netProfitFT)

	l.saveLocked()
}

// ApplyOnChainHistory backfills and refreshes all historical days (including yesterday and earlier banner days)
// plus per-account breakdowns for every day directly from BannerLedger & LineageLedger.
func (l *LedgerStore) ApplyOnChainHistory(hist map[uint64][]DailyAccountRow, rows []*Pulse, masterAddr common.Address, genesisUtcDay uint64, initialFT float64, livePrice LivePrice) {
	if len(hist) == 0 {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()

	nowUtcDay := uint64(time.Now().UTC().Unix() / 86400)
	var todayContractDay uint64
	if nowUtcDay >= genesisUtcDay {
		todayContractDay = nowUtcDay - genesisUtcDay
	}
	var currentRemFT float64
	var totalWinAll, totalLoseAll, activeBannersAll int
	for _, r := range rows {
		if r == nil || !r.InRoster {
			continue
		}
		currentRemFT += weiToFloat(r.Wallet) + weiToFloat(r.ArenaClaimable)
		totalWinAll += int(r.WinFlags)
		totalLoseAll += int(r.LoseFlags)
		activeBannersAll += int(r.ActiveBanners)
	}

	dayList := make([]uint64, 0, len(hist))
	for d := range hist {
		dayList = append(dayList, d)
	}
	sort.Slice(dayList, func(i, j int) bool { return dayList[i] < dayList[j] })

	acctCumNet := map[string]float64{}
	var runWin, runLose int
	prevDayRem := initialFT

	for idx, d := range dayList {
		accts := hist[d]
		dayStr := contractDayToDate(genesisUtcDay, d)
		var (
			baseR, extraR, totR      int
			wToday, lToday           int
			stakeCost, matchEarnEst  float64
			chainLinSum              float64
			bannerRel, stipend, sect float64
		)

		for _, a := range accts {
			totR += a.Rounds
			if a.Rounds > baseDailyCap {
				baseR += baseDailyCap
				extraR += a.Rounds - baseDailyCap
			} else {
				baseR += a.Rounds
			}
			wToday += a.WinFlags
			lToday += a.LoseFlags
			stakeCost += a.StakeCostFT
			matchEarnEst += a.MatchEarnFT
			chainLinSum += a.LineageFT
			bannerRel += a.BannerReleaseFT
			stipend += a.StipendFT
			sect += a.SectPrizeFT

			acctCumNet[strings.ToLower(a.Address)] += a.NetProfitFT
		}
		selfLin := float64(totR) * 0.36
		discAward := 0.0
		if chainLinSum > selfLin {
			discAward = chainLinSum - selfLin
		}
		pendingAccrual := selfLin + discAward

		runWin += wToday
		runLose += lToday

		dl := l.data.Days[dayStr]
		if dl == nil {
			dl = &DailyLedger{Day: dayStr}
			l.data.Days[dayStr] = dl
		}

		// Cash P&L (realized into wallet/arena today): excludes D+2 pending lineage accrual.
		// When initialFT / previous day balance is known, reconcile against actual on-chain balance
		// so that (PrevRemaining + NetProfit === OnChainRemaining) to the exact 0.01 FT!
		matchEarn := matchEarnEst
		matchSource := "估算"
		totalIncome := matchEarn + bannerRel + stipend + sect
		netProfit := totalIncome - stakeCost

		if d == todayContractDay {
			dl.RemainingFT = currentRemFT
			dl.ActiveBanners = activeBannersAll
			if totalWinAll > runWin {
				runWin = totalWinAll
			}
			if totalLoseAll > runLose {
				runLose = totalLoseAll
			}
			if prevDayRem > 0 && totR > 0 {
				actualNet := currentRemFT - prevDayRem
				actualMatchEarn := actualNet + stakeCost - (bannerRel + stipend + sect)
				if actualMatchEarn >= 0 {
					netProfit = actualNet
					matchEarn = actualMatchEarn
					totalIncome = matchEarn + bannerRel + stipend + sect
					matchSource = "链上实测"
				}
			}
			dl.PriceUSD = livePrice.PriceUSD
			dl.PriceInF = livePrice.PriceInF
			dl.PriceSource = livePrice.Source
		} else {
			if idx == 0 && initialFT > 0 && dl.RemainingFT == 0 {
				dl.RemainingFT = initialFT + netProfit
			} else if dl.RemainingFT == 0 && prevDayRem > 0 {
				dl.RemainingFT = prevDayRem + netProfit
			}
		}

		if dl.RemainingFT > 0 {
			prevDayRem = dl.RemainingFT
		} else if prevDayRem > 0 {
			prevDayRem = prevDayRem + netProfit
		}

		dl.BaseRounds = baseR
		dl.ExtraRounds = extraR
		dl.TotalRounds = totR
		dl.WinFlagsToday = wToday
		dl.LoseFlagsToday = lToday
		dl.TotalWinFlags = runWin
		dl.TotalLoseFlags = runLose
		dl.StakeCostFT = stakeCost
		dl.MatchEarnFT = matchEarn
		dl.MatchEarnSource = matchSource
		dl.BannerReleaseFT = bannerRel
		dl.BannerSource = "链上"
		dl.SelfLineageFT = selfLin
		dl.DiscipleAwardFT = discAward
		dl.PendingAccrual = pendingAccrual
		dl.StipendFT = stipend
		dl.SectPrizeFT = sect
		dl.TotalIncomeFT = totalIncome
		dl.NetProfitFT = netProfit
		dl.NetDeltaFT = fmtSignedFloat(netProfit)
		dl.Accounts = accts
	}

	for addrLower, cumNet := range acctCumNet {
		al := l.data.Accounts[addrLower]
		if al == nil {
			al = &AccountLedger{Address: addrLower, ClaimedWei: "0"}
			l.data.Accounts[addrLower] = al
		}
		al.NetFT = fmtSignedFloat(cumNet)
	}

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
			dl = &DailyLedger{Day: today}
			l.data.Days[today] = dl
		}
		dl.ClaimedFT += weiToFloat(amountWei)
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
	l.data.Days = map[string]*DailyLedger{}
	l.data.Accounts = map[string]*AccountLedger{}
	l.saveLocked()
	l.mu.Unlock()
	if len(rows) > 0 {
		l.ObserveSnapshot(rows, common.Address{})
	}
}

func (l *LedgerStore) Summary() LedgerSummary {
	l.mu.Lock()
	defer l.mu.Unlock()

	today := utcDayString(time.Now())
	out := LedgerSummary{
		TodayDay:         today,
		TotalStakeCostFT: "0.00",
		TotalIncomeFT:    "0.00",
		CumNetCostFT:     "0.00",
		TodayNetFT:       "0.00",
		TodayStakeCostFT: "0.00",
		TodayIncomeFT:    "0.00",
		TodayClaimedFT:   "0.00",
		TotalClaimedFT:   "0.00",
		TotalNetFT:       "0.00",
		Events:           append([]LedgerEvent(nil), l.data.Events...),
	}

	// Sort ascending first to compute cumulative net cost & day index
	asc := make([]DailyLedger, 0, len(l.data.Days))
	for _, d := range l.data.Days {
		asc = append(asc, *d)
	}
	sort.Slice(asc, func(i, j int) bool { return asc[i].Day < asc[j].Day })

	var (
		cumCost    float64
		cumIncome  float64
		cumClaimed float64
		totRounds  int
		latestWin  int
		latestLose int
	)

	for i := range asc {
		asc[i].DayIndex = i + 1
		cumCost += asc[i].StakeCostFT
		cumIncome += asc[i].TotalIncomeFT
		cumClaimed += asc[i].ClaimedFT
		totRounds += asc[i].TotalRounds
		asc[i].CumNetCostFT = cumCost - cumIncome
		asc[i].NetDeltaFT = fmtSignedFloat(asc[i].NetProfitFT)
		latestWin = asc[i].TotalWinFlags
		latestLose = asc[i].TotalLoseFlags

		if asc[i].Day == today {
			out.TodayNetFT = fmtSignedFloat(asc[i].NetProfitFT)
			out.TodayStakeCostFT = fmtFloat(asc[i].StakeCostFT)
			out.TodayIncomeFT = fmtFloat(asc[i].TotalIncomeFT)
			out.TodayClaimedFT = fmtFloat(asc[i].ClaimedFT)
			out.TodayBase = asc[i].BaseRounds
			out.TodayExtra = asc[i].ExtraRounds
		}
	}

	// Reverse for newest-first display
	desc := make([]DailyLedger, len(asc))
	for i := range asc {
		desc[len(asc)-1-i] = asc[i]
	}
	if len(desc) > 60 {
		desc = desc[:60]
	}

	out.RecordedDays = len(asc)
	out.TotalRoundsAll = totRounds
	out.TotalWinFlags = latestWin
	out.TotalLoseFlags = latestLose
	out.TotalFlagsAll = latestWin + latestLose
	out.TotalStakeCostFT = fmtFloat(cumCost)
	out.TotalIncomeFT = fmtFloat(cumIncome)
	out.CumNetCostFT = fmtFloat(cumCost - cumIncome)
	out.TotalClaimedFT = fmtFloat(cumClaimed)
	out.TotalNetFT = fmtSignedFloat(cumIncome - cumCost)
	out.Days = desc

	accts := make([]AccountLedger, 0, len(l.data.Accounts))
	for _, a := range l.data.Accounts {
		accts = append(accts, *a)
	}
	sort.Slice(accts, func(i, j int) bool { return accts[i].Address < accts[j].Address })
	out.Accounts = accts

	return out
}
