package argentdtl

import (
	"fmt"
	"math"
)

const (
	BasisPoints int64 = 10_000
	Unit        int64 = 1
)

type AssetAmount struct {
	Asset Asset `json:"asset"`
	Units int64 `json:"units"`
}

func NewAmount(asset Asset, units int64) AssetAmount {
	return AssetAmount{Asset: asset, Units: units}
}

func Zero(asset Asset) AssetAmount {
	return AssetAmount{Asset: asset}
}

func (a AssetAmount) String() string {
	return fmt.Sprintf("%d %s", a.Units, a.Asset)
}

func (a AssetAmount) IsZero() bool {
	return a.Units == 0
}

func (a AssetAmount) Positive() bool {
	return a.Units > 0
}

func (a AssetAmount) Negative() bool {
	return a.Units < 0
}

func (a AssetAmount) SameAsset(b AssetAmount) bool {
	return a.Asset == b.Asset
}

func (a AssetAmount) Add(b AssetAmount) (AssetAmount, error) {
	if a.Asset != b.Asset {
		return a, fail(CodeInvalid, "amount.add", "asset mismatch %s != %s", a.Asset, b.Asset)
	}
	return AssetAmount{Asset: a.Asset, Units: a.Units + b.Units}, nil
}

func (a AssetAmount) Sub(b AssetAmount) (AssetAmount, error) {
	if a.Asset != b.Asset {
		return a, fail(CodeInvalid, "amount.sub", "asset mismatch %s != %s", a.Asset, b.Asset)
	}
	return AssetAmount{Asset: a.Asset, Units: a.Units - b.Units}, nil
}

func (a AssetAmount) MulBps(bps int64) AssetAmount {
	return AssetAmount{Asset: a.Asset, Units: MulDivUp(a.Units, bps, BasisPoints)}
}

func (a AssetAmount) LessThan(b AssetAmount) bool {
	if a.Asset != b.Asset {
		return false
	}
	return a.Units < b.Units
}

func (a AssetAmount) GreaterThan(b AssetAmount) bool {
	if a.Asset != b.Asset {
		return false
	}
	return a.Units > b.Units
}

func (a AssetAmount) Equal(b AssetAmount) bool {
	return a.Asset == b.Asset && a.Units == b.Units
}

func (a AssetAmount) Validate(op string) error {
	if !ValidAsset(a.Asset) {
		return fail(CodeInvalid, op, "unsupported asset %s", a.Asset)
	}
	if a.Units < 0 {
		return fail(CodeInvalid, op, "amount must be non-negative")
	}
	return nil
}

func MulDivDown(value int64, numerator int64, denominator int64) int64 {
	if denominator == 0 {
		panic("division by zero")
	}
	if value == 0 || numerator == 0 {
		return 0
	}
	return (value * numerator) / denominator
}

func MulDivUp(value int64, numerator int64, denominator int64) int64 {
	if denominator == 0 {
		panic("division by zero")
	}
	if value == 0 || numerator == 0 {
		return 0
	}
	product := value * numerator
	if product > 0 {
		return (product + denominator - 1) / denominator
	}
	return product / denominator
}

func MinInt64(a int64, b int64) int64 {
	if a < b {
		return a
	}
	return b
}

func MaxInt64(a int64, b int64) int64 {
	if a > b {
		return a
	}
	return b
}

func ClampInt64(value int64, min int64, max int64) int64 {
	if value < min {
		return min
	}
	if value > max {
		return max
	}
	return value
}

func AbsInt64(value int64) int64 {
	if value == math.MinInt64 {
		return math.MaxInt64
	}
	if value < 0 {
		return -value
	}
	return value
}

func RatioBps(numerator int64, denominator int64) int64 {
	if denominator <= 0 {
		if numerator > 0 {
			return math.MaxInt32
		}
		return 0
	}
	return MulDivDown(numerator, BasisPoints, denominator)
}

func FeeFor(amount int64, bps int64) int64 {
	if bps <= 0 {
		return 0
	}
	return MulDivUp(amount, bps, BasisPoints)
}

func SumAmounts(asset Asset, amounts ...AssetAmount) (AssetAmount, error) {
	total := Zero(asset)
	for _, amount := range amounts {
		if amount.Asset != asset {
			return total, fail(CodeInvalid, "amount.sum", "asset mismatch %s != %s", amount.Asset, asset)
		}
		total.Units += amount.Units
	}
	return total, nil
}
