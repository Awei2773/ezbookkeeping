package services

import (
	"strconv"
	"strings"

	"github.com/mayswind/ezbookkeeping/pkg/models"
	rc "github.com/mayswind/ezbookkeeping/pkg/reconciliation"
)

func eventAccountSet(event *models.ReconciliationPreviewEvent) map[int64]bool {
	result := make(map[int64]bool)
	if event == nil {
		return result
	}
	if id, err := strconv.ParseInt(event.AccountId, 10, 64); err == nil && id > 0 {
		result[id] = true
	}
	for _, component := range event.Components {
		if component == nil {
			continue
		}
		if id, err := strconv.ParseInt(component.AccountId, 10, 64); err == nil && id > 0 {
			result[id] = true
		}
	}
	return result
}

func eventSharesAccount(left *models.ReconciliationPreviewEvent, right *models.ReconciliationPreviewEvent) bool {
	leftAccounts := eventAccountSet(left)
	for accountId := range eventAccountSet(right) {
		if leftAccounts[accountId] {
			return true
		}
	}
	return false
}

func refundReviewItemFor(s *ReconciliationService, event *models.ReconciliationPreviewEvent, row *rc.ParsedRow, batchId string, now int64, reason string) *models.ReconciliationReviewItem {
	item := &models.ReconciliationReviewItem{
		ItemRowId:       s.generateId("review"),
		Uid:             0,
		EventId:         event.EventId,
		BatchId:         batchId,
		EventIndex:      event.Index,
		Kind:            "todo",
		Name:            event.Name,
		Description:     event.Description,
		Reason:          reason,
		SourceKind:      event.Source,
		AccountId:       parseAccountIdNoError(event.AccountId),
		Amount:          event.Amount,
		BookDay:         row.BookDay,
		BillAmount:      event.Amount,
		Pending:         true,
		CreatedUnixTime: now,
		UpdatedUnixTime: now,
	}
	return item
}

type refundOriginalCandidate struct {
	eventId  string
	amount   int64
	ready    bool
	refunded bool
}

func (s *ReconciliationService) resolveRefundDependencies(uid int64, events []*models.ReconciliationPreviewEvent, eventRows []*rowsWithFile, postings []*models.ReconciliationPostedEvent, batchId string, now int64) []*models.ReconciliationReviewItem {
	externalToIndex := make(map[string]int)
	postedByExternal := make(map[string]*models.ReconciliationPostedEvent)
	postedByEvent := make(map[string]*models.ReconciliationPostedEvent)
	usedRefunds := make(map[string]int64)
	for index, event := range events {
		if event == nil || index >= len(eventRows) || eventRows[index] == nil || eventRows[index].Row == nil {
			continue
		}
		row := eventRows[index].Row
		if !row.IsRefund && row.ExternalId != "" && event.Group != rc.GroupIgnore && event.Group != rc.GroupQuestion {
			externalToIndex[row.ExternalId] = index
		}
	}
	for _, posting := range postings {
		if posting == nil || !isActivePosting(posting) {
			continue
		}
		if posting.ExternalId != "" {
			postedByExternal[posting.ExternalId] = posting
		}
		postedByEvent[posting.EventId] = posting
		if posting.RefundOfEventId != "" {
			usedRefunds[posting.RefundOfEventId] += absMinor(posting.Amount)
		}
	}
	reviewItems := make([]*models.ReconciliationReviewItem, 0)
	batchUsedRefunds := make(map[string]int64)

	markQuestion := func(event *models.ReconciliationPreviewEvent, row *rc.ParsedRow, reason string, reasonCode string) {
		event.Group = rc.GroupQuestion
		event.Selectable = false
		event.Reason = reason
		event.DependsOn = ""
		event.DependencyReady = false
		item := refundReviewItemFor(s, event, row, batchId, now, reason)
		item.Uid = uid
		if reasonCode != "" {
			item.Reason = reason + " (" + reasonCode + ")"
		}
		reviewItems = append(reviewItems, item)
	}

	for index, event := range events {
		if event == nil || index >= len(eventRows) || eventRows[index] == nil || eventRows[index].Row == nil {
			continue
		}
		row := eventRows[index].Row
		if !row.IsRefund || event.Group != rc.GroupNew {
			continue
		}
		var candidate *refundOriginalCandidate
		ambiguousReason := ""
		needsOriginalName := strings.TrimSpace(row.Name) == ""
		if event.RelatedExternalId != "" {
			if originalIndex, exists := externalToIndex[event.RelatedExternalId]; exists {
				originalEvent := events[originalIndex]
				originalRow := eventRows[originalIndex].Row
				if originalRow.IsRefund {
					ambiguousReason = "退款关联的交易本身是退款，需人工确认"
				} else if originalEvent.Group != rc.GroupNew && originalEvent.Group != rc.GroupMerge || !originalEvent.Selectable {
					ambiguousReason = "原交易未就绪或不可提交"
				} else {
					candidate = &refundOriginalCandidate{eventId: originalEvent.EventId, amount: originalEvent.Amount, ready: true}
				}
			} else if posting, exists := postedByExternal[event.RelatedExternalId]; exists {
				candidate = &refundOriginalCandidate{eventId: posting.EventId, amount: posting.Amount, ready: true}
			} else {
				ambiguousReason = "退款关联的原交易不存在"
			}
		} else {
			batchCandidates := make([]*refundOriginalCandidate, 0)
			for otherIndex, otherEvent := range events {
				if otherIndex == index || otherEvent == nil || otherEvent.Amount >= 0 || !otherEvent.Selectable {
					continue
				}
				if otherIndex >= len(eventRows) || eventRows[otherIndex] == nil || eventRows[otherIndex].Row == nil || eventRows[otherIndex].Row.IsRefund {
					continue
				}
				if !eventSharesAccount(otherEvent, event) {
					continue
				}
				if otherEvent.Time > event.Time {
					continue
				}
				otherRow := eventRows[otherIndex].Row
				refundedStatus := strings.Contains(otherRow.Status, "退") || strings.Contains(strings.ToLower(otherRow.Status), "refund")
				if needsOriginalName {
					if otherEvent.Source != event.Source || strings.TrimSpace(otherEvent.Name) == "" {
						continue
					}
					if absMinor(otherEvent.Amount) != absMinor(event.Amount) {
						continue
					}
					if event.Time-otherEvent.Time > 45*24*60*60 {
						continue
					}
				} else {
					if absMinor(otherEvent.Amount) < absMinor(event.Amount) {
						continue
					}
					if !rc.MerchantsSimilar(eventDisplayText(otherEvent), eventDisplayText(event)) {
						continue
					}
				}
				batchCandidates = append(batchCandidates, &refundOriginalCandidate{eventId: otherEvent.EventId, amount: otherEvent.Amount, ready: true, refunded: refundedStatus})
			}
			if needsOriginalName && len(batchCandidates) > 1 {
				returned := make([]*refundOriginalCandidate, 0)
				for _, candidateItem := range batchCandidates {
					if candidateItem.refunded {
						returned = append(returned, candidateItem)
					}
				}
				if len(returned) == 1 {
					batchCandidates = returned
				}
			}
			if len(batchCandidates) == 1 {
				candidate = batchCandidates[0]
			} else if len(batchCandidates) > 1 {
				ambiguousReason = "退款存在多个候选原交易，需人工裁决"
			} else {
				postedCandidates := make([]*refundOriginalCandidate, 0)
				for _, posting := range postings {
					if posting == nil || !isActivePosting(posting) || posting.Amount >= 0 || posting.RefundOfEventId != "" {
						continue
					}
					if posting.AccountId <= 0 || !eventAccountSet(event)[posting.AccountId] {
						continue
					}
					if posting.TransactionTime > event.Time {
						continue
					}
					if needsOriginalName {
						if posting.SourceKind != event.Source || strings.TrimSpace(posting.Name) == "" {
							continue
						}
						if absMinor(posting.Amount) != absMinor(event.Amount) {
							continue
						}
						if event.Time-posting.TransactionTime > 45*24*60*60 {
							continue
						}
					} else {
						if absMinor(posting.Amount) < absMinor(event.Amount) {
							continue
						}
						if !rc.MerchantsSimilar(postingDisplayText(posting), eventDisplayText(event)) {
							continue
						}
					}
					postedCandidates = append(postedCandidates, &refundOriginalCandidate{eventId: posting.EventId, amount: posting.Amount, ready: true})
				}
				if len(postedCandidates) == 1 {
					candidate = postedCandidates[0]
				} else if len(postedCandidates) > 1 {
					ambiguousReason = "退款存在多个候选原交易，需人工裁决"
				} else {
					ambiguousReason = "退款未找到原交易，需人工确认"
				}
			}
		}
		if ambiguousReason != "" || candidate == nil {
			markQuestion(event, row, ambiguousReason, "")
			continue
		}
		if candidate.amount >= 0 {
			markQuestion(event, row, "退款原交易不是支出事件，需人工确认", "")
			continue
		}
		limit := absMinor(candidate.amount)
		refundAmount := absMinor(event.Amount)
		if refundAmount > limit {
			markQuestion(event, row, "退款金额超过原交易金额", "")
			continue
		}
		used := usedRefunds[candidate.eventId] + batchUsedRefunds[candidate.eventId]
		if used+refundAmount > limit {
			markQuestion(event, row, "累计退款超过原交易金额", "")
			continue
		}
		batchUsedRefunds[candidate.eventId] += refundAmount
		event.DependsOn = candidate.eventId
		event.DependencyReady = candidate.ready
		if _, exists := postedByEvent[candidate.eventId]; exists {
			event.DependencyReady = true
		}
	}
	return reviewItems
}

func eventDisplayText(event *models.ReconciliationPreviewEvent) string {
	if event == nil {
		return ""
	}
	name := strings.TrimSpace(event.Name)
	description := strings.TrimSpace(event.Description)
	if name == "" {
		return description
	}
	if description == "" || description == name {
		return name
	}
	return name + " " + description
}

func postingDisplayText(posting *models.ReconciliationPostedEvent) string {
	if posting == nil {
		return ""
	}
	name := strings.TrimSpace(posting.Name)
	description := strings.TrimSpace(posting.Description)
	if name == "" {
		return description
	}
	if description == "" || description == name {
		return name
	}
	return name + " " + description
}

func cleanRefundOriginalName(name string) string {
	name = strings.TrimSpace(name)
	name = strings.TrimPrefix(name, "发给")
	name = strings.TrimSpace(name)
	return name
}

// applyRefundDisplayNames gives refund events a readable title even when the source
// export writes "/" for the counterparty. Linked originals contribute their cleaned
// name; otherwise a source/type fallback is used.
func applyRefundDisplayNames(events []*models.ReconciliationPreviewEvent, eventRows []*rowsWithFile, postings []*models.ReconciliationPostedEvent) {
	eventById := make(map[string]*models.ReconciliationPreviewEvent, len(events))
	for _, event := range events {
		if event != nil {
			eventById[event.EventId] = event
		}
	}
	postingById := make(map[string]*models.ReconciliationPostedEvent, len(postings))
	for _, posting := range postings {
		if posting != nil && posting.EventId != "" {
			postingById[posting.EventId] = posting
		}
	}
	for index, event := range events {
		if event == nil || index >= len(eventRows) || eventRows[index] == nil || eventRows[index].Row == nil {
			continue
		}
		row := eventRows[index].Row
		if !row.IsRefund {
			continue
		}
		baseName := ""
		if event.DependsOn != "" {
			if original, exists := eventById[event.DependsOn]; exists && original != nil {
				baseName = cleanRefundOriginalName(original.Name)
			} else if posting, exists := postingById[event.DependsOn]; exists && posting != nil {
				baseName = cleanRefundOriginalName(posting.Name)
			}
		}
		if baseName == "" && strings.TrimSpace(row.Name) != "" {
			baseName = cleanRefundOriginalName(event.Name)
		}
		if baseName != "" {
			event.Name = "退款 · " + strings.TrimPrefix(baseName, "退款 · ")
		} else if strings.TrimSpace(event.Name) == "" {
			event.Name = rc.RefundFallbackName(row, event.Source)
		} else if !strings.HasPrefix(event.Name, "退款") {
			event.Name = rc.RefundFallbackName(row, event.Source)
		}
		if strings.TrimSpace(event.Description) == event.Name {
			event.Description = ""
		}
		for _, component := range event.Components {
			if component != nil {
				component.Description = event.Name
			}
		}
	}
}

func absMinor(value int64) int64 {
	if value < 0 {
		return -value
	}
	return value
}
