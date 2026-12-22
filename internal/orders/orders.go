package orders

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"vyshmarket/internal/api"
	"vyshmarket/internal/broker"
)

type Service struct{ DB *pgxpool.Pool }

type Order struct {
	ID          uuid.UUID `json:"id"`
	UserID      int64     `json:"user_id"`
	Amount      int64     `json:"amount"`
	Description string    `json:"description"`
	Status      string    `json:"status"`
	Reason      *string   `json:"reason,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
}

func (s Service) Routes() *http.ServeMux {
	m := http.NewServeMux()
	m.HandleFunc("POST /orders", api.User(s.create))
	m.HandleFunc("GET /orders", api.User(s.list))
	m.HandleFunc("GET /orders/{id}", api.User(s.get))
	return m
}

func (s Service) create(w http.ResponseWriter, r *http.Request, user int64) error {
	var body struct {
		Amount      int64  `json:"amount"`
		Description string `json:"description"`
	}
	if !api.Decode(w, r, &body) {
		return nil
	}
	if body.Amount <= 0 || strings.TrimSpace(body.Description) == "" || strings.ContainsRune(body.Description, 0) {
		api.Error(w, 400, "Укажите положительную сумму в копейках и описание")
		return nil
	}
	ctx := r.Context()
	order := Order{ID: uuid.New(), UserID: user, Amount: body.Amount, Description: body.Description}
	err := pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `INSERT INTO orders(id,user_id,amount,description)
 VALUES($1,$2,$3,$4) RETURNING status,created_at`, order.ID, user, order.Amount, order.Description).Scan(&order.Status, &order.CreatedAt)
		if err != nil {
			return err
		}
		event := broker.Request{EventID: uuid.New(), OrderID: order.ID, UserID: user, Amount: order.Amount}
		return broker.Enqueue(ctx, tx, event.EventID, order.ID, event)
	})
	if err != nil {
		return err
	}
	api.JSON(w, 201, order)
	return nil
}

const selectOrder = "SELECT id,user_id,amount,description,status,reason,created_at FROM orders WHERE user_id=$1"

func (s Service) list(w http.ResponseWriter, r *http.Request, user int64) error {
	rows, err := s.DB.Query(r.Context(), selectOrder+" ORDER BY created_at DESC,id", user)
	if err != nil {
		return err
	}
	orders, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Order])
	if err != nil {
		return err
	}
	if orders == nil {
		orders = []Order{}
	}
	api.JSON(w, 200, orders)
	return nil
}

func (s Service) get(w http.ResponseWriter, r *http.Request, user int64) error {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		api.Error(w, 400, "Некорректный ID заказа")
		return nil
	}
	rows, err := s.DB.Query(r.Context(), selectOrder+" AND id=$2", user, id)
	if err != nil {
		return err
	}
	order, err := pgx.CollectOneRow(rows, pgx.RowToStructByPos[Order])
	if errors.Is(err, pgx.ErrNoRows) {
		api.Error(w, 404, "Заказ не найден")
		return nil
	}
	if err != nil {
		return err
	}
	api.JSON(w, 200, order)
	return nil
}

func (s Service) Apply(ctx context.Context, data []byte) error {
	var result broker.Result
	if json.Unmarshal(data, &result) != nil || result.OrderID == uuid.Nil || result.EventID == uuid.Nil || result.Success == nil {
		return broker.Invalid
	}
	status := "CANCELLED"
	if *result.Success {
		status = "FINISHED"
	}
	_, err := s.DB.Exec(ctx, `UPDATE orders SET status=$2,reason=NULLIF($3,'')
 WHERE id=$1 AND status='NEW'`, result.OrderID, status, result.Reason)
	return err
}
