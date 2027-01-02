package errs

import "net/http"

// Reconciliation related errors. Codes use their own subcategory so they never
// collide with the demo 990xxx codes.
var (
	ErrReconciliationDisabled         = NewNormalError(NormalSubcategoryReconciliation, 0, http.StatusForbidden, "reconciliation is disabled")
	ErrReconciliationWriteDisabled    = NewNormalError(NormalSubcategoryReconciliation, 1, http.StatusForbidden, "reconciliation write is disabled")
	ErrReconciliationBatchNotFound    = NewNormalError(NormalSubcategoryReconciliation, 2, http.StatusNotFound, "reconciliation batch not found")
	ErrReconciliationFileNotFound     = NewNormalError(NormalSubcategoryReconciliation, 3, http.StatusNotFound, "reconciliation file not found")
	ErrReconciliationPreviewNotFound  = NewNormalError(NormalSubcategoryReconciliation, 4, http.StatusNotFound, "reconciliation preview not found")
	ErrReconciliationPreviewStale     = NewNormalError(NormalSubcategoryReconciliation, 5, http.StatusConflict, "reconciliation preview is stale")
	ErrReconciliationRequestConflict  = NewNormalError(NormalSubcategoryReconciliation, 6, http.StatusConflict, "reconciliation request id conflicts with different payload")
	ErrReconciliationCommandNotFound  = NewNormalError(NormalSubcategoryReconciliation, 7, http.StatusNotFound, "reconciliation command not found")
	ErrReconciliationFileInvalid      = NewNormalError(NormalSubcategoryReconciliation, 8, http.StatusBadRequest, "reconciliation file is invalid")
	ErrReconciliationDateRangeInvalid = NewNormalError(NormalSubcategoryReconciliation, 9, http.StatusBadRequest, "reconciliation flow range is invalid")
	ErrReconciliationEventNotFound    = NewNormalError(NormalSubcategoryReconciliation, 10, http.StatusNotFound, "reconciliation event not found")
	ErrReconciliationConflict         = NewNormalError(NormalSubcategoryReconciliation, 11, http.StatusConflict, "reconciliation resource conflict")
	ErrReconciliationBlocked          = NewNormalError(NormalSubcategoryReconciliation, 12, http.StatusBadRequest, "reconciliation operation is blocked")
	ErrReconciliationAccountNotFound  = NewNormalError(NormalSubcategoryReconciliation, 13, http.StatusNotFound, "reconciliation account not found")
	ErrReconciliationPeriodInvalid    = NewNormalError(NormalSubcategoryReconciliation, 14, http.StatusBadRequest, "reconciliation period is invalid")
	ErrReconciliationAmountInvalid    = NewNormalError(NormalSubcategoryReconciliation, 15, http.StatusBadRequest, "reconciliation amount is invalid")
	ErrReconciliationCommandInvalid   = NewNormalError(NormalSubcategoryReconciliation, 16, http.StatusBadRequest, "reconciliation command is invalid")
	ErrReconciliationEmptySelection   = NewNormalError(NormalSubcategoryReconciliation, 17, http.StatusBadRequest, "reconciliation selection is empty")
)
