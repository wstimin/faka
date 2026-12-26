package integrationtest

import (
	"errors"
	"strconv"
	"testing"

	cardsecretdomain "github.com/dujiao-next/internal/modules/cardsecret/domain"
	fulfillmentdomain "github.com/dujiao-next/internal/modules/fulfillment/domain"
	orderdomain "github.com/dujiao-next/internal/modules/order/domain"
	paymentgormstore "github.com/dujiao-next/internal/modules/payment/infrastructure/gormstore"

	cardsecretgormstore "github.com/dujiao-next/internal/modules/cardsecret/infrastructure/gormstore"
	memberleveldomain "github.com/dujiao-next/internal/modules/memberlevel/domain"

	mappingdomain "github.com/dujiao-next/internal/modules/catalog/mapping/domain"

	catalogproductbootstrap "github.com/dujiao-next/internal/bootstrap/catalogproduct"
	productcontract "github.com/dujiao-next/internal/modules/catalog/product/contract"
	productdomain "github.com/dujiao-next/internal/modules/catalog/product/domain"
	ordergormstore "github.com/dujiao-next/internal/modules/order/infrastructure/gormstore"

	categorydomain "github.com/dujiao-next/internal/modules/catalog/category/domain"

	productgormstore "github.com/dujiao-next/internal/modules/catalog/product/store/gormstore"

	"github.com/dujiao-next/internal/constants"
	cartdomain "github.com/dujiao-next/internal/modules/cart/domain"
	cartgormstore "github.com/dujiao-next/internal/modules/cart/infrastructure/gormstore"
	categorygormstore "github.com/dujiao-next/internal/modules/catalog/category/infrastructure/gormstore"
	"github.com/dujiao-next/internal/shared/jsonmap"
	"github.com/dujiao-next/internal/shared/money"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

func TestProductServiceQuickUpdateRejectsActivationWithoutCategory(t *testing.T) {
	svc, db := newProductServiceForTest(t)

	product := productdomain.Product{
		CategoryID:      0,
		Slug:            "uncategorized-imported-product",
		TitleJSON:       jsonmap.JSON{"zh-CN": "uncategorized-imported-product"},
		PriceAmount:     money.FromDecimal(decimal.NewFromInt(10)),
		FulfillmentType: constants.FulfillmentTypeUpstream,
		IsMapped:        true,
		IsActive:        false,
	}
	if err := db.Create(&product).Error; err != nil {
		t.Fatalf("create uncategorized product failed: %v", err)
	}

	_, err := svc.Admin.QuickUpdate(strconv.FormatUint(uint64(product.ID), 10), map[string]interface{}{"is_active": true})
	if err != productcontract.ErrProductCategoryInvalid {
		t.Fatalf("expected productcontract.ErrProductCategoryInvalid, got %v", err)
	}

	var got productdomain.Product
	if err := db.First(&got, product.ID).Error; err != nil {
		t.Fatalf("reload product failed: %v", err)
	}
	if got.IsActive {
		t.Fatalf("expected product to remain inactive")
	}
}

func TestProductServiceDeleteCascade(t *testing.T) {
	svc, db := newProductServiceForTest(t)

	// 创建分类
	cat := categorydomain.Category{Slug: "test-cat", NameJSON: jsonmap.JSON{"zh-CN": "test"}}
	if err := db.Create(&cat).Error; err != nil {
		t.Fatalf("create category: %v", err)
	}

	// 创建商品
	product := productdomain.Product{
		CategoryID:      cat.ID,
		Slug:            "test-product",
		TitleJSON:       jsonmap.JSON{"zh-CN": "test-product"},
		PriceAmount:     money.FromDecimal(decimal.NewFromInt(10)),
		FulfillmentType: constants.FulfillmentTypeManual,
		IsActive:        true,
	}
	if err := db.Create(&product).Error; err != nil {
		t.Fatalf("create product: %v", err)
	}
	productID := strconv.FormatUint(uint64(product.ID), 10)

	// 创建关联 SKU
	sku := productdomain.ProductSKU{
		ProductID:   product.ID,
		SKUCode:     "DEFAULT",
		PriceAmount: money.FromDecimal(decimal.NewFromInt(10)),
		IsActive:    true,
	}
	if err := db.Create(&sku).Error; err != nil {
		t.Fatalf("create sku: %v", err)
	}

	// 创建会员等级价格
	mlp := memberleveldomain.MemberLevelPrice{
		ProductID:     product.ID,
		SKUID:         sku.ID,
		MemberLevelID: 1,
		PriceAmount:   money.FromDecimal(decimal.NewFromInt(8)),
	}
	if err := db.Create(&mlp).Error; err != nil {
		t.Fatalf("create member level price: %v", err)
	}

	exclusive := memberleveldomain.UserProductPrice{
		UserID: 42, ProductID: product.ID, SKUID: sku.ID, DiscountRate: money.FromDecimal(decimal.NewFromInt(80)),
	}
	if err := db.Create(&exclusive).Error; err != nil {
		t.Fatal(err)
	}

	// 创建购物车项
	cart := cartdomain.Item{
		UserID:          1,
		ProductID:       product.ID,
		SKUID:           sku.ID,
		Quantity:        1,
		FulfillmentType: constants.FulfillmentTypeManual,
	}
	if err := db.Create(&cart).Error; err != nil {
		t.Fatalf("create cart item: %v", err)
	}

	// 创建商品映射
	pm := mappingdomain.Mapping{
		ConnectionID:      1,
		LocalProductID:    product.ID,
		UpstreamProductID: 100,
	}
	if err := db.Create(&pm).Error; err != nil {
		t.Fatalf("create product mapping: %v", err)
	}

	// 创建 SKU 映射
	sm := mappingdomain.SKUMapping{
		ProductMappingID: pm.ID,
		LocalSKUID:       sku.ID,
		UpstreamSKUID:    200,
	}
	if err := db.Create(&sm).Error; err != nil {
		t.Fatalf("create sku mapping: %v", err)
	}

	if err := db.AutoMigrate(&fulfillmentdomain.Fulfillment{}); err != nil {
		t.Fatal(err)
	}
	orders := ordergormstore.New(db, "test-guest-credential-secret-with-32-bytes")
	order := orderdomain.Order{OrderNo: "archive-1", UserID: 42, Status: constants.OrderStatusPaid}
	if err := orders.Create(&order, []orderdomain.OrderItem{{ProductID: product.ID, SKUID: sku.ID, TitleJSON: product.TitleJSON, Quantity: 1}}); err != nil {
		t.Fatal(err)
	}
	if err := svc.Admin.Delete(productID); !errors.Is(err, productcontract.ErrProductHasOrderRecord) {
		t.Fatalf("paid order must block recycling: %v", err)
	}
	if err := db.Model(&order).Update("status", constants.OrderStatusCompleted).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&fulfillmentdomain.Fulfillment{OrderID: order.ID, Payload: "delivery-1"}).Error; err != nil {
		t.Fatal(err)
	}
	insertCardSecrets(t, db, product.ID, sku.ID, cardsecretdomain.StatusUsed, 1)
	insertCardSecrets(t, db, product.ID, sku.ID, cardsecretdomain.StatusAvailable, 1)
	guest := orderdomain.Order{OrderNo: "archive-guest", GuestEmail: "guest@example.com", GuestPassword: "test-only", Status: constants.OrderStatusDelivered}
	if err := orders.Create(&guest, []orderdomain.OrderItem{{ProductID: product.ID, SKUID: sku.ID, TitleJSON: product.TitleJSON, Quantity: 1}}); err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&fulfillmentdomain.Fulfillment{OrderID: guest.ID, Payload: "guest-delivery"}).Error; err != nil {
		t.Fatal(err)
	}
	// 执行删除
	if err := svc.Admin.Delete(productID); err != nil {
		t.Fatalf("delete product: %v", err)
	}

	assertProductRelationCount(t, db, &productdomain.ProductSKU{}, "product_id = ? AND deleted_at IS NULL", product.ID, 1)
	assertProductRelationCount(t, db, &memberleveldomain.MemberLevelPrice{}, "product_id = ? AND deleted_at IS NULL", product.ID, 1)
	assertProductRelationCount(t, db, &cardsecretdomain.Secret{}, "product_id = ? AND deleted_at IS NULL", product.ID, 2)
	assertProductRelationCount(t, db, &cartdomain.Item{}, "product_id = ? AND deleted_at IS NULL", product.ID, 0)
	assertProductRelationCount(t, db, &mappingdomain.Mapping{}, "local_product_id = ? AND deleted_at IS NULL", product.ID, 1)
	assertProductRelationCount(t, db, &mappingdomain.SKUMapping{}, "product_mapping_id = ? AND deleted_at IS NULL", pm.ID, 1)
	guestHistory, err := orders.GetByOrderNoAndGuest(guest.OrderNo, guest.GuestEmail, "test-only")
	if err != nil || guestHistory == nil || len(guestHistory.Items) != 1 || guestHistory.Fulfillment == nil || guestHistory.Fulfillment.Payload != "guest-delivery" {
		t.Fatalf("guest delivery unavailable: %v", err)
	}
	history, err := orders.GetByIDAndUser(order.ID, 42)
	if err != nil || history == nil || len(history.Items) != 1 || history.Items[0].ProductID != product.ID || history.Fulfillment == nil || history.Fulfillment.Payload != "delivery-1" {
		t.Fatalf("missing history or delivery: %+v %v", history, err)
	}
	repo := productgormstore.NewProductStore(db)
	for _, filter := range []productcontract.ListFilter{{}, {OnlyActive: true}, {OnlyActive: true, InTrash: true}} {
		if _, n, err := repo.List(filter); err != nil || n != 0 {
			t.Fatalf("visible after delete: %d %v", n, err)
		}
	}
	if rows, n, err := repo.List(productcontract.ListFilter{InTrash: true}); err != nil || n != 1 || len(rows) != 1 || rows[0].IsActive {
		t.Fatalf("trash: %d %v", n, err)
	}
	if err := repo.Update(&product); !errors.Is(err, productcontract.ErrNotFound) {
		t.Fatalf("stale update: %v", err)
	}
	// 验证商品本身已被软删除
	var productCount int64
	db.Model(&productdomain.Product{}).Where("id = ? AND deleted_at IS NULL", product.ID).Count(&productCount)
	if productCount != 0 {
		t.Errorf("expected product to be soft-deleted, but still found %d", productCount)
	}
	var deletedProduct productdomain.Product
	if err := db.Where("id = ? AND deleted_at IS NOT NULL", product.ID).First(&deletedProduct).Error; err != nil {
		t.Fatalf("expected soft-deleted product row to remain persisted: %v", err)
	}
	if err := svc.Admin.Restore(productID); err != nil {
		t.Fatal(err)
	}
	var kept memberleveldomain.UserProductPrice
	if err := db.Where("deleted_at IS NULL").First(&kept, exclusive.ID).Error; err != nil || kept.SKUID != sku.ID || kept.UserID != 42 || kept.DiscountRate.String() != exclusive.DiscountRate.String() {
		t.Fatalf("exclusive price missing after restore: %+v %v", kept, err)
	}
	restored, err := repo.GetAdminByID(productID)
	if err != nil || restored == nil || restored.IsActive || restored.InTrash || len(restored.SKUs) != 1 {
		t.Fatalf("bad restore: %+v %v", restored, err)
	}
	if err := db.Model(&productdomain.Product{}).Where("id = ?", product.ID).Update("deleted_at", db.NowFunc()).Error; err != nil {
		t.Fatal(err)
	}
	if _, n, err := repo.List(productcontract.ListFilter{InTrash: true}); err != nil || n != 0 {
		t.Fatalf("legacy product should not be recoverable: %d %v", n, err)
	}
	if err := svc.Admin.Restore(productID); !errors.Is(err, productcontract.ErrNotFound) {
		t.Fatalf("legacy restore: %v", err)
	}
}

func TestProductServiceDeleteRollsBackCascadeWhenProductDeleteFails(t *testing.T) {
	_, db := newProductServiceForTest(t)
	deleteFailure := errors.New("delete product failed")
	baseProductStore := productgormstore.NewProductStore(db)
	productRepo := &failingProductDeleteRepository{
		Repository:  baseProductStore,
		transaction: baseProductStore.Transaction,
		binder:      baseProductStore.BindTx,
		err:         deleteFailure,
	}
	service := catalogproductbootstrap.New(catalogproductbootstrap.Dependencies{
		Products:        productRepo,
		SKUs:            productgormstore.NewSKUStore(db),
		CardSecrets:     cardsecretgormstore.New(db),
		Categories:      categorygormstore.NewCategoryStore(db),
		Carts:           cartgormstore.New(db),
		Orders:          ordergormstore.New(db, "test-guest-credential-secret-with-32-bytes"),
		PaymentChannels: paymentgormstore.NewChannelStore(db),
	})

	product := productdomain.Product{
		CategoryID:      1,
		Slug:            "rollback-product-delete",
		TitleJSON:       jsonmap.JSON{"zh-CN": "rollback-product-delete"},
		PriceAmount:     money.FromDecimal(decimal.NewFromInt(10)),
		FulfillmentType: constants.FulfillmentTypeManual,
		IsActive:        true,
	}
	if err := db.Create(&product).Error; err != nil {
		t.Fatalf("create product failed: %v", err)
	}
	sku := productdomain.ProductSKU{
		ProductID:   product.ID,
		SKUCode:     productdomain.DefaultSKUCode,
		PriceAmount: money.FromDecimal(decimal.NewFromInt(10)),
		IsActive:    true,
	}
	if err := db.Create(&sku).Error; err != nil {
		t.Fatalf("create sku failed: %v", err)
	}
	cart := cartdomain.Item{
		UserID:          1,
		ProductID:       product.ID,
		SKUID:           sku.ID,
		Quantity:        1,
		FulfillmentType: constants.FulfillmentTypeManual,
	}
	if err := db.Create(&cart).Error; err != nil {
		t.Fatalf("create cart item failed: %v", err)
	}
	mapping := mappingdomain.Mapping{
		ConnectionID:      1,
		LocalProductID:    product.ID,
		UpstreamProductID: 99,
	}
	if err := db.Create(&mapping).Error; err != nil {
		t.Fatalf("create product mapping failed: %v", err)
	}

	err := service.Admin.Delete(strconv.FormatUint(uint64(product.ID), 10))
	if !errors.Is(err, deleteFailure) {
		t.Fatalf("expected injected delete failure, got %v", err)
	}

	assertProductRelationCount(t, db, &productdomain.Product{}, "id = ?", product.ID, 1)
	assertProductRelationCount(t, db, &productdomain.ProductSKU{}, "product_id = ?", product.ID, 1)
	assertProductRelationCount(t, db, &cartdomain.Item{}, "product_id = ? AND deleted_at IS NULL", product.ID, 1)
	assertProductRelationCount(t, db, &mappingdomain.Mapping{}, "local_product_id = ?", product.ID, 1)
}

type failingProductDeleteRepository struct {
	productcontract.Repository
	transaction func(func(*gorm.DB) error) error
	binder      func(*gorm.DB) productcontract.Repository
	err         error
}

func (repo *failingProductDeleteRepository) Delete(string) error {
	return repo.err
}

func (repo *failingProductDeleteRepository) Transaction(fn func(*gorm.DB) error) error {
	return repo.transaction(fn)
}

func (repo *failingProductDeleteRepository) BindTx(tx *gorm.DB) productcontract.Repository {
	return &failingProductDeleteRepository{
		Repository: repo.binder(tx),
		err:        repo.err,
	}
}

func assertProductRelationCount(t *testing.T, db *gorm.DB, model interface{}, query string, arg interface{}, expected int64) {
	t.Helper()
	var count int64
	if err := db.Model(model).Where(query, arg).Count(&count).Error; err != nil {
		t.Fatalf("count product relation failed: %v", err)
	}
	if count != expected {
		t.Fatalf("expected relation count %d after rollback, got %d", expected, count)
	}
}
