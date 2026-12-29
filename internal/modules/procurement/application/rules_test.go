package application

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/dujiao-next/internal/constants"
	c "github.com/dujiao-next/internal/modules/procurement/contract"
	d "github.com/dujiao-next/internal/modules/procurement/domain"
	"github.com/dujiao-next/internal/shared/jsonmap"
	"github.com/dujiao-next/internal/shared/money"
	"github.com/shopspring/decimal"
)

// ── Unit tests for pure functions ──

func TestParseRetryIntervals(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected []time.Duration
	}{
		{
			name:     "empty string returns defaults",
			input:    "",
			expected: []time.Duration{30 * time.Second, 60 * time.Second, 300 * time.Second},
		},
		{
			name:     "valid array",
			input:    "[10,20,30]",
			expected: []time.Duration{10 * time.Second, 20 * time.Second, 30 * time.Second},
		},
		{
			name:     "with spaces",
			input:    "[ 10 , 20 , 30 ]",
			expected: []time.Duration{10 * time.Second, 20 * time.Second, 30 * time.Second},
		},
		{
			name:     "invalid entries skipped",
			input:    "[10,abc,30]",
			expected: []time.Duration{10 * time.Second, 30 * time.Second},
		},
		{
			name:     "all invalid returns defaults",
			input:    "[abc,def]",
			expected: []time.Duration{30 * time.Second, 60 * time.Second, 300 * time.Second},
		},
		{
			name:     "negative values skipped",
			input:    "[10,-5,30]",
			expected: []time.Duration{10 * time.Second, 30 * time.Second},
		},
		{
			name:     "zero values skipped",
			input:    "[0,10]",
			expected: []time.Duration{10 * time.Second},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := parseRetryIntervals(tt.input)
			if len(result) != len(tt.expected) {
				t.Fatalf("expected %d intervals, got %d: %v", len(tt.expected), len(result), result)
			}
			for i, d := range result {
				if d != tt.expected[i] {
					t.Errorf("interval[%d]: expected %v, got %v", i, tt.expected[i], d)
				}
			}
		})
	}
}

func TestBuildUpstreamRefundRecords_SortsByCreatedAtAscAndRenumbersID(t *testing.T) {
	records := []jsonmap.JSON{
		{
			"id":         99,
			"type":       "wallet",
			"amount":     "20.00",
			"created_at": "2026-04-12T10:00:00Z",
		},
		{
			"id":         100,
			"type":       "wallet",
			"amount":     "10.00",
			"created_at": "2026-04-12T09:00:00Z",
		},
	}

	got := buildUpstreamRefundRecords(records)
	if len(got) != 2 {
		t.Fatalf("expected 2 records, got %d", len(got))
	}
	if amount, _ := got[0]["amount"].(string); amount != "10.00" {
		t.Fatalf("expected first amount 10.00, got %#v", got[0]["amount"])
	}
	if amount, _ := got[1]["amount"].(string); amount != "20.00" {
		t.Fatalf("expected second amount 20.00, got %#v", got[1]["amount"])
	}
	if id, ok := got[0]["id"].(int); !ok || id != 1 {
		t.Fatalf("expected first id 1, got %#v", got[0]["id"])
	}
	if id, ok := got[1]["id"].(int); !ok || id != 2 {
		t.Fatalf("expected second id 2, got %#v", got[1]["id"])
	}
}

func TestIsRetryableErrorCode(t *testing.T) {
	nonRetryable := []string{
		"insufficient_balance",
		"payment_failed",
		"product_unavailable",
		"sku_unavailable",
		"invalid_request",
		"unauthorized",
		"forbidden",
		"duplicate_order",
		"product_out_of_stock",
	}
	for _, code := range nonRetryable {
		if isRetryableErrorCode(code) {
			t.Errorf("expected %q to be non-retryable", code)
		}
	}

	retryable := []string{
		"server_error",
		"timeout",
		"network_error",
		"unknown_error",
		"",
	}
	for _, code := range retryable {
		if !isRetryableErrorCode(code) {
			t.Errorf("expected %q to be retryable", code)
		}
	}

	// 测试带空格的情况
	if isRetryableErrorCode("  unauthorized  ") {
		t.Error("expected trimmed 'unauthorized' to be non-retryable")
	}
}

func TestIsUpstreamTransitionAllowed(t *testing.T) {
	for _, tc := range []struct {
		current, upstream string
		want              bool
	}{
		{constants.ProcurementStatusAccepted, "delivered", true},
		{constants.ProcurementStatusPartiallyRefunded, "delivered", true},
		{constants.ProcurementStatusFulfilled, "delivered", false},
		{constants.ProcurementStatusRefunded, "delivered", false},
		{constants.ProcurementStatusCanceled, "delivered", false},
		{constants.ProcurementStatusFulfilled, "canceled", false},
		{constants.ProcurementStatusAccepted, "canceled", true},
		{constants.ProcurementStatusAccepted, "partially_refunded", true},
		{constants.ProcurementStatusFulfilled, "refunded", true},
	} {
		if got := isUpstreamTransitionAllowed(tc.current, tc.upstream); got != tc.want {
			t.Errorf("(%s -> %s) = %v, want %v", tc.current, tc.upstream, got, tc.want)
		}
	}
}

type supplyStore struct {
	c.Repository
	mu    sync.Mutex
	order d.Order
}

func (s *supplyStore) GetByID(id uint) (*d.Order, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	o := s.order
	return &o, nil
}
func (s *supplyStore) UpdateStatus(id uint, from, to string, updates map[string]any) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.order.Status != from {
		return false, nil
	}
	s.order.Status = to
	return true, nil
}

type supplyLocal struct{ c.OrderRepository }

func (s supplyLocal) GetByID(id uint) (*d.LocalOrder, error) {
	return &d.LocalOrder{ID: id, OrderNo: "L1", Status: constants.OrderStatusPaid, Items: []d.LocalOrderItem{{SKUID: 1, Quantity: 1}}}, nil
}

type supplyProvider struct {
	c.UpstreamConnection
	calls atomic.Int32
}

func (s *supplyProvider) Open(id uint) (c.UpstreamConnection, error)    { return s, nil }
func (s *supplyProvider) SingleAttempt() bool                           { return true }
func (s *supplyProvider) CallbackURL() string                           { return "" }
func (s *supplyProvider) FindUpstreamSKUID(id uint) (uint, bool, error) { return id, true, nil }
func (s *supplyProvider) CreateOrder(ctx context.Context, r c.CreateOrderRequest) (*c.CreateOrderResult, error) {
	s.calls.Add(1)
	return nil, errors.New("purchase result unknown")
}
func TestSupplySinglePurchaseClaim(t *testing.T) {
	repo := &supplyStore{order: d.Order{ID: 1, LocalOrderID: 1, Status: "pending", Currency: "CNY", LocalSellAmount: money.FromDecimal(decimal.NewFromInt(10))}}
	provider := &supplyProvider{}
	svc := NewService(Options{Repository: repo, Orders: supplyLocal{}, SKUMappings: provider, Connections: provider})
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() { _ = svc.SubmitToUpstream(1) })
	}
	wg.Wait()
	if repo.order.Status != "review" || provider.calls.Load() != 1 {
		t.Fatal(repo.order.Status, provider.calls.Load())
	}
	if svc.RetryManual(1) == nil {
		t.Fatal("unverified purchase must not be retried")
	}
}
