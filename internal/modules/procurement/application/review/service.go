package review

import (
	"strings"
	"time"

	"github.com/dujiao-next/internal/constants"
	"github.com/dujiao-next/internal/logger"
	procurementcontract "github.com/dujiao-next/internal/modules/procurement/contract"
	procurementdomain "github.com/dujiao-next/internal/modules/procurement/domain"
)

type Service struct {
	Repository procurementcontract.Repository
	Orders     procurementcontract.OrderRepository
	Deliver    func(uint, string, *procurementcontract.Fulfillment) error
	Notify     func(*procurementdomain.Order, string)
}

// ResolveReview never submits a purchase. A separate, explicit retry is required
// after confirming that the supplier has no purchase or debit for this order.
func (s *Service) ResolveReview(id uint, action, payload string) error {
	o, err := s.Repository.GetByID(id)
	if err != nil {
		return err
	}
	if o == nil {
		return procurementcontract.ErrNotFound
	}
	if o.Connection == nil || o.Connection.Protocol != constants.ConnectionProtocol16688 {
		return procurementcontract.ErrStatusInvalid
	}
	local, err := s.Orders.GetByID(o.LocalOrderID)
	if err != nil {
		return err
	}
	if local == nil || len(local.Items) != 1 || local.Items[0].Quantity < 1 || local.RefundedAmount.IsPositive() {
		return procurementcontract.ErrStatusInvalid
	}
	if o.Status == "manual_delivery" && action == "resume" && o.UpstreamPayload != "" {
		return s.finishManual(o.ID, o.UpstreamPayload)
	}
	if o.Status != "review" || (local.Status != constants.OrderStatusPaid && local.Status != constants.OrderStatusFulfilling) {
		return procurementcontract.ErrStatusInvalid
	}
	// The submit worker claims the row before the 30 second network operation.
	if o.UpstreamOrderNo == "" && time.Since(o.UpdatedAt) < 2*time.Minute {
		return procurementcontract.ErrStatusInvalid
	}
	updates := map[string]any{"updated_at": time.Now(), "error_message": ""}
	next := "manual_delivery"
	switch action {
	case "not_charged":
		if o.UpstreamOrderNo != "" || o.UpstreamOrderID != 0 || payload != "" {
			return procurementcontract.ErrStatusInvalid
		}
		next = constants.ProcurementStatusRejected
	case "deliver":
		payload = strings.TrimSpace(strings.ReplaceAll(payload, "\r\n", "\n"))
		if payload == "" || len(payload) > 65536 || s.Deliver == nil {
			return procurementcontract.ErrStatusInvalid
		}
		if local.Items[0].Quantity > 1 {
			lines := strings.Split(payload, "\n")
			if len(lines) != local.Items[0].Quantity {
				return procurementcontract.ErrStatusInvalid
			}
			seen := map[string]bool{}
			for _, line := range lines {
				code := strings.TrimSpace(line)
				if code == "" || seen[code] {
					return procurementcontract.ErrStatusInvalid
				}
				seen[code] = true
			}
		}
		updates["upstream_payload"] = payload
	default:
		return procurementcontract.ErrStatusInvalid
	}
	ok, err := s.Repository.UpdateStatus(id, "review", next, updates)
	if err != nil {
		return err
	}
	if !ok {
		return procurementcontract.ErrStatusInvalid
	}
	logger.Infow("procurement_review_resolved", "procurement_order_id", id, "action", action)
	if next == constants.ProcurementStatusRejected {
		return nil
	}
	return s.finishManual(id, payload)
}

func (s *Service) finishManual(id uint, payload string) error {
	if s.Deliver == nil {
		return procurementcontract.ErrStatusInvalid
	}
	return s.Deliver(id, "delivered", &procurementcontract.Fulfillment{Type: "auto", Status: "delivered", Payload: payload})
}

// A mismatched card count never reaches the delivery callback.
func (s *Service) CheckSupplyDelivery(order *procurementdomain.Order, detail *procurementcontract.UpstreamOrder) (bool, error) {
	if detail.DeliveryUnits == 0 {
		return false, nil
	}
	local, err := s.Orders.GetByID(order.LocalOrderID)
	if err != nil {
		return true, err
	}
	if local != nil && len(local.Items) == 1 && detail.DeliveryUnits > 0 && local.Items[0].Quantity == detail.DeliveryUnits {
		return false, nil
	}
	msg := "16688: delivery incomplete or duplicate, verify cards before delivery"
	ok, err := s.Repository.UpdateStatus(order.ID, constants.ProcurementStatusAccepted, "review", map[string]any{"updated_at": time.Now(), "error_message": msg})
	if ok && s.Notify != nil {
		s.Notify(order, msg)
	}
	return true, err
}
