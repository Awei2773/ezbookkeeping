package services

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/mayswind/ezbookkeeping/pkg/core"
	"github.com/mayswind/ezbookkeeping/pkg/datastore"
	"github.com/mayswind/ezbookkeeping/pkg/errs"
	"github.com/mayswind/ezbookkeeping/pkg/models"
	rc "github.com/mayswind/ezbookkeeping/pkg/reconciliation"
)

type componentClaim struct {
	eventId     string
	accountId   int64
	amount      int64
	date        string
	fromPosting bool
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

func claimKey(accountId int64, amount int64, date string) string {
	return strconv.FormatInt(accountId, 10) + "|" + strconv.FormatInt(amount, 10) + "|" + date
}

func componentClaimStoreKey(kind string, claimEventId string, accountId int64, amount int64, day string) string {
	return reconcileSha256([]byte(fmt.Sprintf("%s|%s|%d|%d|%s", kind, claimEventId, accountId, amount, day)))
}

func newComponentClaimRecord(uid int64, kind string, claimEventId string, evidenceEventId string, evidenceSourceKey string, batchId string, accountId int64, amount int64, day string, now int64) *models.ReconciliationComponentClaim {
	return &models.ReconciliationComponentClaim{
		ClaimId:           "claim-" + componentClaimStoreKey(kind, claimEventId, accountId, amount, day)[:24],
		Uid:               uid,
		ClaimKey:          componentClaimStoreKey(kind, claimEventId, accountId, amount, day),
		ClaimKind:         kind,
		ClaimEventId:      claimEventId,
		EvidenceEventId:   evidenceEventId,
		EvidenceSourceKey: evidenceSourceKey,
		AccountId:         accountId,
		Amount:            amount,
		BookDay:           day,
		EvidenceBatchId:   batchId,
		CreatedUnixTime:   now,
		UpdatedUnixTime:   now,
	}
}

func insertComponentClaimInSession(sess datastore.DatabaseSession, uid int64, claim *models.ReconciliationComponentClaim) error {
	if claim == nil {
		return nil
	}
	existing := &models.ReconciliationComponentClaim{}
	has, err := sess.Where("uid=? AND claim_key=?", uid, claim.ClaimKey).Get(existing)
	if err != nil {
		return err
	}
	if has {
		if (existing.EvidenceSourceKey != "" && claim.EvidenceSourceKey != "" && existing.EvidenceSourceKey != claim.EvidenceSourceKey) ||
			(existing.EvidenceSourceKey == "" && existing.EvidenceEventId != claim.EvidenceEventId) {
			return errs.ErrReconciliationConflict
		}
		return nil
	}
	_, err = sess.Insert(claim)
	return err
}

func (s *ReconciliationService) insertEventClaimEvidenceInSession(sess datastore.DatabaseSession, uid int64, batchId string, event *models.ReconciliationPreviewEvent, now int64) error {
	return s.insertEventClaimEvidenceForPostingInSession(sess, uid, batchId, event, event.EventId, now)
}

func (s *ReconciliationService) insertEventClaimEvidenceForPostingInSession(sess datastore.DatabaseSession, uid int64, batchId string, event *models.ReconciliationPreviewEvent, postingEventId string, now int64) error {
	if event == nil {
		return nil
	}
	for _, descriptor := range event.ClaimEvidence {
		if descriptor == nil {
			continue
		}
		claimEventId := descriptor.ClaimEventId
		if descriptor.ClaimKind == "platform" && descriptor.ClaimEventId == event.EventId && postingEventId != "" {
			claimEventId = postingEventId
		}
		claim := newComponentClaimRecord(uid, descriptor.ClaimKind, claimEventId, descriptor.EvidenceEventId, descriptor.EvidenceSourceKey, batchId,
			descriptor.AccountId, descriptor.Amount, descriptor.BookDay, now)
		if err := insertComponentClaimInSession(sess, uid, claim); err != nil {
			return err
		}
	}
	return nil
}

func validateClaimEvidenceAgainstPosting(posting *models.ReconciliationPostedEvent, descriptors []*models.ReconciliationClaimEvidence) error {
	if len(descriptors) == 0 {
		return nil
	}
	claims := postingClaims(posting)
	for _, descriptor := range descriptors {
		if descriptor == nil {
			continue
		}
		covered := false
		for _, claim := range claims {
			if claim != nil && claim.accountId == descriptor.AccountId && claim.amount == descriptor.Amount && claim.date == descriptor.BookDay {
				covered = true
				break
			}
		}
		if !covered {
			return errs.ErrReconciliationConflict
		}
	}
	return nil
}

func platformPostingClaim(posting *models.ReconciliationPostedEvent) *componentClaim {
	if posting == nil {
		return nil
	}
	return &componentClaim{
		eventId:     posting.EventId,
		accountId:   posting.AccountId,
		amount:      posting.Amount,
		date:        timeToCSTDate(posting.TransactionTime),
		fromPosting: true,
	}
}

func postingClaims(posting *models.ReconciliationPostedEvent) []*componentClaim {
	if posting == nil {
		return nil
	}
	if posting.EventData != "" {
		event := &models.ReconciliationPreviewEvent{}
		if json.Unmarshal([]byte(posting.EventData), event) == nil && len(event.Components) > 0 {
			event.EventId = posting.EventId
			if event.Time == 0 {
				event.Time = posting.TransactionTime
			}
			claims := claimsFromEvent(event)
			for _, claim := range claims {
				if claim != nil {
					claim.fromPosting = true
				}
			}
			return claims
		}
	}
	if claim := platformPostingClaim(posting); claim != nil {
		return []*componentClaim{claim}
	}
	return nil
}

// resolveComponentEvidence keeps cross-source funding evidence one-to-one.
// It suppresses a bank/card row only when exactly one platform funding claim
// claims it, and symmetrically suppresses or questions a platform order when
// one of its components was already posted by a bank/card row. This prevents
// both import orders (platform first and bank first) from double posting.
func (s *ReconciliationService) resolveComponentEvidence(uid int64, events []*models.ReconciliationPreviewEvent, eventRows []*rowsWithFile, postings []*models.ReconciliationPostedEvent, batchId string, now int64, usedClaims []*models.ReconciliationComponentClaim) ([]*models.ReconciliationReviewItem, []*models.ReconciliationComponentClaim) {
	reviewItems := make([]*models.ReconciliationReviewItem, 0)
	newClaims := make([]*models.ReconciliationComponentClaim, 0)
	eventById := make(map[string]*models.ReconciliationPreviewEvent, len(events))
	for _, event := range events {
		if event != nil {
			eventById[event.EventId] = event
		}
	}
	usedPlatformClaims := make(map[string]*models.ReconciliationComponentClaim)
	usedBankClaims := make(map[string]*models.ReconciliationComponentClaim)
	activePostingEvents := make(map[string]bool)
	for _, posting := range postings {
		if posting != nil && isActivePosting(posting) {
			activePostingEvents[posting.EventId] = true
		}
	}
	for _, claim := range usedClaims {
		if claim == nil {
			continue
		}
		if !activePostingEvents[claim.ClaimEventId] {
			continue
		}
		switch claim.ClaimKind {
		case "platform":
			usedPlatformClaims[claim.ClaimKey] = claim
		case "bank":
			usedBankClaims[claim.ClaimKey] = claim
		}
	}

	// Existing active bank/card postings are real funding already in the ledger.
	existingBankClaims := make([]*componentClaim, 0)
	for _, posting := range postings {
		if posting == nil || !isActivePosting(posting) {
			continue
		}
		if posting.SourceKind != rc.SourceKindSavings && posting.SourceKind != rc.SourceKindCard {
			continue
		}
		existingBankClaims = append(existingBankClaims, postingClaims(posting)...)
	}
	bankClaimByKey := make(map[string][]int, len(existingBankClaims))
	for index, claim := range existingBankClaims {
		if claim == nil {
			continue
		}
		key := claimKey(claim.accountId, claim.amount, claim.date)
		bankClaimByKey[key] = append(bankClaimByKey[key], index)
	}

	// Reverse direction: a platform order component must not be created again
	// when the same funding was already posted by a bank/card row.
	platformComponents := make(map[int][][2]int) // event index -> (claim index in event components, bank claim key)
	type platformComponentMatch struct {
		eventIndex   int
		componentIdx int
		bankClaimIdx int
		ambiguous    bool
	}
	pendingMatches := make([]platformComponentMatch, 0)
	for index, event := range events {
		if event == nil || event.Group != rc.GroupNew || !event.Selectable {
			continue
		}
		if event.Source != rc.SourceKindWechat && event.Source != rc.SourceKindAlipay {
			continue
		}
		claims := claimsFromEvent(event)
		platformComponents[index] = make([][2]int, 0, len(claims))
		for componentIndex, claim := range claims {
			if claim == nil {
				continue
			}
			matches := bankClaimByKey[claimKey(claim.accountId, claim.amount, claim.date)]
			available := make([]int, 0, len(matches))
			consumed := false
			for _, matchIndex := range matches {
				bankClaim := existingBankClaims[matchIndex]
				if bankClaim == nil {
					continue
				}
				recordKey := componentClaimStoreKey("bank", bankClaim.eventId, claim.accountId, claim.amount, claim.date)
				if used, exists := usedBankClaims[recordKey]; exists && used.EvidenceEventId != event.EventId && used.EvidenceSourceKey != event.SourceKey {
					consumed = true
					continue
				}
				available = append(available, matchIndex)
			}
			if len(available) == 1 && !consumed {
				pendingMatches = append(pendingMatches, platformComponentMatch{eventIndex: index, componentIdx: componentIndex, bankClaimIdx: available[0]})
			} else if len(available) > 1 || consumed {
				platformComponents[index] = append(platformComponents[index], [2]int{componentIndex, -1})
			}
		}
	}
	// A bank posting can fund only one platform component.
	bankClaimCompetition := make(map[int]int)
	for _, match := range pendingMatches {
		bankClaimCompetition[match.bankClaimIdx]++
	}
	matchedComponents := make(map[int]map[int]bool) // event index -> matched component indices
	for _, match := range pendingMatches {
		if matchedComponents[match.eventIndex] == nil {
			matchedComponents[match.eventIndex] = make(map[int]bool)
		}
		if bankClaimCompetition[match.bankClaimIdx] == 1 {
			matchedComponents[match.eventIndex][match.componentIdx] = true
		} else {
			// Contested bank component: leave as an unmatched/ambiguous component.
			platformComponents[match.eventIndex] = append(platformComponents[match.eventIndex], [2]int{match.componentIdx, -1})
		}
	}
	for index, event := range events {
		if event == nil || event.Group != rc.GroupNew || !event.Selectable {
			continue
		}
		if event.Source != rc.SourceKindWechat && event.Source != rc.SourceKindAlipay {
			continue
		}
		row := eventRowForIndex(eventRows, index)
		if row == nil {
			continue
		}
		componentCount := len(claimsFromEvent(event))
		if componentCount == 0 {
			continue
		}
		matchedCount := len(matchedComponents[index])
		ambiguous := false
		for _, item := range platformComponents[index] {
			if item[1] < 0 {
				ambiguous = true
				break
			}
		}
		switch {
		case ambiguous || (matchedCount > 0 && matchedCount < componentCount):
			reason := "部分出资分量已由银行流水入账或存在多个候选，需人工裁决"
			event.Group = rc.GroupQuestion
			event.Selectable = false
			event.Reason = reason
			item := refundReviewItemFor(s, event, row, batchId, now, reason)
			item.Uid = uid
			reviewItems = append(reviewItems, item)
		case matchedCount == componentCount && componentCount > 0:
			event.Group = rc.GroupIgnore
			event.Selectable = false
			event.Reason = "出资分量已由银行流水入账，不重复入账"
			event.Note = event.Reason
			for _, match := range pendingMatches {
				if match.eventIndex != index {
					continue
				}
				bankClaim := existingBankClaims[match.bankClaimIdx]
				if bankClaim == nil {
					continue
				}
				recordKey := componentClaimStoreKey("bank", bankClaim.eventId, bankClaim.accountId, bankClaim.amount, bankClaim.date)
				if used, exists := usedBankClaims[recordKey]; exists && (used.EvidenceEventId == event.EventId || used.EvidenceSourceKey == event.SourceKey) {
					continue
				}
				newClaims = append(newClaims, newComponentClaimRecord(uid, "bank", bankClaim.eventId, event.EventId, event.SourceKey, batchId, bankClaim.accountId, bankClaim.amount, bankClaim.date, now))
			}
		}
	}

	// Build platform claims (current batch events that remain postable plus
	// active platform postings) for the forward direction.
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
		if posting == nil || !isActivePosting(posting) {
			continue
		}
		if posting.SourceKind != rc.SourceKindWechat && posting.SourceKind != rc.SourceKindAlipay {
			continue
		}
		claims = append(claims, postingClaims(posting)...)
	}

	// Count how many bank/card events are uniquely matched to each platform claim.
	// A single claim may suppress at most one bank row.
	type bankCandidate struct {
		index     int
		component *models.ReconciliationPreviewComponent
		accountId int64
		claimIdxs []int
		consumed  bool
	}
	bankCandidates := make([]*bankCandidate, 0)
	for index, event := range events {
		if event == nil || index >= len(eventRows) || eventRows[index] == nil || eventRows[index].Row == nil {
			continue
		}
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
		matched := make([]int, 0)
		consumed := false
		for claimIndex, claim := range claims {
			if claim != nil && claim.accountId == accountId && claim.amount == component.SourceAmount && claim.date == date {
				recordKey := componentClaimStoreKey("platform", claim.eventId, claim.accountId, claim.amount, claim.date)
				if used, exists := usedPlatformClaims[recordKey]; exists && used.EvidenceSourceKey != event.SourceKey && used.EvidenceEventId != event.EventId {
					consumed = true
					continue
				}
				matched = append(matched, claimIndex)
			}
		}
		if len(matched) == 0 {
			if consumed {
				event.Group = rc.GroupQuestion
				event.Selectable = false
				event.Reason = "平台出资分量已由其他银行流水认领，需人工裁决"
				item := refundReviewItemFor(s, event, eventRows[index].Row, batchId, now, event.Reason)
				item.Uid = uid
				reviewItems = append(reviewItems, item)
			}
			continue
		}
		bankCandidates = append(bankCandidates, &bankCandidate{
			index:     index,
			component: component,
			accountId: accountId,
			claimIdxs: matched,
			consumed:  consumed,
		})
	}
	claimCompetition := make(map[int]int)
	for _, candidate := range bankCandidates {
		if len(candidate.claimIdxs) == 1 {
			claimCompetition[candidate.claimIdxs[0]]++
		}
	}
	for _, candidate := range bankCandidates {
		event := events[candidate.index]
		row := eventRows[candidate.index].Row
		if len(candidate.claimIdxs) > 1 {
			event.Group = rc.GroupQuestion
			event.Selectable = false
			event.Reason = "存在多个平台订单分量候选，需人工裁决"
			item := refundReviewItemFor(s, event, row, batchId, now, event.Reason)
			item.Uid = uid
			reviewItems = append(reviewItems, item)
			continue
		}
		if claimCompetition[candidate.claimIdxs[0]] > 1 {
			event.Group = rc.GroupQuestion
			event.Selectable = false
			event.Reason = "多个银行流水竞争同一平台出资分量，需人工裁决"
			item := refundReviewItemFor(s, event, row, batchId, now, event.Reason)
			item.Uid = uid
			reviewItems = append(reviewItems, item)
			continue
		}
		if len(candidate.claimIdxs) == 1 {
			event.Group = rc.GroupIgnore
			event.Selectable = false
			event.Reason = "已作为平台订单出资分量的银行扣款证据，不重复入账"
			event.Note = event.Reason
			claim := claims[candidate.claimIdxs[0]]
			if claim != nil && claim.fromPosting {
				recordKey := componentClaimStoreKey("platform", claim.eventId, claim.accountId, claim.amount, claim.date)
				if _, exists := usedPlatformClaims[recordKey]; !exists {
					newClaims = append(newClaims, newComponentClaimRecord(uid, "platform", claim.eventId, event.EventId, event.SourceKey, batchId, candidate.accountId, candidate.component.SourceAmount, timeToCSTDate(event.Time), now))
				}
			} else if claim != nil {
				if target := eventById[claim.eventId]; target != nil {
					target.ClaimEvidence = append(target.ClaimEvidence, &models.ReconciliationClaimEvidence{
						ClaimKind:         "platform",
						ClaimEventId:      claim.eventId,
						EvidenceEventId:   event.EventId,
						EvidenceSourceKey: event.SourceKey,
						AccountId:         candidate.accountId,
						Amount:            candidate.component.SourceAmount,
						BookDay:           timeToCSTDate(event.Time),
					})
				}
			}
		}
	}
	return reviewItems, newClaims
}

func eventRowForIndex(eventRows []*rowsWithFile, index int) *rc.ParsedRow {
	if index < 0 || index >= len(eventRows) || eventRows[index] == nil {
		return nil
	}
	return eventRows[index].Row
}

// recordComponentClaimLinks persists ignored evidence rows after a commit so a
// later batch cannot reuse the same platform/bank funding component again.
func (s *ReconciliationService) recordComponentClaimLinks(c core.Context, uid int64, batchId string, events []*models.ReconciliationPreviewEvent, now int64) error {
	return s.UserDataDB(uid).DoTransaction(c, func(sess datastore.DatabaseSession) error {
		return s.recordComponentClaimLinksInSession(sess, uid, batchId, events, now)
	})
}

func (s *ReconciliationService) recordComponentClaimLinksInSession(sess datastore.DatabaseSession, uid int64, batchId string, events []*models.ReconciliationPreviewEvent, now int64) error {
	var postings []*models.ReconciliationPostedEvent
	if err := sess.Where("uid=?", uid).Find(&postings); err != nil {
		return err
	}
	activePlatformClaims := make([]*componentClaim, 0)
	activeBankClaims := make([]*componentClaim, 0)
	for _, posting := range postings {
		if posting == nil || !isActivePosting(posting) {
			continue
		}
		if posting.SourceKind == rc.SourceKindWechat || posting.SourceKind == rc.SourceKindAlipay {
			activePlatformClaims = append(activePlatformClaims, postingClaims(posting)...)
		} else if posting.SourceKind == rc.SourceKindSavings || posting.SourceKind == rc.SourceKindCard {
			activeBankClaims = append(activeBankClaims, postingClaims(posting)...)
		}
	}
	insertClaim := func(claim *models.ReconciliationComponentClaim) error {
		return insertComponentClaimInSession(sess, uid, claim)
	}
	for _, event := range events {
		if event == nil || event.Group != rc.GroupIgnore {
			continue
		}
		reason := event.Reason
		if (event.Source == rc.SourceKindSavings || event.Source == rc.SourceKindCard) &&
			strings.Contains(reason, "平台订单出资分量") && len(event.Components) == 1 && event.Components[0] != nil {
			component := event.Components[0]
			accountId, parseErr := strconv.ParseInt(component.AccountId, 10, 64)
			if parseErr != nil || accountId <= 0 {
				continue
			}
			date := timeToCSTDate(event.Time)
			matches := make([]*componentClaim, 0)
			for _, claim := range activePlatformClaims {
				if claim != nil && claim.accountId == accountId && claim.amount == component.SourceAmount && claim.date == date {
					matches = append(matches, claim)
				}
			}
			if len(matches) == 1 {
				if err := insertClaim(newComponentClaimRecord(uid, "platform", matches[0].eventId, event.EventId, event.SourceKey, batchId, accountId, component.SourceAmount, date, now)); err != nil {
					return err
				}
			}
		}
		if (event.Source == rc.SourceKindWechat || event.Source == rc.SourceKindAlipay) &&
			strings.Contains(reason, "银行流水入账") {
			for _, claim := range claimsFromEvent(event) {
				if claim == nil {
					continue
				}
				matches := make([]*componentClaim, 0)
				for _, bankClaim := range activeBankClaims {
					if bankClaim != nil && bankClaim.accountId == claim.accountId && bankClaim.amount == claim.amount && bankClaim.date == claim.date {
						matches = append(matches, bankClaim)
					}
				}
				if len(matches) == 1 {
					if err := insertClaim(newComponentClaimRecord(uid, "bank", matches[0].eventId, event.EventId, event.SourceKey, batchId, claim.accountId, claim.amount, claim.date, now)); err != nil {
						return err
					}
				}
			}
		}
	}
	return nil
}
