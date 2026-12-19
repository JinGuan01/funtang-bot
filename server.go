package main

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"time"

	"github.com/ethereum/go-ethereum/common"
)

type Server struct {
	ks            *Keystore
	st            *State
	run           *Runner
	batch         *Batch
	chain         *Chain
	token         string
	settings      *SettingsStore
	ledger        *LedgerStore
	startContract string
}

func NewServer(ks *Keystore, st *State, run *Runner, b *Batch, c *Chain) (*Server, error) {
	buf := make([]byte, 24)
	if _, err := rand.Read(buf); err != nil {
		return nil, err
	}
	settings, err := LoadSettings(ks.Path()+".settings.json", c.chainID)
	if err != nil {
		return nil, err
	}
	ledger := LoadLedger(ks.Path() + ".ledger.json")
	c.journalPath = ks.Path() + ".pending.json"
	run.settings = settings
	run.ledger = ledger
	return &Server{
		settings: settings,
		ledger:   ledger,
		ks:       ks,
		st:       st,
		run:      run,
		batch:    b,
		chain:    c,
		token:    hex.EncodeToString(buf),
	}, nil
}

func (s *Server) Token() string { return s.token }

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/state", s.guard(s.handleState, false))
	mux.HandleFunc("/api/unlock", s.guard(s.handleUnlock, true))
	mux.HandleFunc("/api/lock", s.guard(s.handleLock, true))
	mux.HandleFunc("/api/refresh", s.guard(s.handleRefresh, true))
	mux.HandleFunc("/api/settings", s.guard(s.handleSettings, true))
	mux.HandleFunc("/api/derive", s.guard(s.handleDeriveSaved, true))
	mux.HandleFunc("/api/vault/reload", s.guard(s.handleVaultReload, true))
	mux.HandleFunc("/api/seat/rename", s.guard(s.handleSeatRename, true))
	mux.HandleFunc("/api/seat/remove", s.guard(s.handleSeatRemove, true))
	mux.HandleFunc("/api/deploy", s.guard(s.handleDeploy, true))
	mux.HandleFunc("/api/attach", s.guard(s.handleAttach, true))
	mux.HandleFunc("/api/delegate", s.guard(s.handleDelegate, true))
	mux.HandleFunc("/api/delegate/revoke", s.guard(s.handleRevokeDelegation, true))
	mux.HandleFunc("/api/roster/add", s.guard(s.handleRosterAdd, true))
	mux.HandleFunc("/api/roster/remove", s.guard(s.handleRosterRemove, true))
	mux.HandleFunc("/api/prepare", s.guard(s.handlePrepare, true))
	mux.HandleFunc("/api/play", s.guard(s.handlePlay, true))
	mux.HandleFunc("/api/claim", s.guard(s.handleClaim, true))
	mux.HandleFunc("/api/fund", s.guard(s.handleFund, true))
	mux.HandleFunc("/api/sweepgas", s.guard(s.handleSweepGas, true))
	mux.HandleFunc("/api/receipts", s.guard(s.handleReceipts, true))
	mux.HandleFunc("/api/batch/start", s.guard(s.handleBatchStart, true))
	mux.HandleFunc("/api/batch/stop", s.guard(s.handleBatchStop, true))
	mux.HandleFunc("/api/ledger/reset", s.guard(s.handleLedgerReset, true))
	mux.HandleFunc("/api/ledger/sync", s.guard(s.handleLedgerSync, true))
	mux.HandleFunc("/api/transaction/recover", s.guard(s.handleRecoverTransaction, true))
	mux.HandleFunc("/api/", http.NotFound)
	mux.Handle("/", uiHandler())

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; font-src 'self' data:; connect-src 'self'; object-src 'none'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "no-store")
		mux.ServeHTTP(w, r)
	})
}

func (s *Server) guard(h http.HandlerFunc, write bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		method := http.MethodGet
		if write {
			method = http.MethodPost
		}
		if r.Method != method {
			w.Header().Set("Allow", method)
			s.fail(w, 405, fmt.Errorf("只接受 %s", method))
			return
		}
		if !localHost(r.Host) {
			s.fail(w, 403, fmt.Errorf("只接受本机访问，收到的 Host 是 %q", r.Host))
			return
		}
		if o := r.Header.Get("Origin"); o != "" && !s.sameOrigin(o, r.Host) {
			s.fail(w, 403, fmt.Errorf("跨站请求被拒绝"))
			return
		}
		tok := r.Header.Get("X-Token")
		if subtle.ConstantTimeCompare([]byte(tok), []byte(s.token)) != 1 {
			s.fail(w, 401, fmt.Errorf("访问令牌不对 —— 请使用启动时打印的完整本地链接打开页面"))
			return
		}
		h(w, r)
	}
}

func localHost(host string) bool {
	h := host
	if i := strings.LastIndex(host, ":"); i >= 0 && !strings.Contains(host[i:], "]") {
		h = host[:i]
	}
	h = strings.Trim(h, "[]")
	switch h {
	case "127.0.0.1", "localhost", "::1", "":
		return true
	}
	return false
}

func (s *Server) sameOrigin(origin, host string) bool {
	u, err := url.Parse(origin)
	if err != nil {
		return false
	}
	return u.Scheme == "http" && u.Host == host && u.User == nil && u.Path == "" && u.RawQuery == "" && u.Fragment == ""
}

func (s *Server) writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func (s *Server) fail(w http.ResponseWriter, code int, err error) {
	s.writeJSON(w, code, map[string]string{"error": err.Error()})
}

func (s *Server) ok(w http.ResponseWriter) {
	s.writeJSON(w, 200, s.snapshot())
}

func (s *Server) snapshot() View {
	v := s.st.Snapshot()
	v.VaultPath = s.ks.Path()
	v.DataDir = filepath.Dir(v.VaultPath)
	v.SystemName = filepath.Base(v.DataDir)
	if v.SystemName == ".data" {
		v.SystemName = filepath.Base(filepath.Dir(v.DataDir))
	}
	var err error
	v.Pending, err = s.chain.pending()
	if err != nil {
		v.PendingError = err.Error()
	}
	if v.Pending != nil {
		v.Pending.Raw = nil
		if v.Pending.Resolved {
			v.Pending = nil
		}
	}
	v.Settings = s.settings.Get()
	if s.ledger != nil {
		v.Ledger = s.ledger.Summary()
	}
	v.Locked = s.ks.Locked()
	v.HasVault = s.ks.Exists()
	v.Seats = s.ks.Meta()
	v.MnemonicSources = s.ks.MnemonicSources()
	v.ImportCommands = terminalImportCommands(s.ks.Path())
	if lim := s.ks.IdleLimit(); lim > 0 && !s.ks.Locked() {
		if left := lim - s.ks.IdleFor(); left > 0 {
			v.LockIn = int(left.Seconds())
		}
	}
	if m := s.ks.Master(); m != nil {
		v.Master = m.Address.Hex()
	} else {
		for _, meta := range v.Seats {
			if meta.Kind == "master" {
				v.Master = meta.Address
			}
		}
	}
	return v
}

func (s *Server) body(r *http.Request, out any) error {
	defer r.Body.Close()
	decoder := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 256<<10))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(out); err != nil {
		return fmt.Errorf("请求内容不是合法 JSON: %w", err)
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return fmt.Errorf("请求只能包含一个 JSON 对象")
	}
	return nil
}

func (s *Server) busy(what string, fn func(ctx context.Context) error) error {
	if !s.st.TryBusy(what) {
		return fmt.Errorf("正在%s，等它做完", s.st.Busy())
	}
	defer s.st.Idle()
	s.ks.Touch()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	if err := fn(ctx); err != nil {
		s.st.Logf("bad", "%s失败：%v", what, err)
		return err
	}
	rctx, rcancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer rcancel()
	_ = s.run.Refresh(rctx)
	return nil
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	s.writeJSON(w, 200, s.snapshot())
}

func (s *Server) handleUnlock(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Password string `json:"password"`
	}
	if err := s.body(r, &b); err != nil {
		s.fail(w, 400, err)
		return
	}
	if err := s.ks.Unlock(b.Password); err != nil {
		s.fail(w, 400, err)
		return
	}
	s.st.Logf("ok", "密钥文件已解锁，加载 %d 个本地账号", len(s.ks.Seats()))

	// Auto-attach saved or CLI-provided contract
	contractAddr := s.startContract
	if contractAddr == "" {
		contractAddr = s.settings.Get().Contract
	}
	if contractAddr != "" && common.IsHexAddress(contractAddr) {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		if err := s.run.Attach(ctx, common.HexToAddress(contractAddr)); err != nil {
			s.st.Logf("warn", "自动连接合约失败：%v", err)
		} else {
			_ = s.run.Refresh(ctx)
		}
	}
	s.ok(w)
}

func (s *Server) handleLock(w http.ResponseWriter, r *http.Request) {
	s.batch.Stop()
	s.ks.Lock()
	s.st.Logf("warn", "已手动锁定退出 —— 私钥已从内存清除")
	s.ok(w)
}

func (s *Server) handleRefresh(w http.ResponseWriter, r *http.Request) {
	if err := s.busy("刷新链上状态", func(ctx context.Context) error {
		return s.run.Refresh(ctx)
	}); err != nil {
		s.fail(w, 400, err)
		return
	}
	s.ok(w)
}

func (s *Server) handleSettings(w http.ResponseWriter, r *http.Request) {
	var req struct {
		MasterPlays        *bool    `json:"masterPlays"`
		Rounds             *int     `json:"rounds"`
		BatchSize          *int     `json:"batchSize"`
		DynamicExtraRounds *bool    `json:"dynamicExtraRounds"`
		ExtraRoundsLimit   *int     `json:"extraRoundsLimit"`
		FactionStrategy    *string  `json:"factionStrategy"`
		FixedSect          *int     `json:"fixedSect"`
		QueueFactionFilter *string  `json:"queueFactionFilter"`
		AutoSweepAfterRun  *bool    `json:"autoSweepAfterRun"`
		InitialFT          *float64 `json:"initialFT"`
		TokenPrice         *float64 `json:"tokenPrice"`
		Theme              *string  `json:"theme"`
		All                *bool    `json:"all"`
		Selected           []string `json:"selected"`
	}
	if err := s.body(r, &req); err != nil {
		s.fail(w, 400, err)
		return
	}
	if err := s.settings.Update(func(v *Settings) {
		if req.MasterPlays != nil {
			v.MasterPlays = *req.MasterPlays
		}
		if req.Rounds != nil {
			v.Rounds = *req.Rounds
		}
		if req.BatchSize != nil {
			v.BatchSize = *req.BatchSize
		}
		if req.DynamicExtraRounds != nil {
			v.DynamicExtraRounds = *req.DynamicExtraRounds
		}
		if req.ExtraRoundsLimit != nil {
			v.ExtraRoundsLimit = *req.ExtraRoundsLimit
		}
		if req.FactionStrategy != nil {
			v.FactionStrategy = *req.FactionStrategy
		}
		if req.FixedSect != nil {
			v.FixedSect = *req.FixedSect
		}
		if req.QueueFactionFilter != nil {
			v.QueueFactionFilter = *req.QueueFactionFilter
		}
		if req.AutoSweepAfterRun != nil {
			v.AutoSweepAfterRun = *req.AutoSweepAfterRun
		}
		if req.InitialFT != nil {
			v.InitialFT = *req.InitialFT
		}
		if req.TokenPrice != nil {
			v.TokenPrice = *req.TokenPrice
		}
		if req.Theme != nil {
			v.Theme = *req.Theme
		}
		if req.All != nil {
			v.All = *req.All
		}
		if req.Selected != nil {
			v.Selected = req.Selected
		}
	}); err != nil {
		s.fail(w, 400, err)
		return
	}
	s.ok(w)
}

func (s *Server) handleDeriveSaved(w http.ResponseWriter, r *http.Request) {
	var req DeriveSavedRequest
	if err := s.body(r, &req); err != nil {
		s.fail(w, 400, err)
		return
	}
	added, err := s.ks.DeriveSaved(req)
	if err != nil {
		s.fail(w, 400, err)
		return
	}
	s.st.Logf("ok", "已从本地助记词派生 %d 个子号", added)
	s.ok(w)
}

func (s *Server) handleVaultReload(w http.ResponseWriter, r *http.Request) {
	if err := s.ks.Load(); err != nil {
		s.fail(w, 400, err)
		return
	}
	s.st.Logf("ok", "已重新载入本地密钥文件")
	s.ok(w)
}

func (s *Server) handleSeatRemove(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Password string `json:"password"`
		Address  string `json:"address"`
	}
	if err := s.body(r, &req); err != nil {
		s.fail(w, 400, err)
		return
	}
	a, err := parseAddr(req.Address)
	if err != nil {
		s.fail(w, 400, err)
		return
	}
	if err := s.ks.RemoveSeat(req.Password, a); err != nil {
		s.fail(w, 400, err)
		return
	}
	s.ok(w)
}

func (s *Server) handleDeploy(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Shifu string `json:"shifu"`
	}
	if err := s.body(r, &req); err != nil {
		s.fail(w, 400, err)
		return
	}
	shifu, err := parseAddr(req.Shifu)
	if err != nil || shifu == (common.Address{}) {
		s.fail(w, 400, fmt.Errorf("请填写有效的师父地址"))
		return
	}
	var deployed common.Address
	if err := s.busy("部署 FuntangSquad 合约", func(ctx context.Context) error {
		var derr error
		deployed, derr = s.run.Deploy(ctx, shifu)
		return derr
	}); err != nil {
		s.fail(w, 400, err)
		return
	}
	_ = s.settings.Update(func(v *Settings) {
		v.Contract = deployed.Hex()
		if m := s.ks.Master(); m != nil {
			v.Master = m.Address.Hex()
		}
	})
	s.ok(w)
}

func (s *Server) handleAttach(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Contract string `json:"contract"`
	}
	if err := s.body(r, &req); err != nil {
		s.fail(w, 400, err)
		return
	}
	addr, err := parseAddr(req.Contract)
	if err != nil || addr == (common.Address{}) {
		s.fail(w, 400, fmt.Errorf("合约地址无效"))
		return
	}
	if err := s.busy("连接个人合约", func(ctx context.Context) error {
		return s.run.Attach(ctx, addr)
	}); err != nil {
		s.fail(w, 400, err)
		return
	}
	_ = s.settings.Update(func(v *Settings) {
		v.Contract = addr.Hex()
		if m := s.ks.Master(); m != nil {
			v.Master = m.Address.Hex()
		}
	})
	s.ok(w)
}

func (s *Server) handleDelegate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Who []string `json:"who"`
	}
	if err := s.body(r, &req); err != nil {
		s.fail(w, 400, err)
		return
	}
	who, err := parseAddrs(req.Who)
	if err != nil {
		s.fail(w, 400, err)
		return
	}
	if err := s.busy("EIP-7702 批量委托", func(ctx context.Context) error {
		return s.run.DelegateAll(ctx, who)
	}); err != nil {
		s.fail(w, 400, err)
		return
	}
	s.ok(w)
}

func (s *Server) handleRosterAdd(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Who []string `json:"who"`
	}
	if err := s.body(r, &req); err != nil {
		s.fail(w, 400, err)
		return
	}
	who, err := parseAddrs(req.Who)
	if err != nil {
		s.fail(w, 400, err)
		return
	}
	if err := s.busy("写入链上名册", func(ctx context.Context) error {
		return s.run.RosterAdd(ctx, who)
	}); err != nil {
		s.fail(w, 400, err)
		return
	}
	s.ok(w)
}

func (s *Server) handleRosterRemove(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Who string `json:"who"`
	}
	if err := s.body(r, &req); err != nil {
		s.fail(w, 400, err)
		return
	}
	a, err := parseAddr(req.Who)
	if err != nil {
		s.fail(w, 400, err)
		return
	}
	if err := s.busy("移出链上名册", func(ctx context.Context) error {
		return s.run.RosterRemove(ctx, a)
	}); err != nil {
		s.fail(w, 400, err)
		return
	}
	s.ok(w)
}

func (s *Server) handlePrepare(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Who             []string `json:"who"`
		FactionStrategy string   `json:"factionStrategy"`
		FixedSect       int      `json:"fixedSect"`
	}
	if err := s.body(r, &req); err != nil {
		s.fail(w, 400, err)
		return
	}
	who, err := parseAddrs(req.Who)
	if err != nil {
		s.fail(w, 400, err)
		return
	}
	if err := s.busy("批量拜师宗门与授权", func(ctx context.Context) error {
		return s.run.Prepare(ctx, who, req.FactionStrategy, req.FixedSect)
	}); err != nil {
		s.fail(w, 400, err)
		return
	}
	s.ok(w)
}

func (s *Server) handlePlay(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Who []string `json:"who"`
	}
	if err := s.body(r, &req); err != nil {
		s.fail(w, 400, err)
		return
	}
	who, err := parseAddrs(req.Who)
	if err != nil {
		s.fail(w, 400, err)
		return
	}
	if err := s.busy("单轮入场", func(ctx context.Context) error {
		return s.run.PlayOnce(ctx, who)
	}); err != nil {
		s.fail(w, 400, err)
		return
	}
	s.ok(w)
}

func (s *Server) handleClaim(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Who      []string `json:"who"`
		Category uint8    `json:"category"` // 0=all, 1=arena, 2=banner, 3=sect, 4=lineage, 5=stipend, 6=vesting
		Sweep    bool     `json:"sweep"`
	}
	if err := s.body(r, &req); err != nil {
		s.fail(w, 400, err)
		return
	}
	who, err := parseAddrs(req.Who)
	if err != nil {
		s.fail(w, 400, err)
		return
	}
	label := categoryNames[req.Category]
	if label == "" {
		label = "领取奖励"
	}
	if err := s.busy(label, func(ctx context.Context) error {
		return s.run.ClaimCategory(ctx, who, req.Category, req.Sweep)
	}); err != nil {
		s.fail(w, 400, err)
		return
	}
	s.ok(w)
}

func (s *Server) handleSweepGas(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Who []string `json:"who"`
	}
	if err := s.body(r, &req); err != nil {
		s.fail(w, 400, err)
		return
	}
	who, err := parseAddrs(req.Who)
	if err != nil {
		s.fail(w, 400, err)
		return
	}
	if err := s.busy("一键收集 Gas 到主号", func(ctx context.Context) error {
		return s.run.SweepGas(ctx, who)
	}); err != nil {
		s.fail(w, 400, err)
		return
	}
	s.ok(w)
}

func (s *Server) handleReceipts(w http.ResponseWriter, r *http.Request) {
	if err := s.busy("查回执与结算", func(ctx context.Context) error {
		return s.run.CheckReceipts(ctx)
	}); err != nil {
		s.fail(w, 400, err)
		return
	}
	s.ok(w)
}

func (s *Server) handleBatchStart(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Rounds             int      `json:"rounds"`
		BatchSize          int      `json:"batchSize"`
		DynamicExtraRounds bool     `json:"dynamicExtraRounds"`
		ExtraRoundsLimit   int      `json:"extraRoundsLimit"`
		QueueFactionFilter string   `json:"queueFactionFilter"`
		AutoSweepAfterRun  bool     `json:"autoSweepAfterRun"`
		Who                []string `json:"who"`
	}
	if err := s.body(r, &req); err != nil {
		s.fail(w, 400, err)
		return
	}
	who, err := parseAddrs(req.Who)
	if err != nil {
		s.fail(w, 400, err)
		return
	}
	if err := s.batch.Start(Plan{
		Rounds:             req.Rounds,
		BatchSize:          req.BatchSize,
		DynamicExtraRounds: req.DynamicExtraRounds,
		ExtraRoundsLimit:   req.ExtraRoundsLimit,
		QueueFactionFilter: req.QueueFactionFilter,
		AutoSweepAfterRun:  req.AutoSweepAfterRun,
		Who:                who,
	}); err != nil {
		s.fail(w, 400, err)
		return
	}
	s.ok(w)
}

func (s *Server) handleBatchStop(w http.ResponseWriter, r *http.Request) {
	s.batch.Stop()
	s.ok(w)
}

func (s *Server) handleLedgerReset(w http.ResponseWriter, r *http.Request) {
	if s.ledger != nil {
		s.ledger.ResetBaseline(s.st.Snapshot().Rows)
		s.st.Logf("ok", "已重置收益账簿基准")
	}
	s.ok(w)
}

func (s *Server) handleLedgerSync(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Mode     string `json:"mode"`
		FromDate string `json:"fromDate"`
		ToDate   string `json:"toDate"`
	}
	if err := s.body(r, &req); err != nil {
		s.fail(w, 400, err)
		return
	}
	if err := s.busy("拉取链上账簿", func(ctx context.Context) error {
		return s.run.SyncLedger(ctx, req.Mode, req.FromDate, req.ToDate)
	}); err != nil {
		s.fail(w, 400, err)
		return
	}
	s.ok(w)
}

func (s *Server) handleRecoverTransaction(w http.ResponseWriter, r *http.Request) {
	if err := s.busy("恢复待确认交易", func(ctx context.Context) error {
		return s.run.CheckReceipts(ctx)
	}); err != nil {
		s.fail(w, 400, err)
		return
	}
	s.ok(w)
}

func parseAddr(s string) (common.Address, error) {
	s = strings.TrimSpace(s)
	if !common.IsHexAddress(s) {
		return common.Address{}, fmt.Errorf("无效地址: %q", s)
	}
	return common.HexToAddress(s), nil
}

func parseAddrs(in []string) ([]common.Address, error) {
	out := make([]common.Address, 0, len(in))
	seen := map[common.Address]bool{}
	for _, s := range in {
		a, err := parseAddr(s)
		if err != nil {
			return nil, err
		}
		if !seen[a] {
			out = append(out, a)
			seen[a] = true
		}
	}
	return out, nil
}

func Listen(addr string) (net.Listener, error) {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, fmt.Errorf("监听地址 %q 格式不对: %w", addr, err)
	}
	if !localHost(host) {
		return nil, fmt.Errorf("安全限制：只允许监听本机回环地址，不能监听 %q", host)
	}
	return net.Listen("tcp", addr)
}

func ListenAuto(addr string) (net.Listener, error) {
	if ln, err := Listen(addr); err == nil {
		return ln, nil
	}
	return net.Listen("tcp", "127.0.0.1:0")
}
