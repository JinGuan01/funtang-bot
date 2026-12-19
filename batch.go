package main

import (
	"context"
	"fmt"
	"math/big"
	"sync"
	"time"

	"github.com/ethereum/go-ethereum/common"
)

type Plan struct {
	Rounds             int              `json:"rounds"` // 0 = 满体力, 10, 12, or custom
	BatchSize          int              `json:"batchSize"`
	DynamicExtraRounds bool             `json:"dynamicExtraRounds"`
	ExtraRoundsLimit   int              `json:"extraRoundsLimit"`
	QueueFactionFilter string           `json:"queueFactionFilter"`
	AutoSweepAfterRun  bool             `json:"autoSweepAfterRun"`
	Who                []common.Address `json:"who"`
}

type Progress struct {
	Reason         string `json:"reason,omitempty"`
	Running        bool   `json:"running"`
	Round          int    `json:"round"`
	Rounds         int    `json:"rounds"`
	ExtraPlayed    int    `json:"extraPlayed"`
	CompletedAccts int    `json:"completedAccts"`
	TotalAccts     int    `json:"totalAccts"`
	ActiveAcct     string `json:"activeAcct,omitempty"`
	Step           string `json:"step"`
	Entered        int    `json:"entered"`
	Skipped        int    `json:"skipped"`
}

type Batch struct {
	mu     sync.Mutex
	run    *Runner
	st     *State
	cancel context.CancelFunc
	prog   Progress
}

func NewBatch(r *Runner, st *State) *Batch {
	return &Batch{run: r, st: st}
}

func (b *Batch) Running() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.prog.Running
}

func (b *Batch) set(fn func(p *Progress)) {
	b.mu.Lock()
	fn(&b.prog)
	p := b.prog
	b.mu.Unlock()
	b.st.Set(func(v *View) { v.Batch = p })
}

func (b *Batch) Stop() {
	b.mu.Lock()
	c := b.cancel
	b.mu.Unlock()
	if c != nil {
		b.st.Logf("warn", "收到停止指令，等待当前批次交易确认后收尾")
		c()
	}
}

func (b *Batch) Start(p Plan) error {
	if p.BatchSize <= 0 || p.BatchSize > 24 {
		p.BatchSize = defaultBatchSize
	}
	if p.Rounds < 0 || p.Rounds > 60 {
		return fmt.Errorf("局数需在 0（满体力）到 60 之间")
	}
	if _, _, err := b.run.ready(); err != nil {
		return err
	}
	b.mu.Lock()
	if b.prog.Running {
		b.mu.Unlock()
		return fmt.Errorf("批量开跑已在运行中")
	}
	if !b.st.TryBusy("批量开跑") {
		b.mu.Unlock()
		return fmt.Errorf("有其他链上操作正在进行")
	}
	ctx, cancel := context.WithCancel(context.Background())
	b.cancel = cancel
	b.prog = Progress{Running: true, Rounds: p.Rounds, Step: "初始化"}
	b.mu.Unlock()

	go func() {
		defer cancel()
		defer func() {
			b.set(func(pr *Progress) {
				pr.Running = false
				if pr.Step != "已停止" {
					pr.Step = "已完成"
				}
			})
			b.mu.Lock()
			b.cancel = nil
			b.mu.Unlock()
			b.st.Idle()
			rctx, rcancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer rcancel()
			_ = b.run.Refresh(rctx)
		}()
		b.loop(ctx, p)
	}()
	return nil
}

func (b *Batch) loop(ctx context.Context, p Plan) {
	sq, master, err := b.run.ready()
	if err != nil {
		b.st.Logf("bad", "%v", err)
		return
	}
	members, err := sq.Members(ctx)
	if err != nil {
		b.st.Logf("bad", "读取链上名册失败：%v", err)
		return
	}
	who := b.run.ks.localRoster(members)
	if len(p.Who) > 0 {
		roster := map[common.Address]bool{}
		for _, a := range who {
			roster[a] = true
		}
		filtered := make([]common.Address, 0, len(p.Who))
		for _, a := range p.Who {
			if roster[a] {
				filtered = append(filtered, a)
			}
		}
		who = filtered
	}
	if b.run.settings != nil && !b.run.settings.Get().MasterPlays {
		filtered := make([]common.Address, 0, len(who))
		for _, a := range who {
			if a != master.Address {
				filtered = append(filtered, a)
			}
		}
		who = filtered
	}
	if len(who) == 0 {
		b.st.Logf("warn", "没有可参赛的本地已入册账号")
		return
	}

	// Refresh to get latest faction & stamina info
	_ = b.run.Refresh(ctx)
	snap := b.st.Snapshot()
	who = filterByFaction(snap.Rows, who, p.QueueFactionFilter)
	if len(who) == 0 {
		b.st.Logf("warn", "按阵营策略（%s）筛选后无可参赛账号", p.QueueFactionFilter)
		return
	}

	b.set(func(pr *Progress) {
		pr.TotalAccts = len(who)
		pr.Step = "运行中"
	})

	// Track per-account target rounds
	cfg := b.run.Config()
	roundNo := 0
	for {
		if ctx.Err() != nil {
			b.set(func(pr *Progress) { pr.Step = "已停止"; pr.Reason = "手动停止" })
			return
		}

		pulses, err := sq.PulseBatch(ctx, cfg, who, "latest")
		if err != nil {
			b.st.Logf("bad", "读取账号状态失败：%v", err)
			time.Sleep(4 * time.Second)
			continue
		}

		// Determine eligible accounts for this wave
		var ready []common.Address
		completed := 0
		inQueueCount := 0
		extraCount := 0

		for _, row := range pulses {
			if row == nil || !row.Delegated {
				continue
			}
			if row.InQueue {
				inQueueCount++
				continue
			}
			if row.Stamina == 0 {
				completed++
				continue
			}

			// Compute target matches for this account
			target := p.Rounds
			if target == 0 {
				// 0 = 满体力
				target = int(row.MatchesToday + row.Stamina)
			} else if p.DynamicExtraRounds && int(row.MatchesToday) >= target {
				// 动态加局：基础局数完成后，若有帅旗额外体力则自动加局
				maxTotal := int(row.MatchesToday + row.Stamina)
				if p.ExtraRoundsLimit > 0 && target+p.ExtraRoundsLimit < maxTotal {
					maxTotal = target + p.ExtraRoundsLimit
				}
				target = maxTotal
			}

			if int(row.MatchesToday) >= target {
				completed++
				continue
			}
			if int(row.MatchesToday) >= baseDailyCap {
				extraCount++
			}
			ready = append(ready, row.Who)
		}

		b.set(func(pr *Progress) {
			pr.CompletedAccts = completed
			pr.ExtraPlayed = extraCount
		})

		if len(ready) == 0 {
			if inQueueCount > 0 {
				b.set(func(pr *Progress) { pr.Step = fmt.Sprintf("等待队列结算（%d 号排队中）", inQueueCount) })
				select {
				case <-ctx.Done():
					return
				case <-time.After(5 * time.Second):
					continue
				}
			}
			b.st.Logf("ok", "全部选中账号已达到目标局数或体力耗尽（完成 %d/%d 号）", completed, len(who))
			break
		}

		roundNo++
		b.set(func(pr *Progress) {
			pr.Round = roundNo
			pr.Step = fmt.Sprintf("第 %d 轮入场（待打 %d 号）", roundNo, len(ready))
		})

		for start := 0; start < len(ready); start += p.BatchSize {
			if ctx.Err() != nil {
				b.set(func(pr *Progress) { pr.Step = "已停止" })
				return
			}
			end := min(start+p.BatchSize, len(ready))
			chunk := ready[start:end]
			b.set(func(pr *Progress) {
				pr.ActiveAcct = short(chunk[0])
				pr.Step = fmt.Sprintf("第 %d 轮：提交批次 %d–%d / %d", roundNo, start+1, end, len(ready))
			})
			rec, err := sq.PlaySome(ctx, master, chunk)
			if err != nil {
				b.st.Logf("warn", "批次入场异常：%v，5 秒后重试", err)
				b.set(func(pr *Progress) { pr.Skipped += len(chunk) })
				select {
				case <-ctx.Done():
					return
				case <-time.After(5 * time.Second):
				}
				continue
			}
			b.set(func(pr *Progress) { pr.Entered += len(chunk) })
			if b.run.ledger != nil {
				b.run.ledger.RecordEvent("play", "批量开跑", len(chunk), big.NewInt(0), rec.TxHash.Hex(), fmt.Sprintf("第 %d 轮批量入场 %d 号", roundNo, len(chunk)))
			}
			b.st.Logf("ok", "第 %d 轮入场成功：%d 号（交易 %s）", roundNo, len(chunk), rec.TxHash.Hex())
		}

		// Wait briefly for match fill / settlement before next wave
		b.set(func(pr *Progress) { pr.Step = "等待区块结算…" })
		select {
		case <-ctx.Done():
			return
		case <-time.After(4 * time.Second):
		}
		_ = b.run.Refresh(ctx)
	}

	if p.AutoSweepAfterRun && ctx.Err() == nil {
		b.set(func(pr *Progress) { pr.Step = "自动归集全部 FT 到主号" })
		if err := b.run.ClaimCategory(ctx, who, 0, true); err != nil {
			b.st.Logf("warn", "自动归集失败：%v", err)
		}
	}
}
