package tesseractpro

import (
	"fmt"
	"math"
	"math/big"
	"strconv"
	"strings"
)

// Order sizing as the Trading panel does it. Orders must be on the market's
// grid (Market.LotSize and its tick); the API refuses off-grid values and
// never rounds them, so these helpers round before an order is placed.

// lotEpsilon lets steps that a float division lands just below (0.3 / 0.1 =
// 2.9999…) still count.
const lotEpsilon = 1e-9

func positive(name string, v float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 {
		return fmt.Errorf("tesseractpro: %s must be a positive number, got %v", name, v)
	}
	return nil
}

// decimals returns the number of decimals of a step such as 0.001 or 1e-8.
func decimals(step float64) int {
	mantissa, exp, _ := strings.Cut(strconv.FormatFloat(step, 'e', -1, 64), "e")
	e, _ := strconv.Atoi(exp)
	places := 0
	if _, f, ok := strings.Cut(mantissa, "."); ok {
		places = len(f)
	}
	return max(0, places-e)
}

// QuantityFromAmount is the quantity an amount of quote currency buys at
// price, rounded down to the market's lot size: floor(amount / price /
// lotSize) × lotSize. It is 0 when the amount buys less than one lot;
// compare the result with the market's MinQuantity before placing.
//
//	q, err := tesseractpro.QuantityFromAmount(1000, 101873.5, 0.00001) // 0.00981
func QuantityFromAmount(amount, price, lotSize float64) (float64, error) {
	for _, a := range []struct {
		name string
		v    float64
	}{{"amount", amount}, {"price", price}, {"lot size", lotSize}} {
		if err := positive(a.name, a.v); err != nil {
			return 0, err
		}
	}
	lots := math.Floor(amount/price/lotSize + lotEpsilon)
	return strconv.ParseFloat(strconv.FormatFloat(lots*lotSize, 'f', decimals(lotSize), 64), 64)
}

// RoundToTick rounds price to the nearest tick of market: its TickSize, or
// 10^-Precision when it has none. A price halfway between two ticks rounds
// up. The arithmetic is done on the decimal digits, so a value such as
// 98817.295 rounds as written, not as its binary approximation.
//
//	price, err := tesseractpro.RoundToTick(6843.37, market) // 6843.25 on a tick of 0.25
func RoundToTick(price float64, market *Market) (float64, error) {
	if err := positive("price", price); err != nil {
		return 0, err
	}
	if market.Precision < 0 {
		return 0, fmt.Errorf("tesseractpro: precision must be a whole number of decimals, got %d", market.Precision)
	}
	tick := math.Pow10(-market.Precision)
	if market.TickSize != nil {
		tick = *market.TickSize
	}
	if err := positive("tick size", tick); err != nil {
		return 0, err
	}
	step := decimal(tick)
	ticks := new(big.Rat).Quo(decimal(price), step)
	ticks.Add(ticks, big.NewRat(1, 2))
	whole := new(big.Int).Quo(ticks.Num(), ticks.Denom())
	rounded, _ := new(big.Rat).Mul(new(big.Rat).SetInt(whole), step).Float64()
	return rounded, nil
}

// decimal is the number v is written as: 0.1, not its binary approximation.
func decimal(v float64) *big.Rat {
	r, _ := new(big.Rat).SetString(strconv.FormatFloat(v, 'g', -1, 64))
	return r
}

// RequiredMargin is the margin an order reserves from the available
// balance: quantity × price / leverage.
func RequiredMargin(quantity, price, leverage float64) (float64, error) {
	if err := positive("quantity", quantity); err != nil {
		return 0, err
	}
	if err := positive("price", price); err != nil {
		return 0, err
	}
	if err := positive("leverage", leverage); err != nil {
		return 0, err
	}
	return quantity * price / leverage, nil
}

// EstimatedLiquidationPrice is the estimated liquidation price of a new
// position, where its effective margin falls to half its initial margin: a
// long at entry × (1 − 0.5 / leverage), a short at entry × (1 + 0.5 /
// leverage). An open position reports its own in Position.LiquidationPrice.
func EstimatedLiquidationPrice(side PositionSide, entryPrice, leverage float64) (float64, error) {
	if err := positive("entry price", entryPrice); err != nil {
		return 0, err
	}
	if err := positive("leverage", leverage); err != nil {
		return 0, err
	}
	if side == Long {
		return entryPrice * (1 - 0.5/leverage), nil
	}
	return entryPrice * (1 + 0.5/leverage), nil
}
