package upstream

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	site "github.com/dujiao-next/internal/modules/siteconnection/domain"
)

type supplyTransport func(*http.Request) (*http.Response, error)

func (f supplyTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestSupply16688(t *testing.T) {
	defer SetRequestPacing(0, 0)()
	if sign16688("purchase/quotePrice", map[string]any{"goods_no": "G01", "quantity": 2, "app_id": "demo", "timestamp": "1750000000", "nonce": "abc"}, "secret") != "5a8d664fb9bd2f52d894df1fd7c9dd7423a6fd49b9c074243ac23b896aa8d1ff" {
		t.Fatal("signature mismatch")
	}
	adapter, err := NewAdapter(&site.Connection{Protocol: "16688", ApiKey: "demo", ApiSecret: "secret", BaseURL: "https://invalid.example"}, "")
	if err != nil {
		t.Fatal(err)
	}
	a := adapter.(*supply16688)
	const item = `{"goods_no":"G01","name":"测试","source":"supply","unit_price":"10.00","delivery_method":1,"available_quantity":4,"status":1}`
	quote := `{"total_amount":"20.25","available_quantity":4,"balance_enough":true,"available_money":100}`
	query := `{"trade_no":"T0001","status":4,"cards":[{"code":"A"},{"code":"B"}]}`
	purchases := 0
	listCalls := 0
	a.client.Transport = supplyTransport(func(r *http.Request) (*http.Response, error) {
		var b map[string]any
		if err := json.NewDecoder(r.Body).Decode(&b); err != nil {
			t.Fatal(err)
		}
		action := strings.TrimPrefix(r.URL.Path, "/openApi/")
		if r.Method != "POST" || r.URL.Host != "www.16688.com.cn" || b["app_id"] != "demo" || b["sign"] != sign16688(action, b, "secret") {
			t.Fatal("bad signed request")
		}
		var data string
		switch action {
		case "merchant/balance":
			data = `{"platform_money":100,"deposit_money":50,"available_money":75}`
		case "goods/list":
			listCalls++
			if b["source"] != "supply" {
				t.Fatal("must exclude local goods")
			}
			data = `{"list":[` + item + `],"total":1}`
		case "goods/detail":
			data = item
		case "purchase/quotePrice":
			data = quote
		case "purchase/create":
			if b["remark"] != "LOCAL-1" || b["goods_no"] != "G01" {
				t.Fatal("wrong purchase")
			}
			purchases++
			if purchases > 1 {
				return nil, context.DeadlineExceeded
			}
			data = `{"trade_no":"T0001","status":1}`
		case "purchase/query":
			if b["trade_no"] != "T0001" {
				t.Fatal("must preserve external order number")
			}
			data = query
		default:
			t.Fatal(action)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"code":1,"data":` + data + "}"))}, nil
	})
	ctx := context.Background()
	if p, err := a.Ping(ctx); err != nil || p.Balance != "100" {
		t.Fatal(p, err)
	}
	list, err := a.ListProducts(ctx, ListProductsOpts{PageSize: 200})
	if err != nil || list.Total != 1 || list.PageSize != 100 || list.Items[0].SKUs[0].StockQuantity != 4 {
		t.Fatal(list, err)
	}
	req := CreateUpstreamOrderReq{SKUID: list.Items[0].ID, Quantity: 2, MaxCost: "20.00", DownstreamOrderNo: "LOCAL-1"}
	if err := a.CheckSupply(ctx, req.SKUID, 2); err != nil || purchases != 0 || listCalls != 1 {
		t.Fatal("read-only preflight or goods cache failed", err, listCalls, purchases)
	}
	original := quote
	quote = "{\"platform_money\":100,\"available_quantity\":4,\"total_amount\":\"20.25\"}"
	if a.CheckSupply(ctx, req.SKUID, 2) != nil {
		t.Fatal("platform_money fallback failed")
	}
	for _, badQuote := range []string{"{\"deposit_money\":100,\"available_quantity\":4,\"total_amount\":20}", "{\"available_money\":100,\"available_quantity\":0,\"total_amount\":20}", "{\"available_money\":100,\"available_quantity\":4,\"total_amount\":20,\"balance_enough\":false}", "{\"available_money\":100,\"available_quantity\":4,\"total_amount\":20,\"goods_no\":\"other\"}"} {
		quote = badQuote
		if a.CheckSupply(ctx, req.SKUID, 2) == nil || purchases != 0 {
			t.Fatal("unsafe preflight")
		}
	}
	quote = original
	if res, err := a.CreateOrder(ctx, req); err != nil || res.OK || purchases != 0 {
		t.Fatal("over budget")
	}
	req.MaxCost = "21"
	res, err := a.CreateOrder(ctx, req)
	if err != nil || !res.OK || purchases != 1 || res.Amount != "20.25" {
		t.Fatal(res, err)
	}
	order, err := a.GetOrderByNumber(ctx, res.OrderID, res.OrderNo)
	if err != nil || order.DeliveryUnits != 2 || order.Status != "delivered" || order.Fulfillment.Payload != "A\nB" {
		t.Fatal(order, err)
	}
	for _, bad := range []string{"{\"trade_no\":\"T0001\",\"status\":4,\"cards\":[{\"code\":\"A\"},{\"code\":\"A\"}]}", `{"trade_no":"wrong","status":4,"content":"x"}`, `{"trade_no":"T0001","status":4,"instruction":"empty"}`} {
		query = bad
		if badOrder, e := a.GetOrderByNumber(ctx, res.OrderID, res.OrderNo); e == nil && (badOrder.Status != "review" || badOrder.Fulfillment != nil) {
			t.Fatal("unsafe delivery")
		}
	}
	if _, err = a.CreateOrder(ctx, req); err == nil || purchases != 2 {
		t.Fatal("ambiguous purchase retried")
	}
	quote = `{"total_amount":"20.25","available_quantity":4,"balance_enough":false,"available_money":1}`
	if res, err = a.CreateOrder(ctx, req); err != nil || res.OK || purchases != 2 {
		t.Fatal("insufficient funds")
	}
	if !errors.Is(a.CancelOrder(ctx, 1), ErrUpstreamCancelNotAllowed) {
		t.Fatal("unexpected cancellation")
	}
}

func TestSupply16688BalanceDiagnostics(t *testing.T) {
	defer SetRequestPacing(0, 0)()
	for _, tc := range []struct {
		name       string
		status     int
		body, want string
		refused    bool
	}{
		{"paused", 200, `{"code":0,"msg":"OpenAPI 超负载，短时间OpenAPI不再恢复 private-value","data":null}`, "暂停 OpenAPI", true},
		{"signature", 200, `{"code":"0","msg":"签名验证失败 private-value"}`, "签名验证失败", true},
		{"opaque", 567, `<html>private-value</html>`, "HTTP 567", false},
		{"gateway", 567, `{"msg":"请求已过期 private-value"}`, "服务器时间", false},
		{"unknown", 200, `{"code":0,"msg":"private-value"}`, "官方在线调试", true},
		{"collateral only", 200, `{"code":1,"data":{"deposit_money":100}}`, "平台钱包余额", false},
		{"zero", 200, `{"code":1,"data":{"platform_money":"0.00","deposit_money":50}}`, "", false},
		{"legacy", 200, `{"code":1,"data":{"available_money":"0.00"}}`, "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := newSupply16688(&site.Connection{}, "")
			a.client.Transport = supplyTransport(func(*http.Request) (*http.Response, error) {
				return &http.Response{StatusCode: tc.status, Body: io.NopCloser(strings.NewReader(tc.body))}, nil
			})
			p, err := a.Ping(context.Background())
			if tc.want == "" {
				if err != nil || p.Balance != "0.00" {
					t.Fatal(p, err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.want) || strings.Contains(err.Error(), "private-value") || errors.Is(err, errRefused16688) != tc.refused {
				t.Fatal(err)
			}
		})
	}
}
