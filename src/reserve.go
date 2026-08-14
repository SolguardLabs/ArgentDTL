package argentdtl

import "sort"

type TrancheStatus string

const (
	TrancheOpen      TrancheStatus = "open"
	TrancheLocked    TrancheStatus = "locked"
	TrancheFrozen    TrancheStatus = "frozen"
	TrancheDraining  TrancheStatus = "draining"
	TrancheExhausted TrancheStatus = "exhausted"
)

type CollateralTranche struct {
	ID             TrancheID     `json:"id"`
	AccountID      AccountID     `json:"account_id"`
	Asset          Asset         `json:"asset"`
	Deposited      int64         `json:"deposited"`
	Free           int64         `json:"free"`
	Locked         int64         `json:"locked"`
	Released       int64         `json:"released"`
	Withdrawn      int64         `json:"withdrawn"`
	Status         TrancheStatus `json:"status"`
	CreatedAt      int64         `json:"created_at"`
	UpdatedAt      int64         `json:"updated_at"`
	Label          string        `json:"label"`
	ReleaseWindow  int64         `json:"release_window"`
	ReleaseCounter int64         `json:"release_counter"`
}

func NewCollateralTranche(accountID AccountID, asset Asset, units int64, nonce int64, epoch int64, label string) CollateralTranche {
	return CollateralTranche{
		ID:        NewTrancheID(accountID, asset, nonce),
		AccountID: accountID,
		Asset:     asset,
		Deposited: units,
		Free:      units,
		Status:    TrancheOpen,
		CreatedAt: epoch,
		UpdatedAt: epoch,
		Label:     label,
	}
}

func (t *CollateralTranche) Touch(epoch int64) {
	t.UpdatedAt = epoch
}

func (t *CollateralTranche) AvailableFree() int64 {
	if t.Status == TrancheFrozen {
		return 0
	}
	return MaxInt64(0, t.Free)
}

func (t *CollateralTranche) AvailableLocked() int64 {
	if t.Status == TrancheFrozen {
		return 0
	}
	return MaxInt64(0, t.Locked)
}

func (t *CollateralTranche) Total() int64 {
	return t.Free + t.Locked
}

func (t *CollateralTranche) Lock(units int64, epoch int64) (int64, error) {
	if units <= 0 {
		return 0, nil
	}
	if t.Status == TrancheFrozen {
		return 0, fail(CodeState, "tranche.lock", "tranche %s is frozen", t.ID)
	}
	locked := MinInt64(t.Free, units)
	t.Free -= locked
	t.Locked += locked
	if t.Locked > 0 {
		t.Status = TrancheLocked
	}
	t.Touch(epoch)
	return locked, nil
}

func (t *CollateralTranche) Release(units int64, epoch int64) (int64, error) {
	if units <= 0 {
		return 0, nil
	}
	if t.Status == TrancheFrozen {
		return 0, fail(CodeState, "tranche.release", "tranche %s is frozen", t.ID)
	}
	released := MinInt64(t.Locked, units)
	t.Locked -= released
	t.Free += released
	t.Released += released
	t.ReleaseCounter++
	if t.Locked == 0 {
		if t.Free == 0 {
			t.Status = TrancheExhausted
		} else {
			t.Status = TrancheOpen
		}
	}
	t.Touch(epoch)
	return released, nil
}

func (t *CollateralTranche) Withdraw(units int64, epoch int64) (int64, error) {
	if units <= 0 {
		return 0, nil
	}
	if t.Status == TrancheFrozen {
		return 0, fail(CodeState, "tranche.withdraw", "tranche %s is frozen", t.ID)
	}
	withdrawn := MinInt64(t.Free, units)
	t.Free -= withdrawn
	t.Withdrawn += withdrawn
	if t.Free == 0 && t.Locked == 0 {
		t.Status = TrancheExhausted
	}
	t.Touch(epoch)
	return withdrawn, nil
}

func (t *CollateralTranche) Validate() error {
	if t.ID == "" {
		return fail(CodeInvalid, "tranche.validate", "id required")
	}
	if t.AccountID == "" {
		return fail(CodeInvalid, "tranche.validate", "account id required")
	}
	if !ValidAsset(t.Asset) {
		return fail(CodeInvalid, "tranche.validate", "invalid asset %s", t.Asset)
	}
	if t.Deposited < 0 || t.Free < 0 || t.Locked < 0 || t.Released < 0 || t.Withdrawn < 0 {
		return fail(CodeInvalid, "tranche.validate", "negative tranche value")
	}
	if t.Free+t.Locked+t.Withdrawn != t.Deposited {
		return fail(CodeConflict, "tranche.validate", "tranche accounting mismatch")
	}
	return nil
}

type CollateralReserve struct {
	ID        ReserveID            `json:"id"`
	AccountID AccountID            `json:"account_id"`
	Asset     Asset                `json:"asset"`
	Tranches  []CollateralTranche  `json:"tranches"`
	Labels    map[TrancheID]string `json:"labels,omitempty"`
	CreatedAt int64                `json:"created_at"`
	UpdatedAt int64                `json:"updated_at"`
	Next      int64                `json:"next"`
}

func NewCollateralReserve(accountID AccountID, asset Asset, epoch int64) *CollateralReserve {
	return &CollateralReserve{
		ID:        NewReserveID(accountID, asset),
		AccountID: accountID,
		Asset:     asset,
		Tranches:  []CollateralTranche{},
		Labels:    map[TrancheID]string{},
		CreatedAt: epoch,
		UpdatedAt: epoch,
		Next:      1,
	}
}

func (r *CollateralReserve) Touch(epoch int64) {
	r.UpdatedAt = epoch
}

func (r *CollateralReserve) AddDeposit(units int64, epoch int64, label string) (TrancheID, error) {
	if err := requirePositive("reserve.deposit", "units", units); err != nil {
		return "", err
	}
	tranche := NewCollateralTranche(r.AccountID, r.Asset, units, r.Next, epoch, label)
	r.Next++
	r.Tranches = append(r.Tranches, tranche)
	if label != "" {
		r.Labels[tranche.ID] = label
	}
	r.Touch(epoch)
	return tranche.ID, nil
}

func (r *CollateralReserve) FreeUnits() int64 {
	var total int64
	for _, tranche := range r.Tranches {
		total += tranche.Free
	}
	return total
}

func (r *CollateralReserve) LockedUnits() int64 {
	var total int64
	for _, tranche := range r.Tranches {
		total += tranche.Locked
	}
	return total
}

func (r *CollateralReserve) DepositedUnits() int64 {
	var total int64
	for _, tranche := range r.Tranches {
		total += tranche.Deposited
	}
	return total
}

func (r *CollateralReserve) WithdrawnUnits() int64 {
	var total int64
	for _, tranche := range r.Tranches {
		total += tranche.Withdrawn
	}
	return total
}

func (r *CollateralReserve) Lock(units int64, epoch int64) (int64, error) {
	if units <= 0 {
		return 0, nil
	}
	var locked int64
	for i := range r.Tranches {
		if locked >= units {
			break
		}
		part, err := r.Tranches[i].Lock(units-locked, epoch)
		if err != nil {
			return locked, err
		}
		locked += part
	}
	r.Touch(epoch)
	if locked != units {
		return locked, fail(CodeCollateral, "reserve.lock", "insufficient reserve free collateral")
	}
	return locked, nil
}

func (r *CollateralReserve) Release(units int64, epoch int64) (int64, error) {
	if units <= 0 {
		return 0, nil
	}
	var released int64
	for i := range r.Tranches {
		if released >= units {
			break
		}
		part, err := r.Tranches[i].Release(units-released, epoch)
		if err != nil {
			return released, err
		}
		released += part
	}
	r.Touch(epoch)
	if released != units {
		return released, fail(CodeCollateral, "reserve.release", "insufficient locked collateral")
	}
	return released, nil
}

func (r *CollateralReserve) Withdraw(units int64, epoch int64) (int64, error) {
	if units <= 0 {
		return 0, nil
	}
	var withdrawn int64
	for i := range r.Tranches {
		if withdrawn >= units {
			break
		}
		part, err := r.Tranches[i].Withdraw(units-withdrawn, epoch)
		if err != nil {
			return withdrawn, err
		}
		withdrawn += part
	}
	r.Touch(epoch)
	if withdrawn != units {
		return withdrawn, fail(CodeCollateral, "reserve.withdraw", "insufficient free collateral")
	}
	return withdrawn, nil
}

func (r *CollateralReserve) FreezeTranche(id TrancheID, epoch int64) error {
	for i := range r.Tranches {
		if r.Tranches[i].ID == id {
			r.Tranches[i].Status = TrancheFrozen
			r.Tranches[i].Touch(epoch)
			r.Touch(epoch)
			return nil
		}
	}
	return fail(CodeNotFound, "reserve.freeze", "tranche %s not found", id)
}

func (r *CollateralReserve) Validate() error {
	if r.ID == "" || r.AccountID == "" {
		return fail(CodeInvalid, "reserve.validate", "ids are required")
	}
	for i := range r.Tranches {
		if err := r.Tranches[i].Validate(); err != nil {
			return err
		}
	}
	return nil
}

type ReserveStore struct {
	reserves map[ReserveID]*CollateralReserve
	byOwner  map[AccountID][]ReserveID
}

func NewReserveStore() *ReserveStore {
	return &ReserveStore{
		reserves: map[ReserveID]*CollateralReserve{},
		byOwner:  map[AccountID][]ReserveID{},
	}
}

func (s *ReserveStore) Ensure(accountID AccountID, asset Asset, epoch int64) *CollateralReserve {
	id := NewReserveID(accountID, asset)
	if reserve, ok := s.reserves[id]; ok {
		return reserve
	}
	reserve := NewCollateralReserve(accountID, asset, epoch)
	s.reserves[id] = reserve
	s.byOwner[accountID] = append(s.byOwner[accountID], id)
	sort.Slice(s.byOwner[accountID], func(i int, j int) bool { return s.byOwner[accountID][i] < s.byOwner[accountID][j] })
	return reserve
}

func (s *ReserveStore) Get(accountID AccountID, asset Asset) (*CollateralReserve, error) {
	id := NewReserveID(accountID, asset)
	reserve, ok := s.reserves[id]
	if !ok {
		return nil, fail(CodeNotFound, "reserves.get", "reserve %s not found", id)
	}
	return reserve, nil
}

func (s *ReserveStore) Deposit(account *Account, asset Asset, units int64, epoch int64, label string) (TrancheID, error) {
	if account == nil {
		return "", fail(CodeInvalid, "reserves.deposit", "account is nil")
	}
	if asset != Asset("USDC") {
		return "", fail(CodeInvalid, "reserves.deposit", "only USDC collateral is accepted by this protocol configuration")
	}
	if err := account.DepositCollateral(units, epoch); err != nil {
		return "", err
	}
	reserve := s.Ensure(account.ID, asset, epoch)
	return reserve.AddDeposit(units, epoch, label)
}

func (s *ReserveStore) LockForMint(account *Account, asset Asset, units int64, epoch int64) (int64, error) {
	if account == nil {
		return 0, fail(CodeInvalid, "reserves.lock", "account is nil")
	}
	if err := account.RequireActive("reserves.lock"); err != nil {
		return 0, err
	}
	if units <= 0 {
		return 0, fail(CodeInvalid, "reserves.lock", "units must be positive")
	}
	reserve, err := s.Get(account.ID, asset)
	if err != nil {
		return 0, err
	}
	if reserve.FreeUnits() < units || account.CollateralFree < units {
		return 0, fail(CodeCollateral, "reserves.lock", "insufficient free collateral")
	}
	locked, err := reserve.Lock(units, epoch)
	if err != nil {
		return locked, err
	}
	if err := account.LockCollateral(locked, epoch); err != nil {
		return locked, err
	}
	return locked, nil
}

func (s *ReserveStore) ReleaseForBurn(account *Account, asset Asset, units int64, policy RiskPolicy, epoch int64) (int64, error) {
	if account == nil {
		return 0, fail(CodeInvalid, "reserves.release", "account is nil")
	}
	if err := policy.CheckReleaseRequest(units); err != nil {
		return 0, err
	}
	reserve, err := s.Get(account.ID, asset)
	if err != nil {
		return 0, err
	}
	if reserve.LockedUnits() < units || account.CollateralLocked < units {
		return 0, fail(CodeCollateral, "reserves.release", "insufficient locked collateral")
	}
	released := int64(0)
	for i := range reserve.Tranches {
		if released >= units {
			break
		}
		part, err := reserve.Tranches[i].Release(units-released, epoch)
		if err != nil {
			return released, err
		}
		if part == 0 {
			continue
		}
		if err := account.ReleaseCollateral(part, epoch); err != nil {
			return released, err
		}
		released += part
	}
	reserve.Touch(epoch)
	if released != units {
		return released, fail(CodeCollateral, "reserves.release", "partial release: %d of %d", released, units)
	}
	if account.Debt > 0 && !policy.IsHealthy(account.CollateralLocked, account.Debt) {
		return released, fail(CodeCollateral, "reserves.release", "release would violate account health")
	}
	return released, nil
}

func (s *ReserveStore) WithdrawFree(account *Account, asset Asset, units int64, epoch int64) (int64, error) {
	if account == nil {
		return 0, fail(CodeInvalid, "reserves.withdraw", "account is nil")
	}
	reserve, err := s.Get(account.ID, asset)
	if err != nil {
		return 0, err
	}
	if reserve.FreeUnits() < units || account.CollateralFree < units {
		return 0, fail(CodeCollateral, "reserves.withdraw", "insufficient free collateral")
	}
	withdrawn, err := reserve.Withdraw(units, epoch)
	if err != nil {
		return withdrawn, err
	}
	if err := account.WithdrawCollateral(withdrawn, epoch); err != nil {
		return withdrawn, err
	}
	return withdrawn, nil
}

func (s *ReserveStore) ReleaseAll(account *Account, asset Asset, epoch int64) (int64, error) {
	reserve, err := s.Get(account.ID, asset)
	if err != nil {
		return 0, err
	}
	units := reserve.LockedUnits()
	if units == 0 {
		return 0, nil
	}
	released, err := reserve.Release(units, epoch)
	if err != nil {
		return released, err
	}
	if err := account.ReleaseCollateral(released, epoch); err != nil {
		return released, err
	}
	return released, nil
}

func (s *ReserveStore) TotalLocked() int64 {
	var total int64
	for _, reserve := range s.reserves {
		total += reserve.LockedUnits()
	}
	return total
}

func (s *ReserveStore) TotalFree() int64 {
	var total int64
	for _, reserve := range s.reserves {
		total += reserve.FreeUnits()
	}
	return total
}

func (s *ReserveStore) List() []*CollateralReserve {
	ids := make([]ReserveID, 0, len(s.reserves))
	for id := range s.reserves {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i int, j int) bool { return ids[i] < ids[j] })
	out := make([]*CollateralReserve, 0, len(ids))
	for _, id := range ids {
		out = append(out, s.reserves[id])
	}
	return out
}

func (s *ReserveStore) ByAccount(accountID AccountID) []*CollateralReserve {
	ids := append([]ReserveID{}, s.byOwner[accountID]...)
	sort.Slice(ids, func(i int, j int) bool { return ids[i] < ids[j] })
	out := make([]*CollateralReserve, 0, len(ids))
	for _, id := range ids {
		if reserve, ok := s.reserves[id]; ok {
			out = append(out, reserve)
		}
	}
	return out
}

func (s *ReserveStore) Validate(accounts *AccountStore) error {
	for _, reserve := range s.List() {
		if err := reserve.Validate(); err != nil {
			return err
		}
		account, err := accounts.Get(reserve.AccountID)
		if err != nil {
			return err
		}
		if reserve.Asset == Asset("USDC") {
			if reserve.FreeUnits() > account.CollateralFree {
				return fail(CodeConflict, "reserves.validate", "reserve free exceeds account free")
			}
			if reserve.LockedUnits() > account.CollateralLocked {
				return fail(CodeConflict, "reserves.validate", "reserve locked exceeds account locked")
			}
		}
	}
	return nil
}

func (s *ReserveStore) Snapshots() []ReserveSnapshot {
	out := []ReserveSnapshot{}
	for _, reserve := range s.List() {
		tranches := make([]CollateralTranche, len(reserve.Tranches))
		copy(tranches, reserve.Tranches)
		out = append(out, ReserveSnapshot{
			ID:           reserve.ID,
			AccountID:    reserve.AccountID,
			Asset:        reserve.Asset,
			Free:         reserve.FreeUnits(),
			Locked:       reserve.LockedUnits(),
			Deposited:    reserve.DepositedUnits(),
			Withdrawn:    reserve.WithdrawnUnits(),
			TrancheCount: len(reserve.Tranches),
			CreatedAt:    reserve.CreatedAt,
			UpdatedAt:    reserve.UpdatedAt,
			Tranches:     tranches,
		})
	}
	return out
}

type ReserveSnapshot struct {
	ID           ReserveID           `json:"id"`
	AccountID    AccountID           `json:"account_id"`
	Asset        Asset               `json:"asset"`
	Free         int64               `json:"free"`
	Locked       int64               `json:"locked"`
	Deposited    int64               `json:"deposited"`
	Withdrawn    int64               `json:"withdrawn"`
	TrancheCount int                 `json:"tranche_count"`
	CreatedAt    int64               `json:"created_at"`
	UpdatedAt    int64               `json:"updated_at"`
	Tranches     []CollateralTranche `json:"tranches"`
}
