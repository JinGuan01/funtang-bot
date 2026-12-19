package main

import (
	"bytes"
	"context"
	"fmt"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/ethereum/go-ethereum/crypto"
)

func trustedRuntime(cfg *Config) []byte {
	code := hexutil.MustDecode(squadRuntime)
	values := map[string][]byte{
		"ARENA":               cfg.Arena.Bytes(),
		"VIEWS":               cfg.Views.Bytes(),
		"TOKEN":               cfg.Token.Bytes(),
		"REGISTRY":            cfg.Registry.Bytes(),
		"VESTING":             cfg.Vesting.Bytes(),
		"GAS_TOKEN":           cfg.GasToken.Bytes(),
		"REWARD_LEDGER":       cfg.RewardLedger.Bytes(),
		"BANNER_LEDGER":       cfg.BannerLedger.Bytes(),
		"SECT_LEDGER":         cfg.SectLedger.Bytes(),
		"LINEAGE_LEDGER":      cfg.LineageLedger.Bytes(),
		"STIPEND_LEDGER":      cfg.StipendLedger.Bytes(),
		"MASTER":              cfg.Master.Bytes(),
		"SHIFU":               cfg.Shifu.Bytes(),
		"IMPL":                cfg.Impl.Bytes(),
		"DELEGATION_CODEHASH": crypto.Keccak256(delegationCode(cfg.Impl)),
	}
	for name, offsets := range squadImmutables {
		value, ok := values[name]
		if !ok {
			panic("unknown FuntangSquad immutable: " + name)
		}
		for _, offset := range offsets {
			copy(code[offset:offset+32], common.LeftPadBytes(value, 32))
		}
	}
	return code
}

func verifySquadConfig(cfg *Config, addr, master common.Address) error {
	if cfg.Impl != addr ||
		cfg.Master != master ||
		cfg.Arena != Mainnet.Arena ||
		cfg.Views != Mainnet.Views ||
		cfg.Token != Mainnet.Token ||
		cfg.Registry != Mainnet.Registry ||
		cfg.Vesting != Mainnet.Vesting ||
		cfg.GasToken != Mainnet.GasToken ||
		cfg.Shifu == (common.Address{}) ||
		cfg.RewardLedger == (common.Address{}) ||
		cfg.BannerLedger == (common.Address{}) ||
		cfg.SectLedger == (common.Address{}) ||
		cfg.LineageLedger == (common.Address{}) ||
		cfg.StipendLedger == (common.Address{}) {
		return fmt.Errorf("合约配置与当前主号、凌烟阁决官方合约或委托目标不一致，拒绝使用")
	}
	return nil
}

func verifySquadCode(code []byte, cfg *Config, addr, master common.Address) error {
	if err := verifySquadConfig(cfg, addr, master); err != nil {
		return err
	}
	if !bytes.Equal(code, trustedRuntime(cfg)) {
		return fmt.Errorf("合约代码不属于本版本可信 FuntangSquad，禁止委托。请部署新版后重新委托")
	}
	return nil
}

func (r *Runner) verifyAttached(ctx context.Context) error {
	cfg := r.Config()
	master := r.ks.Master()
	if cfg == nil || master == nil {
		return fmt.Errorf("请先连接合约并解锁")
	}
	code, err := r.chain.CodeAt(ctx, cfg.Impl)
	if err != nil {
		return err
	}
	return verifySquadCode(code, cfg, cfg.Impl, master.Address)
}
