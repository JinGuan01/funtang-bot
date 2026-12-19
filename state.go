package main

import (
	"context"
	"fmt"
	"maps"
	"sync"
	"time"

	"github.com/ethereum/go-ethereum/common"
)

const (
	mainnetChainID int64 = 6714
	baseDailyCap         = 12
	defaultBatchSize     = 6
)

// Verified official 《凌烟阁决》(Funtang / FT) contracts on Anubis Mainnet (6714)
var Mainnet = &Network{
	Label:    "Anubis 6714",
	Arena:    common.HexToAddress("0xFf39BF97Df2C382C967adB80356D516247441111"),
	Views:    common.HexToAddress("0xff32dBeA9D475a7Daec1C183b659d760Fb0F1111"),
	Token:    common.HexToAddress("0xFfF115A7a3c811108ec4e1a7D2272a5e862e1111"),
	Registry: common.HexToAddress("0xff1aa4615ce1bfde2ccdc3d32d65622db5f51111"),
	Vesting:  common.HexToAddress("0xFF16531051A0d5f0b708fd23734908D9c4f81111"),
	GasToken: common.HexToAddress("0x83fd06F0846d9D90B3016bF670Efe2E0B11cDe14"),
}

type Network struct {
	Label    string         `json:"label"`
	Arena    common.Address `json:"arena"`
	Views    common.Address `json:"views"`
	Token    common.Address `json:"token"`
	Registry common.Address `json:"registry"`
	Vesting  common.Address `json:"vesting"`
	GasToken common.Address `json:"gasToken"`
}

type Line struct {
	At   string `json:"at"`
	Kind string `json:"kind"`
	Text string `json:"text"`
}

type RewardSummary struct {
	Arena   string `json:"arena"`
	Banner  string `json:"banner"`
	Sect    string `json:"sect"`
	Lineage string `json:"lineage"`
	Stipend string `json:"stipend"`
	Vesting string `json:"vesting"`
	Total   string `json:"total"`
}

type View struct {
	SystemName      string              `json:"systemName"`
	DataDir         string              `json:"dataDir"`
	VaultPath       string              `json:"vaultPath"`
	DetailsUpdated  string              `json:"detailsUpdated,omitempty"`
	BalancesUpdated string              `json:"balancesUpdated,omitempty"`
	BalanceError    string              `json:"balanceError,omitempty"`
	Pending         *PendingTransaction `json:"pending,omitempty"`
	PendingError    string              `json:"pendingError,omitempty"`
	MnemonicSources []MnemonicSource    `json:"mnemonicSources"`
	ImportCommands  map[string]string   `json:"importCommands"`
	Settings        Settings            `json:"settings"`
	Locked          bool                `json:"locked"`
	LockIn          int                 `json:"lockIn"`
	HasVault        bool                `json:"hasVault"`

	MasterReady     bool            `json:"masterReady"`
	Delegations     map[string]bool `json:"delegations"`
	DelegationError string          `json:"delegationError,omitempty"`
	Busy            string          `json:"busy"`
	Contract        string          `json:"contract"`
	Net             string          `json:"net"`
	Block           uint64          `json:"block"`
	Seats           []VaultMeta     `json:"seats"`
	Master          string          `json:"master"`
	Config          *Config         `json:"config"`
	Overview        *Overview       `json:"overview"`
	Rewards         RewardSummary   `json:"rewards"`
	Rows            []*Pulse        `json:"rows"`
	Batch           Progress        `json:"batch"`
	Ledger          LedgerSummary   `json:"ledger"`
	LivePrice       LivePrice       `json:"livePrice"`
	Log             []Line          `json:"log"`
	GasPrice        string          `json:"gasPrice"`
	WindowResetIn   int64           `json:"windowResetIn"`
}

type State struct {
	idleReadCancel context.CancelFunc
	closing        bool
	mu             sync.RWMutex
	v              View
	logs           []Line
}

func NewState() *State {
	return &State{v: View{Locked: true, Net: Mainnet.Label}}
}

func (s *State) Snapshot() View {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := s.v
	out.Log = make([]Line, len(s.logs))
	copy(out.Log, s.logs)
	out.Seats = append([]VaultMeta(nil), s.v.Seats...)
	out.Rows = append([]*Pulse(nil), s.v.Rows...)
	out.Delegations = maps.Clone(s.v.Delegations)
	out.WindowResetIn = secondsUntilNextReset(time.Now())
	return out
}

func secondsUntilNextReset(now time.Time) int64 {
	utc := now.UTC()
	next := time.Date(utc.Year(), utc.Month(), utc.Day()+1, 0, 0, 0, 0, time.UTC)
	sec := int64(next.Sub(utc).Seconds())
	if sec < 0 {
		return 0
	}
	return sec
}

func (s *State) Set(fn func(v *View)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	fn(&s.v)
}

func (s *State) Logf(kind, format string, args ...any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	line := Line{At: time.Now().Format("15:04:05"), Kind: kind, Text: fmt.Sprintf(format, args...)}

	if len(s.logs) > 0 && s.logs[0].Text == line.Text {
		s.logs[0].At = line.At
		return
	}
	s.logs = append([]Line{line}, s.logs...)
	if len(s.logs) > 300 {
		s.logs = s.logs[:300]
	}
}

func (s *State) beginIdleRead(parent context.Context) (context.Context, func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closing || s.v.Busy != "" || s.idleReadCancel != nil {
		return nil, nil
	}
	ctx, cancel := context.WithTimeout(parent, 75*time.Second)
	s.idleReadCancel = cancel
	return ctx, func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		cancel()
		s.idleReadCancel = nil
	}
}

func (s *State) TryBusy(what string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closing || s.v.Busy != "" {
		return false
	}
	if s.idleReadCancel != nil {
		s.idleReadCancel()
	}
	s.v.Busy = what
	return true
}

func (s *State) Idle() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.v.Busy = ""
}

func (s *State) Busy() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.v.Busy
}

func (s *State) Close() {
	s.mu.Lock()
	s.closing = true
	if s.idleReadCancel != nil {
		s.idleReadCancel()
		s.idleReadCancel = nil
	}
	s.mu.Unlock()
}
