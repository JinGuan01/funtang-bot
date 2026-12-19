package main

import (
	"math/big"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/ethereum/go-ethereum/common"
)

func TestTrustedRuntimePatchesAllImmutables(t *testing.T) {
	cfg := &Config{
		Arena:         Mainnet.Arena,
		Views:         Mainnet.Views,
		Token:         Mainnet.Token,
		Registry:      Mainnet.Registry,
		Vesting:       Mainnet.Vesting,
		GasToken:      Mainnet.GasToken,
		RewardLedger:  common.HexToAddress("0xff17aacc42ba090486e4dd015460f9e3554b1111"),
		BannerLedger:  common.HexToAddress("0xff19000000000000000000000000000000af1111"),
		SectLedger:    common.HexToAddress("0xff1a980000000000000000000000000000e91111"),
		LineageLedger: common.HexToAddress("0xff1f000000000000000000000000000000b71111"),
		StipendLedger: common.HexToAddress("0xff26000000000000000000000000000000441111"),
		Master:        common.HexToAddress("0x1111111111111111111111111111111111111111"),
		Shifu:         common.HexToAddress("0x2222222222222222222222222222222222222222"),
		Impl:          common.HexToAddress("0x3333333333333333333333333333333333333333"),
	}
	code := trustedRuntime(cfg)
	if len(code) == 0 {
		t.Fatal("expected non-empty runtime bytecode")
	}
	if err := verifySquadCode(code, cfg, cfg.Impl, cfg.Master); err != nil {
		t.Fatalf("verifySquadCode failed on valid runtime: %v", err)
	}
	// Mutating 1 byte must fail verification
	tampered := append([]byte(nil), code...)
	tampered[len(tampered)-1] ^= 0xff
	if err := verifySquadCode(tampered, cfg, cfg.Impl, cfg.Master); err == nil {
		t.Fatal("expected verifySquadCode to reject tampered bytecode")
	}
}

func TestFactionStrategies(t *testing.T) {
	balanced := ComputeSectAssignments(24, "balanced", 1)
	seen := map[uint8]bool{}
	for _, s := range balanced {
		if s > 23 {
			t.Fatalf("sect out of range: %d", s)
		}
		seen[s] = true
	}
	if len(seen) != 24 {
		t.Fatalf("expected balanced strategy to cover all 24 sects, got %d", len(seen))
	}

	wen := ComputeSectAssignments(15, "wen", 1)
	for _, s := range wen {
		if s > 11 {
			t.Fatalf("expected wen sect 0..11, got %d", s)
		}
	}

	wu := ComputeSectAssignments(15, "wu", 1)
	for _, s := range wu {
		if s < 12 || s > 23 {
			t.Fatalf("expected wu sect 12..23, got %d", s)
		}
	}

	fixed := ComputeSectAssignments(5, "fixed", 18)
	for _, s := range fixed {
		if s != 17 {
			t.Fatalf("expected fixed sect index 17 (sect #18), got %d", s)
		}
	}
}

func TestLedgerTrackingAndExtraRounds(t *testing.T) {
	tmp := filepath.Join(t.TempDir(), "test.ledger.json")
	ls := LoadLedger(tmp)

	master := common.HexToAddress("0x0000000000000000000000000000000000000001")
	sub := common.HexToAddress("0x0000000000000000000000000000000000000002")
	ft := func(n int64) *big.Int {
		return new(big.Int).Mul(big.NewInt(n), big.NewInt(1e18))
	}

	// Adding a wallet with 2030 FT and 0 games must NOT count as profit
	ls.ObserveSnapshot([]*Pulse{
		{Who: master, Wallet: ft(22), MatchesToday: 0, InRoster: true},
		{Who: sub, Wallet: ft(2030), MatchesToday: 0, InRoster: true, Mentor: master.Hex()},
	}, master)
	sum0 := ls.Summary()
	if sum0.TodayNetFT != "0.00" || sum0.TotalStakeCostFT != "0.00" {
		t.Fatalf("expected 0.00 profit when 0 games played, got net=%s cost=%s", sum0.TodayNetFT, sum0.TotalStakeCostFT)
	}

	// Playing 27 games total (12 base + 15 base+extra), with 1 win flag & 1 lose flag today:
	// Stake cost = 2 * 90 = 180 FT
	// Follower games = 25 * 0.9 = 22.5 FT; Captain cash = 13 + 3 = 16 FT -> MatchEarn = 38.5 FT
	// Self lineage = 27 * 0.36 = 9.72 FT; Disciple award = 15 * 0.12 = 1.80 FT
	// Banner on-chain = 10 FT -> TotalIncome = 60.02 FT -> Net = -119.98 FT
	ls.ObserveSnapshot([]*Pulse{
		{Who: master, Wallet: ft(1000), MatchesToday: 12, WinFlagsToday: 1, WinFlags: 2, ActiveBanners: 2, BannerClaimable: ft(10), InRoster: true},
		{Who: sub, Wallet: ft(500), MatchesToday: 15, LoseFlagsToday: 1, LoseFlags: 1, ActiveBanners: 3, Mentor: master.Hex(), InRoster: true},
	}, master)

	sum := ls.Summary()
	if sum.TodayBase != 24 || sum.TodayExtra != 3 {
		t.Fatalf("expected base=24 extra=3, got base=%d extra=%d", sum.TodayBase, sum.TodayExtra)
	}
	if sum.TotalStakeCostFT != "180.00" {
		t.Fatalf("expected stakeCost 180.00, got %s", sum.TotalStakeCostFT)
	}
	if sum.TodayNetFT != "-119.98" {
		t.Fatalf("expected todayNetFT -119.98, got %s", sum.TodayNetFT)
	}
}

func TestServerSecurityGuards(t *testing.T) {
	tmp := filepath.Join(t.TempDir(), "vault.json")
	ks := NewKeystore(tmp, 0)
	st := NewState()
	ch := NewChain(defaultRPCs, mainnetChainID)
	run := NewRunner(ch, ks, st)
	batch := NewBatch(run, st)
	srv, err := NewServer(ks, st, run, batch, ch)
	if err != nil {
		t.Fatal(err)
	}
	h := srv.Handler()

	// 1. Missing X-Token -> 401
	req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8920/api/state", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 401 {
		t.Fatalf("expected 401 without token, got %d", rec.Code)
	}

	// 2. Evil Host header -> 403
	req = httptest.NewRequest(http.MethodGet, "http://evil.com/api/state", nil)
	req.Host = "evil.com"
	req.Header.Set("X-Token", srv.Token())
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 403 {
		t.Fatalf("expected 403 for non-localhost Host, got %d", rec.Code)
	}

	// 3. Cross-origin request -> 403
	req = httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8920/api/lock", nil)
	req.Header.Set("X-Token", srv.Token())
	req.Header.Set("Origin", "http://evil.com")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 403 {
		t.Fatalf("expected 403 for cross-origin request, got %d", rec.Code)
	}

	// 4. Valid localhost request with X-Token -> 200 + strict CSP
	req = httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8920/api/state", nil)
	req.Header.Set("X-Token", srv.Token())
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("expected 200 for valid request, got %d", rec.Code)
	}
	if rec.Header().Get("Content-Security-Policy") == "" {
		t.Fatal("expected CSP header to be set")
	}
}
