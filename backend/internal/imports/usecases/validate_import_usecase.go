package usecases

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"math/big"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	identitydomain "maderera/backend/internal/identity/domain"
	"maderera/backend/internal/imports/domain"
	"maderera/backend/internal/imports/repositories"
	apperrors "maderera/backend/platform/errors"
)

type ValidateImportInput struct {
	ActorID           uuid.UUID
	ActorRole         string
	ActorWarehouseIDs []uuid.UUID
	WarehouseID       uuid.UUID
	BusinessDate      time.Time
	FileName          string
	FileBytes         []byte
}

type RowErrorDTO struct {
	RowNumber    int            `json:"row_number"`
	RawData      map[string]any `json:"raw_data"`
	ErrorCode    string         `json:"error_code"`
	ErrorMessage string         `json:"error_message"`
}

type ValidateImportResult struct {
	BatchID   uuid.UUID             `json:"batch_id"`
	Status    domain.BatchStatus    `json:"status"`
	FileName  string                `json:"file_name"`
	TotalRows int                   `json:"total_rows"`
	ValidRows int                   `json:"valid_rows"`
	ErrorRows int                   `json:"error_rows"`
	Errors    []RowErrorDTO         `json:"errors,omitempty"`
	Summary   *domain.ImportSummary `json:"summary,omitempty"`
}

type ValidateImportUseCase struct {
	batchRepo     repositories.BatchRepository
	catalogReader CatalogReader
	invReader     InventoryReader
}

func NewValidateImportUseCase(
	batchRepo repositories.BatchRepository,
	catalogReader CatalogReader,
	invReader InventoryReader,
) *ValidateImportUseCase {
	return &ValidateImportUseCase{
		batchRepo:     batchRepo,
		catalogReader: catalogReader,
		invReader:     invReader,
	}
}

func (uc *ValidateImportUseCase) Execute(ctx context.Context, input ValidateImportInput) (*ValidateImportResult, error) {
	// 1. RBAC: Solo Dueño y Administrativo tienen permiso de importar apertura
	if !identitydomain.HasPermission(input.ActorRole, identitydomain.PermissionImportOpening) {
		return nil, apperrors.New(apperrors.CodePermissionDenied)
	}

	// 2. Control de alcance por sede para Administrativo
	if !identitydomain.IsGlobalRole(input.ActorRole) {
		inScope := false
		for _, wID := range input.ActorWarehouseIDs {
			if wID == input.WarehouseID {
				inScope = true
				break
			}
		}
		if !inScope {
			return nil, apperrors.New(apperrors.CodeWarehouseOutOfScope)
		}
	}

	// 3. Hash del archivo para prevenir reimportaciones idénticas
	hasher := sha256.New()
	hasher.Write(input.FileBytes)
	fileHash := hex.EncodeToString(hasher.Sum(nil))

	isConfirmed, err := uc.batchRepo.IsFileHashConfirmed(ctx, input.WarehouseID, fileHash)
	if err != nil {
		return nil, err
	}
	if isConfirmed {
		return nil, apperrors.NewWithMessage(apperrors.CodeConflict, "este archivo ya fue importado y confirmado previamente en esta sede")
	}

	// 4. Crear lote en estado inicial 'validando'
	batchID := uuid.New()
	batch := &domain.ImportBatch{
		ID:           batchID,
		WarehouseID:  input.WarehouseID,
		Status:       domain.BatchStatusValidando,
		FileName:     input.FileName,
		FileHash:     fileHash,
		BusinessDate: input.BusinessDate,
		CreatedBy:    input.ActorID,
		CreatedAt:    time.Now().UTC(),
	}

	if err := uc.batchRepo.CreateBatch(ctx, batch); err != nil {
		return nil, fmt.Errorf("error creando lote de importacion: %w", err)
	}

	// 5. Parsear filas del archivo Excel/CSV
	parsedRows, err := domain.ParseFile(input.FileName, io.NopCloser(strings.NewReader(string(input.FileBytes))))
	if err != nil {
		errMsg := err.Error()
		_ = uc.batchRepo.UpdateBatchStatus(ctx, batchID, domain.BatchStatusFallido, nil, nil)
		_ = uc.batchRepo.CreateBatchRows(ctx, []domain.ImportBatchRow{
			{
				BatchID:      batchID,
				RowNumber:    1,
				RawData:      map[string]any{"raw": "archivo"},
				Status:       domain.RowStatusError,
				ErrorMessage: &errMsg,
			},
		})
		return &ValidateImportResult{
			BatchID:   batchID,
			Status:    domain.BatchStatusFallido,
			FileName:  input.FileName,
			TotalRows: 1,
			ValidRows: 0,
			ErrorRows: 1,
			Errors: []RowErrorDTO{
				{
					RowNumber:    1,
					RawData:      map[string]any{"archivo": input.FileName},
					ErrorCode:    "validation_error",
					ErrorMessage: errMsg,
				},
			},
		}, nil
	}

	// 6. Cargar variantes del catálogo para resolución
	allVariants, err := uc.catalogReader.ListVariants(ctx, "", nil, true)
	if err != nil {
		return nil, fmt.Errorf("error consultando catálogo: %w", err)
	}

	// 7. Validar cada fila
	variantOccurrence := make(map[uuid.UUID]int)
	batchRows := make([]domain.ImportBatchRow, len(parsedRows))
	rowErrors := make([]RowErrorDTO, 0)

	matchedVariantIDs := make([]uuid.UUID, 0, len(parsedRows))

	for i, pr := range parsedRows {
		bRow := domain.ImportBatchRow{
			BatchID:   batchID,
			RowNumber: pr.RowNumber,
			RawData:   pr.RawData,
			Status:    domain.RowStatusValida,
			UnitCost:  pr.UnitCost,
		}

		if pr.Quantity > 0 {
			qty := pr.Quantity
			bRow.Quantity = &qty
		}

		// Error previo de sintaxis
		if pr.SyntaxError != "" {
			bRow.Status = domain.RowStatusError
			errMsg := pr.SyntaxError
			bRow.ErrorMessage = &errMsg
			rowErrors = append(rowErrors, RowErrorDTO{
				RowNumber:    pr.RowNumber,
				RawData:      pr.RawData,
				ErrorCode:    "validation_error",
				ErrorMessage: pr.SyntaxError,
			})
			batchRows[i] = bRow
			continue
		}

		// Encontrar variante en catálogo
		var foundVariantID *uuid.UUID
		for _, v := range allVariants {
			// Coincidencia por SKU/Código de producto
			if pr.SKU != "" && strings.EqualFold(v.CanonicalKey, pr.SKU) {
				idCopy := v.ID
				foundVariantID = &idCopy
				break
			}

			// Coincidencia por Tipo de Producto + Atributos
			if pr.ProductType != "" && strings.EqualFold(v.ProductTypeID, pr.ProductType) {
				if matchAttributes(v.Attributes, pr.Attributes) {
					idCopy := v.ID
					foundVariantID = &idCopy
					break
				}
			}
		}

		if foundVariantID == nil {
			bRow.Status = domain.RowStatusError
			errMsg := "variante no encontrada en el catálogo para los datos especificados"
			bRow.ErrorMessage = &errMsg
			rowErrors = append(rowErrors, RowErrorDTO{
				RowNumber:    pr.RowNumber,
				RawData:      pr.RawData,
				ErrorCode:    "validation_error",
				ErrorMessage: errMsg,
			})
			batchRows[i] = bRow
			continue
		}

		bRow.VariantID = foundVariantID

		// Detección de duplicados dentro del mismo archivo
		if prevRow, exists := variantOccurrence[*foundVariantID]; exists {
			bRow.Status = domain.RowStatusError
			errMsg := fmt.Sprintf("variante duplicada en el archivo (aparece previamente en la fila %d)", prevRow)
			bRow.ErrorMessage = &errMsg
			rowErrors = append(rowErrors, RowErrorDTO{
				RowNumber:    pr.RowNumber,
				RawData:      pr.RawData,
				ErrorCode:    "validation_error",
				ErrorMessage: errMsg,
			})
			batchRows[i] = bRow
			continue
		}

		variantOccurrence[*foundVariantID] = pr.RowNumber
		matchedVariantIDs = append(matchedVariantIDs, *foundVariantID)
		batchRows[i] = bRow
	}

	// 8. Verificar si alguna variante ya tiene una apertura registrada en la sede (opening_already_exists)
	if len(matchedVariantIDs) > 0 {
		hasOpening, err := uc.invReader.HasOpeningForVariants(ctx, input.WarehouseID, matchedVariantIDs)
		if err != nil {
			return nil, fmt.Errorf("error verificando aperturas previas: %w", err)
		}
		if hasOpening {
			// Marcar error por apertura existente
			for i := range batchRows {
				if batchRows[i].VariantID != nil {
					singleVarHasOpening, _ := uc.invReader.HasOpeningForVariants(ctx, input.WarehouseID, []uuid.UUID{*batchRows[i].VariantID})
					if singleVarHasOpening {
						batchRows[i].Status = domain.RowStatusError
						errMsg := "opening_already_exists: esta variante ya tiene una apertura registrada en esta sede. Use un ajuste o un ingreso."
						batchRows[i].ErrorMessage = &errMsg
						rowErrors = append(rowErrors, RowErrorDTO{
							RowNumber:    batchRows[i].RowNumber,
							RawData:      batchRows[i].RawData,
							ErrorCode:    "opening_already_exists",
							ErrorMessage: errMsg,
						})
					}
				}
			}
		}
	}

	// 9. Persistir filas en import_batch_rows
	if err := uc.batchRepo.CreateBatchRows(ctx, batchRows); err != nil {
		return nil, fmt.Errorf("error persistiendo filas de importacion: %w", err)
	}

	// 10. Actualizar estado del lote
	if len(rowErrors) > 0 {
		_ = uc.batchRepo.UpdateBatchStatus(ctx, batchID, domain.BatchStatusFallido, nil, nil)
		return &ValidateImportResult{
			BatchID:   batchID,
			Status:    domain.BatchStatusFallido,
			FileName:  input.FileName,
			TotalRows: len(batchRows),
			ValidRows: len(batchRows) - len(rowErrors),
			ErrorRows: len(rowErrors),
			Errors:    rowErrors,
		}, nil
	}

	// Todo válido: pasa a vista_previa
	_ = uc.batchRepo.UpdateBatchStatus(ctx, batchID, domain.BatchStatusVistaPrevia, nil, nil)
	summary, _ := uc.batchRepo.GetBatchSummary(ctx, batchID)

	// Cálculo de volumen derivado en vista previa
	totalPieces := 0
	var totalCostRat big.Rat
	for _, r := range batchRows {
		if r.Quantity != nil {
			totalPieces += *r.Quantity
			if r.UnitCost != nil {
				var costRat big.Rat
				if _, ok := costRat.SetString(*r.UnitCost); ok {
					var qtyRat big.Rat
					qtyRat.SetInt64(int64(*r.Quantity))
					var lineCost big.Rat
					lineCost.Mul(&costRat, &qtyRat)
					totalCostRat.Add(&totalCostRat, &lineCost)
				}
			}
		}
	}

	if summary != nil {
		summary.TotalPieces = totalPieces
		summary.TotalCost = totalCostRat.FloatString(2)
	}

	return &ValidateImportResult{
		BatchID:   batchID,
		Status:    domain.BatchStatusVistaPrevia,
		FileName:  input.FileName,
		TotalRows: len(batchRows),
		ValidRows: len(batchRows),
		ErrorRows: 0,
		Summary:   summary,
	}, nil
}

func matchAttributes(catalogAttrs, rowAttrs map[string]any) bool {
	if len(catalogAttrs) == 0 && len(rowAttrs) == 0 {
		return true
	}
	for k, rowVal := range rowAttrs {
		catVal, exists := catalogAttrs[k]
		if !exists {
			return false
		}
		// Comparación numérica flexible
		rowNum, rowIsNum := toFloat(rowVal)
		catNum, catIsNum := toFloat(catVal)
		if rowIsNum && catIsNum {
			if rowNum != catNum {
				return false
			}
			continue
		}

		// Comparación de texto
		if !strings.EqualFold(fmt.Sprintf("%v", rowVal), fmt.Sprintf("%v", catVal)) {
			return false
		}
	}
	return true
}

func toFloat(val any) (float64, bool) {
	switch v := val.(type) {
	case float64:
		return v, true
	case float32:
		return float64(v), true
	case int:
		return float64(v), true
	case int64:
		return float64(v), true
	case string:
		f, err := strconv.ParseFloat(v, 64)
		return f, err == nil
	default:
		return 0, false
	}
}
