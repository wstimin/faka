package review

import (
	"errors"
	"testing"
	"time"

	"github.com/dujiao-next/internal/constants"
	c "github.com/dujiao-next/internal/modules/procurement/contract"
	d "github.com/dujiao-next/internal/modules/procurement/domain"
	site "github.com/dujiao-next/internal/modules/siteconnection/domain"
)

type reviewRows struct {
	c.Repository
	order d.Order
}

func (r *reviewRows) GetByID(uint) (*d.Order, error) { o := r.order; return &o, nil }
func (r *reviewRows) UpdateStatus(id uint, from, to string, u map[string]any) (bool, error) {
	if r.order.Status != from {
		return false, nil
	}
	r.order.Status = to
	if p, ok := u["upstream_payload"].(string); ok {
		r.order.UpstreamPayload = p
	}
	return true, nil
}

type localRows struct{ c.OrderRepository }

func (localRows) GetByID(uint) (*d.LocalOrder, error) {
	return &d.LocalOrder{Status: constants.OrderStatusPaid, Items: []d.LocalOrderItem{{Quantity: 2}}}, nil
}
func TestReviewDelivery(t *testing.T) {
	repo := &reviewRows{order: d.Order{ID: 1, Status: "accepted", Connection: &site.Connection{Protocol: "16688"}, UpstreamOrderNo: "TX1"}}
	s := Service{Repository: repo, Orders: localRows{}}
	for _, n := range []int{0, 2} {
		if blocked, err := s.CheckSupplyDelivery(&repo.order, &c.UpstreamOrder{DeliveryUnits: n}); err != nil || blocked {
			t.Fatal(n, err)
		}
	}
	for _, n := range []int{-1, 1, 3} {
		repo.order.Status = "accepted"
		if blocked, err := s.CheckSupplyDelivery(&repo.order, &c.UpstreamOrder{DeliveryUnits: n}); err != nil || !blocked || repo.order.Status != "review" {
			t.Fatal(n, err)
		}
	}
	calls := 0
	s.Deliver = func(id uint, status string, f *c.Fulfillment) error {
		calls++
		if id != 1 || status != "delivered" || f.Payload != "A\nB" {
			t.Fatal("wrong delivery")
		}
		if calls == 1 {
			return errors.New("interrupted")
		}
		repo.order.Status = "fulfilled"
		return nil
	}
	if s.ResolveReview(1, "not_charged", "") == nil {
		t.Fatal("must not unlock a charged order")
	}
	for _, v := range []string{"", "A", "A\nA", "A\nB\nC"} {
		if s.ResolveReview(1, "deliver", v) == nil {
			t.Fatal("invalid codes accepted")
		}
	}
	if s.ResolveReview(1, "deliver", "A\r\nB") == nil || calls != 1 || repo.order.Status != "manual_delivery" {
		t.Fatal("missing saved delivery")
	}
	if s.ResolveReview(1, "resume", "") != nil || calls != 2 {
		t.Fatal("cannot resume")
	}
	if s.ResolveReview(1, "resume", "") == nil || calls != 2 {
		t.Fatal("duplicate delivery")
	}
}
func TestReviewNoDebit(t *testing.T) {
	repo := &reviewRows{order: d.Order{ID: 1, Status: "review", UpdatedAt: time.Now(), Connection: &site.Connection{Protocol: "16688"}}}
	s := Service{Repository: repo, Orders: localRows{}}
	if s.ResolveReview(1, "not_charged", "") == nil {
		t.Fatal("in-flight request must stay locked")
	}
	repo.order.UpdatedAt = time.Now().Add(-3 * time.Minute)
	if s.ResolveReview(1, "not_charged", "") != nil || repo.order.Status != "rejected" {
		t.Fatal(repo.order.Status)
	}
	if s.ResolveReview(1, "not_charged", "") == nil {
		t.Fatal("already reconciled")
	}
}
