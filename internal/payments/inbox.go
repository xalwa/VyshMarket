package payments

import (
	"context"
	"encoding/json"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"vyshmarket/internal/broker"
)

func (s Service) Receive(ctx context.Context, data []byte) error {
	var req broker.Request
	if json.Unmarshal(data, &req) != nil || req.EventID == uuid.Nil || req.OrderID == uuid.Nil || req.UserID <= 0 || req.Amount <= 0 {
		return broker.Invalid
	}
	_, err := s.DB.Exec(ctx, `INSERT INTO inbox(event_id,order_id,user_id,amount)
 VALUES($1,$2,$3,$4) ON CONFLICT(event_id) DO NOTHING`, req.EventID, req.OrderID, req.UserID, req.Amount)
	return err
}

func (s Service) Process(ctx context.Context) error {
	return pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		var req broker.Request
		err := tx.QueryRow(ctx, `SELECT event_id,order_id,user_id,amount FROM inbox
 WHERE processed_at IS NULL ORDER BY received_at LIMIT 1 FOR UPDATE SKIP LOCKED`).Scan(&req.EventID, &req.OrderID, &req.UserID, &req.Amount)
		if err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `INSERT INTO payments(order_id,user_id,amount) VALUES($1,$2,$3)
 ON CONFLICT(order_id) DO NOTHING`, req.OrderID, req.UserID, req.Amount)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 1 {
			if err := charge(ctx, tx, req); err != nil {
				return err
			}
		}
		_, err = tx.Exec(ctx, "UPDATE inbox SET processed_at=now() WHERE event_id=$1", req.EventID)
		return err
	})
}

func charge(ctx context.Context, tx pgx.Tx, req broker.Request) error {
	tag, err := tx.Exec(ctx, `UPDATE accounts SET balance=balance-$2
 WHERE user_id=$1 AND balance >= $2`, req.UserID, req.Amount)
	if err != nil {
		return err
	}
	ok := tag.RowsAffected() == 1
	result := broker.Result{EventID: uuid.New(), OrderID: req.OrderID, Success: &ok}
	if !ok {
		var exists bool
		if err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM accounts WHERE user_id=$1)", req.UserID).Scan(&exists); err != nil {
			return err
		}
		result.Reason = "NO_ACCOUNT"
		if exists {
			result.Reason = "INSUFFICIENT_FUNDS"
		}
	}
	_, err = tx.Exec(ctx, "UPDATE payments SET success=$2,reason=NULLIF($3,'') WHERE order_id=$1", req.OrderID, ok, result.Reason)
	if err != nil {
		return err
	}
	return broker.Enqueue(ctx, tx, result.EventID, req.OrderID, result)
}
