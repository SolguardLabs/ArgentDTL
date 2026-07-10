package argentdtl

import "fmt"

type ErrorCode string

const (
	CodeUnknown       ErrorCode = "unknown"
	CodeInvalid       ErrorCode = "invalid"
	CodeNotFound      ErrorCode = "not_found"
	CodeConflict      ErrorCode = "conflict"
	CodeLimit         ErrorCode = "limit"
	CodeCollateral    ErrorCode = "collateral"
	CodeDebt          ErrorCode = "debt"
	CodeBalance       ErrorCode = "balance"
	CodeState         ErrorCode = "state"
	CodePaused        ErrorCode = "paused"
	CodeLiquidation   ErrorCode = "liquidation"
	CodeRedemption    ErrorCode = "redemption"
	CodeAuthorization ErrorCode = "authorization"
)

type ProtocolError struct {
	Code      ErrorCode `json:"code"`
	Op        string    `json:"op"`
	Message   string    `json:"message"`
	Retryable bool      `json:"retryable"`
}

func (e *ProtocolError) Error() string {
	if e == nil {
		return "<nil>"
	}
	if e.Op == "" {
		return fmt.Sprintf("%s: %s", e.Code, e.Message)
	}
	return fmt.Sprintf("%s: %s: %s", e.Code, e.Op, e.Message)
}

func fail(code ErrorCode, op string, format string, args ...any) error {
	return &ProtocolError{
		Code:    code,
		Op:      op,
		Message: fmt.Sprintf(format, args...),
	}
}

func retryable(code ErrorCode, op string, format string, args ...any) error {
	return &ProtocolError{
		Code:      code,
		Op:        op,
		Message:   fmt.Sprintf(format, args...),
		Retryable: true,
	}
}

func IsCode(err error, code ErrorCode) bool {
	if err == nil {
		return false
	}
	typed, ok := err.(*ProtocolError)
	return ok && typed.Code == code
}

func ErrorPayload(err error) map[string]any {
	if err == nil {
		return nil
	}
	if typed, ok := err.(*ProtocolError); ok {
		return map[string]any{
			"code":      string(typed.Code),
			"op":        typed.Op,
			"message":   typed.Message,
			"retryable": typed.Retryable,
		}
	}
	return map[string]any{
		"code":      string(CodeUnknown),
		"op":        "",
		"message":   err.Error(),
		"retryable": false,
	}
}

func requirePositive(op string, label string, value int64) error {
	if value <= 0 {
		return fail(CodeInvalid, op, "%s must be positive", label)
	}
	return nil
}

func requireNonNegative(op string, label string, value int64) error {
	if value < 0 {
		return fail(CodeInvalid, op, "%s must be non-negative", label)
	}
	return nil
}

func requireString(op string, label string, value string) error {
	if value == "" {
		return fail(CodeInvalid, op, "%s is required", label)
	}
	return nil
}
