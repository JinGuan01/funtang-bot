package main

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"strings"

	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/ethclient"
	"github.com/ethereum/go-ethereum/rpc"
)

type playUnavailable struct {
	Reason   string
	Capacity bool
}

func (e *playUnavailable) Error() string { return e.Reason }

type Squad struct {
	chain *Chain
	impl  common.Address
	acct  common.Address
	abi   abi.ABI
	views abi.ABI
}

const viewsHelperABI = `[
  {"inputs":[{"name":"player","type":"address"}],"name":"previewMiningRights","outputs":[{"name":"amount","type":"uint256"},{"name":"status","type":"uint8"}],"stateMutability":"nonpayable","type":"function"},
  {"inputs":[{"name":"player","type":"address"},{"name":"offset","type":"uint256"},{"name":"limit","type":"uint256"}],"name":"previewBannerProgress","outputs":[{"name":"total","type":"uint256"},{"components":[{"name":"bannerId","type":"uint256"},{"name":"miningRights","type":"uint256"},{"name":"releaseDays","type":"uint256"},{"name":"activeDays","type":"uint256"},{"name":"claimed","type":"uint256"},{"name":"fullyReleased","type":"bool"}],"name":"rows","type":"tuple[]"}],"stateMutability":"view","type":"function"},
  {"inputs":[],"name":"claimStipend","outputs":[{"name":"","type":"uint256"}],"stateMutability":"nonpayable","type":"function"}
]`

var extraReadABI, _ = abi.JSON(strings.NewReader(`[
  {"inputs":[{"name":"apprentice","type":"address"}],"name":"masterOf","outputs":[{"name":"","type":"address"}],"stateMutability":"view","type":"function"}
]`))

func explainCallError(err error) error {
	return err
}

type Config struct {
	Arena         common.Address `json:"arena"`
	Views         common.Address `json:"views"`
	Token         common.Address `json:"token"`
	Registry      common.Address `json:"registry"`
	Vesting       common.Address `json:"vesting"`
	GasToken      common.Address `json:"gasToken"`
	RewardLedger  common.Address `json:"rewardLedger"`
	BannerLedger  common.Address `json:"bannerLedger"`
	SectLedger    common.Address `json:"sectLedger"`
	LineageLedger common.Address `json:"lineageLedger"`
	StipendLedger common.Address `json:"stipendLedger"`
	Shifu         common.Address `json:"shifu"`
	Master        common.Address `json:"master"`
	Impl          common.Address `json:"impl"`
}

type Overview struct {
	Total           uint64   `json:"total"`
	Upgraded        uint64   `json:"upgraded"`
	CurrentGameID   uint64   `json:"currentGameId"`
	WaitingCount    uint64   `json:"waitingCount"`
	OldestUnsettled uint64   `json:"oldestUnsettled"`
	EntryFee        string   `json:"entryFee"`
	SectPrizePool   string   `json:"sectPrizePool"`
	StipendPool     string   `json:"stipendPool"`
	MasterBalance   string   `json:"masterBalance"`
	MasterGas       string   `json:"masterGas"`
	MasterWei       *big.Int `json:"-"`
}

type Pulse struct {
	Who                common.Address `json:"who"`
	Label              string         `json:"label"`
	Wallet             *big.Int       `json:"-"`
	GasBalance         *big.Int       `json:"-"`
	Allowance          *big.Int       `json:"-"`
	ArenaClaimable     *big.Int       `json:"-"`
	BannerClaimable    *big.Int       `json:"-"`
	SectClaimable      *big.Int       `json:"-"`
	LineageClaimable   *big.Int       `json:"-"`
	StipendClaimable   *big.Int       `json:"-"`
	VestingClaimable   *big.Int       `json:"-"`
	Total              *big.Int       `json:"-"`
	Ready              *big.Int       `json:"-"`

	Stamina            uint64 `json:"stamina"`
	MatchesToday       uint64 `json:"matchesToday"`
	ActiveBanners      uint64 `json:"activeBanners"`
	TotalBanners       uint64 `json:"totalBanners"`
	TodayNewBanners    uint64 `json:"todayNewBanners"`
	WinFlags           uint64 `json:"winFlags"`
	WinFlagsToday      uint64 `json:"winFlagsToday"`
	LoseFlags          uint64 `json:"loseFlags"`
	LoseFlagsToday     uint64 `json:"loseFlagsToday"`
	LineageUnlockGames uint64 `json:"lineageUnlockGames"`
	LastGame           uint64 `json:"lastGame"`
	Sect               uint8  `json:"sect"`    // 1..24 if bound, 0 if unbound
	Faction            string `json:"faction"` // 文 | 武 | 未绑
	Mentor             string `json:"mentor"`
	Delegated          bool   `json:"delegated"`
	InRoster           bool   `json:"inRoster"`
	InQueue            bool   `json:"inQueue"`
	HasJoined          bool   `json:"hasJoined"`
	Approved           bool   `json:"approved"`
	CanHarvest         bool   `json:"canHarvest"`

	WalletStr          string `json:"wallet"`
	GasBalanceStr      string `json:"gasBalance"`
	ArenaClaimableStr  string `json:"arenaClaimable"`
	BannerClaimableStr string `json:"bannerClaimable"`
	SectClaimableStr   string `json:"sectClaimable"`
	LineageClaimableStr string `json:"lineageClaimable"`
	StipendClaimableStr string `json:"stipendClaimable"`
	VestingClaimableStr string `json:"vestingClaimable"`
	TimedClaimableStr   string `json:"timedClaimable"`
	TotalStr            string `json:"total"`
	ReadyStr           string `json:"ready"`
	NetFT              string `json:"netFT"`
}

func NewSquad(c *Chain, impl, master common.Address) (*Squad, error) {
	parsed, err := abi.JSON(strings.NewReader(squadABI))
	if err != nil {
		return nil, err
	}
	vabi, err := abi.JSON(strings.NewReader(viewsHelperABI))
	if err != nil {
		return nil, err
	}
	return &Squad{chain: c, impl: impl, acct: master, abi: parsed, views: vabi}, nil
}

func (s *Squad) Impl() common.Address { return s.impl }

func (s *Squad) call(ctx context.Context, method string, args ...any) ([]any, error) {
	return s.callAt(ctx, s.acct, method, args...)
}

func (s *Squad) callAt(ctx context.Context, to common.Address, method string, args ...any) ([]any, error) {
	in, err := s.abi.Pack(method, args...)
	if err != nil {
		return nil, fmt.Errorf("%s 编码失败: %w", method, err)
	}
	out, err := s.chain.Call(ctx, to, in)
	if err != nil {
		return nil, fmt.Errorf("%s 调用失败: %w", method, err)
	}
	vals, err := s.abi.Unpack(method, out)
	if err != nil {
		return nil, fmt.Errorf("%s 解码失败: %w", method, err)
	}
	return vals, nil
}

func (s *Squad) Config(ctx context.Context) (*Config, error) {
	in, err := s.abi.Pack("config")
	if err != nil {
		return nil, err
	}
	out, err := s.chain.Call(ctx, s.impl, in)
	if err != nil {
		return nil, err
	}
	var res struct {
		C struct {
			Arena            common.Address
			Views            common.Address
			Token            common.Address
			Registry         common.Address
			Vesting          common.Address
			GasToken         common.Address
			RewardLedger     common.Address
			BannerLedger     common.Address
			SectLedger       common.Address
			LineageLedger    common.Address
			StipendLedger    common.Address
			Shifu            common.Address
			Master           common.Address
			DelegationTarget common.Address
		}
	}
	if err := s.abi.UnpackIntoInterface(&res, "config", out); err != nil {
		return nil, fmt.Errorf("解码 config 失败: %w", err)
	}
	return &Config{
		Arena:         res.C.Arena,
		Views:         res.C.Views,
		Token:         res.C.Token,
		Registry:      res.C.Registry,
		Vesting:       res.C.Vesting,
		GasToken:      res.C.GasToken,
		RewardLedger:  res.C.RewardLedger,
		BannerLedger:  res.C.BannerLedger,
		SectLedger:    res.C.SectLedger,
		LineageLedger: res.C.LineageLedger,
		StipendLedger: res.C.StipendLedger,
		Shifu:         res.C.Shifu,
		Master:        res.C.Master,
		Impl:          res.C.DelegationTarget,
	}, nil
}

func (s *Squad) Overview(ctx context.Context) (*Overview, error) {
	v, err := s.call(ctx, "overview")
	if err != nil {
		return nil, err
	}
	return decodeOverview(v), nil
}

func decodeOverview(v []any) *Overview {
	u := func(i int) uint64 {
		if i < len(v) {
			if b, ok := v[i].(*big.Int); ok {
				return b.Uint64()
			}
		}
		return 0
	}
	b := func(i int) *big.Int {
		if i < len(v) {
			if x, ok := v[i].(*big.Int); ok {
				return x
			}
		}
		return big.NewInt(0)
	}
	return &Overview{
		Total:           u(0),
		Upgraded:        u(1),
		CurrentGameID:   u(2),
		WaitingCount:    u(3),
		OldestUnsettled: u(4),
		EntryFee:        fmtUnits(b(5)),
		SectPrizePool:   fmtUnits(b(6)),
		StipendPool:     fmtUnits(b(7)),
		MasterBalance:   fmtUnits(b(8)),
		MasterGas:       fmtUnits(b(9)),
		MasterWei:       b(8),
	}
}

func (s *Squad) Members(ctx context.Context) ([]common.Address, error) {
	v, err := s.call(ctx, "allMembers")
	if err != nil {
		return nil, err
	}
	out, _ := v[0].([]common.Address)
	return out, nil
}

func (s *Squad) PulseBatch(ctx context.Context, cfg *Config, who []common.Address, tag string) ([]*Pulse, error) {
	if len(who) == 0 {
		return nil, nil
	}
	if tag == "" {
		tag = "latest"
	}
	stipendCallData, _ := s.views.Pack("claimStipend")

	out := make([]*Pulse, len(who))
	const chunk = 15
	winThreshold := new(big.Int).Mul(big.NewInt(120), big.NewInt(1e18))
	for start := 0; start < len(who); start += chunk {
		end := min(start+chunk, len(who))
		n := end - start

		pulseRaw := make([]hexutil.Bytes, n)
		bannerRaw := make([]hexutil.Bytes, n)
		stipendRaw := make([]hexutil.Bytes, n)
		progressRaw := make([]hexutil.Bytes, n)

		reqs := make([]rpc.BatchElem, 0, n*4)
		for i := 0; i < n; i++ {
			addr := who[start+i]
			pData, err := s.abi.Pack("pulse", addr)
			if err != nil {
				return nil, err
			}
			bData, err := s.views.Pack("previewMiningRights", addr)
			if err != nil {
				return nil, err
			}
			progData, err := s.views.Pack("previewBannerProgress", addr, big.NewInt(0), big.NewInt(100))
			if err != nil {
				return nil, err
			}
			reqs = append(reqs,
				rpc.BatchElem{
					Method: "eth_call",
					Args:   []any{map[string]any{"to": s.acct, "data": hexutil.Bytes(pData)}, tag},
					Result: &pulseRaw[i],
				},
				rpc.BatchElem{
					Method: "eth_call",
					Args:   []any{map[string]any{"to": cfg.Views, "data": hexutil.Bytes(bData)}, tag},
					Result: &bannerRaw[i],
				},
				rpc.BatchElem{
					Method: "eth_call",
					Args:   []any{map[string]any{"from": addr, "to": cfg.StipendLedger, "data": hexutil.Bytes(stipendCallData)}, tag},
					Result: &stipendRaw[i],
				},
				rpc.BatchElem{
					Method: "eth_call",
					Args:   []any{map[string]any{"to": cfg.Views, "data": hexutil.Bytes(progData)}, tag},
					Result: &progressRaw[i],
				},
			)
		}

		err := s.chain.retry(ctx, func(ctx context.Context, cl *ethclient.Client) error {
			return cl.Client().BatchCallContext(ctx, reqs)
		})
		if err != nil {
			return nil, err
		}

		for i := 0; i < n; i++ {
			idx := start + i
			if reqs[i*4].Error != nil {
				return nil, fmt.Errorf("读取 %s 状态失败: %w", short(who[idx]), reqs[i*4].Error)
			}
			p, err := s.decodePulse(who[idx], pulseRaw[i])
			if err != nil {
				return nil, err
			}
			// Banner preview (optional best-effort)
			p.BannerClaimable = big.NewInt(0)
			if reqs[i*4+1].Error == nil && len(bannerRaw[i]) >= 32 {
				if vals, err := s.views.Unpack("previewMiningRights", bannerRaw[i]); err == nil && len(vals) >= 1 {
					if amt, ok := vals[0].(*big.Int); ok && amt != nil {
						p.BannerClaimable = amt
					}
				}
			}
			// Stipend preview (simulated claimStipend, reverts when 0)
			p.StipendClaimable = big.NewInt(0)
			if reqs[i*4+2].Error == nil && len(stipendRaw[i]) >= 32 {
				if vals, err := s.views.Unpack("claimStipend", stipendRaw[i]); err == nil && len(vals) >= 1 {
					if amt, ok := vals[0].(*big.Int); ok && amt != nil {
						p.StipendClaimable = amt
					}
				}
			}
			// Banner progress -> split into WinFlags (180 FT) and LoseFlags (90 FT), plus today's new flags
			if reqs[i*4+3].Error == nil && len(progressRaw[i]) >= 64 {
				var prog struct {
					Total *big.Int
					Rows  []struct {
						BannerId      *big.Int
						MiningRights  *big.Int
						ReleaseDays   *big.Int
						ActiveDays    *big.Int
						Claimed       *big.Int
						FullyReleased bool
					}
				}
				if err := s.views.UnpackIntoInterface(&prog, "previewBannerProgress", progressRaw[i]); err == nil {
					totalRows := len(prog.Rows)
					todayStart := totalRows
					if p.TodayNewBanners > 0 {
						if int(p.TodayNewBanners) >= totalRows {
							todayStart = 0
						} else {
							todayStart = totalRows - int(p.TodayNewBanners)
						}
					}
					for bi, br := range prog.Rows {
						isWin := br.MiningRights != nil && br.MiningRights.Cmp(winThreshold) >= 0
						if isWin {
							p.WinFlags++
							if bi >= todayStart {
								p.WinFlagsToday++
							}
						} else {
							p.LoseFlags++
							if bi >= todayStart {
								p.LoseFlagsToday++
							}
						}
					}
				}
			}
			p.BannerClaimableStr = fmtUnits(p.BannerClaimable)
			p.StipendClaimableStr = fmtUnits(p.StipendClaimable)
			timed := new(big.Int).Add(p.LineageClaimable, p.StipendClaimable)
			p.TimedClaimableStr = fmtUnits(timed)

			// Recompute Total & Ready with all 6 rewards included
			rewardsSum := new(big.Int).Add(p.ArenaClaimable, p.BannerClaimable)
			rewardsSum.Add(rewardsSum, p.SectClaimable)
			rewardsSum.Add(rewardsSum, p.LineageClaimable)
			rewardsSum.Add(rewardsSum, p.StipendClaimable)
			rewardsSum.Add(rewardsSum, p.VestingClaimable)

			p.Total = new(big.Int).Add(p.Wallet, rewardsSum)
			collectible := big.NewInt(0)
			if who[idx] != s.acct {
				collectible = p.Wallet
			}
			p.Ready = new(big.Int).Add(collectible, rewardsSum)
			p.CanHarvest = p.Ready.Sign() > 0
			p.TotalStr = fmtUnits(p.Total)
			p.ReadyStr = fmtUnits(p.Ready)

			out[idx] = p
		}
	}
	return out, nil
}

func (s *Squad) decodePulse(who common.Address, raw []byte) (*Pulse, error) {
	var res struct {
		P struct {
			Wallet             *big.Int
			GasBalance         *big.Int
			Allowance          *big.Int
			ArenaClaimable     *big.Int
			SectClaimable      *big.Int
			LineageClaimable   *big.Int
			VestingClaimable   *big.Int
			Stamina            *big.Int
			MatchesToday       *big.Int
			ActiveBanners      *big.Int
			TotalBanners       *big.Int
			TodayNewBanners    *big.Int
			LineageUnlockGames *big.Int
			LastGame           *big.Int
			Sect               uint8
			Mentor             common.Address
			Delegated          bool
			InQueue            bool
			HasJoined          bool
		}
	}
	if err := s.abi.UnpackIntoInterface(&res, "pulse", raw); err != nil {
		return nil, fmt.Errorf("pulse 解码失败: %w", err)
	}
	p := res.P
	nz := func(v *big.Int) *big.Int {
		if v == nil {
			return big.NewInt(0)
		}
		return v
	}
	minApprove := new(big.Int).Mul(big.NewInt(10_000), big.NewInt(1e18))

	bound := p.Mentor != (common.Address{})
	sectNum := uint8(0)
	faction := "未绑"
	if bound {
		sectNum = p.Sect + 1 // contract 0..23 -> UI 1..24
		if sectNum <= 12 {
			faction = "文"
		} else {
			faction = "武"
		}
	}
	mentorStr := ""
	if bound {
		mentorStr = p.Mentor.Hex()
	}

	return &Pulse{
		Who:                 who,
		Wallet:              nz(p.Wallet),
		GasBalance:          nz(p.GasBalance),
		Allowance:           nz(p.Allowance),
		ArenaClaimable:      nz(p.ArenaClaimable),
		BannerClaimable:     big.NewInt(0),
		SectClaimable:       nz(p.SectClaimable),
		LineageClaimable:    nz(p.LineageClaimable),
		StipendClaimable:    big.NewInt(0),
		VestingClaimable:    nz(p.VestingClaimable),
		Stamina:             nz(p.Stamina).Uint64(),
		MatchesToday:        nz(p.MatchesToday).Uint64(),
		ActiveBanners:       nz(p.ActiveBanners).Uint64(),
		TotalBanners:        nz(p.TotalBanners).Uint64(),
		TodayNewBanners:     nz(p.TodayNewBanners).Uint64(),
		LineageUnlockGames:  nz(p.LineageUnlockGames).Uint64(),
		LastGame:            nz(p.LastGame).Uint64(),
		Sect:                sectNum,
		Faction:             faction,
		Mentor:              mentorStr,
		Delegated:           p.Delegated,
		InQueue:             p.InQueue,
		HasJoined:           p.HasJoined,
		Approved:            nz(p.Allowance).Cmp(minApprove) >= 0,
		WalletStr:           fmtUnits(nz(p.Wallet)),
		GasBalanceStr:       formatUnits(nz(p.GasBalance), 6),
		ArenaClaimableStr:   fmtUnits(nz(p.ArenaClaimable)),
		BannerClaimableStr:  "0",
		SectClaimableStr:    fmtUnits(nz(p.SectClaimable)),
		LineageClaimableStr: fmtUnits(nz(p.LineageClaimable)),
		StipendClaimableStr: "0",
		VestingClaimableStr: fmtUnits(nz(p.VestingClaimable)),
		NetFT:               "0",
	}, nil
}

func (s *Squad) send(ctx context.Context, master *Seat, gasLimit uint64, method string, args ...any) (*types.Receipt, error) {
	if master == nil {
		return nil, errors.New("主号未解锁")
	}
	data, err := s.abi.Pack(method, args...)
	if err != nil {
		return nil, fmt.Errorf("%s 编码失败: %w", method, err)
	}
	return s.chain.SendCall(ctx, master, s.acct, data, gasLimit)
}

func DeploySquad(ctx context.Context, c *Chain, master *Seat, net *Network, shifu common.Address) (common.Address, error) {
	parsed, err := abi.JSON(strings.NewReader(squadABI))
	if err != nil {
		return common.Address{}, err
	}
	args, err := parsed.Pack("", net.Arena, net.Views, net.Token, net.Registry, net.Vesting, net.GasToken, master.Address, shifu)
	if err != nil {
		return common.Address{}, err
	}
	code := append(hexutil.MustDecode(squadBytecode), args...)
	var est uint64
	err = c.retry(ctx, func(ctx context.Context, cl *ethclient.Client) error {
		var e error
		est, e = cl.EstimateGas(ctx, ethereum.CallMsg{From: master.Address, Data: code})
		return e
	})
	if err != nil {
		return common.Address{}, fmt.Errorf("部署预估 Gas 失败: %w", err)
	}
	nonce, err := c.PendingNonce(ctx, master.Address)
	if err != nil {
		return common.Address{}, err
	}
	tx := types.NewContractCreation(nonce, big.NewInt(0), est*13/10+100_000, c.GasPrice(), code)
	signed, err := master.signTx(tx, types.LatestSignerForChainID(big.NewInt(c.chainID)))
	if err != nil {
		return common.Address{}, err
	}
	if err := c.Send(ctx, signed); err != nil {
		return common.Address{}, err
	}
	rec, err := c.WaitReceipt(ctx, signed.Hash())
	if err != nil {
		return common.Address{}, err
	}
	if rec.Status != types.ReceiptStatusSuccessful {
		return common.Address{}, fmt.Errorf("部署合约失败（%s）", signed.Hash().Hex())
	}
	addr := rec.ContractAddress
	if addr == (common.Address{}) {
		addr = crypto.CreateAddress(master.Address, nonce)
	}
	return addr, nil
}

func (s *Squad) AddMembers(ctx context.Context, master *Seat, who []common.Address) (*types.Receipt, error) {
	return s.send(ctx, master, 0, "addMembers", who)
}

func (s *Squad) RemoveMember(ctx context.Context, master *Seat, who common.Address) (*types.Receipt, error) {
	return s.send(ctx, master, 0, "removeMember", who)
}

func (s *Squad) PrepareWithSects(ctx context.Context, master *Seat, who []common.Address, sects []uint8) (*types.Receipt, error) {
	return s.send(ctx, master, 0, "prepareWithSects", who, sects)
}

func (s *Squad) PlaySome(ctx context.Context, master *Seat, who []common.Address) (*types.Receipt, error) {
	return s.send(ctx, master, 0, "playSome", who)
}

func (s *Squad) ClaimCategorySome(ctx context.Context, master *Seat, who []common.Address, category uint8, doSweep bool) (*types.Receipt, error) {
	return s.send(ctx, master, 0, "claimCategorySome", who, category, doSweep)
}

func (s *Squad) SweepGasSome(ctx context.Context, master *Seat, who []common.Address) (*types.Receipt, error) {
	return s.send(ctx, master, 0, "sweepGasSome", who)
}

func fmtUnits(v *big.Int) string { return formatUnits(v, 2) }

func formatUnits(v *big.Int, places int) string {
	if v == nil || v.Sign() == 0 {
		return "0"
	}
	neg := v.Sign() < 0
	abs := new(big.Int).Abs(v)
	base := new(big.Int).Exp(big.NewInt(10), big.NewInt(18), nil)
	whole := new(big.Int).Quo(abs, base)
	rem := new(big.Int).Rem(abs, base)

	if places <= 0 {
		if neg {
			return "-" + whole.String()
		}
		return whole.String()
	}
	frac := fmt.Sprintf("%018s", rem.String())[:places]
	frac = strings.TrimRight(frac, "0")
	res := whole.String()
	if frac != "" {
		res += "." + frac
	}
	if neg {
		return "-" + res
	}
	return res
}
