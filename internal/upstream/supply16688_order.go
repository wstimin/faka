package upstream

import (
	"context"
	"errors"
	"strconv"
	"strings"

	"github.com/shopspring/decimal"
)

func (a *supply16688) CreateOrder(ctx context.Context, r CreateUpstreamOrderReq) (*CreateUpstreamOrderResp, error) {
	ceiling, err := decimal.NewFromString(r.MaxCost)
	if err != nil || !ceiling.IsPositive() || r.Quantity < 1 || r.DownstreamOrderNo == "" {
		return &CreateUpstreamOrderResp{ErrorCode: "invalid_request", ErrorMessage: "16688: requires a positive CNY paid order"}, nil
	}
	return a.purchase(ctx, r, ceiling)
}

// CheckSupply runs before collecting payment, without creating a purchase.
func (a *supply16688) CheckSupply(ctx context.Context, id uint, qty int) error {
	_, _, denied := a.quote(ctx, id, qty, decimal.Zero)
	if denied != nil {
		return errors.New(denied.ErrorMessage)
	}
	return nil
}

func (a *supply16688) quote(ctx context.Context, id uint, qtyWanted int, ceiling decimal.Decimal) (string, decimal.Decimal, *CreateUpstreamOrderResp) {
	product, err := a.GetProduct(ctx, id)
	if err != nil || !product.IsActive || len(product.SKUs) != 1 || product.SKUs[0].StockQuantity < qtyWanted || qtyWanted < product.MinPurchaseQuantity || (product.MaxPurchaseQuantity > 0 && qtyWanted > product.MaxPurchaseQuantity) {
		return "", decimal.Zero, &CreateUpstreamOrderResp{ErrorCode: "sku_unavailable", ErrorMessage: "16688: verify product and supply access"}
	}
	no := product.goodsNo
	q, err := a.call(ctx, "purchase/quotePrice", map[string]any{"goods_no": no, "quantity": qtyWanted})
	if err != nil {
		return "", decimal.Zero, &CreateUpstreamOrderResp{ErrorCode: "sku_unavailable", ErrorMessage: "16688: quotation failed"}
	}
	if number := field16688(q, "goods_no"); number != "" && number != no {
		return "", decimal.Zero, &CreateUpstreamOrderResp{ErrorCode: "invalid_request", ErrorMessage: "16688: quotation product mismatch"}
	}
	if qty := field16688(q, "quantity"); qty != "" && qty != strconv.Itoa(qtyWanted) {
		return "", decimal.Zero, &CreateUpstreamOrderResp{ErrorCode: "invalid_request", ErrorMessage: "16688: quotation quantity mismatch"}
	}
	stock, err := strconv.Atoi(field16688(q, "available_quantity"))
	if err != nil || stock < qtyWanted {
		return "", decimal.Zero, &CreateUpstreamOrderResp{ErrorCode: "product_out_of_stock", ErrorMessage: "16688: insufficient stock"}
	}
	total, err := decimal.NewFromString(field16688(q, "total_amount"))
	if err != nil || !total.IsPositive() || (ceiling.IsPositive() && total.GreaterThan(ceiling)) {
		return "", decimal.Zero, &CreateUpstreamOrderResp{ErrorCode: "invalid_request", ErrorMessage: "16688: quote missing or exceeds paid amount"}
	}
	funds := field16688(q, "available_money", "platform_money")
	if funds == "" && field16688(q, "balance_enough") != "" {
		wallet, e := a.Ping(ctx)
		if e == nil {
			funds = wallet.Balance
		}
	}
	balance, err := decimal.NewFromString(funds)
	enough := field16688(q, "balance_enough")
	if err != nil || balance.LessThan(total) || (enough != "" && enough != "true" && enough != "1") {
		return "", decimal.Zero, &CreateUpstreamOrderResp{ErrorCode: "insufficient_balance", ErrorMessage: "16688: check operating wallet"}
	}

	return no, total, nil
}

func (a *supply16688) purchase(ctx context.Context, r CreateUpstreamOrderReq, ceiling decimal.Decimal) (*CreateUpstreamOrderResp, error) {
	no, total, denied := a.quote(ctx, r.SKUID, r.Quantity, ceiling)
	if denied != nil {
		return denied, nil
	}
	// There is no documented idempotency key. Once sent, an ambiguous response must not be retried.
	data, err := a.call(ctx, "purchase/create", map[string]any{"goods_no": no, "quantity": r.Quantity, "remark": r.DownstreamOrderNo})
	if errors.Is(err, errRefused16688) {
		return &CreateUpstreamOrderResp{ErrorCode: "payment_failed", ErrorMessage: "16688: purchase refused"}, nil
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
		seen := map[string]bool{}
		for _, card := range cards {
			m, _ := card.(map[string]any)
			code := strings.TrimSpace(field16688(m, "code"))
			if code == "" || seen[code] {
				o.DeliveryUnits = -1
				break
			}
			seen[code] = true
			parts = append(parts, code)
			o.DeliveryUnits++
		}
		if content := field16688(d, "content"); strings.TrimSpace(content) != "" {
			if len(cards) == 0 {
				o.DeliveryUnits = 1
			}
			parts = append(parts, content)
		}
		if len(parts) == 0 {
			o.DeliveryUnits = -1
		}
		if instructions := field16688(d, "instruction"); instructions != "" {
			parts = append(parts, "", instructions)
		}
		if o.DeliveryUnits < 1 {
			o.DeliveryUnits = -1
			o.Status = "review"
			return o, nil
		}
		o.Status = "delivered"
		o.Fulfillment = &UpstreamFulfillment{Type: "auto", Status: "delivered", Payload: strings.Join(parts, "\n")}
	default:
		return nil, errors.New("16688: unknown purchase status")
	}
	return o, nil
}
