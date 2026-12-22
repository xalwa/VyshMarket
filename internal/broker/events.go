package broker

import (
	"context"
	"encoding/json"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const Requests = "payment.requests"
const Results = "payment.results"

type Request struct {
	EventID uuid.UUID `json:"event_id"`
	OrderID uuid.UUID `json:"order_id"`
	UserID  int64     `json:"user_id"`
	Amount  int64     `json:"amount"`
}

type Result struct {
	EventID uuid.UUID `json:"event_id"`
	OrderID uuid.UUID `json:"order_id"`
	Success *bool     `json:"success"`
	Reason  string    `json:"reason,omitempty"`
}

func Enqueue(ctx context.Context, tx pgx.Tx, eventID, orderID uuid.UUID, event any) error {
	data, err := json.Marshal(event)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, "INSERT INTO outbox(event_id,order_id,payload) VALUES($1,$2,$3)", eventID, orderID, data)
	return err
}
