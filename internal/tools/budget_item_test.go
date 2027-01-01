package tools_test

import (
	"context"
	"encoding/json"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	budgetItemID     = "11111111-1111-4111-8111-111111111111"
	budgetSnapshotID = "22222222-2222-4222-8222-222222222222"
)

// budgetItemFake answers with one item and its budget, and keeps what is sent
// to change the item. A nil value makes that read fail.
type budgetItemFake struct {
	item      map[string]any
	netSalary *float64
	patched   []map[string]any
}

func (f *budgetItemFake) server(t *testing.T) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		var out any
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/v1/budget/items" && f.item != nil:
			out = []any{f.item}
		case r.Method == http.MethodGet && r.URL.Path == "/v1/budget/snapshots" && f.netSalary != nil:
			out = []any{
				// Another month with another salary, first in the list.
				map[string]any{"id": "66666666-6666-4666-8666-666666666666", "netSalary": 5000},
				map[string]any{"id": budgetSnapshotID, "netSalary": *f.netSalary},
			}
		case r.Method == http.MethodPatch && r.URL.Path == "/v1/budget/items/"+budgetItemID:
			raw, err := io.ReadAll(r.Body)
			if err != nil {
				t.Errorf("read the change: %v", err)
			}
			var body map[string]any
			if err := json.Unmarshal(raw, &body); err != nil {
				t.Errorf("decode the change: %v", err)
			}
			f.patched = append(f.patched, body)
			out = body
		default:
			w.WriteHeader(http.StatusInternalServerError)
			out = map[string]any{"error": true, "reason": "down"}
		}
		if err := json.NewEncoder(w).Encode(out); err != nil {
			t.Errorf("write the answer: %v", err)
		}
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

func (f *budgetItemFake) update(t *testing.T, changes map[string]any) *mcp.CallToolResult {
	t.Helper()
	args := map[string]any{
		"id": budgetItemID, "snapshot_id": budgetSnapshotID, "title": "Index fund",
		"planned_amount": 200, "pillar": "futureYou", "split_mode": "shared", "user_share_percent": 60,
	}
	maps.Copy(args, changes)
	cs := connect(t, map[string]bool{"expenses:write": true, "budget:read": true}, f.server(t), acceptElicit)
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "update_budget_item", Arguments: args})
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func (f *budgetItemFake) saved(t *testing.T, changes map[string]any) map[string]any {
	t.Helper()
	res := f.update(t, changes)
	if res.IsError || len(f.patched) != 1 {
		t.Fatalf("want one change sent, got %d: %s", len(f.patched), mustJSON(t, res.Content))
	}
	return f.patched[0]
}

func fixedBudgetItem() map[string]any {
	return map[string]any{
		"id": budgetItemID, "snapshotId": budgetSnapshotID, "title": "Index fund", "plannedAmount": 200.0,
		"pillar": "futureYou", "splitMode": "shared", "userSharePercent": 60.0, "targetType": "fixed",
		// What the tool has no argument for, and the backend clears when it is not sent.
		"categoryId":        "33333333-3333-4333-8333-333333333333",
		"thresholdOverride": 12.5, "allocationKind": "investmentContribution", "reallocationEligible": true,
		"destinationFinancialGoalId": "44444444-4444-4444-8444-444444444444",
		"destinationPortfolioListId": "55555555-5555-4555-8555-555555555555",
	}
}

// percentageBudgetItem is a third of an income of 1,000.
func percentageBudgetItem() map[string]any {
	item := fixedBudgetItem()
	item["plannedAmount"] = 1000.0 / 3
	item["targetType"] = "percentageIncome"
	item["incomePercentage"] = 100.0 / 3
	return item
}

func TestUpdateBudgetItemNeedsATokenThatCanReadBudgets(t *testing.T) {
	url := (&budgetItemFake{}).server(t)
	for _, canRead := range []bool{false, true} {
		cs := connect(t, map[string]bool{"expenses:write": true, "budget:read": canRead}, url, acceptElicit)
		res, err := cs.ListTools(context.Background(), nil)
		if err != nil {
			t.Fatal(err)
		}
		shown := map[string]bool{}
		for _, tool := range res.Tools {
			shown[tool.Name] = true
		}
		if shown["update_budget_item"] != canRead {
			t.Errorf("budget:read = %v: update_budget_item shown = %v", canRead, shown["update_budget_item"])
		}
		if !shown["add_budget_item"] || !shown["delete_budget_item"] {
			t.Errorf("budget:read = %v: the tools that do not read first must stay", canRead)
		}
	}
}

func TestUpdateBudgetItemKeepsTheFieldsItHasNoArgumentFor(t *testing.T) {
	f := &budgetItemFake{item: fixedBudgetItem()}
	got := f.saved(t, map[string]any{"title": "World fund", "planned_amount": 250})

	want := fixedBudgetItem()
	delete(want, "id")
	want["title"], want["plannedAmount"] = "World fund", 250.0
	if !maps.Equal(got, want) {
		t.Errorf("sent %v\nwant %v", got, want)
	}
}

func TestUpdateBudgetItemLeavesOutWhatTheItemDoesNotHave(t *testing.T) {
	item := fixedBudgetItem()
	delete(item, "categoryId")
	item["thresholdOverride"] = nil
	f := &budgetItemFake{item: item}
	got := f.saved(t, nil)
	for _, key := range []string{"categoryId", "thresholdOverride", "incomePercentage"} {
		if v, ok := got[key]; ok {
			t.Errorf("sent %s = %v, want it left out", key, v)
		}
	}
}

func TestUpdateBudgetItemOfAPercentage(t *testing.T) {
	for name, tc := range map[string]struct {
		netSalary, amount, wantAmount float64
		wantType                      string
	}{
		"keeps it when the amount comes back rounded": {1000, 333.33, 1000.0 / 3, "percentageIncome"},
		"keeps it when the amount comes back exact":   {1000, 1000.0 / 3, 1000.0 / 3, "percentageIncome"},
		// The backend works the amount out again from the percentage, and would
		// ignore the one that was asked for.
		"makes it fixed for another amount":          {1000, 400, 400, "fixed"},
		"makes it fixed when the income has changed": {2000, 333.33, 1000.0 / 3, "fixed"},
	} {
		t.Run(name, func(t *testing.T) {
			f := &budgetItemFake{item: percentageBudgetItem(), netSalary: &tc.netSalary}
			got := f.saved(t, map[string]any{"title": "World fund", "planned_amount": tc.amount})
			if got["plannedAmount"] != tc.wantAmount || got["targetType"] != tc.wantType {
				t.Errorf("sent %v as %v, want %v as %s", got["plannedAmount"], got["targetType"], tc.wantAmount, tc.wantType)
			}
			if _, kept := got["incomePercentage"]; kept != (tc.wantType == "percentageIncome") {
				t.Errorf("incomePercentage sent = %v for a %s item", kept, tc.wantType)
			}
			if got["categoryId"] == nil {
				t.Error("the category was lost")
			}
		})
	}
}

func TestUpdateBudgetItemSendsNothingItCouldNotReadFirst(t *testing.T) {
	other := fixedBudgetItem()
	other["id"] = budgetSnapshotID
	for name, tc := range map[string]struct {
		item map[string]any
		want string
	}{
		"the item cannot be read":   {nil, ""},
		"the income cannot be read": {percentageBudgetItem(), ""},
		"the item is gone":          {other, "not found"},
	} {
		t.Run(name, func(t *testing.T) {
			f := &budgetItemFake{item: tc.item}
			res := f.update(t, map[string]any{"title": "World fund"})
			if !res.IsError || len(f.patched) != 0 {
				t.Errorf("IsError = %v with %d changes sent, want an error and none", res.IsError, len(f.patched))
			}
			if body := mustJSON(t, res.Content); !strings.Contains(body, tc.want) {
				t.Errorf("answer %s does not say %q", body, tc.want)
			}
		})
	}
}
