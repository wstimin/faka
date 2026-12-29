package upstream

import (
	"context"
	"errors"
	"strconv"
	"strings"

	"github.com/shopspring/decimal"
)

func (a *supply16688) CreateOrder(ctx context.Context, r CreateUpstreamOrderReq) (*CreateUpstreamOrderResp, error) {
	reject := func(code, msg string) (*CreateUpstreamOrderResp, error) {
		return &CreateUpstreamOrderResp{ErrorCode: code, ErrorMessage: "16688: " + msg}, nil
	}
	ceiling, err := decimal.NewFromString(r.MaxCost)
	if err != nil || !ceiling.IsPositive() || r.Quantity < 1 || r.DownstreamOrderNo == "" {
		return reject("invalid_request", "requires a positive CNY paid order")
	}
	product, err := a.GetProduct(ctx, r.SKUID)
	if err != nil || !product.IsActive || r.Quantity < product.MinPurchaseQuantity || (product.MaxPurchaseQuantity > 0 && r.Quantity > product.MaxPurchaseQuantity) {
		return reject("sku_unavailable", "verify product and supply access")
	}
	no := product.goodsNo
	q, err := a.call(ctx, "purchase/quotePrice", map[string]any{"goods_no": no, "quantity": r.Quantity})
	if err != nil {
		return reject("sku_unavailable", "quotation failed")
	}
	if number := field16688(q, "goods_no"); number != "" && number != no {
		return reject("invalid_request", "quotation product mismatch")
	}
	if qty := field16688(q, "quantity"); qty != "" && qty != strconv.Itoa(r.Quantity) {
		return reject("invalid_request", "quotation quantity mismatch")
	}
	stock, err := strconv.Atoi(field16688(q, "available_quantity"))
	if err != nil || stock < r.Quantity {
		return reject("product_out_of_stock", "insufficient stock")
	}
	total, err := decimal.NewFromString(field16688(q, "total_amount"))
	if err != nil || !total.IsPositive() || total.GreaterThan(ceiling) {
		return reject("invalid_request", "quote missing or exceeds paid amount")
	}
	balance, err := decimal.NewFromString(field16688(q, "available_money"))
	enough := field16688(q, "balance_enough")
	if err != nil || balance.LessThan(total) || (enough != "true" && enough != "1") {
		return reject("insufficient_balance", "check operating wallet")
	}

	// There is no documented idempotency key. Once sent, an ambiguous response must not be retried.
	data, err := a.call(ctx, "purchase/create", map[string]any{"goods_no": no, "quantity": r.Quantity, "remark": r.DownstreamOrderNo})
	if errors.Is(err, errRefused16688) {
		return reject("payment_failed", "purchase refused")
	}
	trade := field16688(data, "trade_no")
	if err != nil || trade == "" || len(trade) > 64 {
		return nil, errors.New("16688: verify wallet and purchase history before any further action")
	}
	amount, err := decimal.NewFromString(field16688(data, "total_amount"))
	if err != nil || !amount.IsPositive() {
		amount = total
	}
	return &CreateUpstreamOrderResp{OK: true, OrderID: supplyID(trade), OrderNo: trade, Status: "paid", Currency: "CNY", Amount: amount.StringFixed(2)}, nil
}

func (a *supply16688) CancelOrder(context.Context, uint) error { return ErrUpstreamCancelNotAllowed }

func (a *supply16688) GetOrder(context.Context, uint) (*UpstreamOrderDetail, error) {
	return nil, errors.New("16688 requires the original trade number")
}

func (a *supply16688) GetOrderByNumber(ctx context.Context, id uint, no string) (*UpstreamOrderDetail, error) {
	if no == "" || supplyID(no) != id {
		return nil, errors.New("16688: invalid trade reference")
	}
	d, err := a.call(ctx, "purchase/query", map[string]any{"trade_no": no})
	if err != nil {
		return nil, err
	}
	if field16688(d, "trade_no") != no {
		return nil, errors.New("16688: trade number mismatch")
	}
	o := &UpstreamOrderDetail{OrderID: id, OrderNo: no, Amount: field16688(d, "total_amount"), Currency: "CNY"}
	switch field16688(d, "status") {
	case "0", "1":
		o.Status = "paid"
	case "2":
		o.Status = "canceled"
	case "3":
		o.Status = "refunded"
		o.RefundedAmount = o.Amount
	case "4", "5":
		var parts []string
		cards, _ := d["cards"].([]any)
		for _, card := range cards {
			m, _ := card.(map[string]any)
			if code := field16688(m, "code"); strings.TrimSpace(code) != "" {
				parts = append(parts, code)
			}
		}
		if content := field16688(d, "content"); strings.TrimSpace(content) != "" {
			parts = append(parts, content)
		}
		if len(parts) == 0 {
			return nil, errors.New("16688: missing delivery payload")
		}
		if instructions := field16688(d, "instruction"); instructions != "" {
			parts = append(parts, "", instructions)
		}
		o.Status = "delivered"
		o.Fulfillment = &UpstreamFulfillment{Type: "auto", Status: "delivered", Payload: strings.Join(parts, "\n")}
	default:
		return nil, errors.New("16688: unknown purchase status")
	}
	return o, nil
}
