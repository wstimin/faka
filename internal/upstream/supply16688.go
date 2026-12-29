package upstream

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	site "github.com/dujiao-next/internal/modules/siteconnection/domain"
	"github.com/dujiao-next/internal/shared/jsonmap"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

const Supply16688URL = "https://www.16688.com.cn"

type supply16688 struct {
	images      *DujiaoNextAdapter
	client      *http.Client
	app, secret string
}

func newSupply16688(conn *site.Connection, uploads string) *supply16688 {
	return &supply16688{app: conn.ApiKey, secret: conn.ApiSecret,
		images: NewDujiaoNextAdapter(&site.Connection{BaseURL: Supply16688URL}, uploads),
		client: &http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}

func (a *supply16688) DownloadImage(ctx context.Context, url string) (string, error) {
	return a.images.DownloadImage(ctx, url)
}

// Only scalar parameters are used. The signature includes the original (unescaped) values.
func sign16688(action string, args map[string]any, secret string) string {
	keys := make([]string, 0, len(args))
	for k := range args {
		if k != "sign" {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	pairs := make([]string, 0, len(keys))
	for _, k := range keys {
		pairs = append(pairs, k+"="+fmt.Sprint(args[k]))
	}
	mac := hmac.New(sha256.New, []byte(secret))
	io.WriteString(mac, "POST\n"+strings.ReplaceAll(strings.ToLower(action), "/", "\n")+"\n"+strings.Join(pairs, "&"))
	return hex.EncodeToString(mac.Sum(nil))
}

var errRefused16688 = errors.New("16688 refused request")

// Never echo upstream bodies, credentials or delivery data into admin errors or logs.
func reason16688(msg string) string {
	switch {
	case strings.Contains(strings.ToLower(msg), "openapi") && (strings.Contains(msg, "不再恢复") || strings.Contains(msg, "暂停")):
		return "平台已暂停 OpenAPI，请等待官方恢复"
	case strings.Contains(msg, "签名验证失败"):
		return "签名验证失败，请核对应用凭证和签名参数"
	case strings.Contains(msg, "请求已过期"):
		return "请求已过期，请检查服务器时间"
	case strings.Contains(msg, "请求重复"):
		return "请求重复，请检查 nonce"
	case strings.Contains(msg, "白名单"):
		return "请核对平台的 IP 白名单要求"
	case strings.Contains(msg, "权限不足"):
		return "接口权限不足"
	default:
		return "请在 16688 官方在线调试页核对接口状态"
	}
}

func (a *supply16688) call(ctx context.Context, action string, params map[string]any) (map[string]any, error) {
	if err := pacerFor(Supply16688URL + "|" + a.app).wait(ctx); err != nil {
		return nil, err
	}
	params["app_id"] = a.app
	params["timestamp"] = strconv.FormatInt(time.Now().Unix(), 10)
	params["nonce"] = strings.ReplaceAll(uuid.NewString(), "-", "")
	params["sign"] = sign16688(action, params, a.secret)
	body, err := json.Marshal(params)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, Supply16688URL+"/openApi/"+action, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := a.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		var failure struct{ Msg string }
		if json.Unmarshal(body, &failure) != nil {
			failure.Msg = string(body)
		}
		// An HTTP error is not proof that a purchase was refused.
		return nil, fmt.Errorf("16688 %s HTTP %d：%s", action, resp.StatusCode, reason16688(failure.Msg))
	}
	var envelope struct {
		Code json.Number
		Msg  string
		Data json.RawMessage
	}
	dec := json.NewDecoder(io.LimitReader(resp.Body, 8<<20))
	if err = dec.Decode(&envelope); err != nil {
		return nil, fmt.Errorf("16688 %s invalid response", action)
	}
	if envelope.Code == "0" {
		return nil, fmt.Errorf("%w: %s：%s", errRefused16688, action, reason16688(envelope.Msg))
	}
	if envelope.Code != "1" {
		return nil, fmt.Errorf("16688 %s unknown code", action)
	}
	var data map[string]any
	dec = json.NewDecoder(bytes.NewReader(envelope.Data))
	dec.UseNumber()
	if dec.Decode(&data) != nil || data == nil {
		return nil, fmt.Errorf("16688 %s missing data", action)
	}
	return data, nil
}

func field16688(data map[string]any, keys ...string) string {
	for _, key := range keys {
		switch v := data[key].(type) {
		case json.Number, string, bool:
			return fmt.Sprint(v)
		}
	}
	return ""
}

func (a *supply16688) Ping(ctx context.Context) (*PingResult, error) {
	d, err := a.call(ctx, "merchant/balance", map[string]any{})
	if err != nil {
		return nil, err
	}
	// deposit_money is collateral, not a spendable balance.
	balance := field16688(d, "platform_money", "available_money", "balance")
	if _, err := decimal.NewFromString(balance); err != nil {
		return nil, errors.New("16688 merchant/balance：未返回有效的平台钱包余额")
	}
	return &PingResult{SiteName: "16688", ProtocolVersion: "16688", Balance: balance, Currency: "CNY"}, nil
}

func (a *supply16688) ListCategories(context.Context) (*CategoryListResult, error) {
	return &CategoryListResult{Supported: true, ProductCategoryFilter: true, Categories: []UpstreamCategory{{ID: 1, Slug: "supply-16688", Name: jsonmap.JSON{"zh-CN": "16688 已代理货源", "zh-TW": "16688 已代理貨源", "en-US": "16688 supply"}}}}, nil
}

// External IDs may contain letters or exceed JavaScript's safe integer range.
// Keep trade_no verbatim on the order. Resolve product IDs against this account's supply list.
func supplyID(no string) uint {
	sum := sha256.Sum256([]byte(no))
	return uint(binary.BigEndian.Uint64(sum[:])>>12) + 1
}

func product16688(g map[string]any) (UpstreamProduct, error) {
	no := field16688(g, "goods_no")
	name := field16688(g, "name", "goods_name")
	price, err := decimal.NewFromString(field16688(g, "unit_price", "agent_price", "price"))
	if no == "" || name == "" || err != nil || !price.IsPositive() {
		return UpstreamProduct{}, errors.New("16688 incomplete product or price")
	}
	n, err := strconv.Atoi(field16688(g, "available_quantity"))
	if err != nil || n < 0 {
		n = 0
	}
	method := field16688(g, "delivery_method")
	active := field16688(g, "status") != "0" && (method == "1" || method == "2")
	if !active {
		n = 0
	}
	status := "in_stock"
	if n == 0 {
		status = "out_of_stock"
	} else if n <= 20 {
		status = "low_stock"
	}
	id := supplyID(no)
	localized := func(v string) jsonmap.JSON { return jsonmap.JSON{"zh-CN": v, "zh-TW": v, "en-US": v} }
	minimum, _ := strconv.Atoi(field16688(g, "limit_quantity"))
	maximum := 0
	if field16688(g, "delivery_method") == "2" {
		minimum = 1
		maximum = 1
	}
	p := UpstreamProduct{
		goodsNo: no, ID: id, CategoryID: 1, Slug: fmt.Sprintf("supply-16688-%d", id),
		MinPurchaseQuantity: max(0, minimum), MaxPurchaseQuantity: maximum,
		Title: localized(name), Content: localized(field16688(g, "description")),
		Currency: "CNY", PriceAmount: price.String(), IsActive: active, FulfillmentType: "auto",
		SKUs: []UpstreamSKU{{ID: id, SKUCode: "DEFAULT", PriceAmount: price.String(),
			StockStatus: status, StockQuantity: n, IsActive: active, SpecValues: jsonmap.JSON{}}},
	}
	if image := field16688(g, "image"); image != "" {
		p.Images = []string{image}
	}
	return p, nil
}

// Cache only the mapping, never price, availability or credentials. All connections
// still validate the goods number and source with their own signed detail request.
var supplyNumbers = struct {
	sync.RWMutex
	values map[uint]string
}{values: make(map[uint]string)}

func rememberSupplyNumbers(rows []map[string]any) {
	supplyNumbers.Lock()
	defer supplyNumbers.Unlock()
	for _, row := range rows {
		no := field16688(row, "goods_no")
		if len(no) > 128 {
			continue
		}
		if len(supplyNumbers.values) >= 20000 {
			clear(supplyNumbers.values)
		}
		supplyNumbers.values[supplyID(no)] = no
	}
}
func (a *supply16688) page(ctx context.Context, page, size int) ([]map[string]any, int, error) {
	data, err := a.call(ctx, "goods/list", map[string]any{"source": "supply", "page_no": page, "page_size": size})
	if err != nil {
		return nil, 0, err
	}
	list, ok := data["list"].([]any)
	if !ok {
		list, ok = data["items"].([]any)
	}
	total, err := strconv.Atoi(field16688(data, "total", "total_count"))
	if !ok || err != nil || total < len(list) {
		return nil, 0, errors.New("16688 invalid supply pagination")
	}
	rows := make([]map[string]any, 0, len(list))
	for _, raw := range list {
		row, ok := raw.(map[string]any)
		if !ok || field16688(row, "goods_no") == "" || field16688(row, "source") != "supply" {
			return nil, 0, errors.New("16688 unexpected supply item")
		}
		rows = append(rows, row)
	}
	rememberSupplyNumbers(rows)
	return rows, total, nil
}

func (a *supply16688) ListProducts(ctx context.Context, o ListProductsOpts) (*ProductListResult, error) {
	page, size := max(o.Page, 1), o.PageSize
	if size < 1 {
		size = 20
	}
	size = min(size, 100)
	res := &ProductListResult{Page: page, PageSize: size, Items: []UpstreamProduct{}}
	if o.CategoryID > 1 {
		return res, nil
	}
	rows, total, err := a.page(ctx, page, size)
	if err != nil {
		return nil, err
	}
	res.Total = total
	for _, g := range rows {
		product, err := product16688(g)
		if err != nil {
			return nil, err
		}
		res.Items = append(res.Items, product)
	}
	return res, nil
}

func (a *supply16688) goodsNumber(ctx context.Context, id uint) (string, error) {
	supplyNumbers.RLock()
	cached := supplyNumbers.values[id]
	supplyNumbers.RUnlock()
	if cached != "" {
		return cached, nil
	}
	for page := 1; page <= 1000; page++ {
		rows, total, err := a.page(ctx, page, 100)
		if err != nil {
			return "", err
		}
		for _, g := range rows {
			no := field16688(g, "goods_no")
			if supplyID(no) == id {
				return no, nil
			}
		}
		if page*100 >= total || len(rows) == 0 {
			break
		}
	}
	return "", ErrUpstreamProductUnavailable
}

func (a *supply16688) GetProduct(ctx context.Context, id uint) (*UpstreamProduct, error) {
	no, err := a.goodsNumber(ctx, id)
	if err != nil {
		return nil, err
	}
	g, err := a.call(ctx, "goods/detail", map[string]any{"goods_no": no})
	if err != nil {
		return nil, err
	}
	method := field16688(g, "delivery_method")
	if (method != "1" && method != "2") || field16688(g, "goods_no") != no || field16688(g, "source") != "supply" {
		return nil, ErrUpstreamProductUnavailable
	}
	p, err := product16688(g)
	if err != nil {
		return nil, err
	}
	return &p, nil
}
