package argentdtl

import "sort"

type PriceQuote struct {
	Asset     Asset  `json:"asset"`
	Price     int64  `json:"price"`
	UpdatedAt int64  `json:"updated_at"`
	Source    string `json:"source"`
}

type PriceOracle struct {
	quotes map[Asset]PriceQuote
}

func NewPriceOracle() *PriceOracle {
	oracle := &PriceOracle{quotes: map[Asset]PriceQuote{}}
	oracle.Set(Asset("USDC"), 1, 0, "genesis")
	oracle.Set(Asset("DTL"), 1, 0, "genesis")
	oracle.Set(Asset("ETH"), 2_000, 0, "genesis")
	oracle.Set(Asset("WBTC"), 60_000, 0, "genesis")
	oracle.Set(Asset("SOL"), 150, 0, "genesis")
	return oracle
}

func (o *PriceOracle) Set(asset Asset, price int64, epoch int64, source string) error {
	if !ValidAsset(asset) {
		return fail(CodeInvalid, "oracle.set", "invalid asset %s", asset)
	}
	if price <= 0 {
		return fail(CodeInvalid, "oracle.set", "price must be positive")
	}
	if source == "" {
		source = "manual"
	}
	o.quotes[asset] = PriceQuote{Asset: asset, Price: price, UpdatedAt: epoch, Source: source}
	return nil
}

func (o *PriceOracle) Get(asset Asset) (PriceQuote, error) {
	quote, ok := o.quotes[asset]
	if !ok {
		return PriceQuote{}, fail(CodeNotFound, "oracle.get", "missing price for %s", asset)
	}
	return quote, nil
}

func (o *PriceOracle) Value(asset Asset, units int64) (int64, error) {
	quote, err := o.Get(asset)
	if err != nil {
		return 0, err
	}
	return units * quote.Price, nil
}

func (o *PriceOracle) UnitsForValue(asset Asset, value int64) (int64, error) {
	quote, err := o.Get(asset)
	if err != nil {
		return 0, err
	}
	if value <= 0 {
		return 0, nil
	}
	return MulDivUp(value, 1, quote.Price), nil
}

func (o *PriceOracle) Quotes() []PriceQuote {
	assets := make([]Asset, 0, len(o.quotes))
	for asset := range o.quotes {
		assets = append(assets, asset)
	}
	sort.Slice(assets, func(i int, j int) bool { return assets[i] < assets[j] })
	out := make([]PriceQuote, 0, len(assets))
	for _, asset := range assets {
		out = append(out, o.quotes[asset])
	}
	return out
}

func (o *PriceOracle) Clone() *PriceOracle {
	clone := &PriceOracle{quotes: map[Asset]PriceQuote{}}
	for asset, quote := range o.quotes {
		clone.quotes[asset] = quote
	}
	return clone
}
