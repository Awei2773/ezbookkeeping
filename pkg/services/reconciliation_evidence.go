package services

import (
	"encoding/json"
	"strconv"
	"time"

	"github.com/mayswind/ezbookkeeping/pkg/models"
	rc "github.com/mayswind/ezbookkeeping/pkg/reconciliation"
)

type componentClaim struct {
	eventId   string
	accountId int64
	amount    int64
	date      string
}

func timeToCSTDate(unixSeconds int64) string {
	if unixSeconds <= 0 {
		return ""
	}
	return time.Unix(unixSeconds, 0).In(cstLocation).Format("2006-01-02")
}

func claimsFromEvent(event *models.ReconciliationPreviewEvent) []*componentClaim {
	if event == nil {
		return nil
	}
	date := timeToCSTDate(event.Time)
	claims := make([]*componentClaim, 0)
	for _, component := range event.Components {
		if component == nil {
			continue
		}
		accountId, err := strconv.ParseInt(component.AccountId, 10, 64)
		if err != nil || accountId <= 0 {
			continue
		}
		claims = append(claims, &componentClaim{
			eventId:   event.EventId,
			accountId: accountId,
			amount:    component.SourceAmount,
			date:      date,
		})
	}
	if len(claims) == 0 {
		accountId, err := strconv.ParseInt(event.AccountId, 10, 64)
		if err == nil && accountId > 0 {
			claims = append(claims, &componentClaim{
				eventId:   event.EventId,
				accountId: accountId,
				amount:    event.Amount,
				date:      date,
			})
		}
	}
	return claims
}

// resolveComponentEvidence suppresses a bank/card row when the same funding
// component is or will be posted by a platform order, preventing double posting.
func (s *ReconciliationService) resolveComponentEvidence(uid int64, events []*models.ReconciliationPreviewEvent, eventRows []*rowsWithFile, postings []*models.ReconciliationPostedEvent, batchId string, now int64) []*models.ReconciliationReviewItem {
	claims := make([]*componentClaim, 0)
	for _, event := range events {
		if event == nil || event.Group != rc.GroupNew || !event.Selectable {
			continue
		}
		if event.Source != rc.SourceKindWechat && event.Source != rc.SourceKindAlipay {
			continue
		}
		claims = append(claims, claimsFromEvent(event)...)
	}
	for _, posting := range postings {
		if posting == nil || !isActivePosting(posting) || posting.Group == "merge" {
			continue
		}
		if posting.SourceKind != rc.SourceKindWechat && posting.SourceKind != rc.SourceKindAlipay {
			continue
		}
		event := &models.ReconciliationPreviewEvent{}
		if posting.EventData != "" && json.Unmarshal([]byte(posting.EventData), event) == nil && len(event.Components) > 0 {
			event.EventId = posting.EventId
			if event.Time == 0 {
				event.Time = posting.TransactionTime
			}
			claims = append(claims, claimsFromEvent(event)...)
			continue
		}
		claims = append(claims, &componentClaim{
			eventId:   posting.EventId,
			accountId: posting.AccountId,
			amount:    posting.Amount,
			date:      timeToCSTDate(posting.TransactionTime),
		})
	}

	reviewItems := make([]*models.ReconciliationReviewItem, 0)
	for index, event := range events {
		if event == nil || index >= len(eventRows) || eventRows[index] == nil || eventRows[index].Row == nil {
			continue
		}
		row := eventRows[index].Row
		if event.Group != rc.GroupNew || !event.Selectable {
			continue
		}
		if event.Source != rc.SourceKindSavings && event.Source != rc.SourceKindCard {
			continue
		}
		if len(event.Components) != 1 || event.Components[0] == nil {
			continue
		}
		component := event.Components[0]
		accountId, err := strconv.ParseInt(component.AccountId, 10, 64)
		if err != nil || accountId <= 0 {
			continue
		}
		date := timeToCSTDate(event.Time)
		matched := make([]*componentClaim, 0)
		for _, claim := range claims {
			if claim != nil && claim.accountId == accountId && claim.amount == component.SourceAmount && claim.date == date {
				matched = append(matched, claim)
			}
		}
		switch len(matched) {
		case 0:
			continue
		case 1:
			event.Group = rc.GroupIgnore
			event.Selectable = false
			event.Reason = "已作为平台订单出资分量的银行扣款证据，不重复入账"
			event.Note = event.Reason
		default:
			event.Group = rc.GroupQuestion
			event.Selectable = false
			event.Reason = "存在多个平台订单分量候选，需人工裁决"
			item := refundReviewItemFor(s, event, row, batchId, now, event.Reason)
			item.Uid = uid
			reviewItems = append(reviewItems, item)
		}
	}
	return reviewItems
}
