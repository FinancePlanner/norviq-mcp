package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/FinancePlanner/norviq-mcp/internal/api"
	"github.com/FinancePlanner/norviq-mcp/internal/auth"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type budgetSnapshotArgs struct {
	MonthStart   string             `json:"month_start" jsonschema:"month start date formatted YYYY-MM-DD"`
	NetSalary    float64            `json:"net_salary" jsonschema:"net monthly income"`
	TargetShares map[string]float64 `json:"target_shares" jsonschema:"pillar target shares as decimals"`
}

type budgetItemArgs struct {
	SnapshotID       string  `json:"snapshot_id" jsonschema:"budget snapshot UUID"`
	Title            string  `json:"title" jsonschema:"budget item title"`
	PlannedAmount    float64 `json:"planned_amount" jsonschema:"non-negative planned amount"`
	Pillar           string  `json:"pillar" jsonschema:"pillar key, such as fundamentals, futureYou, or fun"`
	SplitMode        string  `json:"split_mode" jsonschema:"personal or shared"`
	UserSharePercent float64 `json:"user_share_percent" jsonschema:"user share from 0 to 100"`
}

func registerBudget(s *mcp.Server, client *api.Client, principal *auth.Principal) {
	if principal.Scopes["expenses:read"] {
		type listSnapshotsArgs struct {
			Year  int `json:"year,omitempty" jsonschema:"four-digit year"`
			Month int `json:"month,omitempty" jsonschema:"month number 1 through 12"`
		}
		mcp.AddTool(s, &mcp.Tool{
			Name:        "get_dca_capacity",
			Description: "Convert leftover budget and category overspend into fractional units of the user's chosen DCA holding. Informational only — not an order.",
			Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
		}, func(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
			raw, err := client.GetDcaCapacity(ctx)
			if err != nil {
				return fail(err), nil, nil
			}
			return textResult(prettyJSON(raw), false), nil, nil
		})

		mcp.AddTool(s, &mcp.Tool{
			Name:        "list_budget_snapshots",
			Description: "List monthly budget snapshots, optionally filtered by year and month.",
			Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
		}, func(ctx context.Context, _ *mcp.CallToolRequest, args listSnapshotsArgs) (*mcp.CallToolResult, any, error) {
			items, err := client.ListBudgetSnapshots(ctx, args.Year, args.Month)
			if err != nil {
				return fail(err), nil, nil
			}
			out, _ := json.MarshalIndent(items, "", "  ")
			return textResult(string(out), false), nil, nil
		})

		mcp.AddTool(s, &mcp.Tool{
			Name:        "list_budget_items",
			Description: "List planned budget items across the user's snapshots.",
			Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
		}, func(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
			items, err := client.ListBudgetItems(ctx)
			if err != nil {
				return fail(err), nil, nil
			}
			out, _ := json.MarshalIndent(items, "", "  ")
			return textResult(string(out), false), nil, nil
		})
	}

	if !principal.Scopes["expenses:write"] {
		return
	}

	mcp.AddTool(s, &mcp.Tool{
		Name:        "create_budget_snapshot",
		Description: "Propose creating a monthly budget snapshot. Requires MCP form confirmation.",
		Annotations: &mcp.ToolAnnotations{IdempotentHint: true},
	}, func(ctx context.Context, req *mcp.CallToolRequest, args budgetSnapshotArgs) (*mcp.CallToolResult, any, error) {
		if args.NetSalary < 0 || strings.TrimSpace(args.MonthStart) == "" {
			return textResult("Month and non-negative net income are required.", true), nil, nil
		}
		confirmed, pending, err := confirmMutation(req, fmt.Sprintf("Create the budget for %s with net income %.2f?", args.MonthStart, args.NetSalary))
		if err != nil {
			return fail(err), nil, nil
		}
		if pending != nil {
			return pending, nil, nil
		}
		if !confirmed {
			return textResult("Budget creation was not confirmed.", false), nil, nil
		}
		body := api.BudgetSnapshotRequest{MonthStart: args.MonthStart, NetSalary: args.NetSalary, TargetShares: args.TargetShares}
		created, err := client.CreateBudgetSnapshot(ctx, body, idempotencyKey(principal.UserID, args))
		if err != nil {
			return fail(err), nil, nil
		}
		out, _ := json.MarshalIndent(created, "", "  ")
		return textResult("Created budget:\n"+string(out), false), nil, nil
	})

	type updateSnapshotArgs struct {
		ID string `json:"id" jsonschema:"budget snapshot UUID"`
		budgetSnapshotArgs
	}
	mcp.AddTool(s, &mcp.Tool{
		Name:        "update_budget_snapshot",
		Description: "Propose replacing a monthly budget snapshot. Requires MCP form confirmation.",
	}, func(ctx context.Context, req *mcp.CallToolRequest, args updateSnapshotArgs) (*mcp.CallToolResult, any, error) {
		confirmed, pending, err := confirmMutation(req, fmt.Sprintf("Replace budget snapshot %q with the proposed values?", args.ID))
		if err != nil {
			return fail(err), nil, nil
		}
		if pending != nil {
			return pending, nil, nil
		}
		if !confirmed {
			return textResult("Budget update was not confirmed.", false), nil, nil
		}
		body := api.BudgetSnapshotRequest{MonthStart: args.MonthStart, NetSalary: args.NetSalary, TargetShares: args.TargetShares}
		updated, err := client.UpdateBudgetSnapshot(ctx, args.ID, body)
		if err != nil {
			return fail(err), nil, nil
		}
		out, _ := json.MarshalIndent(updated, "", "  ")
		return textResult("Updated budget:\n"+string(out), false), nil, nil
	})

	type idArgs struct {
		ID string `json:"id" jsonschema:"resource UUID"`
	}
	mcp.AddTool(s, &mcp.Tool{
		Name:        "delete_budget_snapshot",
		Description: "Propose deleting a monthly budget and its items. Requires MCP form confirmation.",
		Annotations: &mcp.ToolAnnotations{DestructiveHint: ptrBool(true)},
	}, func(ctx context.Context, req *mcp.CallToolRequest, args idArgs) (*mcp.CallToolResult, any, error) {
		confirmed, pending, err := confirmMutation(req, fmt.Sprintf("Permanently delete budget snapshot %q and its items?", args.ID))
		if err != nil {
			return fail(err), nil, nil
		}
		if pending != nil {
			return pending, nil, nil
		}
		if !confirmed {
			return textResult("Budget deletion was not confirmed.", false), nil, nil
		}
		if err := client.DeleteBudgetSnapshot(ctx, args.ID); err != nil {
			return fail(err), nil, nil
		}
		return textResult("Deleted budget snapshot "+args.ID+".", false), nil, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "add_budget_item",
		Description: "Propose adding a planned budget item. Requires MCP form confirmation.",
		Annotations: &mcp.ToolAnnotations{IdempotentHint: true},
	}, func(ctx context.Context, req *mcp.CallToolRequest, args budgetItemArgs) (*mcp.CallToolResult, any, error) {
		confirmed, pending, err := confirmMutation(req, fmt.Sprintf("Add budget item %q for %.2f?", args.Title, args.PlannedAmount))
		if err != nil {
			return fail(err), nil, nil
		}
		if pending != nil {
			return pending, nil, nil
		}
		if !confirmed {
			return textResult("Budget item creation was not confirmed.", false), nil, nil
		}
		body := budgetItemRequest(args)
		created, err := client.CreateBudgetItem(ctx, body, idempotencyKey(principal.UserID, args))
		if err != nil {
			return fail(err), nil, nil
		}
		out, _ := json.MarshalIndent(created, "", "  ")
		return textResult("Created budget item:\n"+string(out), false), nil, nil
	})

	// It reads the item before writing, and the backend does not treat
	// budget:write as implying budget:read.
	if principal.Scopes["budget:read"] {
		type updateItemArgs struct {
			ID string `json:"id" jsonschema:"budget item UUID"`
			budgetItemArgs
		}
		mcp.AddTool(s, &mcp.Tool{
			Name:        "update_budget_item",
			Description: "Propose changing a planned budget item. Category, alert threshold and linked goal or portfolio stay as they are; a share of income becomes a fixed amount when planned_amount changes. Requires MCP form confirmation.",
		}, func(ctx context.Context, req *mcp.CallToolRequest, args updateItemArgs) (*mcp.CallToolResult, any, error) {
			confirmed, pending, err := confirmMutation(req, fmt.Sprintf("Replace budget item %q with the proposed values?", args.ID))
			if err != nil {
				return fail(err), nil, nil
			}
			if pending != nil {
				return pending, nil, nil
			}
			if !confirmed {
				return textResult("Budget item update was not confirmed.", false), nil, nil
			}
			request, err := budgetItemUpdate(ctx, client, args.ID, args.budgetItemArgs)
			if err != nil {
				return fail(err), nil, nil
			}
			updated, err := client.UpdateBudgetItem(ctx, args.ID, request)
			if err != nil {
				return fail(err), nil, nil
			}
			out, _ := json.MarshalIndent(updated, "", "  ")
			return textResult("Updated budget item:\n"+string(out), false), nil, nil
		})
	}

	mcp.AddTool(s, &mcp.Tool{
		Name:        "delete_budget_item",
		Description: "Propose deleting a planned budget item. Requires MCP form confirmation.",
		Annotations: &mcp.ToolAnnotations{DestructiveHint: ptrBool(true)},
	}, func(ctx context.Context, req *mcp.CallToolRequest, args idArgs) (*mcp.CallToolResult, any, error) {
		confirmed, pending, err := confirmMutation(req, fmt.Sprintf("Permanently delete budget item %q?", args.ID))
		if err != nil {
			return fail(err), nil, nil
		}
		if pending != nil {
			return pending, nil, nil
		}
		if !confirmed {
			return textResult("Budget item deletion was not confirmed.", false), nil, nil
		}
		if err := client.DeleteBudgetItem(ctx, args.ID); err != nil {
			return fail(err), nil, nil
		}
		return textResult("Deleted budget item "+args.ID+".", false), nil, nil
	})
}

func budgetItemRequest(args budgetItemArgs) api.BudgetItemRequest {
	return api.BudgetItemRequest{
		SnapshotID:       args.SnapshotID,
		Title:            args.Title,
		PlannedAmount:    args.PlannedAmount,
		Pillar:           args.Pillar,
		SplitMode:        args.SplitMode,
		UserSharePercent: args.UserSharePercent,
	}
}

// budgetItemUpdate is the whole item with the change in it. An item that cannot
// be read is an error: sending the arguments alone would clear the rest.
func budgetItemUpdate(ctx context.Context, client *api.Client, id string, args budgetItemArgs) (api.BudgetItemRequest, error) {
	items, err := client.ListBudgetItems(ctx)
	if err != nil {
		return api.BudgetItemRequest{}, err
	}
	i := slices.IndexFunc(items, func(item api.BudgetItem) bool { return strings.EqualFold(item.ID, id) })
	if i < 0 {
		return api.BudgetItemRequest{}, fmt.Errorf("budget item %q was not found", id)
	}
	stored := items[i].BudgetItemRequest
	updated := stored
	updated.Title, updated.Pillar = args.Title, args.Pillar
	updated.SplitMode, updated.UserSharePercent = args.SplitMode, args.UserSharePercent

	// An amount that comes back rounded to the cent was not meant as a change.
	isNew := math.Abs(args.PlannedAmount-stored.PlannedAmount) > 0.005
	if isNew {
		updated.PlannedAmount = args.PlannedAmount
	}
	if stored.TargetType != api.BudgetTargetPercentageIncome {
		return updated, nil
	}
	income, err := budgetNetSalary(ctx, client, stored.SnapshotID)
	if err != nil {
		return api.BudgetItemRequest{}, err
	}
	// The same rule as the iPhone app: when the percentage would give another
	// amount than this one, the item becomes a fixed one.
	tolerance := 0.01
	if isNew {
		tolerance = 0.000_001
	}
	if p := stored.IncomePercentage; p == nil || math.Abs(income**p/100-updated.PlannedAmount) > tolerance {
		updated.TargetType, updated.IncomePercentage = api.BudgetTargetFixed, nil
	}
	return updated, nil
}

func budgetNetSalary(ctx context.Context, client *api.Client, snapshotID string) (float64, error) {
	snapshots, err := client.ListBudgetSnapshots(ctx, 0, 0)
	if err != nil {
		return 0, err
	}
	for _, snapshot := range snapshots {
		if strings.EqualFold(snapshot.ID, snapshotID) {
			return snapshot.NetSalary, nil
		}
	}
	return 0, fmt.Errorf("the budget of this item (%q) was not found", snapshotID)
}
