package main

import (
	"context"
	"encoding/json"
	"math/big"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/common"
)

var (
	mainPairAddr = common.HexToAddress("0xa6234b0cbf351d0a92c3a24305e018d4311d266f")
	pairABI, _   = abi.JSON(strings.NewReader(`[
		{"inputs":[],"name":"getReserves","outputs":[{"name":"r0","type":"uint112"},{"name":"r1","type":"uint112"},{"name":"ts","type":"uint32"}],"stateMutability":"view","type":"function"},
		{"inputs":[],"name":"token0","outputs":[{"type":"address"}],"stateMutability":"view","type":"function"},
		{"inputs":[],"name":"mainPoolSeeded","outputs":[{"type":"bool"}],"stateMutability":"view","type":"function"}
	]`))
)

type LivePrice struct {
	Seeded   bool    `json:"seeded"`
	PriceInF float64 `json:"priceInF"` // FT price denominated in fLGNS from main LP pool
	PriceUSD float64 `json:"priceUSD"` // FT price in USD (live when listed, else manual fallback)
	Source   string  `json:"source"`   // 待开市 | DexScreener | 链上主池 | 手动设定
}

func fetchLiveFTPrice(ctx context.Context, chain *Chain, manualUSD float64) LivePrice {
	lp := LivePrice{Source: "待开市"}

	// 1. Check on-chain FT/fLGNS main pool (0xa6234b0cbf351d0a92c3a24305e018d4311d266f)
	if chain != nil {
		if d, err := pairABI.Pack("mainPoolSeeded"); err == nil {
			if out, err := chain.Call(ctx, Mainnet.Token, d); err == nil {
				if vals, err := pairABI.Unpack("mainPoolSeeded", out); err == nil && len(vals) == 1 {
					if seeded, ok := vals[0].(bool); ok {
						lp.Seeded = seeded
					}
				}
			}
		}
		if d, err := pairABI.Pack("getReserves"); err == nil {
			if out, err := chain.Call(ctx, mainPairAddr, d); err == nil {
				if vals, err := pairABI.Unpack("getReserves", out); err == nil && len(vals) >= 2 {
					r0, _ := vals[0].(*big.Int) // FT (token0)
					r1, _ := vals[1].(*big.Int) // fLGNS (token1)
					if r0 != nil && r1 != nil && r0.Sign() > 0 && r1.Sign() > 0 {
						f0 := weiToFloat(r0)
						f1 := weiToFloat(r1)
						if f0 > 0 {
							lp.PriceInF = f1 / f0
							lp.Seeded = true
							lp.Source = "链上主池"
						}
					}
				}
			}
		}
	}

	// 2. If seeded (or try DexScreener briefly with 2.5s timeout), check USD price
	if lp.Seeded {
		if usd := fetchDexScreenerUSD(ctx, Mainnet.Token.Hex()); usd > 0 {
			lp.PriceUSD = usd
			lp.Source = "DexScreener"
			return lp
		}
	}

	// 3. Fallback to manual price if user configured one
	if lp.PriceUSD <= 0 && manualUSD > 0 {
		lp.PriceUSD = manualUSD
		if !lp.Seeded {
			lp.Source = "手动设定（待开市）"
		} else {
			lp.Source = "手动设定"
		}
	}
	return lp
}

func fetchDexScreenerUSD(ctx context.Context, tokenAddr string) float64 {
	tctx, cancel := context.WithTimeout(ctx, 2500*time.Millisecond)
	defer cancel()
	req, err := http.NewRequestWithContext(tctx, http.MethodGet, "https://api.dexscreener.com/latest/dex/tokens/"+tokenAddr, nil)
	if err != nil {
		return 0
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return 0
	}
	var payload struct {
		Pairs []struct {
			PriceUsd string `json:"priceUsd"`
		} `json:"pairs"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return 0
	}
	for _, p := range payload.Pairs {
		if v, err := strconv.ParseFloat(p.PriceUsd, 64); err == nil && v > 0 {
			return v
		}
	}
	return 0
}
