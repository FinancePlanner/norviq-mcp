package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
)

type BudgetSnapshot struct {
	ID           string             `json:"id"`
	MonthStart   string             `json:"monthStart"`
	NetSalary    float64            `json:"netSalary"`
	TargetShares map[string]float64 `json:"targetShares"`
}

type BudgetSnapshotRequest struct {
	MonthStart   string             `json:"monthStart"`
	NetSalary    float64            `json:"netSalary"`
	TargetShares map[string]float64 `json:"targetShares"`
}

type BudgetItem struct {
	ID string `json:"id"`
	BudgetItemRequest
}

// BudgetItemRequest is a whole item. The backend replaces an item with what it
// receives and clears every field that is missing, so a change starts from the
// item as it is.
type BudgetItemRequest struct {
	SnapshotID                 string   `json:"snapshotId"`
	Title                      string   `json:"title"`
	PlannedAmount              float64  `json:"plannedAmount"`
	Pillar                     string   `json:"pillar"`
	SplitMode                  string   `json:"splitMode"`
	UserSharePercent           float64  `json:"userSharePercent"`
	CategoryID                 *string  `json:"categoryId,omitempty"`
	TargetType                 string   `json:"targetType,omitempty"`
	IncomePercentage           *float64 `json:"incomePercentage,omitempty"`
	ThresholdOverride          *float64 `json:"thresholdOverride,omitempty"`
	AllocationKind             string   `json:"allocationKind,omitempty"`
	ReallocationEligible       bool     `json:"reallocationEligible"`
	DestinationFinancialGoalID *string  `json:"destinationFinancialGoalId,omitempty"`
	DestinationPortfolioListID *string  `json:"destinationPortfolioListId,omitempty"`
}

// Target types of a budget item. The backend works the amount of a percentage
// item out from the month's income and ignores the amount it is sent.
const (
	BudgetTargetFixed            = "fixed"
	BudgetTargetPercentageIncome = "percentageIncome"
)

type RecurringExpense struct {
	ID               string  `json:"id"`
	Title            string  `json:"title"`
	Amount           float64 `json:"amount"`
	Pillar           string  `json:"pillar"`
	CategoryID       *string `json:"categoryId,omitempty"`
	Frequency        string  `json:"frequency"`
	SplitMode        string  `json:"splitMode"`
	UserSharePercent float64 `json:"userSharePercent"`
}

type RecurringExpenseRequest struct {
	Title            string  `json:"title"`
	Amount           float64 `json:"amount"`
	Pillar           string  `json:"pillar"`
	CategoryID       *string `json:"categoryId,omitempty"`
	Frequency        string  `json:"frequency"`
	SplitMode        string  `json:"splitMode"`
	UserSharePercent float64 `json:"userSharePercent"`
}

func (c *Client) GetDcaCapacity(ctx context.Context) (json.RawMessage, error) {
	var out json.RawMessage
	if err := c.do(ctx, http.MethodGet, "/v1/budget/dca-capacity", nil, nil, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (c *Client) ListBudgetSnapshots(ctx context.Context, year, month int) ([]BudgetSnapshot, error) {
	query := url.Values{}
	if year > 0 {
		query.Set("year", strconv.Itoa(year))
	}
	if month > 0 {
		query.Set("month", strconv.Itoa(month))
	}
	out := []BudgetSnapshot{}
	if err := c.do(ctx, http.MethodGet, "/v1/budget/snapshots", query, nil, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (c *Client) CreateBudgetSnapshot(ctx context.Context, request BudgetSnapshotRequest, key string) (*BudgetSnapshot, error) {
	var out BudgetSnapshot
	if err := c.doWithIdempotency(ctx, http.MethodPost, "/v1/budget/snapshots", request, &out, key); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) UpdateBudgetSnapshot(ctx context.Context, id string, request BudgetSnapshotRequest) (*BudgetSnapshot, error) {
	var out BudgetSnapshot
	if err := c.do(ctx, http.MethodPatch, "/v1/budget/snapshots/"+url.PathEscape(id), nil, request, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) DeleteBudgetSnapshot(ctx context.Context, id string) error {
	return c.do(ctx, http.MethodDelete, "/v1/budget/snapshots/"+url.PathEscape(id), nil, nil, nil)
}

func (c *Client) ListBudgetItems(ctx context.Context) ([]BudgetItem, error) {
	out := []BudgetItem{}
	if err := c.do(ctx, http.MethodGet, "/v1/budget/items", nil, nil, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (c *Client) CreateBudgetItem(ctx context.Context, request BudgetItemRequest, key string) (*BudgetItem, error) {
	var out BudgetItem
	if err := c.doWithIdempotency(ctx, http.MethodPost, "/v1/budget/items", request, &out, key); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) UpdateBudgetItem(ctx context.Context, id string, request BudgetItemRequest) (*BudgetItem, error) {
	var out BudgetItem
	if err := c.do(ctx, http.MethodPatch, "/v1/budget/items/"+url.PathEscape(id), nil, request, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) DeleteBudgetItem(ctx context.Context, id string) error {
	return c.do(ctx, http.MethodDelete, "/v1/budget/items/"+url.PathEscape(id), nil, nil, nil)
}

func (c *Client) ListRecurringExpenses(ctx context.Context) ([]RecurringExpense, error) {
	out := []RecurringExpense{}
	if err := c.do(ctx, http.MethodGet, "/v1/expenses/recurring", nil, nil, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (c *Client) CreateRecurringExpense(ctx context.Context, request RecurringExpenseRequest, key string) (*RecurringExpense, error) {
	var out RecurringExpense
	if err := c.doWithIdempotency(ctx, http.MethodPost, "/v1/expenses/recurring", request, &out, key); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) UpdateRecurringExpense(ctx context.Context, id string, request RecurringExpenseRequest) (*RecurringExpense, error) {
	var out RecurringExpense
	if err := c.do(ctx, http.MethodPatch, "/v1/expenses/recurring/"+url.PathEscape(id), nil, request, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) DeleteRecurringExpense(ctx context.Context, id string) error {
	return c.do(ctx, http.MethodDelete, "/v1/expenses/recurring/"+url.PathEscape(id), nil, nil, nil)
}
