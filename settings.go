package main

import (
	"encoding/json"
	"fmt"
	"os"
	"sync"

	"github.com/ethereum/go-ethereum/common"
)

type Settings struct {
	ChainID            int64    `json:"chainId"`
	Arena              string   `json:"arena"`
	Master             string   `json:"master"`
	Contract           string   `json:"contract"`
	MasterPlays        bool     `json:"masterPlays"`
	Rounds             int      `json:"rounds"`             // 10, 12, or 0 (= 满体力)
	BatchSize          int      `json:"batchSize"`          // default 6
	DynamicExtraRounds bool     `json:"dynamicExtraRounds"` // 动态加局：打满12局后自动利用帅旗额外体力补局
	ExtraRoundsLimit   int      `json:"extraRoundsLimit"`   // 0 = 不限（打满体力），否则最多额外加局数
	FactionStrategy    string   `json:"factionStrategy"`    // balanced | wen | wu | random | fixed
	FixedSect          int      `json:"fixedSect"`          // 1..24 (used when FactionStrategy == "fixed")
	QueueFactionFilter string   `json:"queueFactionFilter"` // all | wen | wu | alternate
	AutoSweepAfterRun  bool     `json:"autoSweepAfterRun"`  // 跑完自动归集 FT
	InitialFT          float64  `json:"initialFT"`          // 初始投入 FT 数量
	TokenPrice         float64  `json:"tokenPrice"`         // FT 单价 (U)
	Theme              string   `json:"theme"`              // light | dark
	All                bool     `json:"all"`
	Selected           []string `json:"selected"`
}

type SettingsStore struct {
	mu    sync.Mutex
	path  string
	value Settings
}

func defaultSettings(chainID int64) Settings {
	return Settings{
		ChainID:            chainID,
		Arena:              Mainnet.Arena.Hex(),
		MasterPlays:        true,
		Rounds:             12,
		BatchSize:          defaultBatchSize,
		DynamicExtraRounds: true,
		ExtraRoundsLimit:   0,
		FactionStrategy:    "balanced",
		FixedSect:          1,
		QueueFactionFilter: "all",
		AutoSweepAfterRun:  false,
		Theme:              "light",
		All:                true,
	}
}

func LoadSettings(path string, chainID int64) (*SettingsStore, error) {
	s := &SettingsStore{path: path, value: defaultSettings(chainID)}
	b, err := readPrivateFile(path)
	if os.IsNotExist(err) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	var v Settings
	if err := json.Unmarshal(b, &v); err != nil {
		return nil, fmt.Errorf("设置文件损坏：%w", err)
	}
	if v.ChainID != chainID || v.Arena != Mainnet.Arena.Hex() {
		return s, nil
	}
	if v.BatchSize <= 0 {
		v.BatchSize = defaultBatchSize
	}
	if v.FactionStrategy == "" {
		v.FactionStrategy = "balanced"
	}
	if v.FixedSect < 1 || v.FixedSect > 24 {
		v.FixedSect = 1
	}
	if v.QueueFactionFilter == "" {
		v.QueueFactionFilter = "all"
	}
	if v.Theme == "" {
		v.Theme = "light"
	}
	if err := validateSettings(v); err != nil {
		return nil, err
	}
	s.value = v
	return s, nil
}

func validateSettings(v Settings) error {
	if v.Rounds < 0 || v.Rounds > 60 {
		return fmt.Errorf("每号局数要在 0（满体力）到 60 之间")
	}
	if v.BatchSize < 1 || v.BatchSize > 24 {
		return fmt.Errorf("每批账号数要在 1 到 24 之间")
	}
	if v.ExtraRoundsLimit < 0 || v.ExtraRoundsLimit > 48 {
		return fmt.Errorf("动态加局上限要在 0 到 48 之间")
	}
	if v.InitialFT < 0 || v.TokenPrice < 0 {
		return fmt.Errorf("初始币量与币价不能为负数")
	}
	switch v.FactionStrategy {
	case "balanced", "wen", "wu", "random", "fixed":
	default:
		return fmt.Errorf("文/武阵营策略无效")
	}
	if v.FixedSect < 1 || v.FixedSect > 24 {
		return fmt.Errorf("指定宗门编号要在 1 到 24 之间")
	}
	switch v.QueueFactionFilter {
	case "all", "wen", "wu", "alternate":
	default:
		return fmt.Errorf("参赛队列阵营筛选无效")
	}
	switch v.Theme {
	case "light", "dark":
	default:
		return fmt.Errorf("主题模式无效")
	}
	for _, a := range append(append([]string{}, v.Selected...), v.Contract, v.Master) {
		if a != "" && (!common.IsHexAddress(a) || common.HexToAddress(a) == (common.Address{})) {
			return fmt.Errorf("设置里有无效地址")
		}
	}
	return nil
}

func (s *SettingsStore) Get() Settings {
	s.mu.Lock()
	defer s.mu.Unlock()
	v := s.value
	v.Selected = append([]string{}, v.Selected...)
	return v
}

func (s *SettingsStore) Update(fn func(*Settings)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	v := s.value
	v.Selected = append([]string{}, v.Selected...)
	fn(&v)
	if err := validateSettings(v); err != nil {
		return err
	}
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	if err := atomicPrivateWrite(s.path, b); err != nil {
		return err
	}
	s.value = v
	return nil
}
