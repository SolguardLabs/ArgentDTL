package argentdtl

type EventKind string

const (
	EventAccountOpened       EventKind = "account_opened"
	EventCollateralDeposited EventKind = "collateral_deposited"
	EventCollateralLocked    EventKind = "collateral_locked"
	EventCollateralReleased  EventKind = "collateral_released"
	EventCollateralWithdrawn EventKind = "collateral_withdrawn"
	EventCreditMinted        EventKind = "credit_minted"
	EventCreditBurned        EventKind = "credit_burned"
	EventBurnRejected        EventKind = "burn_rejected"
	EventLiquidationStarted  EventKind = "liquidation_started"
	EventLiquidationSettled  EventKind = "liquidation_settled"
	EventRedeemed            EventKind = "redeemed"
	EventReserveFunded       EventKind = "reserve_funded"
	EventLimitRejected       EventKind = "limit_rejected"
	EventOracleUpdated       EventKind = "oracle_updated"
	EventInvariantChecked    EventKind = "invariant_checked"
)

type Event struct {
	ID      TxID              `json:"id"`
	Kind    EventKind         `json:"kind"`
	Epoch   int64             `json:"epoch"`
	Subject string            `json:"subject"`
	Fields  map[string]any    `json:"fields,omitempty"`
	Related []string          `json:"related,omitempty"`
	Labels  map[string]string `json:"labels,omitempty"`
}

func NewEvent(id TxID, kind EventKind, epoch int64, subject string) Event {
	return Event{
		ID:      id,
		Kind:    kind,
		Epoch:   epoch,
		Subject: subject,
		Fields:  map[string]any{},
		Labels:  map[string]string{},
	}
}

func (e Event) With(key string, value any) Event {
	if e.Fields == nil {
		e.Fields = map[string]any{}
	}
	e.Fields[key] = value
	return e
}

func (e Event) WithLabel(key string, value string) Event {
	if e.Labels == nil {
		e.Labels = map[string]string{}
	}
	e.Labels[key] = value
	return e
}

func (e Event) WithRelated(values ...string) Event {
	e.Related = append(e.Related, values...)
	return e
}

type EventLog struct {
	events []Event
	next   int64
}

func NewEventLog() *EventLog {
	return &EventLog{events: []Event{}, next: 1}
}

func (l *EventLog) NextID(kind EventKind) TxID {
	id := NewTxID(string(kind), l.next)
	l.next++
	return id
}

func (l *EventLog) Record(kind EventKind, epoch int64, subject string) Event {
	event := NewEvent(l.NextID(kind), kind, epoch, subject)
	l.events = append(l.events, event)
	return event
}

func (l *EventLog) Append(event Event) Event {
	if event.ID == "" {
		event.ID = l.NextID(event.Kind)
	}
	l.events = append(l.events, event)
	return event
}

func (l *EventLog) All() []Event {
	out := make([]Event, len(l.events))
	copy(out, l.events)
	return out
}

func (l *EventLog) ByKind(kind EventKind) []Event {
	out := []Event{}
	for _, event := range l.events {
		if event.Kind == kind {
			out = append(out, event)
		}
	}
	return out
}

func (l *EventLog) BySubject(subject string) []Event {
	out := []Event{}
	for _, event := range l.events {
		if event.Subject == subject {
			out = append(out, event)
			continue
		}
		for _, related := range event.Related {
			if related == subject {
				out = append(out, event)
				break
			}
		}
	}
	return out
}

func (l *EventLog) Count(kind EventKind) int {
	count := 0
	for _, event := range l.events {
		if event.Kind == kind {
			count++
		}
	}
	return count
}

func (l *EventLog) Last() (Event, bool) {
	if len(l.events) == 0 {
		return Event{}, false
	}
	return l.events[len(l.events)-1], true
}
