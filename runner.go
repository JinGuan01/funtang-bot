package main

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
)

type Runner struct {
	refreshMu sync.Mutex
	lastHead  *types.Header
	lastSeats []VaultMeta
	settings  *SettingsStore
	ledger    *LedgerStore
	mu        sync.Mutex
	chain     *Chain
	ks        *Keystore
	st        *State

	squad      *Squad
	cfg        *Config
	genesisDay uint64
}

func NewRunner(c *Chain, ks *Keystore, st *State) *Runner {
	return &Runner{chain: c, ks: ks, st: st}
}

func (r *Runner) Attach(ctx context.Context, addr common.Address) error {
	return r.attach(ctx, addr, common.Address{})
}

func (r *Runner) attach(ctx context.Context, addr, expectedShifu common.Address) error {
	code, err := r.chain.CodeAt(ctx, addr)
	if err != nil {
		return err
	}
	if len(code) == 0 {
		return fmt.Errorf("%s 上没有合约", addr.Hex())
	}
	master := r.ks.Master()
	if master == nil {
		return fmt.Errorf("密钥文件里没有主号 —— 先导入主号再连合约")
	}
	sq, err := NewSquad(r.chain, addr, master.Address)
	if err != nil {
		return err
	}
	cfg, err := sq.Config(ctx)
	if err != nil {
		return fmt.Errorf("读合约配置失败 —— 这个地址可能不是本程序的 FuntangSquad 合约: %w", err)
	}
	if expectedShifu != (common.Address{}) && cfg.Shifu != expectedShifu {
		return fmt.Errorf("合约师父与本次部署参数不一致")
	}
	if err := verifySquadCode(code, cfg, addr, master.Address); err != nil {
		return err
	}

	r.refreshMu.Lock()
	defer r.refreshMu.Unlock()
	r.lastHead = nil
	r.mu.Lock()
	r.squad, r.cfg = sq, cfg
	r.mu.Unlock()

	r.st.Set(func(v *View) {
		v.Rows = nil
		v.Overview = nil
		v.Rewards = RewardSummary{}
		v.BalancesUpdated = ""
		v.BalanceError = ""
		v.Contract = addr.Hex()
		v.Config = cfg
		v.Net = Mainnet.Label
		v.Delegations = nil
		v.DelegationError = ""
		v.MasterReady = false
	})
	r.st.Logf("ok", "已连上【%s】凌烟阁决合约 %s", Mainnet.Label, short(addr))
	return nil
}

func (r *Runner) Squad() *Squad {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.squad
}

func (r *Runner) Config() *Config {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.cfg
}

func (r *Runner) ready() (*Squad, *Seat, error) {
	sq := r.Squad()
	if sq == nil {
		return nil, nil, fmt.Errorf("还没有连接个人合约 —— 先在「设置」中部署或连接")
	}
	master := r.ks.Master()
	if master == nil {
		return nil, nil, fmt.Errorf("请先解锁密钥文件")
	}
	return sq, master, nil
}

func (r *Runner) Deploy(ctx context.Context, shifu common.Address) (common.Address, error) {
	master := r.ks.Master()
	if master == nil {
		return common.Address{}, fmt.Errorf("还没有导入或解锁主号")
	}
	if shifu == (common.Address{}) {
		return common.Address{}, fmt.Errorf("师父地址不能为空")
	}
	r.st.Logf("warn", "在【%s】部署凌烟阁决 Squad 合约，师父 %s —— 拜师后永久不可改", Mainnet.Label, shifu.Hex())
	addr, err := DeploySquad(ctx, r.chain, master, Mainnet, shifu)
	if err != nil {
		return common.Address{}, err
	}
	r.st.Logf("ok", "FuntangSquad 合约部署在 %s", addr.Hex())
	if err := r.attach(ctx, addr, shifu); err != nil {
		return addr, err
	}
	return addr, nil
}

func (r *Runner) Refresh(ctx context.Context) error {
	r.refreshMu.Lock()
	defer r.refreshMu.Unlock()

	sq, cfg, master := r.Squad(), r.Config(), r.ks.Master()
	if sq == nil || cfg == nil || master == nil {
		return nil
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	blockNum, err := r.chain.BlockNumber(ctx)
	if err != nil {
		r.st.Set(func(v *View) { v.BalanceError = err.Error() })
		return err
	}
	seats := r.ks.Meta()
	tag := fmt.Sprintf("0x%x", blockNum)

	// Check delegations for all local accounts
	allSeats := r.ks.Seats()
	delegMap, err := r.chain.VerifyDelegation(ctx, allSeats, cfg.Impl, nil)
	if err != nil {
		r.st.Set(func(v *View) {
			v.DelegationError = err.Error()
			v.MasterReady = false
		})
		return err
	}
	delegStr := make(map[string]bool, len(delegMap))
	for a, ok := range delegMap {
		delegStr[a.Hex()] = ok
	}
	masterReady := delegMap[master.Address]

	var ov *Overview
	var rows []*Pulse
	var rewards RewardSummary

	if masterReady {
		ov, err = sq.Overview(ctx)
		if err != nil {
			r.st.Set(func(v *View) { v.BalanceError = err.Error() })
			return err
		}
		rosterMap := make(map[common.Address]bool)
		if members, merr := sq.Members(ctx); merr == nil {
			for _, m := range members {
				rosterMap[m] = true
			}
		}
		wallets := make([]common.Address, 0, len(seats))
		labels := make(map[common.Address]string, len(seats))
		for _, seat := range seats {
			a := common.HexToAddress(seat.Address)
			wallets = append(wallets, a)
			labels[a] = seat.Label
		}
		rows, err = sq.PulseBatch(ctx, cfg, wallets, tag)
		if err != nil {
			r.st.Set(func(v *View) { v.BalanceError = err.Error() })
			return err
		}

		sumArena := big.NewInt(0)
		sumBanner := big.NewInt(0)
		sumSect := big.NewInt(0)
		sumLineage := big.NewInt(0)
		sumStipend := big.NewInt(0)
		sumVesting := big.NewInt(0)
		for _, row := range rows {
			row.Label = labels[row.Who]
			row.InRoster = rosterMap[row.Who]
			sumArena.Add(sumArena, row.ArenaClaimable)
			sumBanner.Add(sumBanner, row.BannerClaimable)
			sumSect.Add(sumSect, row.SectClaimable)
			sumLineage.Add(sumLineage, row.LineageClaimable)
			sumStipend.Add(sumStipend, row.StipendClaimable)
			sumVesting.Add(sumVesting, row.VestingClaimable)
		}
		sumTotal := new(big.Int).Add(sumArena, sumBanner)
		sumTotal.Add(sumTotal, sumSect)
		sumTotal.Add(sumTotal, sumLineage)
		sumTotal.Add(sumTotal, sumStipend)
		sumTotal.Add(sumTotal, sumVesting)

		rewards = RewardSummary{
			Arena:   fmtUnits(sumArena),
			Banner:  fmtUnits(sumBanner),
			Sect:    fmtUnits(sumSect),
			Lineage: fmtUnits(sumLineage),
			Stipend: fmtUnits(sumStipend),
			Vesting: fmtUnits(sumVesting),
			Total:   fmtUnits(sumTotal),
		}

		if r.genesisDay == 0 {
			r.genesisDay = sq.GenesisUtcDay(ctx, cfg)
		}
		nowUtcDay := uint64(time.Now().UTC().Unix() / 86400)
		var todayContractDay uint64
		if nowUtcDay >= r.genesisDay {
			todayContractDay = nowUtcDay - r.genesisDay
		}
		hist := sq.FetchOnChainHistory(ctx, cfg, rows, tag, r.genesisDay, 0, todayContractDay)

		var initFT, manualPrice float64
		if r.settings != nil {
			st := r.settings.Get()
			initFT = st.InitialFT
			manualPrice = st.TokenPrice
		}
		livePrice := fetchLiveFTPrice(ctx, r.chain, manualPrice)
		r.st.Set(func(v *View) { v.LivePrice = livePrice })

		if r.ledger != nil {
			rosterOnly := make([]*Pulse, 0, len(rows))
			for _, row := range rows {
				if row.InRoster {
					rosterOnly = append(rosterOnly, row)
				}
			}
			if len(hist) > 0 {
				r.ledger.ApplyOnChainHistory(hist, rosterOnly, master.Address, r.genesisDay, initFT, livePrice)
			} else {
				r.ledger.ObserveSnapshot(rosterOnly, master.Address)
			}
			ls := r.ledger.Summary()
			netByAddr := make(map[string]string, len(ls.Accounts))
			for _, a := range ls.Accounts {
				netByAddr[strings.ToLower(a.Address)] = a.NetFT
			}
			for _, row := range rows {
				if nf, ok := netByAddr[strings.ToLower(row.Who.Hex())]; ok {
					row.NetFT = nf
				}
			}
		}
	}

	r.st.Set(func(v *View) {
		v.Block = blockNum
		v.MasterReady = masterReady
		v.Delegations = delegStr
		v.DelegationError = ""
		v.Overview = ov
		v.Rewards = rewards
		v.Rows = rows
		v.BalancesUpdated = time.Now().Format("15:04:05")
		v.BalanceError = ""
		v.GasPrice = r.chain.GasPrice().String()
		if r.ledger != nil {
			v.Ledger = r.ledger.Summary()
		}
	})
	r.lastSeats = seats
	return nil
}

func (r *Runner) pollEvery(ctx context.Context, d time.Duration) {
	t := time.NewTicker(d)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if r.ks.Locked() || r.Squad() == nil {
				continue
			}
			rctx, done := r.st.beginIdleRead(ctx)
			if rctx == nil {
				continue
			}
			_ = r.Refresh(rctx)
			done()
		}
	}
}

func (r *Runner) DelegateAll(ctx context.Context, targets []common.Address) error {
	sq, master, err := r.ready()
	if err != nil {
		return err
	}
	cfg := r.Config()
	r.st.Logf("", "正在通过 3 个独立 RPC 节点校验 FuntangSquad 合约字节码…")
	if err := verifyDelegationTarget(ctx, delegationRPCs, r.chain.chainID, cfg, sq.Impl(), master.Address); err != nil {
		return err
	}
	seats := r.ks.Seats()
	var picked []*Seat
	if len(targets) == 0 {
		picked = seats
	} else {
		want := map[common.Address]bool{}
		for _, a := range targets {
			want[a] = true
		}
		for _, s := range seats {
			if want[s.Address] {
				picked = append(picked, s)
			}
		}
	}
	if len(picked) == 0 {
		return fmt.Errorf("没有可委托的账号")
	}
	plan, err := r.chain.PlanDelegation(ctx, master, picked, sq.Impl(), nil)
	if err != nil {
		return err
	}
	txHash, err := r.chain.Delegate(ctx, master, picked, plan)
	if err != nil {
		return err
	}
	r.st.Logf("", "已提交 EIP-7702 委托交易 %s，等待上链确认…", txHash.Hex())
	rec, err := r.chain.WaitReceipt(ctx, txHash)
	if err != nil {
		return err
	}
	if rec.Status != types.ReceiptStatusSuccessful {
		return fmt.Errorf("委托交易失败（%s）", txHash.Hex())
	}
	r.st.Logf("ok", "EIP-7702 委托完成（%s）", txHash.Hex())
	return nil
}

func (r *Runner) RosterAdd(ctx context.Context, who []common.Address) error {
	sq, master, err := r.ready()
	if err != nil {
		return err
	}
	if len(who) == 0 {
		for _, s := range r.ks.Seats() {
			who = append(who, s.Address)
		}
	}
	rec, err := sq.AddMembers(ctx, master, who)
	if err != nil {
		return err
	}
	r.st.Logf("ok", "已将 %d 个账号写入链上名册（%s）", len(who), rec.TxHash.Hex())
	return nil
}

func (r *Runner) RosterRemove(ctx context.Context, who common.Address) error {
	sq, master, err := r.ready()
	if err != nil {
		return err
	}
	rec, err := sq.RemoveMember(ctx, master, who)
	if err != nil {
		return err
	}
	r.st.Logf("ok", "已从链上名册移除 %s（%s）", short(who), rec.TxHash.Hex())
	return nil
}

// ComputeSectAssignments chooses 0..23 sect indices based on Wen/Wu faction strategy.
// 0..11 = 文阵 (01-12号宗门), 12..23 = 武阵 (13-24号宗门).
func ComputeSectAssignments(count int, strategy string, fixedSect int) []uint8 {
	out := make([]uint8, count)
	for i := 0; i < count; i++ {
		switch strategy {
		case "wen":
			out[i] = uint8(i % 12)
		case "wu":
			out[i] = uint8(12 + (i % 12))
		case "fixed":
			s := fixedSect - 1
			if s < 0 || s > 23 {
				s = 0
			}
			out[i] = uint8(s)
		case "random":
			n, err := rand.Int(rand.Reader, big.NewInt(24))
			if err != nil {
				out[i] = uint8(i % 24)
			} else {
				out[i] = uint8(n.Uint64())
			}
		default: // "balanced": round-robin across 0..23 to cover all 24 sects evenly
			out[i] = uint8(i % 24)
		}
	}
	return out
}

func (r *Runner) Prepare(ctx context.Context, who []common.Address, strategy string, fixedSect int) error {
	sq, master, err := r.ready()
	if err != nil {
		return err
	}
	if len(who) == 0 {
		for _, s := range r.ks.Seats() {
			who = append(who, s.Address)
		}
	}
	if strategy == "" && r.settings != nil {
		st := r.settings.Get()
		strategy = st.FactionStrategy
		fixedSect = st.FixedSect
	}
	sects := ComputeSectAssignments(len(who), strategy, fixedSect)
	batchSize := defaultBatchSize
	if r.settings != nil && r.settings.Get().BatchSize > 0 {
		batchSize = r.settings.Get().BatchSize
	}
	for start := 0; start < len(who); start += batchSize {
		end := min(start+batchSize, len(who))
		r.st.Logf("", "批量拜师宗门与授权 Arena（第 %d–%d 号，策略：%s）…", start+1, end, strategy)
		rec, err := sq.PrepareWithSects(ctx, master, who[start:end], sects[start:end])
		if err != nil {
			return err
		}
		r.st.Logf("ok", "准备完成（%d–%d 号，交易 %s）", start+1, end, rec.TxHash.Hex())
	}
	return nil
}

var categoryNames = map[uint8]string{
	0: "一键领取六类奖励并归集",
	1: "擂台奖励",
	2: "帅旗日赏",
	3: "宗门大奖",
	4: "师承奖励",
	5: "御赐封赏",
	6: "共建释放",
}

func (r *Runner) ClaimCategory(ctx context.Context, who []common.Address, category uint8, doSweep bool) error {
	sq, master, err := r.ready()
	if err != nil {
		return err
	}
	if len(who) == 0 {
		members, err := sq.Members(ctx)
		if err != nil {
			return err
		}
		who = r.ks.localRoster(members)
	}
	if len(who) == 0 {
		return fmt.Errorf("没有可操作的本地账号")
	}
	name := categoryNames[category]
	if name == "" {
		return fmt.Errorf("未知的领取类型 %d", category)
	}
	batchSize := defaultBatchSize
	if r.settings != nil && r.settings.Get().BatchSize > 0 {
		batchSize = r.settings.Get().BatchSize
	}
	totalBatches := (len(who) + batchSize - 1) / batchSize
	for i := 0; i < len(who); i += batchSize {
		end := min(i+batchSize, len(who))
		part := who[i:end]
		batchNo := i/batchSize + 1
		r.st.Logf("", "%s：第 %d/%d 批（%d 号）…", name, batchNo, totalBatches, len(part))
		rec, err := sq.ClaimCategorySome(ctx, master, part, category, doSweep)
		if err != nil {
			return err
		}
		if r.ledger != nil {
			r.ledger.RecordEvent("claim", name, len(part), big.NewInt(0), rec.TxHash.Hex(), fmt.Sprintf("%s（第 %d/%d 批，%d 号）", name, batchNo, totalBatches, len(part)))
		}
		r.st.Logf("ok", "%s完成（第 %d/%d 批，交易 %s）", name, batchNo, totalBatches, rec.TxHash.Hex())
	}
	return nil
}

func (r *Runner) SweepGas(ctx context.Context, who []common.Address) error {
	sq, master, err := r.ready()
	if err != nil {
		return err
	}
	if len(who) == 0 {
		members, err := sq.Members(ctx)
		if err != nil {
			return err
		}
		who = r.ks.localRoster(members)
	}
	var subs []common.Address
	for _, a := range who {
		if a != master.Address {
			subs = append(subs, a)
		}
	}
	if len(subs) == 0 {
		return fmt.Errorf("没有可收集 Gas 的子号")
	}
	batchSize := defaultBatchSize
	if r.settings != nil && r.settings.Get().BatchSize > 0 {
		batchSize = r.settings.Get().BatchSize
	}
	totalBatches := (len(subs) + batchSize - 1) / batchSize
	for i := 0; i < len(subs); i += batchSize {
		end := min(i+batchSize, len(subs))
		part := subs[i:end]
		batchNo := i/batchSize + 1
		r.st.Logf("", "一键收集 Gas 到主号：第 %d/%d 批（%d 号）…", batchNo, totalBatches, len(part))
		rec, err := sq.SweepGasSome(ctx, master, part)
		if err != nil {
			return err
		}
		if r.ledger != nil {
			r.ledger.RecordEvent("gas", "gasDAI", len(part), big.NewInt(0), rec.TxHash.Hex(), fmt.Sprintf("收集 %d 个子号 Gas 到主号", len(part)))
		}
		r.st.Logf("ok", "收集 Gas 完成（第 %d/%d 批，交易 %s）", batchNo, totalBatches, rec.TxHash.Hex())
	}
	return nil
}

func (r *Runner) PlayOnce(ctx context.Context, who []common.Address) error {
	sq, master, err := r.ready()
	if err != nil {
		return err
	}
	if len(who) == 0 {
		return fmt.Errorf("请选择要开局的账号")
	}
	batchSize := defaultBatchSize
	if r.settings != nil && r.settings.Get().BatchSize > 0 {
		batchSize = r.settings.Get().BatchSize
	}
	for i := 0; i < len(who); i += batchSize {
		end := min(i+batchSize, len(who))
		part := who[i:end]
		rec, err := sq.PlaySome(ctx, master, part)
		if err != nil {
			return err
		}
		if r.ledger != nil {
			r.ledger.RecordEvent("play", "对局", len(part), big.NewInt(0), rec.TxHash.Hex(), fmt.Sprintf("手动入场 %d 号", len(part)))
		}
		r.st.Logf("ok", "入场成功：%d 号（交易 %s）", len(part), rec.TxHash.Hex())
	}
	return nil
}

func (r *Runner) SyncLedger(ctx context.Context, mode, fromDate, toDate string) error {
	sq, master, err := r.ready()
	if err != nil {
		return err
	}
	cfg := r.Config()
	if r.genesisDay == 0 {
		r.genesisDay = sq.GenesisUtcDay(ctx, cfg)
	}
	nowUtcDay := uint64(time.Now().UTC().Unix() / 86400)
	var todayContractDay uint64
	if nowUtcDay >= r.genesisDay {
		todayContractDay = nowUtcDay - r.genesisDay
	}

	var fromDay, toDay uint64
	switch mode {
	case "today":
		fromDay, toDay = todayContractDay, todayContractDay
	case "7d":
		if todayContractDay >= 6 {
			fromDay = todayContractDay - 6
		}
		toDay = todayContractDay
	case "range":
		fd, ok1 := dateToContractDay(fromDate, r.genesisDay)
		td, ok2 := dateToContractDay(toDate, r.genesisDay)
		if !ok1 || !ok2 {
			return fmt.Errorf("日期格式须为 YYYY-MM-DD")
		}
		if fd > td {
			fd, td = td, fd
		}
		fromDay, toDay = fd, td
	default: // "all": from opening day (Day 0) to today
		fromDay, toDay = 0, todayContractDay
	}

	snap := r.st.Snapshot()
	if len(snap.Rows) == 0 {
		if err := r.Refresh(ctx); err != nil {
			return err
		}
		snap = r.st.Snapshot()
	}
	r.st.Logf("", "正在拉取链上账簿（%s ~ %s）…", contractDayToDate(r.genesisDay, fromDay), contractDayToDate(r.genesisDay, toDay))
	hist := sq.FetchOnChainHistory(ctx, cfg, snap.Rows, "latest", r.genesisDay, fromDay, toDay)
	var initFT, manualPrice float64
	if r.settings != nil {
		st := r.settings.Get()
		initFT = st.InitialFT
		manualPrice = st.TokenPrice
	}
	livePrice := fetchLiveFTPrice(ctx, r.chain, manualPrice)
	if r.ledger != nil && len(hist) > 0 {
		var rosterOnly []*Pulse
		for _, row := range snap.Rows {
			if row.InRoster {
				rosterOnly = append(rosterOnly, row)
			}
		}
		r.ledger.ApplyOnChainHistory(hist, rosterOnly, master.Address, r.genesisDay, initFT, livePrice)
		r.st.Set(func(v *View) {
			v.Rows = snap.Rows
			v.LivePrice = livePrice
			v.Ledger = r.ledger.Summary()
		})
	}
	r.st.Logf("ok", "链上账簿拉取完成（覆盖 %d 天）", len(hist))
	return nil
}

func (r *Runner) CheckReceipts(ctx context.Context) error {
	p, err := r.chain.pending()
	if err != nil {
		return err
	}
	if p != nil && !p.Resolved {
		r.st.Logf("warn", "发现待确认交易 %s，正在查询链上回执…", p.Hash.Hex())
		_, waitErr := r.chain.WaitReceipt(ctx, p.Hash)
		if waitErr != nil && !errors.Is(waitErr, context.DeadlineExceeded) {
			return waitErr
		}
	}
	if err := r.Refresh(ctx); err != nil {
		return err
	}
	r.st.Logf("ok", "回执与结算状态已核验刷新")
	return nil
}

func filterByFaction(rows []*Pulse, selected []common.Address, mode string) []common.Address {
	if mode == "" || mode == "all" {
		return selected
	}
	byAddr := make(map[common.Address]*Pulse, len(rows))
	for _, r := range rows {
		byAddr[r.Who] = r
	}
	var wen, wu, other []common.Address
	for _, a := range selected {
		p := byAddr[a]
		if p == nil {
			other = append(other, a)
			continue
		}
		switch p.Faction {
		case "文":
			wen = append(wen, a)
		case "武":
			wu = append(wu, a)
		default:
			other = append(other, a)
		}
	}
	switch mode {
	case "wen":
		return wen
	case "wu":
		return wu
	case "alternate":
		out := make([]common.Address, 0, len(selected))
		maxLen := max(len(wen), len(wu))
		for i := 0; i < maxLen; i++ {
			if i < len(wen) {
				out = append(out, wen[i])
			}
			if i < len(wu) {
				out = append(out, wu[i])
			}
		}
		return append(out, other...)
	default:
		return slices.Clone(selected)
	}
}
