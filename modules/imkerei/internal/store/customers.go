package store

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

// CustomerKeepYears is how long a customer stays after the last sale to
// it, or after it was created without one (E9).
const CustomerKeepYears = 3

// Customer is a customer of a keeper (Customer of Stockkarte).
type Customer struct {
	ID         string
	Name       string
	Street     *string
	PostalCode *string
	City       *string
	Country    *string
	Email      *string
	Phone      *string
	Notes      *string
	CreatedAt  time.Time
	UpdatedAt  time.Time
	LastSaleAt *time.Time
}

// DeleteAfter is when the customer goes automatically.
func (c Customer) DeleteAfter() time.Time {
	from := c.CreatedAt
	if c.LastSaleAt != nil {
		from = *c.LastSaleAt
	}
	return from.AddDate(CustomerKeepYears, 0, 0)
}

const customerColumns = `id, name, street, postal_code, city, country, email, phone, notes, created_at, updated_at, last_sale_at`

func queryCustomers(ctx context.Context, q querier, query string, args ...any) ([]Customer, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("store: customers: %w", err)
	}
	defer rows.Close()
	list := []Customer{}
	for rows.Next() {
		var c Customer
		var street, postal, city, country, email, phone, notes, last sql.NullString
		var created, updated string
		if err := rows.Scan(&c.ID, &c.Name, &street, &postal, &city, &country, &email, &phone, &notes, &created, &updated, &last); err != nil {
			return nil, fmt.Errorf("store: customers: %w", err)
		}
		c.Street, c.PostalCode, c.City, c.Country = optString(street), optString(postal), optString(city), optString(country)
		c.Email, c.Phone, c.Notes = optString(email), optString(phone), optString(notes)
		if c.CreatedAt, err = parseTime(created); err != nil {
			return nil, err
		}
		if c.UpdatedAt, err = parseTime(updated); err != nil {
			return nil, err
		}
		if c.LastSaleAt, err = optParseTime(last); err != nil {
			return nil, err
		}
		list = append(list, c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: customers: %w", err)
	}
	return list, nil
}

func ownCustomer(ctx context.Context, q querier, actor Actor, id string) (Customer, error) {
	list, err := queryCustomers(ctx, q, `SELECT `+customerColumns+` FROM customers WHERE id = ? AND owner_sub = ?`, id, actor.Sub)
	if err != nil {
		return Customer{}, err
	}
	if len(list) == 0 {
		return Customer{}, ErrNotFound
	}
	return list[0], nil
}

// Customers returns the customers of actor by name.
func (s *Store) Customers(ctx context.Context, actor Actor) ([]Customer, error) {
	return queryCustomers(ctx, s.db, `SELECT `+customerColumns+` FROM customers WHERE owner_sub = ? ORDER BY name, id`, actor.Sub)
}

// Customer returns customer id of actor, or ErrNotFound.
func (s *Store) Customer(ctx context.Context, actor Actor, id string) (Customer, error) {
	return ownCustomer(ctx, s.db, actor, id)
}

// CreateCustomer stores c for actor; the caller checks the fields.
func (s *Store) CreateCustomer(ctx context.Context, actor Actor, c Customer) (Customer, error) {
	c.ID = s.newID()
	now := FormatTime(s.now())
	_, err := s.db.ExecContext(ctx, `INSERT INTO customers (id, owner_sub, name, street, postal_code, city, country, email, phone, notes,
		created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		c.ID, actor.Sub, c.Name, c.Street, c.PostalCode, c.City, c.Country, c.Email, c.Phone, c.Notes, now, now)
	if err != nil {
		return Customer{}, fmt.Errorf("store: create customer: %w", err)
	}
	return ownCustomer(ctx, s.db, actor, c.ID)
}

// UpdateCustomer loads customer id of actor, lets change edit its fields
// and stores them. Copies in sales stay as they are.
func (s *Store) UpdateCustomer(ctx context.Context, actor Actor, id string, change func(*Customer) error) (Customer, error) {
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		c, err := ownCustomer(ctx, tx, actor, id)
		if err != nil {
			return err
		}
		if err := change(&c); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `UPDATE customers SET name = ?, street = ?, postal_code = ?, city = ?, country = ?, email = ?, phone = ?,
			notes = ?, updated_at = ? WHERE id = ?`,
			c.Name, c.Street, c.PostalCode, c.City, c.Country, c.Email, c.Phone, c.Notes, FormatTime(s.now()), id)
		if err != nil {
			return fmt.Errorf("store: update customer: %w", err)
		}
		return nil
	})
	if err != nil {
		return Customer{}, err
	}
	return ownCustomer(ctx, s.db, actor, id)
}

// CustomerDeletion tells what stays of a deleted customer: the number of
// sales that keep the copy of its name and address, and until when the
// last of them is retained (nil without one).
type CustomerDeletion struct {
	SalesWithBuyerCopy int
	RetainedUntil      *string
}

// DeleteCustomer deletes customer id of actor and its links to sales;
// the copies in the sales stay until their retain_until.
func (s *Store) DeleteCustomer(ctx context.Context, actor Actor, id string) (CustomerDeletion, error) {
	var out CustomerDeletion
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		if _, err := ownCustomer(ctx, tx, actor, id); err != nil {
			return err
		}
		var until sql.NullString
		if err := tx.QueryRowContext(ctx, `SELECT count(*), max(s.retain_until) FROM sale_customers sc JOIN sales s ON s.id = sc.sale_id
			WHERE sc.customer_id = ?`, id).Scan(&out.SalesWithBuyerCopy, &until); err != nil {
			return fmt.Errorf("store: delete customer: %w", err)
		}
		out.RetainedUntil = optString(until)
		if _, err := tx.ExecContext(ctx, `DELETE FROM customers WHERE id = ?`, id); err != nil {
			return fmt.Errorf("store: delete customer: %w", err)
		}
		return nil
	})
	return out, err
}

// CustomerExport returns customer id of actor and the sales linked to it,
// oldest first, with their copies of the buyer.
func (s *Store) CustomerExport(ctx context.Context, actor Actor, id string) (Customer, []Sale, error) {
	c, err := ownCustomer(ctx, s.db, actor, id)
	if err != nil {
		return Customer{}, nil, err
	}
	sales, err := querySales(ctx, s.db, `SELECT `+saleColumns+salesFrom+`WHERE s.owner_sub = ? AND sc.customer_id = ?
		ORDER BY s.date, s.receipt_year, s.receipt_seq`, actor.Sub, id)
	if err != nil {
		return Customer{}, nil, err
	}
	return c, sales, nil
}
