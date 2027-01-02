package services

import (
	"encoding/json"
	"strconv"

	"github.com/mayswind/ezbookkeeping/pkg/core"
	"github.com/mayswind/ezbookkeeping/pkg/datastore"
	"github.com/mayswind/ezbookkeeping/pkg/errs"
	"github.com/mayswind/ezbookkeeping/pkg/models"
)

// reconciliationPreviewMetadata is the non-event part of a preview revision. Event
// rows are stored separately in reconciliation_event.
type reconciliationPreviewMetadata struct {
	BatchId     string                               `json:"batchId"`
	PreviewRev  int32                                `json:"previewRev"`
	SourceCount int                                  `json:"sourceCount"`
	Counts      *models.ReconciliationPreviewCounts  `json:"counts"`
	Files       []*models.ReconciliationPreviewFile  `json:"files"`
	Coverage    *models.ReconciliationCoverageMatrix `json:"coverage"`
	NextCursor  string                               `json:"nextCursor,omitempty"`
	Summary     *models.ReconciliationPreviewSummary `json:"summary,omitempty"`
}

func newReconciliationEventRecord(uid int64, batchId string, rev int32, event *models.ReconciliationPreviewEvent, now int64) (*models.ReconciliationEvent, error) {
	if event == nil {
		return nil, errs.ErrReconciliationEventNotFound
	}
	componentsJson, err := json.Marshal(event.Components)
	if err != nil {
		return nil, err
	}
	matchedIdsJson, err := json.Marshal(event.MatchedTransactionIds)
	if err != nil {
		return nil, err
	}
	claimEvidenceJson, err := json.Marshal(event.ClaimEvidence)
	if err != nil {
		return nil, err
	}
	return &models.ReconciliationEvent{
		EventId:               event.EventId,
		Uid:                   uid,
		BatchId:               batchId,
		Rev:                   rev,
		EventIndex:            event.Index,
		Group:                 event.Group,
		Time:                  event.Time,
		SourceKind:            event.Source,
		TransactionType:       truncateRunes(event.TransactionType, 128),
		Currency:              truncateRunes(event.Currency, 8),
		Status:                truncateRunes(event.Status, 64),
		Name:                  truncateRunes(event.Name, 255),
		Description:           truncateRunes(event.Description, 512),
		Amount:                event.Amount,
		AccountId:             parseAccountIdNoError(event.AccountId),
		CategoryId:            parseAccountIdNoError(event.CategoryId),
		Confidence:            event.Confidence,
		Reason:                truncateRunes(event.Reason, 512),
		Category:              truncateRunes(event.Category, 128),
		Selectable:            event.Selectable,
		EditableCategory:      event.EditableCategory,
		NewRowCount:           event.NewRowCount,
		Components:            string(componentsJson),
		DependsOn:             truncateRunes(event.DependsOn, 128),
		DependencyReady:       event.DependencyReady,
		Note:                  truncateRunes(event.Note, 512),
		SourceKey:             truncateRunes(event.SourceKey, 128),
		IsRefund:              event.IsRefund,
		ExternalId:            truncateRunes(event.ExternalId, 128),
		RelatedExternalId:     truncateRunes(event.RelatedExternalId, 128),
		MatchedTransactionIds: string(matchedIdsJson),
		TransferAccountId:     truncateRunes(event.TransferAccountId, 128),
		TransferDirection:     truncateRunes(event.TransferDirection, 8),
		ClaimEvidence:         string(claimEvidenceJson),
		CreatedUnixTime:       now,
		UpdatedUnixTime:       now,
	}, nil
}

func previewEventFromRecord(record *models.ReconciliationEvent) (*models.ReconciliationPreviewEvent, error) {
	if record == nil {
		return nil, nil
	}
	event := &models.ReconciliationPreviewEvent{
		EventId:           record.EventId,
		Group:             record.Group,
		Time:              record.Time,
		Source:            record.SourceKind,
		TransactionType:   record.TransactionType,
		Currency:          record.Currency,
		Status:            record.Status,
		Name:              record.Name,
		Description:       record.Description,
		Amount:            record.Amount,
		AccountId:         strconv.FormatInt(record.AccountId, 10),
		CategoryId:        formatOptionalId(record.CategoryId),
		Confidence:        record.Confidence,
		Reason:            record.Reason,
		Category:          record.Category,
		Selectable:        record.Selectable,
		EditableCategory:  record.EditableCategory,
		NewRowCount:       record.NewRowCount,
		DependsOn:         record.DependsOn,
		DependencyReady:   record.DependencyReady,
		Note:              record.Note,
		Index:             record.EventIndex,
		SourceKey:         record.SourceKey,
		IsRefund:          record.IsRefund,
		ExternalId:        record.ExternalId,
		RelatedExternalId: record.RelatedExternalId,
		TransferAccountId: record.TransferAccountId,
		TransferDirection: record.TransferDirection,
	}
	if record.Components != "" {
		if err := json.Unmarshal([]byte(record.Components), &event.Components); err != nil {
			return nil, err
		}
	}
	if record.MatchedTransactionIds != "" {
		if err := json.Unmarshal([]byte(record.MatchedTransactionIds), &event.MatchedTransactionIds); err != nil {
			return nil, err
		}
	}
	if record.ClaimEvidence != "" {
		if err := json.Unmarshal([]byte(record.ClaimEvidence), &event.ClaimEvidence); err != nil {
			return nil, err
		}
	}
	return event, nil
}

func (s *ReconciliationService) loadPreviewRevision(c core.Context, uid int64, batchId string, rev int32) (*models.ReconciliationPreviewResponse, error) {
	record := &models.ReconciliationPreview{}
	has, err := s.UserDataDB(uid).NewSession(c).Where("uid=? AND batch_id=? AND rev=?", uid, batchId, rev).Get(record)
	if err != nil {
		return nil, err
	}
	if !has {
		return nil, errs.ErrReconciliationPreviewNotFound
	}
	result := &models.ReconciliationPreviewResponse{}
	if err = json.Unmarshal([]byte(record.Data), result); err != nil {
		return nil, err
	}
	result.BatchId = batchId
	result.PreviewRev = rev
	var records []*models.ReconciliationEvent
	if err = s.UserDataDB(uid).NewSession(c).Where("uid=? AND batch_id=? AND rev=?", uid, batchId, rev).OrderBy("event_index asc, event_id asc").Find(&records); err != nil {
		return nil, err
	}
	if len(records) == 0 && len(result.Events) > 0 {
		// Backward compatibility for preview records written before the unified
		// event table existed: their event list is still inside Data. Move it to
		// reconciliation_event on first read and return it immediately.
		legacyEvents := result.Events
		config := s.CurrentConfig()
		if config == nil || !config.EnableReconciliationWrite {
			// A read-only deployment must not write during a GET. The legacy
			// JSON remains the compatible read path until writes are enabled.
			return result, nil
		}
		now := s.now()
		legacyRecords := make([]*models.ReconciliationEvent, 0, len(legacyEvents))
		for _, event := range legacyEvents {
			eventRecord, recordErr := newReconciliationEventRecord(uid, batchId, rev, event, now)
			if recordErr != nil {
				return nil, recordErr
			}
			legacyRecords = append(legacyRecords, eventRecord)
		}
		if len(legacyRecords) != len(legacyEvents) {
			return nil, errs.ErrReconciliationEventNotFound
		}
		if len(legacyRecords) > 0 {
			migrationErr := s.UserDataDB(uid).DoTransaction(c, func(sess datastore.DatabaseSession) error {
				for _, eventRecord := range legacyRecords {
					if _, insertErr := sess.Insert(eventRecord); insertErr != nil {
						return insertErr
					}
				}
				return nil
			})
			if migrationErr != nil {
				// A concurrent reader may have migrated the same revision. If
				// the full set is now present, continue from the table.
				var migrated []*models.ReconciliationEvent
				if queryErr := s.UserDataDB(uid).NewSession(c).Where("uid=? AND batch_id=? AND rev=?", uid, batchId, rev).Find(&migrated); queryErr == nil && len(migrated) >= len(legacyRecords) {
					records = migrated
				} else {
					return nil, migrationErr
				}
			} else {
				records = legacyRecords
			}
		}
		if len(records) == 0 {
			return result, nil
		}
	}
	events := make([]*models.ReconciliationPreviewEvent, 0, len(records))
	for _, eventRecord := range records {
		event, convertErr := previewEventFromRecord(eventRecord)
		if convertErr != nil {
			return nil, convertErr
		}
		if event != nil {
			events = append(events, event)
		}
	}
	result.Events = events
	return result, nil
}
