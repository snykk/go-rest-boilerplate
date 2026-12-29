// Package postgres stores the order module's orders, and the events that announce them, in the PostgreSQL tables
// created by the order migrations.
package postgres

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/snykk/go-rest-boilerplate/internal/modules/order/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/order/usecase"
	"github.com/snykk/go-rest-boilerplate/internal/platform/database"
	"github.com/snykk/go-rest-boilerplate/internal/platform/errstack"
)

// OrderRepo stores orders in the orders table, with their lines in order_lines and what happened to them in
// order_history. IDs are UUIDs, and times are read back in UTC.
type OrderRepo struct {
	db database.Querier
}

var _ usecase.OrderRepository = (*OrderRepo)(nil)

// NewOrderRepo returns an OrderRepo that runs its queries on querier.
func NewOrderRepo(querier database.Querier) *OrderRepo {
	return &OrderRepo{db: querier}
}

// queryOrders returns the orders query selects, with their lines and history, in query's order.
func queryOrders(
	ctx context.Context, querier database.Querier, operation, query string, args ...any,
) ([]domain.Order, error) {
	rows, err := querier.Query(ctx, query, args...)
	if err != nil {
		return nil, errstack.Wrap(err, operation)
	}
	found, err := pgx.CollectRows(rows, pgx.RowToStructByName[orderRow])
	if err != nil {
		return nil, errstack.Wrap(err, operation)
	}
	if len(found) == 0 {
		return nil, nil
	}

	orderIDs := make([]string, len(found))
	for i, row := range found {
		orderIDs[i] = row.ID
	}
	lines, err := queryLines(ctx, querier, orderIDs)
	if err != nil {
		return nil, err
	}
	history, err := queryHistory(ctx, querier, orderIDs)
	if err != nil {
		return nil, err
	}

	orders := make([]domain.Order, len(found))
	for i, row := range found {
		orders[i] = *row.toDomain(lines[row.ID], history[row.ID])
	}
	return orders, nil
}

// queryOrder returns the one order query selects, or domain.ErrOrderNotFound.
func queryOrder(
	ctx context.Context, querier database.Querier, operation, query string, args ...any,
) (*domain.Order, error) {
	orders, err := queryOrders(ctx, querier, operation, query, args...)
	if err != nil {
		return nil, err
	}
	if len(orders) == 0 {
		return nil, domain.ErrOrderNotFound
	}
	return &orders[0], nil
}

// queryLines returns the lines of the orders by order, each order's in their order.
func queryLines(ctx context.Context, querier database.Querier, orderIDs []string) (map[string][]domain.Line, error) {
	rows, err := querier.Query(ctx,
		`SELECT order_id, product_id, name, quantity, unit_price FROM order_lines
		  WHERE order_id = ANY($1::uuid[]) ORDER BY order_id, position`, orderIDs)
	if err != nil {
		return nil, errstack.Wrap(err, "select order lines")
	}
	found, err := pgx.CollectRows(rows, pgx.RowToStructByName[lineRow])
	if err != nil {
		return nil, errstack.Wrap(err, "select order lines")
	}

	lines := make(map[string][]domain.Line, len(orderIDs))
	for _, row := range found {
		lines[row.OrderID] = append(lines[row.OrderID], row.toDomain())
	}
	return lines, nil
}

// queryHistory returns the history of the orders by order, each order's oldest first.
func queryHistory(
	ctx context.Context, querier database.Querier, orderIDs []string,
) (map[string][]domain.HistoryEntry, error) {
	rows, err := querier.Query(ctx,
		`SELECT order_id, state, note, at FROM order_history
		  WHERE order_id = ANY($1::uuid[]) ORDER BY order_id, position`, orderIDs)
	if err != nil {
		return nil, errstack.Wrap(err, "select order history")
	}
	found, err := pgx.CollectRows(rows, pgx.RowToStructByName[historyRow])
	if err != nil {
		return nil, errstack.Wrap(err, "select order history")
	}

	history := make(map[string][]domain.HistoryEntry, len(orderIDs))
	for _, row := range found {
		history[row.OrderID] = append(history[row.OrderID], row.toDomain())
	}
	return history, nil
}

// insertHistory appends to the order's stored history the entries of history from position on.
func insertHistory(
	ctx context.Context, transaction pgx.Tx, orderID string, history []domain.HistoryEntry, position int,
) error {
	for ; position < len(history); position++ {
		entry := history[position]
		_, err := transaction.Exec(ctx,
			`INSERT INTO order_history (order_id, position, state, note, at) VALUES ($1, $2, $3, $4, $5)`,
			orderID, position, entry.State, entry.Note, entry.At)
		if err != nil {
			return errstack.Wrap(err, "insert order history")
		}
	}
	return nil
}
