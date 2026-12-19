package main

import (
	"context"
	"math/big"
	"sort"
	"strings"
	"time"

	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/ethereum/go-ethereum/ethclient"
	"github.com/ethereum/go-ethereum/rpc"
)

type DailyAccountRow struct {
	Address         string  `json:"address"`
	Label           string  `json:"label"`
	Faction         string  `json:"faction"`
	Sect            uint8   `json:"sect"`
	Rounds          int     `json:"rounds"`
	WinFlags        int     `json:"winFlags"`
	LoseFlags       int     `json:"loseFlags"`
	StakeCostFT     float64 `json:"stakeCostFT"`
	MatchEarnFT     float64 `json:"matchEarnFT"`
	LineageFT       float64 `json:"lineageFT"`
	BannerReleaseFT float64 `json:"bannerReleaseFT"`
	StipendFT       float64 `json:"stipendFT"`
	SectPrizeFT     float64 `json:"sectPrizeFT"`
	NetProfitFT     float64 `json:"netProfitFT"`
}

var genesisABI, _ = abi.JSON(strings.NewReader(`[
  {"inputs":[],"name":"genesisUtcDay","outputs":[{"type":"uint256"}],"stateMutability":"view","type":"function"}
]`))

const defaultGenesisUtcDay uint64 = 20806 // 2026-12-19 on Anubis 6714

func (s *Squad) GenesisUtcDay(ctx context.Context, cfg *Config) uint64 {
	if cfg == nil {
		return defaultGenesisUtcDay
	}
	data, err := genesisABI.Pack("genesisUtcDay")
	if err != nil {
		return defaultGenesisUtcDay
	}
	out, err := s.chain.Call(ctx, cfg.Arena, data)
	if err != nil {
		return defaultGenesisUtcDay
	}
	vals, err := genesisABI.Unpack("genesisUtcDay", out)
	if err != nil || len(vals) == 0 {
		return defaultGenesisUtcDay
	}
	if v, ok := vals[0].(*big.Int); ok && v != nil && v.Sign() > 0 {
		return v.Uint64()
	}
	return defaultGenesisUtcDay
}

// FetchOnChainHistory reads exact banner details (Win 180 / Lose 90 + relative obtainedDay)
// and daily games & lineage rewards for contract days in [fromDay, toDay].
// Note: Funtang contracts index days relative to genesisUtcDay (Day 0 = opening day).
func (s *Squad) FetchOnChainHistory(
	ctx context.Context,
	cfg *Config,
	rows []*Pulse,
	tag string,
	genesisUtcDay uint64,
	fromDay, toDay uint64,
) map[uint64][]DailyAccountRow {
	if len(rows) == 0 || cfg == nil {
		return nil
	}
	if tag == "" {
		tag = "latest"
	}
	nowUtcDay := uint64(time.Now().UTC().Unix() / 86400)
	var todayContractDay uint64
	if nowUtcDay >= genesisUtcDay {
		todayContractDay = nowUtcDay - genesisUtcDay
	}
	if toDay > todayContractDay {
		toDay = todayContractDay
	}
	if fromDay > toDay {
		fromDay = toDay
	}

	winThreshold := new(big.Int).Mul(big.NewInt(120), big.NewInt(1e18))

	// 1. Fetch ALL banners via BannerLedger.getBanner(who, index)
	type bannerReq struct {
		rowIdx int
		bIdx   uint64
	}
	var bReqs []bannerReq
	for ri, r := range rows {
		if r == nil {
			continue
		}
		r.WinFlags, r.WinFlagsToday, r.LoseFlags, r.LoseFlagsToday = 0, 0, 0, 0
		limit := r.TotalBanners
		if limit > 120 {
			limit = 120
		}
		for bi := uint64(0); bi < limit; bi++ {
			bReqs = append(bReqs, bannerReq{rowIdx: ri, bIdx: bi})
		}
	}

	type dayKey struct {
		rowIdx int
		day    uint64
	}
	dayWin := map[dayKey]int{}
	dayLose := map[dayKey]int{}

	const rpcBatch = 40
	for start := 0; start < len(bReqs); start += rpcBatch {
		end := min(start+rpcBatch, len(bReqs))
		n := end - start
		raws := make([]hexutil.Bytes, n)
		reqs := make([]rpc.BatchElem, n)
		for i := 0; i < n; i++ {
			br := bReqs[start+i]
			data, _ := s.views.Pack("getBanner", rows[br.rowIdx].Who, big.NewInt(int64(br.bIdx)))
			reqs[i] = rpc.BatchElem{
				Method: "eth_call",
				Args:   []any{map[string]any{"to": cfg.BannerLedger, "data": hexutil.Bytes(data)}, tag},
				Result: &raws[i],
			}
		}
		if err := s.chain.retry(ctx, func(ctx context.Context, cl *ethclient.Client) error {
			return cl.Client().BatchCallContext(ctx, reqs)
		}); err != nil {
			continue
		}
		for i := 0; i < n; i++ {
			if reqs[i].Error != nil || len(raws[i]) < 32*6 {
				continue
			}
			vals, err := s.views.Unpack("getBanner", raws[i])
			if err != nil || len(vals) < 6 {
				continue
			}
			miningRights, _ := vals[1].(*big.Int)
			obtainedDayBig, _ := vals[5].(*big.Int)
			if miningRights == nil || obtainedDayBig == nil {
				continue
			}
			obDay := obtainedDayBig.Uint64()
			br := bReqs[start+i]
			r := rows[br.rowIdx]
			isWin := miningRights.Cmp(winThreshold) >= 0
			if isWin {
				r.WinFlags++
				if obDay == todayContractDay {
					r.WinFlagsToday++
				}
				dayWin[dayKey{br.rowIdx, obDay}]++
			} else {
				r.LoseFlags++
				if obDay == todayContractDay {
					r.LoseFlagsToday++
				}
				dayLose[dayKey{br.rowIdx, obDay}]++
			}
		}
	}

	// 2. Build candidate relative days [fromDay..toDay] + ensure todayContractDay is queried for MatchesToday
	daysSet := map[uint64]bool{todayContractDay: true}
	for d := fromDay; d <= toDay; d++ {
		daysSet[d] = true
	}
	days := make([]uint64, 0, len(daysSet))
	for d := range daysSet {
		days = append(days, d)
	}
	sort.Slice(days, func(i, j int) bool { return days[i] < days[j] })

	var rosterIdx []int
	for i, r := range rows {
		if r != nil && r.InRoster {
			rosterIdx = append(rosterIdx, i)
		}
	}
	if len(rosterIdx) == 0 {
		return nil
	}

	type queryItem struct {
		rowIdx int
		day    uint64
	}
	var qItems []queryItem
	for _, d := range days {
		for _, ri := range rosterIdx {
			qItems = append(qItems, queryItem{rowIdx: ri, day: d})
		}
	}

	dayGames := map[dayKey]int{}
	dayLineage := map[dayKey]float64{}

	const pairBatch = 20
	for start := 0; start < len(qItems); start += pairBatch {
		end := min(start+pairBatch, len(qItems))
		n := end - start
		gRaws := make([]hexutil.Bytes, n)
		lRaws := make([]hexutil.Bytes, n)
		reqs := make([]rpc.BatchElem, 0, n*2)
		for i := 0; i < n; i++ {
			qi := qItems[start+i]
			addr := rows[qi.rowIdx].Who
			dBig := big.NewInt(int64(qi.day))
			gData, _ := s.views.Pack("gamesPlayedOnDayOf", addr, dBig)
			lData, _ := s.views.Pack("earnedOn", addr, dBig)
			reqs = append(reqs,
				rpc.BatchElem{
					Method: "eth_call",
					Args:   []any{map[string]any{"to": cfg.BannerLedger, "data": hexutil.Bytes(gData)}, tag},
					Result: &gRaws[i],
				},
				rpc.BatchElem{
					Method: "eth_call",
					Args:   []any{map[string]any{"to": cfg.LineageLedger, "data": hexutil.Bytes(lData)}, tag},
					Result: &lRaws[i],
				},
			)
		}
		if err := s.chain.retry(ctx, func(ctx context.Context, cl *ethclient.Client) error {
			return cl.Client().BatchCallContext(ctx, reqs)
		}); err != nil {
			continue
		}
		for i := 0; i < n; i++ {
			qi := qItems[start+i]
			k := dayKey{qi.rowIdx, qi.day}
			if reqs[i*2].Error == nil && len(gRaws[i]) >= 32 {
				if vals, err := s.views.Unpack("gamesPlayedOnDayOf", gRaws[i]); err == nil && len(vals) == 1 {
					if g, ok := vals[0].(*big.Int); ok && g != nil {
						dayGames[k] = int(g.Int64())
					}
				}
			}
			if reqs[i*2+1].Error == nil && len(lRaws[i]) >= 32 {
				if vals, err := s.views.Unpack("earnedOn", lRaws[i]); err == nil && len(vals) == 1 {
					if l, ok := vals[0].(*big.Int); ok && l != nil {
						dayLineage[k] = weiToFloat(l)
					}
				}
			}
		}
	}

	// Update today's MatchesToday on each Pulse row using exact contract day!
	for _, ri := range rosterIdx {
		rows[ri].MatchesToday = uint64(dayGames[dayKey{ri, todayContractDay}])
	}

	// 3. Assemble per-day account breakdown for [fromDay..toDay]
	result := make(map[uint64][]DailyAccountRow)
	for d := fromDay; d <= toDay; d++ {
		var acctRows []DailyAccountRow
		hasAny := d == todayContractDay
		for _, ri := range rosterIdx {
			r := rows[ri]
			k := dayKey{ri, d}
			g := dayGames[k]
			w := dayWin[k]
			l := dayLose[k]
			lin := dayLineage[k]
			if g > 0 || w > 0 || l > 0 || lin > 0 {
				hasAny = true
			}
			cost := float64(w+l) * 90.0
			followers := g - (w + l)
			if followers < 0 {
				followers = 0
			}
			matchEarn := float64(followers)*0.9 + float64(w)*13.0 + float64(l)*3.0
			bannerRel := 0.0
			stipend := 0.0
			sectPrize := 0.0
			if d == todayContractDay {
				bannerRel = weiToFloat(r.BannerClaimable)
				stipend = weiToFloat(r.StipendClaimable)
				sectPrize = weiToFloat(r.SectClaimable)
			}
			if lin == 0 && g > 0 {
				lin = float64(g) * 0.36
			}
			net := (matchEarn + lin + bannerRel + stipend + sectPrize) - cost
			label := r.Label
			if label == "" {
				label = short(r.Who)
			}
			acctRows = append(acctRows, DailyAccountRow{
				Address:         r.Who.Hex(),
				Label:           label,
				Faction:         r.Faction,
				Sect:            r.Sect,
				Rounds:          g,
				WinFlags:        w,
				LoseFlags:       l,
				StakeCostFT:     cost,
				MatchEarnFT:     matchEarn,
				LineageFT:       lin,
				BannerReleaseFT: bannerRel,
				StipendFT:       stipend,
				SectPrizeFT:     sectPrize,
				NetProfitFT:     net,
			})
		}
		if hasAny {
			result[d] = acctRows
		}
	}
	return result
}

func contractDayToDate(genesisUtcDay, contractDay uint64) string {
	return time.Unix(int64(genesisUtcDay+contractDay)*86400, 0).UTC().Format("2006-01-02")
}

func dateToContractDay(dateStr string, genesisUtcDay uint64) (uint64, bool) {
	t, err := time.Parse("2006-01-02", strings.TrimSpace(dateStr))
	if err != nil {
		return 0, false
	}
	u := uint64(t.UTC().Unix() / 86400)
	if u < genesisUtcDay {
		return 0, true
	}
	return u - genesisUtcDay, true
}

func isDiscipleOf(r *Pulse, master common.Address) bool {
	return r != nil && master != (common.Address{}) && strings.EqualFold(r.Mentor, master.Hex())
}
