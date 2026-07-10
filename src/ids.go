package argentdtl

import (
	"fmt"
	"strings"
)

type AccountID string
type PositionID string
type ReserveID string
type TrancheID string
type TxID string
type ActorID string
type Asset string

func (id AccountID) String() string {
	return string(id)
}

func (id PositionID) String() string {
	return string(id)
}

func (id ReserveID) String() string {
	return string(id)
}

func (id TrancheID) String() string {
	return string(id)
}

func (id TxID) String() string {
	return string(id)
}

func (id ActorID) String() string {
	return string(id)
}

func (asset Asset) String() string {
	return string(asset)
}

func cleanPart(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	value = strings.ReplaceAll(value, " ", "-")
	value = strings.ReplaceAll(value, "_", "-")
	value = strings.ReplaceAll(value, ":", "-")
	value = strings.ReplaceAll(value, "/", "-")
	for strings.Contains(value, "--") {
		value = strings.ReplaceAll(value, "--", "-")
	}
	return strings.Trim(value, "-")
}

func NewAccountID(owner string) AccountID {
	return AccountID("acct:" + cleanPart(owner))
}

func NewReserveID(account AccountID, asset Asset) ReserveID {
	return ReserveID(fmt.Sprintf("reserve:%s:%s", cleanPart(account.String()), cleanPart(asset.String())))
}

func NewTrancheID(account AccountID, asset Asset, nonce int64) TrancheID {
	return TrancheID(fmt.Sprintf("tranche:%s:%s:%04d", cleanPart(account.String()), cleanPart(asset.String()), nonce))
}

func NewPositionID(account AccountID, nonce int64) PositionID {
	return PositionID(fmt.Sprintf("pos:%s:%04d", cleanPart(account.String()), nonce))
}

func NewTxID(prefix string, nonce int64) TxID {
	return TxID(fmt.Sprintf("%s:%08d", cleanPart(prefix), nonce))
}

func MustAccountID(value string) AccountID {
	value = strings.TrimSpace(value)
	if value == "" {
		panic("empty account id")
	}
	if strings.HasPrefix(value, "acct:") {
		return AccountID(value)
	}
	return NewAccountID(value)
}

func ValidAsset(asset Asset) bool {
	switch asset {
	case Asset("USDC"), Asset("ETH"), Asset("WBTC"), Asset("SOL"), Asset("DTL"):
		return true
	default:
		return strings.HasPrefix(asset.String(), "TEST-")
	}
}

func CompareAccountID(a AccountID, b AccountID) int {
	if a == b {
		return 0
	}
	if a < b {
		return -1
	}
	return 1
}
