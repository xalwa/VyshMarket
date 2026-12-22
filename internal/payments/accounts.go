package payments

import (
	"errors"
	"net/http"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"vyshmarket/internal/api"
)

type Service struct{ DB *pgxpool.Pool }

func (s Service) Routes() *http.ServeMux {
	m := http.NewServeMux()
	m.HandleFunc("POST /accounts", api.User(s.create))
	m.HandleFunc("POST /accounts/top-up", api.User(s.topUp))
	m.HandleFunc("GET /accounts/balance", api.User(s.balance))
	return m
}

func (s Service) create(w http.ResponseWriter, r *http.Request, user int64) error {
	tag, err := s.DB.Exec(r.Context(), "INSERT INTO accounts(user_id) VALUES($1) ON CONFLICT DO NOTHING", user)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		api.Error(w, 409, "Счёт уже существует")
		return nil
	}
	api.JSON(w, 201, map[string]int64{"user_id": user, "balance": 0})
	return nil
}

func (s Service) topUp(w http.ResponseWriter, r *http.Request, user int64) error {
	var body struct {
		Amount int64 `json:"amount"`
	}
	if !api.Decode(w, r, &body) {
		return nil
	}
	if body.Amount <= 0 {
		api.Error(w, 400, "Сумма должна быть положительной")
		return nil
	}
	row := s.DB.QueryRow(r.Context(), "UPDATE accounts SET balance=balance+$2 WHERE user_id=$1 RETURNING balance", user, body.Amount)
	return showBalance(w, user, row)
}

func (s Service) balance(w http.ResponseWriter, r *http.Request, user int64) error {
	return showBalance(w, user, s.DB.QueryRow(r.Context(), "SELECT balance FROM accounts WHERE user_id=$1", user))
}

func showBalance(w http.ResponseWriter, user int64, row pgx.Row) error {
	var balance int64
	err := row.Scan(&balance)
	var dbErr *pgconn.PgError
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		api.Error(w, 404, "Счёт не найден")
	case errors.As(err, &dbErr) && dbErr.Code == "22003":
		api.Error(w, 400, "Превышен максимальный баланс")
	case err != nil:
		return err
	default:
		api.JSON(w, 200, map[string]int64{"user_id": user, "balance": balance})
	}
	return nil
}
